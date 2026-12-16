package journal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const ownerDirectoryName = "agentctl-journals"

const (
	ownerMarkerName                = ".owner"
	lostMarkerName                 = ".lost"
	journalInitializedMarkerPrefix = ".journal-initialized-"
)

// InitializeMarkerName authorizes the first journal creation inside an owned
// directory. Fresh owner preparation writes it and journal.Open consumes it;
// its absence with a missing database means retained state disappeared.
const InitializeMarkerName = ".initialize"

// StorageCapability is the protocol-facing result of checking retained
// storage. A missing or invalid root is not silently downgraded to legacy
// delivery when the caller requested durable delivery.
type StorageCapability struct {
	Version         uint32 `json:"version"`
	Durable         bool   `json:"durable"`
	Unresolved      bool   `json:"unresolved,omitempty"`
	Path            string `json:"path,omitempty"`
	Reason          string `json:"reason,omitempty"`
	EventBytes      int64  `json:"event_bytes,omitempty"`
	SubmissionBytes int64  `json:"submission_bytes,omitempty"`
	ReplayBytes     int64  `json:"replay_bytes,omitempty"`
}

// WithLimits advertises the optional event, submission, and replay budgets.
// The fields grant no ownership or dispatch authority; older peers omit them.
func (c StorageCapability) WithLimits(j *Journal) StorageCapability {
	if j != nil {
		c.EventBytes = j.MaxEventBytes()
		c.SubmissionBytes = j.MaxSubmissionBytes()
		c.ReplayBytes = j.MaxReplayBytes()
	}
	return c
}

// Location identifies the stable owner-scoped journal path. The path is
// independent of a worktree, native harness home, process ID, and binary path.
type Location struct {
	Root    string
	OwnerID string
	Path    string
}

func ResolveLocation(root, ownerID string) (Location, error) {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "." || !filepath.IsAbs(root) {
		return Location{}, fmt.Errorf("journal root must be an absolute path")
	}
	if !validOwnerID(ownerID) {
		return Location{}, fmt.Errorf("journal owner id is invalid")
	}
	return Location{
		Root:    root,
		OwnerID: ownerID,
		Path:    filepath.Join(root, ownerDirectoryName, ownerID, "delivery.bbolt"),
	}, nil
}

// CheckStorage verifies that the owner root can be retained. It creates only
// the owner directory; journal.Open remains the operation that initializes or
// validates the database format and reports corruption.
func CheckStorage(root, ownerID string) StorageCapability {
	location, err := ResolveLocation(root, ownerID)
	if err != nil {
		return StorageCapability{Version: CurrentProtocolVersion, Reason: "storage_not_durable"}
	}
	dir := filepath.Dir(location.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return StorageCapability{Version: CurrentProtocolVersion, Path: location.Path, Reason: "storage_unavailable"}
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return StorageCapability{Version: CurrentProtocolVersion, Path: location.Path, Reason: "storage_unavailable"}
	}
	if _, err := os.Stat(filepath.Join(dir, lostMarkerName)); err == nil {
		return StorageCapability{Version: CurrentProtocolVersion, Path: location.Path, Reason: "journal_lost"}
	}
	if _, err := os.Stat(filepath.Join(dir, ownerMarkerName)); err != nil {
		if !os.IsNotExist(err) {
			return StorageCapability{Version: CurrentProtocolVersion, Path: location.Path, Reason: "storage_unavailable"}
		}
		if err := os.WriteFile(filepath.Join(dir, ownerMarkerName), []byte(ownerID+"\n"), 0o600); err != nil {
			return StorageCapability{Version: CurrentProtocolVersion, Path: location.Path, Reason: "storage_unavailable"}
		}
		if err := os.WriteFile(filepath.Join(dir, InitializeMarkerName), []byte(ownerID+"\n"), 0o600); err != nil {
			return StorageCapability{Version: CurrentProtocolVersion, Path: location.Path, Reason: "storage_unavailable"}
		}
	}
	return StorageCapability{Version: CurrentProtocolVersion, Durable: true, Path: location.Path}
}

// PrepareFreshOwner writes the ownership and one-use initialization markers for
// an explicitly fresh journal path. It never creates or replaces a database.
func PrepareFreshOwner(path string) error {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." {
		return fmt.Errorf("journal path is required")
	}
	dir := filepath.Dir(path)
	owner := filepath.Base(dir)
	if !validOwnerID(owner) {
		return fmt.Errorf("journal owner directory name is invalid")
	}
	if err := validateFreshOwnerDirectory(dir); err != nil {
		return err
	}
	if err := ensureFreshJournalAbsent(path); err != nil {
		return err
	}
	if err := validateFreshOwnerMarkers(dir, owner); err != nil {
		return err
	}
	if err := ensureFreshOwnerDirectory(dir); err != nil {
		return err
	}
	if err := ensureFreshOwnerMarker(filepath.Join(dir, ownerMarkerName), owner); err != nil {
		return err
	}
	return ensureFreshInitializationMarker(filepath.Join(dir, InitializeMarkerName), owner)
}

func validateFreshOwnerMarkers(dir, owner string) error {
	if err := rejectFreshLostMarker(dir); err != nil {
		return err
	}
	for _, name := range []string{ownerMarkerName, InitializeMarkerName} {
		exists, regular, err := journalMarkerStatus(dir, name)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if !regular {
			return fmt.Errorf("journal marker %s is not a regular file", name)
		}
		existing, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("read journal marker %s: %w", name, err)
		}
		if strings.TrimSpace(string(existing)) != owner {
			return fmt.Errorf("journal marker %s does not match owner directory", name)
		}
	}
	return nil
}

func validateFreshOwnerDirectory(dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect journal owner directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("journal owner path is not a directory")
	}
	return nil
}

func ensureFreshOwnerDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create journal owner directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("secure journal owner directory: %w", err)
	}
	return nil
}

func ensureFreshJournalAbsent(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("fresh journal path already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect fresh journal path: %w", err)
	}
	if _, err := os.Lstat(journalInitializedMarkerPath(path)); err == nil {
		return fmt.Errorf("journal owner was already initialized")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect journal initialized marker: %w", err)
	}
	return nil
}

func rejectFreshLostMarker(dir string) error {
	exists, regular, err := journalMarkerStatus(dir, lostMarkerName)
	if err != nil || !exists {
		return err
	}
	if !regular {
		return fmt.Errorf("fresh journal owner lost marker is invalid")
	}
	return fmt.Errorf("fresh journal owner has a lost marker")
}

func ensureFreshOwnerMarker(path, owner string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(path, []byte(owner+"\n"), 0o600); err != nil {
			return fmt.Errorf("write journal owner marker: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect journal owner marker: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("journal owner marker is not a regular file")
	}
	existing, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read journal owner marker: %w", err)
	}
	if strings.TrimSpace(string(existing)) != owner {
		return fmt.Errorf("journal owner marker does not match owner directory")
	}
	return nil
}

func ensureFreshInitializationMarker(path, owner string) error {
	info, err := os.Lstat(path)
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("journal initialization marker is not a regular file")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect journal initialization marker: %w", err)
	}
	if err := os.WriteFile(path, []byte(owner+"\n"), 0o600); err != nil {
		return fmt.Errorf("write journal initialization marker: %w", err)
	}
	return nil
}

// FreshOwnerPrepared reports whether path is absent and its owner directory
// carries a matching fresh initialization authorization.
func FreshOwnerPrepared(path string) bool {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	dir := filepath.Dir(path)
	if _, err := os.Lstat(filepath.Join(dir, lostMarkerName)); err == nil {
		return false
	}
	ownerInfo, err := os.Lstat(filepath.Join(dir, ownerMarkerName))
	if err != nil || !ownerInfo.Mode().IsRegular() {
		return false
	}
	initInfo, err := os.Lstat(filepath.Join(dir, InitializeMarkerName))
	if err != nil || !initInfo.Mode().IsRegular() {
		return false
	}
	ownerBytes, err := os.ReadFile(filepath.Join(dir, ownerMarkerName))
	if err != nil {
		return false
	}
	initBytes, err := os.ReadFile(filepath.Join(dir, InitializeMarkerName))
	if err != nil {
		return false
	}
	owner := strings.TrimSpace(string(ownerBytes))
	return owner != "" && owner == filepath.Base(dir) && strings.TrimSpace(string(initBytes)) == owner
}

// MarkStorageLost is the explicit destructive cleanup operation. It removes
// the journal but leaves a tombstone so a recreated executor cannot advertise
// continuity for the old owner.
func MarkStorageLost(root, ownerID string) error {
	location, err := ResolveLocation(root, ownerID)
	if err != nil {
		return err
	}
	dir := filepath.Dir(location.Path)
	if err := os.Remove(location.Path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(filepath.Join(dir, InitializeMarkerName)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(journalInitializedMarkerPath(location.Path)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(filepath.Join(dir, lostMarkerName), []byte(ownerID+"\n"), 0o600)
}

// ValidOwnerID reports whether ownerID is a single safe storage owner name.
func ValidOwnerID(ownerID string) bool {
	return validOwnerID(ownerID)
}

func validOwnerID(ownerID string) bool {
	if ownerID == "" || ownerID == "." || ownerID == ".." || strings.TrimSpace(ownerID) != ownerID {
		return false
	}
	return !strings.ContainsAny(ownerID, `/\\`) && !strings.ContainsRune(ownerID, '\x00')
}
