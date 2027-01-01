package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types"
)

func TestFilePreviewHTTPSelectionAndCompletion(t *testing.T) {
	server, manager, root := newWorkspacePreviewServer(t)
	t.Cleanup(func() { _ = manager.StopForTeardown(context.Background()) })
	if err := os.WriteFile(filepath.Join(root, "model.stl"), []byte("mesh"), 0600); err != nil {
		t.Fatal(err)
	}
	prepare := httptest.NewRecorder()
	server.Router().ServeHTTP(prepare, httptest.NewRequest(http.MethodPost, "/api/v1/workspace/file-preview/prepare", bytes.NewBufferString(`{"path":"model.stl"}`)))
	if prepare.Code != 200 {
		t.Fatalf("prepare status = %d: %s", prepare.Code, prepare.Body.String())
	}
	var meta types.FilePreviewMetadata
	if err := json.Unmarshal(prepare.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.External || meta.Token == "" || meta.SizeBytes != 4 {
		t.Fatalf("metadata = %+v", meta)
	}
	body, _ := json.Marshal(map[string]string{"token": meta.Token})
	read := httptest.NewRecorder()
	server.Router().ServeHTTP(read, httptest.NewRequest(http.MethodPost, "/api/v1/workspace/file-preview/read", bytes.NewReader(body)))
	result := read.Result()
	defer func() { _ = result.Body.Close() }()
	if read.Body.String() != "mesh" || result.Trailer.Get("X-Kandev-Preview-Result") != "complete" {
		t.Fatalf("read: %q trailer %v", read.Body.String(), result.Trailer)
	}
	if result.Header.Get("Cache-Control") != "no-store" || result.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing content protections")
	}
	replay := httptest.NewRecorder()
	server.Router().ServeHTTP(replay, httptest.NewRequest(http.MethodPost, "/api/v1/workspace/file-preview/read", bytes.NewReader(body)))
	if replay.Body.Len() != 0 || replay.Result().Trailer.Get("X-Kandev-Preview-Result") == "complete" {
		t.Fatal("token replay delivered bytes")
	}
}

func TestFilePreviewHTTPTooLarge(t *testing.T) {
	server, manager, root := newWorkspacePreviewServer(t)
	t.Cleanup(func() { _ = manager.StopForTeardown(context.Background()) })
	f, err := os.Create(filepath.Join(root, "large.stl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate((64 << 20) + 1); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	response := httptest.NewRecorder()
	server.Router().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/workspace/file-preview/prepare", bytes.NewBufferString(`{"path":"large.stl"}`)))
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

type failedPreviewWriter struct{ *httptest.ResponseRecorder }

func (w failedPreviewWriter) Write(_ []byte) (int, error) { return 0, errors.New("disconnected") }

func TestFilePreviewHTTPFailedMetadataWritesReleasePool(t *testing.T) {
	server, manager, root := newWorkspacePreviewServer(t)
	t.Cleanup(func() { _ = manager.StopForTeardown(context.Background()) })
	if err := os.WriteFile(filepath.Join(root, "model.stl"), []byte("mesh"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		writer := failedPreviewWriter{httptest.NewRecorder()}
		server.Router().ServeHTTP(writer, httptest.NewRequest(http.MethodPost, "/api/v1/workspace/file-preview/prepare", bytes.NewBufferString(`{"path":"model.stl"}`)))
	}
	response := httptest.NewRecorder()
	server.Router().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/workspace/file-preview/prepare", bytes.NewBufferString(`{"path":"model.stl"}`)))
	if response.Code != http.StatusOK {
		t.Fatalf("orphaned metadata filled the pool: %d %s", response.Code, response.Body.String())
	}
}

func TestFilePreviewHTTPRange(t *testing.T) {
	server, manager, root := newWorkspacePreviewServer(t)
	t.Cleanup(func() { _ = manager.StopForTeardown(context.Background()) })
	path := filepath.Join(root, "large.dat")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	for off, value := range map[int64]string{0: "abcd", (1 << 30) - 4: "wxyz"} {
		if _, err = f.WriteAt([]byte(value), off); err != nil {
			t.Fatal(err)
		}
	}
	_ = f.Close()
	call := func(op, body string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		server.Router().ServeHTTP(r, httptest.NewRequest(http.MethodPost, "/api/v1/workspace/file-preview/"+op, bytes.NewBufferString(body)))
		return r
	}
	r := call("prepare", `{"path":"large.dat","read_mode":"range"}`)
	var meta struct {
		Token string
		Mode  string `json:"read_mode"`
	}
	if json.Unmarshal(r.Body.Bytes(), &meta) != nil || meta.Mode != "range" || meta.Token == "" {
		t.Fatalf("range admission: %d %s", r.Code, r.Body)
	}
	prefix := `{"token":"` + meta.Token + `"`
	if call("read", prefix+"}").Body.Len() != 0 {
		t.Fatal("wrong mode")
	}
	for _, args := range []string{`"length":1`, `"offset":-1,"length":1`, `"offset":0,"length":262145`, `"offset":1073741824,"length":1`, `"offset":0.2,"length":2`, `"offset":9223372036854775808,"length":3`} {
		r = call("range", prefix+","+args+"}")
		if r.Result().Trailer.Get("X-Kandev-Preview-Result") == "complete" {
			t.Fatal(args)
		}
	}
	for offset, want := range map[string]string{"1073741822": "yz", "1": "bc"} {
		r = call("range", prefix+`,"offset":`+offset+`,"length":2}`)
		if r.Body.String() != want || r.Result().Trailer.Get("X-Kandev-Preview-Result") != "complete" {
			t.Fatalf("range %s: %s", offset, r.Body)
		}
	}
	if err := os.Truncate(path, 10); err != nil {
		t.Fatal(err)
	}
	if call("range", prefix+`,"offset":0,"length":1}`).Body.Len() != 0 {
		t.Fatal("changed file delivered")
	}
}
