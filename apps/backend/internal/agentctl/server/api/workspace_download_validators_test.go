package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

func TestHandleFileDownloadHonorsIfMatchForAChangedFile(t *testing.T) {
	server, dir := newUploadTestServer(t)
	path := filepath.Join(dir, "dump.sql")
	require.NoError(t, os.WriteFile(path, []byte("version one"), 0o644))
	etag := requestDownload(server, http.MethodGet, "dump.sql", nil).Header().Get("ETag")
	require.NotEmpty(t, etag)

	matched := requestDownload(server, http.MethodGet, "dump.sql", http.Header{"If-Match": {etag}})
	require.Equal(t, http.StatusOK, matched.Code)

	require.NoError(t, os.WriteFile(path, []byte("version two, longer"), 0o644))
	changed := requestDownload(server, http.MethodGet, "dump.sql", http.Header{"If-Match": {etag}})
	require.Equal(t, http.StatusPreconditionFailed, changed.Code)
	require.Empty(t, changed.Body.String())
}

func TestHandleFileDownloadRestartsAResumeForAChangedFile(t *testing.T) {
	server, dir := newUploadTestServer(t)
	path := filepath.Join(dir, "dump.sql")
	require.NoError(t, os.WriteFile(path, []byte("version one"), 0o644))
	etag := requestDownload(server, http.MethodGet, "dump.sql", nil).Header().Get("ETag")
	require.NoError(t, os.WriteFile(path, []byte("version two, longer"), 0o644))

	resumed := requestDownload(server, http.MethodGet, "dump.sql", http.Header{
		"Range":    {"bytes=4-"},
		"If-Range": {etag},
	})
	require.Equal(t, http.StatusOK, resumed.Code)
	require.Equal(t, "version two, longer", resumed.Body.String())
}

func TestHandleFileDownloadReportsAMissingFileWithAReason(t *testing.T) {
	server, _ := newUploadTestServer(t)
	missing := requestDownload(server, http.MethodGet, "missing.txt", nil)
	require.Equal(t, http.StatusNotFound, missing.Code)
	require.Equal(t, agentctltypes.WorkspaceDownloadReasonFileNotFound,
		missing.Header().Get(agentctltypes.WorkspaceDownloadReasonHeader))

	// HEAD has no body, so the reason must be in the header.
	head := requestDownload(server, http.MethodHead, "missing.txt", nil)
	require.Equal(t, http.StatusNotFound, head.Code)
	require.Equal(t, agentctltypes.WorkspaceDownloadReasonFileNotFound,
		head.Header().Get(agentctltypes.WorkspaceDownloadReasonHeader))
}
