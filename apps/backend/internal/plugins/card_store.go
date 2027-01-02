package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The chat card journal. It is not an installed plugin: the only bytes it can
// ever serve are a module that Check produced from that author's own draft, so
// it carries no backend code, manifest or permission.
//
// cards.json holds the journal as version 2. A card has Current (what is live),
// Previous (what Undo restores), History (up to 5 prior versions, newest last,
// with Previous kept equal to the top entry), at most one Pending change, its
// revision and last outcome. A change becomes live only when the author's
// browser claims it, reads the pinned bytes once, starts them and confirms.
// Anything else (failed start, expiry, restart) leaves Current untouched.
//
// Old installs kept one card in card.json and pinned its module as <digest>.js.
// Those files are a frozen snapshot: they are read to convert an old install
// and are never written or removed. New modules are <digest>.mod.

const (
	cardDirName         = ".cards" // no plugin id starts with a dot
	cardJournalName     = "cards.json"
	cardJournalVersion  = 2
	legacyCardRecord    = "card.json"
	cardSharedMarker    = "shared"
	cardModuleExt       = ".mod"
	legacyCardModuleExt = ".js"
	cardMaxReceipts     = 50
	cardMaxHistory      = 5
	cardPendingTTL      = 2 * time.Minute
	cardTrialTTL        = 2 * time.Minute

	CardKindApply    = "apply"
	CardKindRollback = "rollback"
	CardKindRemove   = "remove"

	CardStatusPending  = "pending"
	CardStatusApplied  = "applied"
	CardStatusRestored = "restored"
	CardStatusRemoved  = "removed"
	CardStatusFailed   = "failed"
	CardStatusExpired  = "expired"
)

var errCardStorage = errors.New("card storage is unavailable")

type cardSaveStep string

const (
	cardSaveModule        cardSaveStep = "module"
	cardSaveModuleDir     cardSaveStep = "module-dir"
	cardSaveJournalTemp   cardSaveStep = "journal-temp"
	cardSaveJournalRename cardSaveStep = "journal-rename"
	cardSaveJournalDir    cardSaveStep = "journal-dir"
	cardSaveRefresh       cardSaveStep = "refresh"
	cardSavePrune         cardSaveStep = "prune"
)

// cardStoreHooks lets tests inject a failure after one save step. Production
// stores leave hooks nil.
type cardStoreHooks struct {
	after func(step cardSaveStep) error
}

// CardVersion identifies one pinned module.
type CardVersion struct {
	DraftID         string `json:"id"`
	DraftRevision   int64  `json:"draft"`
	Title           string `json:"title"`
	Digest          string `json:"digest"`
	OriginTaskID    string `json:"originTaskId,omitempty"`
	OriginSessionID string `json:"originSessionId,omitempty"`
	// Data is what the checked recipe reads beyond the baseline.
	Data   string `json:"data,omitempty"`
	Source string `json:"source,omitempty"`
}

type cardPending struct {
	Operation string      `json:"operation"`
	Kind      string      `json:"kind"`
	Target    CardVersion `json:"target"`
	Base      uint64      `json:"base"`
	Epoch     string      `json:"epoch"`
	Expires   time.Time   `json:"expires"`
	Handle    string      `json:"handle,omitempty"`
	Session   string      `json:"session,omitempty"`
	Read      bool        `json:"read,omitempty"`
}

// CardOutcome reports the latest change.
type CardOutcome struct {
	Operation string     `json:"operation"`
	Kind      string     `json:"kind"`
	Status    string     `json:"status"`
	Reason    string     `json:"reason,omitempty"`
	ID        string     `json:"id,omitempty"`
	Title     string     `json:"title,omitempty"`
	ResultAt  *time.Time `json:"resultAt,omitempty"`
}

func cardResultAt(now time.Time) *time.Time { return &now }

type cardReceipt struct {
	RequestID string `json:"requestId"`
	Hash      string `json:"hash"`
}

// cardJournal is the persisted version 2 journal with up to six cards.
type cardJournal struct {
	Version   int            `json:"version"`
	Owner     draftOwner     `json:"owner"`
	Sequence  uint64         `json:"sequence"`
	Cards     []cardEntry    `json:"cards"`
	Approvals []cardApproval `json:"approvals"`
	Receipts  []cardReceipt  `json:"receipts"`
}

type cardPageUndo struct {
	Page    bool `json:"page"`
	CanUndo bool `json:"canUndo"`
}

func copyPageUndo(p *cardPageUndo) *cardPageUndo {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

type cardEntry struct {
	ID             string                     `json:"id"`
	Current        *CardVersion               `json:"current,omitempty"`
	Previous       *CardVersion               `json:"previous,omitempty"`
	History        []CardVersion              `json:"history,omitempty"`
	CanUndo        bool                       `json:"canUndo"`
	Revision       uint64                     `json:"revision"`
	Pending        *cardPending               `json:"pending,omitempty"`
	Last           *CardOutcome               `json:"last,omitempty"`
	Session        string                     `json:"session"`
	Changed        uint64                     `json:"changed"`
	Page           bool                       `json:"page,omitempty"`
	HomeHidden     bool                       `json:"homeHidden,omitempty"`
	PageUndo       *cardPageUndo              `json:"pageUndo,omitempty"`
	Saved          map[string]json.RawMessage `json:"saved,omitempty"`
	SavedRevisions map[string]uint64          `json:"savedRevisions,omitempty"`
	DataUndo       *cardDataUndo              `json:"dataUndo,omitempty"`
	LastChatChange string                     `json:"lastChatChange,omitempty"`
	DataReceipts   map[string]cardDataReceipt `json:"dataReceipts,omitempty"`
	RuntimeErrors  []CardRuntimeError         `json:"runtimeErrors,omitempty"`
}

// cardRecord is the working view of the author's single card. The JSON tags
// also read the legacy card.json snapshot produced by older builds.
type cardRecord struct {
	Owner          draftOwner                 `json:"owner"`
	Revision       uint64                     `json:"revision"`
	Current        *CardVersion               `json:"current,omitempty"`
	Previous       *CardVersion               `json:"previous,omitempty"`
	History        []CardVersion              `json:"history,omitempty"`
	CanUndo        bool                       `json:"canUndo"`
	Pending        *cardPending               `json:"pending,omitempty"`
	Last           *CardOutcome               `json:"last,omitempty"`
	Page           bool                       `json:"page,omitempty"`
	HomeHidden     bool                       `json:"homeHidden,omitempty"`
	PageUndo       *cardPageUndo              `json:"pageUndo,omitempty"`
	Saved          map[string]json.RawMessage `json:"saved,omitempty"`
	SavedRevisions map[string]uint64          `json:"savedRevisions,omitempty"`
	DataUndo       *cardDataUndo              `json:"dataUndo,omitempty"`
	LastChatChange string                     `json:"lastChatChange,omitempty"`
	DataReceipts   map[string]cardDataReceipt `json:"dataReceipts,omitempty"`
	RuntimeErrors  []CardRuntimeError         `json:"-"`
	Receipts       []cardReceipt              `json:"receipts,omitempty"`
	// Approvals outlives Undo, so returning to a card does not ask again.
	Approvals []cardApproval `json:"approvals,omitempty"`

	refreshes       map[string]cardRefreshSchedule
	defaultTimezone string

	hasEntry bool
	sequence uint64
	changed  uint64
	session  string
	legacy   bool

	entries  []cardEntry
	selected int
}

func cardOwnerOf(author Author) draftOwner {
	return draftOwner{UserID: author.UserID, Synthetic: author.Synthetic, WorkspaceID: author.WorkspaceID}
}

func (s *CardStore) cardDir(owner draftOwner) string {
	return filepath.Join(s.dir, sha256Hex([]byte(owner.UserID + "\x00" +
		strconv.FormatBool(owner.Synthetic) + "\x00" + owner.WorkspaceID))[:32])
}

func (s *CardStore) modulePath(owner draftOwner, digest string) string {
	return filepath.Join(s.cardDir(owner), digest+cardModuleExt)
}

func (s *CardStore) legacyModulePath(owner draftOwner, digest string) string {
	return filepath.Join(s.cardDir(owner), digest+legacyCardModuleExt)
}

func (s *CardStore) journalPath(owner draftOwner) string {
	return filepath.Join(s.cardDir(owner), cardJournalName)
}

func (s *CardStore) legacyRecordPath(owner draftOwner) string {
	return filepath.Join(s.cardDir(owner), legacyCardRecord)
}

func (s *CardStore) after(step cardSaveStep) error {
	if s.hooks == nil || s.hooks.after == nil {
		return nil
	}
	return s.hooks.after(step)
}

// load reads the author's journal and retires a pending change that can no
// longer complete. The caller holds s.mu.
func (s *CardStore) load(author Author) (*cardRecord, error) {
	owner := cardOwnerOf(author)
	data, err := os.ReadFile(s.journalPath(owner))
	var record *cardRecord
	switch {
	case err == nil:
		record, err = parseCardJournal(owner, data)
		if err != nil {
			return nil, err
		}
		if err := s.expirePending(record); err != nil {
			return nil, err
		}
	case !os.IsNotExist(err):
		return nil, errCardStorage
	default:
		record, err = s.loadLegacy(owner)
		if err != nil {
			return nil, err
		}
	}
	s.loadRefreshIntoRecord(record, owner)
	return record, nil
}

func parseCardJournal(owner draftOwner, data []byte) (*cardRecord, error) {
	var journal cardJournal
	if json.Unmarshal(data, &journal) != nil || journal.Version != cardJournalVersion ||
		journal.Owner != owner {
		return nil, errCardStorage
	}
	record := &cardRecord{
		Owner: journal.Owner, Approvals: journal.Approvals, Receipts: journal.Receipts,
		sequence: journal.Sequence, entries: journal.Cards, selected: -1,
	}
	if len(journal.Cards) == 0 {
		return record, nil
	}
	record.hasEntry = true
	record.selectEntry(0)
	return record, nil
}

func cloneCardHistory(history []CardVersion) []CardVersion {
	if len(history) == 0 {
		return nil
	}
	out := make([]CardVersion, len(history))
	copy(out, history)
	return out
}

func cardHistoryOf(previous *CardVersion, history []CardVersion) []CardVersion {
	if len(history) > 0 {
		out := cloneCardHistory(history)
		if len(out) > cardMaxHistory {
			out = out[len(out)-cardMaxHistory:]
		}
		return out
	}
	if previous != nil {
		return []CardVersion{*previous}
	}
	return nil
}

func syncCardPrevious(previous **CardVersion, history []CardVersion) {
	if len(history) == 0 {
		*previous = nil
		return
	}
	top := history[len(history)-1]
	*previous = &top
}

func pushCardHistory(previous *CardVersion, history []CardVersion, version CardVersion) []CardVersion {
	out := append(cardHistoryOf(previous, history), version)
	if len(out) > cardMaxHistory {
		out = out[len(out)-cardMaxHistory:]
	}
	return out
}

func popCardHistory(previous *CardVersion, history []CardVersion) []CardVersion {
	out := cardHistoryOf(previous, history)
	if len(out) <= 1 {
		return nil
	}
	return out[:len(out)-1]
}

func entryFromRecord(r *cardRecord) cardEntry {
	id := cardEntryID(r)
	if r.Current == nil && r.Previous == nil && r.Pending == nil && r.Last != nil &&
		(leftoverStatus(r.Last) || r.Last.Status == CardStatusRemoved) && r.Last.ID != "" {
		id = r.Last.ID
	}
	return cardEntry{
		ID: id, Current: r.Current, Previous: r.Previous, History: cloneCardHistory(r.History), CanUndo: r.CanUndo,
		Revision: r.Revision, Pending: r.Pending, Last: r.Last,
		Session: r.session, Changed: r.changed,
		Page: r.Page, HomeHidden: r.HomeHidden, PageUndo: copyPageUndo(r.PageUndo), Saved: cloneCardSaved(r.Saved),
		SavedRevisions: cloneSavedRevisions(r.SavedRevisions), DataUndo: cloneCardDataUndo(r.DataUndo), LastChatChange: r.LastChatChange,
		DataReceipts:  cloneCardDataReceipts(r.DataReceipts),
		RuntimeErrors: cloneCardRuntimeErrors(r.RuntimeErrors),
	}
}

func (r *cardRecord) hasLegacyEntry() bool {
	return r.hasEntry || r.Current != nil || r.Previous != nil || r.Pending != nil ||
		r.Revision != 0 || r.Last != nil
}

func (r *cardRecord) ensureEntries() {
	if len(r.entries) == 0 && r.hasLegacyEntry() {
		r.entries = []cardEntry{entryFromRecord(r)}
		r.selected = 0
	}
}

// selectEntry mirrors one persisted card into the working fields used by the
// single-card APIs. Callers flush the selected entry before switching away.
func (r *cardRecord) selectEntry(i int) {
	if i < 0 || i >= len(r.entries) {
		return
	}
	r.selected = i
	entry := r.entries[i]
	r.Revision, r.Current, r.Previous = entry.Revision, entry.Current, entry.Previous
	r.History = cloneCardHistory(entry.History)
	if len(r.History) > 0 {
		syncCardPrevious(&r.Previous, r.History)
	}
	r.CanUndo, r.Pending, r.Last = entry.CanUndo, entry.Pending, entry.Last
	r.Page, r.HomeHidden, r.PageUndo = entry.Page, entry.HomeHidden, copyPageUndo(entry.PageUndo)
	r.Saved = cloneCardSaved(entry.Saved)
	r.SavedRevisions = cloneSavedRevisions(entry.SavedRevisions)
	r.DataUndo = cloneCardDataUndo(entry.DataUndo)
	r.LastChatChange = entry.LastChatChange
	r.DataReceipts = cloneCardDataReceipts(entry.DataReceipts)
	r.RuntimeErrors = cloneCardRuntimeErrors(entry.RuntimeErrors)
	r.session, r.changed, r.hasEntry = entry.Session, entry.Changed, true
}

func (r *cardRecord) flushSelected() {
	if r.selected >= 0 && r.selected < len(r.entries) {
		if r.Current == nil && r.Previous == nil && r.Pending == nil {
			r.Page, r.HomeHidden, r.PageUndo = false, false, nil
			r.History = nil
		}
		if !r.Page {
			r.HomeHidden = false
		}
		if r.Current == nil {
			r.RuntimeErrors = nil
		}
		r.entries[r.selected] = entryFromRecord(r)
	}
}

func (s *CardStore) loadLegacy(owner draftOwner) (*cardRecord, error) {
	record, err := s.readLegacyRecord(owner)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return &cardRecord{Owner: owner}, nil
	}
	record.hasEntry = true
	record.legacy = true
	s.retireExpiredPending(record)
	if err := s.persist(record); err != nil {
		return nil, err
	}
	return record, nil
}

func (s *CardStore) readLegacyRecord(owner draftOwner) (*cardRecord, error) {
	data, err := os.ReadFile(s.legacyRecordPath(owner))
	switch {
	case os.IsNotExist(err):
		return nil, nil
	case err != nil:
		return nil, errCardStorage
	}
	record := &cardRecord{}
	if json.Unmarshal(data, record) != nil || record.Owner != owner {
		return nil, errCardStorage
	}
	return record, nil
}

func (s *CardStore) expirePending(record *cardRecord) error {
	changed := false
	for i := range record.entries {
		record.selectEntry(i)
		if s.retireExpiredPending(record) {
			record.flushSelected()
			changed = true
		}
	}
	if len(record.entries) > 0 && (record.selected < 0 || record.selected >= len(record.entries)) {
		record.selectEntry(0)
	}
	if !changed {
		return nil
	}
	return s.save(record)
}

func (s *CardStore) retireExpiredPending(record *cardRecord) bool {
	p := record.Pending
	if p == nil || (p.Epoch == s.epoch && s.now().Before(p.Expires)) {
		return false
	}
	record.Pending = nil
	record.Last = &CardOutcome{
		Operation: p.Operation, Kind: p.Kind, Status: CardStatusExpired,
		ID: p.Target.DraftID, Title: p.Target.Title,
		ResultAt: cardResultAt(s.now()),
	}
	return true
}

// save writes the ordered journal atomically, then drops unreferenced modules.
func (s *CardStore) save(record *cardRecord) error {
	return s.persist(record)
}

// persist flushes converted modules, writes the journal atomically, then
// removes unreferenced modules. Sequence changes are recorded by Apply and
// Rollback when a chat is named, never by saving as such.
func (s *CardStore) persist(record *cardRecord) error {
	owner := record.Owner
	dir := s.cardDir(owner)
	if err := ensureDraftDir(s.dir); err != nil {
		return errCardStorage
	}
	if err := ensureDraftDir(dir); err != nil {
		return errCardStorage
	}
	if record.legacy {
		if err := s.copyLegacyModules(record); err != nil {
			return errCardStorage
		}
		if err := s.syncModuleDir(owner); err != nil {
			return errCardStorage
		}
		record.legacy = false
	}
	journal := s.journalOf(record)
	record.hasEntry = len(journal.Cards) > 0
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(journal); err != nil {
		return errCardStorage
	}
	if err := s.writeJournal(dir, s.journalPath(owner), data.Bytes()); err != nil {
		return errCardStorage
	}
	s.prune(record)
	if s.after(cardSavePrune) != nil {
		return errCardStorage
	}
	return nil
}

func (s *CardStore) journalOf(record *cardRecord) *cardJournal {
	record.ensureEntries()
	record.flushSelected()
	enforceLeftoverLimit(record)
	pruneCardApprovals(record)
	journal := &cardJournal{
		Version: cardJournalVersion, Owner: record.Owner, Sequence: record.sequence,
		Cards: append([]cardEntry{}, record.entries...), Approvals: record.Approvals,
		Receipts: record.Receipts,
	}
	if journal.Approvals == nil {
		journal.Approvals = []cardApproval{}
	}
	if journal.Receipts == nil {
		journal.Receipts = []cardReceipt{}
	}
	return journal
}

func cardEntryID(record *cardRecord) string {
	switch {
	case record.Current != nil:
		return record.Current.DraftID
	case record.Pending != nil:
		return record.Pending.Target.DraftID
	case record.Previous != nil:
		return record.Previous.DraftID
	default:
		return ""
	}
}

func (s *CardStore) writeJournal(dir, target string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".cards-*")
	if err != nil {
		return errCardStorage
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	if err := tmp.Chmod(draftFilePerm); err != nil {
		_ = tmp.Close()
		cleanup()
		return errCardStorage
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return errCardStorage
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return errCardStorage
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return errCardStorage
	}
	if err := s.after(cardSaveJournalTemp); err != nil {
		cleanup()
		return errCardStorage
	}
	if err := os.Rename(tmpPath, target); err != nil {
		cleanup()
		return errCardStorage
	}
	if err := s.after(cardSaveJournalRename); err != nil {
		return errCardStorage
	}
	if err := syncApprovalLedgerDirectory(dir); err != nil {
		return errCardStorage
	}
	if err := s.after(cardSaveJournalDir); err != nil {
		return errCardStorage
	}
	return nil
}

func (s *CardStore) copyLegacyModules(record *cardRecord) error {
	for _, digest := range referencedCardDigests(record) {
		data, err := os.ReadFile(s.legacyModulePath(record.Owner, digest))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return errCardStorage
		}
		if sha256Hex(data) != digest {
			continue
		}
		if err := s.writeCardModule(record.Owner, digest, data); err != nil {
			return err
		}
	}
	return nil
}

func referencedCardDigests(record *cardRecord) []string {
	seen := map[string]bool{}
	digests := make([]string, 0, 3)
	add := func(version *CardVersion) {
		if version == nil || version.Digest == "" || seen[version.Digest] {
			return
		}
		seen[version.Digest] = true
		digests = append(digests, version.Digest)
	}
	addEntry := func(entry cardEntry) {
		add(entry.Current)
		add(entry.Previous)
		for i := range entry.History {
			add(&entry.History[i])
		}
		if entry.Pending != nil {
			add(&entry.Pending.Target)
		}
	}
	if len(record.entries) > 0 {
		for _, entry := range record.entries {
			addEntry(entry)
		}
		return digests
	}
	addEntry(entryFromRecord(record))
	return digests
}

func (s *CardStore) writeCardModule(owner draftOwner, digest string, data []byte) error {
	dir := s.cardDir(owner)
	if err := ensureDraftDir(dir); err != nil {
		return errCardStorage
	}
	tmp, err := os.CreateTemp(dir, ".mod-*")
	if err != nil {
		return errCardStorage
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	if err := tmp.Chmod(draftFilePerm); err != nil {
		_ = tmp.Close()
		cleanup()
		return errCardStorage
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return errCardStorage
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return errCardStorage
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return errCardStorage
	}
	if err := os.Rename(tmpPath, s.modulePath(owner, digest)); err != nil {
		cleanup()
		return errCardStorage
	}
	if s.after(cardSaveModule) != nil {
		return errCardStorage
	}
	return nil
}

func (s *CardStore) syncModuleDir(owner draftOwner) error {
	if err := syncApprovalLedgerDirectory(s.cardDir(owner)); err != nil {
		return errCardStorage
	}
	if s.after(cardSaveModuleDir) != nil {
		return errCardStorage
	}
	return nil
}

func (s *CardStore) prune(record *cardRecord) {
	keep := map[string]bool{}
	for _, digest := range referencedCardDigests(record) {
		keep[digest+cardModuleExt] = true
	}
	dir := s.cardDir(record.Owner)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".cards-") || strings.HasPrefix(name, ".mod-") {
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		if filepath.Ext(name) == cardModuleExt && !keep[name] {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// verifiedModule returns pinned bytes only while they match their digest.
func (s *CardStore) verifiedModule(owner draftOwner, digest string) ([]byte, error) {
	data, err := os.ReadFile(s.modulePath(owner, digest))
	if err != nil || sha256Hex(data) != digest {
		return nil, ErrDraftNotFound
	}
	return data, nil
}

func (r *cardRecord) replayed(requestID, hash string) (bool, error) {
	for _, receipt := range r.Receipts {
		if receipt.RequestID != requestID {
			continue
		}
		if receipt.Hash != hash {
			return false, &DraftConflictError{
				Reason: "requestId was already used with different arguments", CurrentRevision: int64(r.Revision),
			}
		}
		return true, nil
	}
	return false, nil
}

func (r *cardRecord) remember(requestID, hash string) {
	r.Receipts = append(r.Receipts, cardReceipt{RequestID: requestID, Hash: hash})
	if extra := len(r.Receipts) - cardMaxReceipts; extra > 0 {
		r.Receipts = r.Receipts[extra:]
	}
}

// NewCardStore opens the journal under pluginsDir. solo reports whether this
// install has exactly one human; an error counts as no.
func NewCardStore(pluginsDir string, drafts cardDrafts, solo SoloCheck, changed func()) *CardStore {
	return &CardStore{
		dir: filepath.Join(pluginsDir, cardDirName), drafts: drafts, solo: solo,
		changed: changed, now: time.Now, epoch: uuid.NewString(),
	}
}
