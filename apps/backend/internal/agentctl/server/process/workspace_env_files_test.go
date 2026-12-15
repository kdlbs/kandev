package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	"github.com/kandev/kandev/internal/agentctl/types"
)

type envFileFixture struct {
	repo     string
	source   string
	outside  string
	trackers []*WorkspaceTracker
}

func newEnvFileFixture(t *testing.T) envFileFixture {
	t.Helper()
	base := t.TempDir()
	f := envFileFixture{
		repo:    filepath.Join(base, "worktree"),
		source:  filepath.Join(base, "main-checkout"),
		outside: filepath.Join(base, "outside"),
	}
	initGitRepoAt(t, f.repo)
	for _, dir := range []string{f.source, f.outside, filepath.Join(f.repo, "apps", "web"), filepath.Join(f.repo, "node_modules", "pkg"), filepath.Join(f.repo, "config"), filepath.Join(f.repo, "a", "b", "c", "d", "e", "f", "g")} {
		mustMkdir(t, dir)
	}
	writeFile(t, f.repo, ".gitignore", ".env\n.env.local\n")
	writeFile(t, f.repo, ".env", "# local\nAPI_URL=http://local\n")
	writeFile(t, f.repo, ".env.example", "API_URL=\n")
	writeFile(t, f.repo, "apps/web/.env.local", "WEB=1\n")
	writeFile(t, f.repo, "node_modules/pkg/.env", "SKIP=1\n")
	writeFile(t, f.repo, "a/b/c/d/e/f/g/.env", "TOO_DEEP=1\n")
	writeFile(t, f.repo, ".envrc", "NOT_ENV=1\n")
	writeFile(t, f.source, ".env", "SHARED=1\n")
	writeFile(t, f.outside, ".env", "SECRET=hidden\n")
	mustSymlink(t, filepath.Join(f.source, ".env"), filepath.Join(f.repo, "config", ".env"))
	mustSymlink(t, filepath.Join(f.outside, ".env"), filepath.Join(f.repo, ".env.external"))
	mustSymlink(t, filepath.Join(f.repo, "missing"), filepath.Join(f.repo, ".env.broken"))
	runGit(t, f.repo, "add", ".gitignore", ".env.example")
	runGit(t, f.repo, "commit", "-m", "env example")
	f.trackers = []*WorkspaceTracker{NewWorkspaceTracker(f.repo, newTestLogger(t))}
	return f
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func envFilesByPath(listing types.EnvFileListing) map[string]types.EnvFile {
	files := make(map[string]types.EnvFile, len(listing.Files))
	for _, file := range listing.Files {
		files[file.Path] = file
	}
	return files
}

func TestListEnvFilesDiscoversAndClassifies(t *testing.T) {
	f := newEnvFileFixture(t)
	listing := listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits)
	files := envFilesByPath(listing)

	want := map[string]struct {
		kind    string
		tracked bool
		entries int
	}{
		".env":                {types.EnvFileKindWorktree, false, 1},
		".env.example":        {types.EnvFileKindWorktree, true, 1},
		"apps/web/.env.local": {types.EnvFileKindWorktree, false, 1},
		"config/.env":         {types.EnvFileKindShared, false, 1},
		".env.external":       {types.EnvFileKindShared, false, 1},
		".env.broken":         {types.EnvFileKindExternal, false, 0},
	}
	if len(files) != len(want) {
		t.Fatalf("got files %v, want %d files", envFileKeys(files), len(want))
	}
	for path, expected := range want {
		file, ok := files[path]
		if !ok {
			t.Fatalf("missing %s in %v", path, envFileKeys(files))
		}
		if file.Kind != expected.kind || file.Tracked != expected.tracked || len(file.Entries) != expected.entries {
			t.Errorf("%s = kind %s tracked %v entries %d, want %+v", path, file.Kind, file.Tracked, len(file.Entries), expected)
		}
		if expected.kind == types.EnvFileKindExternal && file.SHA256 != "" {
			t.Errorf("%s exposes a hash for an external target", path)
		}
	}
	if !listing.Truncated {
		t.Fatal("a directory beyond the depth limit must mark the listing truncated")
	}
	if got := files["config/.env"].LinkTarget; got != canonicalPath(filepath.Join(f.source, ".env")) {
		t.Fatalf("shared link target = %q", got)
	}
}

func TestListEnvFilesHonorsLimits(t *testing.T) {
	f := newEnvFileFixture(t)
	listing := listEnvFiles(context.Background(), f.trackers, envFileLimits{maxFiles: 2, maxBytes: 8, maxDepth: 6})
	if !listing.Truncated || len(listing.Files) != 2 {
		t.Fatalf("truncated=%v files=%d, want truncated with 2 files", listing.Truncated, len(listing.Files))
	}
	for _, file := range listing.Files {
		if file.Kind != types.EnvFileKindExternal && (!file.TooLarge || len(file.Entries) != 0) {
			t.Errorf("%s should be too large without entries: %+v", file.Path, file)
		}
	}
}

func TestListEnvFilesLabelsRepositories(t *testing.T) {
	f := newEnvFileFixture(t)
	other := filepath.Join(t.TempDir(), "other")
	initGitRepoAt(t, other)
	writeFile(t, other, ".env", "OTHER=1\n")
	trackers := []*WorkspaceTracker{
		NewWorkspaceTrackerForRepo(f.repo, "api", newTestLogger(t)),
		NewWorkspaceTrackerForRepo(other, "web", newTestLogger(t)),
	}
	listing := listEnvFiles(context.Background(), trackers, defaultEnvFileLimits)
	seen := map[string]bool{}
	for _, file := range listing.Files {
		seen[file.RepositoryName+":"+file.Path] = true
	}
	if !seen["api:.env"] || !seen["web:.env"] {
		t.Fatalf("missing repository labels: %v", seen)
	}
}

func TestEditEnvFileUpdatesWorktreeFile(t *testing.T) {
	f := newEnvFileFixture(t)
	file := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))[".env"]
	edited, err := editEnvFile(context.Background(), f.trackers, types.EnvFileEditRequest{
		Path: ".env", ExpectedSHA256: file.SHA256, ExpectedKind: types.EnvFileKindWorktree,
		Ops: []envfile.Op{{Op: envfile.OpSet, Key: "API_URL", Value: "http://new"}, {Op: envfile.OpSet, Key: "ADDED", Value: "x"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := readEnvTestFile(t, filepath.Join(f.repo, ".env"))
	if got != "# local\nAPI_URL=http://new\nADDED=x\n" {
		t.Fatalf("content = %q", got)
	}
	if edited.SHA256 == file.SHA256 || len(edited.Entries) != 2 {
		t.Fatalf("edited response not refreshed: %+v", edited)
	}
}

func TestEditEnvFileWritesSharedTargetAndKeepsLink(t *testing.T) {
	f := newEnvFileFixture(t)
	file := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))["config/.env"]
	_, err := editEnvFile(context.Background(), f.trackers, types.EnvFileEditRequest{
		Path: "config/.env", ExpectedSHA256: file.SHA256,
		ExpectedKind: types.EnvFileKindShared, ExpectedLinkTarget: file.LinkTarget,
		Ops: []envfile.Op{{Op: envfile.OpRemove, Key: "SHARED"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := readEnvTestFile(t, filepath.Join(f.source, ".env")); got != "" {
		t.Fatalf("shared target = %q, want empty", got)
	}
	info, err := os.Lstat(filepath.Join(f.repo, "config", ".env"))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link replaced: %v %v", info, err)
	}
}

func TestEditEnvFileRejectsUnsafeRequests(t *testing.T) {
	f := newEnvFileFixture(t)
	files := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))
	setOp := []envfile.Op{{Op: envfile.OpSet, Key: "X", Value: "1"}}
	cases := []struct {
		name string
		req  types.EnvFileEditRequest
		want error
	}{
		{"stale hash", types.EnvFileEditRequest{Path: ".env", ExpectedSHA256: "stale", ExpectedKind: types.EnvFileKindWorktree, Ops: setOp}, ErrEnvFileConflict},
		{"kind changed", types.EnvFileEditRequest{Path: "config/.env", ExpectedSHA256: files["config/.env"].SHA256, ExpectedKind: types.EnvFileKindWorktree, Ops: setOp}, ErrEnvFileConflict},
		{"link target changed", types.EnvFileEditRequest{Path: "config/.env", ExpectedSHA256: files["config/.env"].SHA256, ExpectedKind: types.EnvFileKindShared, ExpectedLinkTarget: "/elsewhere/.env", Ops: setOp}, ErrEnvFileConflict},
		{"broken", types.EnvFileEditRequest{Path: ".env.broken", Ops: setOp}, ErrEnvFileNotEditable},
		{"not an env file", types.EnvFileEditRequest{Path: ".gitignore", Ops: setOp}, ErrEnvFileNotEditable},
		{"traversal", types.EnvFileEditRequest{Path: "../outside/.env", Ops: setOp}, ErrEnvFileNotEditable},
		{"absolute", types.EnvFileEditRequest{Path: filepath.Join(f.outside, ".env"), Ops: setOp}, ErrEnvFileNotEditable},
		{"skipped dir", types.EnvFileEditRequest{Path: "node_modules/pkg/.env", Ops: setOp}, ErrEnvFileNotEditable},
		{"unknown repo", types.EnvFileEditRequest{RepositoryName: "nope", Path: ".env", Ops: setOp}, ErrEnvFileNotEditable},
		{"invalid key", types.EnvFileEditRequest{Path: ".env", ExpectedSHA256: files[".env"].SHA256, ExpectedKind: types.EnvFileKindWorktree, Ops: []envfile.Op{{Op: envfile.OpSet, Key: "1X"}}}, envfile.ErrInvalidKey},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := editEnvFile(context.Background(), f.trackers, tc.req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if got := readEnvTestFile(t, filepath.Join(f.outside, ".env")); got != "SECRET=hidden\n" {
		t.Fatalf("outside file changed: %q", got)
	}
	if got := readEnvTestFile(t, filepath.Join(f.repo, ".env")); !strings.Contains(got, "API_URL=http://local") {
		t.Fatalf("worktree file changed: %q", got)
	}
}

func readEnvTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func envFileKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
