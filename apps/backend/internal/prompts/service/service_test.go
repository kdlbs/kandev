package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/prompts/models"
	promptstore "github.com/kdlbs/kandev/apps/backend/internal/prompts/store"
)

func createService(t *testing.T) (*Service, func()) {
	svc, _, cleanup := createServiceWithDB(t)
	return svc, cleanup
}

func createServiceWithDB(t *testing.T) (*Service, *sqlx.DB, func()) {
	t.Helper()
	tmpDir := t.TempDir()
	dbConn, err := db.OpenSQLite(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	repoImpl, repoCleanup, err := promptstore.Provide(sqlxDB, sqlxDB)
	if err != nil {
		t.Fatalf("create repo: %v", err)
	}
	cleanup := func() {
		if err := sqlxDB.Close(); err != nil {
			t.Errorf("close sqlite: %v", err)
		}
		if err := repoCleanup(); err != nil {
			t.Errorf("close repo: %v", err)
		}
	}
	return NewService(repoImpl), sqlxDB, cleanup
}

func TestService_CreatePromptValidation(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	if _, err := svc.CreatePrompt(ctx, "", "content"); err != ErrInvalidPrompt {
		t.Fatalf("expected invalid prompt error, got %v", err)
	}
	if _, err := svc.CreatePrompt(ctx, "name", ""); err != ErrInvalidPrompt {
		t.Fatalf("expected invalid prompt error, got %v", err)
	}
}

func TestService_UpdatePrompt(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	prompt, err := svc.CreatePrompt(ctx, "Morning", "Hello")
	if err != nil {
		t.Fatalf("create prompt: %v", err)
	}

	name := "Evening"
	content := "Goodbye"
	updated, err := svc.UpdatePrompt(ctx, prompt.ID, &name, &content)
	if err != nil {
		t.Fatalf("update prompt: %v", err)
	}
	if updated.Name != name {
		t.Fatalf("expected name %q, got %q", name, updated.Name)
	}
	if updated.Content != content {
		t.Fatalf("expected content %q, got %q", content, updated.Content)
	}
}

func TestService_CreatePromptDuplicateName(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	if _, err := svc.CreatePrompt(ctx, "shared-name", "first"); err != nil {
		t.Fatalf("seed prompt: %v", err)
	}
	if _, err := svc.CreatePrompt(ctx, "shared-name", "second"); err != ErrPromptAlreadyExists {
		t.Fatalf("expected ErrPromptAlreadyExists, got %v", err)
	}
	// Trimmed input still detected.
	if _, err := svc.CreatePrompt(ctx, "  shared-name  ", "third"); err != ErrPromptAlreadyExists {
		t.Fatalf("expected ErrPromptAlreadyExists for trimmed name, got %v", err)
	}
}

func TestService_UpdatePromptRenameToExisting(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	if _, err := svc.CreatePrompt(ctx, "alpha", "a"); err != nil {
		t.Fatalf("seed alpha: %v", err)
	}
	beta, err := svc.CreatePrompt(ctx, "beta", "b")
	if err != nil {
		t.Fatalf("seed beta: %v", err)
	}

	rename := "alpha"
	if _, err := svc.UpdatePrompt(ctx, beta.ID, &rename, nil); err != ErrPromptAlreadyExists {
		t.Fatalf("expected ErrPromptAlreadyExists, got %v", err)
	}
}

// Saving a prompt without changing its name (e.g. content-only edit, or sending
// the same name through the PATCH) must not trip the duplicate-name guard.
func TestService_UpdatePromptSameName(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	prompt, err := svc.CreatePrompt(ctx, "stable", "v1")
	if err != nil {
		t.Fatalf("seed prompt: %v", err)
	}

	sameName := "stable"
	newContent := "v2"
	updated, err := svc.UpdatePrompt(ctx, prompt.ID, &sameName, &newContent)
	if err != nil {
		t.Fatalf("update with same name: %v", err)
	}
	if updated.Content != newContent {
		t.Fatalf("expected content %q, got %q", newContent, updated.Content)
	}
}

func TestService_ResolvePromptContentUsesStoredPrompt(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	seeded, err := svc.repo.GetPromptByName(ctx, "ci-auto-fix")
	if err != nil {
		t.Fatalf("get built-in prompt: %v", err)
	}
	prompt, err := svc.UpdatePrompt(ctx, seeded.ID, nil, stringPtr("custom default"))
	if err != nil {
		t.Fatalf("update built-in prompt: %v", err)
	}
	if prompt.Content != "custom default" {
		t.Fatalf("updated content=%q", prompt.Content)
	}

	got := svc.ResolvePromptContent(ctx, "ci-auto-fix", "embedded fallback")
	if got != "custom default" {
		t.Fatalf("resolved content=%q, want custom default", got)
	}
}

func TestService_ResolvePromptContentFallsBack(t *testing.T) {
	svc := NewService(&raceRepo{})

	got := svc.ResolvePromptContent(context.Background(), "missing", "embedded fallback")
	if got != "embedded fallback" {
		t.Fatalf("resolved content=%q, want fallback", got)
	}
}

func TestService_ResolvePromptReferencesRecursive(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	if _, err := svc.CreatePrompt(ctx, "outer", "Before @middle after"); err != nil {
		t.Fatalf("seed outer: %v", err)
	}
	if _, err := svc.CreatePrompt(ctx, "middle", "Middle says @inner"); err != nil {
		t.Fatalf("seed middle: %v", err)
	}
	if _, err := svc.CreatePrompt(ctx, "inner", "Resolved inner"); err != nil {
		t.Fatalf("seed inner: %v", err)
	}

	got, err := svc.ResolvePromptReferences(ctx, "Please run @outer")
	if err != nil {
		t.Fatalf("resolve references: %v", err)
	}
	want := []PromptReferenceExpansion{
		{Name: "outer", Content: "Before @middle after"},
		{Name: "middle", Content: "Middle says @inner"},
		{Name: "inner", Content: "Resolved inner"},
	}
	if got == nil || len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestService_ResolvePromptReferencesSkipsListWithoutAtMention(t *testing.T) {
	svc := NewService(panicListPromptsRepo{})

	got, err := svc.ResolvePromptReferences(context.Background(), "plain text")
	if err != nil {
		t.Fatalf("resolve references: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %#v, want empty expansions", got)
	}
}
func TestService_ResolvePromptReferencesRejectsOversizedPlainContent(t *testing.T) {
	svc := NewService(panicListPromptsRepo{})

	_, err := svc.ResolvePromptReferences(context.Background(), strings.Repeat("x", maxPromptContentBytes+1))
	if !errors.Is(err, ErrInvalidPrompt) {
		t.Fatalf("expected ErrInvalidPrompt, got %v", err)
	}
}

func TestService_ResolvePromptReferencesSkipsUnknownInlineAndCycles(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	if _, err := svc.CreatePrompt(ctx, "outer", "Outer @inner"); err != nil {
		t.Fatalf("seed outer: %v", err)
	}
	if _, err := svc.CreatePrompt(ctx, "inner", "Inner @outer"); err != nil {
		t.Fatalf("seed inner: %v", err)
	}

	got, err := svc.ResolvePromptReferences(ctx, "email a@outer @missing @outer")
	if err != nil {
		t.Fatalf("resolve references: %v", err)
	}
	want := []PromptReferenceExpansion{
		{Name: "outer", Content: "Outer @inner"},
		{Name: "inner", Content: "Inner @outer"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestService_ResolvePromptReferencesMatchesStoredNames(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()
	ctx := context.Background()

	if _, err := svc.CreatePrompt(ctx, "Daily", "Short daily prompt"); err != nil {
		t.Fatalf("seed daily: %v", err)
	}
	if _, err := svc.CreatePrompt(ctx, "Daily Summary", "Summarize the work."); err != nil {
		t.Fatalf("seed daily summary: %v", err)
	}

	got, err := svc.ResolvePromptReferences(ctx, "Please run @Daily Summary.")
	if err != nil {
		t.Fatalf("resolve references: %v", err)
	}
	want := []PromptReferenceExpansion{{Name: "Daily Summary", Content: "Summarize the work."}}
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestService_ResolvePromptReferencesTreatsUnicodeNameCharactersAsPartOfReference(t *testing.T) {
	svc, cleanup := createService(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := svc.CreatePrompt(ctx, "daily", "Daily prompt"); err != nil {
		t.Fatalf("seed daily: %v", err)
	}

	got, err := svc.ResolvePromptReferences(ctx, "Ignore @dailyé @daily中 @daily\u0301, run @daily.")
	if err != nil {
		t.Fatalf("resolve references: %v", err)
	}
	if len(got) != 1 || got[0].Name != "daily" {
		t.Fatalf("got %#v, want one daily expansion", got)
	}
}
func TestService_ResolvePromptReferencesRejectsOverLimitInputs(t *testing.T) {
	tests := []struct {
		name    string
		prompts int
	}{
		{name: "too many candidates", prompts: maxPromptReferenceNames + 1},
		{name: "too many expansions", prompts: maxPromptReferenceExpansions + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prompts := make([]*models.Prompt, tt.prompts)
			var content strings.Builder
			for i := range prompts {
				name := fmt.Sprintf("prompt-%04d", i)
				prompts[i] = &models.Prompt{Name: name, Content: "content"}
				if i < maxPromptReferenceExpansions+1 {
					if content.Len() > 0 {
						content.WriteByte(' ')
					}
					content.WriteString("@")
					content.WriteString(name)
				}
			}

			svc := NewService(expansionLimitRepo{prompts: prompts})
			_, err := svc.ResolvePromptReferences(context.Background(), content.String())
			if !errors.Is(err, ErrPromptReferenceLimit) {
				t.Fatalf("expected ErrPromptReferenceLimit, got %v", err)
			}

		})
	}
}

func TestService_ResolvePromptReferencesTranslatesCandidateLimit(t *testing.T) {
	svc := NewService(candidateLimitRepo{})

	_, err := svc.ResolvePromptReferences(context.Background(), "run @daily")
	if !errors.Is(err, ErrPromptReferenceLimit) {
		t.Fatalf("expected ErrPromptReferenceLimit, got %v", err)
	}
}

type expansionLimitRepo struct {
	promptstore.Repository
	prompts []*models.Prompt
}

func (r expansionLimitRepo) ListPrompts(context.Context) ([]*models.Prompt, error) {
	return r.prompts, nil
}
func (r expansionLimitRepo) ListPromptsForReferenceExpansion(context.Context, int, int, int, int, int) ([]*models.Prompt, bool, error) {
	return r.prompts, false, nil
}

type candidateLimitRepo struct {
	promptstore.Repository
}

func (candidateLimitRepo) ListPromptsForReferenceExpansion(context.Context, int, int, int, int, int) ([]*models.Prompt, bool, error) {
	return nil, false, promptstore.ErrPromptReferenceCandidateLimit
}

// raceRepo simulates a TOCTOU loss against the SQLite UNIQUE index: the
// pre-check sees no row, but the write fails because a concurrent insert
// landed first. The service must translate that into ErrPromptAlreadyExists
// rather than letting the raw driver error fall through to a 500.
type raceRepo struct {
	promptstore.Repository
	createErr error
	updateErr error
}

type panicListPromptsRepo struct {
	promptstore.Repository
}

func (panicListPromptsRepo) ListPrompts(context.Context) ([]*models.Prompt, error) {
	panic("ListPrompts should not be called")
}

func (r *raceRepo) GetPromptByID(_ context.Context, id string) (*models.Prompt, error) {
	return &models.Prompt{ID: id, Name: "old", Content: "x"}, nil
}

func (r *raceRepo) GetPromptByName(_ context.Context, _ string) (*models.Prompt, error) {
	return nil, sql.ErrNoRows
}

func (r *raceRepo) CreatePrompt(_ context.Context, _ *models.Prompt) error { return r.createErr }
func (r *raceRepo) UpdatePrompt(_ context.Context, _ *models.Prompt) error { return r.updateErr }

func TestService_CreatePrompt_TranslatesUniqueConstraintRace(t *testing.T) {
	svc := NewService(&raceRepo{
		createErr: errors.New("UNIQUE constraint failed: custom_prompts.name"),
	})

	if _, err := svc.CreatePrompt(context.Background(), "any", "content"); err != ErrPromptAlreadyExists {
		t.Fatalf("expected ErrPromptAlreadyExists, got %v", err)
	}
}

func TestService_UpdatePrompt_TranslatesUniqueConstraintRace(t *testing.T) {
	svc := NewService(&raceRepo{
		updateErr: errors.New("UNIQUE constraint failed: custom_prompts.name"),
	})

	rename := "new-name"
	if _, err := svc.UpdatePrompt(context.Background(), "id-1", &rename, nil); err != ErrPromptAlreadyExists {
		t.Fatalf("expected ErrPromptAlreadyExists, got %v", err)
	}
}

func stringPtr(v string) *string { return &v }
