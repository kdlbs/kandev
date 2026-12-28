//go:build !windows

package main

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

const connectProcessEnv = "AGENTCTL_TEST_CONNECT_LINK"

// TestConnectProcess is the child process of TestConnectInterruptAtPrompts.
func TestConnectProcess(t *testing.T) {
	link := os.Getenv(connectProcessEnv)
	if link == "" {
		t.Skip("runs only as a child process")
	}
	os.Exit(runConnectCommand([]string{link}))
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-002.8
func TestConnectInterruptAtPrompts(t *testing.T) {
	const secretPrompt, confirmPrompt = "Enrollment secret: ", "[y/N]: "
	type step struct{ prompt, input string }
	tests := []struct {
		name   string
		steps  []step
		claims int32
	}{
		{"secret", []step{{secretPrompt, "\x03"}}, 0},
		{"confirmation", []step{{secretPrompt, wrongSecret + "\n"}, {confirmPrompt, "\x03"}}, 0},
		{"secret after a rejection", []step{
			{secretPrompt, wrongSecret + "\n"}, {confirmPrompt, "y\n"}, {"rejected", ""}, {secretPrompt, "\x03"},
		}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			es := newEnrollmentServer(t)
			master, slave, err := pty.Open()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = slave.Close(); _ = master.Close() })
			cmd := exec.Command(os.Args[0], "-test.run=^TestConnectProcess$")
			cmd.Env = append(os.Environ(), connectProcessEnv+"="+es.http.URL+wire.BootstrapPathPrefix+es.link.Link.Code)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			t.Cleanup(func() { _ = cmd.Process.Kill() })

			out := &syncBuffer{}
			go func() { _, _ = io.Copy(out, master) }()
			seen := 0
			for _, s := range tt.steps {
				seen = waitAfter(t, out, seen, s.prompt)
				if _, err := io.WriteString(master, s.input); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case err := <-exited:
				if err != nil {
					t.Fatalf("exit after Ctrl+C: %v\n%s", err, out.String())
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("Ctrl+C did not end the helper:\n%s", out.String())
			}
			out.waitFor(t, "Not connected.")
			if got := es.claims.Load(); got != tt.claims {
				t.Errorf("claims = %d, want %d", got, tt.claims)
			}
			if strings.Contains(out.String(), wrongSecret) {
				t.Error("the terminal echoed the secret")
			}
			if _, err := io.WriteString(master, "typed afterwards"); err != nil {
				t.Fatal(err)
			}
			out.waitFor(t, "typed afterwards")
		})
	}
}

// waitAfter waits for text past the given offset and returns the offset
// behind it, so a repeated prompt is matched once per step.
func waitAfter(t *testing.T, out *syncBuffer, offset int, text string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if i := strings.Index(out.String()[offset:], text); i >= 0 {
			return offset + i + len(text)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("output never contained %q after offset %d:\n%s", text, offset, out.String())
	return 0
}
