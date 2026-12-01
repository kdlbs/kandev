package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const supervisorShutdownHelperEnv = "KANDEV_SUPERVISOR_SHUTDOWN_HELPER"

func TestSupervisorShutdownAdmission(t *testing.T) {
	t.Run("spawn before shutdown is included", func(t *testing.T) {
		supervisor := newSupervisor()
		readyFile := filepath.Join(t.TempDir(), "ready")
		env := append(os.Environ(),
			supervisorShutdownHelperEnv+"=1",
			"KANDEV_SUPERVISOR_SHUTDOWN_READY="+readyFile,
		)
		proc, _, err := startProcess(os.Args[0], []string{"-test.run=^TestSupervisorShutdownHelper$"}, "", env, true, "shutdown-admission", supervisor)
		if err != nil {
			t.Fatalf("start managed child: %v", err)
		}
		t.Cleanup(func() {
			if exited, _ := proc.Exited(); exited {
				return
			}
			result := proc.forceKill("test cleanup")
			if result.err != nil {
				t.Errorf("cleanup managed child: %v", result.err)
			}
		})
		waitForSupervisorShutdownFile(t, readyFile)

		if got := supervisor.shutdown("test"); got != 0 {
			t.Fatalf("shutdown exit code = %d, want 0", got)
		}
		if exited, code := proc.Exited(); !exited || code != 0 {
			t.Fatalf("managed child exit = exited:%v code:%d, want true/0", exited, code)
		}
	})

	for _, shutdown := range []struct {
		name string
		run  func(*processSupervisor)
	}{
		{name: "graceful", run: func(s *processSupervisor) { s.shutdown("test") }},
		{name: "forced", run: func(s *processSupervisor) { s.forceKillAll("test") }},
	} {
		t.Run(shutdown.name+" shutdown before spawn rejects the child", func(t *testing.T) {
			supervisor := newSupervisor()
			shutdown.run(supervisor)

			missingCommand := filepath.Join(t.TempDir(), "must-not-start")
			proc, _, err := startProcess(missingCommand, nil, "", os.Environ(), true, "late-child", supervisor)
			if err == nil || !strings.Contains(err.Error(), "shutting down") {
				t.Fatalf("late process start error = %v, want supervisor shutdown rejection", err)
			}
			if proc != nil {
				t.Fatalf("late process start returned a process after shutdown: %+v", proc)
			}
		})
	}
}

func TestSupervisorShutdownHelper(t *testing.T) {
	if os.Getenv(supervisorShutdownHelperEnv) != "1" {
		return
	}
	supervisor := newSupervisor()
	supervisor.attachSignals()
	readyFile := os.Getenv("KANDEV_SUPERVISOR_SHUTDOWN_READY")
	if err := os.WriteFile(readyFile, []byte("ready"), 0o600); err != nil {
		t.Fatalf("write ready file: %v", err)
	}
	<-make(chan struct{})
}

func waitForSupervisorShutdownFile(t *testing.T, path string) {
	t.Helper()
	for range 3000 {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}
