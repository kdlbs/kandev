package taskmemory

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	commonmemory "github.com/kandev/kandev/internal/common/taskmemory"
)

func TestHandlerGetAndPatchTaskMemorySettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.killCount = 2
	pool.processInPool[4242] = true
	service := newTestService(t, raw, pool, Environment{})
	if err := service.LoadStartup(t.Context()); err != nil {
		t.Fatal(err)
	}
	service.RecordHelperStarted(t.Context(), 4242, false, false)
	router := taskMemoryRouter(service)

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(
		http.MethodGet, "/api/v1/system/task-memory/settings", nil,
	))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body=%s", getResponse.Code, getResponse.Body.String())
	}
	var initial Response
	if err := json.Unmarshal(getResponse.Body.Bytes(), &initial); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if initial.Settings.Mode != ModeOff || initial.Settings.CustomGiB != 0 ||
		initial.Settings.Remote || initial.State != StateOff ||
		initial.EffectiveBytes != nil || initial.UsableBytes != 16*commonmemory.GiB ||
		initial.AutomaticBytes != 12*commonmemory.GiB ||
		initial.KillCount == nil || *initial.KillCount != 2 {
		t.Fatalf("initial response = %+v", initial)
	}
	if strings.Contains(getResponse.Body.String(), "enable_command") {
		t.Fatalf("unexpected enable_command: %s", getResponse.Body.String())
	}
	t.Logf("task memory GET response: %s", getResponse.Body.String())

	patchRequest := httptest.NewRequest(
		http.MethodPatch, "/api/v1/system/task-memory/settings",
		strings.NewReader(`{"mode":"automatic"}`),
	)
	patchRequest.Header.Set("Content-Type", "application/json")
	patchResponse := httptest.NewRecorder()
	router.ServeHTTP(patchResponse, patchRequest)
	if patchResponse.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d, body=%s", patchResponse.Code, patchResponse.Body.String())
	}
	var updated Response
	if err := json.Unmarshal(patchResponse.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode PATCH: %v", err)
	}
	if updated.Settings.Mode != ModeAutomatic || updated.Settings.Remote ||
		updated.EffectiveBytes == nil || *updated.EffectiveBytes != 12*commonmemory.GiB {
		t.Fatalf("updated response = %+v", updated)
	}
	t.Logf("task memory PATCH response: %s", patchResponse.Body.String())
}

func TestHandlerRejectsMalformedAndInvalidPatches(t *testing.T) {
	gin.SetMode(gin.TestMode)
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	router := taskMemoryRouter(newTestService(t, raw, pool, Environment{}))

	for _, body := range []string{
		"not-json",
		`null`,
		`[]`,
		`{"mode":null}`,
		`{"unknown":true}`,
		`{"mode":"custom","custom_gib":0}`,
		`{"mode":"custom","custom_gib":17}`,
		`{"mode":"sometimes"}`,
		`{"mode":"off"} trailing`,
	} {
		t.Run(body, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodPatch, "/api/v1/system/task-memory/settings",
				strings.NewReader(body),
			)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
			}
		})
	}
	if raw.saveCalls != 0 {
		t.Fatalf("invalid patches saved settings %d times", raw.saveCalls)
	}
}

func TestHandlerFailedSystemdCallReturnsSavedSettingsNot500(t *testing.T) {
	gin.SetMode(gin.TestMode)
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.applyErr = errors.New("systemd failed")
	service := newTestService(t, raw, pool, Environment{})
	if err := service.LoadStartup(t.Context()); err != nil {
		t.Fatal(err)
	}
	router := taskMemoryRouter(service)
	request := httptest.NewRequest(
		http.MethodPatch, "/api/v1/system/task-memory/settings",
		strings.NewReader(`{"mode":"automatic"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var body Response
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Settings.Mode != ModeAutomatic || body.State != StateUnavailable ||
		body.Reason != string(commonmemory.ReasonSetupFailed) || body.EffectiveBytes != nil {
		t.Fatalf("failed apply body = %+v", body)
	}
}

func TestHandlerReturnsBadRequestForPauseWithoutActivePool(t *testing.T) {
	gin.SetMode(gin.TestMode)
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	router := taskMemoryRouter(newTestService(t, raw, pool, Environment{}))
	request := httptest.NewRequest(
		http.MethodPatch, "/api/v1/system/task-memory/settings",
		strings.NewReader(`{"paused":true}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
}

func taskMemoryRouter(service *Service) *gin.Engine {
	router := gin.New()
	group := router.Group("/api/v1/system")
	RegisterRoutes(group, group, service)
	return router
}
