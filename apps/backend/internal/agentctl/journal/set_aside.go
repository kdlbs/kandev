package journal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const setAsideSuffix = ".unreadable-"

// IsCorrupt reports whether err classifies the journal content as damaged.
// Lock, permission, capacity and newer-version failures are not damage.
func IsCorrupt(err error) bool {
	if reason, ok := openErrorReason(err); ok {
		return reason == OpenReasonCorrupt
	}
	return errors.Is(err, ErrJournalCorrupt)
}

// ReplacementPending reports whether path was set aside under recoveryID and
// its replacement was never created.
func ReplacementPending(path, recoveryID string) bool {
	if !validOwnerID(recoveryID) {
		return false
	}
	path = filepath.Clean(path)
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	_, err := os.Lstat(path + setAsideSuffix + recoveryID)
	return err == nil
}

// SetAsideCorrupt preserves a damaged journal beside its path and authorizes a
// new one. The preserved copy is never overwritten or removed, so repeating the
// call with the same recovery ID is safe after any interruption. The caller
// must hold no open handle on path.
func SetAsideCorrupt(path, recoveryID string) error {
	if !validOwnerID(recoveryID) {
		return fmt.Errorf("journal recovery id is invalid")
	}
	path = filepath.Clean(path)
	owned, err := setAsideOwner(path)
	if err != nil {
		return err
	}
	if err := preserveJournal(path, path+setAsideSuffix+recoveryID); err != nil {
		return err
	}
	return authorizeReplacementJournal(path, owned)
}

// setAsideOwner refuses directories that another owner holds or whose storage
// was explicitly marked lost, and reports whether an owner marker is present.
func setAsideOwner(path string) (bool, error) {
	if err := validateExistingOwnerMarkers(path); err != nil {
		return false, fmt.Errorf("journal owner does not allow set-aside: %w", err)
	}
	exists, _, err := matchingMarker(filepath.Dir(path), ownerMarkerName)
	return exists, err
}

func preserveJournal(path, target string) error {
	info, err := os.Lstat(path)
	preserved, targetErr := os.Lstat(target)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if targetErr != nil && !errors.Is(targetErr, os.ErrNotExist) {
			return fmt.Errorf("inspect preserved journal: %w", targetErr)
		}
		return nil
	case err != nil:
		return fmt.Errorf("inspect damaged journal: %w", err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("damaged journal is not a regular file")
	case targetErr == nil && preserved != nil:
		return fmt.Errorf("preserved journal already exists")
	case !errors.Is(targetErr, os.ErrNotExist):
		return fmt.Errorf("inspect preserved journal: %w", targetErr)
	}
	if err := os.Rename(path, target); err != nil {
		return fmt.Errorf("preserve damaged journal: %w", err)
	}
	return syncJournalDirectory(filepath.Dir(path))
}

func authorizeReplacementJournal(path string, owned bool) error {
	if !owned {
		err := os.Remove(journalInitializedMarkerPath(path))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("clear journal initialized marker: %w", err)
		}
		return nil
	}
	dir := filepath.Dir(path)
	return ensureFreshInitializationMarker(filepath.Join(dir, InitializeMarkerName), filepath.Base(dir))
}

// syncJournalDirectory makes the rename durable where directories can be synced.
func syncJournalDirectory(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	handle, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("open journal directory: %w", err)
	}
	if err := errors.Join(handle.Sync(), handle.Close()); err != nil {
		return fmt.Errorf("sync journal directory: %w", err)
	}
	return nil
}
