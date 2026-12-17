package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/synctest"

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
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		a := NewZCodeACP()
		release := make(chan struct{})
		// Only the in-flight check succeeds. A separate CLI invocation fails.
		check := a.versionChecks.DoChan(filepath.Join(dir, zcodeBin), func() (any, error) {
			<-release
			return true, nil
		})
		for range 6 {
			go func() {
				result, err := a.IsInstalled(context.Background())
				if err != nil || !result.Available {
					t.Errorf("discovery = %+v, %v", result, err)
				}
			}()
		}
		synctest.Wait()
		close(release)
		if !(<-check).Shared {
			t.Error("discovery did not join the in-flight version check")
		}
	})
}

// @covers AC-AGENTS-ZCODE-001.1 AC-AGENTS-ZCODE-001.2
func TestZCodeRuntimePathsStayLocal(t *testing.T) {
	t.Setenv("ZCODE_BIN", "/backend/zcode.cjs")
	t.Setenv("ZCODE_NODE", "/backend/node")
	a := NewZCodeACP()
	for _, env := range []map[string]string{a.Runtime().Env, RuntimeEnvFor(a)} {
		for _, name := range []string{"ZCODE_BIN", "ZCODE_NODE", "ZCODE_MODEL", "ZCODE_PROVIDER"} {
			if _, ok := env[name]; ok {
				t.Errorf("machine setting %s leaked into shared defaults", name)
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
