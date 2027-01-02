package plugins

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

// DraftStore keeps private authoring drafts as plain files below
// <pluginsDir>/.drafts. No file under it is served, installed or executed.
// Every result and error leaves out filesystem paths.
type DraftStore struct {
	mu      sync.Mutex
	dir     string
	checker draftChecker
}

type draftChecker interface {
	Check(ctx context.Context, pluginID, recipe string, source []byte) (CheckResult, error)
}

const (
	draftDirName       = ".drafts" // no plugin id starts with a dot
	draftRevisionsName = "revisions"
	draftRequestsName  = ".requests"
	draftRecordName    = "record.json"
	draftCandidateName = "candidate.js"
	draftRecipeStatus  = "status"
	draftRecipeTasks   = "tasks"
	draftRecipeBoard   = "board"
	draftRecipeTodo    = "todo"
	draftRecipeNotes   = "notes"
	draftRecipeSummary = "summary"
	draftRecipeStandup = "standup"
	draftMaxPerAuthor  = 50
	draftMaxRevisions  = 20
	draftMaxTitleRunes = 80
	draftIDHexLength   = 16
	draftPluginSDKVer  = "0.13.0"
	draftSourceExt     = ".tsx"
	draftDirPerm       = 0o700
	draftFilePerm      = 0o600
)

var (
	// ErrDraftNotFound hides foreign, unknown and invalid draft ids alike.
	ErrDraftNotFound = errors.New("draft not found")
	// ErrDraftValidation means the request itself is not acceptable.
	ErrDraftValidation = errors.New("invalid draft request")
	// ErrDraftConflict means the request is stale or reuses an id with other arguments.
	ErrDraftConflict = errors.New("draft conflict")

	errDraftStorage = errors.New("draft storage is unavailable")

	draftIDPattern = regexp.MustCompile(`^chat-[0-9a-f]{16}$`)
)

// DraftConflictError carries the revision the caller can retry against.
type DraftConflictError struct {
	Reason          string
	CurrentRevision int64
}

func (e *DraftConflictError) Error() string {
	if e == nil || e.Reason == "" {
		return ErrDraftConflict.Error()
	}
	return e.Reason
}

func (e *DraftConflictError) Unwrap() error { return ErrDraftConflict }

// DraftCreateResult is returned by CreateDraft and replayed unchanged.
type DraftCreateResult struct {
	ID              string `json:"id"`
	Revision        int64  `json:"revision"`
	Title           string `json:"title"`
	Recipe          string `json:"recipe"`
	Source          string `json:"source"`
	SDKVersion      string `json:"sdkVersion"`
	CompilerVersion string `json:"compilerVersion"`
	RecipeVersion   string `json:"recipeVersion"`
	Types           string `json:"types"`
}

// DraftCheckResult is returned by CheckDraft and never carries module bytes.
type DraftCheckResult struct {
	ID            string            `json:"id"`
	Revision      int64             `json:"revision"`
	BaseSelection uint64            `json:"baseSelection"`
	DraftOnly     bool              `json:"draftOnly,omitempty"`
	AutoApply     bool              `json:"autoApply,omitempty"`
	OK            bool              `json:"ok"`
	Digest        string            `json:"digest,omitempty"`
	Diagnostics   []CheckDiagnostic `json:"diagnostics,omitempty"`
}

// DraftSummary describes one draft. Only a detail read carries Source and
// Diagnostics.
type DraftSummary struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Revision    int64             `json:"revision"`
	Checked     bool              `json:"checked"`
	Digest      string            `json:"digest,omitempty"`
	Source      string            `json:"source,omitempty"`
	Diagnostics []CheckDiagnostic `json:"diagnostics,omitempty"`
	Types       string            `json:"types,omitempty"`
}

// DraftListResult is the ListDrafts response.
type DraftListResult struct {
	Drafts []DraftSummary `json:"drafts"`
}

type draftOwner struct {
	UserID      string `json:"userId"`
	Synthetic   bool   `json:"synthetic"`
	WorkspaceID string `json:"workspaceId"`
}

type draftCheckState struct {
	OK              bool              `json:"ok"`
	BaseSelection   uint64            `json:"baseSelection"`
	DraftOnly       bool              `json:"draftOnly,omitempty"`
	AutoApply       bool              `json:"autoApply,omitempty"`
	Diagnostics     []CheckDiagnostic `json:"diagnostics,omitempty"`
	Digest          string            `json:"digest,omitempty"`
	Revision        int64             `json:"revision"`
	CompilerVersion string            `json:"compilerVersion"`
	RecipeVersion   string            `json:"recipeVersion"`
	Data            string            `json:"data,omitempty"`
}

type draftRecord struct {
	ID        string           `json:"id"`
	Owner     draftOwner       `json:"owner"`
	Title     string           `json:"title"`
	Recipe    string           `json:"recipe"`
	Revision  int64            `json:"revision"`
	Check     *draftCheckState `json:"check,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
}

type draftReceipt struct {
	PayloadHash string          `json:"payloadHash"`
	Result      json.RawMessage `json:"result"`
}

// NewDraftStore opens the drafts directory under pluginsDir.
func NewDraftStore(pluginsDir string, checker draftChecker) *DraftStore {
	return &DraftStore{dir: filepath.Join(pluginsDir, draftDirName), checker: checker}
}

func draftValidation(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrDraftValidation, fmt.Sprintf(format, args...))
}

func validateDraftAuthor(author Author) error {
	if strings.TrimSpace(author.UserID) == "" || strings.TrimSpace(author.WorkspaceID) == "" {
		return draftValidation("author and workspace are required")
	}
	return nil
}

func normalizeDraftTitle(title string) (string, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return "", draftValidation("title is required")
	}
	if !utf8.ValidString(trimmed) || utf8.RuneCountInString(trimmed) > draftMaxTitleRunes {
		return "", draftValidation("title must be at most %d characters", draftMaxTitleRunes)
	}
	return trimmed, nil
}

func (s *DraftStore) draftPath(id string) string {
	return filepath.Join(s.dir, id)
}

func (s *DraftStore) revisionsPath(id string) string {
	return filepath.Join(s.draftPath(id), draftRevisionsName)
}

func (s *DraftStore) revisionPath(id string, revision int64) string {
	return filepath.Join(s.revisionsPath(id), strconv.FormatInt(revision, 10)+draftSourceExt)
}

// Source returns an author's retained draft revision for a live card.
func (s *DraftStore) Source(author Author, id string, revision int64) (string, error) {
	if err := validateDraftAuthor(author); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.loadOwnedDraft(author, id); err != nil {
		return "", err
	}
	source, err := os.ReadFile(s.revisionPath(id, revision))
	if err != nil {
		return "", draftStorageError(err)
	}
	return string(source), nil
}

func (s *DraftStore) recordPath(id string) string {
	return filepath.Join(s.draftPath(id), draftRecordName)
}

func (s *DraftStore) candidatePath(id string) string {
	return filepath.Join(s.draftPath(id), draftCandidateName)
}

func (s *DraftStore) requestPath(author Author, operation, requestID string) string {
	key := sha256Hex([]byte(fmt.Sprintf("%s\x00%t\x00%s\x00%s\x00%s",
		author.UserID, author.Synthetic, author.WorkspaceID, operation, requestID)))
	return filepath.Join(s.dir, draftRequestsName, key+".json")
}

func draftPayloadHash(operation string, parts ...string) string {
	return sha256Hex([]byte(operation + "\x00" + strings.Join(parts, "\x00")))
}

// BaseSelection is read by the server, so a repeated call may carry a newer one.
func draftCheckPayloadHash(req DraftCheckRequest) string {
	parts := []string{
		req.ID, strconv.FormatInt(req.BaseDraft, 10),
		req.Title, req.Source, strconv.FormatBool(req.DraftOnly),
	}
	if len(req.Edits) > 0 {
		encoded, _ := json.Marshal(req.Edits)
		parts = append(parts, string(encoded))
	}
	return draftPayloadHash("check", parts...)
}

const draftMaxEdits = 20

// applyDraftEdits applies exact unique replacements all-or-nothing.
func applyDraftEdits(source string, edits []DraftEdit) (string, error) {
	if len(edits) < 1 || len(edits) > draftMaxEdits {
		return "", draftValidation("edits must contain 1 to %d entries", draftMaxEdits)
	}
	updated := source
	for i, edit := range edits {
		if edit.Old == "" {
			return "", draftValidation("edits[%d].old must not be empty", i)
		}
		count := strings.Count(updated, edit.Old)
		if count == 0 {
			return "", draftValidation("edits[%d].old did not match the current draft source", i)
		}
		if count > 1 {
			return "", draftValidation("edits[%d].old matched %d times; include more context so it matches once", i, count)
		}
		updated = strings.Replace(updated, edit.Old, edit.New, 1)
	}
	return updated, nil
}

func draftCreatePayloadHash(req DraftCreateRequest, title, mode, source string) string {
	if req.Source == nil && !req.DraftOnly {
		return draftPayloadHash("create", title, req.Recipe)
	}
	return draftPayloadHash("create", title, req.Recipe, mode, source, strconv.FormatBool(req.DraftOnly))
}

// CreateDraft creates one draft from a starter recipe.
//
//nolint:cyclop // Validates author, request idempotency, starter recipe, and draft quota together.
func (s *DraftStore) CreateDraft(_ context.Context, author Author, req DraftCreateRequest) (any, error) {
	if err := validateDraftAuthor(author); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return nil, draftValidation("requestId is required")
	}
	title, err := normalizeDraftTitle(req.Title)
	if err != nil {
		return nil, err
	}
	if _, ok := recipeRegistry[req.Recipe]; !ok {
		return nil, draftValidation("recipe must be status, tasks, board, todo, notes, summary or standup")
	}
	source := ""
	mode := "starter"
	if req.Source != nil {
		if strings.TrimSpace(*req.Source) == "" {
			return nil, draftValidation("source must not be empty")
		}
		if len(*req.Source) > maxRecipeSourceBytes {
			return nil, draftValidation("source is larger than 64 KiB")
		}
		mode, source = "custom", *req.Source
	}
	spec := recipeRegistry[req.Recipe]
	payloadHash := draftCreatePayloadHash(req, title, mode, source)
	s.mu.Lock()
	defer s.mu.Unlock()
	if result, err := s.replayCreate(author, req.RequestID, payloadHash); result != nil || err != nil {
		return result, err
	}
	records, err := s.listOwned(author)
	if err != nil {
		return nil, err
	}
	if len(records) >= draftMaxPerAuthor {
		return nil, draftValidation("at most %d drafts are allowed", draftMaxPerAuthor)
	}
	id, err := newDraftID(records)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	record := draftRecord{
		ID: id,
		Owner: draftOwner{
			UserID: author.UserID, Synthetic: author.Synthetic, WorkspaceID: author.WorkspaceID,
		},
		Title: title, Recipe: req.Recipe, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	draftSource := spec.starter
	if req.Source != nil {
		draftSource = []byte(*req.Source)
	}
	if err := s.createDraftFiles(record, draftSource); err != nil {
		_ = os.RemoveAll(s.draftPath(id))
		return nil, err
	}
	result := DraftCreateResult{
		ID: id, Revision: 1, Title: title, Recipe: req.Recipe, Source: string(draftSource),
		SDKVersion: draftPluginSDKVer, CompilerVersion: tscompiler.Version,
		RecipeVersion: spec.version, Types: cardRecipeTypes,
	}
	if err := s.storeReceipt(author, "create", req.RequestID, payloadHash, result); err != nil {
		_ = os.RemoveAll(s.draftPath(id))
		return nil, err
	}
	return result, nil
}

func (s *DraftStore) replayCreate(author Author, requestID, payloadHash string) (any, error) {
	receipt, ok, err := s.loadReceipt(author, "create", requestID)
	if err != nil || !ok {
		return nil, err
	}
	if receipt.PayloadHash != payloadHash {
		return nil, &DraftConflictError{Reason: "requestId was already used with different arguments"}
	}
	var result DraftCreateResult
	if err := json.Unmarshal(receipt.Result, &result); err != nil {
		return nil, errDraftStorage
	}
	if result.Types == "" {
		result.Types = cardRecipeTypes
	}
	return result, nil
}

func (s *DraftStore) createDraftFiles(record draftRecord, source []byte) error {
	if err := ensureDraftDir(s.dir); err != nil {
		return err
	}
	if err := ensureDraftDir(s.draftPath(record.ID)); err != nil {
		return err
	}
	if err := ensureDraftDir(s.revisionsPath(record.ID)); err != nil {
		return err
	}
	if err := writeDraftFile(s.revisionPath(record.ID, record.Revision), source); err != nil {
		return err
	}
	return s.saveRecord(record)
}

func newDraftID(records []*draftRecord) (string, error) {
	used := make(map[string]bool, len(records))
	for _, record := range records {
		used[record.ID] = true
	}
	for attempts := 0; attempts < 8; attempts++ {
		buf := make([]byte, draftIDHexLength/2)
		if _, err := rand.Read(buf); err != nil {
			return "", errDraftStorage
		}
		id := "chat-" + hex.EncodeToString(buf)
		if !used[id] {
			return id, nil
		}
	}
	return "", errDraftStorage
}

// CheckDraft saves source over baseDraft, compiles it outside the lock and
// commits the result only while that revision is still current.
func (s *DraftStore) CheckDraft(ctx context.Context, author Author, req DraftCheckRequest) (any, error) {
	if err := validateDraftAuthor(author); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return nil, draftValidation("requestId is required")
	}
	title, err := normalizeDraftTitle(req.Title)
	if err != nil {
		return nil, err
	}
	if req.BaseDraft < 1 {
		return nil, draftValidation("baseDraft must be a positive integer")
	}
	if len(req.Edits) > 0 && req.Source != "" {
		return nil, draftValidation("provide source or edits, not both")
	}
	if len(req.Edits) == 0 {
		if strings.TrimSpace(req.Source) == "" {
			return nil, draftValidation("source must not be empty")
		}
		if len(req.Source) > maxRecipeSourceBytes {
			return nil, draftValidation("source is larger than 64 KiB")
		}
	} else if len(req.Edits) > draftMaxEdits {
		return nil, draftValidation("edits must contain 1 to %d entries", draftMaxEdits)
	}
	payloadHash := draftCheckPayloadHash(req)
	saved, source, result, done, err := s.saveCheckRevision(author, req, title, payloadHash)
	if err != nil || done {
		return result, err
	}
	checkResult, err := s.checker.Check(ctx, saved.ID, saved.Recipe, []byte(source))
	if err != nil {
		return nil, err
	}
	return s.commitCheck(author, req, payloadHash, saved.ID, saved.Revision, checkResult)
}

func (s *DraftStore) saveCheckRevision(
	author Author, req DraftCheckRequest, title, payloadHash string,
) (draftRecord, string, any, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	receipt, ok, err := s.loadReceipt(author, "check", req.RequestID)
	if err != nil {
		return draftRecord{}, "", nil, false, err
	}
	if ok {
		result, err := s.replayCheck(author, req.ID, receipt, payloadHash)
		return draftRecord{}, "", result, true, err
	}
	record, err := s.loadOwnedDraft(author, req.ID)
	if err != nil {
		return draftRecord{}, "", nil, false, err
	}
	if record.Revision != req.BaseDraft {
		return draftRecord{}, "", nil, false, &DraftConflictError{
			Reason: "draft has changed; list drafts and retry", CurrentRevision: record.Revision,
		}
	}
	nextSource := req.Source
	if len(req.Edits) > 0 {
		current, err := os.ReadFile(s.revisionPath(record.ID, record.Revision))
		if err != nil {
			return draftRecord{}, "", nil, false, draftStorageError(err)
		}
		updated, err := applyDraftEdits(string(current), req.Edits)
		if err != nil {
			return draftRecord{}, "", nil, false, err
		}
		if strings.TrimSpace(updated) == "" {
			return draftRecord{}, "", nil, false, draftValidation("edited source must not be empty")
		}
		if len(updated) > maxRecipeSourceBytes {
			return draftRecord{}, "", nil, false, draftValidation("source is larger than 64 KiB")
		}
		nextSource = updated
	}
	record.Title = title
	record.Revision++
	record.Check = nil
	record.UpdatedAt = time.Now().UTC()
	if err := s.writeRevision(record, []byte(nextSource)); err != nil {
		return draftRecord{}, "", nil, false, err
	}
	if err := s.removeCandidate(record.ID); err != nil {
		return draftRecord{}, "", nil, false, err
	}
	if err := s.saveRecord(*record); err != nil {
		return draftRecord{}, "", nil, false, err
	}
	if err := s.pruneRevisions(record.ID, record.Revision); err != nil {
		return draftRecord{}, "", nil, false, err
	}
	return *record, nextSource, nil, false, nil
}

func (s *DraftStore) writeRevision(record *draftRecord, source []byte) error {
	if err := ensureDraftDir(s.revisionsPath(record.ID)); err != nil {
		return err
	}
	return writeDraftFile(s.revisionPath(record.ID, record.Revision), source)
}

func (s *DraftStore) replayCheck(author Author, id string, receipt draftReceipt, payloadHash string) (any, error) {
	if receipt.PayloadHash != payloadHash {
		current := int64(0)
		if record, err := s.loadOwnedDraft(author, id); err == nil {
			current = record.Revision
		}
		return nil, &DraftConflictError{
			Reason: "requestId was already used with different arguments", CurrentRevision: current,
		}
	}
	var result DraftCheckResult
	if err := json.Unmarshal(receipt.Result, &result); err != nil {
		return nil, errDraftStorage
	}
	return result, nil
}

func (s *DraftStore) commitCheck(
	author Author, req DraftCheckRequest, payloadHash, id string, revision int64, checkResult CheckResult,
) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.loadOwnedDraft(author, id)
	if err != nil {
		return nil, err
	}
	if record.Revision != revision {
		return nil, &DraftConflictError{
			Reason: "draft changed while checking; list drafts and retry", CurrentRevision: record.Revision,
		}
	}
	state := draftCheckState{
		OK: checkResult.OK, BaseSelection: req.BaseSelection, DraftOnly: req.DraftOnly, AutoApply: !req.DraftOnly,
		Diagnostics: checkResult.Diagnostics, Revision: revision,
		CompilerVersion: checkResult.CompilerVersion, RecipeVersion: checkResult.RecipeVersion, Data: checkResult.Data,
	}
	if checkResult.OK {
		state.Digest = checkResult.Digest
		if err := ensureDraftDir(s.draftPath(id)); err != nil {
			return nil, err
		}
		if err := writeDraftFile(s.candidatePath(id), checkResult.Module); err != nil {
			return nil, err
		}
	} else if err := s.removeCandidate(id); err != nil {
		return nil, err
	}
	record.Check = &state
	record.UpdatedAt = time.Now().UTC()
	if err := s.saveRecord(*record); err != nil {
		return nil, err
	}
	response := DraftCheckResult{
		ID: id, Revision: revision, BaseSelection: state.BaseSelection, DraftOnly: state.DraftOnly, AutoApply: state.AutoApply,
		OK: state.OK, Digest: state.Digest, Diagnostics: state.Diagnostics,
	}
	if err := s.storeReceipt(author, "check", req.RequestID, payloadHash, response); err != nil {
		return nil, err
	}
	return response, nil
}

// ListDrafts returns this author's drafts, or one detail with source and diagnostics.
func (s *DraftStore) ListDrafts(_ context.Context, author Author, req DraftListRequest) (any, error) {
	if err := validateDraftAuthor(author); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.ID != "" {
		record, err := s.loadOwnedDraft(author, req.ID)
		if err != nil {
			return nil, err
		}
		summary, err := s.draftDetail(*record)
		if err != nil {
			return nil, err
		}
		return DraftListResult{Drafts: []DraftSummary{summary}}, nil
	}
	records, err := s.listOwned(author)
	if err != nil {
		return nil, err
	}
	summaries := make([]DraftSummary, 0, len(records))
	for _, record := range records {
		summaries = append(summaries, summarizeDraft(*record))
	}
	return DraftListResult{Drafts: summaries}, nil
}

func (s *DraftStore) draftDetail(record draftRecord) (DraftSummary, error) {
	summary := summarizeDraft(record)
	source, err := os.ReadFile(s.revisionPath(record.ID, record.Revision))
	if err != nil {
		return DraftSummary{}, draftStorageError(err)
	}
	summary.Source = string(source)
	summary.Types = cardRecipeTypes
	if record.Check != nil && record.Check.Revision == record.Revision {
		summary.Diagnostics = append([]CheckDiagnostic(nil), record.Check.Diagnostics...)
	}
	return summary, nil
}

func summarizeDraft(record draftRecord) DraftSummary {
	summary := DraftSummary{ID: record.ID, Title: record.Title, Revision: record.Revision}
	if record.Check != nil && record.Check.Revision == record.Revision {
		summary.Checked = true
		if record.Check.OK {
			summary.Digest = record.Check.Digest
		}
	}
	return summary
}

func (s *DraftStore) listOwned(author Author) ([]*draftRecord, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, errDraftStorage
	}
	var records []*draftRecord
	for _, entry := range entries {
		if !entry.IsDir() || !draftIDPattern.MatchString(entry.Name()) {
			continue
		}
		record, err := s.readRecord(entry.Name())
		if err != nil {
			if errors.Is(err, ErrDraftNotFound) {
				continue
			}
			return nil, err
		}
		if ownerMatches(record.Owner, author) {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records, nil
}

func (s *DraftStore) loadOwnedDraft(author Author, id string) (*draftRecord, error) {
	if !draftIDPattern.MatchString(id) {
		return nil, ErrDraftNotFound
	}
	record, err := s.readRecord(id)
	if err != nil {
		return nil, err
	}
	if !ownerMatches(record.Owner, author) {
		return nil, ErrDraftNotFound
	}
	return record, nil
}

func (s *DraftStore) readRecord(id string) (*draftRecord, error) {
	data, err := os.ReadFile(s.recordPath(id))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrDraftNotFound
		}
		return nil, errDraftStorage
	}
	var record draftRecord
	if err := json.Unmarshal(data, &record); err != nil || record.ID != id {
		return nil, errDraftStorage
	}
	return &record, nil
}

func ownerMatches(owner draftOwner, author Author) bool {
	return owner.UserID == author.UserID && owner.Synthetic == author.Synthetic &&
		owner.WorkspaceID == author.WorkspaceID
}

func (s *DraftStore) saveRecord(record draftRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return errDraftStorage
	}
	return writeDraftFile(s.recordPath(record.ID), data)
}

func (s *DraftStore) removeCandidate(id string) error {
	if err := os.Remove(s.candidatePath(id)); err != nil && !os.IsNotExist(err) {
		return errDraftStorage
	}
	return nil
}

func (s *DraftStore) pruneRevisions(id string, current int64) error {
	entries, err := os.ReadDir(s.revisionsPath(id))
	if err != nil {
		return errDraftStorage
	}
	oldest := current - draftMaxRevisions + 1
	if oldest < 1 {
		return nil
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, draftSourceExt) {
			continue
		}
		revision, err := strconv.ParseInt(strings.TrimSuffix(name, draftSourceExt), 10, 64)
		if err != nil || revision >= oldest {
			continue
		}
		if err := os.Remove(filepath.Join(s.revisionsPath(id), name)); err != nil && !os.IsNotExist(err) {
			return errDraftStorage
		}
	}
	return nil
}

func (s *DraftStore) loadReceipt(author Author, operation, requestID string) (draftReceipt, bool, error) {
	data, err := os.ReadFile(s.requestPath(author, operation, requestID))
	if err != nil {
		if os.IsNotExist(err) {
			return draftReceipt{}, false, nil
		}
		return draftReceipt{}, false, errDraftStorage
	}
	var receipt draftReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return draftReceipt{}, false, errDraftStorage
	}
	return receipt, true, nil
}

func (s *DraftStore) storeReceipt(author Author, operation, requestID, payloadHash string, result any) error {
	encoded, err := json.Marshal(result)
	if err != nil {
		return errDraftStorage
	}
	data, err := json.Marshal(draftReceipt{PayloadHash: payloadHash, Result: encoded})
	if err != nil {
		return errDraftStorage
	}
	if err := ensureDraftDir(filepath.Join(s.dir, draftRequestsName)); err != nil {
		return err
	}
	return writeDraftFile(s.requestPath(author, operation, requestID), data)
}

func ensureDraftDir(path string) error {
	if err := os.MkdirAll(path, draftDirPerm); err != nil {
		return errDraftStorage
	}
	if err := os.Chmod(path, draftDirPerm); err != nil {
		return errDraftStorage
	}
	return nil
}

func writeDraftFile(target string, data []byte) error {
	dir := filepath.Dir(target)
	file, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return errDraftStorage
	}
	temp := file.Name()
	cleanup := func() { _ = os.Remove(temp) }
	if err := file.Chmod(draftFilePerm); err != nil {
		_ = file.Close()
		cleanup()
		return errDraftStorage
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		cleanup()
		return errDraftStorage
	}
	if err := file.Close(); err != nil {
		cleanup()
		return errDraftStorage
	}
	if err := os.Rename(temp, target); err != nil {
		cleanup()
		return errDraftStorage
	}
	return nil
}

func draftStorageError(err error) error {
	if os.IsNotExist(err) {
		return ErrDraftNotFound
	}
	return errDraftStorage
}
