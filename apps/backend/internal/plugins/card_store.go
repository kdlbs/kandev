package plugins

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// The chat card journal. An author has at most one live card per workspace. It
// is not an installed plugin: the only bytes it can ever serve are a module
// that Check produced from that author's own draft, so it carries no backend
// code, manifest or permission.
//
// card.json holds Current (what is live), Previous (what Undo restores) and at
// most one Pending change. A change becomes live only when the author's browser
// claims it, reads the pinned bytes once, starts them and confirms. Anything
// else (failed start, expiry, restart) leaves Current untouched.

const (
	cardDirName      = ".cards" // no plugin id starts with a dot
	cardRecordName   = "card.json"
	cardSharedMarker = "shared"
	cardModuleExt    = ".js"
	cardMaxReceipts  = 50
	cardPendingTTL   = 2 * time.Minute
	cardTrialTTL     = 2 * time.Minute

	CardKindApply    = "apply"
	CardKindRollback = "rollback"

	CardStatusPending  = "pending"
	CardStatusApplied  = "applied"
	CardStatusRestored = "restored"
	CardStatusRemoved  = "removed"
	CardStatusFailed   = "failed"
	CardStatusExpired  = "expired"
)

var errCardStorage = errors.New("card storage is unavailable")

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

// load reads the author's card and retires a pending change that can no longer
// complete. The caller holds s.mu.
func (s *CardStore) load(author Author) (*cardRecord, error) {
	owner := cardOwnerOf(author)
	record := &cardRecord{Owner: owner}
	data, err := os.ReadFile(filepath.Join(s.cardDir(owner), cardRecordName))
	switch {
	case os.IsNotExist(err):
		return record, nil
	case err != nil:
		return nil, errCardStorage
	}
	if json.Unmarshal(data, record) != nil || record.Owner != owner {
		return nil, errCardStorage
	}
	if p := record.Pending; p != nil && (p.Epoch != s.epoch || !s.now().Before(p.Expires)) {
		record.Pending = nil
		record.Last = &CardOutcome{Operation: p.Operation, Kind: p.Kind, Status: CardStatusExpired}
		if err := s.save(record); err != nil {
			return nil, err
		}
	}
	return record, nil
}

// save writes the record atomically, then drops unreferenced modules.
func (s *CardStore) save(record *cardRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return errCardStorage
	}
	dir := s.cardDir(record.Owner)
	if err := ensureDraftDir(s.dir); err != nil {
		return errCardStorage
	}
	if err := ensureDraftDir(dir); err != nil {
		return errCardStorage
	}
	if err := writeDraftFile(filepath.Join(dir, cardRecordName), data); err != nil {
		return errCardStorage
	}
	s.prune(record)
	return nil
}

func (s *CardStore) prune(record *cardRecord) {
	keep := map[string]bool{cardRecordName: true}
	for _, version := range []*CardVersion{record.Current, record.Previous} {
		if version != nil {
			keep[version.Digest+cardModuleExt] = true
		}
	}
	if record.Pending != nil && record.Pending.Target.Digest != "" {
		keep[record.Pending.Target.Digest+cardModuleExt] = true
	}
	entries, err := os.ReadDir(s.cardDir(record.Owner))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == cardModuleExt && !keep[entry.Name()] {
			_ = os.Remove(filepath.Join(s.cardDir(record.Owner), entry.Name()))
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
