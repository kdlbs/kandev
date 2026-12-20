package acpcompat

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// @covers AC-AGENTS-ZCODE-001.1 AC-AGENTS-ZCODE-001.2
func TestZCodeCatalogEntry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX executable link")
	}
	dir := t.TempDir()
	env := []string{"PATH=" + dir, "HOME=" + dir}
	entry := filepath.Join(dir, "zcode.cjs")
	if err := os.WriteFile(entry, []byte("#!/usr/bin/env node\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(entry, filepath.Join(dir, "zcode")); err != nil {
		t.Fatal(err)
	}
	if got := EnvValue(PrepareZCodeEnv("zcode-acp", env), "ZCODE_BIN"); got != entry {
		t.Fatalf("got %q, want %q", got, entry)
	}
}

// @covers AC-AGENTS-ZCODE-001.1 AC-AGENTS-ZCODE-001.2
func TestZCodeWrapper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher")
	}
	dir := t.TempDir()
	env := []string{"PATH=" + dir, "HOME=" + dir}
	entry := filepath.Join(dir, "ZCode CLI", "zcode.cjs")
	node := filepath.Join(dir, "bin", "node")
	for _, path := range []string{entry, node} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const wrapper = "#!/bin/sh\n" + `exec "$HOME/bin/node" "$HOME/ZCode CLI/zcode.cjs" "$@"` + "\n"
	check := func(body, wantEntry, wantNode string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "zcode"), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		got := PrepareZCodeEnv("zcode-acp", env)
		if EnvValue(got, "ZCODE_BIN") != wantEntry || EnvValue(got, "ZCODE_NODE") != wantNode {
			t.Fatalf("want entry %q and node %q, got %v", wantEntry, wantNode, got)
		}
	}
	check(wrapper, entry, node)
	check(wrapper+"echo extra\n", "", "")
	check("#!/bin/sh\n"+`exec "$HOME/bin/node" "$(pwd)/zcode.cjs" "$@"`, "", "")
	if got := PrepareZCodeEnv("other", env); EnvValue(got, "ZCODE_BIN") != "" {
		t.Fatal("unrelated agent inherited ZCode paths")
	}
	env = append(env, "ZCODE_NODE=/custom/node")
	check(wrapper, entry, "/custom/node")
	env = []string{"PATH=" + dir, "HOME=" + dir, "ZCODE_BIN=/remote/zcode.cjs"}
	check(wrapper, "/remote/zcode.cjs", "")
}
