package plugins

import (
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
// Previous (what Undo restores), at most one Pending change, its revision and
// last outcome. A change becomes live only when the author's browser claims it,
// reads the pinned bytes once, starts them and confirms. Anything else (failed
// start, expiry, restart) leaves Current untouched.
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
	cardSavePrune         cardSaveStep = "prune"
)

// cardStoreHooks lets tests inject a failure after one save step. Production
// stores leave hooks nil.
type cardStoreHooks struct {
	after func(step cardSaveStep) error
}

// CardVersion identifies one pinned module.
type CardVersion struct {
	DraftID       string `json:"id"`
	DraftRevision int64  `json:"draft"`
	Title         string `json:"title"`
	Digest        string `json:"digest"`
	// Data is what the checked recipe reads beyond the baseline.
	Data string `json:"data,omitempty"`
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
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
}

type cardReceipt struct {
	RequestID string `json:"requestId"`
	Hash      string `json:"hash"`
}

// cardJournal is the persisted version 2 journal. Step A holds at most one
// card entry; the shape already carries the journal-level fields.
type cardJournal struct {
	Version   int            `json:"version"`
	Owner     draftOwner     `json:"owner"`
	Sequence  uint64         `json:"sequence"`
	Cards     []cardEntry    `json:"cards"`
	Approvals []cardApproval `json:"approvals"`
	Receipts  []cardReceipt  `json:"receipts"`
}

type cardEntry struct {
	ID       string       `json:"id"`
	Current  *CardVersion `json:"current,omitempty"`
	Previous *CardVersion `json:"previous,omitempty"`
	CanUndo  bool         `json:"canUndo"`
	Revision uint64       `json:"revision"`
	Pending  *cardPending `json:"pending,omitempty"`
	Last     *CardOutcome `json:"last,omitempty"`
	Session  string       `json:"session"`
	Changed  uint64       `json:"changed"`
}

// cardRecord is the working view of the author's single card. The JSON tags
// also read the legacy card.json snapshot produced by older builds.
type cardRecord struct {
	Owner    draftOwner    `json:"owner"`
	Revision uint64        `json:"revision"`
	Current  *CardVersion  `json:"current,omitempty"`
	Previous *CardVersion  `json:"previous,omitempty"`
	CanUndo  bool          `json:"canUndo"`
	Pending  *cardPending  `json:"pending,omitempty"`
	Last     *CardOutcome  `json:"last,omitempty"`
	Receipts []cardReceipt `json:"receipts,omitempty"`
	// Approvals outlives Undo, so returning to a card does not ask again.
	Approvals []cardApproval `json:"approvals,omitempty"`

	hasEntry bool
	sequence uint64
	changed  uint64
	session  string
	legacy   bool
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
	switch {
	case err == nil:
		record, err := parseCardJournal(owner, data)
		if err != nil {
			return nil, err
		}
		if err := s.expirePending(record); err != nil {
			return nil, err
		}
		return record, nil
	case !os.IsNotExist(err):
		return nil, errCardStorage
	}
	return s.loadLegacy(owner)
}

func parseCardJournal(owner draftOwner, data []byte) (*cardRecord, error) {
	var journal cardJournal
	if json.Unmarshal(data, &journal) != nil || journal.Version != cardJournalVersion ||
		journal.Owner != owner || len(journal.Cards) > 1 {
		return nil, errCardStorage
	}
	record := &cardRecord{
		Owner: journal.Owner, Approvals: journal.Approvals, Receipts: journal.Receipts,
		sequence: journal.Sequence,
	}
	if len(journal.Cards) == 0 {
		return record, nil
	}
	entry := journal.Cards[0]
	record.hasEntry = true
	record.Revision, record.Current, record.Previous = entry.Revision, entry.Current, entry.Previous
	record.CanUndo, record.Pending, record.Last = entry.CanUndo, entry.Pending, entry.Last
	record.session, record.changed = entry.Session, entry.Changed
	return record, nil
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
	if !s.retireExpiredPending(record) {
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
	record.Last = &CardOutcome{Operation: p.Operation, Kind: p.Kind, Status: CardStatusExpired}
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
	data, err := json.Marshal(journal)
	if err != nil {
		return errCardStorage
	}
	if err := s.writeJournal(dir, s.journalPath(owner), data); err != nil {
		return errCardStorage
	}
	s.prune(record)
	if s.after(cardSavePrune) != nil {
		return errCardStorage
	}
	return nil
}

func (s *CardStore) journalOf(record *cardRecord) *cardJournal {
	journal := &cardJournal{
		Version: cardJournalVersion, Owner: record.Owner, Sequence: record.sequence,
		Cards: []cardEntry{}, Approvals: record.Approvals, Receipts: record.Receipts,
	}
	if journal.Approvals == nil {
		journal.Approvals = []cardApproval{}
	}
	if journal.Receipts == nil {
		journal.Receipts = []cardReceipt{}
	}
	if s.hasCardEntry(record) {
		journal.Cards = append(journal.Cards, cardEntry{
			ID: cardEntryID(record), Current: record.Current, Previous: record.Previous,
			CanUndo: record.CanUndo, Revision: record.Revision, Pending: record.Pending,
			Last: record.Last, Session: record.session, Changed: record.changed,
		})
	}
	return journal
}

func (s *CardStore) hasCardEntry(record *cardRecord) bool {
	return record.hasEntry || record.Current != nil || record.Previous != nil ||
		record.Pending != nil || record.Revision != 0 || record.Last != nil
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
	add(record.Current)
	add(record.Previous)
	if record.Pending != nil {
		add(&record.Pending.Target)
	}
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
	for _, version := range []*CardVersion{record.Current, record.Previous} {
		if version != nil {
			keep[version.Digest+cardModuleExt] = true
		}
	}
	if record.Pending != nil && record.Pending.Target.Digest != "" {
		keep[record.Pending.Target.Digest+cardModuleExt] = true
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
