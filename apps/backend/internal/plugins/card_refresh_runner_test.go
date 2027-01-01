package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type cardRefreshRunnerTestDeps struct {
	mu       sync.Mutex
	author   Author
	busy     bool
	checkErr error
	sendErr  error
	checks   int
	sends    int
	lastText string
	sendFn   func(context.Context, string, string, string) error
}

func (d *cardRefreshRunnerTestDeps) Check(_ context.Context, taskID, sessionID string) (Author, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.checks++
	author := d.author
	author.TaskID, author.SessionID = taskID, sessionID
	return author, d.busy, d.checkErr
}

func (d *cardRefreshRunnerTestDeps) Send(ctx context.Context, taskID, sessionID, text string) error {
	d.mu.Lock()
	d.sends++
	d.lastText = text
	fn, sendErr := d.sendFn, d.sendErr
	d.mu.Unlock()
	if fn != nil {
		return fn(ctx, taskID, sessionID, text)
	}
	return sendErr
}

func (d *cardRefreshRunnerTestDeps) setCheck(busy bool, err error) {
	d.mu.Lock()
	d.busy, d.checkErr = busy, err
	d.mu.Unlock()
}

func (d *cardRefreshRunnerTestDeps) counts() (int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.checks, d.sends
}

func (d *cardRefreshRunnerTestDeps) sentText() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lastText
}

func setupDueCardRefresh(t *testing.T) (*CardStore, Author, string, time.Time) {
	t.Helper()
	store, _, author, id, fixed := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update the summary",
	})
	require.NoError(t, err)
	return store, author, id, *fixed
}

func newCardRefreshRunnerTestDeps(author Author) *cardRefreshRunnerTestDeps {
	return &cardRefreshRunnerTestDeps{author: author}
}

func TestCardRefreshRunDueSendsCompleteScheduledPrompt(t *testing.T) {
	store, author, id, start := setupDueCardRefresh(t)
	deps := newCardRefreshRunnerTestDeps(author)
	runAt := start.Add(31 * time.Minute)
	runner := NewCardRefreshRunner(store, deps)
	runner.RunDue(context.Background(), runAt)
	runner.waitSends()
	require.Equal(t, "Scheduled update of Home card \"Summary\" (id "+id+") at 2027-01-01T10:31:00Z.\n"+
		"Update the summary\n"+
		"Read it with read_home_card_data_kandev, then write with change_home_card_data_kandev.\n"+
		"Write even if nothing changed. Do not create, change or remove cards or tasks.", deps.sentText())
}

func TestCardRefreshRunDuePersistsBeforeSendAndRestartDoesNotResend(t *testing.T) {
	store, author, id, start := setupDueCardRefresh(t)
	deps := newCardRefreshRunnerTestDeps(author)
	type sendObservation struct {
		schedule cardRefreshTestSchedule
		err      error
	}
	sent := make(chan sendObservation, 1)
	deps.sendFn = func(context.Context, string, string, string) error {
		data, err := os.ReadFile(store.refreshPath(cardOwnerOf(author)))
		if err != nil {
			sent <- sendObservation{err: err}
			return nil
		}
		var file cardRefreshTestFile
		if err := json.Unmarshal(data, &file); err != nil {
			sent <- sendObservation{err: err}
			return nil
		}
		sent <- sendObservation{schedule: file.Cards[id]}
		return nil
	}
	runner := NewCardRefreshRunner(store, deps)
	runAt := start.Add(31 * time.Minute)
	runner.RunDue(context.Background(), runAt)
	select {
	case observation := <-sent:
		require.NoError(t, observation.err)
		require.NotNil(t, observation.schedule.SentAt, "the marker is durable before Send starts")
		require.Equal(t, start.Add(31*time.Minute), *observation.schedule.SentAt)
	case <-time.After(time.Second):
		t.Fatal("scheduled send did not start")
	}
	runner.waitSends()

	restarted := NewCardStore(filepath.Dir(store.dir), store.drafts, store.solo, nil)
	deps.setCheck(true, nil)
	NewCardRefreshRunner(restarted, deps).RunDue(context.Background(), runAt.Add(9*time.Minute))
	require.Eventually(t, func() bool {
		checks, _ := deps.counts()
		return checks == 2
	}, time.Second, time.Millisecond)
	_, sends := deps.counts()
	require.Equal(t, 1, sends, "a persisted marker is never sent again after restart")
	require.NotNil(t, readCardRefreshFile(t, restarted, author).Cards[id].SentAt)
}

func TestCardRefreshRunDueWaitsForIdleGraceAndTimesOutAtSixtyMinutes(t *testing.T) {
	store, author, id, start := setupDueCardRefresh(t)
	sentAt := start.Add(31 * time.Minute)
	updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
		schedule.SentAt = &sentAt
	})
	deps := newCardRefreshRunnerTestDeps(author)
	deps.setCheck(true, nil)
	runner := NewCardRefreshRunner(store, deps)

	runner.RunDue(context.Background(), sentAt.Add(3*time.Minute))
	require.Equal(t, 0, readCardRefreshFile(t, store, author).Cards[id].Failures,
		"a running chat is allowed to finish beyond the grace period")
	deps.setCheck(false, nil)
	runner.RunDue(context.Background(), sentAt.Add(time.Minute))
	schedule := readCardRefreshFile(t, store, author).Cards[id]
	require.NotNil(t, schedule.SentAt, "an idle chat still gets the full two-minute grace")
	failedAt := sentAt.Add(2 * time.Minute)
	runner.RunDue(context.Background(), failedAt)
	schedule = readCardRefreshFile(t, store, author).Cards[id]
	require.Nil(t, schedule.SentAt)
	require.Equal(t, 1, schedule.Failures)
	require.Equal(t, cardRefreshErrorNoUpdate, schedule.Error)
	require.Equal(t, failedAt.Add(30*time.Minute), schedule.NextAt,
		"nextAt is the next actual attempt, not the already-missed scheduled slot")

	// Busy chats cannot hold the marker past the hard maximum.
	sentAt = start.Add(90 * time.Minute)
	updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
		schedule.SentAt = &sentAt
		schedule.Failures = 0
		schedule.Error = ""
	})
	deps.setCheck(true, nil)
	runner.RunDue(context.Background(), sentAt.Add(60*time.Minute))
	schedule = readCardRefreshFile(t, store, author).Cards[id]
	require.Nil(t, schedule.SentAt)
	require.Equal(t, 1, schedule.Failures)
	require.Equal(t, cardRefreshErrorNoUpdate, schedule.Error)
	require.Equal(t, sentAt.Add(90*time.Minute), schedule.NextAt)
}

func TestCardRefreshRunDueDistinguishesTransientAndGoneChecks(t *testing.T) {
	store, author, id, start := setupDueCardRefresh(t)
	deps := newCardRefreshRunnerTestDeps(author)
	runner := NewCardRefreshRunner(store, deps)
	runAt := start.Add(31 * time.Minute)
	deps.setCheck(false, errors.New("database timeout"))
	runner.RunDue(context.Background(), runAt)
	schedule := readCardRefreshFile(t, store, author).Cards[id]
	require.False(t, schedule.Paused)
	require.Nil(t, schedule.SentAt)
	require.Equal(t, 0, schedule.Failures)

	deps.setCheck(false, ErrCardRefreshChatGone)
	runner.RunDue(context.Background(), runAt)
	schedule = readCardRefreshFile(t, store, author).Cards[id]
	require.True(t, schedule.Paused)
	require.Equal(t, cardRefreshPauseChatGone, schedule.PauseReason)

	_, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update the summary",
	})
	require.NoError(t, err)
	deps.setCheck(false, ErrCardRefreshAccessDenied)
	runner.RunDue(context.Background(), runAt)
	schedule = readCardRefreshFile(t, store, author).Cards[id]
	require.True(t, schedule.Paused)
	require.Equal(t, cardRefreshPauseChatGone, schedule.PauseReason)
}

func TestCardRefreshRunDueKeepsScheduleAcrossRemoveAndUndo(t *testing.T) {
	store, author, id, start := setupDueCardRefresh(t)
	state, err := store.State(author)
	require.NoError(t, err)
	removed := removeCard(t, store, author, "remove-refresh", id, state.Revision)
	deps := newCardRefreshRunnerTestDeps(author)
	runner := NewCardRefreshRunner(store, deps)
	runner.RunDue(context.Background(), start.Add(31*time.Minute))
	_, sends := deps.counts()
	require.Zero(t, sends)
	require.Contains(t, readCardRefreshFile(t, store, author).Cards, id,
		"undo can restore the card with its schedule intact")

	restored, err := store.Rollback(author, CardRollbackRequest{
		RequestID: "undo-refresh-remove", ID: id, BaseSelection: removed.Revision,
	})
	require.NoError(t, err)
	claim, _ := claimAndEnter(t, store, author, "browser", restored.Pending.Operation)
	_, err = store.Confirm(context.Background(), author, "browser", claim.Operation, claim.Handle)
	require.NoError(t, err)
	runner.RunDue(context.Background(), start.Add(32*time.Minute))
	runner.waitSends()
	_, sends = deps.counts()
	require.Equal(t, 1, sends)
}

func TestCardRefreshRunDueDeletesScheduleWhenCardJournalEntryIsGone(t *testing.T) {
	store, author, id, start := setupDueCardRefresh(t)
	store.mu.Lock()
	journalPath := store.journalPath(cardOwnerOf(author))
	data, err := os.ReadFile(journalPath)
	require.NoError(t, err)
	var journal cardJournal
	require.NoError(t, json.Unmarshal(data, &journal))
	journal.Cards = nil
	data, err = json.Marshal(journal)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(journalPath, data, 0o600))
	store.mu.Unlock()

	deps := newCardRefreshRunnerTestDeps(author)
	NewCardRefreshRunner(store, deps).RunDue(context.Background(), start.Add(31*time.Minute))
	require.NotContains(t, readCardRefreshFile(t, store, author).Cards, id)
	_, sends := deps.counts()
	require.Zero(t, sends)
}

func TestCardRefreshSendFailureCountsAndPausesAfterThree(t *testing.T) {
	store, author, id, start := setupDueCardRefresh(t)
	deps := newCardRefreshRunnerTestDeps(author)
	deps.sendErr = errors.New("send failed")
	runner := NewCardRefreshRunner(store, deps)
	for attempt := 1; attempt <= 3; attempt++ {
		runAt := start.Add(time.Duration(31+attempt*30) * time.Minute)
		updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
			schedule.NextAt = runAt
		})
		runner.RunDue(context.Background(), runAt)
		runner.waitSends()
		schedule := readCardRefreshFile(t, store, author).Cards[id]
		require.Equal(t, attempt, schedule.Failures)
		require.Equal(t, cardRefreshErrorSend, schedule.Error)
		require.Nil(t, schedule.SentAt)
		require.Equal(t, runAt.Add(30*time.Minute), schedule.NextAt,
			"a failed send schedules the next try from the attempt time")
	}
	schedule := readCardRefreshFile(t, store, author).Cards[id]
	require.True(t, schedule.Paused)
	require.Equal(t, cardRefreshPauseFailures, schedule.PauseReason)
}

func TestCardRefreshSendDoesNotHoldStoreLockAndStopJoins(t *testing.T) {
	store, author, id, _ := setupDueCardRefresh(t)
	entered, release, sendExited := make(chan struct{}), make(chan struct{}), make(chan struct{})
	deps := newCardRefreshRunnerTestDeps(author)
	deps.sendFn = func(ctx context.Context, _, _ string, _ string) error {
		close(entered)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			close(sendExited)
			return ctx.Err()
		}
	}
	// Make the first short ticker event see a due schedule.
	updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
		schedule.NextAt = time.Now().Add(-time.Minute)
	})
	current, err := store.ReadData(author, id)
	require.NoError(t, err)
	svc := &Service{cards: store}
	stop := svc.startCardRefresh(context.Background(), deps, time.Millisecond)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("scheduled send did not start")
	}
	writeDone := make(chan error, 1)
	go func() {
		_, err := store.ChangeData(author, CardDataChangeRequest{
			ID: id, Selection: current.Selection, Changed: current.Changed, Digest: current.Digest,
			Changes: []CardDataChange{{Key: "summary", Revision: 0, Value: []byte(`"fresh"`)}},
		})
		writeDone <- err
	}()
	select {
	case err := <-writeDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("chat write deadlocked behind the blocked send")
	}

	stopDone := make(chan error, 1)
	go func() { stopDone <- stop() }()
	select {
	case <-sendExited:
	case <-time.After(time.Second):
		t.Fatal("stop did not cancel the blocked send")
	}
	select {
	case err := <-stopDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("stop did not join the tick and send work")
	}
}
