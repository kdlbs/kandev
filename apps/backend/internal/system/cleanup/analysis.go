package cleanup

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

func (s *Service) stepAnalysis(ctx context.Context, id string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if !runningAnalysis(r.Operation, id) {
		return nil
	}
	op := *r.Operation
	if err := s.ensurePreviewSeen(ctx, &op); err != nil {
		return s.handleAnalysisPageError(ctx, id, err)
	}
	now := s.now()
	limits := PageLimits{MaxRows: s.opts.PageRows, MaxBytes: s.opts.PageBytes}
	page, active, err := s.readAnalysisPage(ctx, id, op, limits)
	if err != nil {
		return s.handleAnalysisPageError(ctx, id, err)
	}
	if !active || ctx.Err() != nil {
		return nil
	}
	if page.Next == op.Cursor && !page.Done {
		s.logFailure(ctx, "database cleanup analysis made no progress", nil)
		s.forgetPreview(id)
		return s.failAnalysis(ctx, id, "analysis_stalled")
	}
	var acceptedForCache []CandidateItem
	forgetCache := page.Done
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		current := r.Operation
		if !runningAnalysis(current, id) {
			return nil
		}
		if err := s.applyAnalysisPage(ctx, tx, current, page, now, &acceptedForCache, &forgetCache); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if current.ID != id || current.Generation != s.currentGeneration() {
			markAnalysisDatabaseChanged(current, now)
			forgetCache = true
			return deleteManifestTx(ctx, tx, id)
		}
		return nil
	})
	if err != nil {
		s.forgetPreview(id)
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	if len(acceptedForCache) > 0 {
		s.rememberPreviewSeen(id, acceptedForCache)
	}
	if forgetCache {
		s.forgetPreview(id)
	}
	return nil
}

func (s *Service) readAnalysisPage(
	ctx context.Context,
	id string,
	op Operation,
	limits PageLimits,
) (CandidatePage, bool, error) {
	upper := op.Upper
	started := time.Now()
	for attempt := 1; attempt <= analysisPageReadAttempts; attempt++ {
		if ctx.Err() != nil {
			return CandidatePage{}, false, nil
		}
		if attempt > 1 {
			active, err := s.analysisRetryAllowed(ctx, id, op.Generation)
			if err != nil || !active {
				return CandidatePage{}, false, err
			}
		}
		attemptLimits := analysisAttemptLimits(limits, attempt)
		page, err := s.opts.Candidates.PreviewPage(ctx, op.Selection, op.Cursor, upper, attemptLimits)
		if err != nil {
			return CandidatePage{}, false, err
		}
		if ctx.Err() != nil {
			return CandidatePage{}, false, nil
		}
		if !updateAnalysisUpperBounds(&upper, page.Upper) {
			return CandidatePage{}, false, s.failStalledAnalysis(ctx, id, op, attempt, started)
		}
		if page.Done || page.Next != op.Cursor {
			if page.Upper.SchemaVersion == 0 && upper.SchemaVersion != 0 {
				page.Upper = upper
			}
			return page, true, nil
		}
		if !slowAnalysisPageTimeout(page, op.Cursor) {
			return page, true, nil
		}
		if attempt == analysisPageReadAttempts {
			return CandidatePage{}, false, s.failStalledAnalysis(ctx, id, op, attempt, started)
		}
	}
	return CandidatePage{}, false, nil
}

func analysisAttemptLimits(limits PageLimits, attempt int) PageLimits {
	switch attempt {
	case 2:
		limits.MaxRows = min(limits.MaxRows, analysisRetryMaxRows)
	case 3:
		limits.MaxRows = min(limits.MaxRows, analysisFinalRetryMaxRows)
	}
	return limits
}

func updateAnalysisUpperBounds(upper *UpperBounds, pageUpper UpperBounds) bool {
	if pageUpper.SchemaVersion == 0 {
		return true
	}
	if upper.SchemaVersion == 0 {
		*upper = pageUpper
		return true
	}
	return pageUpper == *upper
}

func slowAnalysisPageTimeout(page CandidatePage, cursor Cursor) bool {
	return len(page.Items) == 0 && page.Next == cursor && !page.Done && page.Partial && page.LimitReached
}

func (s *Service) analysisRetryAllowed(ctx context.Context, id string, generation uint64) (bool, error) {
	if ctx.Err() != nil {
		return false, nil
	}
	if err := s.generationGuard(); err != nil {
		return false, err
	}
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return false, err
	}
	if !runningAnalysis(r.Operation, id) {
		return false, nil
	}
	if r.Operation.Generation != generation || s.currentGeneration() != generation {
		return false, s.failAnalysis(ctx, id, errorCodeDatabaseChanged)
	}
	return true, nil
}

func (s *Service) failStalledAnalysis(ctx context.Context, id string, op Operation, attempts int, started time.Time) error {
	if ctx.Err() != nil {
		return nil
	}
	s.logFailure(ctx, "database cleanup analysis stalled", fmt.Errorf(
		"category=%s attempts=%d elapsed=%s", analysisCategoryLabel(op), attempts, time.Since(started).Round(time.Millisecond),
	))
	return s.failAnalysis(ctx, id, "analysis_stalled")
}

func analysisCategoryLabel(op Operation) string {
	if op.Cursor.Category != "" && categoryEstimateIndex(op.Categories, op.Cursor.Category) >= 0 {
		return op.Cursor.Category
	}
	for _, category := range op.Categories {
		if category.Enabled {
			return category.ID
		}
	}
	return "unknown"
}

func runningAnalysis(op *Operation, id string) bool {
	return op != nil && op.ID == id && op.Kind == operationKindAnalysis && op.State == stateRunning
}

func (s *Service) handleAnalysisPageError(ctx context.Context, id string, err error) error {
	if ctx.Err() != nil {
		return nil
	}
	s.logFailure(ctx, "database cleanup analysis page failed", err)
	code := "analysis_failed"
	if strings.Contains(err.Error(), errorCodeDatabaseChanged) {
		code = errorCodeDatabaseChanged
	}
	s.forgetPreview(id)
	return s.failAnalysis(ctx, id, code)
}

func (s *Service) applyAnalysisPage(
	ctx context.Context,
	tx *sqlx.Tx,
	current *Operation,
	page CandidatePage,
	now time.Time,
	acceptedForCache *[]CandidateItem,
	forgetCache *bool,
) error {
	if current.Generation != s.currentGeneration() {
		markAnalysisDatabaseChanged(current, now)
		*forgetCache = true
		return deleteManifestTx(ctx, tx, current.ID)
	}
	manifest, err := ensureManifestHeaderTx(ctx, tx, current.ID, current.SelectionDigest, current.Generation, current.StartedAt)
	if err != nil {
		return err
	}
	if manifest.SelectionDigest != current.SelectionDigest ||
		manifest.Generation != current.Generation || manifest.Digest != current.ManifestDigest {
		return errManifestInvalid
	}
	s.mergeAnalysisPageMetadata(current, page)
	seen, err := s.previewSeenKeys(ctx, tx, current.ID, manifest)
	if err != nil {
		return err
	}
	accepted, err := appendAnalysisPageItems(ctx, tx, current, page, seen, manifest)
	if err != nil {
		return err
	}
	if len(accepted) > 0 {
		*acceptedForCache = accepted
	}
	current.ManifestDigest = manifest.Digest
	current.Cursor = page.Next
	current.UpdatedAt = now
	current.Coverage.Checked = current.Checked
	if page.Done {
		s.finalizeAnalysis(current, page, now)
	}
	recomputeSelectedBytes(current)
	return nil
}

func markAnalysisDatabaseChanged(current *Operation, now time.Time) {
	current.State = stateFailed
	current.Phase = stateFailed
	current.Error = errorCodeDatabaseChanged
	current.FinishedAt = &now
	current.UpdatedAt = now
	current.Partial = true
	current.Coverage.Complete = false
	current.Coverage.Partial = true
	current.Coverage.Reason = errorCodeDatabaseChanged
	current.Coverage.Checked = current.Checked
}

func (s *Service) mergeAnalysisPageMetadata(current *Operation, page CandidatePage) {
	if current.Upper.SchemaVersion == 0 && page.Upper.SchemaVersion != 0 {
		current.Upper = page.Upper
	}
	if page.Skipped != nil {
		if current.Skipped == nil {
			current.Skipped = map[string]int64{}
		}
		for reason, count := range page.Skipped {
			current.Skipped[reason] += count
		}
	}
	s.markUnavailableCategories(current, page.UnavailableCategories)
}

func appendAnalysisPageItems(
	ctx context.Context,
	tx *sqlx.Tx,
	current *Operation,
	page CandidatePage,
	seen map[string]struct{},
	manifest *Manifest,
) ([]CandidateItem, error) {
	added := map[string]struct{}{}
	accepted := acceptAnalysisPageItems(current, page.Items, seen, added)
	for _, group := range groupCandidatesByCategory(accepted) {
		_, header, err := appendManifestPageTx(ctx, tx, current.ID, group.category, group.items)
		if err != nil {
			return nil, err
		}
		manifest.Digest = header.Digest
	}
	return accepted, nil
}

type candidateGroup struct {
	category string
	items    []CandidateItem
}

func groupCandidatesByCategory(items []CandidateItem) []candidateGroup {
	groups := make([]candidateGroup, 0, 2)
	index := map[string]int{}
	for _, item := range items {
		position, exists := index[item.Category]
		if !exists {
			position = len(groups)
			index[item.Category] = position
			groups = append(groups, candidateGroup{category: item.Category})
		}
		groups[position].items = append(groups[position].items, item)
	}
	return groups
}

func (s *Service) markUnavailableCategories(op *Operation, unavailable map[string]string) {
	if len(unavailable) == 0 {
		return
	}
	for index := range op.Categories {
		est := &op.Categories[index]
		if reason, marked := unavailable[est.ID]; marked {
			est.Available = false
			est.Reason = reason
		}
	}
}

func acceptAnalysisPageItems(
	op *Operation,
	items []CandidateItem,
	seen map[string]struct{},
	added map[string]struct{},
) []CandidateItem {
	if op.Skipped == nil {
		op.Skipped = map[string]int64{}
	}
	for index := range op.Categories {
		if op.Categories[index].Skipped == nil {
			op.Categories[index].Skipped = map[string]int64{}
		}
	}
	accepted := make([]CandidateItem, 0, len(items))
	for _, item := range items {
		index := categoryEstimateIndex(op.Categories, item.Category)
		if index < 0 {
			op.Skipped["unexpected_category"]++
			continue
		}
		estimate := &op.Categories[index]
		if !estimate.Enabled {
			op.Skipped["disabled_category"]++
			continue
		}
		if item.Key == "" || item.Owner == "" {
			op.Skipped["invalid_candidate"]++
			continue
		}
		dedupe := item.Category + "\x00" + item.Key
		if _, exists := seen[dedupe]; exists {
			op.Skipped["duplicate"]++
			estimate.Skipped["duplicate"]++
			continue
		}
		if _, exists := added[dedupe]; exists {
			op.Skipped["duplicate"]++
			estimate.Skipped["duplicate"]++
			continue
		}
		added[dedupe] = struct{}{}
		accepted = append(accepted, item)
		op.Checked++
		estimate.Rows++
		estimate.LogicalBytes += max(0, item.Bytes)
		estimate.AllocatedBytes += max(0, item.AllocatedBytes)
		estimate.ExternalBytes += max(0, item.ExternalBytes)
	}
	return accepted
}

func categoryEstimateIndex(categories []CategoryEstimate, id string) int {
	for index := range categories {
		if categories[index].ID == id {
			return index
		}
	}
	return -1
}

func (s *Service) finalizeAnalysis(op *Operation, page CandidatePage, now time.Time) {
	unavailable := analysisHasUnavailable(op)
	partial := analysisPartial(op, page, unavailable)
	markAnalysisCompleteness(op, partial)
	op.Coverage.Complete = !partial
	op.Coverage.Partial = partial
	op.Coverage.Checked = op.Checked
	op.Coverage.LimitReached = page.LimitReached || op.LimitReached
	reason := analysisReason(op, page, unavailable)
	op.Coverage.Reason = reason
	op.State = stateSucceeded
	if partial {
		op.State = "partial"
	}
	op.Error = reason
	op.Phase = op.State
	op.FinishedAt = &now
}

func analysisHasUnavailable(op *Operation) bool {
	for _, estimate := range op.Categories {
		if !estimate.Available {
			return true
		}
	}
	return false
}

func analysisPartial(op *Operation, page CandidatePage, unavailable bool) bool {
	return page.Partial || page.LimitReached || unavailable || op.Partial || op.LimitReached ||
		op.Skipped[skipReasonEligibilityBudget] > 0
}

func markAnalysisCompleteness(op *Operation, partial bool) {
	for index := range op.Categories {
		if op.Categories[index].Available {
			op.Categories[index].Complete = !partial
		}
	}
}

func analysisReason(op *Operation, page CandidatePage, unavailable bool) string {
	switch {
	case unavailable:
		return "unsupported_category"
	case page.Partial:
		return "scan_limit"
	case page.LimitReached || op.LimitReached:
		return "work_budget"
	case op.Skipped[skipReasonEligibilityBudget] > 0:
		return skipReasonEligibilityBudget
	default:
		return ""
	}
}

func recomputeSelectedBytes(op *Operation) {
	var total int64
	for _, estimate := range op.Categories {
		if estimate.Enabled && estimate.Available {
			total += estimate.LogicalBytes
		}
	}
	op.SelectedBytes = total
}

func (s *Service) failAnalysis(ctx context.Context, id, code string) error {
	now := s.now()
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		current := r.Operation
		if current == nil || current.ID != id || current.Kind != operationKindAnalysis || current.State != stateRunning {
			return nil
		}
		current.Partial = true
		current.State = stateFailed
		current.Phase = stateFailed
		current.Error = code
		current.FinishedAt = &now
		current.UpdatedAt = now
		current.Coverage.Complete = false
		current.Coverage.Partial = true
		current.Coverage.Reason = code
		current.Coverage.Checked = current.Checked
		return deleteManifestTx(ctx, tx, id)
	})
	s.forgetPreview(id)
	return err
}
