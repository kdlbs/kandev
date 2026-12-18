package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/agent/executor"
)

const (
	e2eControlledSpritesUploadGateEnv = "KANDEV_E2E_SPRITES_UPLOAD_GATE_DIR"
	e2eControlledSpritesUploadTitle   = "E2E Sprite upload "
)

type e2eControlledSpritesUploadRequest struct {
	TaskID        string `json:"task_id"`
	SessionID     string `json:"session_id"`
	TaskTitle     string `json:"task_title"`
	ExecutorType  string `json:"executor_type"`
	Path          string `json:"path"`
	Mode          string `json:"mode"`
	ContentBytes  int    `json:"content_bytes"`
	ContentSHA256 string `json:"content_sha256"`
}

type e2eControlledSpritesUploadResult struct {
	HTTPStatus int `json:"http_status"`
}

type e2eControlledSpritesExec struct {
	Command  []string `json:"command"`
	ExitCode int      `json:"exit_code"`
}

func (p *LocalPreparer) prepareE2EControlledSpritesUpload(
	ctx context.Context,
	req *EnvPrepareRequest,
	onProgress PrepareProgressCallback,
) (bool, *EnvPrepareResult) {
	gateRoot := strings.TrimSpace(os.Getenv(e2eControlledSpritesUploadGateEnv))
	if gateRoot == "" || req == nil || !strings.HasPrefix(req.TaskTitle, e2eControlledSpritesUploadTitle) {
		return false, nil
	}
	startedAt := time.Now()
	step := beginStep("Uploading agent controller")
	reportProgress(onProgress, step, 0, 1)

	finishFailure := func(err error) (bool, *EnvPrepareResult) {
		completeStepError(&step, err.Error())
		reportProgress(onProgress, step, 0, 1)
		return true, &EnvPrepareResult{
			Success:      false,
			Steps:        []PrepareStep{step},
			ErrorMessage: err.Error(),
			Error:        err,
			Duration:     time.Since(startedAt),
		}
	}

	agentctlPath := filepath.Join(gateRoot, "bin", "agentctl-linux-amd64")
	if info, err := os.Stat(agentctlPath); err != nil || !info.Mode().IsRegular() {
		return finishFailure(fmt.Errorf("controlled Sprite upload fixture helper is missing at %s", agentctlPath))
	}
	if req.TaskID == "" || req.SessionID == "" {
		return finishFailure(errors.New("controlled Sprite upload fixture requires task and session identities"))
	}
	sessionDir := filepath.Join(gateRoot, req.SessionID)
	if filepath.Base(req.SessionID) != req.SessionID {
		return finishFailure(errors.New("controlled Sprite upload fixture received an invalid session identity"))
	}
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		return finishFailure(fmt.Errorf("create controlled Sprite upload evidence directory: %w", err))
	}

	server := httptest.NewServer(e2eControlledSpritesUploadHandler(req, sessionDir))
	defer server.Close()
	client := sprites.New(
		"e2e-controlled-token",
		sprites.WithBaseURL(server.URL),
		sprites.WithDisableControl(),
	)
	resolver := NewAgentctlResolverWithOptions(p.logger, AgentctlResolverOptions{BundleDir: gateRoot})
	spriteExecutor := NewSpritesExecutor(nil, nil, resolver, 0, p.logger)
	if err := spriteExecutor.uploadAgentctl(ctx, ctx, client.Sprite("e2e-controlled-sprite"), nil); err != nil {
		return finishFailure(err)
	}

	completeStepSuccess(&step)
	reportProgress(onProgress, step, 0, 1)
	return true, &EnvPrepareResult{
		Success:  true,
		Steps:    []PrepareStep{step},
		Duration: time.Since(startedAt),
	}
}

func e2eControlledSpritesUploadHandler(
	req *EnvPrepareRequest,
	sessionDir string,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/fs/write"):
			e2eControlledSpritesFilesystemPut(w, r, req, sessionDir)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/exec"):
			e2eControlledSpritesExecutableCheck(w, r, sessionDir)
		default:
			http.NotFound(w, r)
		}
	})
}

func e2eControlledSpritesFilesystemPut(
	w http.ResponseWriter,
	r *http.Request,
	req *EnvPrepareRequest,
	sessionDir string,
) {
	content, err := io.ReadAll(r.Body)
	if err != nil {
		e2eControlledSpritesWriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	digest := sha256.Sum256(content)
	manifest := e2eControlledSpritesUploadRequest{
		TaskID:        req.TaskID,
		SessionID:     req.SessionID,
		TaskTitle:     req.TaskTitle,
		ExecutorType:  string(executor.NameLocal),
		Path:          r.URL.Query().Get("path"),
		Mode:          r.URL.Query().Get("mode"),
		ContentBytes:  len(content),
		ContentSHA256: hex.EncodeToString(digest[:]),
	}
	if err := e2eControlledSpritesWriteJSON(sessionDir, "upload.json", manifest); err != nil {
		e2eControlledSpritesWriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	outcome, err := e2eControlledSpritesAwaitRelease(r.Context(), filepath.Join(sessionDir, "release"))
	if err != nil {
		_ = e2eControlledSpritesWriteJSON(sessionDir, "result.json", e2eControlledSpritesUploadResult{HTTPStatus: http.StatusRequestTimeout})
		e2eControlledSpritesWriteError(w, http.StatusRequestTimeout, "controlled Sprite upload release timed out")
		return
	}
	if outcome == "failure" {
		_ = e2eControlledSpritesWriteJSON(sessionDir, "result.json", e2eControlledSpritesUploadResult{HTTPStatus: http.StatusBadRequest})
		e2eControlledSpritesWriteError(w, http.StatusBadRequest, "fixture upload denied")
		return
	}
	if outcome != "success" {
		_ = e2eControlledSpritesWriteJSON(sessionDir, "result.json", e2eControlledSpritesUploadResult{HTTPStatus: http.StatusBadRequest})
		e2eControlledSpritesWriteError(w, http.StatusBadRequest, "invalid controlled Sprite upload outcome")
		return
	}
	_ = e2eControlledSpritesWriteJSON(sessionDir, "result.json", e2eControlledSpritesUploadResult{HTTPStatus: http.StatusCreated})
	w.WriteHeader(http.StatusCreated)
}

func e2eControlledSpritesExecutableCheck(w http.ResponseWriter, r *http.Request, sessionDir string) {
	command := append([]string(nil), r.URL.Query()["cmd"]...)
	exitCode := 1
	if len(command) == 3 && command[0] == "test" && command[1] == "-x" && command[2] == "/usr/local/bin/agentctl" {
		exitCode = 0
	}
	if err := e2eControlledSpritesWriteJSON(sessionDir, "exec.json", e2eControlledSpritesExec{Command: command, ExitCode: exitCode}); err != nil {
		e2eControlledSpritesWriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.WriteJSON(map[string]any{"type": "exit", "exit_code": exitCode})
}

func e2eControlledSpritesAwaitRelease(ctx context.Context, releasePath string) (string, error) {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
			contents, err := os.ReadFile(releasePath)
			if err == nil {
				return strings.TrimSpace(string(contents)), nil
			}
			if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
	}
}

func e2eControlledSpritesWriteJSON(directory, name string, value any) error {
	contents, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temporaryPath := filepath.Join(directory, name+".tmp")
	finalPath := filepath.Join(directory, name)
	if err := os.WriteFile(temporaryPath, contents, 0o600); err != nil {
		return err
	}
	return os.Rename(temporaryPath, finalPath)
}

func e2eControlledSpritesWriteError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
