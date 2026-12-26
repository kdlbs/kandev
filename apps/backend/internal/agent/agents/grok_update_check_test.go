package agents

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// @covers AC-AGENTS-GROK-001.2
func TestGrokNativeCheck(t *testing.T) {
	a, ok := any(NewGrokACP()).(NativeUpdateCheckAgent)
	if !ok {
		t.Fatal("Grok does not declare a native update check")
	}
	spec := a.NativeUpdateCheck()
	if got := strings.Join(spec.Command.Args(), " "); got != "grok update --check --json" {
		t.Fatalf("command = %q", got)
	}
	for _, tc := range []struct {
		name, json string
		state      NativeUpdateCheckState
	}{
		{"current", `{"currentVersion":"2.0.25","installedVersion":"2.0.25","latestVersion":"2.0.25","updateAvailable":false}`, NativeUpdateCheckStateUpToDate},
		{"newer", `{"currentVersion":"2.0.25","installedVersion":"2.0.25","latestVersion":"2.0.26","updateAvailable":true}`, NativeUpdateCheckStateUpdateAvailable},
		{"mismatch", `{"currentVersion":"2.0.25","installedVersion":"2.0.26","latestVersion":"2.0.26","updateAvailable":true}`, NativeUpdateCheckStateUnknown},
		{"inconsistent", `{"currentVersion":"2.0.25","installedVersion":"2.0.25","latestVersion":"2.0.26","updateAvailable":false}`, NativeUpdateCheckStateUnknown},
		{"trailing", `{"currentVersion":"2.0.25","installedVersion":"2.0.25","latestVersion":"2.0.25","updateAvailable":false}{}`, NativeUpdateCheckStateUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := spec.Parse(NativeUpdateCheckOutput{Stdout: tc.json}); got.State != tc.state {
				t.Fatalf("got %+v, want %s", got, tc.state)
			}
		})
	}
}

// @covers AC-AGENTS-GROK-001.1
func TestGrokDiscovery(t *testing.T) {
	if runtime.GOOS == osWindows {
		t.Skip("requires POSIX script fixtures")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		name, grok, cursor   string
		wantGrok, wantCursor bool
	}{
		{"distinct", `{"currentVersion":"2.0.25 (build, public 1.0.116)","channel":"unified"}`, "2026.06.04-5fd875e", true, true},
		{"wrapper", `{"currentVersion":"2.0.25","channel":"unified"}`, `{"currentVersion":"2.0.25","channel":"unified"}`, true, false},
		{"legacy", "1.0.116", "2026.06.04-5fd875e", true, true},
		{"unknown", "unknown", "unknown", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for name, output := range map[string]string{"grok": tc.grok, "cursor-agent": tc.cursor} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nprintf '%s\\n' '"+output+"'\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, check := range []struct {
				agent Agent
				want  bool
			}{{NewGrokACP(), tc.wantGrok}, {NewCursorACP(), tc.wantCursor}} {
				got, err := check.agent.IsInstalled(context.Background())
				if err != nil || got.Available != check.want {
					t.Fatalf("%s = %+v, %v; want available %v", check.agent.ID(), got, err, check.want)
				}
				resolver, ok := check.agent.(LocalRuntimeAgent)
				if !ok {
					t.Fatalf("%s lacks verified local launch selection", check.agent.ID())
				}
				selection, err := resolver.ResolveLocalRuntime(context.Background())
				if check.want {
					if err != nil || len(selection.Command.Args()) == 0 || selection.Command.Args()[0] != got.MatchedPath {
						t.Fatalf("%s resolved command %v, error %v", check.agent.ID(), selection.Command.Args(), err)
					}
				} else if err == nil || !selection.Command.IsEmpty() {
					t.Fatalf("%s resolved an unverified runtime", check.agent.ID())
				}
			}
		})
	}
}

func TestGrokDiscoveryRejectsSameExecutable(t *testing.T) {
	if runtime.GOOS == osWindows {
		t.Skip("requires POSIX script fixtures")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	grok := filepath.Join(dir, "grok")
	body := `#!/bin/sh
if [ "$1" = "--version" ]; then
	printf '%s\n' '2026.06.04-5fd875e'
else
	printf '%s\n' '{"currentVersion":"2.0.25","channel":"unified"}'
fi
`
	if err := os.WriteFile(grok, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"alias", "independent wrapper"} {
		t.Run(kind, func(t *testing.T) {
			cursor := filepath.Join(dir, "cursor-agent")
			if kind == "alias" {
				if err := os.Symlink(grok, cursor); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(cursor, []byte(body), 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() {
				if err := os.Remove(cursor); err != nil {
					t.Error(err)
				}
			})
			got, err := NewCursorACP().IsInstalled(context.Background())
			if err != nil || got.Available {
				t.Fatalf("duplicate Cursor detection = %+v, %v", got, err)
			}
		})
	}
}

// @covers AC-AGENTS-GROK-001.2
func TestGrokNativeCheckFingerprintsOnlyUpdateInputs(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, ".grok")
	if err := os.MkdirAll(filepath.Join(stateDir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	resolver := NativeUpdateCheckResolver{HomeDir: dir, Env: []string{"HOME=" + dir, "PATH=/usr/bin"}}
	fingerprint := NewGrokACP().NativeUpdateCheck().Context.Fingerprint
	original := fingerprint(resolver)
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(stateDir, "auth.json"), "synthetic authentication")
	if got := fingerprint(resolver); got != original {
		t.Fatal("authentication is not an update input")
	}
	write(filepath.Join(stateDir, "config.toml"), "synthetic configuration")
	configured := fingerprint(resolver)
	if configured == original {
		t.Fatal("configuration did not invalidate the check")
	}
	write(filepath.Join(stateDir, "bin", "grok"), "replacement executable")
	if got := fingerprint(resolver); got == configured {
		t.Fatal("executable change did not invalidate the check")
	}
}
