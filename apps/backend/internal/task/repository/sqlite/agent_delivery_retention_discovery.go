package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	agentDeliveryRetentionPhaseCompaction = "compaction"
	agentDeliveryRetentionPhaseReceipts   = "receipts"

	// A batch visits a fixed number of streams for each candidate it may load,
	// so a smaller batch after a deadline also reads fewer checkpoints.
	agentDeliveryReceiptVisitsPerCandidate = 40
	agentDeliveryReceiptVisitLimit         = 2000
	agentDeliveryReceiptVisitPage          = 200
)

// agentDeliveryReceiptVisit records how far one batch moved through the ordered
// stream checkpoints. An empty stream after a visit means the sweep finished.
type agentDeliveryReceiptVisit struct {
	visited  bool
	streamID string
}

func (r *Repository) selectAgentDeliveryEventRetentionPages(ctx context.Context, tx *sqlx.Tx, progress agentDeliveryRetentionProgress, limit int, cutoff, ageCutoff time.Time, replayEvents int) ([]agentDeliveryRetentionCandidate, agentDeliveryReceiptVisit, error) {
	var visit agentDeliveryReceiptVisit
	if limit <= 0 {
		return nil, visit, nil
	}
	var compact, receipts []agentDeliveryRetentionCandidate
	var err error
	// The persisted phase alternates, so each source regularly gets a full page.
	if progress.eventSweepPhase != agentDeliveryRetentionPhaseReceipts {
		compact, err = r.selectAgentDeliveryCompactionCandidates(ctx, tx, progress, limit, cutoff)
		if err == nil {
			receipts, visit, err = r.selectAgentDeliveryReceiptCandidates(ctx, tx, progress, limit-len(compact), ageCutoff, replayEvents)
		}
	} else {
		receipts, visit, err = r.selectAgentDeliveryReceiptCandidates(ctx, tx, progress, limit, ageCutoff, replayEvents)
		if err == nil {
			compact, err = r.selectAgentDeliveryCompactionCandidates(ctx, tx, progress, limit-len(receipts), cutoff)
		}
	}
	if err != nil {
		return nil, agentDeliveryReceiptVisit{}, err
	}
	return mergeAgentDeliveryEventCandidates(compact, receipts), visit, nil
}

// mergeAgentDeliveryEventCandidates orders both sources by key. A raw expired
// row can appear in both and keeps its compaction frontier.
func mergeAgentDeliveryEventCandidates(compact, receipts []agentDeliveryRetentionCandidate) []agentDeliveryRetentionCandidate {
	combined := slices.Concat(compact, receipts)
	sort.SliceStable(combined, func(i, j int) bool {
		return combined[i].event.StreamID < combined[j].event.StreamID || (combined[i].event.StreamID == combined[j].event.StreamID && combined[i].event.Sequence < combined[j].event.Sequence)
	})
	return slices.CompactFunc(combined, func(a, b agentDeliveryRetentionCandidate) bool {
		return a.event.StreamID == b.event.StreamID && a.event.Sequence == b.event.Sequence
	})
}

func agentDeliveryCompactionCandidateQuery(progress agentDeliveryRetentionProgress, limit int, cutoff time.Time) (string, []any) {
	filters := []string{"i.payload_pruned_at IS NULL", "i.projected_at IS NOT NULL", "i.projected_at <= ?"}
	args := []any{cutoff}
	if progress.lastCompactionAt.Valid {
		filters = append(filters, "(i.projected_at,i.stream_id,i.sequence) > (?,?,?)")
		args = append(args, progress.lastCompactionAt.Time, progress.lastCompactionStreamID, progress.lastCompactionSequence)
	}
	return agentDeliveryDiscoveryQuery(filters, args, limit, "i.projected_at,i.stream_id,i.sequence")
}

func (r *Repository) selectAgentDeliveryCompactionCandidates(ctx context.Context, tx *sqlx.Tx, progress agentDeliveryRetentionProgress, limit int, cutoff time.Time) ([]agentDeliveryRetentionCandidate, error) {
	if limit <= 0 {
		return nil, nil
	}
	query, args := agentDeliveryCompactionCandidateQuery(progress, limit, cutoff)
	candidates, err := r.scanAgentDeliveryDiscoveryCandidates(ctx, tx, query, args)
	if err == nil && len(candidates) == 0 && progress.lastCompactionAt.Valid {
		query, args = agentDeliveryCompactionCandidateQuery(agentDeliveryRetentionProgress{}, limit, cutoff)
		candidates, err = r.scanAgentDeliveryDiscoveryCandidates(ctx, tx, query, args)
	}
	if err != nil {
		return nil, agentDeliveryDiscoveryError(agentDeliveryRetentionPhaseCompaction, err)
	}
	for index := range candidates {
		candidates[index].compactionSource = true
	}
	return candidates, nil
}

type agentDeliveryReceiptFrontier struct {
	StreamID          string `db:"stream_id"`
	ProjectedSequence int64  `db:"projected_sequence"`
	RetiredSequence   int64  `db:"retired_sequence"`
	Due               bool   `db:"due"`
}

// agentDeliveryReceiptFrontierQuery reads one ordered page of stream checkpoints
// and only the exact next position of each stream.
func agentDeliveryReceiptFrontierQuery(lastStreamID string, limit int, ageCutoff time.Time, replayEvents int) (string, []any) {
	return `WITH page AS MATERIALIZED (
	  SELECT stream_id, session_id, incarnation_id, harness_generation, projected_sequence, retired_sequence
	  FROM agent_delivery_cursors WHERE stream_id > ? ORDER BY stream_id LIMIT ?
	 )
	 SELECT page.stream_id, page.projected_sequence, page.retired_sequence,
	  COALESCE((SELECT CASE WHEN i.projected_at IS NOT NULL
	    AND i.session_id = page.session_id AND i.incarnation_id = page.incarnation_id
	    AND i.harness_generation = page.harness_generation
	    AND (i.projected_at <= ? OR i.sequence <= page.projected_sequence - ?) THEN 1 ELSE 0 END
	   FROM agent_delivery_inbox i
	   WHERE page.projected_sequence > page.retired_sequence
	    AND i.stream_id = page.stream_id AND i.sequence = page.retired_sequence + 1), 0) = 1 AS due
	 FROM page ORDER BY page.stream_id`, []any{lastStreamID, limit, ageCutoff, replayEvents}
}

func agentDeliveryReceiptRangeQuery(frontier agentDeliveryReceiptFrontier, limit int) (string, []any) {
	return agentDeliveryDiscoveryQuery(
		[]string{"i.stream_id = ?", "i.sequence > ?", "i.sequence <= ?"},
		[]any{frontier.StreamID, frontier.RetiredSequence, frontier.ProjectedSequence}, limit, "i.sequence",
	)
}

// selectAgentDeliveryReceiptCandidates visits streams in order and loads the
// expired range after each checkpoint. A long stream gets one share and is
// visited again after the sweep wraps.
func (r *Repository) selectAgentDeliveryReceiptCandidates(ctx context.Context, tx *sqlx.Tx, progress agentDeliveryRetentionProgress, limit int, ageCutoff time.Time, replayEvents int) ([]agentDeliveryRetentionCandidate, agentDeliveryReceiptVisit, error) {
	if limit <= 0 {
		return nil, agentDeliveryReceiptVisit{}, nil
	}
	var candidates []agentDeliveryRetentionCandidate
	visit := agentDeliveryReceiptVisit{visited: true, streamID: progress.lastStreamID}
	for visits := min(limit*agentDeliveryReceiptVisitsPerCandidate, agentDeliveryReceiptVisitLimit); visits > 0; {
		page := min(visits, agentDeliveryReceiptVisitPage)
		query, args := agentDeliveryReceiptFrontierQuery(visit.streamID, page, ageCutoff, replayEvents)
		var frontiers []agentDeliveryReceiptFrontier
		if err := tx.SelectContext(ctx, &frontiers, r.db.Rebind(query), args...); err != nil {
			return nil, visit, agentDeliveryDiscoveryError(agentDeliveryRetentionPhaseReceipts, err)
		}
		visits -= page
		for _, frontier := range frontiers {
			visit.streamID = frontier.StreamID
			if !frontier.Due {
				continue
			}
			query, args := agentDeliveryReceiptRangeQuery(frontier, limit-len(candidates))
			positions, err := r.scanAgentDeliveryDiscoveryCandidates(ctx, tx, query, args)
			if err != nil {
				return nil, visit, agentDeliveryDiscoveryError(agentDeliveryRetentionPhaseReceipts, err)
			}
			candidates = append(candidates, expiredAgentDeliveryPositions(frontier, positions, ageCutoff, int64(replayEvents))...)
			if len(candidates) >= limit {
				return candidates, visit, nil
			}
		}
		if len(frontiers) < page {
			visit.streamID = ""
			return candidates, visit, nil
		}
	}
	return candidates, visit, nil
}

// expiredAgentDeliveryPositions keeps the contiguous expired run that starts
// directly after the checkpoint.
func expiredAgentDeliveryPositions(frontier agentDeliveryReceiptFrontier, positions []agentDeliveryRetentionCandidate, ageCutoff time.Time, replayEvents int64) []agentDeliveryRetentionCandidate {
	window := agentDeliveryExpiryWindow{ageCutoff: ageCutoff, replayEvents: replayEvents}
	for index := range positions {
		position := &positions[index]
		position.projectedSequence = frontier.ProjectedSequence
		if position.event.Sequence != frontier.RetiredSequence+int64(index)+1 || !window.expired(position) {
			return positions[:index]
		}
	}
	return positions
}

func agentDeliveryDiscoveryError(source string, err error) error {
	return &repoerrors.AgentDeliveryDiscoveryError{Source: source, Err: err}
}

func agentDeliveryDiscoveryQuery(filters []string, args []any, limit int, order string) (string, []any) {
	query := `SELECT i.stream_id,i.sequence,i.session_id,i.projected_at
	 FROM agent_delivery_inbox i WHERE ` + strings.Join(filters, " AND ") + ` ORDER BY ` + order + ` LIMIT ?`
	return query, append(args, limit)
}

func (r *Repository) scanAgentDeliveryDiscoveryCandidates(ctx context.Context, tx *sqlx.Tx, query string, args []any) ([]agentDeliveryRetentionCandidate, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, fmt.Errorf("scan agent delivery discovery identities: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var candidates []agentDeliveryRetentionCandidate
	for rows.Next() {
		var candidate agentDeliveryRetentionCandidate
		if err := rows.Scan(&candidate.event.StreamID, &candidate.event.Sequence, &candidate.event.SessionID, &candidate.projectedAt); err != nil {
			return nil, fmt.Errorf("scan agent delivery discovery identity: %w", err)
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate agent delivery discovery identities: %w", err)
	}
	return candidates, nil
}

func (r *Repository) reloadAgentDeliverySelectedCandidates(ctx context.Context, tx *sqlx.Tx, selected []agentDeliveryRetentionCandidate, byteLimit int64, cutoff time.Time) ([]agentDeliveryRetentionCandidate, error) {
	if len(selected) == 0 {
		return nil, nil
	}
	if len(selected) > agentDeliveryRetentionCandidateLimit {
		return nil, fmt.Errorf("agent delivery locked reload exceeds candidate limit")
	}
	sources := agentDeliveryCandidateSources(selected)
	_, args := agentDeliverySelectedCandidateQuery(selected, byteLimit, cutoff)
	prepared, err := r.agentDeliveryReloadStatement()
	if err != nil {
		return nil, err
	}
	statement := tx.StmtxContext(ctx, prepared)
	defer func() { _ = statement.Close() }()
	rows, err := statement.QueryxContext(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("scan agent delivery retention candidates: %w", err)
	}
	candidates, err := scanAgentDeliveryRetentionCandidates(rows)
	applyAgentDeliveryCandidateSources(candidates, sources)
	return candidates, err
}

// reloadAgentDeliverySelectedCandidatesReadOnly reloads the selected receipts
// on the read-only pool without taking the writer connection. It uses the same
// proof query as the locked reload; only the prepared-statement cache is
// bypassed because that cache belongs to the writer handle.
func (r *Repository) reloadAgentDeliverySelectedCandidatesReadOnly(
	ctx context.Context,
	tx *sqlx.Tx,
	selected []agentDeliveryRetentionCandidate,
	byteLimit int64,
	cutoff time.Time,
) ([]agentDeliveryRetentionCandidate, error) {
	if len(selected) == 0 {
		return nil, nil
	}
	if len(selected) > agentDeliveryRetentionCandidateLimit {
		return nil, fmt.Errorf("agent delivery preflight reload exceeds candidate limit")
	}
	sources := agentDeliveryCandidateSources(selected)
	query, args := agentDeliverySelectedCandidateQuery(selected, byteLimit, cutoff)
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, fmt.Errorf("scan agent delivery retention candidates: %w", err)
	}
	candidates, err := scanAgentDeliveryRetentionCandidates(rows)
	applyAgentDeliveryCandidateSources(candidates, sources)
	return candidates, err
}

func agentDeliveryCandidateSources(selected []agentDeliveryRetentionCandidate) map[string]map[int64]bool {
	sources := make(map[string]map[int64]bool)
	for _, candidate := range selected {
		if sources[candidate.event.StreamID] == nil {
			sources[candidate.event.StreamID] = make(map[int64]bool)
		}
		sources[candidate.event.StreamID][candidate.event.Sequence] = candidate.compactionSource
	}
	return sources
}

func applyAgentDeliveryCandidateSources(candidates []agentDeliveryRetentionCandidate, sources map[string]map[int64]bool) {
	for index := range candidates {
		candidates[index].compactionSource = sources[candidates[index].event.StreamID][candidates[index].event.Sequence]
	}
}

var agentDeliveryLockedReloadQuery = func() string {
	values := strings.TrimSuffix(strings.Repeat("(?,?),", agentDeliveryRetentionCandidateLimit), ",")
	query, _ := agentDeliveryRetentionFilteredQuery([]string{"(i.stream_id,i.sequence) IN (" + values + ")"}, nil, 0, 0, time.Time{}, true)
	return query
}()

func agentDeliverySelectedCandidateQuery(selected []agentDeliveryRetentionCandidate, byteLimit int64, cutoff time.Time) (string, []any) {
	args := make([]any, 0, agentDeliveryRetentionCandidateLimit*2+9)
	for _, candidate := range selected {
		args = append(args, candidate.event.StreamID, candidate.event.Sequence)
	}
	for slot := len(selected); slot < agentDeliveryRetentionCandidateLimit; slot++ {
		args = append(args, nil, nil)
	}
	args = append(args, len(selected), cutoff, byteLimit, true, byteLimit, byteLimit, true, byteLimit, byteLimit)
	return agentDeliveryLockedReloadQuery, args
}

func advanceAgentDeliveryEventRetentionProgress(progress *agentDeliveryRetentionProgress, candidates []agentDeliveryRetentionCandidate, visit agentDeliveryReceiptVisit) {
	var latestCompaction *agentDeliveryRetentionCandidate
	for index := range candidates {
		candidate := &candidates[index]
		if !candidate.compactionSource {
			continue
		}
		if latestCompaction == nil || compactionCandidateAfter(candidate, latestCompaction) {
			latestCompaction = candidate
		}
	}
	if latestCompaction != nil {
		progress.lastCompactionAt = sql.NullTime{Time: latestCompaction.projectedAt.Time, Valid: true}
		progress.lastCompactionStreamID = latestCompaction.event.StreamID
		progress.lastCompactionSequence = latestCompaction.event.Sequence
	}
	if visit.visited {
		progress.lastStreamID = visit.streamID
		progress.lastSequence = 0
	}
	if progress.eventSweepPhase == agentDeliveryRetentionPhaseReceipts {
		progress.eventSweepPhase = agentDeliveryRetentionPhaseCompaction
	} else {
		progress.eventSweepPhase = agentDeliveryRetentionPhaseReceipts
	}
}

func compactionCandidateAfter(candidate, previous *agentDeliveryRetentionCandidate) bool {
	if !candidate.projectedAt.Time.Equal(previous.projectedAt.Time) {
		return candidate.projectedAt.Time.After(previous.projectedAt.Time)
	}
	return candidate.event.StreamID > previous.event.StreamID || (candidate.event.StreamID == previous.event.StreamID && candidate.event.Sequence > previous.event.Sequence)
}

// Only increasing persisted frontiers justify continuing a protected-only phase.
// Wrapping or changing sweep preference alone cannot keep a pass repeating.
func agentDeliveryDiscoveryAdvanced(previous agentDeliveryRetentionProgress, candidates []agentDeliveryRetentionCandidate, prompts []agentDeliveryPromptRetentionCandidate, visit agentDeliveryReceiptVisit) bool {
	next := previous
	advanceAgentDeliveryEventRetentionProgress(&next, candidates, visit)
	if next.lastStreamID > previous.lastStreamID {
		return true
	}
	if len(prompts) > 0 && prompts[len(prompts)-1].submissionID > previous.lastSubmissionID {
		return true
	}
	if !next.lastCompactionAt.Valid {
		return false
	}
	if !previous.lastCompactionAt.Valid {
		return true
	}
	return next.lastCompactionAt.Time.After(previous.lastCompactionAt.Time) ||
		(next.lastCompactionAt.Time.Equal(previous.lastCompactionAt.Time) &&
			(next.lastCompactionStreamID > previous.lastCompactionStreamID ||
				(next.lastCompactionStreamID == previous.lastCompactionStreamID && next.lastCompactionSequence > previous.lastCompactionSequence)))
}

func nextAgentDeliveryRetentionProgress(previous agentDeliveryRetentionProgress, candidates []agentDeliveryRetentionCandidate, prompts []agentDeliveryPromptRetentionCandidate, visit agentDeliveryReceiptVisit, promptWrapped bool) agentDeliveryRetentionProgress {
	progress := previous
	advanceAgentDeliveryEventRetentionProgress(&progress, candidates, visit)
	if len(prompts) > 0 {
		progress.lastSubmissionID = prompts[len(prompts)-1].submissionID
	} else if promptWrapped {
		progress.lastSubmissionID = ""
	}
	return progress
}

func agentDeliveryDiscoveryVector(p agentDeliveryRetentionProgress) models.AgentDeliveryRetentionDiscovery {
	return models.AgentDeliveryRetentionDiscovery{
		CompactionAt: p.lastCompactionAt.Time, CompactionValid: p.lastCompactionAt.Valid,
		CompactionStreamID: p.lastCompactionStreamID, CompactionSequence: p.lastCompactionSequence,
		ReceiptStreamID: p.lastStreamID, ReceiptSequence: p.lastSequence, SubmissionID: p.lastSubmissionID,
	}
}
