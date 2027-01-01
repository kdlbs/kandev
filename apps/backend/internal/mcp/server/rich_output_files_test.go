package mcp

import (
	"context"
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
	enabled   bool
	repos     []string
	files     map[string]richOutputFileCheck
	artifacts bool
	checks    []string
	cards     []*streams.RichOutput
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
func (p *fakeRichOutputFilePublisher) TaskArtifactsAvailable() bool { return p.artifacts }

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

func TestRichOutputFilesRejectsKnownMissingFilesBeforePublication(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{
		enabled: true,
		repos:   []string{"other-repo", "kdlbs-kandev"},
		files: map[string]richOutputFileCheck{
			"kandev\x00reports/build.json": {exists: false, known: true},
		},
	}
	backend := &richOutputTestBackend{testBackend: &testBackend{response: map[string]interface{}{"published": true}}}
	s := newRichOutputFileServer(t, publisher, backend)
	args := validRichOutputArgs()

	result := callTool(t, s, richOutputToolName, args)

	require.True(t, result.IsError)
	assert.Equal(t, []string{`File not found for element file. Nothing was published. Paths start in the session working directory. This workspace has several repositories: kdlbs-kandev, other-repo. Set "repo" and send the preview again.`}, resultTexts(result))
	assert.Empty(t, publisher.cards)
	assert.Empty(t, backend.lastAction, "missing file rejection must precede CSV reads and publication checks")
}

func TestRichOutputFilesRejectsKnownMissingFileBeforeCSVRead(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{
		files: map[string]richOutputFileCheck{
			"kandev\x00reports/build.json": {exists: false, known: true},
		},
	}
	backend := &richOutputTestBackend{testBackend: &testBackend{}}
	s := newRichOutputFileServer(t, publisher, backend)

	result := callTool(t, s, richOutputToolName, csvRichOutputArgs())

	require.True(t, result.IsError)
	assert.Empty(t, backend.lastAction, "missing file rejection must precede CSV resolution")
	assert.Empty(t, publisher.cards)
}

func TestRichOutputFilesRejectsAllKnownMissingFilesInTreeOrder(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{files: map[string]richOutputFileCheck{
		"alpha\x00missing-a.json": {exists: false, known: true},
		"alpha\x00present.json":   {exists: true, known: true},
		"alpha\x00unknown.json":   {exists: false, known: false},
		"beta\x00missing-b.json":  {exists: false, known: true},
	}}
	s := newRichOutputFileServer(t, publisher, &testBackend{})
	args := richOutputFileTestArgs(
		map[string]string{"id": "first", "path": "missing-a.json", "repo": "alpha"},
		map[string]string{"id": "valid", "path": "present.json", "repo": "alpha"},
		map[string]string{"id": "unknown", "path": "unknown.json", "repo": "alpha"},
		map[string]string{"id": "second", "path": "missing-b.json", "repo": "beta"},
	)

	result := callTool(t, s, richOutputToolName, args)

	require.True(t, result.IsError)
	assert.Contains(t, resultTexts(result)[0], "elements first, second")
	assert.Empty(t, publisher.cards)
	assert.Equal(t, []string{"alpha\x00missing-a.json", "alpha\x00present.json", "alpha\x00unknown.json", "beta\x00missing-b.json"}, publisher.checks)
}

func TestRichOutputFilesDoesNotRejectUndeterminedOrExistingFiles(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{files: map[string]richOutputFileCheck{
		"\x00reports/present.json": {exists: true, known: true},
		"\x00reports/unknown.json": {exists: false, known: false},
	}}
	s := newRichOutputFileServer(t, publisher, &testBackend{})
	for _, path := range []string{"reports/present.json", "reports/unknown.json"} {
		result := callTool(t, s, richOutputToolName, richOutputFileTestArgs(map[string]string{"id": "file", "path": path}))
		require.False(t, result.IsError)
	}
	require.Len(t, publisher.checks, 2)
}

func TestRichOutputMissingFileErrorNamesAvailableTaskArtifacts(t *testing.T) {
	publisher := &fakeRichOutputFilePublisher{
		artifacts: true,
		files:     map[string]richOutputFileCheck{"\x00missing.png": {exists: false, known: true}},
	}
	s := newRichOutputFileServer(t, publisher, &testBackend{})
	result := callTool(t, s, richOutputToolName, richOutputFileTestArgs(map[string]string{"id": "image", "path": "missing.png"}))
	require.True(t, result.IsError)
	assert.Contains(t, resultTexts(result)[0], "Nothing was published. Paths start in the session working directory. Use .kandev-artifacts/ for task artifacts.")
}

func TestRichOutputMissingFileErrorExplainsRepo(t *testing.T) {
	for _, tc := range []struct {
		name, repo, want string
		repos            []string
	}{
		{name: "no named repositories", want: "Check the path and send the preview again."},
		{name: "repo set without named repositories", repo: "kandev", want: `This workspace has no named repositories. Omit "repo", check the path, and send the preview again.`},
		{name: "one repository", repos: []string{"kandev"}, want: `This workspace has one repository: kandev. Set "repo" and send the preview again.`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			publisher := &fakeRichOutputFilePublisher{
				enabled: true,
				repos:   tc.repos,
				files:   map[string]richOutputFileCheck{tc.repo + "\x00missing.png": {known: true}},
			}
			file := map[string]string{"id": "image", "path": "missing.png"}
			if tc.repo != "" {
				file["repo"] = tc.repo
			}
			result := callTool(t, newRichOutputFileServer(t, publisher, &testBackend{}), richOutputToolName, richOutputFileTestArgs(file))
			require.True(t, result.IsError)
			assert.Equal(t, []string{"File not found for element image. Nothing was published. Paths start in the session working directory. " + tc.want}, resultTexts(result))
			assert.Empty(t, publisher.cards)
		})
	}
}
