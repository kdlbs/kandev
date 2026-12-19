package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/prompts/models"
	"github.com/kandev/kandev/internal/prompts/service"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
	"gopkg.in/yaml.v3"
)

func getResponse(t *testing.T, router *gin.Engine, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func importPromptsJSON(t *testing.T, router *gin.Engine, yamlText string) *httptest.ResponseRecorder {
	t.Helper()
	return postJSON(t, router, "/api/v1/prompts/import", map[string]string{"yaml": yamlText})
}

func promptExportYAML(t *testing.T, entries ...models.PromptPortable) string {
	t.Helper()
	data, err := yaml.Marshal(models.PromptExport{
		Version: models.PromptExportVersion,
		Type:    models.PromptExportType,
		Prompts: entries,
	})
	if err != nil {
		t.Fatalf("marshal export: %v", err)
	}
	return string(data)
}

func decodeExportBody(t *testing.T, rec *httptest.ResponseRecorder) models.PromptExport {
	t.Helper()
	var document models.PromptExport
	if err := yaml.Unmarshal(rec.Body.Bytes(), &document); err != nil {
		t.Fatalf("decode export body: %v (body %s)", err, rec.Body.String())
	}
	return document
}

func TestHTTPExportPromptsReturnsYAMLDocument(t *testing.T) {
	router, cleanup := newTestRouter(t)
	t.Cleanup(cleanup)
	created := postJSON(t, router, "/api/v1/prompts", map[string]string{"name": "exported", "content": "body"})
	if created.Code != http.StatusOK {
		t.Fatalf("seed prompt: %d %s", created.Code, created.Body.String())
	}

	rec := getResponse(t, router, "/api/v1/prompts/export")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/x-yaml" {
		t.Fatalf("expected application/x-yaml, got %q", got)
	}
	document := decodeExportBody(t, rec)
	if document.Version != models.PromptExportVersion || document.Type != models.PromptExportType {
		t.Fatalf("unexpected document header: %+v", document)
	}
	if len(document.Prompts) < 2 {
		t.Fatalf("expected built-ins plus the manual prompt, got %+v", document.Prompts)
	}
	// List order: built-ins first, then by name. The manual prompt sorts last.
	last := document.Prompts[len(document.Prompts)-1]
	if last.Name != "exported" || last.Content != "body" {
		t.Fatalf("expected the manual prompt last in list order, got %+v", last)
	}
	// The portable entry carries only name and content.
	var raw struct {
		Prompts []map[string]any `yaml:"prompts"`
	}
	if err := yaml.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode export entries: %v", err)
	}
	if len(raw.Prompts) > 0 {
		entry := raw.Prompts[0]
		if _, hasID := entry["id"]; hasID {
			t.Fatalf("export entries must not carry ids: %+v", entry)
		}
	}
}

func TestHTTPExportPromptByID(t *testing.T) {
	router, cleanup := newTestRouter(t)
	t.Cleanup(cleanup)
	created := postJSON(t, router, "/api/v1/prompts", map[string]string{"name": "single", "content": "one"})
	if created.Code != http.StatusOK {
		t.Fatalf("seed prompt: %d %s", created.Code, created.Body.String())
	}
	var prompt struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &prompt); err != nil {
		t.Fatalf("decode prompt: %v", err)
	}

	rec := getResponse(t, router, "/api/v1/prompts/"+prompt.ID+"/export")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body %s", rec.Code, rec.Body.String())
	}
	document := decodeExportBody(t, rec)
	if len(document.Prompts) != 1 || document.Prompts[0].Name != "single" {
		t.Fatalf("expected one entry, got %+v", document.Prompts)
	}

	missing := getResponse(t, router, "/api/v1/prompts/does-not-exist/export")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body %s", missing.Code, missing.Body.String())
	}
}

func TestHTTPImportPromptsCreatesAndSkips(t *testing.T) {
	router, cleanup := newTestRouter(t)
	t.Cleanup(cleanup)
	seed := postJSON(t, router, "/api/v1/prompts", map[string]string{"name": "existing", "content": "original"})
	if seed.Code != http.StatusOK {
		t.Fatalf("seed prompt: %d %s", seed.Code, seed.Body.String())
	}

	rec := importPromptsJSON(t, router, promptExportYAML(t,
		models.PromptPortable{Name: "fresh", Content: "new"},
		models.PromptPortable{Name: "existing", Content: "replaced"},
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Created []string `json:"created"`
		Skipped []string `json:"skipped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if fmt.Sprint(result.Created) != "[fresh]" || fmt.Sprint(result.Skipped) != "[existing]" {
		t.Fatalf("unexpected result: %+v", result)
	}

	listed := getResponse(t, router, "/api/v1/prompts")
	if !strings.Contains(listed.Body.String(), "fresh") {
		t.Fatalf("imported prompt missing from list: %s", listed.Body.String())
	}
	if strings.Contains(listed.Body.String(), "replaced") {
		t.Fatalf("skip must not replace existing content: %s", listed.Body.String())
	}
}

func TestHTTPImportPromptsEmptyDocumentReturnsEmptyLists(t *testing.T) {
	router, cleanup := newTestRouter(t)
	t.Cleanup(cleanup)
	rec := importPromptsJSON(t, router, promptExportYAML(t))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body %s", rec.Code, rec.Body.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	for _, key := range []string{"created", "skipped"} {
		value, ok := raw[key]
		if !ok || value == nil {
			t.Fatalf("%s must be present and never null: %s", key, rec.Body.String())
		}
	}
}

func TestHTTPImportPromptsRejectsInvalidDocuments(t *testing.T) {
	router, cleanup := newTestRouter(t)
	t.Cleanup(cleanup)
	cases := map[string]string{
		"invalid yaml":    "prompts: [unterminated",
		"wrong type":      "version: 1\ntype: kandev_workflow\nprompts: []\n",
		"duplicate names": "version: 1\ntype: kandev_prompts\nprompts:\n  - name: same\n    content: a\n  - name: same\n    content: b\n",
		"empty yaml":      "   ",
	}
	for name, yamlText := range cases {
		t.Run(name, func(t *testing.T) {
			rec := importPromptsJSON(t, router, yamlText)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d body %s", rec.Code, rec.Body.String())
			}
		})
	}
	listed := getResponse(t, router, "/api/v1/prompts")
	if strings.Contains(listed.Body.String(), "same") {
		t.Fatalf("invalid documents must create nothing: %s", listed.Body.String())
	}
}

func TestHTTPImportPromptsRejectsTrailingYAMLDocuments(t *testing.T) {
	router, svc, cleanup := newTestRouterWithService(t, authn.Identity{UserID: "test-admin", Role: authn.RoleAdmin, Synthetic: true})
	t.Cleanup(cleanup)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(eventBus.Close)
	svc.SetEventBus(eventBus, log)
	events := 0
	_, err = eventBus.Subscribe("prompts.changed", func(context.Context, *bus.Event) error {
		events++
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	first := promptExportYAML(t, models.PromptPortable{Name: "must-not-import", Content: "first"})
	for name, trailing := range map[string]string{
		"valid second document":     "---\nversion: 1\ntype: kandev_prompts\nprompts: []\n",
		"malformed second document": "---\nnot: [valid\n",
	} {
		t.Run(name, func(t *testing.T) {
			rec := importPromptsJSON(t, router, first+trailing)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d body %s", rec.Code, rec.Body.String())
			}
			if _, err := svc.GetPromptByName(context.Background(), "must-not-import"); err != service.ErrPromptNotFound {
				t.Fatalf("first document must not be imported: %v", err)
			}
			if events != 0 {
				t.Fatalf("invalid document must not publish changes, got %d", events)
			}
		})
	}
}

func TestHTTPImportPromptsOverLimitReturns413(t *testing.T) {
	router, cleanup := newTestRouter(t)
	t.Cleanup(cleanup)
	huge := strings.Repeat("a", (8<<20)+1)
	rec := importPromptsJSON(t, router, huge)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rec.Code)
	}
}

func TestHTTPImportPromptsListLimitReturns422(t *testing.T) {
	router, svc, cleanup := newTestRouterWithService(t, authn.Identity{
		UserID: "test-admin", Role: authn.RoleAdmin, Synthetic: true,
	})
	t.Cleanup(cleanup)
	listed := getResponse(t, router, "/api/v1/prompts")
	var current struct {
		Prompts []struct{} `json:"prompts"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &current); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	ctx := context.Background()
	// Fill every slot but one so a two-entry document overflows the pre-check.
	for i := len(current.Prompts); i < promptstore.MaxPromptListItems-1; i++ {
		if _, err := svc.CreatePrompt(ctx, fmt.Sprintf("fill-%04d", i), "x"); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	rec := importPromptsJSON(t, router, promptExportYAML(t,
		models.PromptPortable{Name: "overflow-a", Content: "a"},
		models.PromptPortable{Name: "overflow-b", Content: "b"},
	))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d body %s", rec.Code, rec.Body.String())
	}
}
