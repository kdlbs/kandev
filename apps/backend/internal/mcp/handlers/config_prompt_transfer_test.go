package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events/bus"
	promptmodels "github.com/kandev/kandev/internal/prompts/models"
	promptservice "github.com/kandev/kandev/internal/prompts/service"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func newPromptTransferFixture(t *testing.T) (*Handlers, *promptservice.Service, *ws.Dispatcher) {
	t.Helper()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "prompts.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	repo, _, err := promptstore.Provide(database, database)
	require.NoError(t, err)
	svc := promptservice.NewService(repo)
	h := &Handlers{logger: testLogger(t)}
	h.SetPromptTransfer(svc)
	dispatcher := ws.NewDispatcher()
	h.RegisterHandlers(dispatcher)
	return h, svc, dispatcher
}

// @covers AC-TASKS-SAVED-PROMPT-TRANSFER-004.2
func TestPromptTransferExportAll(t *testing.T) {
	_, svc, dispatcher := newPromptTransferFixture(t)
	ctx := context.Background()
	_, err := svc.CreatePrompt(ctx, "alpha", "Alpha content")
	require.NoError(t, err)
	resp, err := dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPExportSharedPrompts, map[string]any{}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	var document promptmodels.PromptExport
	require.NoError(t, json.Unmarshal(resp.Payload, &document))
	require.Equal(t, promptmodels.PromptExportVersion, document.Version)
	require.Equal(t, promptmodels.PromptExportType, document.Type)
	names := make([]string, 0, len(document.Prompts))
	for _, prompt := range document.Prompts {
		names = append(names, prompt.Name)
	}
	require.Contains(t, names, "alpha")
	require.Contains(t, names, "code-review")
}

func TestPromptTransferExportNames(t *testing.T) {
	_, svc, dispatcher := newPromptTransferFixture(t)
	ctx := context.Background()
	_, err := svc.CreatePrompt(ctx, "alpha", "Alpha content")
	require.NoError(t, err)
	resp, err := dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPExportSharedPrompts, map[string]any{"names": []string{"alpha", " code-review "}}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	var document promptmodels.PromptExport
	require.NoError(t, json.Unmarshal(resp.Payload, &document))
	require.Len(t, document.Prompts, 2)
	// List order keeps built-ins first, so the selected built-in precedes the manual prompt.
	require.Equal(t, "code-review", document.Prompts[0].Name)
	require.Equal(t, "alpha", document.Prompts[1].Name)

	resp, err = dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPExportSharedPrompts, map[string]any{"names": []string{"missing"}}))
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeNotFound)
}

func TestPromptTransferImport(t *testing.T) {
	_, svc, dispatcher := newPromptTransferFixture(t)
	ctx := context.Background()
	_, err := svc.CreatePrompt(ctx, "alpha", "Original alpha")
	require.NoError(t, err)
	doc := "version: 1\ntype: kandev_prompts\nprompts:\n  - name: beta\n    content: New beta\n  - name: alpha\n    content: Changed\n"
	resp, err := dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPImportSharedPrompts, map[string]any{"document": doc}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	var result promptservice.ImportResult
	require.NoError(t, json.Unmarshal(resp.Payload, &result))
	require.Equal(t, []string{"beta"}, result.Created)
	require.Equal(t, []string{"alpha"}, result.Skipped)
	created, err := svc.GetPromptByName(ctx, "beta")
	require.NoError(t, err)
	require.Equal(t, "New beta", created.Content)
	unchanged, err := svc.GetPromptByName(ctx, "alpha")
	require.NoError(t, err)
	require.Equal(t, "Original alpha", unchanged.Content)

	jsonDoc := `{"version":1,"type":"kandev_prompts","prompts":[{"name":"gamma","content":"New gamma"}]}`
	resp, err = dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPImportSharedPrompts, map[string]any{"document": jsonDoc}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	result = promptservice.ImportResult{}
	require.NoError(t, json.Unmarshal(resp.Payload, &result))
	require.Equal(t, []string{"gamma"}, result.Created)
	require.Empty(t, result.Skipped)
}

// @covers AC-TASKS-SAVED-PROMPT-TRANSFER-004.3
func TestPromptTransferImportRejectsInvalidDocuments(t *testing.T) {
	_, svc, dispatcher := newPromptTransferFixture(t)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{Synthetic: true})
	for _, doc := range []string{
		"not: [valid yaml",
		"version: 2\ntype: kandev_prompts\nprompts: []\n",
		"version: 1\ntype: other\nprompts: []\n",
		"version: 1\ntype: kandev_prompts\nprompts:\n  - name: dup\n    content: a\n  - name: dup\n    content: b\n",
		"version: 1\ntype: kandev_prompts\nprompts:\n  - name: \"\"\n    content: a\n",
	} {
		resp, err := dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPImportSharedPrompts, map[string]any{"document": doc}))
		require.NoError(t, err)
		assertWSError(t, resp, ws.ErrorCodeValidation)
	}
	_, err := svc.GetPromptByName(context.Background(), "dup")
	require.ErrorIs(t, err, promptservice.ErrPromptNotFound)
}

func TestPromptTransferImportRejectsTrailingYAMLDocuments(t *testing.T) {
	_, svc, dispatcher := newPromptTransferFixture(t)
	log := testLogger(t)
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(eventBus.Close)
	svc.SetEventBus(eventBus, log)
	events := 0
	_, err := eventBus.Subscribe("prompts.changed", func(context.Context, *bus.Event) error {
		events++
		return nil
	})
	require.NoError(t, err)
	first := "version: 1\ntype: kandev_prompts\nprompts:\n  - name: must-not-import\n    content: first\n"
	for name, trailing := range map[string]string{
		"valid second document":     "---\nversion: 1\ntype: kandev_prompts\nprompts: []\n",
		"malformed second document": "---\nnot: [valid\n",
	} {
		t.Run(name, func(t *testing.T) {
			ctx := authn.WithIdentity(context.Background(), authn.Identity{Synthetic: true})
			resp, err := dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPImportSharedPrompts,
				map[string]any{"document": first + trailing}))
			require.NoError(t, err)
			assertWSError(t, resp, ws.ErrorCodeValidation)
			_, err = svc.GetPromptByName(context.Background(), "must-not-import")
			require.ErrorIs(t, err, promptservice.ErrPromptNotFound)
			require.Zero(t, events)
		})
	}
}

// The MCP path enforces the product import limit itself; the HTTP body cap
// does not apply to it.
func TestPromptTransferImportRejectsOversizedDocument(t *testing.T) {
	_, svc, dispatcher := newPromptTransferFixture(t)
	doc := "version: 1\ntype: kandev_prompts\nprompts: []\n# " +
		strings.Repeat("a", promptservice.MaxImportDocumentBytes)
	resp, err := dispatcher.Dispatch(context.Background(),
		makeWSMessage(t, ws.ActionMCPImportSharedPrompts, map[string]any{"document": doc}))
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	prompts, err := svc.ListPrompts(context.Background())
	require.NoError(t, err)
	for _, prompt := range prompts {
		require.NotContains(t, prompt.Content, strings.Repeat("a", 64))
	}
}

func TestPromptTransferImportRequiresPermission(t *testing.T) {
	_, svc, dispatcher := newPromptTransferFixture(t)
	doc := "version: 1\ntype: kandev_prompts\nprompts:\n  - name: beta\n    content: New beta\n"
	for _, tc := range []struct {
		name     string
		identity authn.Identity
		allowed  bool
	}{
		{name: "member", identity: authn.Identity{UserID: "member", Role: authn.RoleMember}},
		{name: "admin", identity: authn.Identity{UserID: "admin", Role: authn.RoleAdmin}, allowed: true},
		{name: "synthetic", identity: authn.Identity{Synthetic: true}, allowed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := authn.WithIdentity(context.Background(), tc.identity)
			resp, err := dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPImportSharedPrompts, map[string]any{"document": doc}))
			require.NoError(t, err)
			if !tc.allowed {
				assertWSError(t, resp, ws.ErrorCodeForbidden)
				_, err = svc.GetPromptByName(context.Background(), "beta")
				require.ErrorIs(t, err, promptservice.ErrPromptNotFound)
				return
			}
			require.Equal(t, ws.MessageTypeResponse, resp.Type)
		})
	}
}

type stubPromptTransfer struct {
	exportErr error
	importErr error
}

func (s stubPromptTransfer) ExportPrompts(context.Context, []string) (*promptmodels.PromptExport, error) {
	return nil, s.exportErr
}

func (s stubPromptTransfer) ImportPrompts(context.Context, *promptmodels.PromptExport) (*promptservice.ImportResult, error) {
	return nil, s.importErr
}

// @covers AC-TASKS-SAVED-PROMPT-TRANSFER-004.3
func TestPromptTransferErrorMapping(t *testing.T) {
	h := &Handlers{logger: testLogger(t)}
	h.SetPromptTransfer(stubPromptTransfer{
		exportErr: errors.New("private SQL detail: SELECT * FROM custom_prompts"),
		importErr: errors.New("private SQL detail"),
	})
	dispatcher := ws.NewDispatcher()
	h.RegisterHandlers(dispatcher)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{Synthetic: true})
	resp, err := dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPExportSharedPrompts, map[string]any{}))
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeInternalError)
	require.NotContains(t, string(resp.Payload), "private SQL detail")
	resp, err = dispatcher.Dispatch(ctx, makeWSMessage(t, ws.ActionMCPImportSharedPrompts, map[string]any{"document": "version: 1\ntype: kandev_prompts\nprompts: []\n"}))
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeInternalError)
	require.NotContains(t, string(resp.Payload), "private SQL detail")
}

func TestPromptTransferSentinelErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{promptservice.ErrPromptNotFound, ws.ErrorCodeNotFound},
		{fmt.Errorf("%w: boom", promptservice.ErrInvalidPrompt), ws.ErrorCodeValidation},
		{promptservice.ErrPromptListLimit, ws.ErrorCodeValidation},
		{promptstore.ErrPromptWriteRejected, ws.ErrorCodeConflict},
	} {
		h := &Handlers{logger: testLogger(t)}
		h.SetPromptTransfer(stubPromptTransfer{exportErr: tc.err})
		dispatcher := ws.NewDispatcher()
		h.RegisterHandlers(dispatcher)
		resp, err := dispatcher.Dispatch(context.Background(), makeWSMessage(t, ws.ActionMCPExportSharedPrompts, map[string]any{}))
		require.NoError(t, err)
		assertWSError(t, resp, tc.code)
	}
}
