package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type richOutputFileCheck struct {
	exists bool
	known  bool
}

type fakeRichOutputFilePublisher struct {
	enabled bool
	repos   []string
	files   map[string]richOutputFileCheck
	checks  []string
	cards   []*streams.RichOutput
}

func (*fakeRichOutputFilePublisher) PublishPostedMessage(context.Context, string) (string, error) {
	return "", nil
}
func (*fakeRichOutputFilePublisher) SettlePostedMessages(context.Context) {}
func (*fakeRichOutputFilePublisher) PostedMessagesAvailable() bool        { return true }
func (p *fakeRichOutputFilePublisher) RichOutputEnabled() bool            { return p.enabled }
func (*fakeRichOutputFilePublisher) RichOutputBinding() (uint64, string, error) {
	return 1, "submission", nil
}
func (p *fakeRichOutputFilePublisher) PublishRichOutput(
	_ context.Context, _ uint64, _ string, card *streams.RichOutput,
) (string, error) {
	p.cards = append(p.cards, card)
	return "published-id", nil
}
func (p *fakeRichOutputFilePublisher) RichOutputFileStatus(repo, filePath string) (bool, bool) {
	p.checks = append(p.checks, repo+"\x00"+filePath)
	status := p.files[repo+"\x00"+filePath]
	return status.exists, status.known
}
func (p *fakeRichOutputFilePublisher) RepoSubpaths() []string {
	return p.repos
}

func richOutputFileTestArgs(files ...map[string]string) map[string]interface{} {
	children := make([]interface{}, 0, len(files))
	elements := map[string]interface{}{
		"report": map[string]interface{}{
			"type":     "Stack",
			"props":    map[string]interface{}{"direction": "vertical"},
			"children": children,
		},
	}
	for _, file := range files {
		id := file["id"]
		children = append(children, id)
		props := map[string]interface{}{"path": file["path"]}
		if repo := file["repo"]; repo != "" {
			props["repo"] = repo
		}
		elements[id] = map[string]interface{}{
			"type": "FilePreview", "props": props, "children": []interface{}{},
		}
	}
	elements["report"].(map[string]interface{})["children"] = children
	return map[string]interface{}{
		"version": 2, "catalog_version": 1, "title": "Files",
		"spec": map[string]interface{}{"root": "report", "elements": elements},
	}
}

func resultTexts(result *mcp.CallToolResult) []string {
	texts := make([]string, 0, len(result.Content))
	for _, item := range result.Content {
		if text, ok := item.(mcp.TextContent); ok {
			texts = append(texts, text.Text)
		}
	}
	return texts
}

func newRichOutputFileServer(t *testing.T, publisher *fakeRichOutputFilePublisher, backend BackendClient) *Server {
	t.Helper()
	s := New(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, ModeTask)
	s.postedMessagePublisher = publisher
	return s
}

func storedRichOutputResult(t *testing.T, card *streams.RichOutput) *mcp.CallToolResult {
	t.Helper()
	result, ok := card.Result.(*mcp.CallToolResult)
	require.True(t, ok, "stored result should be a CallToolResult")
	return result
}

func TestRichOutputFilesWarnSeveralRepositoriesAndKeepStoredCardClean(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{
		enabled: true,
		repos:   []string{"other-repo", "kdlbs-kandev"},
		files: map[string]richOutputFileCheck{
			"\x00reports/build.json": {exists: false, known: true},
		},
	}
	backend := &richOutputTestBackend{testBackend: &testBackend{
		response: map[string]interface{}{"published": true},
	}}
	s := newRichOutputFileServer(t, publisher, backend)
	args := validRichOutputArgs()
	delete(richOutputTestProps(args, "file"), "repo")

	result := callTool(t, s, richOutputToolName, args)

	require.False(t, result.IsError)
	require.Len(t, result.Content, 2)
	texts := resultTexts(result)
	assert.Equal(t, "Rich output accepted.", texts[0])
	warning := `Warning: file not found for element file. This workspace has several repositories: kdlbs-kandev, other-repo. Set "repo" and send the preview again.`
	assert.Equal(t, warning, texts[1])
	assert.NotContains(t, warning, "/")
	require.Len(t, publisher.cards, 1)
	stored := storedRichOutputResult(t, publisher.cards[0])
	storedTexts := resultTexts(stored)
	require.Equal(t, []string{"Rich output accepted."}, storedTexts)
}

func TestRichOutputFilesWarnSingleRepositoryWithoutNames(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{
		enabled: false,
		files: map[string]richOutputFileCheck{
			"\x00reports/missing.json": {exists: false, known: true},
		},
	}
	s := newRichOutputFileServer(t, publisher, &testBackend{})

	result := callTool(t, s, richOutputToolName, richOutputFileTestArgs(
		map[string]string{"id": "reportFile", "path": "reports/missing.json"},
	))

	require.False(t, result.IsError)
	require.Equal(t, []string{
		"Rich output accepted.",
		"Warning: file not found for element reportFile. Check the path and send the preview again.",
	}, resultTexts(result))
}

func TestRichOutputFilesAskToOmitRepoWithoutNamedRepositories(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{
		files: map[string]richOutputFileCheck{
			"kandev\x00reports/build.json": {exists: false, known: true},
		},
	}
	s := newRichOutputFileServer(t, publisher, &testBackend{})

	result := callTool(t, s, richOutputToolName, richOutputFileTestArgs(
		map[string]string{"id": "report1", "path": "reports/build.json", "repo": "kandev"},
	))

	require.False(t, result.IsError)
	require.Equal(t, []string{
		"Rich output accepted.",
		`Warning: file not found for element report1. This workspace has no named repositories. Omit "repo", check the path, and send the preview again.`,
	}, resultTexts(result))
}

func TestRichOutputFilesWarnNamesTheOnlyRepository(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{
		repos: []string{"kandev"},
		files: map[string]richOutputFileCheck{
			"\x00reports/build.json": {exists: false, known: true},
		},
	}
	s := newRichOutputFileServer(t, publisher, &testBackend{})

	result := callTool(t, s, richOutputToolName, richOutputFileTestArgs(
		map[string]string{"id": "report1", "path": "reports/build.json"},
	))

	require.False(t, result.IsError)
	require.Equal(t, []string{
		"Rich output accepted.",
		`Warning: file not found for element report1. This workspace has one repository: kandev. Set "repo" and send the preview again.`,
	}, resultTexts(result))
}

func TestRichOutputFilesWarnOnlyForMissingFilesInTreeOrder(t *testing.T) {
	files := map[string]richOutputFileCheck{
		"alpha\x00missing-a.json": {exists: false, known: true},
		"alpha\x00present.json":   {exists: true, known: true},
		"alpha\x00unknown.json":   {exists: false, known: false},
		"beta\x00missing-b.json":  {exists: false, known: true},
	}
	publisher := &fakeRichOutputFilePublisher{
		enabled: false,
		repos:   []string{"alpha", "beta"},
		files:   files,
	}
	s := newRichOutputFileServer(t, publisher, &testBackend{})

	result := callTool(t, s, richOutputToolName, richOutputFileTestArgs(
		map[string]string{"id": "first", "path": "missing-a.json", "repo": "alpha"},
		map[string]string{"id": "valid", "path": "present.json", "repo": "alpha"},
		map[string]string{"id": "unknown", "path": "unknown.json", "repo": "alpha"},
		map[string]string{"id": "second", "path": "missing-b.json", "repo": "beta"},
	))

	require.False(t, result.IsError)
	require.Equal(t, []string{
		"Rich output accepted.",
		`Warning: file not found for elements first, second. This workspace has several repositories: alpha, beta. Set "repo" and send the preview again.`,
	}, resultTexts(result))
	assert.Equal(t, []string{
		"alpha\x00missing-a.json",
		"alpha\x00present.json",
		"alpha\x00unknown.json",
		"beta\x00missing-b.json",
	}, publisher.checks)
}

func TestRichOutputFilesOmitWarningWhenBackendCannotCheck(t *testing.T) {
	publisher := &testRichPublisher{}
	backend := &richOutputTestBackend{testBackend: &testBackend{
		response: map[string]interface{}{"published": true},
	}}
	s := newRichOutputFileServer(t, &fakeRichOutputFilePublisher{}, backend)
	s.postedMessagePublisher = publisher

	result := callTool(t, s, richOutputToolName, validRichOutputArgs())

	require.False(t, result.IsError)
	assert.Equal(t, []string{"Rich output accepted."}, resultTexts(result))
	require.NotNil(t, publisher.card)
}

func TestRichOutputFilesPublicationKeepsCSVSnapshotAndAddsWarning(t *testing.T) {
	csv := "recorded_at,p50_ms,p95_ms\n2026-08-13T10:00:00Z,18.2,29.4\n2026-08-14T10:00:00Z,16.4,\n"
	publisher := &fakeRichOutputFilePublisher{
		enabled: true,
		repos:   []string{"api", "kandev"},
		files: map[string]richOutputFileCheck{
			"\x00reports/missing.json": {exists: false, known: true},
		},
	}
	backend := &richOutputTestBackend{testBackend: &testBackend{
		response: map[string]interface{}{
			"path": "reports/latency.csv", "content": csv, "size": len(csv),
			"is_binary": false, "published": true,
		},
	}}
	s := newRichOutputFileServer(t, publisher, backend)
	args := csvRichOutputArgs()
	fileProps := richOutputTestProps(args, "file")
	delete(fileProps, "repo")
	fileProps["path"] = "reports/missing.json"

	result := callTool(t, s, richOutputToolName, args)

	require.False(t, result.IsError, "%v", resultTexts(result))
	require.Len(t, result.Content, 2)
	texts := resultTexts(result)
	var snapshot map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(texts[0]), &snapshot))
	assert.Contains(t, snapshot, "resolved_charts")
	assert.True(t, strings.HasPrefix(texts[1], "Warning: file not found for element file."))
	require.NotNil(t, result.StructuredContent)
	require.Len(t, publisher.cards, 1)
	stored := storedRichOutputResult(t, publisher.cards[0])
	require.Len(t, stored.Content, 1)
	assert.NotContains(t, resultTexts(stored)[0], "Warning:")
	assert.NotNil(t, stored.StructuredContent)
}

func TestRichOutputFilesLegacyOmitsWarningWithCSVSnapshot(t *testing.T) {
	csv := "recorded_at,p50_ms,p95_ms\n2026-08-13T10:00:00Z,18.2,29.4\n2026-08-14T10:00:00Z,16.4,\n"
	publisher := &fakeRichOutputFilePublisher{
		enabled: false,
		files: map[string]richOutputFileCheck{
			"\x00reports/missing.json": {exists: false, known: true},
		},
	}
	backend := &testBackend{response: map[string]interface{}{
		"path": "reports/latency.csv", "content": csv, "size": len(csv), "is_binary": false,
	}}
	s := newRichOutputFileServer(t, publisher, backend)
	args := csvRichOutputArgs()
	fileProps := richOutputTestProps(args, "file")
	delete(fileProps, "repo")
	fileProps["path"] = "reports/missing.json"

	result := callTool(t, s, richOutputToolName, args)

	require.False(t, result.IsError, "%v", resultTexts(result))
	require.Len(t, result.Content, 1)
	var snapshot map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(resultTexts(result)[0]), &snapshot))
	assert.Contains(t, snapshot, "resolved_charts")
	assert.NotContains(t, resultTexts(result)[0], "Warning:")
}
