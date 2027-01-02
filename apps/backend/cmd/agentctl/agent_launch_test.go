//go:build !windows

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/managedruntime"
)

const launchSpec = "@scope/agent@1.2.3"

// launchFixture has toolchain shims that refuse to run inside the workspace, as
// mise does with an untrusted configuration, and a real directory outside it.
type launchFixture struct {
	workspace, shims, real, cache string
	stdout, stderr                bytes.Buffer
	executed                      []string
}

func newLaunchFixture(t *testing.T) *launchFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &launchFixture{
		workspace: filepath.Join(root, "workspace"), shims: filepath.Join(root, "shims"),
		real: filepath.Join(root, "real"), cache: filepath.Join(root, "cache"),
	}
	home := filepath.Join(root, "home")
	for _, dir := range []string{f.workspace, f.shims, f.real, f.cache, home} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	refuse := `[ "$PWD" = "` + f.workspace + `" ] && { echo "mise ERROR not trusted" >&2; exit 1; }` + "\n"
	writeTool(t, filepath.Join(f.shims, "node"), refuse+`echo "`+f.real+`/node"`)
	writeTool(t, filepath.Join(f.shims, "npx"), refuse+`echo "shim npx $*"`)
	writeTool(t, filepath.Join(f.real, "node"), `echo "cwd=$PWD"; echo "args=$*"; echo "PATH=$PATH"`)
	writeTool(t, filepath.Join(f.real, "npm"), `echo "`+f.cache+`"`)
	writeTool(t, filepath.Join(f.real, "npx"), `echo "npm install noise"; echo "npm warn" >&2; echo "real npx $*"; echo "PATH=$PATH"`)
	t.Setenv("HOME", home)
	t.Setenv("PATH", f.shims+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Chdir(f.workspace)
	return f
}

func writeTool(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (f *launchFixture) addPackage(t *testing.T, bin, content string) {
	t.Helper()
	root, err := managedruntime.NpxExecutionRoot(f.cache, launchSpec)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "node_modules", "@scope", "agent")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"@scope/agent","version":"1.2.3","bin":{"agent":"` + bin + `"}}`
	for path, data := range map[string]string{
		filepath.Join(root, "package.json"): `{"dependencies":{"@scope/agent":"1.2.3"}}`,
		filepath.Join(dir, "package.json"):  manifest,
		filepath.Join(dir, bin):             content,
	} {
		if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *launchFixture) run(args ...string) int {
	return runAgentLaunch(append([]string{"--"}, args...), &f.stderr, func(path string, argv, env []string) int {
		f.executed = append([]string{path}, argv[1:]...)
		cmd := exec.Command(path, argv[1:]...)
		cmd.Env, cmd.Stdout, cmd.Stderr = env, &f.stdout, &f.stderr
		if err := cmd.Run(); err != nil {
			return 1
		}
		return 0
	})
}

func TestAgentLaunchIgnoresWorkspaceToolchain(t *testing.T) {
	f := newLaunchFixture(t)
	f.addPackage(t, "index.js", "// agent")
	code := f.run("npx", "--yes", "--prefer-offline", "--prefix", "/tmp/p", launchSpec, "acp", "--flag")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, f.stderr.String())
	}
	out := f.stdout.String()
	for _, want := range []string{"cwd=" + f.workspace, "/node_modules/@scope/agent/index.js acp --flag"} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout %q lacks %q", out, want)
		}
	}
	if strings.Contains(out, "noise") || !strings.Contains(f.stderr.String(), "noise") {
		t.Fatalf("npm output must go to stderr only; stdout %q", out)
	}
}

func TestAgentLaunchKeepsAgentPath(t *testing.T) {
	f := newLaunchFixture(t)
	f.addPackage(t, "cli", "#!/usr/bin/env node\n")
	agentPath := os.Getenv("PATH")
	f.run("npx", "-y", launchSpec)
	if !strings.Contains(f.stdout.String(), "PATH="+agentPath+"\n") {
		t.Fatalf("pinned agent PATH changed: %q", f.stdout.String())
	}
	f.stdout.Reset()
	f.run("npx", "-y", "@scope/unpinned", "--x")
	want := "PATH=" + f.real + string(os.PathListSeparator) + agentPath + "\n"
	if !strings.Contains(f.stdout.String(), "real npx -y @scope/unpinned --x") || !strings.Contains(f.stdout.String(), want) {
		t.Fatalf("unpinned agent = %q", f.stdout.String())
	}
}

func TestAgentLaunchFallsBackToNpx(t *testing.T) {
	t.Run("no Node.js outside the workspace", func(t *testing.T) {
		f := newLaunchFixture(t)
		writeTool(t, filepath.Join(f.shims, "node"), "exit 1")
		f.run("npx", "-y", launchSpec)
		if got := strings.Join(f.executed, " "); got != filepath.Join(f.shims, "npx")+" -y "+launchSpec {
			t.Fatalf("executed %q", got)
		}
	})
	t.Run("package without a Node.js script", func(t *testing.T) {
		f := newLaunchFixture(t)
		f.addPackage(t, "agent-bin", "\x7fELF")
		f.run("npx", "-y", launchSpec)
		if got := strings.Join(f.executed, " "); got != filepath.Join(f.shims, "npx")+" -y "+launchSpec {
			t.Fatalf("executed %q", got)
		}
	})
	t.Run("failed install", func(t *testing.T) {
		f := newLaunchFixture(t)
		writeTool(t, filepath.Join(f.real, "npx"), `echo "npm error code E404" >&2; exit 7`)
		if code := f.run("npx", "-y", launchSpec); code != 7 {
			t.Fatalf("exit %d", code)
		}
		if f.executed != nil || !strings.Contains(f.stderr.String(), "E404") {
			t.Fatalf("executed %v, stderr %q", f.executed, f.stderr.String())
		}
	})
}
