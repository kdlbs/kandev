package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"
)

const (
	cardRefreshTickInterval  = time.Minute
	cardRefreshNoUpdateGrace = 2 * time.Minute
	cardRefreshNoUpdateLimit = 60 * time.Minute
	cardRefreshSendStopWait  = 5 * time.Second
)

var (
	ErrCardRefreshAccessDenied = errors.New("card refresh access is denied")
	ErrCardRefreshHomeHidden   = errors.New("home cards are not visible in this workspace")
)

// CardRefreshChecker verifies the stored chat and reports whether it is running
// or starting. Other check errors are transient and leave the schedule alone.
type CardRefreshChecker interface {
	Check(ctx context.Context, taskID, sessionID string) (author Author, busy bool, err error)
}

// CardRefreshSender sends one scheduled prompt to the stored chat.
type CardRefreshSender interface {
	Send(ctx context.Context, taskID, sessionID, text string) error
}

// CardRefreshDeps is the pair of checker and sender dependencies for a runner.
type CardRefreshDeps interface {
	CardRefreshChecker
	CardRefreshSender
}

type cardRefreshCandidate struct {
	owner    draftOwner
	id       string
	schedule cardRefreshSchedule
}

type cardRefreshChat struct {
	taskID    string
	sessionID string
}

// CardRefreshRunner sends due prompts and owns any sends it starts.
type CardRefreshRunner struct {
	store *CardStore
	deps  CardRefreshDeps
	sends sync.WaitGroup
}

// NewCardRefreshRunner creates a runner for one card store.
func NewCardRefreshRunner(store *CardStore, deps CardRefreshDeps) *CardRefreshRunner {
	return &CardRefreshRunner{store: store, deps: deps}
}

// RunDue checks and starts all schedules that are due at now. A due marker is
// persisted before Send starts, so a process restart cannot resend it.
//
//nolint:cyclop // Coordinates due selection, chat dedup, busy checks, and marker persistence.
func (r *CardRefreshRunner) RunDue(ctx context.Context, now time.Time) {
	if r == nil || r.store == nil || r.deps == nil || ctx.Err() != nil {
		return
	}
	candidates := r.dueCandidates(now)
	active := make(map[cardRefreshChat]cardRefreshCandidate)
	for _, candidate := range candidates {
		if candidate.schedule.SentAt == nil {
			continue
		}
		chat := cardRefreshChat{taskID: candidate.schedule.TaskID, sessionID: candidate.schedule.SessionID}
		current, exists := active[chat]
		if !exists || candidate.schedule.SentAt.Before(*current.schedule.SentAt) {
			active[chat] = candidate
		}
	}
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return
		}
		chat := cardRefreshChat{taskID: candidate.schedule.TaskID, sessionID: candidate.schedule.SessionID}
		if current, exists := active[chat]; exists && current.id != candidate.id {
			continue
		}
		if err := r.store.requireSolo(ctx); err != nil {
			continue
		}
		author, busy, err := r.deps.Check(ctx, candidate.schedule.TaskID, candidate.schedule.SessionID)
		if err != nil {
			if errors.Is(err, ErrCardRefreshHomeHidden) {
				continue
			}
			if errors.Is(err, ErrCardRefreshChatGone) || errors.Is(err, ErrCardRefreshAccessDenied) {
				r.pauseChatGone(candidate)
			} else if ctx.Err() == nil {
				slog.Error("card refresh chat check failed; will retry next tick", "error", err)
			}
			continue
		}
		if !cardRefreshAuthorMatches(author, candidate) {
			r.pauseChatGone(candidate)
			continue
		}
		if r.handleCheckedCandidate(ctx, candidate, busy, now) {
			active[chat] = candidate
		}
	}
}

func cardRefreshAuthorMatches(author Author, candidate cardRefreshCandidate) bool {
	return cardOwnerOf(author) == candidate.owner &&
		author.TaskID == candidate.schedule.TaskID && author.SessionID == candidate.schedule.SessionID
}

func (r *CardRefreshRunner) dueCandidates(now time.Time) []cardRefreshCandidate {
	store := r.store
	store.mu.Lock()
	defer store.mu.Unlock()

	directories, err := os.ReadDir(store.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		slog.Error("card refresh schedule directory cannot be read", "error", err)
		return nil
	}
	var candidates []cardRefreshCandidate
	for _, directory := range directories {
		candidates = append(candidates, r.ownerCandidatesLocked(directory, now)...)
	}
	return candidates
}

func (r *CardRefreshRunner) ownerCandidatesLocked(directory os.DirEntry, now time.Time) []cardRefreshCandidate {
	store := r.store
	if !directory.IsDir() {
		return nil
	}
	path := filepath.Join(store.dir, directory.Name(), cardRefreshFileName)
	file, err := readCardRefreshFileForOwner(path, store.cardDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		r.logRefreshScanError(directory.Name(), err)
		return nil
	}
	if len(file.Cards) == 0 {
		return nil
	}
	var first cardRefreshSchedule
	for _, first = range file.Cards {
		break
	}
	record, err := store.load(refreshOwnerAuthor(file.Owner, first))
	if err != nil {
		slog.Error("card refresh journal cannot be read", "owner", directory.Name(), "error", err)
		return nil
	}
	return r.recordCandidatesLocked(record, now)
}

func readCardRefreshFileForOwner(path string, ownerPath func(draftOwner) string) (cardRefreshFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return cardRefreshFile{}, err
	}
	var file cardRefreshFile
	if json.Unmarshal(data, &file) != nil || validateCardRefreshFile(file, file.Owner) != nil ||
		ownerPath(file.Owner) != filepath.Dir(path) {
		return cardRefreshFile{}, errors.New("card refresh file is invalid")
	}
	return file, nil
}

func (r *CardRefreshRunner) recordCandidatesLocked(record *cardRecord, now time.Time) []cardRefreshCandidate {
	record.ensureEntries()
	var candidates []cardRefreshCandidate
	removed := false
	for id, schedule := range record.refreshes {
		if !r.refreshEntryCanRunLocked(record, id) {
			if record.findEntryByID(id) < 0 {
				removed = true
			}
			continue
		}
		if schedule.SentAt != nil || (!schedule.Paused && !schedule.NextAt.After(now)) {
			candidates = append(candidates, cardRefreshCandidate{owner: record.Owner, id: id, schedule: schedule})
		}
	}
	if removed {
		r.persistRefreshLocked(record)
	}
	return candidates
}

func (r *CardRefreshRunner) logRefreshScanError(directory string, err error) {
	if r.store.refreshReadErrors == nil {
		r.store.refreshReadErrors = make(map[string]struct{})
	}
	if _, logged := r.store.refreshReadErrors[directory]; logged {
		return
	}
	r.store.refreshReadErrors[directory] = struct{}{}
	slog.Error("card refresh file cannot be read or is invalid", "owner", directory, "error", err)
}

func (r *CardRefreshRunner) refreshEntryCanRunLocked(record *cardRecord, id string) bool {
	index := record.findEntryByID(id)
	if index < 0 {
		delete(record.refreshes, id)
		return false
	}
	entry := record.entries[index]
	return entry.Current != nil && entry.Pending == nil
}

func refreshOwnerAuthor(owner draftOwner, schedule cardRefreshSchedule) Author {
	return Author{
		UserID: owner.UserID, Synthetic: owner.Synthetic, WorkspaceID: owner.WorkspaceID,
		TaskID: schedule.TaskID, SessionID: schedule.SessionID,
	}
}

func refreshFileForRecord(record *cardRecord) cardRefreshFile {
	return cardRefreshFile{
		Version: cardRefreshVersion, Owner: record.Owner,
		DefaultTimezone: record.defaultTimezone, Cards: record.refreshes,
	}
}

func (r *CardRefreshRunner) handleCheckedCandidate(
	ctx context.Context, candidate cardRefreshCandidate, busy bool, now time.Time,
) bool {
	store := r.store
	store.mu.Lock()
	record, err := store.load(refreshOwnerAuthor(candidate.owner, candidate.schedule))
	if err != nil {
		store.mu.Unlock()
		slog.Error("card refresh journal cannot be read", "owner", filepath.Base(store.cardDir(candidate.owner)), "error", err)
		return false
	}
	current, exists := record.refreshes[candidate.id]
	if !exists || !reflect.DeepEqual(current, candidate.schedule) {
		store.mu.Unlock()
		return false
	}
	schedule, send := r.processCheckedCandidateLocked(record, candidate.id, current, busy, now)
	title := ""
	if send {
		index := record.findEntryByID(candidate.id)
		if index >= 0 && record.entries[index].Current != nil {
			title = record.entries[index].Current.Title
		}
	}
	store.mu.Unlock()
	if send {
		r.startSend(ctx, candidate, schedule, title, now)
	}
	return send
}

func (r *CardRefreshRunner) processCheckedCandidateLocked(
	record *cardRecord, id string, current cardRefreshSchedule, busy bool, now time.Time,
) (cardRefreshSchedule, bool) {
	if !r.refreshEntryCanRunLocked(record, id) {
		r.persistRefreshLocked(record)
		return cardRefreshSchedule{}, false
	}
	if current.SentAt != nil {
		r.handleSentMarkerLocked(record, id, current, busy, now)
		return cardRefreshSchedule{}, false
	}
	if current.Paused || current.NextAt.After(now) || busy {
		return cardRefreshSchedule{}, false
	}
	return r.markRefreshDueLocked(record, id, current, now)
}

func (r *CardRefreshRunner) handleSentMarkerLocked(
	record *cardRecord, id string, current cardRefreshSchedule, busy bool, now time.Time,
) {
	age := now.Sub(*current.SentAt)
	if age >= 0 && age < cardRefreshNoUpdateLimit && (busy || age < cardRefreshNoUpdateGrace) {
		return
	}
	failureAt := now
	if age < 0 {
		failureAt = *current.SentAt
	}
	r.failRefreshLocked(record, id, current, cardRefreshErrorNoUpdate, failureAt)
}

func (r *CardRefreshRunner) markRefreshDueLocked(
	record *cardRecord, id string, current cardRefreshSchedule, now time.Time,
) (cardRefreshSchedule, bool) {
	nextAt, err := nextRefresh(current, now)
	if err != nil {
		slog.Error("card refresh next time cannot be calculated", "owner", filepath.Base(r.store.cardDir(record.Owner)), "error", err)
		return cardRefreshSchedule{}, false
	}
	current.SentAt = &now
	current.NextAt = nextAt
	record.refreshes[id] = current
	if !r.persistRefreshLocked(record) {
		return cardRefreshSchedule{}, false
	}
	return current, true
}

// persistRefreshLocked persists a fresh map so a failed atomic write cannot
// leave the in-memory view ahead of disk. The caller owns CardStore.mu.
func (r *CardRefreshRunner) persistRefreshLocked(record *cardRecord) bool {
	store := r.store
	file := refreshFileForRecord(record)
	changed, err := store.saveRefresh(file)
	if err != nil {
		slog.Error("card refresh schedule cannot be saved", "owner", filepath.Base(store.cardDir(record.Owner)), "error", err)
		return false
	}
	applyRefreshFile(record, file)
	if changed {
		store.notify()
	}
	return true
}

func (r *CardRefreshRunner) pauseChatGone(candidate cardRefreshCandidate) {
	store := r.store
	store.mu.Lock()
	defer store.mu.Unlock()
	record, err := store.load(refreshOwnerAuthor(candidate.owner, candidate.schedule))
	if err != nil {
		slog.Error("card refresh journal cannot be read", "owner", filepath.Base(store.cardDir(candidate.owner)), "error", err)
		return
	}
	current, exists := record.refreshes[candidate.id]
	if !exists || !reflect.DeepEqual(current, candidate.schedule) {
		return
	}
	index := record.findEntryByID(candidate.id)
	if index < 0 {
		delete(record.refreshes, candidate.id)
		r.persistRefreshLocked(record)
		return
	}
	entry := record.entries[index]
	if entry.Current == nil || entry.Pending != nil {
		return
	}
	current.SentAt = nil
	current.Paused = true
	current.PauseReason = cardRefreshPauseChatGone
	record.refreshes[candidate.id] = current
	r.persistRefreshLocked(record)
}

func (r *CardRefreshRunner) failRefreshLocked(
	record *cardRecord, id string, current cardRefreshSchedule, failure string, now time.Time,
) {
	current.SentAt = nil
	if next, err := nextRefresh(current, now); err == nil {
		current.NextAt = next
	} else {
		slog.Error("card refresh retry time cannot be calculated", "owner", filepath.Base(r.store.cardDir(record.Owner)), "error", err)
	}
	current.Failures++
	current.Error = failure
	if current.Failures >= 3 && current.PauseReason != cardRefreshPauseUser && current.PauseReason != cardRefreshPauseChatGone {
		current.Paused = true
		current.PauseReason = cardRefreshPauseFailures
	}
	record.refreshes[id] = current
	r.persistRefreshLocked(record)
}

func (r *CardRefreshRunner) startSend(
	ctx context.Context, candidate cardRefreshCandidate, schedule cardRefreshSchedule, title string, marker time.Time,
) {
	r.sends.Add(1)
	go func() {
		defer r.sends.Done()
		message := cardRefreshPrompt(title, candidate.id, marker, schedule.Instruction)
		err := r.deps.Send(ctx, schedule.TaskID, schedule.SessionID, message)
		if err != nil && ctx.Err() == nil {
			r.recordSendFailure(candidate, marker, err)
		}
	}()
}

func cardRefreshPrompt(title, id string, at time.Time, instruction string) string {
	return fmt.Sprintf(
		"Scheduled update of Home card %q (id %s) at %s.\n%s\n"+
			"Read it with read_home_card_data_kandev, then write with change_home_card_data_kandev.\n"+
			"Write even if nothing changed. Do not create, change or remove cards or tasks.",
		title, id, at.Format(time.RFC3339), instruction,
	)
}

func (r *CardRefreshRunner) recordSendFailure(candidate cardRefreshCandidate, marker time.Time, sendErr error) {
	store := r.store
	store.mu.Lock()
	defer store.mu.Unlock()
	record, err := store.load(refreshOwnerAuthor(candidate.owner, candidate.schedule))
	if err != nil {
		slog.Error("card refresh journal cannot be read after send failure", "error", err)
		return
	}
	current, exists := record.refreshes[candidate.id]
	if !exists || current.SentAt == nil || !current.SentAt.Equal(marker) {
		return
	}
	failureAt := store.now()
	if failureAt.Before(marker) {
		failureAt = marker
	}
	r.failRefreshLocked(record, candidate.id, current, cardRefreshErrorSend, failureAt)
	slog.Error("card refresh prompt could not be sent", "error", sendErr)
}

func (r *CardRefreshRunner) waitSends() {
	r.sends.Wait()
}

func (r *CardRefreshRunner) waitSendsFor(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		r.sends.Wait()
		close(done)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

// StartCardRefresh starts the production 60-second ticker. Calling the
// returned function cancels the ticker and joins it and every send it started.
func (s *Service) StartCardRefresh(ctx context.Context, deps CardRefreshDeps) (stop func() error) {
	return s.startCardRefresh(ctx, deps, cardRefreshTickInterval)
}

func (s *Service) startCardRefresh(ctx context.Context, deps CardRefreshDeps, interval time.Duration) func() error {
	if ctx == nil {
		ctx = context.Background()
	}
	if s == nil || s.cards == nil || deps == nil || interval <= 0 {
		return func() error { return nil }
	}
	runner := NewCardRefreshRunner(s.cards, deps)
	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-loopCtx.Done():
				return
			case now := <-ticker.C:
				runner.RunDue(loopCtx, now)
			}
		}
	}()
	var once sync.Once
	return func() error {
		once.Do(cancel)
		<-done
		if !runner.waitSendsFor(cardRefreshSendStopWait) {
			slog.Warn("card refresh sends did not stop before shutdown timeout")
		}
		return nil
	}
}
