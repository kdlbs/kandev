package process

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	"github.com/kandev/kandev/internal/agentctl/types"
)

func TestListEnvFilesReportsGitIgnoreStatus(t *testing.T) {
	f := newEnvFileFixture(t)
	writeFile(t, f.repo, ".env.staging", "STAGE=1\n")
	files := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))

	want := map[string]string{
		".env":                types.EnvFileIgnored,
		"apps/web/.env.local": types.EnvFileIgnored,
		".env.staging":        types.EnvFileNotIgnored,
		".env.example":        types.EnvFileIgnoreNotApplicable,
		"config/.env":         types.EnvFileIgnoreNotApplicable,
		".env.broken":         types.EnvFileIgnoreNotApplicable,
	}
	for path, status := range want {
		if got := files[path].IgnoreStatus; got != status {
			t.Errorf("%s ignore status = %q, want %q", path, got, status)
		}
	}
}

func TestListEnvFilesReportsUnknownIgnoreStatusWithoutGit(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ".env", "A=1\n")
	trackers := []*WorkspaceTracker{NewWorkspaceTracker(dir, newTestLogger(t))}
	listing := listEnvFiles(context.Background(), trackers, defaultEnvFileLimits)
	if len(listing.Files) != 1 || listing.Files[0].IgnoreStatus != types.EnvFileIgnoreUnknown {
		t.Fatalf("files = %+v, want one file with unknown ignore status", listing.Files)
	}
}

func TestEditEnvFileReturnsIgnoreStatus(t *testing.T) {
	f := newEnvFileFixture(t)
	writeFile(t, f.repo, ".env.staging", "STAGE=1\n")
	files := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))
	file := files[".env.staging"]
	edited, err := editEnvFile(context.Background(), f.trackers, types.EnvFileEditRequest{
		Path: file.Path, ExpectedSHA256: file.SHA256, ExpectedKind: file.Kind,
		Ops: []envfile.Op{{Op: envfile.OpSet, Key: "STAGE", Value: "2"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if edited.IgnoreStatus != types.EnvFileNotIgnored {
		t.Fatalf("edited ignore status = %q", edited.IgnoreStatus)
	}
}

// A negated pattern re-includes a file: check-ignore --verbose reports the
// matching "!" pattern with a source, but Git does not ignore the file.
func TestListEnvFilesTreatsNegatedPatternAsNotIgnored(t *testing.T) {
	f := newEnvFileFixture(t)
	writeFile(t, f.repo, ".gitignore", ".env\n.env.local\n.env.*\n!.env.dev\n")
	writeFile(t, f.repo, ".env.dev", "DEV=1\n")
	writeFile(t, f.repo, ".env.prod", "PROD=1\n")
	files := envFilesByPath(listEnvFiles(context.Background(), f.trackers, defaultEnvFileLimits))

	if got := files[".env.dev"].IgnoreStatus; got != types.EnvFileNotIgnored {
		t.Errorf(".env.dev ignore status = %q, want %q", got, types.EnvFileNotIgnored)
	}
	if got := files[".env.prod"].IgnoreStatus; got != types.EnvFileIgnored {
		t.Errorf(".env.prod ignore status = %q, want %q", got, types.EnvFileIgnored)
	}
}
