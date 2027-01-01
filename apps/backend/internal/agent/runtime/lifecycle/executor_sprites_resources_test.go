package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// spriteResourceServer accepts creates, reports the given backend and stops
// each launch at the network policy step.
func spriteResourceServer(t *testing.T, backend string, createStatus int) (*SpritesExecutor, func() (string, []string)) {
	t.Helper()
	var mu sync.Mutex
	var createBody string
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, req.Method+" "+req.URL.Path)
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/v1/sprites":
			raw, _ := io.ReadAll(req.Body)
			createBody = string(raw)
			var body struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(raw, &body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(createStatus)
			_, _ = fmt.Fprintf(w, `{"name":%q}`, body.Name)
		case req.Method == http.MethodGet:
			_, _ = fmt.Fprintf(w, `{"name":%q,"status":"running","backend":%q}`,
				strings.TrimPrefix(req.URL.Path, "/v1/sprites/"), backend)
		case req.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(server.Close)
	exec := newTestSpritesExecutor(nil)
	exec.spriteAPIBaseURL = server.URL
	return exec, func() (string, []string) {
		mu.Lock()
		defer mu.Unlock()
		return createBody, append([]string(nil), requests...)
	}
}

func createSpriteWithMetadata(t *testing.T, exec *SpritesExecutor, metadata map[string]interface{}) error {
	t.Helper()
	return createSpriteWithProgress(t, exec, metadata, nil)
}

func createSpriteWithProgress(
	t *testing.T, exec *SpritesExecutor, metadata map[string]interface{}, onProgress PrepareProgressCallback,
) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	metadata["sprites_network_policy_rules"] = `[{"domain":"example.test","action":"allow"}]`
	_, err := exec.CreateInstance(ctx, &ExecutorCreateRequest{
		InstanceID: "resources-task", TaskID: "task", SessionID: "session",
		Env:      map[string]string{"SPRITES_API_TOKEN": "fixture-token"},
		Metadata: metadata, OnProgress: onProgress,
	})
	require.Error(t, err)
	return err
}

func sprites2Profile(key, value string) map[string]interface{} {
	metadata := map[string]interface{}{MetadataKeySpritesVersion: "2"}
	metadata[key] = value
	return metadata
}

func TestSpritesCreateSendsProfileResources(t *testing.T) {
	tests := []struct {
		name     string
		metadata map[string]interface{}
		want     string
	}{
		{"defaults send no config", sprites2Profile(MetadataKeySpritesMaxCPUs, " "), ""},
		{"Sprites 1 sends no config", map[string]interface{}{
			MetadataKeySpritesVersion: "1", MetadataKeySpritesMaxRAMGb: "16",
		}, ""},
		{"no version sends no config", map[string]interface{}{MetadataKeySpritesMaxRAMGb: "16"}, ""},
		{"every setting", map[string]interface{}{
			MetadataKeySpritesVersion: "2",
			MetadataKeySpritesMaxCPUs: "4", MetadataKeySpritesMaxRAMGb: "16", MetadataKeySpritesMaxDiskGb: "250",
			MetadataKeySpritesAutoIdle: "suspend", MetadataKeySpritesIdleTimeoutMs: "300000",
		}, `{"max_cpus":4,"max_ram_gb":16,"max_disk_gb":250,"auto_idle":"suspend","idle_timeout_ms":300000}`},
		{"keep running", sprites2Profile(MetadataKeySpritesAutoIdle, "false"), `{"auto_idle":false}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exec, captured := spriteResourceServer(t, "sprites_2", http.StatusCreated)
			err := createSpriteWithMetadata(t, exec, tt.metadata)
			require.Contains(t, err.Error(), "network policy", "the launch must get past creation")
			body, _ := captured()
			var decoded struct {
				Name   string          `json:"name"`
				Config json.RawMessage `json:"config"`
			}
			require.NoError(t, json.Unmarshal([]byte(body), &decoded))
			require.NotEmpty(t, decoded.Name)
			if tt.want == "" {
				require.Empty(t, decoded.Config)
				return
			}
			require.JSONEq(t, tt.want, string(decoded.Config))
		})
	}
}

func TestSpritesResourcesOnSprites1ContinueWithWarning(t *testing.T) {
	exec, _ := spriteResourceServer(t, "sprites_1", http.StatusCreated)
	var created []PrepareStep
	err := createSpriteWithProgress(t, exec, sprites2Profile(MetadataKeySpritesMaxRAMGb, "16"),
		func(step PrepareStep, _, _ int) {
			if step.Kind == string(spriteStepCreateSprite) {
				created = append(created, step)
			}
		})
	require.Contains(t, err.Error(), "network policy", "the launch must continue past creation")
	require.NotEmpty(t, created)
	last := created[len(created)-1]
	require.Equal(t, PrepareStepCompleted, last.Status)
	require.Contains(t, last.Warning, "were not applied")
	require.Contains(t, last.WarningDetail, "API token")
}

func TestSpritesResourcesProviderRejection(t *testing.T) {
	t.Run("provider rejection names the profile setting and is not retried", func(t *testing.T) {
		exec, captured := spriteResourceServer(t, "sprites_2", http.StatusUnprocessableEntity)
		err := createSpriteWithMetadata(t, exec, sprites2Profile(MetadataKeySpritesMaxRAMGb, "16"))
		require.ErrorContains(t, err, "rejected the Sprite resources")
		_, requests := captured()
		require.Equal(t, []string{"POST /v1/sprites"}, requests)
	})
}

func TestSpriteResourceConfigRejectsInvalidValues(t *testing.T) {
	for key, values := range map[string][]string{
		MetadataKeySpritesVersion:       {"3", "v2"},
		MetadataKeySpritesMaxCPUs:       {"0", "17", "1.5", "many"},
		MetadataKeySpritesMaxRAMGb:      {"0", "33", "NaN", "8GB"},
		MetadataKeySpritesMaxDiskGb:     {"-1", "1025"},
		MetadataKeySpritesAutoIdle:      {"true", "sleep"},
		MetadataKeySpritesIdleTimeoutMs: {"9999", "86400001", "30s"},
	} {
		for _, value := range values {
			_, _, err := spriteResourceConfig(sprites2Profile(key, value))
			require.ErrorContains(t, err, key, "value %q", value)
		}
	}
}
