package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func requestDownload(server *Server, method, path string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/workspace/file/download?path="+url.QueryEscape(path), nil)
	for key, values := range header {
		req.Header[key] = values
	}
	req.Header.Set("Authorization", "Bearer test-token")
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)
	return rec
}

func TestHandleFileDownloadServesRangesOfTheOriginalFile(t *testing.T) {
	server, dir := newUploadTestServer(t)
	path := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(path, []byte("<b>0123456789</b>"), 0o644))

	full := requestDownload(server, http.MethodGet, "page.html", nil)
	require.Equal(t, http.StatusOK, full.Code, full.Body.String())
	require.Equal(t, "<b>0123456789</b>", full.Body.String())
	require.Equal(t, "17", full.Header().Get("Content-Length"))
	require.Equal(t, "application/octet-stream", full.Header().Get("Content-Type"))
	etag := full.Header().Get("ETag")
	require.NotEmpty(t, etag)

	head := requestDownload(server, http.MethodHead, "page.html", nil)
	require.Equal(t, http.StatusOK, head.Code)
	require.Equal(t, "17", head.Header().Get("Content-Length"))
	require.Empty(t, head.Body.String())

	resume := http.Header{"Range": {"bytes=13-"}, "If-Range": {etag}}
	partial := requestDownload(server, http.MethodGet, "page.html", resume)
	require.Equal(t, http.StatusPartialContent, partial.Code)
	require.Equal(t, "</b>", partial.Body.String())

	// Same size, new modification time: the client must restart.
	require.NoError(t, os.WriteFile(path, []byte("<b>9876543210</b>"), 0o644))
	require.NoError(t, os.Chtimes(path, time.Now(), time.Now().Add(time.Millisecond)))
	restarted := requestDownload(server, http.MethodGet, "page.html", resume)
	require.Equal(t, http.StatusOK, restarted.Code)
	require.Equal(t, "<b>9876543210</b>", restarted.Body.String())
}

func TestHandleFileDownloadSendsTheWholeFileForSeveralRanges(t *testing.T) {
	server, dir := newUploadTestServer(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "data.bin"), []byte("0123456789"), 0o644))

	rec := requestDownload(server, http.MethodGet, "data.bin", http.Header{"Range": {"bytes=0-1,4-5"}})

	require.Equal(t, http.StatusOK, rec.Code, "a multipart body cannot keep its boundary through the proxy")
	require.Equal(t, "0123456789", rec.Body.String())
	require.Equal(t, "10", rec.Header().Get("Content-Length"))
}

func TestHandleFileDownloadRefusals(t *testing.T) {
	server, _ := newUploadTestServer(t)
	require.Equal(t, http.StatusBadRequest, requestDownload(server, http.MethodGet, "", nil).Code)
	require.Equal(t, http.StatusBadRequest, requestDownload(server, http.MethodGet, "../escape", nil).Code)
	missing := requestDownload(server, http.MethodGet, "missing.txt", nil)
	require.Equal(t, http.StatusNotFound, missing.Code)
	require.Contains(t, missing.Body.String(), "file not found")
}

func TestHandleFileContentKeepsTheEditorReadLimit(t *testing.T) {
	const limit = 10 * 1024 * 1024
	server, dir := newUploadTestServer(t)
	path := filepath.Join(dir, "data.txt")
	require.NoError(t, os.WriteFile(path, nil, 0o644))
	read := func(size int64) *httptest.ResponseRecorder {
		require.NoError(t, os.Truncate(path, size))
		req := httptest.NewRequest(http.MethodGet, "/api/v1/workspace/file/content?path=data.txt", nil)
		req.Header.Set("Authorization", "Bearer test-token")
		rec := httptest.NewRecorder()
		server.Router().ServeHTTP(rec, req)
		return rec
	}
	require.Equal(t, http.StatusOK, read(limit).Code)
	tooLarge := read(limit + 1)
	require.Equal(t, http.StatusRequestEntityTooLarge, tooLarge.Code)
	require.Contains(t, tooLarge.Body.String(), `"size":10485761`)
}

func TestHandleFileDownloadRestartsForADateValidator(t *testing.T) {
	server, dir := newUploadTestServer(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "data.bin"), []byte("0123456789"), 0o644))
	lastModified := requestDownload(server, http.MethodHead, "data.bin", nil).Header().Get("Last-Modified")

	rec := requestDownload(server, http.MethodGet, "data.bin",
		http.Header{"Range": {"bytes=5-"}, "If-Range": {lastModified}})

	require.Equal(t, http.StatusOK, rec.Code, "a one-second date cannot prove the file is unchanged")
	require.Equal(t, "0123456789", rec.Body.String())
}
