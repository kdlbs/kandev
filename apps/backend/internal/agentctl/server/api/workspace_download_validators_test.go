package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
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

func TestHandleFileDownloadReportsAMissingFileWithAReason(t *testing.T) {
	server, _ := newUploadTestServer(t)
	missing := requestDownload(server, http.MethodGet, "missing.txt", nil)
	require.Equal(t, http.StatusNotFound, missing.Code)
	require.Contains(t, missing.Body.String(), `"reason":"file_not_found"`)
}
