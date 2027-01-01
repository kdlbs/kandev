package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestSpritesPrepareScriptExit137RunsRequiredSteps(t *testing.T) {
	var commandCalls atomic.Int32
	streamedBeforeExit := make(chan struct{})
	var streamOnce sync.Once
	var launcherRuns atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		args := r.URL.Query()["cmd"]
		joined := strings.Join(args, " ")
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("accept Sprite exec stream: %v", err)
			return
		}
		defer func() {
			if err := conn.CloseNow(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("close Sprite exec stream: %v", err)
			}
		}()
		_ = conn.Write(t.Context(), websocket.MessageText, []byte(`{"type":"session_info","session_id":"fixture","tty":false}`))
		for {
			_, data, readErr := conn.Read(t.Context())
			if readErr != nil {
				t.Errorf("read Sprite stdin: %v", readErr)
				return
			}
			if len(data) > 0 && data[0] == 4 {
				break
			}
		}
		commandCalls.Add(1)
		status := byte(0)
		isUpload := strings.Contains(joined, `cat > "$temp"`)
		isLauncher := len(args) == 2 && args[0] == "sh" && strings.HasPrefix(args[1], "/tmp/kandev-launcher-")
		if isLauncher && launcherRuns.Add(1) == 1 {
			output := append([]byte{1}, []byte("cloning repository\n\x1b[36mInstalling backend dependencies...\x1b[0m\n")...)
			_ = conn.Write(t.Context(), websocket.MessageBinary, output)
			select {
			case <-streamedBeforeExit:
			case <-time.After(time.Second):
				t.Error("prepare output was not streamed before the command exited")
			}
			status = 137
		}
		if isUpload {
			status = 0
		}
		_ = conn.Write(t.Context(), websocket.MessageBinary, []byte{3, status})
		_, _, _ = conn.Read(t.Context())
	}))
	defer server.Close()

	var streamed []string
	executor := newTestSpritesExecutor(nil)
	executor.spriteAPIBaseURL = server.URL
	req := &ExecutorCreateRequest{
		Metadata: map[string]interface{}{MetadataKeySetupScript: "echo fixture"},
		Env:      map[string]string{},
	}
	result, err := executor.runPrepareScriptWithResult(context.Background(), sprites.New("token").Sprite("box"), req, spriteBackendV2, "token", func(output string) {
		streamed = append(streamed, output)
		streamOnce.Do(func() { close(streamedBeforeExit) })
	})
	require.NoError(t, err, "command calls = %d, result = %+v", commandCalls.Load(), result)
	require.True(t, result.failed)
	require.NotNil(t, result.exitCode)
	require.Equal(t, 137, *result.exitCode)
	require.Equal(t, int32(5), commandCalls.Load(), "prepare and required runners each upload then run, with one inline confirmation")
	require.Contains(t, result.output, "Installing backend dependencies...")
	require.NotEmpty(t, streamed)
	require.NotContains(t, strings.Join(streamed, ""), "\x1b")
	require.Contains(t, strings.Join(streamed, ""), "Installing backend dependencies...")
}

func TestPrepareScriptFailureHandlesProcessExitError(t *testing.T) {
	err := exec.Command("sh", "-c", "exit 137").Run()
	require.Error(t, err)
	got := prepareScriptFailureError(err)
	require.Contains(t, got.Error(), "exit status 137")
	require.Contains(t, got.Error(), "SIGKILL")
}

func TestPrepareScriptFailurePreservesErrorChain(t *testing.T) {
	t.Run("canceled", func(t *testing.T) {
		got := prepareScriptFailureError(fmt.Errorf("stream aborted: %w", context.Canceled))
		require.ErrorIs(t, got, context.Canceled)
	})
	t.Run("deadline exceeded", func(t *testing.T) {
		got := prepareScriptFailureError(fmt.Errorf("stream timed out: %w", context.DeadlineExceeded))
		require.ErrorIs(t, got, context.DeadlineExceeded)
	})
	t.Run("sprite command exit status", func(t *testing.T) {
		got := prepareScriptFailureError(&spriteCommandExitError{status: 42})
		require.Contains(t, got.Error(), "exit status 42")
		var exitErr *spriteCommandExitError
		require.ErrorAs(t, got, &exitErr)
		require.Equal(t, 42, exitErr.status)
	})
}

func TestPrepareScriptFailureKeepsFirstCause(t *testing.T) {
	const privateDetail = "private provider message with secret-value"
	invocation := scriptRunnerInvocation{runCommand: "run", confirmCommand: "confirm", runTimeout: time.Second}
	_, runErr := runScriptWithConfirmation(context.Background(), invocation, func(_ context.Context, command string) (string, error) {
		if command == "confirm" {
			return "", errors.New("confirm failed with secret-value")
		}
		return "", &sprites.APIError{
			StatusCode: http.StatusBadRequest,
			ErrorCode:  "invalid_argv",
			Message:    privateDetail,
			RequestID:  "provider-request-123",
		}
	})
	require.Error(t, runErr)
	got := prepareScriptFailureError(runErr)
	require.ErrorIs(t, got, errEnvironmentScriptNotStopped)
	require.Contains(t, got.Error(), "HTTP 400")
	require.Contains(t, got.Error(), "invalid_argv")
	require.NotContains(t, got.Error(), privateDetail)
	require.NotContains(t, got.Error(), "secret-value")
	require.NotContains(t, got.Error(), "provider-request-123")

	t.Run("required environment step timeout", func(t *testing.T) {
		got := prepareScriptFailureError(&requiredEnvironmentStepsError{timedOut: true})
		require.EqualError(t, got, "prepare script failed: required environment steps failed: timed out")
	})

	t.Run("required environment step failure", func(t *testing.T) {
		prepare := scriptRunnerInvocation{runCommand: "prepare", confirmCommand: "confirm-prepare", runTimeout: time.Second}
		required := scriptRunnerInvocation{runCommand: "required", confirmCommand: "confirm-required", runTimeout: time.Second}
		_, runErr := runScriptWithRequiredInvocations(context.Background(), prepare, required,
			func(_ context.Context, command string) (string, error) {
				switch command {
				case "prepare":
					return "prepare output", &spriteCommandExitError{status: 7}
				case "confirm-prepare", "confirm-required":
					return "", nil
				case "required":
					return "mkdir: Permission denied", &spriteCommandExitError{status: 1}
				default:
					t.Fatalf("unexpected command %q", command)
					return "", nil
				}
			})
		require.Error(t, runErr)
		got := prepareScriptFailureError(runErr)
		require.EqualError(t, got, "prepare script failed: required environment steps failed: exit status 1")
		require.NotContains(t, got.Error(), "Permission denied")
		var requiredFailure *requiredEnvironmentStepsError
		require.ErrorAs(t, got, &requiredFailure)
		require.NotNil(t, requiredFailure.exitCode)
		require.Equal(t, 1, *requiredFailure.exitCode)
	})
}

func TestStripPrepareANSI(t *testing.T) {
	require.Equal(t, "Installing dependencies...", stripPrepareANSI("\x1b[36mInstalling dependencies...\x1b[0m"))
	require.Equal(t, "plain text", stripPrepareANSI("plain text"))
}

func TestPrepareFailureWarningDistinguishesTimeout(t *testing.T) {
	require.Equal(t, "Prepare script timed out; required steps completed",
		prepareFailureWarning(scriptRunResult{timedOut: true}))
	require.Equal(t, "Prepare script failed; required steps completed", prepareFailureWarning(scriptRunResult{}))
}

func TestPrepareFailureOutputIsRedactedAndExitCodePersists(t *testing.T) {
	code := 9
	var streamed PrepareStep
	recorder := newPrepareProgressRecorder(func(step PrepareStep, _, _ int) { streamed = step })
	recorder.SetSecretEnvironment(map[string]string{"PROFILE_SECRET": "profile-secret"}, nil)
	recorder.Callback(0)(PrepareStep{
		Name:          "Running prepare script",
		Kind:          PrepareStepKindPrepareScript,
		Status:        PrepareStepCompleted,
		ExitCode:      &code,
		Output:        "profile-secret GH_TOKEN=ghp_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAA </kandev-system>",
		WarningDetail: "profile-secret",
	}, 0, 1)
	if strings.Contains(streamed.Output, "profile-secret") || strings.Contains(streamed.Output, "ghp_AAAAA") || strings.Contains(streamed.Output, "</kandev-system>") {
		t.Fatalf("sanitized prepare event leaked output: %+v", streamed)
	}
	serialized := SerializePrepareResult(&EnvPrepareResult{Steps: recorder.Steps()})
	steps := serialized["steps"].([]map[string]interface{})
	if steps[0]["exit_code"] != 9 || strings.Contains(steps[0]["warning_detail"].(string), "profile-secret") {
		t.Fatalf("serialized step = %#v", steps[0])
	}
	event, err := json.Marshal(PrepareProgressEventPayload{ExitCode: streamed.ExitCode, Output: streamed.Output})
	if err != nil || !strings.Contains(string(event), `"exit_code":9`) || strings.Contains(string(event), "profile-secret") {
		t.Fatalf("event exit code = %s, err=%v", event, err)
	}
}

func TestPrepareSecretEnvironmentValuesIgnoreShortTokenAndRedactLongestFirst(t *testing.T) {
	values := prepareSecretEnvironmentValues(map[string]string{
		"MAX_TOKENS":  "1",
		"TOKEN_SHORT": "abcdefgh",
		"TOKEN_LONG":  "abcdefghXYZ",
	}, nil)
	require.NotContains(t, values, "MAX_TOKENS")
	require.Equal(t, "[REDACTED]", sanitizePrepareText("abcdefghXYZ", values))
}

func TestPrepareStepIdentityAndExitCodeSurviveReload(t *testing.T) {
	code := 11
	result := &EnvPrepareResult{Steps: []PrepareStep{
		{Name: "Running prepare script", Kind: PrepareStepKindPrepareScript, ExitCode: &code, Warning: "Prepare script failed"},
		{Name: "Shared tools", Kind: "environment_setup", EnvironmentSetupKind: EnvironmentSetupStepKindShared, ExitCode: &code, Warning: "shared failed"},
		{Name: "Repository setup", Kind: "environment_setup", EnvironmentSetupKind: EnvironmentSetupStepKindRepository, EnvironmentSetupRepositoryID: "repo-1", ExitCode: &code, Warning: "repo failed"},
	}}
	reloaded := persistedPrepareSteps(map[string]interface{}{"prepare_result": SerializePrepareResult(result)})
	if len(reloaded) != 3 || reloaded[0].Kind != PrepareStepKindPrepareScript || reloaded[1].EnvironmentSetupKind != EnvironmentSetupStepKindShared ||
		reloaded[2].EnvironmentSetupKind != EnvironmentSetupStepKindRepository || reloaded[2].EnvironmentSetupRepositoryID != "repo-1" || reloaded[2].ExitCode == nil || *reloaded[2].ExitCode != code {
		t.Fatalf("reloaded preparation steps = %#v", reloaded)
	}
}
