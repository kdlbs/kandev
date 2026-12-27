package lifecycle

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	sprites "github.com/superfly/sprites-go"
)

func TestSpriteReadScriptTreatsMissingNestedParentsAsNotExist(t *testing.T) {
	for _, target := range []string{".pi/agent/auth.json", ".local/share/opencode/auth.json"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, filepath.FromSlash(target))
			if code := runSpriteReadScript(t, root, path); code != 34 {
				t.Fatalf("read exit code = %d, want missing-file code 34", code)
			}

			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if code := runSpriteReadScript(t, root, path); code != 34 {
				t.Fatalf("read exit code with existing parents = %d, want missing-file code 34", code)
			}
			if err := os.WriteFile(path, []byte("credential"), 0o600); err != nil {
				t.Fatal(err)
			}
			if code := runSpriteReadScript(t, root, path); code != 0 {
				t.Fatalf("read exit code for existing file = %d, want 0", code)
			}
		})
	}
}

func TestSpriteReadScriptStillRejectsSymlinkAndNonDirectoryParents(t *testing.T) {
	t.Run("symlinked parent", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}
		if code := runSpriteReadScript(t, root, filepath.Join(root, "link", "auth.json")); code != 32 {
			t.Fatalf("read exit code through symlink = %d, want 32", code)
		}
	})

	t.Run("non-directory parent", func(t *testing.T) {
		root := t.TempDir()
		parent := filepath.Join(root, "file")
		if err := os.WriteFile(parent, []byte("not a directory"), 0o600); err != nil {
			t.Fatal(err)
		}
		if code := runSpriteReadScript(t, root, filepath.Join(parent, "auth.json")); code != 33 {
			t.Fatalf("read exit code through non-directory = %d, want 33", code)
		}
	})
}

func runSpriteReadScript(t *testing.T, root, target string) int {
	t.Helper()
	command := exec.Command("sh", "-c", spriteReadScript(), "sh", root, target)
	if output, err := command.CombinedOutput(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		t.Fatalf("run read script: %v: %s", err, output)
	}
	return 0
}

func TestSpriteFileUploaderReadFileNormalizesMissingTarget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/sprites/test/fs/read" {
			http.NotFound(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL), sprites.WithDisableControl())
	uploader := &spriteFileUploader{sprite: client.Sprite("test")}
	_, err := uploader.ReadFile(context.Background(), "/home/opencode/auth.json")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadFile error = %v, want fs.ErrNotExist", err)
	}
}

func TestIsSpritesNotFoundRecognizesSDKNotFoundErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "api status", err: &sprites.APIError{StatusCode: http.StatusNotFound}},
		{name: "http message", err: errors.New("request failed: HTTP 404")},
		{name: "not found message", err: errors.New("file not found")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !isSpritesNotFound(tt.err) {
				t.Fatalf("isSpritesNotFound(%v) = false", tt.err)
			}
		})
	}
}

func TestSpriteFileUploaderReadFileHonorsCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL), sprites.WithDisableControl())
	uploader := &spriteFileUploader{sprite: client.Sprite("test")}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := uploader.ReadFile(ctx, "/home/opencode/auth.json")
		result <- err
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("sprite read did not start")
	}
	cancel()

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ReadFile error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled sprite read did not return promptly")
	}
}
