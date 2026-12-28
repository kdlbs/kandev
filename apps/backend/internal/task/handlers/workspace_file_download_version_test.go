package handlers

import (
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWorkspaceFileDownloadForwardsVersionAsIfMatch(t *testing.T) {
	var ifMatch atomic.Value
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, r *http.Request) {
		ifMatch.Store(r.Header.Get("If-Match"))
		w.WriteHeader(http.StatusPreconditionFailed)
	})

	resp := fetchDownload(t, http.MethodGet, target+`?path=a.dump&version=%22v1%22`, "user-b", nil)
	require.Equal(t, http.StatusPreconditionFailed, resp.StatusCode)
	require.Equal(t, `"v1"`, ifMatch.Load())
}

func TestWorkspaceFileDownloadReportsAnUnsupportedHelper(t *testing.T) {
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})

	// HEAD carries no body, so the status alone tells the web app to read the file another way.
	require.Equal(t, http.StatusNotImplemented, fetchDownload(t, http.MethodHead, target+"?path=a.dump", "user-b", nil).StatusCode)

	resp := fetchDownload(t, http.MethodGet, target+"?path=a.dump", "user-b", nil)
	require.Equal(t, http.StatusNotImplemented, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"reason":"download_unsupported"`)
}

func TestWorkspaceFileDownloadKeepsAMissingFileOnAStreamingHelper(t *testing.T) {
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":"file not found","reason":"file_not_found"}`)
	})

	resp := fetchDownload(t, http.MethodGet, target+"?path=a.dump", "user-b", nil)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"reason":"file_not_found"`)
}
