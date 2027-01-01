package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kandev/kandev/internal/plugins/store"
)

const uiDir = ".ui-only"
const uiRecordFile = "record.json"

var errUIConflict = errors.New("UI-only installation unavailable or changed")
var errUIInstallDenied = errors.New("UI-only installation requires an instance administrator")
var uiID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

type uiLifecycle struct {
	floor           string
	testHostVersion string
	blocked         bool
	trials          sync.Map
	denied          sync.Map
}

type uiDescriptor struct {
	DisplayName                                                                     string `json:"DisplayName,omitempty"`
	Bundle                                                                          string `json:"Bundle,omitempty"`
	ID, Kind, Version, Source, Digest, ManifestHash, EntryHash, Minimum, ApprovedBy string
	ApprovedAt                                                                      time.Time
}

type uiRecord struct {
	Schema                     int
	ID, Installation           string
	Revision                   uint64
	Enabled, Removing          bool
	Current, Previous, Pending *uiDescriptor
	Operation, Outcome         string
}

func uiHash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func uiMarker(dir string) bool {
	root := filepath.Join(dir, uiDir)
	fi, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return false
	}
	if err != nil || !fi.IsDir() {
		return true
	}
	_, err = os.Lstat(filepath.Join(root, "DISABLED"))
	return !os.IsNotExist(err)
}

func (s *Service) uiReserved(id string) bool {
	if s.pluginsDir == "" || !uiID.MatchString(id) {
		return false
	}
	root := filepath.Join(s.pluginsDir, uiDir)
	fi, err := os.Lstat(root)
	if err != nil || !fi.IsDir() {
		return false
	}
	_, err = os.Lstat(filepath.Join(root, id))
	return err == nil
}

func (s *Service) uiCollision(id string) bool {
	if s.registry != nil {
		if _, ok := s.registry.Get(id); ok {
			return true
		}
	}
	if s.store == nil {
		return false
	}
	_, err := s.store.Get(id)
	return !errors.Is(err, store.ErrNotFound)
}

func (s *Service) uiHostVersion() string {
	if s.uiOnly.testHostVersion != "" {
		return s.uiOnly.testHostVersion
	}
	return s.KandevVersion()
}

func (s *Service) stageUI(root *os.Root, policy pkgtar.UIOnlyPolicy, data []byte, attempt, source string) (string, *manifest.Manifest, *uiDescriptor, error) {
	temp := filepath.Join(attempt, uiStagePayload)
	staged, err := policy.Extract(bytes.NewReader(data), filepath.Join(s.pluginsDir, temp), s.uiHostVersion())
	if err != nil {
		return "", nil, nil, err
	}
	m := staged.Manifest
	raw, err := root.ReadFile(filepath.Join(temp, manifestFileName))
	if err != nil {
		return "", nil, nil, err
	}
	entry, err := root.ReadFile(filepath.Join(temp, m.UI.Bundle))
	if err != nil {
		return "", nil, nil, err
	}
	d := &uiDescriptor{
		ID: m.ID, Kind: m.PackageKind, Version: m.Version, Minimum: m.MinKandevVersion, DisplayName: m.DisplayName, Bundle: m.UI.Bundle,
		Source: source, Digest: uiHash(data), ManifestHash: uiHash(raw), EntryHash: uiHash(entry),
	}
	return temp, m, d, nil
}

func (s *Service) routePackage(ctx context.Context, r io.Reader, source string) (*store.Record, error) {
	if !s.workbenchEnabled {
		return s.install(ctx, r, nil)
	}
	data, err := io.ReadAll(io.LimitReader(r, pkgtar.MaxPackageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read plugin archive: %w", err)
	}
	if len(data) > pkgtar.MaxPackageBytes {
		return nil, pkgtar.ErrPackageTooLarge
	}
	policy := pkgtar.UIOnlyPolicy{Floor: s.uiOnly.floor}
	candidate, err := policy.Inspect(bytes.NewReader(data))
	if err != nil || candidate.PackageKind != manifest.UIOnlyKind {
		return s.install(ctx, bytes.NewReader(data), nil)
	}
	actor, ok := authn.IdentityFromContext(ctx)
	if !ok || !s.uiAdmin(ctx, actor) {
		return nil, errUIInstallDenied
	}
	if s.uiOnly.blocked {
		return nil, errUIConflict
	}
	root, err := os.OpenRoot(s.pluginsDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	if err = uiEnsureDir(root, uiDir); err != nil {
		return nil, err
	}
	expected, err := uiRevision(root, candidate.ID)
	if err != nil {
		return nil, err
	}
	attempt := filepath.Join(uiDir, uiStagePrefix+uuid.NewString())
	if err = beginUIStage(root, attempt, candidate); err != nil {
		return nil, err
	}
	defer func() { _ = cleanUIStage(root, attempt) }()
	temp, m, d, err := s.stageUI(root, policy, data, attempt, source)
	if err != nil {
		return nil, err
	}
	return s.commitStagedUI(ctx, root, actor, expected, temp, m, d)
}

func (s *Service) commitStagedUI(ctx context.Context, root *os.Root, actor authn.Identity, expected uiSelection, temp string, m *manifest.Manifest, d *uiDescriptor) (*store.Record, error) {
	s.agentToolInstallMu.Lock()
	defer s.agentToolInstallMu.Unlock()
	lock := s.lifecycleLocks.lockFor(m.ID)
	lock.Lock()
	defer lock.Unlock()
	if !s.uiAdmin(ctx, actor) {
		return nil, errUIInstallDenied
	}
	current, err := uiRevision(root, m.ID)
	if err != nil {
		return nil, err
	}
	if current != expected || s.uiCollision(m.ID) {
		return nil, errUIConflict
	}
	rec, err := s.adoptUI(root, temp, d)
	if err != nil {
		return nil, err
	}
	s.notifyUIChange()
	return &store.Record{Manifest: manifest.Manifest{PackageKind: m.PackageKind, ID: m.ID, Version: m.Version, DisplayName: m.DisplayName}, Status: StatusDisabled, InstallationID: rec.Installation}, nil
}

func uiEnsureDir(root *os.Root, name string) error {
	if err := root.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	fi, err := root.Lstat(name)
	if err != nil || !fi.IsDir() {
		return errUIConflict
	}
	return nil
}

func checkExistingUIAdoption(rec *uiRecord, d *uiDescriptor) (reuse bool, err error) {
	if rec.Removing {
		return false, errUIConflict
	}
	if rec.Pending != nil {
		if rec.Pending.Digest == d.Digest {
			return true, nil
		}
		return false, errUIConflict
	}
	if rec.Current == nil {
		return false, nil
	}
	if rec.Current.Digest == d.Digest {
		return true, nil
	}
	if manifest.CompareVersions(d.Version, rec.Current.Version) <= 0 {
		return false, errUIConflict
	}
	return false, nil
}

func (s *Service) adoptUI(root *os.Root, temp string, d *uiDescriptor) (*uiRecord, error) {
	base := filepath.Join(uiDir, d.ID)
	if !s.uiReserved(d.ID) {
		return createUI(root, temp, d)
	}
	rec, err := loadUI(root, d.ID)
	if err != nil {
		return nil, errUIConflict
	}
	reuse, err := checkExistingUIAdoption(rec, d)
	if err != nil || reuse {
		return rec, err
	}
	versions := filepath.Join(base, "versions")
	if err := uiEnsureDir(root, versions); err != nil {
		return nil, err
	}
	dest := filepath.Join(versions, d.Version)
	if _, err := root.Lstat(dest); !os.IsNotExist(err) {
		return nil, errUIConflict
	}
	if err := writeUIOwner(root, temp, rec.Installation, d); err != nil {
		return nil, err
	}
	if err := root.Rename(temp, dest); err != nil {
		return nil, err
	}
	rec.Pending = d
	if err := saveUI(root, rec, uuid.NewString(), "stage"); err != nil {
		_ = deleteUIVersion(root, rec, d)
		return nil, err
	}
	return rec, nil
}

// First install appears atomically with its record, even on interruption.
func createUI(root *os.Root, temp string, d *uiDescriptor) (*uiRecord, error) {
	r := &uiRecord{Schema: 1, ID: d.ID, Installation: uuid.NewString(), Pending: d,
		Revision: 1, Operation: uuid.NewString(), Outcome: "stage"}
	base := filepath.Join(filepath.Dir(temp), r.ID)
	if err := root.MkdirAll(filepath.Join(base, "versions"), 0700); err != nil {
		return nil, err
	}
	if err := writeUIOwner(root, temp, r.Installation, d); err != nil {
		return nil, err
	}
	if err := root.Rename(temp, filepath.Join(base, "versions", d.Version)); err != nil {
		return nil, err
	}
	if err := writeUIJSON(root, filepath.Join(base, uiRecordFile), r); err != nil {
		return nil, err
	}
	if err := root.Rename(base, filepath.Join(uiDir, r.ID)); err != nil {
		return nil, err
	}
	return r, nil
}

func loadUI(root *os.Root, id string) (*uiRecord, error) {
	if !uiID.MatchString(id) {
		return nil, errUIConflict
	}
	base := filepath.Join(uiDir, id)
	for _, name := range []string{uiDir, base} {
		fi, err := root.Lstat(name)
		if err != nil || !fi.IsDir() {
			return nil, errUIConflict
		}
	}
	record := filepath.Join(base, uiRecordFile)
	_, statErr := root.Lstat(record)
	journal := os.IsNotExist(statErr)
	if journal {
		record = uiRemovalPath(id)
	}
	return readUIRecord(root, record, id, journal)
}

func validUIDescriptor(id string, d *uiDescriptor) bool {
	return d == nil || (d.ID == id && d.Kind == manifest.UIOnlyKind && uiID.MatchString(d.Version) && len(d.Digest) == 64)
}

func validUIRecord(rec *uiRecord, id string, journal bool) bool {
	if rec.Schema != 1 || rec.ID != id || uuid.Validate(rec.Installation) != nil || rec.Revision == 0 {
		return false
	}
	for _, d := range []*uiDescriptor{rec.Current, rec.Pending, rec.Previous} {
		if !validUIDescriptor(id, d) {
			return false
		}
	}
	if journal && (!rec.Removing || rec.Enabled) {
		return false
	}
	return !rec.Enabled || rec.Current != nil
}

func readUIRecord(root *os.Root, path, id string, journal bool) (*uiRecord, error) {
	data, err := uiRead(root, path, 1<<20)
	var rec uiRecord
	if err != nil || json.Unmarshal(data, &rec) != nil || !validUIRecord(&rec, id, journal) {
		return nil, errUIConflict
	}
	return &rec, nil
}

func uiRead(root *os.Root, name string, limit int64) ([]byte, error) {
	fi, err := root.Lstat(name)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, errUIConflict
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(opened, fi) {
		return nil, errUIConflict
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != fi.Size() {
		return nil, errUIConflict
	}
	return data, nil
}

func saveUI(root *os.Root, rec *uiRecord, operation, outcome string) error {
	base := filepath.Join(uiDir, rec.ID)
	next := *rec
	next.Revision++
	next.Operation, next.Outcome = operation, outcome
	tmp := filepath.Join(base, ".save-"+uuid.NewString())
	if err := writeUIJSON(root, tmp, next); err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmp) }()
	if err := root.Rename(tmp, filepath.Join(base, uiRecordFile)); err != nil {
		return err
	}
	*rec = next
	return nil
}

func writeUIJSON(root *os.Root, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		_ = root.Remove(name)
		return err
	}
	return nil
}
