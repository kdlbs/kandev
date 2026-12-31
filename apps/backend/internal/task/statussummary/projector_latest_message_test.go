package statussummary

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
)

// latestFakeLoader answers from the same message rows as the unread fixture.
type latestFakeLoader struct {
	db    *unreadFakeDB
	fail  bool
	calls int
}

func (l *latestFakeLoader) load(context.Context, string) (map[string]SessionLatestMessages, error) {
	l.calls++
	if l.fail {
		return nil, errors.New("latest message read failed")
	}
	l.db.mu.Lock()
	defer l.db.mu.Unlock()
	result := make(map[string]SessionLatestMessages)
	for sessionID, messages := range l.db.messages {
		for _, m := range messages {
			if found := LatestMessageFromSourceWithUpdatedAt(
				sessionID, m.id, m.authorType, m.messageType, m.content, m.metadata, m.createdAt, m.updatedAt); found != nil {
				result[sessionID] = result[sessionID].Observe(*found, m.messageType)
			}
		}
	}
	return result, nil
}

type latestFixture struct {
	db        *unreadFakeDB
	loader    *latestFakeLoader
	store     *projectorTestStore
	flushes   *manualFlushes
	pending   map[string]string
	projector *Projector
}

func newLatestFixture(enabled bool, hold time.Duration, sessions ...string) *latestFixture {
	db := newUnreadFakeDB(sessions...)
	f := &latestFixture{
		db: db, loader: &latestFakeLoader{db: db}, store: newProjectorTestStore(),
		flushes: &manualFlushes{}, pending: map[string]string{},
	}
	f.restart(enabled, hold)
	return f
}

// restart replaces the projector, as a backend restart does.
func (f *latestFixture) restart(enabled bool, hold time.Duration) {
	cfg := ProjectorConfig{
		Store:                   f.store,
		LoadSessionObservations: f.db.snapshot,
		LoadPendingActions: func(context.Context, string) (map[string]string, error) {
			return f.pending, nil
		},
		ResolveWorkspace:    func(context.Context, string) (string, error) { return unreadTestWorkspaceID, nil },
		Logger:              logger.Default(),
		RetryBackoff:        func(context.Context, int) error { return nil },
		UnreadRiseHold:      hold,
		ScheduleUnreadFlush: f.flushes.schedule,
	}
	if enabled {
		cfg.LoadLatestMessages = f.loader.load
	}
	f.projector = NewProjector(cfg)
}

func (f *latestFixture) preview() string {
	summary := f.store.summary(unreadTestTaskID)
	if summary == nil || summary.LatestMessage == nil {
		return ""
	}
	return summary.LatestMessage.Preview
}

func (f *latestFixture) assertPreview(t *testing.T, want string) {
	t.Helper()
	if got := f.preview(); got != want {
		t.Fatalf("latest_message preview = %q, want %q", got, want)
	}
}

// drop removes a stored message and returns its deletion payload.
func (f *latestFixture) drop(sessionID, id string) map[string]interface{} {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	kept := f.db.messages[sessionID][:0]
	for _, m := range f.db.messages[sessionID] {
		if m.id != id {
			kept = append(kept, m)
		}
	}
	f.db.messages[sessionID] = kept
	return map[string]interface{}{"task_id": unreadTestTaskID, "session_id": sessionID, "message_id": id}
}

func updated(data map[string]interface{}, content string) map[string]interface{} {
	next := make(map[string]interface{}, len(data))
	for key, value := range data {
		next[key] = value
	}
	next["content"] = content
	return next
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.4
func TestLatestMessageFollowsTheConversation(t *testing.T) {
	f := newLatestFixture(true, 0, "a")
	first := f.db.add("a", "m1", "message", "Looking at the tests", nil)
	handleUnreadEvent(t, f.projector, events.MessageAdded, first)
	f.assertPreview(t, "Looking at the tests")

	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "t1", "tool_execute", "go test ./...", nil))
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.addAuthored("a", "u1", messageTypeUser, "message", "thanks", nil))
	f.assertPreview(t, "Looking at the tests")

	second := f.db.add("a", "m2", "message", "All", nil)
	handleUnreadEvent(t, f.projector, events.MessageAdded, second)
	handleUnreadEvent(t, f.projector, events.MessageUpdated, updated(second, "All **green**"))
	f.assertPreview(t, "All green")

	// A late update of an older message must not come back.
	handleUnreadEvent(t, f.projector, events.MessageUpdated, updated(first, "Old text"))
	f.assertPreview(t, "All green")
	if f.loader.calls != 1 {
		t.Fatalf("read messages %d times, want once for the cold start", f.loader.calls)
	}
}

func TestLatestMessageIgnoresAnOlderUpdateForTheSameMessage(t *testing.T) {
	f := newLatestFixture(true, 0, "a")
	created := f.db.add("a", "m1", "message", "Draft", nil)
	handleUnreadEvent(t, f.projector, events.MessageAdded, created)
	createdAt := timeValue(created["created_at"])
	final := f.db.update("a", "m1", "Final answer", createdAt.Add(2*time.Second))
	handleUnreadEvent(t, f.projector, events.MessageUpdated, final)
	stale := updated(created, "Earlier answer")
	stale["updated_at"] = createdAt.Add(time.Second).Format(time.RFC3339Nano)
	handleUnreadEvent(t, f.projector, events.MessageUpdated, stale)
	f.assertPreview(t, "Final answer")

	f.restart(true, 0)
	handleUnreadEvent(t, f.projector, events.MessageUpdated, stale)
	f.assertPreview(t, "Final answer")
}

// An agent often writes a sentence before it asks. That sentence can be stored
// right after the question, and must not hide it.
// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.3
func TestLatestMessageShowsTheQuestionWhileItIsOpen(t *testing.T) {
	for name, introFirst := range map[string]bool{"text arrives after the question": false, "text arrives before the question": true} {
		t.Run(name, func(t *testing.T) {
			f := newLatestFixture(true, 0, "a")
			question := f.db.add("a", "q1", "clarification_request", "Which region?", map[string]interface{}{"pending_id": "p1"})
			intro := f.db.add("a", "m1", "message", "I have one question.", nil)
			if introFirst {
				handleUnreadEvent(t, f.projector, events.MessageAdded, intro)
			}
			f.pending = map[string]string{"a": pendingClarification}
			handleUnreadEvent(t, f.projector, events.MessageAdded, question)
			if !introFirst {
				handleUnreadEvent(t, f.projector, events.MessageAdded, intro)
			}
			f.assertPreview(t, "Which region?")

			f.restart(true, 0)
			handleUnreadEvent(t, f.projector, events.MessageUpdated, intro)
			f.assertPreview(t, "Which region?")

			f.pending = map[string]string{}
			answered := updated(question, "Which region?")
			answered["metadata"] = map[string]interface{}{"pending_id": "p1", "status": "answered"}
			handleUnreadEvent(t, f.projector, events.MessageUpdated, answered)
			f.assertPreview(t, "I have one question.")
			handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "m2", "message", "Using the west region.", nil))
			f.assertPreview(t, "Using the west region.")
		})
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.4
func TestLatestMessageFallsBackWhenItDisappears(t *testing.T) {
	f := newLatestFixture(true, time.Second, "a", "b")
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "m1", "message", "First", nil))
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "m2", "message", "Second", nil))
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("b", "m3", "message", "Third", nil))
	f.flushes.runAll()
	f.assertPreview(t, "Third")

	// A removal is written at once, also while changes are being held.
	f.db.remove("b")
	handleUnreadEvent(t, f.projector, events.SessionRemoved, map[string]interface{}{"task_id": unreadTestTaskID, "session_id": "b"})
	f.assertPreview(t, "Second")
	handleUnreadEvent(t, f.projector, events.MessageDeleted, f.drop("a", "m2"))
	f.assertPreview(t, "First")

	// If the message before it cannot be read, the deleted text still goes.
	f.loader.fail = true
	handleUnreadEvent(t, f.projector, events.MessageDeleted, f.drop("a", "m1"))
	f.assertPreview(t, "")
}

func TestLatestMessageDoesNotReturnAfterItsSessionIsRemoved(t *testing.T) {
	f := newLatestFixture(true, 0, "a")
	message := f.db.add("a", "m1", "message", "Before removal", nil)
	handleUnreadEvent(t, f.projector, events.MessageAdded, message)
	f.db.remove("a")
	handleUnreadEvent(t, f.projector, events.SessionRemoved, map[string]interface{}{
		"task_id": unreadTestTaskID, "session_id": "a",
	})
	f.assertPreview(t, "")

	late := updated(message, "Late update after removal")
	handleUnreadEvent(t, f.projector, events.MessageUpdated, late)
	f.assertPreview(t, "")
}

func TestLatestMessageDoesNotRestoreARemovedSessionAfterRestart(t *testing.T) {
	f := newLatestFixture(true, 0, "a")
	message := f.db.add("a", "m1", "message", "Before removal", nil)
	handleUnreadEvent(t, f.projector, events.MessageAdded, message)
	f.db.remove("a")
	f.restart(true, 0)

	late := updated(message, "Late update after restart")
	handleUnreadEvent(t, f.projector, events.MessageUpdated, late)
	f.assertPreview(t, "")
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.3
func TestLatestMessageBelongsToTheSessionThatAsks(t *testing.T) {
	f := newLatestFixture(true, 0, "asking", "busy")
	f.pending["asking"] = pendingClarification
	handleUnreadEvent(t, f.projector, events.MessageAdded,
		f.db.add("asking", "q1", messageTypeClarificationRequest, "Which region?", map[string]interface{}{"question_index": 0}))
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("busy", "m1", "message", "Still building", nil))
	f.assertPreview(t, "Which region?")

	delete(f.pending, "asking")
	handleUnreadEvent(t, f.projector, events.ClarificationAnswered,
		map[string]interface{}{"task_id": unreadTestTaskID, "session_id": "asking"})
	f.assertPreview(t, "Still building")
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.9
func TestLatestMessageGroupsStreamedUpdates(t *testing.T) {
	f := newLatestFixture(true, time.Second, "a")
	touchSession(t, f.projector, "a")
	revision := storedRevision(t, f.store)
	message := f.db.add("a", "m1", "message", "I", nil)
	handleUnreadEvent(t, f.projector, events.MessageAdded, message)
	for _, text := range []string{"I am", "I am done", "I am done with it"} {
		handleUnreadEvent(t, f.projector, events.MessageUpdated, updated(message, text))
	}
	if got := storedRevision(t, f.store); got != revision {
		t.Fatalf("streaming wrote revision %d, want %d until the hold ends", got, revision)
	}
	if ran := f.flushes.runAll(); ran != 1 {
		t.Fatalf("scheduled %d writes, want one", ran)
	}
	f.assertPreview(t, "I am done with it")
	if got := storedRevision(t, f.store); got != revision+1 {
		t.Fatalf("flush left revision %d, want %d", got, revision+1)
	}

	// Any other change takes the held text with it.
	handleUnreadEvent(t, f.projector, events.MessageUpdated, updated(message, "Finished"))
	f.assertPreview(t, "I am done with it")
	handleUnreadEvent(t, f.projector, events.TaskUpdated, map[string]interface{}{
		"task_id": unreadTestTaskID, "primary_session_id": "a", "primary_session_state": "COMPLETED",
	})
	f.assertPreview(t, "Finished")
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.5
func TestLatestMessageSurvivesARestart(t *testing.T) {
	f := newLatestFixture(true, 0, "a")
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "m1", "message", "Before", nil))
	f.db.add("a", "m2", "message", "Written while stopping", nil)

	f.restart(true, 0)
	touchSession(t, f.projector, "a")
	f.assertPreview(t, "Written while stopping")

	// A failed read keeps the stored preview and is repeated by the next message.
	f.restart(true, 0)
	f.loader.fail = true
	touchSession(t, f.projector, "a")
	f.assertPreview(t, "Written while stopping")
	f.loader.fail = false
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "m3", "message", "After", nil))
	f.assertPreview(t, "After")
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.1
func TestLatestMessageStaysOutOfTheSummaryWhenTurnedOff(t *testing.T) {
	f := newLatestFixture(false, 0, "a")
	touchSession(t, f.projector, "a")
	message := f.db.add("a", "m1", "message", "Private text", nil)
	handleUnreadEvent(t, f.projector, events.MessageAdded, message)
	handleUnreadEvent(t, f.projector, events.MessageUpdated, updated(message, "More private text"))
	touchSession(t, f.projector, "a")
	f.assertPreview(t, "")
	if f.loader.calls != 0 {
		t.Fatalf("read messages %d times while turned off", f.loader.calls)
	}
}

func TestLatestMessageOfALosingWriteIsReadAgain(t *testing.T) {
	f := newLatestFixture(true, 0, "a")
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "m1", "message", "One", nil))
	winner := *f.store.summary(unreadTestTaskID)
	winner.Revision += 5
	winner.QueuedPromptCount = 2
	if accepted, err := f.store.CompareAndUpdateTaskStatusSummary(context.Background(), &StoredTaskStatusSummary{
		TaskID: unreadTestTaskID, WorkspaceID: unreadTestWorkspaceID, Summary: winner,
	}); err != nil || !accepted {
		t.Fatalf("store competing summary: %v %v", accepted, err)
	}
	handleUnreadEvent(t, f.projector, events.MessageAdded, f.db.add("a", "m2", "message", "Two", nil))
	f.assertPreview(t, "Two")
	if got := f.store.summary(unreadTestTaskID).QueuedPromptCount; got != 2 {
		t.Fatalf("queued prompts = %d, want the competing value 2", got)
	}
}
