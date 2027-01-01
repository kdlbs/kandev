package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/prompts/models"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
	"gopkg.in/yaml.v3"
)

func transferDoc(entries ...models.PromptPortable) *models.PromptExport {
	return &models.PromptExport{
		Version: models.PromptExportVersion,
		Type:    models.PromptExportType,
		Prompts: entries,
	}
}

func TestParsePromptExportAcceptsYAMLAndJSON(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	_, err := svc.CreatePrompt(ctx, "yaml-src", "content")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	exported, err := svc.ExportPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	yamlText, err := yaml.Marshal(exported)
	if err != nil {
		t.Fatalf("marshal yaml: %v", err)
	}
	fromYAML, err := ParsePromptExport(string(yamlText))
	if err != nil {
		t.Fatalf("parse yaml: %v", err)
	}
	if len(fromYAML.Prompts) != len(exported.Prompts) {
		t.Fatalf("yaml round trip lost entries")
	}
	jsonText, err := json.Marshal(exported)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	fromJSON, err := ParsePromptExport(string(jsonText))
	if err != nil {
		t.Fatalf("parse json: %v", err)
	}
	if fromJSON.Type != models.PromptExportType || fromJSON.Version != models.PromptExportVersion {
		t.Fatalf("json round trip lost document fields: %+v", fromJSON)
	}
	if _, err := ParsePromptExport("prompts: [unterminated"); err == nil {
		t.Fatal("expected invalid YAML error")
	}
}

func TestParsePromptExportRejectsTrailingDocuments(t *testing.T) {
	valid := "version: 1\ntype: kandev_prompts\nprompts: []\n"
	for name, text := range map[string]string{
		"valid second document":     valid + "---\nversion: 1\ntype: kandev_prompts\nprompts: []\n",
		"malformed second document": valid + "---\nnot: [valid\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParsePromptExport(text); err == nil {
				t.Fatal("expected trailing YAML document to be rejected")
			}
		})
	}
}

func TestExportPromptsAllKeepsListOrder(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	for _, name := range []string{"zebra", "apple"} {
		if _, err := svc.CreatePrompt(ctx, name, "content-"+name); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}
	exported, err := svc.ExportPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if exported.Version != models.PromptExportVersion || exported.Type != models.PromptExportType {
		t.Fatalf("unexpected document header: %+v", exported)
	}
	// Built-ins are seeded first, then prompts sort by name.
	names := make([]string, 0, len(exported.Prompts))
	for _, entry := range exported.Prompts {
		names = append(names, entry.Name)
	}
	want := []string{"apple", "zebra"}
	if names[len(names)-2] != "apple" || names[len(names)-1] != "zebra" {
		t.Fatalf("expected trailing manual prompts %v in list order, got %v", want, names)
	}
	for _, entry := range exported.Prompts {
		if entry.Name == "apple" && entry.Content != "content-apple" {
			t.Fatalf("content mismatch: %+v", entry)
		}
	}
}

func TestExportPromptsByNameReturnsListOrderOrNotFound(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	if _, err := svc.CreatePrompt(ctx, "alpha", "a"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := svc.CreatePrompt(ctx, "beta", "b"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// Request order does not matter; the result follows list order.
	exported, err := svc.ExportPrompts(ctx, []string{"beta", "alpha"})
	if err != nil {
		t.Fatalf("export by names: %v", err)
	}
	if len(exported.Prompts) != 2 || exported.Prompts[0].Name != "alpha" || exported.Prompts[1].Name != "beta" {
		t.Fatalf("unexpected export: %+v", exported.Prompts)
	}
	if _, err := svc.ExportPrompts(ctx, []string{"alpha", "missing"}); err != ErrPromptNotFound {
		t.Fatalf("expected ErrPromptNotFound, got %v", err)
	}
	empty, err := svc.ExportPrompts(ctx, []string{})
	if err != nil {
		t.Fatalf("empty name set: %v", err)
	}
	if len(empty.Prompts) != 0 {
		t.Fatalf("empty name set must export nothing, got %+v", empty.Prompts)
	}
}

func TestExportPromptByID(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	created, err := svc.CreatePrompt(ctx, "solo", "only")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	exported, err := svc.ExportPrompt(ctx, created.ID)
	if err != nil {
		t.Fatalf("export by id: %v", err)
	}
	if len(exported.Prompts) != 1 || exported.Prompts[0].Name != "solo" || exported.Prompts[0].Content != "only" {
		t.Fatalf("unexpected document: %+v", exported.Prompts)
	}
	if _, err := svc.ExportPrompt(ctx, "no-such-id"); err != ErrPromptNotFound {
		t.Fatalf("expected ErrPromptNotFound, got %v", err)
	}
}

func TestImportPromptsCreatesSkipsAndTrims(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	existing, err := svc.CreatePrompt(ctx, "existing", "original")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	result, err := svc.ImportPrompts(ctx, transferDoc(
		models.PromptPortable{Name: " padded ", Content: " trimmed "},
		models.PromptPortable{Name: "existing", Content: "must not replace"},
		models.PromptPortable{Name: "second", Content: "s"},
	))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if fmt.Sprint(result.Created) != "[padded second]" {
		t.Fatalf("created not in document order: %v", result.Created)
	}
	if fmt.Sprint(result.Skipped) != "[existing]" {
		t.Fatalf("skipped mismatch: %v", result.Skipped)
	}
	trimmed, err := svc.GetPromptByName(ctx, "padded")
	if err != nil {
		t.Fatalf("trimmed prompt missing: %v", err)
	}
	if trimmed.Content != "trimmed" || trimmed.Source != models.PromptSourceManual {
		t.Fatalf("unexpected trimmed prompt: %+v", trimmed)
	}
	unchanged, err := svc.GetPromptByID(ctx, existing.ID)
	if err != nil {
		t.Fatalf("existing prompt missing: %v", err)
	}
	if unchanged.Content != "original" {
		t.Fatalf("skip must not change existing prompt: %+v", unchanged)
	}
}

func TestImportPromptsEmptyListCreatesNothing(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	result, err := svc.ImportPrompts(ctx, transferDoc())
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if result.Created == nil || result.Skipped == nil {
		t.Fatalf("result lists must never be null: %+v", result)
	}
	if len(result.Created) != 0 || len(result.Skipped) != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	prompts, err := svc.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, prompt := range prompts {
		if !prompt.Builtin {
			t.Fatalf("empty import must not create prompts, found %q", prompt.Name)
		}
	}
}

func TestImportPromptsInvalidDocumentCreatesNothing(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	before, err := svc.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	badDocuments := map[string]*models.PromptExport{
		"bad version": {Version: 9, Type: models.PromptExportType},
		"bad type":    {Version: models.PromptExportVersion, Type: "other"},
		"empty name":  transferDoc(models.PromptPortable{Name: " ", Content: "x"}),
		"dup names": transferDoc(
			models.PromptPortable{Name: "same", Content: "a"},
			models.PromptPortable{Name: " same ", Content: "b"},
		),
	}
	for name, document := range badDocuments {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.ImportPrompts(ctx, document); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	after, err := svc.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(after) != len(before) {
		t.Fatalf("invalid documents must create nothing: before %d after %d", len(before), len(after))
	}
}

func TestImportPromptsRejectsListLimitOverflow(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	prompts, err := svc.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	// Seed to limit-1 rows so the store would still accept one more create;
	// only the import pre-check can keep a two-entry document from creating.
	for i := len(prompts); i < promptstore.MaxPromptListItems-1; i++ {
		if _, err := svc.CreatePrompt(ctx, fmt.Sprintf("seed-%04d", i), "x"); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	result, err := svc.ImportPrompts(ctx, transferDoc(
		models.PromptPortable{Name: "overflow-a", Content: "a"},
		models.PromptPortable{Name: "overflow-b", Content: "b"},
	))
	if err != ErrPromptListLimit {
		t.Fatalf("expected ErrPromptListLimit, got %v (result %+v)", err, result)
	}
	if _, err := svc.GetPromptByName(ctx, "overflow-a"); err != ErrPromptNotFound {
		t.Fatalf("overflow import must create nothing, got %v", err)
	}
}

func TestImportPromptsPublishesOneEventOnlyWhenCreating(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(eventBus.Close)
	svc.SetEventBus(eventBus, log)
	var received int
	_, err = eventBus.Subscribe("prompts.changed", func(_ context.Context, _ *bus.Event) error {
		received++
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if _, err := svc.ImportPrompts(ctx, transferDoc(models.PromptPortable{Name: "fresh", Content: "c"})); err != nil {
		t.Fatalf("import: %v", err)
	}
	if received != 1 {
		t.Fatalf("expected exactly one change event, got %d", received)
	}
	if _, err := svc.ImportPrompts(ctx, transferDoc(models.PromptPortable{Name: "fresh", Content: "other"})); err != nil {
		t.Fatalf("all-skip import: %v", err)
	}
	if received != 1 {
		t.Fatalf("all-skip import must not publish, got %d events", received)
	}
}

// transferRaceRepo injects write failures into the real repository so the
// partial-import paths a sequential run cannot reach become deterministic.
type transferRaceRepo struct {
	promptstore.Repository
	createErr     error
	failCreateAt  int // 1-based CreatePrompt call that fails; 0 disables
	deleteErr     error
	beforeFailure func(context.Context)
	creates       int
}

func (r *transferRaceRepo) CreatePrompt(ctx context.Context, prompt *models.Prompt) error {
	r.creates++
	if r.failCreateAt > 0 && r.creates == r.failCreateAt {
		if r.beforeFailure != nil {
			r.beforeFailure(ctx)
		}
		return r.createErr
	}
	return r.Repository.CreatePrompt(ctx, prompt)
}

func (r *transferRaceRepo) DeletePrompt(ctx context.Context, id string) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	return r.Repository.DeletePrompt(ctx, id)
}

func (r *transferRaceRepo) DeletePromptIfUnchanged(ctx context.Context, prompt *models.Prompt) (bool, error) {
	if r.deleteErr != nil {
		return false, r.deleteErr
	}
	return r.Repository.DeletePromptIfUnchanged(ctx, prompt)
}

func subscribePromptChanges(t *testing.T, svc *Service) *int {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(eventBus.Close)
	svc.SetEventBus(eventBus, log)
	count := new(int)
	_, err = eventBus.Subscribe("prompts.changed", func(_ context.Context, _ *bus.Event) error {
		*count++
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return count
}

// A concurrent create that wins a name between the snapshot and the insert
// keeps the committed prefix, reports the conflict, and still refreshes clients.
func TestImportPromptsNameRaceKeepsPrefixAndPublishes(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	published := subscribePromptChanges(t, svc)
	svc.repo = &transferRaceRepo{
		Repository:   svc.repo,
		failCreateAt: 2,
		createErr:    fmt.Errorf("UNIQUE constraint failed: custom_prompts.name"),
	}
	result, err := svc.ImportPrompts(ctx, transferDoc(
		models.PromptPortable{Name: "race-first", Content: "a"},
		models.PromptPortable{Name: "race-winner", Content: "b"},
		models.PromptPortable{Name: "race-later", Content: "c"},
	))
	if !errors.Is(err, ErrPromptAlreadyExists) {
		t.Fatalf("expected ErrPromptAlreadyExists, got %v", err)
	}
	if fmt.Sprint(result.Created) != "[race-first]" {
		t.Fatalf("committed prefix must be reported: %v", result.Created)
	}
	if _, err := svc.GetPromptByName(ctx, "race-first"); err != nil {
		t.Fatalf("committed prompt must survive: %v", err)
	}
	if _, err := svc.GetPromptByName(ctx, "race-later"); !errors.Is(err, ErrPromptNotFound) {
		t.Fatalf("entries after the conflict must not be created: %v", err)
	}
	if *published != 1 {
		t.Fatalf("partial import must publish one event, got %d", *published)
	}
}

// Any other mid-loop failure keeps the committed prefix, reports the error,
// and still refreshes clients.
func TestImportPromptsWriteFailureKeepsPrefixAndPublishes(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	published := subscribePromptChanges(t, svc)
	boom := errors.New("database unavailable")
	svc.repo = &transferRaceRepo{Repository: svc.repo, failCreateAt: 2, createErr: boom}
	result, err := svc.ImportPrompts(ctx, transferDoc(
		models.PromptPortable{Name: "keep-first", Content: "a"},
		models.PromptPortable{Name: "keep-boom", Content: "b"},
	))
	if !errors.Is(err, boom) {
		t.Fatalf("expected the write error, got %v", err)
	}
	if fmt.Sprint(result.Created) != "[keep-first]" {
		t.Fatalf("committed prefix must be reported: %v", result.Created)
	}
	if _, err := svc.GetPromptByName(ctx, "keep-first"); err != nil {
		t.Fatalf("committed prompt must survive: %v", err)
	}
	if *published != 1 {
		t.Fatalf("partial import must publish one event, got %d", *published)
	}
}

// A limit rejection racing a concurrent writer undoes the import's own creates
// and publishes nothing, preserving the no-create guarantee.
func TestImportPromptsLimitRaceUndoesCreatedPrompts(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	published := subscribePromptChanges(t, svc)
	svc.repo = &transferRaceRepo{
		Repository:   svc.repo,
		failCreateAt: 2,
		createErr:    promptstore.ErrPromptListLimit,
	}
	result, err := svc.ImportPrompts(ctx, transferDoc(
		models.PromptPortable{Name: "undo-first", Content: "a"},
		models.PromptPortable{Name: "undo-limit", Content: "b"},
	))
	if !errors.Is(err, ErrPromptListLimit) {
		t.Fatalf("expected ErrPromptListLimit, got %v", err)
	}
	if result != nil {
		t.Fatalf("a fully undone import must report no result, got %+v", result)
	}
	if _, err := svc.GetPromptByName(ctx, "undo-first"); !errors.Is(err, ErrPromptNotFound) {
		t.Fatalf("limit rejection must undo created prompts, got %v", err)
	}
	if *published != 0 {
		t.Fatalf("a fully undone import must publish nothing, got %d", *published)
	}
}

// When the undo itself fails, the surviving rows still get the change event.
func TestImportPromptsFailedUndoStillPublishes(t *testing.T) {
	ctx := context.Background()
	svc, cleanup := createService(t)
	t.Cleanup(cleanup)
	published := subscribePromptChanges(t, svc)
	svc.repo = &transferRaceRepo{
		Repository:   svc.repo,
		failCreateAt: 2,
		createErr:    promptstore.ErrPromptListLimit,
		deleteErr:    errors.New("delete failed"),
	}
	result, err := svc.ImportPrompts(ctx, transferDoc(
		models.PromptPortable{Name: "stuck-first", Content: "a"},
		models.PromptPortable{Name: "stuck-limit", Content: "b"},
	))
	if !errors.Is(err, ErrPromptListLimit) {
		t.Fatalf("expected ErrPromptListLimit, got %v", err)
	}
	if fmt.Sprint(result.Created) != "[stuck-first]" {
		t.Fatalf("surviving rows must be reported: %v", result.Created)
	}
	if _, err := svc.GetPromptByName(ctx, "stuck-first"); err != nil {
		t.Fatalf("surviving prompt must remain readable: %v", err)
	}
	if *published != 1 {
		t.Fatalf("surviving rows must publish one event, got %d", *published)
	}
}

func TestImportPromptsLimitRollbackPreservesConcurrentChanges(t *testing.T) {
	for _, tc := range []struct {
		name        string
		change      func(context.Context, promptstore.Repository, *models.Prompt) error
		wantContent string
		wantSource  string
	}{
		{
			name: "manual edit",
			change: func(ctx context.Context, repo promptstore.Repository, prompt *models.Prompt) error {
				prompt.Content = "edited by another user"
				return repo.UpdatePrompt(ctx, prompt)
			},
			wantContent: "edited by another user",
			wantSource:  models.PromptSourceManual,
		},
		{
			name: "sync adoption",
			change: func(ctx context.Context, repo promptstore.Repository, prompt *models.Prompt) error {
				_, err := repo.AdoptPromptAsOverride(ctx, prompt, "prompts/imported.md", "repository version", true)
				return err
			},
			wantContent: "imported content",
			wantSource:  models.PromptSourceOverride,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, cleanup := createService(t)
			t.Cleanup(cleanup)
			published := subscribePromptChanges(t, svc)
			svc.repo = &transferRaceRepo{
				Repository:   svc.repo,
				failCreateAt: 2,
				createErr:    promptstore.ErrPromptListLimit,
				beforeFailure: func(ctx context.Context) {
					prompt, err := svc.repo.GetPromptByName(ctx, "preserve-me")
					if err != nil {
						t.Errorf("load imported prompt: %v", err)
						return
					}
					if err := tc.change(ctx, svc.repo, prompt); err != nil {
						t.Errorf("concurrent change: %v", err)
					}
				},
			}
			result, err := svc.ImportPrompts(ctx, transferDoc(
				models.PromptPortable{Name: "preserve-me", Content: "imported content"},
				models.PromptPortable{Name: "limit-trigger", Content: "extra"},
			))
			if !errors.Is(err, ErrPromptListLimit) {
				t.Fatalf("expected list-limit error, got result=%+v err=%v", result, err)
			}
			if result == nil || fmt.Sprint(result.Created) != "[preserve-me]" {
				t.Fatalf("expected surviving imported prompt in result, got %+v", result)
			}
			got, err := svc.GetPromptByName(ctx, "preserve-me")
			if err != nil {
				t.Fatalf("concurrent change must survive rollback: %v", err)
			}
			if got.Content != tc.wantContent || got.Source != tc.wantSource {
				t.Fatalf("concurrent state lost: got content=%q source=%q", got.Content, got.Source)
			}
			if *published != 1 {
				t.Fatalf("surviving prompt must publish one change event, got %d", *published)
			}
		})
	}
}
