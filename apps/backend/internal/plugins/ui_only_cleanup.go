package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
)

const uiCleanupPrefix = ".cleanup-"
const uiChecksumsFile = "checksums.txt"
const uiBundleDir = "ui"

func uiUnapproved(d *uiDescriptor) uiDescriptor {
	copy := *d
	copy.ApprovedAt = time.Time{}
	copy.ApprovedBy = ""
	return copy
}

func trackedUIVersion(r *uiRecord, version string) *uiDescriptor {
	for _, d := range []*uiDescriptor{r.Current, r.Previous, r.Pending} {
		if d != nil && d.Version == version {
			return d
		}
	}
	return nil
}

func uiDescriptorForCleanup(root *os.Root, r *uiRecord, base, version string) *uiDescriptor {
	if d := trackedUIVersion(r, version); d != nil {
		return d
	}
	return uiOwned(root, filepath.Join(base, version), r.Installation, r.ID, version)
}

func syncUIFolder(root *os.Root, name string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func uiBundleName(root *os.Root, dir string, d *uiDescriptor) string {
	name := d.Bundle
	if name == "" {
		raw, err := uiRead(root, filepath.Join(dir, manifestFileName), pkgtar.MaxManifestSize)
		if err != nil || uiHash(raw) != d.ManifestHash {
			return ""
		}
		m, err := manifest.Parse(raw)
		if err != nil {
			return ""
		}
		name = m.UI.Bundle
	}
	base := filepath.Base(name)
	if !filepath.IsLocal(base) || name != "/ui/"+base || filepath.Ext(base) != ".js" {
		return ""
	}
	return base
}

func uiPayloadForCleanup(root *os.Root, dir, bundle string) ([]string, error) {
	entries, err := uiDirs(root, dir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries)+1)
	var metadata []string
	for _, entry := range entries {
		name := entry.Name()
		switch name {
		case ownerFile, manifestFileName, uiChecksumsFile:
			if !entry.Type().IsRegular() {
				return nil, errUIConflict
			}
			if name != ownerFile {
				metadata = append(metadata, name)
			}
		case uiBundleDir:
			folder := filepath.Join(dir, name)
			members, err := uiDirs(root, folder)
			if err != nil {
				return nil, err
			}
			if len(members) > 1 {
				return nil, errUIConflict
			}
			if len(members) == 1 {
				if members[0].Name() != bundle || !members[0].Type().IsRegular() {
					return nil, errUIConflict
				}
				paths = append(paths, filepath.Join(folder, bundle))
			}
			paths = append(paths, folder)
		default:
			return nil, errUIConflict
		}
	}
	for _, name := range []string{uiChecksumsFile, manifestFileName} {
		if slices.Contains(metadata, name) {
			paths = append(paths, filepath.Join(dir, name))
		}
	}
	return paths, nil
}

func canRestoreUIOwner(root *os.Root, dir string, d *uiDescriptor, bundle string) bool {
	marker := filepath.Join(dir, ownerFile)
	if _, err := root.Lstat(marker); !os.IsNotExist(err) {
		data, err := uiRead(root, marker, 1<<20)
		var decoded uiOwner
		if err != nil || (len(data) > 0 &&
			!errors.Is(json.NewDecoder(bytes.NewReader(data)).Decode(&decoded), io.ErrUnexpectedEOF)) {
			return false
		}
	}
	raw, err := uiRead(root, filepath.Join(dir, manifestFileName), pkgtar.MaxManifestSize)
	if err != nil || uiHash(raw) != d.ManifestHash || bundle == "" {
		return false
	}
	entry, err := uiRead(root, filepath.Join(dir, uiBundleDir, bundle), pkgtar.MaxPackageBytes)
	if err != nil || uiHash(entry) != d.EntryHash {
		return false
	}
	checksums, err := uiRead(root, filepath.Join(dir, uiChecksumsFile), 1<<20)
	return err == nil && uiChecksumsMatch(checksums, d, bundle)
}

func uiChecksumsMatch(checksums []byte, d *uiDescriptor, bundle string) bool {
	fields := strings.Fields(string(checksums))
	if len(fields) != 4 {
		return false
	}
	first, second := fields[:2], fields[2:]
	if second[1] == manifestFileName {
		first, second = second, first
	}
	return first[1] == manifestFileName && strings.EqualFold(first[0], d.ManifestHash) &&
		second[1] == uiBundleDir+"/"+bundle && strings.EqualFold(second[0], d.EntryHash)
}

// Keep ownership proof for a version about to leave the durable record.
func preserveUIVersionOwner(root *os.Root, r *uiRecord, d *uiDescriptor) error {
	base := filepath.Join(uiDir, r.ID, "versions")
	if info, err := root.Lstat(base); err != nil || !info.IsDir() {
		return errUIConflict
	}
	dir := filepath.Join(base, d.Version)
	if info, err := root.Lstat(dir); os.IsNotExist(err) {
		return nil
	} else if err != nil || !info.IsDir() {
		return errUIConflict
	}
	bundle := uiBundleName(root, dir, d)
	if uiOwned(root, dir, r.Installation, r.ID, d.Version) == nil {
		if _, err := uiPayloadForCleanup(root, dir, bundle); err != nil {
			return err
		}
	}
	return verifyUICleanupOwner(root, r, d, dir, bundle)
}

func deleteUIVersion(root *os.Root, r *uiRecord, d *uiDescriptor) error {
	if d == nil || !validUIDescriptor(r.ID, d) {
		return errUIConflict
	}
	base := filepath.Join(uiDir, r.ID, "versions")
	if info, err := root.Lstat(base); err != nil || !info.IsDir() {
		return errUIConflict
	}
	dir := filepath.Join(base, d.Version)
	journal := filepath.Join(base, uiCleanupPrefix+d.Version)
	if _, err := root.Lstat(journal); !os.IsNotExist(err) {
		return finishUIVersionCleanup(root, r, base, d.Version)
	}
	if info, err := root.Lstat(dir); os.IsNotExist(err) {
		return nil
	} else if err != nil || !info.IsDir() {
		return errUIConflict
	}
	bundle := uiBundleName(root, dir, d)
	paths, err := uiPayloadForCleanup(root, dir, bundle)
	if err != nil {
		return err
	}
	if err := verifyUICleanupOwner(root, r, d, dir, bundle); err != nil {
		return err
	}
	// The owner stays in place until the payload is gone. The journal
	// retains that proof across the final empty-directory removal.
	for _, path := range paths {
		if err := root.Remove(path); err != nil {
			return err
		}
	}
	if err := journalUIVersionCleanup(root, dir, base, journal); err != nil {
		return err
	}
	return finishUIVersionCleanup(root, r, base, d.Version)
}

func verifyUICleanupOwner(root *os.Root, r *uiRecord, d *uiDescriptor, dir, bundle string) error {
	expected := uiUnapproved(d)
	if owner := uiOwned(root, dir, r.Installation, r.ID, d.Version); owner != nil {
		if *owner == expected {
			return nil
		}
		return errUIConflict
	}
	if trackedUIVersion(r, d.Version) == nil || !canRestoreUIOwner(root, dir, d, bundle) {
		return errUIConflict
	}
	if err := root.Remove(filepath.Join(dir, ownerFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return writeUIOwner(root, dir, r.Installation, &expected)
}

func journalUIVersionCleanup(root *os.Root, dir, base, journal string) error {
	if err := syncUIFolder(root, dir); err != nil {
		return err
	}
	if err := root.Rename(filepath.Join(dir, ownerFile), journal); err != nil {
		return err
	}
	return errors.Join(syncUIFolder(root, base), syncUIFolder(root, dir))
}

func finishUIVersionCleanup(root *os.Root, r *uiRecord, base, version string) error {
	if !uiID.MatchString(version) {
		return errUIConflict
	}
	journal := filepath.Join(base, uiCleanupPrefix+version)
	if _, err := root.Lstat(journal); os.IsNotExist(err) {
		return nil
	}
	owner := readUIOwner(root, journal, r.Installation, r.ID, version)
	expected := trackedUIVersion(r, version)
	if owner == nil || (expected != nil && *owner != uiUnapproved(expected)) {
		return errUIConflict
	}
	dir := filepath.Join(base, version)
	if info, err := root.Lstat(dir); err == nil && info.IsDir() {
		if err := root.Remove(dir); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return errUIConflict
	}
	if err := syncUIFolder(root, base); err != nil {
		return err
	}
	return root.Remove(journal)
}
