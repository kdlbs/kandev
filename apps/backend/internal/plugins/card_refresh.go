package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	cardRefreshFileName       = "refresh.json"
	cardRefreshVersion        = 1
	cardRefreshMaxSchedules   = 3
	cardRefreshMinMinutes     = 30
	cardRefreshMaxMinutes     = 1440
	cardRefreshMaxInstruction = 500
	cardRefreshLocalTimezone  = "Local"
	cardRefreshFallbackUTC    = "UTC"
	cardRefreshPauseUser      = "user"
	cardRefreshPauseFailures  = "failures"
	cardRefreshPauseChatGone  = "chat_gone"
	cardRefreshErrorSend      = "send"
	cardRefreshErrorNoUpdate  = "no_update"
	cardRefreshActionPause    = "pause"
	cardRefreshActionResume   = "resume"
	cardRefreshActionStop     = "stop"
	cardModuleLintHeader      = "/* eslint-disable no-unused-vars */"
)

var ErrCardRefreshChatGone = errors.New("card refresh chat is gone")

// CardRefreshRequest replaces or removes one saved-data card schedule.
type CardRefreshRequest struct {
	ID           string `json:"id"`
	EveryMinutes *int   `json:"everyMinutes,omitempty"`
	DailyAt      string `json:"dailyAt,omitempty"`
	Timezone     string `json:"timezone,omitempty"`
	Instruction  string `json:"instruction,omitempty"`
	Off          bool   `json:"off,omitempty"`
}

type cardRefreshFile struct {
	Version         int                            `json:"version"`
	Owner           draftOwner                     `json:"owner"`
	DefaultTimezone string                         `json:"defaultTimezone,omitempty"`
	Cards           map[string]cardRefreshSchedule `json:"cards"`
}

type cardRefreshSchedule struct {
	EveryMinutes int        `json:"everyMinutes,omitempty"`
	DailyAt      string     `json:"dailyAt,omitempty"`
	Timezone     string     `json:"timezone,omitempty"`
	Instruction  string     `json:"instruction"`
	TaskID       string     `json:"taskId"`
	SessionID    string     `json:"sessionId"`
	NextAt       time.Time  `json:"nextAt"`
	SentAt       *time.Time `json:"sentAt"`
	UpdatedAt    *time.Time `json:"updatedAt"`
	Paused       bool       `json:"paused"`
	PauseReason  string     `json:"pauseReason,omitempty"`
	Failures     int        `json:"failures"`
	Error        string     `json:"error,omitempty"`
}

// SetRefresh validates a live card and atomically replaces or removes its schedule.
func (s *CardStore) SetRefresh(author Author, request CardRefreshRequest) (CardState, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardState{}, err
	}
	if request.ID == "" || request.ID != strings.TrimSpace(request.ID) {
		return CardState{}, draftValidation("card id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.load(author)
	if err != nil {
		return CardState{}, err
	}
	file, err := s.loadRefresh(cardOwnerOf(author))
	if err != nil {
		return CardState{}, err
	}
	if request.Off {
		return s.stopRefresh(record, file, request.ID)
	}
	if author.TaskID == "" || author.SessionID == "" {
		return CardState{}, draftValidation("a Home chat is required to set a card schedule")
	}
	schedule, err := newCardRefreshSchedule(request, file.DefaultTimezone, author, s.now())
	if err != nil {
		return CardState{}, err
	}
	if err := s.requireSavedCard(record, request.ID); err != nil {
		return CardState{}, err
	}
	pruneRemovedCardRefreshes(record, &file)
	if _, exists := file.Cards[request.ID]; !exists && len(file.Cards) >= cardRefreshMaxSchedules {
		return CardState{}, draftValidation("a workspace can have at most 3 scheduled cards")
	}
	file.Cards[request.ID] = schedule
	if _, err := s.saveRefresh(file); err != nil {
		return CardState{}, err
	}
	applyRefreshFile(record, file)
	s.notify()
	return record.state(), nil
}

func pruneRemovedCardRefreshes(record *cardRecord, file *cardRefreshFile) {
	for id := range file.Cards {
		index := record.findEntryByID(id)
		if index < 0 {
			delete(file.Cards, id)
			continue
		}
		entry := record.entries[index]
		if entry.Current == nil || entry.Current.DraftID != id {
			delete(file.Cards, id)
		}
	}
}

func (s *CardStore) stopRefresh(record *cardRecord, file cardRefreshFile, id string) (CardState, error) {
	if _, exists := file.Cards[id]; !exists {
		return record.state(), nil
	}
	delete(file.Cards, id)
	if _, err := s.saveRefresh(file); err != nil {
		return CardState{}, err
	}
	applyRefreshFile(record, file)
	s.notify()
	return record.state(), nil
}

// ControlRefresh pauses, resumes or removes one saved-data card schedule.
func (s *CardStore) ControlRefresh(author Author, id, action string) (CardState, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardState{}, err
	}
	if err := validateCardRefreshAction(id, action); err != nil {
		return CardState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	owner := cardOwnerOf(author)
	record, err := s.load(author)
	if err != nil {
		return CardState{}, err
	}
	file, err := s.loadRefresh(owner)
	if err != nil {
		return CardState{}, err
	}
	changed, err := s.updateCardRefreshAction(&file, id, action)
	if err != nil {
		return CardState{}, err
	}
	if !changed {
		return record.state(), nil
	}
	changed, err = s.saveRefresh(file)
	if err != nil {
		return CardState{}, err
	}
	applyRefreshFile(record, file)
	if changed {
		s.notify()
	}
	return record.state(), nil
}

func validateCardRefreshAction(id, action string) error {
	if id == "" || id != strings.TrimSpace(id) {
		return draftValidation("card id is required")
	}
	if action != cardRefreshActionPause && action != cardRefreshActionResume && action != cardRefreshActionStop {
		return draftValidation("action must be pause, resume or stop")
	}
	return nil
}

//nolint:cyclop // Each refresh action (pause, resume, stop) updates distinct schedule fields.
func (s *CardStore) updateCardRefreshAction(file *cardRefreshFile, id, action string) (bool, error) {
	schedule, exists := file.Cards[id]
	switch action {
	case cardRefreshActionStop:
		if !exists {
			return false, nil
		}
		delete(file.Cards, id)
		return true, nil
	case cardRefreshActionPause:
		if !exists {
			return false, ErrDraftNotFound
		}
		if schedule.PauseReason == cardRefreshPauseChatGone || schedule.PauseReason == cardRefreshPauseFailures {
			return false, nil
		}
		if schedule.Paused && schedule.PauseReason == cardRefreshPauseUser {
			return false, nil
		}
		schedule.SentAt = nil
		schedule.Paused = true
		schedule.PauseReason = cardRefreshPauseUser
	case cardRefreshActionResume:
		if !exists {
			return false, ErrDraftNotFound
		}
		if schedule.PauseReason == cardRefreshPauseChatGone {
			return false, fmt.Errorf("%w: chat is no longer available; set the schedule again from the chat", ErrCardRefreshChatGone)
		}
		if !schedule.Paused && schedule.Failures == 0 && schedule.Error == "" {
			return false, nil
		}
		now := s.now()
		if schedule.NextAt.Before(now) {
			next, err := nextRefresh(schedule, now)
			if err != nil {
				return false, err
			}
			schedule.NextAt = next
		}
		schedule.Paused = false
		schedule.PauseReason = ""
		schedule.Failures = 0
		schedule.Error = ""
	}
	file.Cards[id] = schedule
	return true, nil
}

func (s *CardStore) requireSavedCard(record *cardRecord, id string) error {
	index := record.findEntryByID(id)
	if index < 0 {
		return ErrDraftNotFound
	}
	entry := record.entries[index]
	if entry.Current == nil || entry.Current.DraftID != id {
		return ErrDraftNotFound
	}
	module, err := s.verifiedModule(record.Owner, entry.Current.Digest)
	if err != nil {
		return err
	}
	tokens, err := tokenizeJS(strings.TrimPrefix(string(module), cardModuleLintHeader))
	if err != nil {
		return draftValidation("the live card module is invalid")
	}
	if jsTokensUseSaved(tokens) {
		return nil
	}
	return draftValidation("the card must show content from useSaved; task lists are already live")
}

// jsTokensUseSaved reports whether tokens reference useSaved outside the
// cardModuleTemplate binding `const useSaved = host.cardV1.useSaved;`.
func jsTokensUseSaved(tokens []jsToken) bool {
	isTemplateBinding := func(i int) bool {
		return i+9 <= len(tokens) &&
			isName(tokens[i], "const") &&
			isName(tokens[i+1], "useSaved") &&
			tokens[i+2].isPunct("=") &&
			isName(tokens[i+3], "host") &&
			tokens[i+4].isPunct(".") &&
			isName(tokens[i+5], "cardV1") &&
			tokens[i+6].isPunct(".") &&
			isName(tokens[i+7], "useSaved") &&
			tokens[i+8].isPunct(";")
	}
	for i := 0; i < len(tokens); i++ {
		if isTemplateBinding(i) {
			i += 8
			continue
		}
		if isName(tokens[i], "useSaved") {
			return true
		}
	}
	return false
}

func newCardRefreshSchedule(
	request CardRefreshRequest, defaultTimezone string, author Author, now time.Time,
) (cardRefreshSchedule, error) {
	daily := request.DailyAt != ""
	if (request.EveryMinutes != nil) == daily {
		return cardRefreshSchedule{}, draftValidation("choose either everyMinutes or dailyAt")
	}
	instruction := strings.TrimSpace(request.Instruction)
	if runes := utf8.RuneCountInString(instruction); runes < 1 || runes > cardRefreshMaxInstruction {
		return cardRefreshSchedule{}, draftValidation("instruction must be 1 to 500 characters")
	}
	if daily {
		return newDailyCardRefreshSchedule(request, defaultTimezone, author, now, instruction)
	}
	return newIntervalCardRefreshSchedule(request, author, now, instruction)
}

func newIntervalCardRefreshSchedule(
	request CardRefreshRequest, author Author, now time.Time, instruction string,
) (cardRefreshSchedule, error) {
	minutes := *request.EveryMinutes
	if minutes < cardRefreshMinMinutes {
		return cardRefreshSchedule{}, draftValidation("30 minutes is the shortest interval")
	}
	if minutes > cardRefreshMaxMinutes {
		return cardRefreshSchedule{}, draftValidation("interval cannot exceed 1440 minutes")
	}
	if request.Timezone != "" {
		return cardRefreshSchedule{}, draftValidation("timezone can only be used with dailyAt")
	}
	schedule := cardRefreshSchedule{
		EveryMinutes: minutes, Instruction: instruction, TaskID: author.TaskID, SessionID: author.SessionID,
	}
	return finishCardRefreshSchedule(schedule, now)
}

func newDailyCardRefreshSchedule(
	request CardRefreshRequest, defaultTimezone string, author Author, now time.Time, instruction string,
) (cardRefreshSchedule, error) {
	timezone, allowLocal := request.Timezone, false
	if timezone == "" {
		timezone = defaultTimezone
	}
	if timezone == "" {
		timezone, allowLocal = serverTimezoneName(), true
	}
	if err := validateRefreshTimezone(timezone, allowLocal); err != nil {
		return cardRefreshSchedule{}, draftValidation("invalid timezone %q", timezone)
	}
	schedule := cardRefreshSchedule{
		DailyAt: request.DailyAt, Timezone: timezone, Instruction: instruction,
		TaskID: author.TaskID, SessionID: author.SessionID,
	}
	return finishCardRefreshSchedule(schedule, now)
}

func finishCardRefreshSchedule(schedule cardRefreshSchedule, now time.Time) (cardRefreshSchedule, error) {
	next, err := nextRefresh(schedule, now)
	if err != nil {
		return cardRefreshSchedule{}, err
	}
	schedule.NextAt = next
	return schedule, nil
}

// SetDefaultTimezone remembers the latest browser timezone for daily schedules.
func (s *CardStore) SetDefaultTimezone(viewer Author, timezone string) error {
	if err := validateDraftAuthor(viewer); err != nil {
		return err
	}
	if err := validateRefreshTimezone(timezone, false); err != nil {
		return draftValidation("timezone must be a valid IANA name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := s.loadRefresh(cardOwnerOf(viewer))
	if err != nil {
		return err
	}
	if file.DefaultTimezone == timezone {
		return nil
	}
	file.DefaultTimezone = timezone
	_, err = s.saveRefresh(file)
	return err
}

func (s *CardStore) markRefreshUpdated(record *cardRecord, id string, updatedAt time.Time) error {
	schedule, exists := record.refreshes[id]
	if !exists {
		return nil
	}
	previous := schedule
	schedule.SentAt = nil
	schedule.UpdatedAt = copyRefreshTime(&updatedAt)
	schedule.Failures = 0
	schedule.Error = ""
	record.refreshes[id] = schedule
	file := cardRefreshFile{
		Version: cardRefreshVersion, Owner: record.Owner, DefaultTimezone: record.defaultTimezone,
		Cards: record.refreshes,
	}
	if _, err := s.saveRefresh(file); err != nil {
		record.refreshes[id] = previous
		return err
	}
	return nil
}

// loadRefresh reads refresh.json while the caller owns CardStore.mu.
func (s *CardStore) loadRefresh(owner draftOwner) (cardRefreshFile, error) {
	data, err := os.ReadFile(s.refreshPath(owner))
	if errors.Is(err, os.ErrNotExist) {
		return emptyCardRefreshFile(owner), nil
	}
	if err != nil {
		s.logRefreshReadError(owner, err)
		return cardRefreshFile{}, errCardStorage
	}
	var file cardRefreshFile
	if json.Unmarshal(data, &file) != nil || validateCardRefreshFile(file, owner) != nil {
		s.logRefreshReadError(owner, errors.New("refresh file is invalid"))
		return cardRefreshFile{}, errCardStorage
	}
	if file.Cards == nil {
		file.Cards = make(map[string]cardRefreshSchedule)
	}
	return file, nil
}

func emptyCardRefreshFile(owner draftOwner) cardRefreshFile {
	return cardRefreshFile{Version: cardRefreshVersion, Owner: owner, Cards: map[string]cardRefreshSchedule{}}
}

func (s *CardStore) loadRefreshIntoRecord(record *cardRecord, owner draftOwner) {
	file, err := s.loadRefresh(owner)
	if err != nil {
		record.refreshes = nil
		record.defaultTimezone = ""
		return
	}
	applyRefreshFile(record, file)
}

func applyRefreshFile(record *cardRecord, file cardRefreshFile) {
	record.refreshes = file.Cards
	record.defaultTimezone = file.DefaultTimezone
}

func cardRefreshView(schedule cardRefreshSchedule) *CardRefreshView {
	return &CardRefreshView{
		EveryMinutes: schedule.EveryMinutes, DailyAt: schedule.DailyAt, Timezone: schedule.Timezone,
		NextAt: schedule.NextAt, UpdatedAt: copyRefreshTime(schedule.UpdatedAt), Running: schedule.SentAt != nil,
		Paused: schedule.Paused, PauseReason: schedule.PauseReason, Error: schedule.Error,
	}
}

func copyRefreshTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func validateCardRefreshFile(file cardRefreshFile, owner draftOwner) error {
	if file.Version != cardRefreshVersion || file.Owner != owner {
		return errors.New("refresh file identity does not match")
	}
	if file.DefaultTimezone != "" && validateRefreshTimezone(file.DefaultTimezone, false) != nil {
		return errors.New("refresh file timezone is invalid")
	}
	if len(file.Cards) > cardRefreshMaxSchedules {
		return errors.New("refresh file has too many schedules")
	}
	for id, schedule := range file.Cards {
		if strings.TrimSpace(id) == "" || id != strings.TrimSpace(id) || validateStoredRefresh(schedule) != nil {
			return fmt.Errorf("refresh schedule %q is invalid", id)
		}
	}
	return nil
}

func validateStoredRefresh(schedule cardRefreshSchedule) error {
	if err := validateRefreshPayload(schedule); err != nil {
		return errors.New("refresh schedule is incomplete")
	}
	if err := validateRefreshState(schedule); err != nil {
		return errors.New("refresh schedule state is invalid")
	}
	if schedule.EveryMinutes != 0 {
		return validateStoredInterval(schedule)
	}
	return validateStoredDaily(schedule)
}

func validateRefreshPayload(schedule cardRefreshSchedule) error {
	if schedule.TaskID == "" || schedule.SessionID == "" || schedule.NextAt.IsZero() {
		return errors.New("task, session and next time are required")
	}
	runes := utf8.RuneCountInString(schedule.Instruction)
	if runes < 1 || runes > cardRefreshMaxInstruction {
		return errors.New("instruction length is invalid")
	}
	return nil
}

func validateRefreshState(schedule cardRefreshSchedule) error {
	if schedule.Failures < 0 || schedule.Failures > 3 || !validRefreshPauseReason(schedule.PauseReason) ||
		!validRefreshError(schedule.Error) {
		return errors.New("failure or pause state is invalid")
	}
	return nil
}

func validateStoredInterval(schedule cardRefreshSchedule) error {
	if schedule.EveryMinutes < cardRefreshMinMinutes || schedule.EveryMinutes > cardRefreshMaxMinutes ||
		schedule.DailyAt != "" || schedule.Timezone != "" {
		return errors.New("refresh interval is invalid")
	}
	return nil
}

func validateStoredDaily(schedule cardRefreshSchedule) error {
	if !validDailyAt(schedule.DailyAt) ||
		validateRefreshTimezone(schedule.Timezone, schedule.Timezone == cardRefreshLocalTimezone) != nil {
		return errors.New("daily refresh time is invalid")
	}
	return nil
}

func validRefreshPauseReason(reason string) bool {
	return reason == "" || reason == cardRefreshPauseUser || reason == cardRefreshPauseFailures || reason == cardRefreshPauseChatGone
}

func validRefreshError(code string) bool {
	return code == "" || code == cardRefreshErrorSend || code == cardRefreshErrorNoUpdate
}

func (s *CardStore) saveRefresh(file cardRefreshFile) (bool, error) {
	file.Version = cardRefreshVersion
	if file.Cards == nil {
		file.Cards = map[string]cardRefreshSchedule{}
	}
	if err := validateCardRefreshFile(file, file.Owner); err != nil {
		return false, errCardStorage
	}
	data, err := json.Marshal(file)
	if err != nil {
		return false, errCardStorage
	}
	path := s.refreshPath(file.Owner)
	if existing, readErr := os.ReadFile(path); readErr == nil && bytes.Equal(existing, data) {
		return false, nil
	} else if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return false, errCardStorage
	}
	dir := s.cardDir(file.Owner)
	if err := ensureDraftDir(s.dir); err != nil {
		return false, errCardStorage
	}
	if err := ensureDraftDir(dir); err != nil {
		return false, errCardStorage
	}
	if err := s.after(cardSaveRefresh); err != nil {
		return false, errCardStorage
	}
	if err := writeCardRefreshFile(dir, path, data); err != nil {
		return false, errCardStorage
	}
	return true, nil
}

func writeCardRefreshFile(dir, path string, data []byte) error {
	temp, err := os.CreateTemp(dir, ".refresh-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	removeTemp := func() { _ = os.Remove(tempPath) }
	if err := temp.Chmod(draftFilePerm); err != nil {
		_ = temp.Close()
		removeTemp()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		removeTemp()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		removeTemp()
		return err
	}
	if err := temp.Close(); err != nil {
		removeTemp()
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		removeTemp()
		return err
	}
	return syncApprovalLedgerDirectory(dir)
}

func (s *CardStore) refreshPath(owner draftOwner) string {
	return filepath.Join(s.cardDir(owner), cardRefreshFileName)
}

func (s *CardStore) logRefreshReadError(owner draftOwner, err error) {
	if s.refreshReadErrors == nil {
		s.refreshReadErrors = make(map[string]struct{})
	}
	key := filepath.Base(s.cardDir(owner))
	if _, logged := s.refreshReadErrors[key]; logged {
		return
	}
	s.refreshReadErrors[key] = struct{}{}
	slog.Error("card refresh file cannot be read; schedules are disabled", "owner", key, "error", err)
}

func nextRefresh(schedule cardRefreshSchedule, now time.Time) (time.Time, error) {
	if schedule.EveryMinutes != 0 {
		if schedule.EveryMinutes < cardRefreshMinMinutes || schedule.EveryMinutes > cardRefreshMaxMinutes ||
			schedule.DailyAt != "" || schedule.Timezone != "" {
			return time.Time{}, draftValidation("interval must be 30 to 1440 minutes")
		}
		return now.Add(time.Duration(schedule.EveryMinutes) * time.Minute), nil
	}
	if !validDailyAt(schedule.DailyAt) {
		return time.Time{}, draftValidation("dailyAt must be HH:MM")
	}
	location, err := refreshLocation(schedule.Timezone)
	if err != nil {
		return time.Time{}, draftValidation("invalid timezone %q", schedule.Timezone)
	}
	parsed, _ := time.Parse("15:04", schedule.DailyAt)
	hour, minute := parsed.Hour(), parsed.Minute()
	localNow := now.In(location)
	year, month, day := localNow.Date()
	for offset := 0; offset < 3; offset++ {
		targetDate := time.Date(year, month, day+offset, 12, 0, 0, 0, location)
		targetYear, targetMonth, targetDay := targetDate.Date()
		date := time.Date(targetYear, targetMonth, targetDay, hour, minute, 0, 0, location)
		localDate := date.In(location)
		if localDate.Year() != targetYear || localDate.Month() != targetMonth || localDate.Day() != targetDay ||
			localDate.Hour() != hour || localDate.Minute() != minute {
			continue
		}
		if date.After(now) {
			return date, nil
		}
	}
	return time.Time{}, draftValidation("dailyAt has no next time in timezone %q", schedule.Timezone)
}

func validDailyAt(value string) bool {
	parsed, err := time.Parse("15:04", value)
	return err == nil && parsed.Format("15:04") == value
}

func validateRefreshTimezone(timezone string, allowLocal bool) error {
	if timezone == "" || timezone == cardRefreshLocalTimezone && !allowLocal {
		return errors.New("timezone is required")
	}
	_, err := refreshLocation(timezone)
	return err
}

func refreshLocation(timezone string) (*time.Location, error) {
	if timezone == cardRefreshLocalTimezone {
		return time.Local, nil
	}
	if timezone == cardRefreshFallbackUTC {
		return time.UTC, nil
	}
	if offset, ok := parseRefreshTimezoneOffset(timezone); ok {
		return time.FixedZone(timezone, offset), nil
	}
	return time.LoadLocation(timezone)
}

func serverTimezoneName() string {
	return serverTimezoneNameFor(time.Local, time.Now())
}

func serverTimezoneNameFor(location *time.Location, at time.Time) string {
	if location == nil {
		location = time.UTC
	}
	if name := location.String(); name != "" && name != cardRefreshLocalTimezone {
		if name == cardRefreshFallbackUTC {
			return cardRefreshFallbackUTC
		}
		if _, err := time.LoadLocation(name); err == nil {
			return name
		}
	}
	_, offset := at.In(location).Zone()
	if offset == 0 {
		return cardRefreshFallbackUTC
	}
	return formatRefreshTimezoneOffset(offset)
}

func formatRefreshTimezoneOffset(offset int) string {
	sign := byte('+')
	if offset < 0 {
		sign = '-'
		offset = -offset
	}
	return fmt.Sprintf("UTC%c%02d:%02d", sign, offset/3600, (offset%3600)/60)
}

func parseRefreshTimezoneOffset(timezone string) (int, bool) {
	if len(timezone) != 9 || !strings.HasPrefix(timezone, "UTC") ||
		(timezone[3] != '+' && timezone[3] != '-') || timezone[6] != ':' {
		return 0, false
	}
	hours, hourErr := strconv.Atoi(timezone[4:6])
	minutes, minuteErr := strconv.Atoi(timezone[7:9])
	if hourErr != nil || minuteErr != nil || hours > 23 || minutes > 59 {
		return 0, false
	}
	offset := hours*60*60 + minutes*60
	if timezone[3] == '-' {
		offset = -offset
	}
	return offset, true
}
