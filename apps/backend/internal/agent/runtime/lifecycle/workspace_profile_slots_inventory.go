package lifecycle

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type workspaceSlotInventoryWriter interface {
	SetExecutorRunningWorkspaceSlotKeysIfCurrent(context.Context, string, string, time.Time, []string) (time.Time, error)
}

// Newly required inputs are fenced durably before reconstruction can release
// their values. Existing required-key provenance needs no extra inventory write.
func (m *Manager) persistWorkspaceSlotRecoveryProvenance(ctx context.Context, req *ExecutorCreateRequest, definitions []runtimeenv.Definition) error {
	keys, added, selected, err := workspaceSlotRecoveryKeys(req, definitions)
	if err != nil {
		return err
	}
	if !selected {
		return nil
	}
	reader, hasReader := m.runningWriter.(executorRunningReader)
	writer, hasWriter := m.runningWriter.(workspaceSlotInventoryWriter)
	if !hasReader {
		if !added {
			return nil
		}
		return ErrProfileSecretUnavailable
	}
	row, err := workspaceSlotRecoveryRow(ctx, req, reader)
	if err != nil {
		return err
	}
	prior, err := recordedWorkspaceSlotKeys(row.Metadata)
	if err != nil {
		return err
	}
	added = false
	for key := range keys {
		if !prior[key] {
			added = true
		}
	}
	for key := range prior {
		keys[key] = true
	}
	if !added {
		return nil
	}
	if !hasWriter {
		return ErrProfileSecretUnavailable
	}
	names := make([]string, 0, len(keys))
	for key := range keys {
		names = append(names, key)
	}
	sort.Strings(names)
	version, err := writer.SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx, req.SessionID, req.InstanceID, row.UpdatedAt, names)
	if err != nil {
		return err
	}
	encoded, _ := json.Marshal(names)
	req.Metadata[metadataWorkspaceSlotKeys] = string(encoded)
	req.workspaceSlotInventoryVersion = version
	return nil
}

func applyRecoveredWorkspaceSlotInventory(req *ExecutorCreateRequest, record *models.ExecutorRunning) {
	if req.workspaceSlotInventoryVersion.IsZero() {
		return
	}
	record.UpdatedAt = req.workspaceSlotInventoryVersion
	if raw, exists := req.Metadata[metadataWorkspaceSlotKeys]; exists {
		record.Metadata[metadataWorkspaceSlotKeys] = raw
	}
}

func workspaceSlotRecoveryRow(ctx context.Context, req *ExecutorCreateRequest, reader executorRunningReader) (*models.ExecutorRunning, error) {
	row, err := reader.GetExecutorRunningBySessionID(ctx, req.SessionID)
	if err != nil {
		return nil, err
	}
	if row == nil || row.AgentExecutionID != req.InstanceID || row.TaskID != req.TaskID || (!req.workspaceSlotInventoryVersion.IsZero() && !row.UpdatedAt.Equal(req.workspaceSlotInventoryVersion)) {
		return nil, models.ErrExecutionRotated
	}
	return row, nil
}

func workspaceSlotRecoveryKeys(req *ExecutorCreateRequest, definitions []runtimeenv.Definition) (map[string]bool, bool, bool, error) {
	keys, err := recordedWorkspaceSlotKeys(req.Metadata)
	if err != nil {
		return nil, false, false, err
	}
	added := false
	selected := false
	for _, definition := range definitions {
		if definition.WorkspaceSecretSlotID != "" {
			selected = true
			if !keys[definition.Key] {
				keys[definition.Key] = true
				added = true
			}
		}
	}
	return keys, added, selected, nil
}
