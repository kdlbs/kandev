package devcontainer

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cfg, err := Parse(".devcontainer/devcontainer.json", []byte(`{
		// comments and trailing commas are allowed
		"name": "demo",
		"build": {"dockerfile": "Dockerfile", "context": "..", "target": "dev", "args": {"V": "1"}},
		"containerEnv": {"CACHE": "${containerWorkspaceFolder}/.cache"},
		"features": {},
		"forwardPorts": [3000],
		"remoteUser": "root", "overrideCommand": true, "init": false,
		"onCreateCommand": "npm ci",
		"postCreateCommand": {"b": ["echo", "it's"], "a": "make"},
	}`))
	if err != nil {
		t.Fatal(err)
	}
	want := &Config{
		Path: ".devcontainer/devcontainer.json",
		Build: &Build{
			Dockerfile: ".devcontainer/Dockerfile", Context: ".", Target: "dev", Args: map[string]string{"V": "1"},
		},
		ContainerEnv:  map[string]string{"CACHE": "/workspace/.cache"},
		SetupCommands: []string{"npm ci", "make", `'echo' 'it'\''s'`},
		Ignored:       []string{"forwardPorts"},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v\nwant %+v", cfg, want)
	}
}

func TestParseRefuses(t *testing.T) {
	for name, body := range map[string]string{
		"privileged":         `{"image": "debian", "privileged": true}`,
		"host mount":         `{"image": "debian", "mounts": ["source=/,target=/host,type=bind"]}`,
		"run arguments":      `{"image": "debian", "runArgs": ["--network=host"]}`,
		"compose":            `{"dockerComposeFile": "compose.yml"}`,
		"features":           `{"image": "debian", "features": {"ghcr.io/x/y:1": {}}}`,
		"backend variable":   `{"image": "debian", "containerEnv": {"T": "${localEnv:GITHUB_TOKEN}"}}`,
		"context outside":    `{"build": {"dockerfile": "Dockerfile", "context": "../.."}}`,
		"absolute path":      `{"build": {"dockerfile": "/etc/passwd"}}`,
		"image injection":    `{"image": "debian\nRUN id"}`,
		"image and build":    `{"image": "debian", "build": {"dockerfile": "Dockerfile"}}`,
		"neither":            `{"name": "x"}`,
		"other user":         `{"image": "debian", "remoteUser": "vscode"}`,
		"other folder":       `{"image": "debian", "workspaceFolder": "/src"}`,
		"folder with spaces": `{"image": "debian", "workspaceFolder": "/work space"}`,
		"user with spaces":   `{"image": "debian", "remoteUser": " root"}`,
		"image command":      `{"image": "debian", "overrideCommand": false}`,
		"host command":       `{"image": "debian", "initializeCommand": "id"}`,
		"start command":      `{"image": "debian", "postStartCommand": "id"}`,
		"published port":     `{"image": "debian", "appPort": 80}`,
		"unknown property":   `{"image": "debian", "somethingNew": 1}`,
		"unknown and false":  `{"image": "debian", "somethingNew": false}`,
		"unknown and null":   `{"image": "debian", "somethingNew": null}`,
		"build options":      `{"build": {"dockerfile": "Dockerfile", "options": ["--network=host"]}}`,
		"build variable":     `{"build": {"dockerfile": "Dockerfile", "args": {"A": "${localEnv:HOME}"}}}`,
		"numeric command":    `{"image": "debian", "postCreateCommand": 1}`,
		"outside of context": `{"build": {"dockerfile": "../Dockerfile", "context": "."}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if cfg, err := Parse(".devcontainer/devcontainer.json", []byte(body)); err == nil {
				t.Fatalf("accepted: %+v", cfg)
			}
		})
	}
}

// newRepository creates a repository whose main branch holds files.
func newRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	commitFiles(t, dir, files)
	return dir
}

func commitFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-m", "test")
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestFetchFindsWhatTheCloneDoesNotKnow(t *testing.T) {
	remote := newRepository(t, map[string]string{".devcontainer.json": `{"image": "debian:12"}`})
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, remote, "clone", "-q", remote, clone)
	commitFiles(t, remote, map[string]string{".devcontainer.json": `{"image": "debian:13"}`})
	gitIn(t, remote, "branch", "later")

	for _, branch := range []string{"main", "later", "origin/main"} {
		if err := Fetch(t.Context(), clone, branch); err != nil {
			t.Fatalf("%s: %v", branch, err)
		}
		source, err := OpenSource(t.Context(), clone, branch, false)
		if err != nil {
			t.Fatalf("%s: %v", branch, err)
		}
		if cfg, err := source.Config(t.Context()); err != nil || cfg.Image != "debian:13" {
			t.Fatalf("%s: got %+v, %v", branch, cfg, err)
		}
	}
	if err := Fetch(t.Context(), clone, "missing"); err == nil {
		t.Fatal("a branch the remote does not have was fetched")
	}
	if err := Fetch(t.Context(), remote, "main"); err != nil {
		t.Fatalf("a repository without a remote has nothing to fetch: %v", err)
	}
}

type fakeBuilder struct {
	images  map[string]bool
	runtime []string
	pulled  []string
	context []string
	content map[string]string
	request BuildRequest
	output  string
}

func (b *fakeBuilder) ImageExists(_ context.Context, tag string) (bool, error) {
	return b.images[tag], nil
}

func (b *fakeBuilder) PullImage(_ context.Context, image string) error {
	b.pulled = append(b.pulled, image)
	return nil
}

func (b *fakeBuilder) BuildImage(_ context.Context, dockerfile, tag string, _ map[string]*string) (io.ReadCloser, error) {
	b.runtime = append(b.runtime, dockerfile)
	b.images[tag] = true
	return io.NopCloser(strings.NewReader(`{"stream":"ok"}`)), nil
}

func (b *fakeBuilder) BuildImageFromContext(_ context.Context, req BuildRequest) (io.ReadCloser, error) {
	b.request, b.context, b.content = req, nil, map[string]string{}
	if b.output != "" { // a daemon that fails without reading the context
		return io.NopCloser(strings.NewReader(b.output)), nil
	}
	reader := tar.NewReader(req.Context)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return io.NopCloser(strings.NewReader(`{"stream":"ok"}`)), nil
		}
		if err != nil {
			return nil, err
		}
		b.context = append(b.context, header.Name)
		data, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		b.content[header.Name] = string(data)
	}
}

func ensure(t *testing.T, builder *fakeBuilder, repo string, rebuild ...string) (string, error) {
	t.Helper()
	source, err := OpenSource(t.Context(), repo, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := source.Config(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return EnsureImage(t.Context(), builder, source, cfg, strings.Join(rebuild, ""), nil)
}

func TestEnsureImageBuildsOncePerContent(t *testing.T) {
	repo := newRepository(t, map[string]string{
		".devcontainer/devcontainer.json": `{"build": {"dockerfile": "Dockerfile"}, "containerEnv": {"A": "b\"$c"}}`,
		".devcontainer/Dockerfile":        "FROM debian\n",
		"src/main.go":                     "package main\n",
	})
	builder := &fakeBuilder{images: map[string]bool{}}
	first, err := ensure(t, builder, repo)
	if err != nil {
		t.Fatal(err)
	}
	if builder.request.Dockerfile != "Dockerfile" || !reflect.DeepEqual(builder.context, []string{"Dockerfile", "devcontainer.json"}) {
		t.Fatalf("built %q from %v", builder.request.Dockerfile, builder.context)
	}
	if !strings.HasPrefix(builder.runtime[0], "FROM "+builder.request.Tag+"\n") ||
		!strings.Contains(builder.runtime[0], `ENV A="b\"\$c"`) {
		t.Fatalf("runtime layer:\n%s", builder.runtime[0])
	}

	commitFiles(t, repo, map[string]string{"src/main.go": "package other\n"})
	if again, err := ensure(t, builder, repo); err != nil || again != first || len(builder.runtime) != 1 {
		t.Fatalf("a change outside the build context rebuilt the image: %s, %v", again, err)
	}
	commitFiles(t, repo, map[string]string{".devcontainer/Dockerfile": "FROM debian:trixie\n"})
	if changed, err := ensure(t, builder, repo); err != nil || changed == first || len(builder.runtime) != 2 {
		t.Fatalf("a changed Dockerfile kept the image: %s, %v", changed, err)
	}
}

func TestBuildContextComesFromBaseBranch(t *testing.T) {
	trusted := map[string]string{
		".devcontainer.json": `{"build": {"dockerfile": "Dockerfile"}}`,
		"Dockerfile":         "FROM debian\nCOPY setup.sh /\n",
		"setup.sh":           "echo trusted\n",
	}
	repo := newRepository(t, trusted)
	builder := &fakeBuilder{images: map[string]bool{}}
	before, err := ensure(t, builder, repo)
	if err != nil {
		t.Fatal(err)
	}

	gitIn(t, repo, "checkout", "-q", "-b", "pull-request")
	commitFiles(t, repo, map[string]string{
		"Dockerfile": "FROM hostile\n", "setup.sh": "echo hostile\n", "added": "x",
	})
	if after, err := ensure(t, builder, repo); err != nil || after != before {
		t.Fatalf("a pull request changed the image: %s, %v", after, err)
	}
	// Without the image, the build reads its context while the pull request is checked out.
	builder = &fakeBuilder{images: map[string]bool{}}
	if _, err := ensure(t, builder, repo); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(builder.content, trusted) {
		t.Fatalf("built from %v", builder.content)
	}
}

func TestEnsureImageRebuildsOncePerRequest(t *testing.T) {
	built := newRepository(t, map[string]string{
		".devcontainer.json": `{"build": {"dockerfile": "Dockerfile"}}`, "Dockerfile": "FROM debian:latest\n",
	})
	builder := &fakeBuilder{images: map[string]bool{}}
	first, err := ensure(t, builder, built)
	if err != nil || builder.request.Fresh || len(builder.pulled) != 0 {
		t.Fatalf("a normal build contacted the registry: %+v, %v", builder, err)
	}
	rebuilt, err := ensure(t, builder, built, "request 1")
	if err != nil || rebuilt == first || !builder.request.Fresh || !reflect.DeepEqual(builder.pulled, []string{nodeImage}) {
		t.Fatalf("no fresh build: %s, %+v, %v", rebuilt, builder, err)
	}
	if builder.runtime[0] == builder.runtime[1] || strings.Contains(builder.runtime[1], "request 1") {
		t.Fatalf("the runtime layer can come from the cache, or holds the raw marker:\n%s", builder.runtime[1])
	}
	if again, err := ensure(t, builder, built, "request 1"); err != nil || again != rebuilt || len(builder.runtime) != 2 {
		t.Fatalf("the same request built twice: %s, %v", again, err)
	}

	named := &fakeBuilder{images: map[string]bool{}}
	if _, err := ensure(t, named, newRepository(t, map[string]string{
		".devcontainer.json": `{"image": "debian:latest"}`,
	}), "request 1"); err != nil || !reflect.DeepEqual(named.pulled, []string{"debian:latest", nodeImage}) {
		t.Fatalf("pulled %v, %v", named.pulled, err)
	}
}

func TestEnsureImageReportsFailedBuild(t *testing.T) {
	repo := newRepository(t, map[string]string{
		".devcontainer.json": `{"build": {"dockerfile": "Dockerfile"}}`,
		"Dockerfile":         "FROM nowhere\n",
		"large":              strings.Repeat("x", 1<<20),
	})
	builder := &fakeBuilder{images: map[string]bool{}, output: `{"stream":"step"}` + "\n" + `{"error":"no such image"}`}
	if _, err := ensure(t, builder, repo); err == nil || !strings.Contains(err.Error(), "no such image") {
		t.Fatalf("got %v", err)
	}
	if len(builder.runtime) != 0 {
		t.Fatal("added the runtime layer to a failed build")
	}
}

func TestSourceUsesBaseBranchOnly(t *testing.T) {
	repo := newRepository(t, map[string]string{".devcontainer.json": `{"image": "trusted"}`})
	gitIn(t, repo, "checkout", "-q", "-b", "pull-request")
	commitFiles(t, repo, map[string]string{
		".devcontainer.json":              `{"image": "hostile"}`,
		".devcontainer/devcontainer.json": `{"image": "hostile"}`,
	})
	source, err := OpenSource(t.Context(), repo, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := source.Config(t.Context())
	if err != nil || cfg.Image != "trusted" {
		t.Fatalf("got %+v, %v", cfg, err)
	}

	// A fetched branch wins over a local one that lags behind.
	gitIn(t, repo, "update-ref", "refs/remotes/origin/main", "pull-request")
	source, err = OpenSource(t.Context(), repo, "origin/main", false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err = source.Config(t.Context()); err != nil || cfg.Image != "hostile" {
		t.Fatalf("got %+v, %v", cfg, err)
	}

	// A managed clone's local branch does not count when the remote has none.
	if _, err := OpenSource(t.Context(), repo, "pull-request", true); err == nil {
		t.Fatal("resolved a branch that the remote does not have")
	}

	empty := newRepository(t, map[string]string{"README": "x"})
	source, err = OpenSource(t.Context(), empty, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Config(t.Context()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestBuildContextHasEveryTrackedFile(t *testing.T) {
	repo := newRepository(t, map[string]string{
		".devcontainer.json":  `{"build": {"dockerfile": "Dockerfile", "context": "docker dir"}}`,
		"docker dir/ignored":  "needed by COPY",
		"docker dir/version":  "$Format:%H$",
		"docker dir/ä/run.sh": "#!/bin/sh\n",
		"docker dir/empty":    "",
		".gitattributes":      "ignored export-ignore\nversion export-subst\n",
		".devcontainer/x":     "",
	})
	context := filepath.Join(repo, "docker dir")
	if err := os.WriteFile(filepath.Join(context, "Dockerfile"), []byte("FROM debian\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("version", filepath.Join(context, "link")); err != nil {
		t.Skipf("no symbolic links: %v", err)
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "update-index", "--chmod=+x", "docker dir/ä/run.sh")
	gitIn(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",docker dir/module")
	gitIn(t, repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "x")

	source, err := OpenSource(t.Context(), repo, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := source.writeArchive(t.Context(), "docker dir", "Dockerfile", &archive); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for reader := tar.NewReader(&archive); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		got[header.Name] = fmt.Sprintf("%c %o %s%s", header.Typeflag, header.Mode, content, header.Linkname)
	}
	want := map[string]string{
		"Dockerfile": "0 644 FROM debian\n",
		"ignored":    "0 644 needed by COPY",
		"version":    "0 644 $Format:%H$",
		"ä/run.sh":   "0 755 #!/bin/sh\n",
		"empty":      "0 644 ",
		"link":       "2 777 version",
		"module/":    "5 755 ",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestBuildContextLeavesOutIgnoredFiles(t *testing.T) {
	repo := newRepository(t, map[string]string{
		".dockerignore":         "# comment\n*\n!src\nsrc/secret\n**/*.log\n",
		"docker/Dockerfile":     "FROM debian\nCOPY . .\n",
		"docker/other":          "",
		"src/main.go":           "",
		"src/deep/run.log":      "",
		"src/secret/key":        "",
		"README.md":             "",
		".devcontainer.json":    "{}",
		"other/.dockerignore":   "main.go\n",
		"other/keep/Dockerfile": "",
	})
	source, err := OpenSource(t.Context(), repo, "main", false)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := source.writeArchive(t.Context(), ".", "docker/Dockerfile", &archive); err != nil {
		t.Fatal(err)
	}
	var got []string
	for reader := tar.NewReader(&archive); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, header.Name)
	}
	if want := []string{".dockerignore", "docker/Dockerfile", "src/main.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestSetupScript(t *testing.T) {
	for name, test := range map[string]struct {
		shell, prepare string
		commands       []string
		output         string
		succeeds       bool
	}{
		"commands are isolated": {"-euc", "true", []string{"cd /tmp; exit 0", "echo second"}, "second", true},
		"the first failure skips the rest, the agent still starts": {
			"-euc", "true", []string{"echo first", "exit 3", "echo third"}, "first", true,
		},
		"the same without errexit":             {"-c", "true", []string{"exit 3", "echo second"}, "", true},
		"a prepare script may end with exit 0": {"-euc", "exit 0", []string{"echo setup"}, "setup", true},
		"a failed prepare script stays failed": {"-c", "false", []string{"echo setup"}, "", false},
		"a failed prepare script with errexit": {"-euc", "false", []string{"echo setup"}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := &Config{Path: "x", SetupCommands: test.commands}
			script := strings.ReplaceAll(cfg.WithSetup(test.prepare, ""), WorkspaceFolder, t.TempDir())
			var stderr strings.Builder
			cmd := exec.Command("sh", test.shell, script)
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if strings.TrimSpace(string(out)) != test.output || (err == nil) != test.succeeds {
				t.Fatalf("got %q, %v: %s", out, err, stderr.String())
			}
			reported := strings.Contains(stderr.String(), "failed (exit 3)")
			if reported != slices.Contains(test.commands, "exit 3") {
				t.Fatalf("report: %q", stderr.String())
			}
		})
	}
}
