package storage

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSaveDetectedGoCacheSettingsRequiresExactCurrentOffer(t *testing.T) {
	const offered = "/host/.cache/go-build"
	tests := []struct {
		name          string
		confirmedPath string
		selectedPath  string
		detectedPath  string
		detected      bool
		managementOn  bool
		wantError     bool
	}{
		{
			name: "exact path saves every setting", confirmedPath: offered, selectedPath: offered,
			detectedPath: offered, detected: true, managementOn: true,
		},
		{
			name: "confirmation missing", selectedPath: offered, detectedPath: offered, detected: true,
			managementOn: true, wantError: true,
		},
		{
			name: "selected path differs", confirmedPath: offered, selectedPath: "/host/other-cache",
			detectedPath: offered, detected: true, managementOn: true, wantError: true,
		},
		{
			name: "detection changed", confirmedPath: offered, selectedPath: offered,
			detectedPath: "/host/new-cache", detected: true, managementOn: true, wantError: true,
		},
		{
			name: "management is off", confirmedPath: offered, selectedPath: offered,
			detectedPath: offered, detected: true, wantError: true,
		},
		{
			name: "cache no longer offered", confirmedPath: offered, selectedPath: offered,
			detectedPath: offered, managementOn: true, wantError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, _ := newTestStores(t)
			before, err := store.GetSettings(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			next := before
			next.IdleForMinutes = 45
			next.GoCache.Enabled = test.managementOn
			next.GoCache.AdoptedPath = test.selectedPath
			operations := detectedGoCacheOperations(t, store, test.detectedPath, test.detected)
			got, err := operations.SaveDetectedGoCacheSettings(
				context.Background(), next, test.confirmedPath, SaveConfirmations{},
			)
			if test.wantError {
				if !errors.Is(err, ErrDetectedGoCacheChanged) {
					t.Fatalf("SaveDetectedGoCacheSettings error = %v, want ErrDetectedGoCacheChanged", err)
				}
				after, readErr := store.GetSettings(context.Background())
				if readErr != nil {
					t.Fatal(readErr)
				}
				if after != before {
					t.Fatalf("failed confirmation changed settings: %#v", after)
				}
				return
			}
			if err != nil {
				t.Fatalf("SaveDetectedGoCacheSettings: %v", err)
			}
			if got != next {
				t.Fatalf("saved settings = %#v, want %#v", got, next)
			}
			after, err := store.GetSettings(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if after != next {
				t.Fatalf("persisted settings = %#v, want %#v", after, next)
			}
		})
	}
}

func TestPatchSettingsDetectedCacheConflictReturnsStructured409(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mutations := &recordingMutations{detectedErr: ErrDetectedGoCacheChanged}
	settings := DefaultSettings()
	settings.GoCache.Enabled = true
	settings.GoCache.AdoptedPath = "/host/.cache/go-build"
	var changed StorageMaintenanceSettings
	router := newTestRouter(NewHandler(HandlerConfig{
		Settings: staticSettingsManager{}, Mutations: mutations,
		OnSettingsChanged: func(settings StorageMaintenanceSettings) { changed = settings },
	}))
	response := patchDetectedCacheSettings(t, router, settings)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", response.Code, response.Body.String())
	}
	var payload struct {
		ErrorCode string `json:"error_code"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.ErrorCode != DetectedGoCacheChangedErrorCode {
		t.Fatalf("error_code = %q, want %q", payload.ErrorCode, DetectedGoCacheChangedErrorCode)
	}
	if mutations.detectedCalls != 1 || mutations.detectedPath != settings.GoCache.AdoptedPath {
		t.Fatalf("detected save call = (%d, %q)", mutations.detectedCalls, mutations.detectedPath)
	}
	if changed != (StorageMaintenanceSettings{}) {
		t.Fatalf("settings-changed callback ran on conflict: %#v", changed)
	}
}

func TestPatchSettingsSavesDetectedCacheThroughMutationGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mutations := &recordingMutations{}
	settings := DefaultSettings()
	settings.GoCache.Enabled = true
	settings.GoCache.AdoptedPath = "/host/.cache/go-build"
	var changed StorageMaintenanceSettings
	router := newTestRouter(NewHandler(HandlerConfig{
		Settings: staticSettingsManager{}, Mutations: mutations,
		OnSettingsChanged: func(settings StorageMaintenanceSettings) { changed = settings },
	}))
	response := patchDetectedCacheSettings(t, router, settings)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if mutations.detectedCalls != 1 || mutations.detectedPath != settings.GoCache.AdoptedPath {
		t.Fatalf("detected save call = (%d, %q)", mutations.detectedCalls, mutations.detectedPath)
	}
	if changed != settings {
		t.Fatalf("settings-changed callback = %#v, want %#v", changed, settings)
	}
}

func TestPatchSettingsDetectedCachePassesDockerConfirmation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, _ := newTestStores(t)
	settings := DefaultSettings()
	settings.GoCache.Enabled = true
	settings.GoCache.AdoptedPath = "/host/.cache/go-build"
	settings.Docker.DedicatedDaemonAcknowledged = true
	mutations := detectedGoCacheOperations(t, store, settings.GoCache.AdoptedPath, true)
	router := newTestRouter(NewHandler(HandlerConfig{
		Settings: store, Mutations: mutations,
	}))
	response := patchDetectedCacheSettings(t, router, settings, true)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	saved, err := store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Docker.DedicatedDaemonAcknowledged {
		t.Fatalf("Docker confirmation was not persisted: %#v", saved.Docker)
	}
}

func TestPatchSettingsDetectedCacheHidesUnexpectedSaveError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mutations := &recordingMutations{detectedErr: errors.New("database credentials leaked")}
	settings := DefaultSettings()
	settings.GoCache.Enabled = true
	settings.GoCache.AdoptedPath = "/host/.cache/go-build"
	router := newTestRouter(NewHandler(HandlerConfig{
		Settings: staticSettingsManager{}, Mutations: mutations,
	}))
	response := patchDetectedCacheSettings(t, router, settings)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Body.String(), "credentials") {
		t.Fatalf("response exposed internal failure: %s", response.Body.String())
	}
}

func patchDetectedCacheSettings(
	t *testing.T,
	router http.Handler,
	settings StorageMaintenanceSettings,
	dedicatedDocker ...bool,
) *httptest.ResponseRecorder {
	t.Helper()
	confirmations := map[string]string{"detected_go_cache_path": settings.GoCache.AdoptedPath}
	if len(dedicatedDocker) > 0 && dedicatedDocker[0] {
		confirmations["dedicated_docker"] = "DEDICATED"
	}
	body, err := json.Marshal(map[string]any{
		"settings":      settings,
		"confirmations": confirmations,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/system/storage/settings", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func detectedGoCacheOperations(
	t *testing.T,
	settings *SettingsStore,
	detectedPath string,
	detected bool,
) *Operations {
	t.Helper()
	return NewOperations(OperationsConfig{
		Settings: settings, GoCache: detectedGoCacheDouble{path: detectedPath, available: detected},
		GoCacheMutations: NewMutationGate(),
	})
}

type detectedGoCacheDouble struct {
	path      string
	available bool
}

func (detectedGoCacheDouble) ValidateAdoption(context.Context, string, string) error { return nil }
func (d detectedGoCacheDouble) DetectedCache(StorageMaintenanceSettings) (string, bool) {
	return d.path, d.available
}
