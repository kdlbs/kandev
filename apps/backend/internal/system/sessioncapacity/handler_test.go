package sessioncapacity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHandlerGetAndPatchSessionCapacitySettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	raw := &memoryRawStore{}
	service := NewService(NewStore(raw), &fakeTarget{}, Environment{}, testLogger(t))
	router := sessionCapacityRouter(service)

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(
		http.MethodGet, "/api/v1/system/session-capacity/settings", nil,
	))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body=%s", getResponse.Code, getResponse.Body.String())
	}
	var initial Response
	if err := json.Unmarshal(getResponse.Body.Bytes(), &initial); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if !reflect.DeepEqual(initial.Settings, (Settings{Enabled: false, MaxSessions: DefaultMaxSessions, Policy: PolicyAutomatic, GradeLimits: map[string]int{}})) {
		t.Fatalf("initial settings = %+v", initial.Settings)
	}

	patchRequest := httptest.NewRequest(
		http.MethodPatch, "/api/v1/system/session-capacity/settings",
		bytes.NewBufferString(`{"enabled":true,"max_sessions":6}`),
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
	if !reflect.DeepEqual(updated.Settings, (Settings{Enabled: true, MaxSessions: 6, Policy: PolicyAutomatic, GradeLimits: map[string]int{}})) {
		t.Fatalf("updated settings = %+v", updated.Settings)
	}
}

func TestHandlerReturnsBadRequestForMalformedOrInvalidPatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := sessionCapacityRouter(NewService(
		NewStore(&memoryRawStore{}), &fakeTarget{}, Environment{}, testLogger(t),
	))

	for _, body := range []string{
		"not-json",
		`null`,
		`{"enabled":null}`,
		`{"enabled":"yes"}`,
		`{"max_sessions":0}`,
		`{"max_sessions":1} trailing`,
	} {
		t.Run(body, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodPatch, "/api/v1/system/session-capacity/settings",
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
}

func TestHandlerReturnsConflictForEnvironmentLock(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := sessionCapacityRouter(NewService(
		NewStore(&memoryRawStore{}), &fakeTarget{},
		Environment{Value: "6", Present: true}, testLogger(t),
	))
	request := httptest.NewRequest(
		http.MethodPatch, "/api/v1/system/session-capacity/settings",
		strings.NewReader(`{"enabled":true}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerKeepsLoadSaveAndTargetErrorsGeneric(t *testing.T) {
	gin.SetMode(gin.TestMode)
	loadFailure := errors.New("database secret should not be exposed")
	loadRouter := sessionCapacityRouter(NewService(
		NewStore(&memoryRawStore{getErr: loadFailure}), &fakeTarget{}, Environment{}, testLogger(t),
	))
	getResponse := httptest.NewRecorder()
	loadRouter.ServeHTTP(getResponse, httptest.NewRequest(
		http.MethodGet, "/api/v1/system/session-capacity/settings", nil,
	))
	if getResponse.Code != http.StatusInternalServerError || strings.Contains(getResponse.Body.String(), loadFailure.Error()) {
		t.Fatalf("load error response = %d %s", getResponse.Code, getResponse.Body.String())
	}

	saveFailure := errors.New("save secret should not be exposed")
	saveRouter := sessionCapacityRouter(NewService(
		NewStore(&memoryRawStore{saveErr: saveFailure}), &fakeTarget{}, Environment{}, testLogger(t),
	))
	saveRequest := httptest.NewRequest(
		http.MethodPatch, "/api/v1/system/session-capacity/settings",
		strings.NewReader(`{"enabled":true}`),
	)
	saveRequest.Header.Set("Content-Type", "application/json")
	saveResponse := httptest.NewRecorder()
	saveRouter.ServeHTTP(saveResponse, saveRequest)
	if saveResponse.Code != http.StatusInternalServerError || strings.Contains(saveResponse.Body.String(), saveFailure.Error()) {
		t.Fatalf("save error response = %d %s", saveResponse.Code, saveResponse.Body.String())
	}

	targetRouter := sessionCapacityRouter(NewService(
		NewStore(&memoryRawStore{}), nil, Environment{}, testLogger(t),
	))
	targetRequest := httptest.NewRequest(
		http.MethodPatch, "/api/v1/system/session-capacity/settings",
		strings.NewReader(`{"enabled":true}`),
	)
	targetRequest.Header.Set("Content-Type", "application/json")
	targetResponse := httptest.NewRecorder()
	targetRouter.ServeHTTP(targetResponse, targetRequest)
	if targetResponse.Code != http.StatusInternalServerError {
		t.Fatalf("target error status = %d, body=%s", targetResponse.Code, targetResponse.Body.String())
	}
}

func sessionCapacityRouter(service *Service) *gin.Engine {
	router := gin.New()
	group := router.Group("/api/v1/system")
	RegisterRoutes(group, group, service)
	return router
}

type observingTarget struct {
	fakeTarget
	observation Observation
}

func (t *observingTarget) SessionCapacityObservation(context.Context) Observation {
	return t.observation
}

func TestHandlerReturnsObservationOnlyWhenRequested(t *testing.T) {
	gin.SetMode(gin.TestMode)
	inUse := 2
	target := &observingTarget{observation: Observation{
		Policy: PolicyAutomatic, Enabled: true, Known: true, InUse: &inUse, Limit: 4,
	}}
	router := sessionCapacityRouter(NewService(NewStore(&memoryRawStore{}), target, Environment{}, testLogger(t)))

	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/api/v1/system/session-capacity/settings", false},
		{"/api/v1/system/session-capacity/settings?observation=true", true},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s status = %d", tc.path, response.Code)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		_, present := body["observation"]
		if present != tc.want {
			t.Fatalf("%s observation present = %v, want %v", tc.path, present, tc.want)
		}
		if tc.want {
			var got Observation
			if err := json.Unmarshal(body["observation"], &got); err != nil {
				t.Fatalf("decode observation: %v", err)
			}
			if got.InUse == nil || *got.InUse != 2 || got.Limit != 4 || !got.Known {
				t.Fatalf("observation = %+v", got)
			}
		}
	}
}

// @covers AC-AGENTS-SESSION-CEILING-002.8
func TestHandlerOmitsObservationForTargetWithoutReader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := sessionCapacityRouter(NewService(NewStore(&memoryRawStore{}), &fakeTarget{}, Environment{}, testLogger(t)))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/system/session-capacity/settings?observation=true", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, present := body["observation"]; present {
		t.Fatalf("unexpected observation: %s", response.Body.String())
	}
}

// @covers AC-AGENTS-SESSION-CEILING-002.8
func TestObservationJSONOmitsUnknownCountsAndKeepsGradeLimits(t *testing.T) {
	raw, err := json.Marshal(Observation{Policy: PolicyAutomatic, Limit: 4, GradeLimits: map[string]int{}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, key := range []string{"in_use", "grade_in_use"} {
		if _, present := body[key]; present {
			t.Fatalf("%s present for unknown population: %s", key, raw)
		}
	}
	if string(body["grade_limits"]) != "{}" {
		t.Fatalf("grade_limits = %s, want {}", body["grade_limits"])
	}
	zero := 0
	raw, err = json.Marshal(Observation{Known: true, InUse: &zero, GradeLimits: map[string]int{}})
	if err != nil {
		t.Fatalf("marshal known zero: %v", err)
	}
	if err := json.Unmarshal(raw, &body); err != nil || string(body["in_use"]) != "0" {
		t.Fatalf("known zero in_use not serialized: %s", raw)
	}
}

// @covers AC-AGENTS-SESSION-CEILING-002.8
func TestHandlerOmitsUnknownUsageAndReturnsEmptyGradeLimits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	target := &observingTarget{observation: Observation{
		Policy: PolicyAutomatic, Enabled: true, Limit: 4,
	}}
	router := sessionCapacityRouter(NewService(NewStore(&memoryRawStore{}), target, Environment{}, testLogger(t)))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/system/session-capacity/settings?observation=true", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Observation map[string]json.RawMessage `json:"observation"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, present := body.Observation["in_use"]; present {
		t.Fatalf("in_use present for unknown population: %s", body.Observation["in_use"])
	}
	if _, present := body.Observation["grade_in_use"]; present {
		t.Fatalf("grade_in_use present for unknown population: %s", body.Observation["grade_in_use"])
	}
	if got := string(body.Observation["grade_limits"]); got != "{}" {
		t.Fatalf("grade_limits = %s, want an empty object", got)
	}
}

// @covers AC-AGENTS-SESSION-CEILING-002.8
func TestHandlerKeepsKnownZeroUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	zero := 0
	target := &observingTarget{observation: Observation{
		Policy: PolicyAutomatic, Enabled: true, Known: true, InUse: &zero, Limit: 4,
	}}
	router := sessionCapacityRouter(NewService(NewStore(&memoryRawStore{}), target, Environment{}, testLogger(t)))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/system/session-capacity/settings?observation=true", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Observation map[string]json.RawMessage `json:"observation"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := string(body.Observation["in_use"]); got != "0" {
		t.Fatalf("in_use = %s, want 0", got)
	}
	if got := string(body.Observation["grade_limits"]); got != "{}" {
		t.Fatalf("grade_limits = %s, want an empty object", got)
	}
}
