package journal

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	bolt "go.etcd.io/bbolt"
)

// legacyOwnerCandidate recognizes the pre-marker path used for SSH and
// Kubernetes delivery. An initialized owner that lost its marker must fail closed.
func legacyOwnerCandidate(path, sessionID string) bool {
	dir := filepath.Dir(path)
	if !validOwnerID(sessionID) || filepath.Base(dir) != sessionID ||
		filepath.Base(filepath.Dir(dir)) != ownerDirectoryName || filepath.Base(path) != "delivery.bbolt" {
		return false
	}
	if err := validateFreshOwnerDirectory(dir); err != nil {
		return false
	}
	for _, marker := range []string{
		filepath.Join(dir, ownerMarkerName), filepath.Join(dir, lostMarkerName),
		filepath.Join(dir, InitializeMarkerName), journalInitializedMarkerPath(path),
	} {
		if _, err := os.Lstat(marker); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	return true
}

func (j *Journal) verifyLegacyOwner(sessionID string) error {
	if err := j.validateReadOnly(); err != nil {
		return err
	}
	return j.db.View(func(tx *bolt.Tx) error {
		if err := tx.Bucket(bucketStreamMeta).ForEach(func(_, encoded []byte) error {
			stream, err := decodeStream(encoded)
			if err != nil || stream.SessionID != sessionID {
				return ErrOwnerMismatch
			}
			return nil
		}); err != nil {
			return err
		}
		return tx.Bucket(bucketSubmissions).ForEach(func(_, encoded []byte) error {
			var submission Submission
			if err := json.Unmarshal(encoded, &submission); err != nil || submission.SessionID != sessionID {
				return ErrOwnerMismatch
			}
			return nil
		})
	})
}
