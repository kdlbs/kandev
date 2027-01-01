package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type runnerShellPair struct {
	runner  string
	command string
}

func TestScriptRunnerShellContracts(t *testing.T) {
	pairs := []runnerShellPair{{"sh", "bash"}, {"sh", "zsh"}, {"dash", "dash"}}
	for _, pair := range pairs {
		t.Run(pair.runner+"+"+pair.command, func(t *testing.T) {
			runner, runnerErr := exec.LookPath(pair.runner)
			command, commandErr := exec.LookPath(pair.command)
			if runnerErr != nil || commandErr != nil {
				t.Skipf("shell pair %s+%s is unavailable", pair.runner, pair.command)
			}
			testScriptRunnerContracts(t, runner, command)
		})
	}
}

func testScriptRunnerContracts(t *testing.T, runnerShell, commandShell string) {
	t.Run("timeout", func(t *testing.T) {
		root := installRunnerScripts(t)
		log := filepath.Join(root, "timeout.log")
		code, _ := runRunner(t, runnerShell, commandShell, root, "timeout", 1, []string{"-c", writerScript(log) + " wait"}, nil)
		if code != 124 {
			t.Fatalf("exit code = %d, want timeout status 124", code)
		}
		assertRunnerState(t, root, "timeout", true, true)
		assertQuietFile(t, log)
	})

	t.Run("nonzero exit", func(t *testing.T) {
		root := installRunnerScripts(t)
		log := filepath.Join(root, "exit.log")
		script := writerScript(log) + " sleep 1; exit 7"
		code, _ := runRunner(t, runnerShell, commandShell, root, "exit", 20, []string{"-c", script}, nil)
		if code != 7 {
			t.Fatalf("exit code = %d, want 7", code)
		}
		assertRunnerState(t, root, "exit", true, false)
		assertQuietFile(t, log)
	})

	t.Run("nested commands", func(t *testing.T) {
		root := installRunnerScripts(t)
		log := filepath.Join(root, "nested.log")
		inner := writerScript(log) + " sleep 1; exit 3"
		script := "echo deep >/dev/null; " + shellQuote(commandShell) + " -c " + shellQuote(inner) + "; exit 5"
		code, _ := runRunner(t, runnerShell, commandShell, root, "nested", 20, []string{"-c", script}, nil)
		if code != 5 {
			t.Fatalf("exit code = %d, want outer status 5", code)
		}
		assertRunnerState(t, root, "nested", true, false)
		assertQuietFile(t, log)
	})

	t.Run("cancel", func(t *testing.T) {
		root := installRunnerScripts(t)
		log := filepath.Join(root, "cancel.log")
		cmd := runnerCommand(runnerShell, commandShell, root, "cancel", 60, []string{"-c", writerScript(log) + " wait"}, nil)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { stopTestCommand(cmd) })
		if err := waitForFile(filepath.Join(root, "cancel", "process"), 4*time.Second); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatal(err)
		}
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		code := waitExitCode(t, cmd)
		if code != 143 {
			t.Fatalf("exit code = %d, want cancellation status 143", code)
		}
		assertRunnerState(t, root, "cancel", true, false)
		assertQuietFile(t, log)
	})

	t.Run("stdin", func(t *testing.T) {
		root := installRunnerScripts(t)
		code, output := runRunner(t, runnerShell, "cat", root, "stdin", 20, nil, strings.NewReader("hello"))
		if code != 0 || output != "hello" {
			t.Fatalf("runner result = (%d, %q), want (0, hello)", code, output)
		}
		if _, err := os.Stat(filepath.Join(root, "stdin")); !os.IsNotExist(err) {
			t.Fatalf("successful run kept state directory: %v", err)
		}
	})

	t.Run("success keeps detached service", func(t *testing.T) {
		root := installRunnerScripts(t)
		serviceFile := filepath.Join(root, "service")
		pidFile := filepath.Join(root, "service.pid")
		script := "(sleep 1; printf service >" + shellQuote(serviceFile) + ") >/dev/null 2>&1 & echo $! >" + shellQuote(pidFile) + "; exit 0"
		code, _ := runRunner(t, runnerShell, commandShell, root, "service-state", 20, []string{"-c", script}, nil)
		if code != 0 {
			t.Fatalf("exit code = %d, want success", code)
		}
		t.Cleanup(func() { killPIDFile(pidFile) })
		if _, err := os.Stat(filepath.Join(root, "service-state")); !os.IsNotExist(err) {
			t.Fatalf("successful run kept state directory: %v", err)
		}
		time.Sleep(2 * time.Second)
		if data, err := os.ReadFile(serviceFile); err != nil || string(data) != "service" {
			t.Fatalf("detached service result = %q, err=%v", data, err)
		}
	})

	t.Run("missing command", func(t *testing.T) {
		root := installRunnerScripts(t)
		code, _ := runRunner(t, runnerShell, "kandev-command-that-does-not-exist", root, "missing", 20, nil, nil)
		if code != 127 {
			t.Fatalf("exit code = %d, want 127", code)
		}
		assertRunnerState(t, root, "missing", true, false)
	})

	t.Run("confirm orphan", func(t *testing.T) {
		root := installRunnerScripts(t)
		log := filepath.Join(root, "orphan.log")
		cmd := runnerCommand(runnerShell, commandShell, root, "orphan", 60, []string{"-c", writerScript(log) + " wait"}, nil)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { stopTestCommand(cmd) })
		if err := waitForFile(filepath.Join(root, "orphan", "process"), 4*time.Second); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatal(err)
		}
		if err := waitForFile(log, 4*time.Second); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("wait for orphan writer to start: %v", err)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		code, _ := runConfirm(t, runnerShell, root, "orphan")
		if code != 0 {
			t.Fatalf("confirm exit code = %d, want 0", code)
		}
		assertQuietFile(t, log)
		if _, err := os.Stat(filepath.Join(root, "orphan")); !os.IsNotExist(err) {
			t.Fatalf("confirm kept state directory: %v", err)
		}
	})

	t.Run("reused pid", func(t *testing.T) {
		root := installRunnerScripts(t)
		unrelated := exec.Command("sleep", "30")
		if err := unrelated.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { killCommand(unrelated) })
		state := filepath.Join(root, "reused")
		if err := os.Mkdir(state, 0o700); err != nil {
			t.Fatal(err)
		}
		process := fmt.Sprintf("%d\nwrong start\n", unrelated.Process.Pid)
		if err := os.WriteFile(filepath.Join(state, "process"), []byte(process), 0o600); err != nil {
			t.Fatal(err)
		}
		code, _ := runConfirm(t, runnerShell, root, "reused")
		if code != 0 {
			t.Fatalf("confirm exit code = %d, want 0", code)
		}
		if err := unrelated.Process.Signal(syscall.Signal(0)); err != nil {
			t.Fatalf("confirm stopped unrelated process: %v", err)
		}
	})

	t.Run("missing record", func(t *testing.T) {
		root := installRunnerScripts(t)
		code, _ := runConfirm(t, runnerShell, root, "missing-record")
		if code != 3 {
			t.Fatalf("confirm exit code = %d, want 3", code)
		}
	})

	t.Run("early cancel", func(t *testing.T) {
		root := installRunnerScripts(t)
		log := filepath.Join(root, "early.log")
		cmd := runnerCommand(runnerShell, commandShell, root, "early", 60, []string{"-c", writerScript(log) + " wait"}, nil)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { stopTestCommand(cmd) })
		processRecord := filepath.Join(root, "early", "process")
		if err := waitForFile(processRecord, 4*time.Second); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatal(err)
		}
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		code := waitExitCode(t, cmd)
		if code != 143 {
			t.Fatalf("exit code = %d, want cancellation status 143", code)
		}
		if _, err := os.Stat(filepath.Join(root, "early", "stopped")); err != nil {
			t.Fatalf("runner did not confirm the stopped group: %v", err)
		}
		if _, err := os.Stat(log); err == nil {
			assertQuietFile(t, log)
		}
		assertGroupStopped(t, processRecord)
	})
}

func TestScriptRunnerJobControlFallbackRequiresProof(t *testing.T) {
	runners := []struct {
		name           string
		path           string
		wantCode       int
		wantStopped    bool
		wantDiagnostic bool
	}{{name: "dash without job control", path: "/bin/dash", wantCode: 125, wantStopped: true, wantDiagnostic: true}}
	if bash, err := exec.LookPath("bash"); err == nil {
		runners = append(runners, struct {
			name           string
			path           string
			wantCode       int
			wantStopped    bool
			wantDiagnostic bool
		}{name: "bash with job control", path: bash, wantCode: 7, wantStopped: true})
	}
	for _, test := range runners {
		t.Run(test.name, func(t *testing.T) {
			assertScriptRunnerJobControlFallback(t, test)
		})
	}
}

func TestScriptRunnerVerifiesGroupBeforeStartingQuickCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell")
	}
	root := installRunnerScripts(t)
	path := filepath.Join(root, "quick-exit-path")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"awk", "date", "mkdir", "sleep", "tr"} {
		utility, err := exec.LookPath(name)
		if err != nil {
			t.Fatalf("required utility %s: %v", name, err)
		}
		if err := os.Symlink(utility, filepath.Join(path, name)); err != nil {
			t.Fatal(err)
		}
	}
	perl := "/usr/bin/perl"
	if _, err := os.Stat(perl); err != nil {
		t.Skip("system Perl is unavailable")
	}
	if err := os.Symlink(perl, filepath.Join(path, "perl")); err != nil {
		t.Fatal(err)
	}
	ps := "#!/bin/sh\ncase \"$*\" in *pgid=*) printf '99999\\n' ;; *stat=*) if [ -e \"$KDV_TEST_PID_FILE\" ]; then printf 'Z\\n'; elif [ ! -e \"$KDV_TEST_STAT_COUNT\" ]; then printf 1 >\"$KDV_TEST_STAT_COUNT\"; printf 'S\\n'; else printf 2 >\"$KDV_TEST_STAT_COUNT\"; printf 'Z\\n'; fi ;; *) exit 1 ;; esac\n"
	if err := os.WriteFile(filepath.Join(path, "ps"), []byte(ps), 0o700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "unverified-quick-exit")
	pidFile := filepath.Join(root, "quick-exit.pid")
	statCount := filepath.Join(root, "stat-count")
	command := "printf '%s\\n' \"$$\" >" + shellQuote(pidFile) + "; exit 7"
	cmd := exec.Command("/bin/sh", filepath.Join(root, "runner.sh"), state, "5", "/bin/sh", "-c", command)
	cmd.Env = append(os.Environ(), "PATH="+path, "KDV_TEST_PID_FILE="+pidFile, "KDV_TEST_STAT_COUNT="+statCount)
	output, runErr := cmd.CombinedOutput()
	if code := exitCode(runErr); code != 125 {
		t.Fatalf("runner exit code = %d, want unverified-group status 125: %s", code, output)
	}
	if _, err := os.Stat(filepath.Join(state, "stopped")); err != nil {
		t.Fatalf("runner did not confirm the stopped start wrapper: %v", err)
	}
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("script started before its process group was verified: %v", err)
	}
}

func assertScriptRunnerJobControlFallback(t *testing.T, test struct {
	name           string
	path           string
	wantCode       int
	wantStopped    bool
	wantDiagnostic bool
}) {
	t.Helper()
	runner := test.path
	root := installRunnerScripts(t)
	limitedPath := filepath.Join(root, "limited-path")
	if err := os.Mkdir(limitedPath, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"awk", "date", "mkdir", "mkfifo", "ps", "rm", "sleep", "tr"} {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatalf("required utility %s: %v", name, err)
		}
		if err := os.Symlink(path, filepath.Join(limitedPath, name)); err != nil {
			t.Fatal(err)
		}
	}
	state := filepath.Join(root, "no-group")
	called := filepath.Join(root, "called")
	cmd := exec.Command(runner, filepath.Join(root, "runner.sh"), state, "5", "/bin/sh", "-c", "printf ran >"+shellQuote(called)+"; exit 7")
	cmd.Env = append(os.Environ(), "PATH="+limitedPath)
	output, runErr := cmd.CombinedOutput()
	if code := exitCode(runErr); code != test.wantCode {
		t.Fatalf("runner exit code = %d, want %d: %s", code, test.wantCode, output)
	}
	if _, err := os.Stat(filepath.Join(state, "stopped")); (err == nil) != test.wantStopped {
		t.Fatalf("stopped marker exists = %t, want %t (err=%v)", err == nil, test.wantStopped, err)
	}
	if test.wantDiagnostic {
		if strings.TrimSpace(string(output)) != "runner requires setsid, perl, or a shell with job control" {
			t.Fatalf("fallback diagnostic = %q", output)
		}
		if _, err := os.Stat(called); !os.IsNotExist(err) {
			t.Fatalf("command started without process-group proof: %v", err)
		}
	} else if data, err := os.ReadFile(called); err != nil || string(data) != "ran" {
		t.Fatalf("job-control command output = %q, err=%v", data, err)
	}
	confirmCode, confirmOutput := runConfirm(t, runner, root, "no-group")
	if confirmCode != 0 {
		t.Fatalf("confirmation after fallback result = %d: %s", confirmCode, confirmOutput)
	}
}

func TestScriptRunnerInvocationConfirmsBeforeRequiredStep(t *testing.T) {
	for _, test := range []struct {
		name   string
		limit  time.Duration
		script string
		code   int
	}{
		{name: "timeout", limit: time.Second, script: "(trap '' TERM HUP; while :; do printf x >>__LOG__; sleep 0.05; done) & wait", code: 124},
		{name: "nonzero", limit: 10 * time.Second, script: "(trap '' TERM HUP; while :; do printf x >>__LOG__; sleep 0.05; done) & sleep 0.2; exit 9", code: 9},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			checkout := filepath.Join(root, "checkout")
			if err := os.Mkdir(checkout, 0o700); err != nil {
				t.Fatal(err)
			}
			if output, err := exec.Command("git", "init", "-q", checkout).CombinedOutput(); err != nil {
				t.Fatalf("initialize temporary checkout: %v: %s", err, output)
			}
			script := strings.ReplaceAll(test.script, "__LOG__", shellQuote(filepath.Join(checkout, "late.log")))
			invocation, err := buildScriptRunnerInvocation(filepath.Join(root, "runner state"), []string{"/bin/sh", "-c", "cd " + shellQuote(checkout) + "; " + script}, test.limit)
			if err != nil {
				t.Fatal(err)
			}
			result, err := runScriptWithConfirmation(context.Background(), invocation, runShellInvocation)
			if err != nil {
				t.Fatalf("run script with confirmation: %v", err)
			}
			if !result.failed || result.exitCode == nil || *result.exitCode != test.code {
				t.Fatalf("script result = %+v, want failed exit %d", result, test.code)
			}
			required := filepath.Join(checkout, "required-step")
			stubDir := filepath.Join(root, "bin")
			if err := os.Mkdir(stubDir, 0o700); err != nil {
				t.Fatal(err)
			}
			stub := "#!/bin/sh\nprintf required >" + shellQuote(required) + "\n"
			if err := os.WriteFile(filepath.Join(stubDir, "required-step"), []byte(stub), 0o700); err != nil {
				t.Fatal(err)
			}
			command := exec.Command(filepath.Join(stubDir, "required-step"))
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("required step: %v: %s", err, output)
			}
			if data, err := os.ReadFile(required); err != nil || string(data) != "required" {
				t.Fatalf("required step output = %q, err=%v", data, err)
			}
			assertQuietFile(t, filepath.Join(checkout, "late.log"))
		})
	}
}

func TestScriptRunnerInvocationUsesExitStatusOnly(t *testing.T) {
	invocation, err := buildScriptRunnerInvocation(filepath.Join(t.TempDir(), "runner"), []string{"/bin/sh", "-c", "printf timeout; exit 0"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	result, err := runScriptWithConfirmation(context.Background(), invocation, runShellInvocation)
	if err != nil {
		t.Fatalf("successful script returned an error: %v", err)
	}
	if result.failed || result.exitCode != nil || result.output != "timeout" {
		t.Fatalf("script result = %+v, want successful output without recovery", result)
	}
}

func TestScriptRunnerSkipsConfirmationWhenUploadNeverStarted(t *testing.T) {
	invocation := scriptRunnerInvocation{runCommand: "run", confirmCommand: "confirm", runTimeout: time.Second}
	var calls []string
	_, err := runScriptWithConfirmation(context.Background(), invocation, func(_ context.Context, command string) (string, error) {
		calls = append(calls, command)
		return "", &scriptNeverStartedError{cause: errors.New("upload failed")}
	})
	if err == nil || !strings.Contains(err.Error(), "upload failed") {
		t.Fatalf("run error = %v, want the upload failure", err)
	}
	if len(calls) != 1 || calls[0] != "run" {
		t.Fatalf("commands after failed upload = %v, want only the initial run", calls)
	}
}

func TestScriptRunnerOuterDeadlineIsAConfirmedScriptFailure(t *testing.T) {
	invocation := scriptRunnerInvocation{runCommand: "run", confirmCommand: "confirm", runTimeout: 10 * time.Millisecond}
	confirmCalls := 0
	result, err := runScriptWithConfirmation(context.Background(), invocation, func(ctx context.Context, command string) (string, error) {
		if command == "confirm" {
			confirmCalls++
			return "", nil
		}
		<-ctx.Done()
		return "late output", ctx.Err()
	})
	if err != nil {
		t.Fatalf("runScriptWithConfirmation: %v", err)
	}
	if !result.failed || result.exitCode != nil || confirmCalls != 1 || result.output != "late output" {
		t.Fatalf("result=%+v confirmCalls=%d, want confirmed timeout failure", result, confirmCalls)
	}
}

func TestScriptRunnerPreservesCallerUmaskForScript(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "installed-file")
	invocation, err := buildScriptRunnerInvocation(filepath.Join(root, "runner"),
		[]string{"sh", "-c", "umask; : >" + shellQuote(file)}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	result, err := runShellInvocation(context.Background(), "umask 0027; "+invocation.runCommand)
	if err != nil {
		t.Fatalf("run script: %v", err)
	}
	if strings.TrimSpace(result) != "0027" {
		t.Fatalf("script umask = %q, want caller umask 0027", result)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("installed file mode = %o, want 640", got)
	}
}

func TestRequiredStepFailureDoesNotReturnRawOutput(t *testing.T) {
	prepare := scriptRunnerInvocation{runCommand: "prepare", confirmCommand: "confirm-prepare", runTimeout: time.Second}
	required := scriptRunnerInvocation{runCommand: "required", confirmCommand: "confirm-required", runTimeout: time.Second}
	calls := 0
	_, err := runScriptWithRequiredInvocations(context.Background(), prepare, required,
		func(_ context.Context, command string) (string, error) {
			calls++
			switch command {
			case "prepare":
				return "prepare output", &spriteCommandExitError{status: 7}
			case "confirm-prepare":
				return "", nil
			case "required":
				return "GH_TOKEN=secret-token", &spriteCommandExitError{status: 9}
			case "confirm-required":
				return "", nil
			default:
				t.Fatalf("unexpected command %q", command)
				return "", nil
			}
		})
	if err == nil || !strings.Contains(err.Error(), "exit status 9") {
		t.Fatalf("required failure = %v, want exit status 9", err)
	}
	if strings.Contains(err.Error(), "secret-token") || calls != 4 {
		t.Fatalf("required failure leaked output or skipped confirmation: err=%v calls=%d", err, calls)
	}
}

func TestScriptRunnerTimedOutComesOnlyFromConfirmOutput(t *testing.T) {
	for _, tc := range []struct {
		name          string
		confirmOutput string
		wantTimedOut  bool
	}{
		{name: "timeout after shell noise", confirmOutput: "bash: warning: setlocale: LC_ALL: cannot change locale\nkandev-script-timeout\n", wantTimedOut: true},
		{name: "script exit 124", wantTimedOut: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invocation := scriptRunnerInvocation{runCommand: "run", confirmCommand: "confirm", runTimeout: time.Second}
			result, err := runScriptWithConfirmation(context.Background(), invocation,
				func(_ context.Context, command string) (string, error) {
					if command == "confirm" {
						return tc.confirmOutput, nil
					}
					return "script output", &spriteCommandExitError{status: 124}
				})
			if err != nil {
				t.Fatal(err)
			}
			field := reflect.ValueOf(result).FieldByName("timedOut")
			if !field.IsValid() || field.Kind() != reflect.Bool || field.Bool() != tc.wantTimedOut {
				t.Fatalf("result timedOut field = %v, want %t", field, tc.wantTimedOut)
			}
		})
	}
}

func TestScriptRunnerConfirmationSurvivesCancellation(t *testing.T) {
	invocation := scriptRunnerInvocation{runCommand: "run", confirmCommand: "confirm", runTimeout: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	result, err := runScriptWithConfirmation(ctx, invocation, func(ctx context.Context, command string) (string, error) {
		calls++
		if calls == 1 {
			cancel()
			return "script output", context.Canceled
		}
		if command != "confirm" || ctx.Err() != nil {
			t.Fatalf("confirm context = %v, command = %q", ctx.Err(), command)
		}
		return "", nil
	})
	if !errors.Is(err, context.Canceled) || calls != 2 || result.failed {
		t.Fatalf("canceled result = %+v, err=%v, calls=%d", result, err, calls)
	}
}

func TestScriptRunnerUnconfirmedStopsBlockRecovery(t *testing.T) {
	invocation := scriptRunnerInvocation{runCommand: "run", confirmCommand: "confirm", runTimeout: time.Second}
	calls := 0
	result, err := runScriptWithConfirmation(context.Background(), invocation, func(context.Context, string) (string, error) {
		calls++
		if calls == 1 {
			return "", &spriteCommandExitError{status: 7}
		}
		return "", errors.New("confirm transport failed with secret-token")
	})
	var commandErr *spriteCommandExitError
	if !errors.Is(err, errEnvironmentScriptNotStopped) || !errors.As(err, &commandErr) || commandErr.status != 7 ||
		!strings.Contains(err.Error(), "status 7") || strings.Contains(err.Error(), "secret-token") || result.failed || calls != 2 {
		t.Fatalf("unconfirmed result = %+v, err=%v, calls=%d", result, err, calls)
	}
}

func runShellInvocation(ctx context.Context, command string) (string, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func installRunnerScripts(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"common.sh":  scriptRunnerCommon,
		"runner.sh":  scriptRunnerProgram,
		"confirm.sh": scriptRunnerConfirm,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { cleanupRunnerGroups(root) })
	return root
}

func runRunner(t *testing.T, runnerShell, commandShell, root, stateName string, limit int, args []string, stdin io.Reader) (int, string) {
	t.Helper()
	cmd := runnerCommand(runnerShell, commandShell, root, stateName, limit, args, stdin)
	output, err := cmd.CombinedOutput()
	return exitCode(err), string(output)
}

func runnerCommand(runnerShell, commandShell, root, stateName string, limit int, args []string, stdin io.Reader) *exec.Cmd {
	state := filepath.Join(root, stateName)
	command := exec.Command(runnerShell, append([]string{filepath.Join(root, "runner.sh"), state, strconv.Itoa(limit), commandShell}, args...)...)
	command.Dir = root
	command.Stdin = stdin
	return command
}

func runConfirm(t *testing.T, runnerShell, root, stateName string) (int, string) {
	t.Helper()
	cmd := exec.Command(runnerShell, filepath.Join(root, "confirm.sh"), filepath.Join(root, stateName))
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	return exitCode(err), string(output)
}

func writerScript(log string) string {
	pidFile := strings.TrimSuffix(log, ".log") + ".pid"
	return "printf '%s\\n' \"$$\" >" + shellQuote(pidFile) + "; (trap '' TERM HUP; while :; do printf x >>" + shellQuote(log) + "; sleep 0.1; done) &"
}

func assertRunnerState(t *testing.T, root, stateName string, stopped, timedOut bool) {
	t.Helper()
	state := filepath.Join(root, stateName)
	for path, want := range map[string]bool{
		filepath.Join(state, "stopped"): stopped,
		filepath.Join(state, "timeout"): timedOut,
	} {
		_, err := os.Stat(path)
		if got := err == nil; got != want {
			t.Fatalf("state marker %s exists = %t, want %t (err=%v)", path, got, want, err)
		}
	}
}

func assertQuietFile(t *testing.T, path string) {
	t.Helper()
	before, err := os.Stat(path)
	if err != nil || before.Size() == 0 {
		t.Fatalf("writer file size before quiet check = %v, err=%v", fileSize(before), err)
	}
	time.Sleep(time.Second)
	after, err := os.Stat(path)
	if err != nil || after.Size() != before.Size() {
		t.Fatalf("writer changed after stopped: size %d -> %v, err=%v", before.Size(), fileSize(after), err)
	}
}

func assertGroupStopped(t *testing.T, processRecord string) {
	t.Helper()
	data, err := os.ReadFile(processRecord)
	if err != nil {
		t.Fatal(err)
	}
	group, err := strconv.Atoi(strings.SplitN(string(data), "\n", 2)[0])
	if err != nil {
		t.Fatalf("read process group: %v", err)
	}
	for i := 0; i < 20; i++ {
		if runnerTestGroupStopped(group) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("process group %d still has a live member", group)
}

func hasLiveProcessInGroup(output string, group int) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == strconv.Itoa(group) && !strings.HasPrefix(fields[1], "Z") {
			return true
		}
	}
	return false
}

func fileSize(info os.FileInfo) int64 {
	if info == nil {
		return -1
	}
	return info.Size()
}

func waitForFile(path string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return fmt.Errorf("file did not appear before timeout: %s", path)
}

func waitExitCode(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return exitCode(err)
	case <-time.After(8 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		return -1
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

func killPIDFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err == nil && pid > 1 {
		if process, findErr := os.FindProcess(pid); findErr == nil {
			_ = process.Kill()
		}
	}
}

func killCommand(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func stopTestCommand(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil || cmd.ProcessState != nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func cleanupRunnerGroups(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		var pidText string
		switch {
		case entry.IsDir():
			state := filepath.Join(root, entry.Name())
			if _, err := os.Stat(filepath.Join(state, "stopped")); err == nil {
				continue
			}
			data, err := os.ReadFile(filepath.Join(state, "process"))
			if err != nil {
				continue
			}
			pidText = strings.SplitN(string(data), "\n", 2)[0]
		case strings.HasSuffix(entry.Name(), ".pid"):
			data, err := os.ReadFile(filepath.Join(root, entry.Name()))
			if err != nil {
				continue
			}
			pidText = strings.TrimSpace(string(data))
		default:
			continue
		}
		pid, err := strconv.Atoi(pidText)
		if err != nil || pid <= 1 {
			continue
		}
		killRunnerTestGroup(pid)
		for i := 0; i < 20; i++ {
			if runnerTestGroupStopped(pid) {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
}
