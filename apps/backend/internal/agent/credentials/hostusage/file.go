package hostusage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
)

// errSnapshotExchangeUnsupported selects the non-atomic fallback on platforms
// without a rename-exchange primitive.
var errSnapshotExchangeUnsupported = errors.New("snapshot exchange is unsupported")

// beforeSnapshotExchange lets tests inject a host login between the snapshot
// check and the atomic exchange.
var beforeSnapshotExchange func()

// writeFileAtomic writes data through a same-directory temp file and rename,
// so concurrent readers of shared CLI credential files (the agent CLIs also
// read/write them) never observe a truncated or partially written file.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmpName, err := writeTempFile(path, data, perm)
	if err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func writeTempFile(path string, data []byte, perm os.FileMode) (string, error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return "", err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return tmpName, nil
}

// commitFileSnapshot replaces path with data only while path still equals
// expected. It swaps a prepared temp file with the credential file atomically,
// then verifies the swapped-out bytes. A host login written during the swap is
// swapped back into place and returned instead of being overwritten. The
// returned bytes are the current login and committed reports whether data was
// installed.
func commitFileSnapshot(path string, expected, data []byte, perm os.FileMode) ([]byte, bool, error) {
	current, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	if !bytes.Equal(current, expected) {
		return current, false, nil
	}
	tmpName, err := writeTempFile(path, data, perm)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = os.Remove(tmpName) }()
	if hook := beforeSnapshotExchange; hook != nil {
		hook()
	}
	if err := exchangeFiles(tmpName, path); err != nil {
		if errors.Is(err, errSnapshotExchangeUnsupported) {
			return commitFileSnapshotFallback(path, expected, data, perm)
		}
		return nil, false, err
	}
	prior, err := os.ReadFile(tmpName)
	if err != nil {
		return nil, false, err
	}
	if bytes.Equal(prior, expected) {
		return data, true, nil
	}
	// A host CLI replaced the login after the snapshot check. Restore it when
	// the live path still carries our candidate.
	if live, err := os.ReadFile(path); err == nil && bytes.Equal(live, data) {
		if err := exchangeFiles(tmpName, path); err != nil {
			return nil, false, err
		}
	}
	return prior, false, nil
}

func commitFileSnapshotFallback(path string, expected, data []byte, perm os.FileMode) ([]byte, bool, error) {
	current, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	if !bytes.Equal(current, expected) {
		return current, false, nil
	}
	if err := writeFileAtomic(path, data, perm); err != nil {
		return nil, false, err
	}
	return data, true, nil
}
