package sqlite

import (
	"context"
	"encoding/json"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
)

func hasIncrementalShellHistory(raw []byte) bool {
	var metadata struct {
		Storage   int `json:"shell_output_storage"`
		Retention struct {
			Fields []string `json:"removed_fields"`
		} `json:"payload_retention"`
	}
	if json.Unmarshal(raw, &metadata) != nil {
		return false
	}
	if metadata.Storage == 1 {
		return true
	}
	for _, field := range metadata.Retention.Fields {
		if field == models.ShellOutputStorageKey {
			return true
		}
	}
	return false
}

type reconciledShellPayload struct {
	metadata    []byte
	replacement map[string]any
	digest      string
	size        int64
}

// reconcileShellOutputStorageTx keeps a converted payload reference intact
// across late updates, retires chunk storage in the same transaction as an
// ordinary replacement, and otherwise preserves the legacy incremental shape.
func reconcileShellOutputStorageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	messageID string,
	incomingDigest string,
	incomingSize int64,
	storedDigest string,
	storedSize int64,
	stored, incoming []byte,
) (reconciledShellPayload, error) {
	result := reconciledShellPayload{metadata: incoming, digest: incomingDigest, size: incomingSize}
	storageVersion, metadata, err := decodeReconcileInputs(stored, incoming)
	if err != nil {
		return result, err
	}
	if storedDigest != "" {
		return reconcileConvertedShellPayload(
			ctx, tx, messageID, result, storageVersion,
			incomingDigest, storedDigest, storedSize, metadata,
		)
	}
	return reconcileLegacyShellOutputStorage(ctx, tx, messageID, result, storageVersion, incomingDigest, metadata)
}

func decodeReconcileInputs(stored, incoming []byte) (int, map[string]any, error) {
	var current struct {
		Storage int `json:"shell_output_storage"`
	}
	if err := json.Unmarshal(stored, &current); err != nil {
		return 0, nil, err
	}
	var metadata map[string]any
	if err := json.Unmarshal(incoming, &metadata); err != nil {
		return 0, nil, err
	}
	return current.Storage, metadata, nil
}

func reconcileConvertedShellPayload(
	ctx context.Context,
	tx *sqlx.Tx,
	messageID string,
	result reconciledShellPayload,
	storageVersion int,
	incomingDigest, storedDigest string,
	storedSize int64,
	metadata map[string]any,
) (reconciledShellPayload, error) {
	if models.ToolPayloadRemoved(metadata) {
		return result, nil
	}
	legacyShellShape := models.HasIncrementalShellOutput(metadata) || isProjectedShellOutputMetadata(metadata)
	if legacyShellShape {
		var err error
		if incomingDigest == "" || incomingDigest == storedDigest {
			result, err = preserveConvertedPayload(result, metadata, storedDigest, storedSize)
		} else {
			result, err = projectConvertedShellMetadata(result, metadata)
		}
		if err != nil {
			return result, err
		}
	}
	if storageVersion == 1 {
		if err := RemoveMessageShellOutputTx(ctx, tx, messageID); err != nil {
			return result, err
		}
	}
	return result, nil
}

func reconcileLegacyShellOutputStorage(
	ctx context.Context,
	tx *sqlx.Tx,
	messageID string,
	result reconciledShellPayload,
	storageVersion int,
	incomingDigest string,
	metadata map[string]any,
) (reconciledShellPayload, error) {
	if storageVersion != 1 {
		return result, nil
	}
	if incomingDigest == "" && isProjectedShellOutputMetadata(metadata) && !models.ToolPayloadRemoved(metadata) {
		if models.HasIncrementalShellOutput(metadata) {
			return result, nil
		}
		metadata[shellOutputStorageKey] = 1
		encoded, err := json.Marshal(metadata)
		if err != nil {
			return result, err
		}
		result.metadata = encoded
		result.replacement = metadata
		return result, nil
	}
	delete(metadata, shellOutputStorageKey)
	if err := RemoveMessageShellOutputTx(ctx, tx, messageID); err != nil {
		return result, err
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return result, err
	}
	result.metadata = encoded
	result.replacement = metadata
	return result, nil
}

func preserveConvertedPayload(
	result reconciledShellPayload,
	metadata map[string]any,
	storedDigest string,
	storedSize int64,
) (reconciledShellPayload, error) {
	projected, err := projectConvertedShellMetadata(result, metadata)
	if err != nil {
		return result, err
	}
	projected.digest = storedDigest
	projected.size = storedSize
	return projected, nil
}

func projectConvertedShellMetadata(
	result reconciledShellPayload,
	metadata map[string]any,
) (reconciledShellPayload, error) {
	projected := models.ProjectMessageMetadata(metadata)
	encoded, err := json.Marshal(projected)
	if err != nil {
		return result, err
	}
	result.metadata = encoded
	result.replacement = projected
	return result, nil
}
