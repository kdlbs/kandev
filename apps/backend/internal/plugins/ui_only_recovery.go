package plugins

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type uiSelection struct {
	Installation string
	Revision     uint64
}

func uiRevision(root *os.Root, id string) (uiSelection, error) {
	if _, err := root.Lstat(filepath.Join(uiDir, id)); os.IsNotExist(err) {
		return uiSelection{}, nil
	}
	r, err := loadUI(root, id)
	if err != nil {
		return uiSelection{}, err
	}
	return uiSelection{r.Installation, r.Revision}, nil
}

type uiOwner struct {
	Installation string
	Descriptor   uiDescriptor
}

const ownerFile = ".owner.json"

func writeUIOwner(root *os.Root, dir, installation string, d *uiDescriptor) error {
	data, err := json.Marshal(uiOwner{installation, *d})
	if err != nil {
		return err
	}
	f, err := root.OpenFile(filepath.Join(dir, ownerFile), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return syncUIFolder(root, dir)
}

func uiOwned(root *os.Root, dir, installation, id, version string) *uiDescriptor {
	fi, err := root.Lstat(dir)
	if err != nil || !fi.IsDir() {
		return nil
	}
	return readUIOwner(root, filepath.Join(dir, ownerFile), installation, id, version)
}

func readUIOwner(root *os.Root, path, installation, id, version string) *uiDescriptor {
	data, err := uiRead(root, path, 1<<20)
	var owner uiOwner
	if err != nil || json.Unmarshal(data, &owner) != nil || owner.Installation != installation ||
		owner.Descriptor.Version != version || !validUIDescriptor(id, &owner.Descriptor) {
		return nil
	}
	return &owner.Descriptor
}

func (s *Service) removeCollidingLegacy() {
	if s.registry == nil {
		return
	}
	for _, r := range s.registry.List() {
		if s.uiReserved(r.ID) {
			s.registry.Remove(r.ID)
		}
	}
}

func (s *Service) recoverUIEntry(root *os.Root, entry os.DirEntry) {
	id := entry.Name()
	if removed, ok := strings.CutPrefix(id, uiRemovalPrefix); ok && entry.Type().IsRegular() {
		if s.uiOnly.floor != "" {
			cleanUIRemoval(root, removed)
		}
		return
	}
	if !entry.IsDir() || s.uiOnly.floor == "" {
		return
	}
	if !uiID.MatchString(id) || s.uiCollision(id) {
		return
	}
	if r, err := loadUI(root, id); err == nil {
		s.recoverUI(root, r)
	}
}

// Startup runs before any extraction. Later pruning runs under the ID writer
// and cannot see in-flight private staging directories.
func (s *Service) prepareUIRoot(dir string) {
	s.uiOnly.blocked = uiMarker(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	entries, err := uiDirs(root, uiDir)
	if err != nil {
		if _, statErr := os.Lstat(filepath.Join(dir, uiDir)); !os.IsNotExist(statErr) {
			s.uiOnly.blocked = true
		}
		return
	}
	s.removeCollidingLegacy()
	for _, entry := range entries {
		s.recoverUIEntry(root, entry)
	}
}

func uiDirs(root *os.Root, name string) ([]os.DirEntry, error) {
	fi, err := root.Lstat(name)
	if err != nil || !fi.IsDir() {
		return nil, errUIConflict
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.ReadDir(-1)
}

func (s *Service) pruneUI(root *os.Root, r *uiRecord) {
	base := filepath.Join(uiDir, r.ID, "versions")
	entries, err := uiDirs(root, base)
	if err != nil {
		return
	}
	keep := map[string]bool{}
	for _, d := range []*uiDescriptor{r.Current, r.Previous, r.Pending} {
		if d != nil {
			keep[d.Version] = true
		}
	}
	for _, entry := range entries {
		v := entry.Name()
		if version, ok := strings.CutPrefix(v, uiCleanupPrefix); ok {
			if err := finishUIVersionCleanup(root, r, base, version); err != nil {
				s.log.Warn("UI-only cleanup deferred", zap.String("plugin_id", r.ID))
			}
			continue
		}
		if keep[v] || !entry.IsDir() {
			continue
		}
		d := uiOwned(root, filepath.Join(base, v), r.Installation, r.ID, v)
		if d == nil {
			continue
		}
		if err := deleteUIVersion(root, r, d); err != nil {
			s.log.Warn("UI-only cleanup deferred", zap.String("plugin_id", r.ID))
		}
	}
}

func (s *Service) recoverUI(root *os.Root, r *uiRecord) {
	base := filepath.Join(uiDir, r.ID)
	entries, err := uiDirs(root, base)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if token, ok := strings.CutPrefix(entry.Name(), ".save-"); ok && uuid.Validate(token) == nil && entry.Type().IsRegular() {
			_ = root.Remove(filepath.Join(base, entry.Name()))
		}
	}
	s.pruneUI(root, r)
}

func removeOwnedUI(root *os.Root, r *uiRecord) error {
	base := filepath.Join(uiDir, r.ID, "versions")
	entries, err := uiDirs(root, base)
	if _, statErr := root.Lstat(base); os.IsNotExist(statErr) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		version := entry.Name()
		if version, ok := strings.CutPrefix(version, uiCleanupPrefix); ok {
			if err := finishUIVersionCleanup(root, r, base, version); err != nil {
				return err
			}
			continue
		}
		if _, err := root.Lstat(filepath.Join(base, version)); os.IsNotExist(err) {
			continue
		}
		if err := deleteUIVersion(root, r, uiDescriptorForCleanup(root, r, base, version)); err != nil {
			return err
		}
	}
	return root.Remove(base)
}

const uiRemovalPrefix = ".remove-"

func uiRemovalPath(id string) string {
	return filepath.Join(uiDir, uiRemovalPrefix+id)
}

func cleanUIRemoval(root *os.Root, id string) {
	if !uiID.MatchString(id) {
		return
	}
	if _, err := root.Lstat(filepath.Join(uiDir, id)); !os.IsNotExist(err) {
		return
	}
	journal := uiRemovalPath(id)
	if _, err := readUIRecord(root, journal, id, true); err == nil {
		_ = root.Remove(journal)
	}
}

func finishUIRemoval(root *os.Root, id string) error {
	base := filepath.Join(uiDir, id)
	entries, err := uiDirs(root, base)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != uiRecordFile || !entries[0].Type().IsRegular() {
		return errUIConflict
	}
	// Keep the removal record reachable until the directory is gone.
	journal := uiRemovalPath(id)
	if err := root.Rename(filepath.Join(base, uiRecordFile), journal); err != nil {
		return err
	}
	if err := root.Remove(base); err != nil {
		return err
	}
	cleanUIRemoval(root, id)
	return nil
}
