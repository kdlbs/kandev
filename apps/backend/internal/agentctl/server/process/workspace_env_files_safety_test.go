package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	"github.com/kandev/kandev/internal/agentctl/types"
)

func TestEnvFileUnderLinkedDirectoryIsSharedAndEditable(t *testing.T) {
	f := newEnvFileFixture(t)
	mustSymlink(t, f.outside, filepath.Join(f.repo, "linked"))
	file := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))["linked/.env"]
	want := canonicalPath(filepath.Join(f.outside, ".env"))
	if file.Kind != types.EnvFileKindShared || file.LinkTarget != want {
		t.Fatalf("linked/.env = kind %q target %q, want shared %q", file.Kind, file.LinkTarget, want)
	}
	_, err := editEnvFile(context.Background(), f.trackers, types.EnvFileEditRequest{
		Path: "linked/.env", ExpectedSHA256: file.SHA256,
		ExpectedKind: types.EnvFileKindShared, ExpectedLinkTarget: file.LinkTarget,
		Ops: []envfile.Op{{Op: envfile.OpSet, Key: "X", Value: "1"}},
	})
	if err != nil {
		t.Fatalf("edit through linked directory: %v", err)
	}
	if got := readEnvTestFile(t, filepath.Join(f.outside, ".env")); got != "SECRET=hidden\nX=1\n" {
		t.Fatalf("linked target = %q", got)
	}
}

func TestEnvFileDiscoveryStopsAtSymlinkCycles(t *testing.T) {
	f := newEnvFileFixture(t)
	mustSymlink(t, f.repo, filepath.Join(f.repo, "apps", "loop"))
	files := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))
	for path := range files {
		if strings.Contains(path, "loop") {
			t.Fatalf("cycle revisited the worktree as %s", path)
		}
	}
	if _, ok := files["apps/web/.env.local"]; !ok {
		t.Fatalf("missing apps/web/.env.local in %v", envFileKeys(files))
	}
}

func TestConcurrentEnvFileEditsAgainstOneHashConflict(t *testing.T) {
	f := newEnvFileFixture(t)
	file := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))[".env"]
	const writers = 8
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = editEnvFile(context.Background(), f.trackers, types.EnvFileEditRequest{
				Path: ".env", ExpectedSHA256: file.SHA256, ExpectedKind: types.EnvFileKindWorktree,
				Ops: []envfile.Op{{Op: envfile.OpSet, Key: "WRITER", Value: strings.Repeat("x", i+1)}},
			})
		}()
	}
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, ErrEnvFileConflict):
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("%d edits succeeded against one hash, want 1", succeeded)
	}
}

func TestEnvFileEditRejectsOversizedResult(t *testing.T) {
	f := newEnvFileFixture(t)
	file := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))[".env"]
	_, err := editEnvFile(context.Background(), f.trackers, types.EnvFileEditRequest{
		Path: ".env", ExpectedSHA256: file.SHA256, ExpectedKind: types.EnvFileKindWorktree,
		Ops: []envfile.Op{{Op: envfile.OpSet, Key: "BIG", Value: strings.Repeat("x", int(defaultEnvFileLimits.maxBytes))}},
	})
	if !errors.Is(err, envfile.ErrInvalidValue) {
		t.Fatalf("err = %v, want ErrInvalidValue", err)
	}
	if got := readEnvTestFile(t, filepath.Join(f.repo, ".env")); got != "# local\nAPI_URL=http://local\n" {
		t.Fatalf("file changed: %q", got)
	}
	if entries, _ := os.ReadDir(f.repo); len(entries) == 0 {
		t.Fatal("repository unexpectedly empty")
	}
}

// An edit is bound to the file that was listed. A link retargeted to another
// in-repository file with identical content conflicts instead of writing it.
func TestEnvFileEditConflictsWhenLinkRetargetsInsideRepository(t *testing.T) {
	f := newEnvFileFixture(t)
	if err := os.MkdirAll(filepath.Join(f.repo, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.repo, "templates/first.txt", "")
	writeFile(t, f.repo, "templates/second.txt", "")
	link := filepath.Join(f.repo, "svc", ".env")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, filepath.Join(f.repo, "templates", "first.txt"), link)
	file := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))["svc/.env"]
	if file.Kind != types.EnvFileKindWorktree || file.TargetID == "" {
		t.Fatalf("svc/.env = %+v, want a worktree file with a target ID", file)
	}

	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, filepath.Join(f.repo, "templates", "second.txt"), link)
	_, err := editEnvFile(context.Background(), f.trackers, types.EnvFileEditRequest{
		Path: "svc/.env", ExpectedSHA256: file.SHA256, ExpectedKind: file.Kind, ExpectedTargetID: file.TargetID,
		Ops: []envfile.Op{{Op: envfile.OpSet, Key: "TOKEN", Value: "x"}},
	})
	if !errors.Is(err, ErrEnvFileConflict) {
		t.Fatalf("edit after retarget err = %v, want ErrEnvFileConflict", err)
	}
	for _, name := range []string{"first.txt", "second.txt"} {
		if got := readEnvTestFile(t, filepath.Join(f.repo, "templates", name)); got != "" {
			t.Fatalf("templates/%s = %q, want unchanged", name, got)
		}
	}
}
