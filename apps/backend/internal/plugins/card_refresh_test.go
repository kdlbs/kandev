package plugins

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type cardRefreshTestFile struct {
	Version         int                                `json:"version"`
	Owner           draftOwner                         `json:"owner"`
	DefaultTimezone string                             `json:"defaultTimezone"`
	Cards           map[string]cardRefreshTestSchedule `json:"cards"`
}

type cardRefreshTestSchedule struct {
	EveryMinutes int        `json:"everyMinutes"`
	DailyAt      string     `json:"dailyAt"`
	Timezone     string     `json:"timezone"`
	Instruction  string     `json:"instruction"`
	TaskID       string     `json:"taskId"`
	SessionID    string     `json:"sessionId"`
	NextAt       time.Time  `json:"nextAt"`
	SentAt       *time.Time `json:"sentAt"`
	UpdatedAt    *time.Time `json:"updatedAt"`
	Paused       bool       `json:"paused"`
	PauseReason  string     `json:"pauseReason"`
	Failures     int        `json:"failures"`
	Error        string     `json:"error"`
}

func cardRefreshFixture(t *testing.T, module []byte) (*CardStore, *fakeCardDrafts, Author, string, *time.Time) {
	t.Helper()
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("refresh-user", "refresh-workspace", false)
	now := time.Date(2027, time.January, 1, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	_, candidate, _ := publishCard(t, store, drafts, author, "refresh-card", "Summary", module, 0)
	return store, drafts, author, candidate.ID, &now
}

func refreshInterval(minutes int) *int { return &minutes }

func callCardRefresh(store *CardStore, author Author, request CardRefreshRequest) (CardState, error) {
	return store.SetRefresh(author, request)
}

func rememberCardRefreshTimezone(store *CardStore, author Author, timezone string) error {
	return store.SetDefaultTimezone(author, timezone)
}

func readCardRefreshFile(t *testing.T, store *CardStore, author Author) cardRefreshTestFile {
	t.Helper()
	path := filepath.Join(store.cardDir(cardOwnerOf(author)), "refresh.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var file cardRefreshTestFile
	require.NoError(t, json.Unmarshal(data, &file))
	return file
}

func cardRefreshViewJSON(t *testing.T, card CardView) map[string]json.RawMessage {
	t.Helper()
	data, err := json.Marshal(card)
	require.NoError(t, err)
	var view map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &view))
	return view
}

func updateCardRefreshForTest(
	t *testing.T, store *CardStore, author Author, id string, update func(*cardRefreshSchedule),
) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	file, err := store.loadRefresh(cardOwnerOf(author))
	require.NoError(t, err)
	schedule := file.Cards[id]
	update(&schedule)
	file.Cards[id] = schedule
	_, err = store.saveRefresh(file)
	require.NoError(t, err)
}

func TestCardRefreshSetPersistsTheResolvedTimezoneAndNextTime(t *testing.T) {
	store, _, author, id, now := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	require.NoError(t, rememberCardRefreshTimezone(store, author, "Europe/Lisbon"))
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Timezone: "America/New_York", Instruction: "Update the summary",
	})
	require.NoError(t, err)

	file := readCardRefreshFile(t, store, author)
	require.Equal(t, 1, file.Version)
	require.Equal(t, cardOwnerOf(author), file.Owner)
	require.Equal(t, "Europe/Lisbon", file.DefaultTimezone)
	schedule := file.Cards[id]
	require.Equal(t, "America/New_York", schedule.Timezone, "explicit timezone wins over the saved default")
	require.Equal(t, "Update the summary", schedule.Instruction)
	require.Equal(t, author.TaskID, schedule.TaskID)
	require.Equal(t, author.SessionID, schedule.SessionID)
	require.True(t, time.Date(2027, time.January, 1, 13, 0, 0, 0, time.UTC).Equal(schedule.NextAt))
	require.Equal(t, time.Date(2027, time.January, 1, 10, 0, 0, 0, time.UTC), *now)
}

func TestCardRefreshSetAcceptsCompiledLiveSavedCard(t *testing.T) {
	compiledModule, diagnostics := buildRecipeModule("card", []byte(
		`export default function MyCard() { return useSaved("summary", ""); }`,
	))
	require.Empty(t, diagnostics)
	store, _, author, id, _ := cardRefreshFixture(t, compiledModule)

	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update the summary",
	})

	require.NoError(t, err)
}

func TestCardRefreshSetDropsRemovedCardSchedulesBeforeApplyingLimit(t *testing.T) {
	drafts := newFakeCardDrafts()
	store, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	author := cardTestAuthor("refresh-user", "refresh-workspace", false)
	ids := []string{"scheduled-a", "scheduled-b", "scheduled-c", "scheduled-d"}
	for _, id := range ids {
		_, _, _ = publishCard(t, store, drafts, author, id, id, []byte("const note = useSaved('summary');"), 0)
	}
	for _, id := range ids[:3] {
		_, err := store.SetRefresh(author, CardRefreshRequest{
			ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
		})
		require.NoError(t, err)
	}

	state, err := store.State(author)
	require.NoError(t, err)
	removedCard, ok := cardByID(state, ids[0])
	require.True(t, ok)
	_, err = store.Remove(author, CardRemoveRequest{
		RequestID: "remove-scheduled-card", ID: ids[0], BaseSelection: removedCard.Revision,
	})
	require.NoError(t, err)

	_, err = store.SetRefresh(author, CardRefreshRequest{
		ID: ids[3], EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err, "a removed card's stale schedule is reclaimed before the three-schedule limit")
	file := readCardRefreshFile(t, store, author)
	require.NotContains(t, file.Cards, ids[0])
	require.Contains(t, file.Cards, ids[1])
	require.Contains(t, file.Cards, ids[2])
	require.Contains(t, file.Cards, ids[3])
	require.Len(t, file.Cards, 3)
}

func TestCardRefreshTimezoneDefaultAndWriteOnlyWhenChanged(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	writes := 0
	store.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		if string(step) == "refresh" {
			writes++
		}
		return nil
	}}
	require.NoError(t, rememberCardRefreshTimezone(store, author, "Europe/Lisbon"))
	require.NoError(t, rememberCardRefreshTimezone(store, author, "Europe/Lisbon"))
	require.Equal(t, 1, writes, "the same timezone does not rewrite refresh.json")

	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Instruction: "Update it",
	})
	require.NoError(t, err)
	require.Equal(t, "Europe/Lisbon", readCardRefreshFile(t, store, author).Cards[id].Timezone)
	require.NoError(t, rememberCardRefreshTimezone(store, author, "Europe/Paris"))
	require.Equal(t, 3, writes)
	require.Equal(t, "Europe/Paris", readCardRefreshFile(t, store, author).DefaultTimezone)
}

func TestCardRefreshSavedDataChangeSucceedsWhenUpdateMarkerCannotBeSaved(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update the summary",
	})
	require.NoError(t, err)
	store.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		if step == cardSaveRefresh {
			return errors.New("refresh file is not writable")
		}
		return nil
	}}

	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{
		ID: id, Changes: []CardDataChange{{Key: "summary", Revision: 0, Value: json.RawMessage(`"updated"`)}},
	})
	require.NoError(t, err, "saved card data is already durable when the optional refresh marker fails")

	data, err := readCardDataForTest(store, author, id)
	require.NoError(t, err)
	require.JSONEq(t, `"updated"`, string(data.Values["summary"].Value))
}

func TestCardRefreshDailyUsesServerTimezoneWhenNoUserDefaultExists(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Instruction: "Update it",
	})
	require.NoError(t, err)
	timezone := readCardRefreshFile(t, store, author).Cards[id].Timezone
	require.Equal(t, serverTimezoneName(), timezone)
	require.NotEqual(t, cardRefreshLocalTimezone, timezone,
		"agents need a real timezone name or UTC offset, not Go's generic Local label")
	require.NoError(t, validateRefreshTimezone(timezone, false))
	_, offset := time.Now().In(time.Local).Zone()
	if offset == 0 {
		require.Equal(t, cardRefreshFallbackUTC, timezone,
			"an unset UTC server timezone must be reported as UTC")
	}
}

func TestCardRefreshServerTimezoneFallbackUsesANameOrOffset(t *testing.T) {
	at := time.Date(2027, time.January, 1, 8, 0, 0, 0, time.UTC)
	require.Equal(t, "UTC", serverTimezoneNameFor(time.FixedZone(cardRefreshLocalTimezone, 0), at))
	require.Equal(t, "UTC+01:30", serverTimezoneNameFor(time.FixedZone(cardRefreshLocalTimezone, int(90*time.Minute/time.Second)), at))
	require.Equal(t, "UTC-05:00", serverTimezoneNameFor(time.FixedZone(cardRefreshLocalTimezone, int(-5*time.Hour/time.Second)), at))

	location, err := refreshLocation("UTC+01:30")
	require.NoError(t, err)
	_, offset := at.In(location).Zone()
	require.Equal(t, 90*60, offset, "stored offsets must remain usable for daily scheduling")

	named, err := time.LoadLocation("Europe/Lisbon")
	require.NoError(t, err)
	require.Equal(t, "Europe/Lisbon", serverTimezoneNameFor(named, at))
}

func TestCardRefreshFileReloadKeepsTheDefaultTimezone(t *testing.T) {
	store, _, author, id, now := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	require.NoError(t, rememberCardRefreshTimezone(store, author, "Europe/Lisbon"))
	reopened := NewCardStore(filepath.Dir(store.dir), store.drafts, store.solo, nil)
	reopened.now = func() time.Time { return *now }
	_, err := callCardRefresh(reopened, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Instruction: "Update it",
	})
	require.NoError(t, err)
	require.Equal(t, "Europe/Lisbon", readCardRefreshFile(t, reopened, author).Cards[id].Timezone)
}

func TestCardRefreshIntervalBoundsAndCardScheduleLimit(t *testing.T) {
	store, drafts, author, firstID, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	second := drafts.add(author, "refresh-card-2", 1, "Second", []byte("const note = useSaved('summary');"))
	third := drafts.add(author, "refresh-card-3", 1, "Third", []byte("const note = useSaved('summary');"))
	fourth := drafts.add(author, "refresh-card-4", 1, "Fourth", []byte("const note = useSaved('summary');"))
	for _, candidate := range []DraftCandidate{second, third, fourth} {
		state := applyCard(t, store, author, "apply-refresh-"+candidate.ID, candidate.ID, candidate.Revision, candidate.Digest, 0)
		claim, _ := claimAndEnter(t, store, author, "sess-1", state.Pending.Operation)
		_, err := store.Confirm(t.Context(), author, "sess-1", claim.Operation, claim.Handle)
		require.NoError(t, err)
	}

	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: firstID, EveryMinutes: refreshInterval(29), Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Contains(t, err.Error(), "30 minutes")

	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: firstID, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err)
	require.True(t, time.Date(2027, time.January, 1, 10, 30, 0, 0, time.UTC).Equal(readCardRefreshFile(t, store, author).Cards[firstID].NextAt))
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: second.ID, EveryMinutes: refreshInterval(1440), Instruction: "Update it",
	})
	require.NoError(t, err)
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: third.ID, EveryMinutes: refreshInterval(1441), Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: third.ID, EveryMinutes: refreshInterval(60), Instruction: "Update it",
	})
	require.NoError(t, err)
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: fourth.ID, EveryMinutes: refreshInterval(60), Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Contains(t, err.Error(), "3 scheduled cards")

	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: firstID, EveryMinutes: refreshInterval(60), Instruction: "Replace it",
	})
	require.NoError(t, err, "replacing an existing schedule does not use a fourth slot")
	_, err = callCardRefresh(store, author, CardRefreshRequest{ID: firstID, Off: true})
	require.NoError(t, err)
	require.NotContains(t, readCardRefreshFile(t, store, author).Cards, firstID)
}

func TestCardRefreshRejectsInvalidAndStaticScheduleRequests(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "8:00", Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(60), DailyAt: "08:00", Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(60), Timezone: "Europe/Lisbon", Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Timezone: "Mars/Olympus", Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Timezone: "Local", Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation, "Local is not an IANA timezone argument")
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Instruction: "   ",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	_, err = callCardRefresh(store, author, CardRefreshRequest{ID: id, Instruction: "Update it"})
	require.ErrorIs(t, err, ErrDraftValidation, "a schedule mode is required")
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(60), Instruction: strings.Repeat("x", 501),
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.ErrorIs(t, rememberCardRefreshTimezone(store, author, "Mars/Olympus"), ErrDraftValidation)

	staticStore, _, staticAuthor, staticID, _ := cardRefreshFixture(t, []byte("const title = 'useSaved';"))
	_, err = callCardRefresh(staticStore, staticAuthor, CardRefreshRequest{
		ID: staticID, EveryMinutes: refreshInterval(60), Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Contains(t, err.Error(), "task lists are already live")

	tasksModule, diags := buildRecipeModule("chat-tasks-card", []byte(`
export default function TasksCard() {
  return React.createElement(TasksFrame, {});
}
`))
	require.Empty(t, diags)
	tasksStore, _, tasksAuthor, tasksID, _ := cardRefreshFixture(t, tasksModule)
	_, err = callCardRefresh(tasksStore, tasksAuthor, CardRefreshRequest{
		ID: tasksID, EveryMinutes: refreshInterval(60), Instruction: "Update it",
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Contains(t, err.Error(), "task lists are already live")

	savedModule, diags := buildRecipeModule("chat-saved-card", []byte(`
export default function SavedCard() {
  const note = useSaved("summary");
  return React.createElement(Card, null, note.value);
}
`))
	require.Empty(t, diags)
	savedStore, _, savedAuthor, savedID, _ := cardRefreshFixture(t, savedModule)
	_, err = callCardRefresh(savedStore, savedAuthor, CardRefreshRequest{
		ID: savedID, EveryMinutes: refreshInterval(60), Instruction: "Update it",
	})
	require.NoError(t, err)
}

func TestCardRefreshUserPauseClearsInFlightSentAt(t *testing.T) {
	store, _, author, id, now := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err)
	sentAt := now.Add(30 * time.Minute)
	updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
		schedule.SentAt = &sentAt
	})

	state, err := store.ControlRefresh(author, id, cardRefreshActionPause)
	require.NoError(t, err)
	saved := readCardRefreshFile(t, store, author).Cards[id]
	require.True(t, saved.Paused)
	require.Equal(t, cardRefreshPauseUser, saved.PauseReason)
	require.Nil(t, saved.SentAt, "pausing while running must clear the in-flight marker")
	require.NotNil(t, state.Cards[0].Refresh)
	require.False(t, state.Cards[0].Refresh.Running)
	require.True(t, state.Cards[0].Refresh.Paused)
}

func TestCardRefreshDailyTimeFollowsDST(t *testing.T) {
	store, _, author, id, now := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	*now = time.Date(2027, time.March, 13, 12, 0, 0, 0, time.UTC)
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Timezone: "America/New_York", Instruction: "Update it",
	})
	require.NoError(t, err)
	first := readCardRefreshFile(t, store, author).Cards[id].NextAt
	require.True(t, time.Date(2027, time.March, 13, 13, 0, 0, 0, time.UTC).Equal(first))

	*now = first
	_, err = callCardRefresh(store, author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Timezone: "America/New_York", Instruction: "Update it",
	})
	require.NoError(t, err)
	second := readCardRefreshFile(t, store, author).Cards[id].NextAt
	require.True(t, time.Date(2027, time.March, 14, 12, 0, 0, 0, time.UTC).Equal(second))
	require.Equal(t, 23*time.Hour, second.Sub(first))
}

func TestCardRefreshCorruptFileCannotBeOverwritten(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	path := filepath.Join(store.cardDir(cardOwnerOf(author)), "refresh.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":99}`), 0o600))
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.ErrorIs(t, err, errCardStorage)
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	require.JSONEq(t, `{"version":99}`, string(data))
	state, stateErr := store.State(author)
	require.NoError(t, stateErr, "a corrupt refresh file does not prevent cards from loading")
	require.Len(t, state.Cards, 1)
}

func TestCardRefreshAtomicWriteFailureDoesNotPublishSchedule(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	store.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		if step == cardSaveRefresh {
			return errors.New("test write failure")
		}
		return nil
	}}
	_, err := callCardRefresh(store, author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.ErrorIs(t, err, errCardStorage)
	_, statErr := os.Stat(filepath.Join(store.cardDir(cardOwnerOf(author)), "refresh.json"))
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestCardRefreshStateExposesSafeRefreshMetadata(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	setState, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, DailyAt: "08:00", Timezone: "Europe/Lisbon", Instruction: "Private update prompt",
	})
	require.NoError(t, err)
	setCard, ok := cardByID(setState, id)
	require.True(t, ok)
	require.Contains(t, cardRefreshViewJSON(t, setCard), "refresh", "the tool result includes its new schedule")
	state, err := store.State(author)
	require.NoError(t, err)
	card, ok := cardByID(state, id)
	require.True(t, ok)
	wire := cardRefreshViewJSON(t, card)
	refreshData, ok := wire["refresh"]
	require.True(t, ok, "state includes the saved schedule")
	require.NotContains(t, string(refreshData), "Private update prompt")
	require.NotContains(t, string(refreshData), author.TaskID)
	require.NotContains(t, string(refreshData), author.SessionID)
	var refresh struct {
		DailyAt  string    `json:"dailyAt"`
		Timezone string    `json:"timezone"`
		NextAt   time.Time `json:"nextAt"`
		Running  bool      `json:"running"`
		Paused   bool      `json:"paused"`
	}
	require.NoError(t, json.Unmarshal(refreshData, &refresh))
	require.Equal(t, "08:00", refresh.DailyAt)
	require.Equal(t, "Europe/Lisbon", refresh.Timezone)
	require.False(t, refresh.Running)
	require.False(t, refresh.Paused)
}

func TestCardRefreshStateMapsRunningPauseAndFailure(t *testing.T) {
	store, _, author, id, now := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err)
	store.mu.Lock()
	file, err := store.loadRefresh(cardOwnerOf(author))
	require.NoError(t, err)
	schedule := file.Cards[id]
	schedule.SentAt, schedule.UpdatedAt = now, now
	schedule.Paused, schedule.PauseReason, schedule.Failures = true, cardRefreshPauseFailures, 3
	schedule.Error = cardRefreshErrorSend
	file.Cards[id] = schedule
	_, err = store.saveRefresh(file)
	store.mu.Unlock()
	require.NoError(t, err)

	state, err := store.State(author)
	require.NoError(t, err)
	card, ok := cardByID(state, id)
	require.True(t, ok)
	refreshData, ok := cardRefreshViewJSON(t, card)["refresh"]
	require.True(t, ok)
	var refresh struct {
		Running     bool       `json:"running"`
		Paused      bool       `json:"paused"`
		PauseReason string     `json:"pauseReason"`
		Error       string     `json:"error"`
		UpdatedAt   *time.Time `json:"updatedAt"`
	}
	require.NoError(t, json.Unmarshal(refreshData, &refresh))
	require.True(t, refresh.Running)
	require.True(t, refresh.Paused)
	require.Equal(t, cardRefreshPauseFailures, refresh.PauseReason)
	require.Equal(t, cardRefreshErrorSend, refresh.Error)
	require.NotNil(t, refresh.UpdatedAt)
}

func TestCardRefreshPausePreservesAutomaticPauseReasons(t *testing.T) {
	for _, reason := range []string{cardRefreshPauseChatGone, cardRefreshPauseFailures} {
		t.Run(reason, func(t *testing.T) {
			store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
			_, err := store.SetRefresh(author, CardRefreshRequest{
				ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
			})
			require.NoError(t, err)
			updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
				schedule.Paused = true
				schedule.PauseReason = reason
				if reason == cardRefreshPauseFailures {
					schedule.Failures = 3
					schedule.Error = cardRefreshErrorSend
				}
			})

			_, err = store.ControlRefresh(author, id, cardRefreshActionPause)
			require.NoError(t, err)
			schedule := readCardRefreshFile(t, store, author).Cards[id]
			require.True(t, schedule.Paused)
			require.Equal(t, reason, schedule.PauseReason)
		})
	}
}

func TestCardRefreshCannotResumeWhenChatIsGone(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err)
	updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
		schedule.Paused = true
		schedule.PauseReason = cardRefreshPauseChatGone
	})

	_, err = store.ControlRefresh(author, id, cardRefreshActionResume)
	require.ErrorIs(t, err, ErrCardRefreshChatGone)
	require.Contains(t, err.Error(), "chat is no longer available")
	schedule := readCardRefreshFile(t, store, author).Cards[id]
	require.True(t, schedule.Paused)
	require.Equal(t, cardRefreshPauseChatGone, schedule.PauseReason)
}

func TestCardRefreshResumeMovesPastNextTimeForward(t *testing.T) {
	store, _, author, id, start := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err)
	updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
		schedule.Paused = true
		schedule.PauseReason = cardRefreshPauseUser
	})
	resumeAt := start.Add(7 * 24 * time.Hour)
	store.now = func() time.Time { return resumeAt }

	_, err = store.ControlRefresh(author, id, cardRefreshActionResume)
	require.NoError(t, err)
	schedule := readCardRefreshFile(t, store, author).Cards[id]
	require.False(t, schedule.Paused)
	require.Equal(t, resumeAt.Add(30*time.Minute), schedule.NextAt)
}

func TestCardRefreshStateOmitsSchedulesWhenRefreshFileIsCorrupt(t *testing.T) {
	store, _, author, id, _ := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err)
	path := filepath.Join(store.cardDir(cardOwnerOf(author)), cardRefreshFileName)
	require.NoError(t, os.WriteFile(path, []byte(`{"version":99}`), 0o600))
	state, err := store.State(author)
	require.NoError(t, err, "card journal reads are independent from a corrupt refresh file")
	card, ok := cardByID(state, id)
	require.True(t, ok)
	require.NotContains(t, cardRefreshViewJSON(t, card), "refresh")
}

func TestCardRefreshChatWriteClearsPendingAndFailureState(t *testing.T) {
	store, _, author, id, now := cardRefreshFixture(t, []byte("const note = useSaved('summary');"))
	_, err := store.SetRefresh(author, CardRefreshRequest{
		ID: id, EveryMinutes: refreshInterval(30), Instruction: "Update it",
	})
	require.NoError(t, err)
	sentAt := now.Add(-time.Minute)
	updateCardRefreshForTest(t, store, author, id, func(schedule *cardRefreshSchedule) {
		schedule.SentAt, schedule.Failures, schedule.Error = &sentAt, 2, cardRefreshErrorSend
	})

	_, err = saveCardDataForTest(t, store, author, CardDataRequest{
		ID: id, Key: "summary.text", Value: json.RawMessage(`"browser edit"`), BaseRevision: 0,
	})
	require.NoError(t, err)
	schedule := readCardRefreshFile(t, store, author).Cards[id]
	require.Equal(t, &sentAt, schedule.SentAt, "browser data edits do not count as an update")
	require.Equal(t, 2, schedule.Failures)
	require.Equal(t, cardRefreshErrorSend, schedule.Error)
	require.Nil(t, schedule.UpdatedAt)

	_, err = changeCardDataForTest(t, store, author, CardDataChangeRequest{
		ID: id, Changes: []CardDataChange{{Key: "summary.text", Revision: 1, Value: json.RawMessage(`"chat edit"`)}},
	})
	require.NoError(t, err)
	schedule = readCardRefreshFile(t, store, author).Cards[id]
	require.Nil(t, schedule.SentAt)
	require.Zero(t, schedule.Failures)
	require.Empty(t, schedule.Error)
	require.NotNil(t, schedule.UpdatedAt)
	require.True(t, now.Equal(*schedule.UpdatedAt))
}
