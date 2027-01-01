package lifecycle

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

// @covers AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1
// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.9
func TestSpritesPrepareScriptStaysWithinCommandLimit(t *testing.T) {
	for _, backend := range []spriteBackend{spriteBackendV1, spriteBackendV2} {
		t.Run(string(backend), func(t *testing.T) {
			for _, failScript := range []bool{false, true} {
				name := "success"
				if failScript {
					name = "failure_is_confirmed"
				}
				t.Run(name, func(t *testing.T) {
					api := newSpritesAPIServer(t)
					api.fileStatus = http.StatusCreated
					var uploads [][]byte
					api.execHandler = spriteLauncherExecHandler(t, &uploads, false, failScript)
					executor := newTestSpritesExecutor(nil)
					executor.spriteAPIBaseURL = api.server.URL
					client := sprites.New("fixture-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
					script := `printf '%s|%s' "$SPRITE_MARKER" "$EMPTY_MARKER"; #` + strings.Repeat("x", 20*1024)
					marker := "quoted 'value'\nsecond line"
					var warnings strings.Builder
					result, err := executor.runPrepareScriptWithResult(t.Context(), client.Sprite("fixture"), &ExecutorCreateRequest{
						Metadata: map[string]interface{}{MetadataKeySetupScript: script},
						Env:      map[string]string{"SPRITE_MARKER": marker, "EMPTY_MARKER": "", "1INVALID": "must-not-appear"},
					}, backend, "fixture-token", func(message string) { _, _ = warnings.WriteString(message) })
					require.NoError(t, err)
					require.Equal(t, failScript, result.failed)
					if failScript {
						require.NotNil(t, result.exitCode)
						require.Equal(t, 7, *result.exitCode)
					}
					require.Contains(t, warnings.String(), `Warning: environment variable "1INVALID"`)
					require.NotContains(t, warnings.String(), "must-not-appear")

					api.mu.Lock()
					commands := append([][]string(nil), api.execCommands...)
					fileWrites := append([]spritesFileWrite(nil), api.fileWrites...)
					api.mu.Unlock()
					launcherRuns, confirmations := 0, 0
					for _, args := range commands {
						joined := strings.Join(args, " ")
						for _, arg := range args {
							require.LessOrEqual(t, len([]byte(arg)), 8192, "provider command argument exceeded its limit")
							require.NotContains(t, arg, marker, "environment values must not appear in command arguments")
							require.NotContains(t, arg, "must-not-appear")
						}
						if len(args) == 2 && args[0] == "sh" && strings.HasPrefix(args[1], "/tmp/kandev-launcher-") {
							launcherRuns++
						}
						if strings.Contains(joined, "confirm.sh") {
							confirmations++
						}
					}
					wantConfirmations := 0
					if failScript {
						wantConfirmations = 1
					}
					require.Equal(t, wantConfirmations, confirmations)
					if failScript {
						require.Equal(t, 2, launcherRuns, "required steps should run after the confirmed failure")
					} else {
						require.Equal(t, 1, launcherRuns)
					}

					var launcher []byte
					padding := []byte(strings.Repeat("x", 20*1024))
					if backend == spriteBackendV1 {
						for _, write := range fileWrites {
							if bytes.Contains(write.content, padding) {
								launcher = write.content
								require.Equal(t, "0600", write.mode)
							}
						}
					} else {
						for _, upload := range uploads {
							if payload := bytes.TrimPrefix(upload, []byte(spriteTransferGate+"\n")); bytes.Contains(payload, padding) {
								launcher = payload
							}
						}
					}
					require.Contains(t, string(launcher), string(padding))
					require.Contains(t, string(launcher), `rm -f -- "$0" || exit 125`)
					require.NotContains(t, string(launcher), "must-not-appear")
					launcherPath := filepath.Join(t.TempDir(), "launcher.sh")
					require.NoError(t, os.WriteFile(launcherPath, launcher, 0o600))
					output, runErr := exec.Command("sh", launcherPath).CombinedOutput()
					require.NoError(t, runErr, string(output))
					require.Equal(t, marker+"|", string(output))
					_, statErr := os.Stat(launcherPath)
					require.ErrorIs(t, statErr, os.ErrNotExist)
				})
			}
		})
	}
}

// @covers AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8
func TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps(t *testing.T) {
	for _, backend := range []spriteBackend{spriteBackendV1, spriteBackendV2} {
		t.Run(string(backend), func(t *testing.T) {
			api := newSpritesAPIServer(t)
			api.fileStatus = http.StatusBadRequest
			var uploads [][]byte
			api.execHandler = spriteLauncherExecHandler(t, &uploads, true, false)
			executor := newTestSpritesExecutor(nil)
			executor.spriteAPIBaseURL = api.server.URL
			client := sprites.New("fixture-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())

			_, err := executor.runPrepareScriptWithResult(t.Context(), client.Sprite("fixture"), &ExecutorCreateRequest{
				Metadata: map[string]interface{}{MetadataKeySetupScript: "echo prepare"},
			}, backend, "fixture-token", nil)
			require.Error(t, err)
			require.Contains(t, err.Error(), "script never started")

			api.mu.Lock()
			commands := append([][]string(nil), api.execCommands...)
			api.mu.Unlock()
			for _, args := range commands {
				require.NotContains(t, strings.Join(args, " "), "confirm.sh")
				if len(args) == 2 && args[0] == "sh" && strings.HasPrefix(args[1], "/tmp/kandev-launcher-") {
					t.Fatalf("launcher command ran after upload failure: %v", args)
				}
			}
		})
	}
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.12
func TestSpritesInstructionUploadUsesLibexecRoot(t *testing.T) {
	for _, reconnect := range []bool{false, true} {
		name := "first launch"
		if reconnect {
			name = "reconnect refreshes instructions only"
		}
		t.Run(name, func(t *testing.T) {
			api := newSpritesAPIServer(t)
			api.fileStatus = http.StatusCreated
			var uploads [][]byte
			api.execHandler = spriteLauncherExecHandler(t, &uploads, false, false)
			executor := newTestSpritesExecutor(nil)
			executor.spriteAPIBaseURL = api.server.URL
			client := sprites.New("fixture-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
			manifest := `{"WorkspaceSlug":"workspace","AgentID":"agent","Instructions":[{"Filename":"AGENTS.md","Content":"office rules"}]}`
			if reconnect {
				manifest = `{"Skills":[{"Slug":"review","Content":"skill"}],` + manifest[1:]
			}
			req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
				MetadataKeySkillManifestJSON: manifest,
				MetadataKeySetupScript:       "echo prepare",
			}}

			if reconnect {
				require.NoError(t, executor.stepSetupEnvironment(t.Context(), client.Sprite("fixture"), req, true,
					spriteBackendV1, "fixture-token", "/home/sprite", func(spritesStepKey, PrepareStep) {}))
			} else {
				require.NoError(t, executor.uploadSkillFiles(t.Context(), client.Sprite("fixture"), req, spriteBackendV1, "fixture-token"))
			}

			api.mu.Lock()
			commands := append([][]string(nil), api.execCommands...)
			fileWrites := append([]spritesFileWrite(nil), api.fileWrites...)
			api.mu.Unlock()
			require.Len(t, fileWrites, 1)
			require.Equal(t, "office rules", string(fileWrites[0].content))
			wantPath := "/usr/local/libexec/kandev/runtime/workspace/instructions/agent/AGENTS.md"
			require.True(t, strings.HasPrefix(fileWrites[0].path,
				"/usr/local/libexec/kandev/runtime/workspace/instructions/agent/.kandev-upload-"))
			promoted := false
			for _, command := range commands {
				if len(command) == 2 {
					require.False(t, strings.HasPrefix(command[1], "/tmp/kandev-launcher-"), "prepare must not run")
				}
				for index, arg := range command {
					if arg != spritePromoteScript() || index+2 >= len(command) {
						continue
					}
					require.Equal(t, "/usr/local/libexec", command[index+1])
					require.Equal(t, wantPath, command[index+2])
					promoted = true
				}
			}
			require.True(t, promoted, "instruction upload did not send a verified transfer command")
		})
	}
}

type spriteLauncherExecFailure struct {
	status byte
	output string
}

func spriteLauncherExecHandler(
	t *testing.T,
	uploads *[][]byte,
	failUpload, failPrepare bool,
	failure ...spriteLauncherExecFailure,
) http.Handler {
	t.Helper()
	launcherRuns := 0
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		args := req.URL.Query()["cmd"]
		for _, arg := range args {
			if len([]byte(arg)) > 8192 {
				http.Error(w, "invalid_argv", http.StatusBadRequest)
				return
			}
		}
		conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if err := conn.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture", "tty": false}); err != nil {
			return
		}
		var input []byte
		for {
			frameType, frame, readErr := conn.ReadMessage()
			if readErr != nil {
				return
			}
			if frameType != websocket.BinaryMessage || len(frame) == 0 {
				continue
			}
			if frame[0] == 4 {
				break
			}
			if frame[0] == 0 {
				input = append(input, frame[1:]...)
			}
		}
		joined := strings.Join(args, " ")
		status := byte(0)
		if strings.Contains(joined, `cat > "$temp"`) {
			*uploads = append(*uploads, input)
			if failUpload {
				status = 36
			}
		}
		if len(args) == 2 && args[0] == "sh" && strings.HasPrefix(args[1], "/tmp/kandev-launcher-") {
			launcherRuns++
			if failPrepare && launcherRuns == 1 {
				status = spriteLauncherTestFailure(conn, failure)
			}
		}
		_ = conn.WriteMessage(websocket.BinaryMessage, []byte{3, status})
	})
}

func spriteLauncherTestFailure(conn *websocket.Conn, failure []spriteLauncherExecFailure) byte {
	if len(failure) == 0 {
		return 7
	}
	if failure[0].output != "" {
		output := append([]byte{1}, []byte(failure[0].output)...)
		_ = conn.WriteMessage(websocket.BinaryMessage, output)
	}
	return failure[0].status
}
