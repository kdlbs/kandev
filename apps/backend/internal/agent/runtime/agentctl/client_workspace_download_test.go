package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

func downloadRequest() agentctltypes.WorkspaceDownloadRequest {
	return agentctltypes.WorkspaceDownloadRequest{Method: http.MethodGet, Path: "a b.dump", Repo: "repo"}
}

func TestOpenWorkspaceFileDownloadOutlivesClientTimeouts(t *testing.T) {
	const wait = 60 * time.Millisecond
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspace/file/download" || r.URL.Query().Get("path") != "a b.dump" ||
			r.URL.Query().Get("repo") != "repo" || r.Header.Get("Accept-Encoding") != "identity" ||
			r.Header.Get("Range") != "bytes=0-" || r.Header.Get("Cookie") != "" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		w.Header().Set("Content-Length", "6")
		for _, chunk := range []string{"ab", "cd", "ef"} {
			_, _ = io.WriteString(w, chunk)
			w.(http.Flusher).Flush()
			time.Sleep(wait)
		}
	}))
	t.Cleanup(server.Close)
	client := newDownloadTestClient(server)
	client.longRunningHTTPClient.Timeout = wait

	request := downloadRequest()
	request.Header = http.Header{"Range": {"bytes=0-"}, "Cookie": {"session=secret"}}
	download, err := client.openWorkspaceFileDownload(t.Context(), request, wait)
	require.NoError(t, err)
	content, err := io.ReadAll(download.Body)
	require.NoError(t, err)
	require.NoError(t, download.Body.Close())
	require.Equal(t, "abcdef", string(content))
}

func TestOpenWorkspaceFileDownloadBoundsOpening(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	started := time.Now()
	_, err := newDownloadTestClient(server).openWorkspaceFileDownload(t.Context(), downloadRequest(), 30*time.Millisecond)
	require.ErrorContains(t, err, "open workspace download")
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestOpenWorkspaceFileDownloadReportsIncompleteAndRefusedTransfers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") == "gone" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"file not found"}`)
			return
		}
		w.Header().Set("Content-Length", "10")
		_, _ = io.WriteString(w, "short")
	}))
	t.Cleanup(server.Close)
	client := newDownloadTestClient(server)

	download, err := client.OpenWorkspaceFileDownload(t.Context(), downloadRequest())
	require.NoError(t, err)
	_, err = io.ReadAll(download.Body)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NoError(t, download.Body.Close())

	request := downloadRequest()
	request.Path = "gone"
	_, err = client.OpenWorkspaceFileDownload(t.Context(), request)
	var refused *agentctltypes.WorkspaceDownloadError
	require.True(t, errors.As(err, &refused), "%v", err)
	require.Equal(t, http.StatusNotFound, refused.StatusCode)
	require.Equal(t, "file not found", refused.Message)
}

func newDownloadTestClient(server *httptest.Server) *Client {
	client := newHTTPOnlyClient(server.URL)
	client.longRunningHTTPClient = &http.Client{}
	return client
}

func TestOpenWorkspaceFileDownloadBoundsAStalledRefusalBody(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "64")
		w.WriteHeader(http.StatusNotFound)
		w.(http.Flusher).Flush()
		<-release
	}))
	defer server.Close()
	defer close(release)

	done := make(chan error, 1)
	go func() {
		_, err := newDownloadTestClient(server).openWorkspaceFileDownload(
			context.Background(), downloadRequest(), 50*time.Millisecond)
		done <- err
	}()

	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("open did not return while the refusal body was stalled")
	}
}

func TestOpenWorkspaceFileDownloadReadsTheRefusalReasonFromAHeader(t *testing.T) {
	// A HEAD check gets no body, so the reason must come from the header.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(agentctltypes.WorkspaceDownloadReasonHeader, agentctltypes.WorkspaceDownloadReasonFileNotFound)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	client := newDownloadTestClient(server)

	request := downloadRequest()
	request.Method = http.MethodHead
	_, err := client.OpenWorkspaceFileDownload(t.Context(), request)
	var refused *agentctltypes.WorkspaceDownloadError
	require.True(t, errors.As(err, &refused), "%v", err)
	require.Equal(t, agentctltypes.WorkspaceDownloadReasonFileNotFound, refused.Reason)
}

func TestOpenWorkspaceFileDownloadKeepsAJSONMissingFileFromAHelperWithoutTheReason(t *testing.T) {
	// The helper before the reason header answered a missing file with a JSON 404.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	client := newDownloadTestClient(server)

	request := downloadRequest()
	request.Method = http.MethodHead
	_, err := client.OpenWorkspaceFileDownload(t.Context(), request)
	var refused *agentctltypes.WorkspaceDownloadError
	require.True(t, errors.As(err, &refused), "%v", err)
	require.Equal(t, agentctltypes.WorkspaceDownloadReasonFileNotFound, refused.Reason)
}

func TestOpenWorkspaceFileDownloadTreatsAPlainTextNotFoundAsAMissingRoute(t *testing.T) {
	// Gin answers a route the helper lacks with a plain-text 404.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "404 page not found")
	}))
	t.Cleanup(server.Close)
	client := newDownloadTestClient(server)

	_, err := client.OpenWorkspaceFileDownload(t.Context(), downloadRequest())
	var refused *agentctltypes.WorkspaceDownloadError
	require.True(t, errors.As(err, &refused), "%v", err)
	require.Empty(t, refused.Reason)
}
