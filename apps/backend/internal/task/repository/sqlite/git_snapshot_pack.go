package sqlite

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/db/dialect"
)

const (
	maxPackedGitSnapshotBytes = 64 << 20
	packedGitSnapshotPrefix   = sha256.Size + 8
)

// ErrPackedGitSnapshotCorrupt marks a packed snapshot that fails its size,
// digest, or gzip integrity check. Callers must not fall back to the summary.
var ErrPackedGitSnapshotCorrupt = errors.New("packed git snapshot is corrupt")

// ErrGitSnapshotFilesInvalid marks snapshot files JSON that cannot be packed.
var ErrGitSnapshotFilesInvalid = errors.New("git snapshot files cannot be packed")

type nullablePackedBlob struct {
	data    []byte
	present bool
}

func (b *nullablePackedBlob) Scan(src any) error {
	if src == nil {
		b.data = nil
		b.present = false
		return nil
	}
	switch value := src.(type) {
	case []byte:
		b.data = append([]byte(nil), value...)
	case string:
		b.data = []byte(value)
	default:
		return fmt.Errorf("unsupported packed git snapshot type %T", src)
	}
	b.present = true
	return nil
}

func encodePackedGitSnapshot(original []byte) ([]byte, error) {
	if int64(len(original)) > maxPackedGitSnapshotBytes {
		return nil, fmt.Errorf("%w: packed git snapshot exceeds read limit: %d > %d", ErrGitSnapshotFilesInvalid, len(original), maxPackedGitSnapshotBytes)
	}
	compressed, err := gzipCompress(original)
	if err != nil {
		return nil, err
	}
	packed := make([]byte, packedGitSnapshotPrefix+len(compressed))
	digest := sha256.Sum256(original)
	copy(packed[:sha256.Size], digest[:])
	binary.BigEndian.PutUint64(packed[sha256.Size:packedGitSnapshotPrefix], uint64(len(original)))
	copy(packed[packedGitSnapshotPrefix:], compressed)
	return packed, nil
}

func decodePackedGitSnapshot(packed []byte) ([]byte, error) {
	if len(packed) < packedGitSnapshotPrefix {
		return nil, fmt.Errorf("%w: truncated header", ErrPackedGitSnapshotCorrupt)
	}
	size := binary.BigEndian.Uint64(packed[sha256.Size:packedGitSnapshotPrefix])
	if size > uint64(maxPackedGitSnapshotBytes) {
		return nil, fmt.Errorf("%w: declared size %d exceeds %d", ErrPackedGitSnapshotCorrupt, size, maxPackedGitSnapshotBytes)
	}
	original, err := gzipDecompressExpectedSize(packed[packedGitSnapshotPrefix:], maxPackedGitSnapshotBytes, int64(size))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPackedGitSnapshotCorrupt, err)
	}
	if int64(len(original)) != int64(size) {
		return nil, fmt.Errorf("%w: size mismatch %d != %d", ErrPackedGitSnapshotCorrupt, len(original), size)
	}
	digest := sha256.Sum256(original)
	if !bytes.Equal(digest[:], packed[:sha256.Size]) {
		return nil, fmt.Errorf("%w: digest mismatch", ErrPackedGitSnapshotCorrupt)
	}
	return original, nil
}

func packGitSnapshotFiles(filesJSON string) (string, []byte, error) {
	return packGitSnapshotFilesWithEncoder(filesJSON, encodePackedGitSnapshot)
}

func packGitSnapshotFilesWithEncoder(filesJSON string, encode func([]byte) ([]byte, error)) (string, []byte, error) {
	if strings.TrimSpace(filesJSON) == "" {
		filesJSON = "{}"
	}
	original := []byte(filesJSON)
	if int64(len(original)) > maxPackedGitSnapshotBytes {
		return "", nil, fmt.Errorf("%w: exceeds read limit", ErrGitSnapshotFilesInvalid)
	}
	packed, err := encode(original)
	if err != nil {
		return "", nil, err
	}
	if err := verifyPackedGitSnapshot(original, packed); err != nil {
		return "", nil, err
	}
	summary, err := summarizeGitSnapshotFiles(filesJSON)
	if err != nil {
		return "", nil, err
	}
	return summary, packed, nil
}

func verifyPackedGitSnapshot(original, packed []byte) error {
	decoded, err := decodePackedGitSnapshot(packed)
	if err != nil {
		return err
	}
	if !bytes.Equal(decoded, original) {
		return fmt.Errorf("%w: packed bytes differ from original", ErrPackedGitSnapshotCorrupt)
	}
	return nil
}

func summarizeGitSnapshotFiles(filesJSON string) (string, error) {
	trimmed := bytes.TrimSpace([]byte(filesJSON))
	if len(trimmed) == 0 {
		return "{}", nil
	}
	if !json.Valid(trimmed) {
		return "", fmt.Errorf("%w: invalid JSON", ErrGitSnapshotFilesInvalid)
	}
	if trimmed[0] != '{' {
		return string(trimmed), nil
	}
	var files map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &files); err != nil {
		return "", fmt.Errorf("%w: %v", ErrGitSnapshotFilesInvalid, err)
	}
	for path, value := range files {
		cleaned, err := stripSnapshotDiffFields(value)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrGitSnapshotFilesInvalid, err)
		}
		files[path] = cleaned
	}
	encoded, err := json.Marshal(files)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrGitSnapshotFilesInvalid, err)
	}
	return string(encoded), nil
}

func stripSnapshotDiffFields(raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return trimmed, nil
	}
	switch trimmed[0] {
	case '{':
		var object map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &object); err != nil {
			return nil, err
		}
		delete(object, "diff")
		for key, value := range object {
			cleaned, err := stripSnapshotDiffFields(value)
			if err != nil {
				return nil, err
			}
			object[key] = cleaned
		}
		return json.Marshal(object)
	case '[':
		var array []json.RawMessage
		if err := json.Unmarshal(trimmed, &array); err != nil {
			return nil, err
		}
		for index, value := range array {
			cleaned, err := stripSnapshotDiffFields(value)
			if err != nil {
				return nil, err
			}
			array[index] = cleaned
		}
		return json.Marshal(array)
	default:
		return trimmed, nil
	}
}

func (r *Repository) migrateGitSnapshotPackedColumn() error {
	query := fmt.Sprintf(
		`ALTER TABLE task_session_git_snapshots ADD COLUMN files_packed %s`,
		dialect.BlobType(r.db.DriverName()),
	)
	if err := r.migrate.Apply("task_session_git_snapshots.files_packed", query); err != nil {
		return fmt.Errorf("migrate task_session_git_snapshots.files_packed: %w", err)
	}
	return nil
}
