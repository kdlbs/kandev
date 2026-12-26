package executor

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestResolveExecutorConfig_SpritesResourcesComeOnlyFromProfile(t *testing.T) {
	for _, key := range []string{
		"sprites_version", "sprites_max_cpus", "sprites_max_ram_gb", "sprites_max_disk_gb",
		"sprites_auto_idle", "sprites_idle_timeout_ms",
	} {
		for _, saved := range []string{"profile-value", ""} {
			t.Run(key+"/"+saved, func(t *testing.T) {
				repo := newMockRepository()
				exec := newTestExecutor(t, &mockAgentManager{}, repo)
				repo.executors["sprites"] = &models.Executor{ID: "sprites", Type: models.ExecutorTypeSprites}
				repo.executorProfiles["profile"] = &models.ExecutorProfile{
					ID: "profile", ExecutorID: "sprites", Config: map[string]string{key: saved},
				}
				cfg := exec.resolveExecutorConfig(context.Background(), "sprites", "ws-1",
					map[string]interface{}{"executor_profile_id": "profile", key: "task-value"})
				if got, _ := cfg.Metadata[key].(string); got != saved {
					t.Fatalf("metadata[%q] = %q, want %q", key, got, saved)
				}
			})
		}
	}
}
