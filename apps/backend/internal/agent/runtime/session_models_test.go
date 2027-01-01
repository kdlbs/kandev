package runtime_test

import (
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
)

func TestLoadSessionModelsSnapshotFromRehydratedMetadata(t *testing.T) {
	snapshot, ok := agentruntime.LoadSessionModelsSnapshot(map[string]any{
		"current_model_id":         "model-a",
		"current_model_generation": float64(3),
	})
	if !ok {
		t.Fatal("rehydrated snapshot was not loaded")
	}
	if snapshot.CurrentModelID != "model-a" || snapshot.CurrentModelGeneration != 3 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
}
