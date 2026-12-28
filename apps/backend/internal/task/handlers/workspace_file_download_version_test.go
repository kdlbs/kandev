package handlers

import (
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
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

func TestWorkspaceFileDownloadResumeValidatesWithIfRange(t *testing.T) {
	var forwarded atomic.Value
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, r *http.Request) {
		forwarded.Store(r.Header.Clone())
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusOK)
	})

	resp := fetchDownload(t, http.MethodGet, target+`?path=a.dump&version=%22v1%22`, "user-b",
		http.Header{"Range": {"bytes=4-"}})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	header := forwarded.Load().(http.Header)
	require.Empty(t, header.Get("If-Match"))
	require.Equal(t, `"v1"`, header.Get("If-Range"))
	require.Equal(t, "bytes=4-", header.Get("Range"))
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
		w.Header().Set(agentctltypes.WorkspaceDownloadReasonHeader, agentctltypes.WorkspaceDownloadReasonFileNotFound)
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":"file not found"}`)
	})

	resp := fetchDownload(t, http.MethodGet, target+"?path=a.dump", "user-b", nil)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"reason":"file_not_found"`)
}

func TestWorkspaceFileDownloadKeepsAMissingFileForACheck(t *testing.T) {
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(agentctltypes.WorkspaceDownloadReasonHeader, agentctltypes.WorkspaceDownloadReasonFileNotFound)
		w.WriteHeader(http.StatusNotFound)
	})

	// The version check is a HEAD request, so the missing-file reason must survive without a body.
	require.Equal(t, http.StatusNotFound,
		fetchDownload(t, http.MethodHead, target+"?path=a.dump", "user-b", nil).StatusCode)
}

func TestWorkspaceFileDownloadKeepsAJSONMissingFileOnAHelperWithoutTheReason(t *testing.T) {
	target, _ := startDownloadRoute(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
	})

	// Before the reason header, a helper answered a missing file with a JSON 404. The
	// check must report that as missing, not start a bounded read.
	require.Equal(t, http.StatusNotFound,
		fetchDownload(t, http.MethodHead, target+"?path=a.dump", "user-b", nil).StatusCode)
}
