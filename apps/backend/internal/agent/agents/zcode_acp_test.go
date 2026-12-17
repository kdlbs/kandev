package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/kandev/kandev/pkg/agent"
)

// @covers AC-AGENTS-ZCODE-001.1
func TestZCodeACPDiscovery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell fixtures")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	a := NewZCodeACP()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want bool) {
		t.Helper()
		got, err := a.IsInstalled(t.Context())
		if err != nil || got.Available != want {
			t.Fatalf("IsInstalled() = %+v, %v, want available=%v", got, err, want)
		}
		if want && (got.MatchedPath != filepath.Join(dir, "zcode") || !got.SupportsMCP || !got.Capabilities.SupportsSessionResume) {
			t.Fatalf("unexpected discovery metadata: %+v", got)
		}
	}
	write("npx", `echo called > "$0.called"`)
	check(false)
	write("zcode", "exit 1")
	check(false)
	write("zcode", `test "$*" = --version`)
	check(true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.IsInstalled(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled discovery: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "npx.called")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discovery ran npx: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "npx")); err != nil {
		t.Fatal(err)
	}
	check(false)
}

// @covers AC-AGENTS-ZCODE-001.1
func TestZCodeConcurrentDiscovery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell fixtures")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, name := range []string{"npx", "zcode"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho check >> \"$0.calls\"\n/bin/sleep 0.2\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := NewZCodeACP()
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			result, err := a.IsInstalled(t.Context())
			if err != nil || !result.Available {
				t.Errorf("discovery = %+v, %v", result, err)
			}
		})
	}
	wg.Wait()
	if calls, err := os.ReadFile(filepath.Join(dir, "zcode.calls")); err != nil || string(calls) != "check\n" {
		t.Fatalf("expected one shared version check, got %q, %v", calls, err)
	}
}

// @covers AC-AGENTS-ZCODE-001.1 AC-AGENTS-ZCODE-001.2
func TestZCodeCatalogEntry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX executable link")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("ZCODE_BIN", "")
	entry := filepath.Join(dir, "zcode.cjs")
	if err := os.WriteFile(entry, []byte("#!/usr/bin/env node\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(entry, filepath.Join(dir, "zcode")); err != nil {
		t.Fatal(err)
	}
	a := NewZCodeACP()
	for _, want := range []string{entry, filepath.Join(dir, "other.cjs")} {
		if want != entry {
			t.Setenv("ZCODE_BIN", want)
		}
		for _, env := range []map[string]string{a.Runtime().Env, RuntimeEnvFor(a)} {
			if env["ZCODE_BIN"] != want || env["ZCODE_MODEL"] != "" || env["ZCODE_PROVIDER"] != "" {
				t.Fatalf("expected catalog entry %q without model or provider pin, got %v", want, env)
			}
		}
	}
}

// @covers AC-AGENTS-ZCODE-001.1 AC-AGENTS-ZCODE-002.2
func TestZCodeACPCommands(t *testing.T) {
	a := NewZCodeACP()
	rt := a.Runtime()
	want := append(managedRuntimeNpxArgv("zcode-acp-server"), "server", "--backend", "zcode")
	assertArgvEqual(t, "runtime", rt.Cmd.Args(), want)
	assertArgvEqual(t, "probe", a.InferenceConfig().Command.Args(), want)
	if rt.Protocol != agent.ProtocolACP || !rt.SessionConfig.NativeSessionResume || !a.InferenceConfig().Supported {
		t.Fatal("ZCode requires structured sessions, native resume and capability probing")
	}
	for _, env := range []map[string]string{rt.Env, RuntimeEnvFor(a)} {
		if env["ZCODE_ACP_MODE"] != "build" || env["ZCODE_ACP_BACKEND"] != "zcode" || env["ZCODE_ACP_RUNTIME"] != "node" {
			t.Fatalf("unexpected bridge defaults: %v", env)
		}
	}
}
