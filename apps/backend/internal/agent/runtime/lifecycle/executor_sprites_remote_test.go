package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	spritesutil "github.com/kandev/kandev/internal/sprites"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// spritesAPIServer stands in for the Sprites control-plane REST API. Only the
// plain-HTTP endpoints the executor uses are served; the WebSocket exec channel
// is deliberately out of scope (see the package test notes).
type spritesAPIServer struct {
	mu                     sync.Mutex
	created                []string
	fileWrites             []spritesFileWrite
	fileStatuses           []int
	fileDisconnects        int
	execCommands           [][]string
	requestURLs            []string
	operations             []string
	fileStatus             int
	fileError              string
	execHandler            http.Handler
	getStatus              int
	getBody                string
	createStatus           int
	createDisconnect       bool
	deleteStatus           int
	deleteRequests         []string
	deleted                map[string]bool
	createAfterFirstDelete string
	server                 *httptest.Server
}

type spritesFileWrite struct {
	path    string
	mode    string
	content []byte
}

func newSpritesAPIServer(t *testing.T) *spritesAPIServer {
	t.Helper()
	s := &spritesAPIServer{
		getStatus:    http.StatusOK,
		createStatus: http.StatusCreated,
		getBody:      `{"name":"kandev-abc","id":"sprite-1","status":"running","backend":"sprites_1"}`,
		deleted:      make(map[string]bool),
	}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requestURLs = append(s.requestURLs, r.URL.String())
		s.mu.Unlock()
		s.mu.Lock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/sprites":
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			s.created = append(s.created, body.Name)
			status := s.createStatus
			disconnect := s.createDisconnect
			if status < http.StatusBadRequest && (!disconnect || s.createAfterFirstDelete == "") {
				s.deleted[body.Name] = true
			}
			s.mu.Unlock()
			if disconnect {
				hijacker, ok := w.(http.Hijacker)
				if !ok {
					t.Errorf("Sprite test server does not support connection reset")
					return
				}
				connection, _, err := hijacker.Hijack()
				if err != nil {
					t.Errorf("hijack Sprite create connection: %v", err)
					return
				}
				_ = connection.Close()
				return
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"name":"` + body.Name + `"}`))
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/fs/write"):
			content, _ := io.ReadAll(r.Body)
			s.fileWrites = append(s.fileWrites, spritesFileWrite{
				path: r.URL.Query().Get("path"), mode: r.URL.Query().Get("mode"), content: content,
			})
			s.operations = append(s.operations, "write")
			status, message := s.fileStatus, s.fileError
			disconnect := len(s.fileWrites) <= s.fileDisconnects
			if writeIndex := len(s.fileWrites) - 1; writeIndex < len(s.fileStatuses) {
				status = s.fileStatuses[writeIndex]
			}
			s.mu.Unlock()
			if disconnect {
				hijacker, ok := w.(http.Hijacker)
				if !ok {
					t.Errorf("Sprite test server does not support connection reset")
					return
				}
				connection, _, err := hijacker.Hijack()
				if err != nil {
					t.Errorf("hijack Sprite test connection: %v", err)
					return
				}
				_ = connection.Close()
				return
			}
			if status == 0 {
				status = http.StatusNotFound
			}
			w.WriteHeader(status)
			if message != "" {
				_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
			}
		case (r.Method == http.MethodGet || r.Method == http.MethodPost) && strings.HasSuffix(r.URL.Path, "/exec"):
			handler := s.execHandler
			s.execCommands = append(s.execCommands, append([]string(nil), r.URL.Query()["cmd"]...))
			s.operations = append(s.operations, "exec")
			s.mu.Unlock()
			if handler == nil {
				http.NotFound(w, r)
				return
			}
			handler.ServeHTTP(w, r)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/sprites/"):
			status, body := s.getStatus, s.getBody
			s.mu.Unlock()
			w.WriteHeader(status)
			if status == http.StatusOK {
				_, _ = w.Write([]byte(body))
			}
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/sprites/"):
			name := strings.TrimPrefix(r.URL.Path, "/v1/sprites/")
			s.deleteRequests = append(s.deleteRequests, name)
			s.operations = append(s.operations, "delete")
			status := s.deleteStatus
			if status == 0 {
				if s.deleted[name] {
					status = http.StatusNoContent
					s.deleted[name] = false
				} else {
					status = http.StatusNotFound
				}
			}
			if s.createAfterFirstDelete == name && len(s.deleteRequests) == 1 {
				status = http.StatusNotFound
				// Simulate a create request that committed after the first name-based
				// cleanup check observed that the sandbox was absent.
				s.deleted[name] = true
			}
			s.mu.Unlock()
			w.WriteHeader(status)
		default:
			s.mu.Unlock()
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func TestSpritesCreateInstanceClassifiesControllerUploadFailure(t *testing.T) {
	for _, test := range []struct {
		name              string
		uploadExitCode    int
		probeExitCode     int
		cleanupExitCode   int
		uploadProviderErr bool
		wantReason        string
		wantDetail        string
	}{
		{
			name:           "size verification",
			uploadExitCode: 36,
			wantReason:     models.AgentErrorCauseReasonSpriteControllerSizeMismatch,
			wantDetail:     "The agent controller upload did not match the expected size. Check the Sprite's available storage, then retry.",
		},
		{
			name:           "digest verification",
			uploadExitCode: 37,
			wantReason:     models.AgentErrorCauseReasonSpriteControllerDigestMismatch,
			wantDetail:     "The agent controller checksum did not match after upload. Retry the upload and check Sprite storage and network stability if it repeats.",
		},
		{
			name:          "executable probe",
			probeExitCode: 1,
			wantReason:    models.AgentErrorCauseReasonSpriteControllerProbeFailed,
			wantDetail:    "The agent controller was uploaded, but Sprites could not confirm it is executable. Check the Sprite token's command access and retry.",
		},
		{
			name:            "cleanup failure",
			uploadExitCode:  80,
			cleanupExitCode: 81,
			wantReason:      models.AgentErrorCauseReasonSpriteControllerCleanupFailed,
			wantDetail:      "The agent controller upload failed and temporary files could not be removed. Check Sprite command access before retrying.",
		},
		{
			name:              "provider error is unknown and redacted",
			uploadProviderErr: true,
			wantReason:        models.AgentErrorCauseReasonSpriteControllerUnknown,
			wantDetail:        "The agent controller could not be uploaded to Sprites. Check the Sprite token's command access and retry.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := newSpritesAPIServer(t)
			const instanceID = "abcdef0123456789"
			spriteName := spritesNamePrefix + instanceID[:12]
			api.mu.Lock()
			api.getBody = `{"name":"` + spriteName + `","id":"sprite-1","status":"running","backend":"sprites_2"}`
			api.mu.Unlock()

			bundle := t.TempDir()
			binaryPath := filepath.Join(bundle, "bin", agentctlBinaryName(SSHRemotePlatform{GOOS: "linux", GOARCH: "amd64"}))
			require.NoError(t, os.MkdirAll(filepath.Dir(binaryPath), 0o755))
			require.NoError(t, os.WriteFile(binaryPath, []byte("agentctl provider sentinel"), 0o755))

			api.execHandler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				command := strings.Join(req.URL.Query()["cmd"], " ")
				connection, upgradeErr := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).
					Upgrade(w, req, nil)
				if upgradeErr != nil {
					return
				}
				defer func() { _ = connection.Close() }()
				if err := connection.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture", "tty": false}); err != nil {
					return
				}
				for {
					frameType, frame, readErr := connection.ReadMessage()
					if readErr != nil || frameType != websocket.BinaryMessage || len(frame) == 0 {
						return
					}
					if frame[0] == 4 {
						break
					}
				}
				if strings.Contains(command, spritePreflightScript()) {
					_ = connection.WriteMessage(websocket.BinaryMessage, append([]byte{1}, []byte("/root\n")...))
				}
				exitCode := byte(0)
				switch {
				case strings.Contains(command, spriteUploadScript()):
					if test.uploadProviderErr {
						_ = connection.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","error":"agentctl provider sentinel"}`))
						return
					}
					exitCode = byte(test.uploadExitCode)
				case strings.Contains(command, spriteCleanupScript()):
					exitCode = byte(test.cleanupExitCode)
				case strings.Contains(command, "test -x"):
					exitCode = byte(test.probeExitCode)
				}
				_ = connection.WriteMessage(websocket.BinaryMessage, []byte{3, exitCode})
			})

			executor := newTestSpritesExecutor(nil)
			executor.spriteAPIBaseURL = api.server.URL
			executor.agentctlResolver = NewAgentctlResolverWithOptions(newResolverTestLogger(t), AgentctlResolverOptions{BundleDir: bundle})
			var steps []PrepareStep
			_, err := executor.CreateInstance(t.Context(), &ExecutorCreateRequest{
				InstanceID:   instanceID,
				TaskID:       "task-sprite-upload",
				SessionID:    "session-sprite-upload",
				ExecutorType: string(models.ExecutorTypeSprites),
				Env:          map[string]string{"SPRITES_API_TOKEN": "fixture-token"},
				OnProgress:   func(step PrepareStep, _, _ int) { steps = append(steps, step) },
			})

			require.Error(t, err)
			var failure *BootstrapFailure
			require.ErrorAs(t, err, &failure)
			cause, ok := failure.SafeAgentErrorCause(models.AgentErrorCauseOperationStart)
			require.True(t, ok)
			require.Equal(t, test.wantReason, cause.Reason)
			require.Equal(t, test.wantDetail, failure.SafeDetail())
			require.NotContains(t, err.Error(), "agentctl provider sentinel")
			normalizedCause := models.NormalizeAgentErrorCauses([]models.AgentErrorCause{cause})
			require.Len(t, normalizedCause, 1)
			require.Equal(t, test.wantReason, normalizedCause[0].Reason)
			require.NotContains(t, normalizedCause[0].Detail, "agentctl provider sentinel")
			var uploadStep *PrepareStep
			for index := range steps {
				if steps[index].Name == "Uploading agent controller" && steps[index].Status == PrepareStepFailed {
					uploadStep = &steps[index]
				}
			}
			require.NotNil(t, uploadStep)
			require.Equal(t, failure.SafeDetail(), uploadStep.Error)
			require.NotContains(t, uploadStep.Error, "agentctl provider sentinel")

			manager, eventBus := newPrepareEventsTestManager(t, "profile-sprite-upload-failure")
			recorder := newPrepareProgressRecorder(nil)
			recorder.SeedSteps(steps)
			recorder.preparationID = "preparation-sprite-upload-failure"
			prepareResult := &EnvPrepareResult{Success: true}
			manager.publishLaunchPrepareCompleted(
				&LaunchRequest{TaskID: "task-sprite-upload", SessionID: "session-sprite-upload", ExecutorType: string(models.ExecutorTypeSprites)},
				prepareResult,
				recorder,
				"/workspace",
				false,
				err,
			)
			completed := prepareCompletedPayloads(eventBus)
			require.Len(t, completed, 1)
			require.Equal(t, failure.SafeDetail(), completed[0].ErrorMessage)
			require.Equal(t, failure.SafeDetail(), prepareResult.ErrorMessage)
			completedStep := findPrepareStep(completed[0].Steps, "Uploading agent controller", PrepareStepFailed)
			resultStep := findPrepareStep(prepareResult.Steps, "Uploading agent controller", PrepareStepFailed)
			require.NotNil(t, completedStep)
			require.NotNil(t, resultStep)
			require.Equal(t, failure.SafeDetail(), completedStep.Error)
			require.Equal(t, failure.SafeDetail(), resultStep.Error)
			require.Empty(t, completedStep.Output)
			require.Empty(t, resultStep.Output)
			require.NotContains(t, completed[0].ErrorMessage, "agentctl provider sentinel")
			encoded, marshalErr := json.Marshal(completed[0])
			require.NoError(t, marshalErr)
			require.NotContains(t, string(encoded), "agentctl provider sentinel")

			api.mu.Lock()
			created := append([]string(nil), api.created...)
			operations := append([]string(nil), api.operations...)
			api.mu.Unlock()
			require.Len(t, created, 1, "the failure scenario should create one disposable Sprite")
			require.NotEmpty(t, operations)
			require.Equal(
				t,
				"delete",
				operations[len(operations)-1],
				"failed provisioning must remove the disposable Sprite",
			)
		})
	}
}

func findPrepareStep(steps []PrepareStep, name string, status PrepareStepStatus) *PrepareStep {
	for index := range steps {
		if steps[index].Name == name && steps[index].Status == status {
			return &steps[index]
		}
	}
	return nil
}

func (s *spritesAPIServer) client() *sprites.Client {
	return sprites.NewClient(s.server.URL, "test-token")
}

func TestSpritesExecutorStaticSurface(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	if exec.Name() != executor.NameSprites {
		t.Fatalf("Name() = %q", exec.Name())
	}
	if err := exec.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck = %v, want nil", err)
	}
	if !exec.RequiresCloneURL() {
		t.Fatal("sprites clone the repository inside the sandbox")
	}
	if exec.ShouldApplyPreferredShell() {
		t.Fatal("the host shell must not be applied to a cloud sandbox")
	}
	if !exec.IsAlwaysResumable() {
		t.Fatal("sprite sandboxes are always resumable")
	}
	if exec.GetInteractiveRunner() != nil {
		t.Fatal("sprites have no host-side interactive runner")
	}
	instances, err := exec.RecoverInstances(context.Background(), nil)
	if err != nil || instances != nil {
		t.Fatalf("RecoverInstances() = %v, %v", instances, err)
	}
	if err := exec.ResumeRemoteInstance(context.Background(), &ExecutorCreateRequest{}); err != nil {
		t.Fatalf("ResumeRemoteInstance = %v, want nil", err)
	}
	if err := exec.ResumeRemoteInstance(context.Background(), nil); err == nil {
		t.Fatal("a nil request must be rejected")
	}
}

func TestSpritesExecutorCreateSprite(t *testing.T) {
	api := newSpritesAPIServer(t)
	exec := newTestSpritesExecutor(nil)

	sprite, err := exec.createSprite(context.Background(), api.client(), "token", "kandev-abc123456789", nil)
	if err != nil {
		t.Fatalf("createSprite: %v", err)
	}
	if sprite == nil {
		t.Fatal("createSprite returned no sprite")
	}
	api.mu.Lock()
	created := append([]string(nil), api.created...)
	api.mu.Unlock()
	if len(created) != 1 || created[0] != "kandev-abc123456789" {
		t.Fatalf("created sprites = %v", created)
	}

	t.Run("API failure is wrapped", func(t *testing.T) {
		api.mu.Lock()
		api.createStatus = http.StatusInternalServerError
		api.mu.Unlock()
		_, err := exec.createSprite(context.Background(), api.client(), "token", "kandev-fail", nil)
		if err == nil || !strings.Contains(err.Error(), "failed to create sprite") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestSpritesExecutorReconnectSprite(t *testing.T) {
	api := newSpritesAPIServer(t)
	exec := newTestSpritesExecutor(nil)

	sprite, err := exec.reconnectSprite(context.Background(), api.client(), "kandev-abc")
	if err != nil {
		t.Fatalf("reconnectSprite: %v", err)
	}
	if sprite.Status != "running" {
		t.Fatalf("sprite status = %q", sprite.Status)
	}

	t.Run("a missing sandbox is classified as not-found", func(t *testing.T) {
		api.mu.Lock()
		api.getStatus = http.StatusNotFound
		api.mu.Unlock()
		_, err := exec.reconnectSprite(context.Background(), api.client(), "kandev-gone")
		if !errors.Is(err, spritesutil.ErrSpriteNotFound) {
			t.Fatalf("error = %v, want ErrSpriteNotFound so CreateInstance can reprovision", err)
		}
	})
}

func TestSpritesExecutorStepCreateSpriteReportsProgress(t *testing.T) {
	api := newSpritesAPIServer(t)
	exec := newTestSpritesExecutor(nil)

	t.Run("fresh provisioning", func(t *testing.T) {
		var steps []PrepareStep
		report := newSpritesStepReporter(func(step PrepareStep, _, _ int) {
			steps = append(steps, step)
		}, newSpritesProgressPlan(false))

		_, err := exec.stepCreateSprite(context.Background(), api.client(), "token", "kandev-abc", nil, false, report)
		if err != nil {
			t.Fatalf("stepCreateSprite: %v", err)
		}
		if len(steps) != 2 || steps[0].Name != "Creating cloud sandbox" {
			t.Fatalf("steps = %+v", steps)
		}
		if steps[1].Status != PrepareStepCompleted {
			t.Fatalf("final step = %+v", steps[1])
		}
	})

	t.Run("reconnect names the step differently", func(t *testing.T) {
		var steps []PrepareStep
		report := newSpritesStepReporter(func(step PrepareStep, _, _ int) {
			steps = append(steps, step)
		}, newSpritesProgressPlan(true))

		_, err := exec.stepCreateSprite(context.Background(), api.client(), "token", "kandev-abc", nil, true, report)
		if err != nil {
			t.Fatalf("stepCreateSprite: %v", err)
		}
		if steps[0].Name != "Reconnecting cloud sandbox" {
			t.Fatalf("step name = %q", steps[0].Name)
		}
	})

	t.Run("failure is reported on the step", func(t *testing.T) {
		api.mu.Lock()
		api.getStatus = http.StatusNotFound
		api.mu.Unlock()
		var steps []PrepareStep
		report := newSpritesStepReporter(func(step PrepareStep, _, _ int) {
			steps = append(steps, step)
		}, newSpritesProgressPlan(true))

		_, err := exec.stepCreateSprite(context.Background(), api.client(), "token", "kandev-gone", nil, true, report)
		if err == nil {
			t.Fatal("expected the reconnect to fail")
		}
		last := steps[len(steps)-1]
		if last.Status != PrepareStepFailed || last.Error == "" {
			t.Fatalf("final step = %+v, want a failed step carrying the error", last)
		}
	})
}

func TestSpritesResolveSpriteName(t *testing.T) {
	exec := newTestSpritesExecutor(nil)

	t.Run("fresh launches derive the name from the instance ID", func(t *testing.T) {
		got := exec.resolveSpriteName(&ExecutorCreateRequest{InstanceID: "0123456789abcdef"}, false)
		if got != "kandev-0123456789ab" {
			t.Fatalf("sprite name = %q, want the 12-char instance prefix", got)
		}
	})

	t.Run("reconnect prefers the recorded sprite name", func(t *testing.T) {
		got := exec.resolveSpriteName(&ExecutorCreateRequest{
			InstanceID: "0123456789abcdef",
			Metadata:   map[string]interface{}{MetadataKeySpriteName: "kandev-existing"},
		}, true)
		if got != "kandev-existing" {
			t.Fatalf("sprite name = %q", got)
		}
	})

	t.Run("reconnect without a recorded name falls back to the previous execution", func(t *testing.T) {
		got := exec.resolveSpriteName(&ExecutorCreateRequest{
			InstanceID:          "0123456789abcdef",
			PreviousExecutionID: "fedcba9876543210",
		}, true)
		if got != "kandev-fedcba987654" {
			t.Fatalf("sprite name = %q", got)
		}
		short := exec.resolveSpriteName(&ExecutorCreateRequest{PreviousExecutionID: "short"}, true)
		if short != "kandev-short" {
			t.Fatalf("sprite name = %q", short)
		}
	})
}

func TestSpritesShouldReconnect(t *testing.T) {
	if spritesShouldReconnect(nil) {
		t.Fatal("a nil request must not reconnect")
	}
	if spritesShouldReconnect(&ExecutorCreateRequest{}) {
		t.Fatal("a fresh request must not reconnect")
	}
	if !spritesShouldReconnect(&ExecutorCreateRequest{PreviousExecutionID: "prev"}) {
		t.Fatal("a previous execution implies reconnect")
	}
	if !spritesShouldReconnect(&ExecutorCreateRequest{
		Metadata: map[string]interface{}{MetadataKeySpriteName: "kandev-x"},
	}) {
		t.Fatal("a recorded sprite name implies reconnect")
	}
}

func TestSpritesAgentInstanceID(t *testing.T) {
	if got := spritesAgentInstanceID(nil); got != "" {
		t.Fatalf("nil request = %q", got)
	}
	if got := spritesAgentInstanceID(&ExecutorCreateRequest{InstanceID: "cur", PreviousExecutionID: "prev"}); got != "cur" {
		t.Fatalf("instance id = %q, want the current instance", got)
	}
	if got := spritesAgentInstanceID(&ExecutorCreateRequest{PreviousExecutionID: "prev"}); got != "prev" {
		t.Fatalf("instance id = %q", got)
	}
}

func TestSpritesFallbackToFreshSandboxRewritesThePlan(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	plan := newSpritesProgressPlan(true)
	var steps []PrepareStep
	var totals []int
	report := newSpritesStepReporter(func(step PrepareStep, _, total int) {
		steps = append(steps, step)
		totals = append(totals, total)
	}, plan)

	newName := exec.fallbackToFreshSandbox(&ExecutorCreateRequest{
		InstanceID: "0123456789abcdef",
		Metadata:   map[string]interface{}{MetadataKeyWorktreeBranch: "feature/task-1"},
	}, plan, report, "kandev-old")

	if newName != "kandev-0123456789ab" {
		t.Fatalf("new sprite name = %q", newName)
	}
	if plan.total() != 7 {
		t.Fatalf("plan total = %d, want the full fresh-provision plan", plan.total())
	}
	if !plan.has(spriteStepUploadAgentctl) || !plan.has(spriteStepApplyNetworkPolicy) {
		t.Fatal("the fresh plan must include the setup and network-policy steps")
	}
	if len(steps) != 1 {
		t.Fatalf("steps = %+v, want one explanatory notice", steps)
	}
	notice := steps[0]
	if notice.Name != "Reconnecting cloud sandbox" || notice.Status != PrepareStepSkipped {
		t.Fatalf("notice = %+v", notice)
	}
	if notice.Warning == "" || !strings.Contains(notice.WarningDetail, "kandev-old") ||
		!strings.Contains(notice.WarningDetail, newName) {
		t.Fatalf("notice must explain the swap: %+v", notice)
	}
	if !strings.Contains(notice.WarningDetail, "feature/task-1") {
		t.Fatalf("notice must name the branch: %q", notice.WarningDetail)
	}
	if totals[0] != 7 {
		t.Fatalf("reported total = %d, want the replaced plan's total", totals[0])
	}
}

func TestSpritesFallbackToFreshSandboxUsesBaseBranchAndPlaceholder(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	plan := newSpritesProgressPlan(true)
	var steps []PrepareStep
	report := newSpritesStepReporter(func(step PrepareStep, _, _ int) { steps = append(steps, step) }, plan)

	exec.fallbackToFreshSandbox(&ExecutorCreateRequest{
		InstanceID: "0123456789abcdef",
		Metadata:   map[string]interface{}{MetadataKeyBaseBranch: "main"},
	}, plan, report, "kandev-old")
	if !strings.Contains(steps[0].WarningDetail, "main") {
		t.Fatalf("detail = %q, want the base branch when no worktree branch is set", steps[0].WarningDetail)
	}

	if got := branchOrPlaceholder(""); got != "(unknown)" {
		t.Fatalf("branchOrPlaceholder(\"\") = %q", got)
	}
	if got := branchOrPlaceholder("dev"); got != "dev" {
		t.Fatalf("branchOrPlaceholder(\"dev\") = %q", got)
	}
}

func TestSpritesBuildInstanceResult(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	createdAt := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	sprite := &sprites.Sprite{Status: "  running  ", CreatedAt: createdAt}

	instance := exec.buildInstanceResult(&ExecutorCreateRequest{
		InstanceID: "instance-1", TaskID: "task-1", SessionID: "session-1",
	}, "kandev-abc", spriteBackendV1, sprite, 51234, &agentctl.CreateInstanceResponse{ID: "instance-1", Port: 8765, ScopedMCPRoutes: true}, true)

	if instance.InstanceID != "instance-1" || instance.TaskID != "task-1" || instance.SessionID != "session-1" {
		t.Fatalf("identity = %+v", instance)
	}
	if instance.RuntimeName != executor.NameSprites {
		t.Fatalf("RuntimeName = %q", instance.RuntimeName)
	}
	if instance.WorkspacePath != spritesWorkspacePath {
		t.Fatalf("WorkspacePath = %q", instance.WorkspacePath)
	}
	if instance.AuthToken != "" {
		t.Fatalf("AuthToken = %q; sprites are isolated VMs and use no agentctl token", instance.AuthToken)
	}
	if instance.Metadata[MetadataKeySpriteName] != "kandev-abc" {
		t.Fatalf("sprite name metadata = %v", instance.Metadata[MetadataKeySpriteName])
	}
	if instance.Metadata[MetadataKeySpriteBackend] != string(spriteBackendV1) {
		t.Fatalf("sprite backend metadata = %v", instance.Metadata[MetadataKeySpriteBackend])
	}
	if instance.Metadata[MetadataKeySpriteState] != "running" {
		t.Fatalf("sprite state metadata = %v, want it trimmed", instance.Metadata[MetadataKeySpriteState])
	}
	if instance.Metadata[MetadataKeySpriteCreatedAt] != createdAt {
		t.Fatalf("created-at metadata = %v", instance.Metadata[MetadataKeySpriteCreatedAt])
	}
	if instance.Metadata[MetadataKeyLocalPort] != 51234 {
		t.Fatalf("local port metadata = %v", instance.Metadata[MetadataKeyLocalPort])
	}
	if instance.Metadata["reuse_existing_process"] != true || instance.Metadata[MetadataKeyIsRemote] != true {
		t.Fatalf("metadata = %+v", instance.Metadata)
	}
	if instance.Client == nil {
		t.Fatal("instance must carry an agentctl client on the forwarded local port")
	}
}

func TestSpriteCreateInstanceRequestMapsEveryField(t *testing.T) {
	autoApprove := false
	req := &ExecutorCreateRequest{
		InstanceID:                     "instance-1",
		TaskID:                         "task-1",
		SessionID:                      "session-1",
		Protocol:                       "acp",
		McpMode:                        "task",
		McpProviders:                   []string{"github"},
		AutoApprovePermissions:         true,
		AutoApprovePermissionsOverride: &autoApprove,
		AgentConfig: &fakeRuntimeAgent{
			MockAgent: agents.NewMockAgent(), id: "codex",
			requiresKill: true, stripEnv: []string{"NODE_OPTIONS"},
		},
		Env:      map[string]string{"OPENAI_API_KEY": "sk-1"},
		Metadata: map[string]interface{}{MetadataKeyBaseBranches: map[string]string{"": "main"}},
	}

	got := agentctlInstanceRequest(req, spritesWorkspacePath)

	if got.ID != "instance-1" || got.WorkspacePath != spritesWorkspacePath {
		t.Fatalf("request = %+v", got)
	}
	if got.AgentType != "codex" || !got.RequiresProcessKill {
		t.Fatalf("agent fields = %+v", got)
	}
	if !equalStrings(got.StripEnv, []string{"NODE_OPTIONS", "SPRITES_API_TOKEN"}) {
		t.Fatalf("StripEnv = %v", got.StripEnv)
	}
	if got.AutoApprovePermissions == nil || *got.AutoApprovePermissions {
		t.Fatalf("AutoApprovePermissions = %v, want the explicit profile override to win", got.AutoApprovePermissions)
	}
	if got.BaseBranches[""] != "main" {
		t.Fatalf("BaseBranches = %+v", got.BaseBranches)
	}
	// Unlike SSH, the sandbox is isolated so the full env is forwarded.
	if got.Env["OPENAI_API_KEY"] != "sk-1" {
		t.Fatalf("Env = %+v", got.Env)
	}
	req.Env["MUTATED"] = "after"
	if _, leaked := got.Env["MUTATED"]; leaked {
		t.Fatalf("the request env must be cloned, not aliased: %+v", got.Env)
	}
}

func TestAgentAndRuntimeFieldsFromRequest(t *testing.T) {
	if got := agentTypeFromReq(&ExecutorCreateRequest{}); got != "" {
		t.Fatalf("agent type = %q", got)
	}
	if got := agentTypeFromReq(&ExecutorCreateRequest{AgentConfig: newFakeIdentityAgent("codex")}); got != "codex" {
		t.Fatalf("agent type = %q", got)
	}

	if requiresProcessKillFromReq(nil) || requiresProcessKillFromReq(&ExecutorCreateRequest{}) {
		t.Fatal("missing agent config must not require a process kill")
	}
	if stripEnvFromReq(nil) != nil || stripEnvFromReq(&ExecutorCreateRequest{}) != nil {
		t.Fatal("missing agent config must yield no strip list")
	}
	req := &ExecutorCreateRequest{AgentConfig: &fakeRuntimeAgent{
		MockAgent: agents.NewMockAgent(), id: "opencode",
		requiresKill: true, stripEnv: []string{"NODE_OPTIONS"},
	}}
	if !requiresProcessKillFromReq(req) {
		t.Fatal("the agent runtime config must be honoured")
	}
	if !equalStrings(stripEnvFromReq(req), []string{"NODE_OPTIONS"}) {
		t.Fatalf("strip env = %v", stripEnvFromReq(req))
	}
}

// fakeReconnectControl records the reconnect delete/create sequence.
type fakeReconnectControl struct {
	deleted   []string
	created   int
	deleteErr error
	createErr error
	port      int
}

func (c *fakeReconnectControl) Delete(_ context.Context, instanceID string) error {
	c.deleted = append(c.deleted, instanceID)
	return c.deleteErr
}

func (c *fakeReconnectControl) Create(_ context.Context, req *ExecutorCreateRequest) (*agentctl.CreateInstanceResponse, error) {
	c.created++
	if c.createErr != nil {
		return nil, c.createErr
	}
	return &agentctl.CreateInstanceResponse{ID: req.InstanceID, Port: c.port, ScopedMCPRoutes: true}, nil
}

func TestReplaceSpriteReconnectInstance(t *testing.T) {
	t.Run("deletes before creating", func(t *testing.T) {
		control := &fakeReconnectControl{port: 8123}
		response, err := replaceSpriteReconnectInstance(context.Background(), control,
			&ExecutorCreateRequest{InstanceID: "instance-1"}, "instance-1")
		if err != nil {
			t.Fatalf("replaceSpriteReconnectInstance: %v", err)
		}
		if response.Port != 8123 || !response.ScopedMCPRoutes {
			t.Fatalf("response = %+v", response)
		}
		if len(control.deleted) != 1 || control.deleted[0] != "instance-1" || control.created != 1 {
			t.Fatalf("control = %+v", control)
		}
	})

	t.Run("a failed delete skips the create", func(t *testing.T) {
		wantErr := errors.New("delete failed")
		control := &fakeReconnectControl{deleteErr: wantErr}
		_, err := replaceSpriteReconnectInstance(context.Background(), control,
			&ExecutorCreateRequest{}, "instance-1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("error = %v", err)
		}
		if control.created != 0 {
			t.Fatal("a failed delete must not be followed by a create")
		}
	})

	t.Run("a failed create bubbles up", func(t *testing.T) {
		wantErr := errors.New("create failed")
		control := &fakeReconnectControl{createErr: wantErr}
		_, err := replaceSpriteReconnectInstance(context.Background(), control,
			&ExecutorCreateRequest{}, "instance-1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestSpritesExecutorStopInstanceEarlyReturns(t *testing.T) {
	t.Run("nil instance", func(t *testing.T) {
		if err := newTestSpritesExecutor(nil).StopInstance(context.Background(), nil, false); err != nil {
			t.Fatalf("StopInstance(nil): %v", err)
		}
	})

	t.Run("no sprite name recorded", func(t *testing.T) {
		exec := newTestSpritesExecutor(nil)
		if err := exec.StopInstance(context.Background(), &ExecutorInstance{InstanceID: "i"}, false); err != nil {
			t.Fatalf("StopInstance: %v", err)
		}
	})

	t.Run("a non-terminal stop preserves the sandbox and drops the proxy", func(t *testing.T) {
		exec := newTestSpritesExecutor(nil)
		cancelled := false
		exec.proxies["i"] = &SpritesProxySession{
			spriteName: "kandev-abc",
			cancel:     func() { cancelled = true },
		}
		exec.tokens["i"] = "token"

		err := exec.StopInstance(context.Background(), &ExecutorInstance{
			InstanceID: "i",
			StopReason: "stopped via API",
			Metadata:   map[string]interface{}{MetadataKeySpriteName: "kandev-abc"},
		}, false)
		if err != nil {
			t.Fatalf("StopInstance: %v", err)
		}
		if !cancelled {
			t.Fatal("the local proxy session must be torn down on every stop")
		}
		if _, tracked := exec.proxies["i"]; tracked {
			t.Fatal("the proxy must be dropped from the map")
		}
		if exec.tokens["i"] != "token" {
			t.Fatal("a preserved sandbox must keep its cached token for resume")
		}
	})

	t.Run("a terminal stop without a token cannot destroy and says so", func(t *testing.T) {
		exec := newTestSpritesExecutor(nil)
		err := exec.StopInstance(context.Background(), &ExecutorInstance{
			InstanceID: "i",
			StopReason: StopReasonTaskDeleted,
			Metadata:   map[string]interface{}{MetadataKeySpriteName: "kandev-abc"},
		}, false)
		if err == nil || !strings.Contains(err.Error(), "no API token") {
			t.Fatalf("StopInstance without a token error = %v, want missing token error", err)
		}
	})
}

func TestSpritesExecutorGetRemoteStatusWithoutAToken(t *testing.T) {
	exec := newTestSpritesExecutor(nil)

	t.Run("nil instance", func(t *testing.T) {
		if _, err := exec.GetRemoteStatus(context.Background(), nil); err == nil {
			t.Fatal("expected an error for a nil instance")
		}
	})

	t.Run("no sprite name yields unknown", func(t *testing.T) {
		status, err := exec.GetRemoteStatus(context.Background(), &ExecutorInstance{InstanceID: "i"})
		if err != nil {
			t.Fatalf("GetRemoteStatus: %v", err)
		}
		if status.State != "unknown" || status.RuntimeName != executor.NameSprites {
			t.Fatalf("status = %+v", status)
		}
		if status.LastCheckedAt.IsZero() {
			t.Fatal("LastCheckedAt must be stamped")
		}
	})

	t.Run("no resolvable token yields unknown but names the sandbox", func(t *testing.T) {
		status, err := exec.GetRemoteStatus(context.Background(), &ExecutorInstance{
			InstanceID: "i",
			Metadata:   map[string]interface{}{MetadataKeySpriteName: "  kandev-abc  "},
		})
		if err != nil {
			t.Fatalf("GetRemoteStatus: %v", err)
		}
		if status.State != "unknown" || status.RemoteName != "kandev-abc" {
			t.Fatalf("status = %+v", status)
		}
	})
}

func TestSpritesExecutorCleanupOnFailure(t *testing.T) {
	t.Run("nil sprite is a no-op", func(t *testing.T) {
		newTestSpritesExecutor(nil).cleanupOnFailure(context.Background(), nil, "i", true)
	})

	t.Run("reconnect flow preserves the sandbox but drops local state", func(t *testing.T) {
		exec := newTestSpritesExecutor(nil)
		cancelled := false
		exec.proxies["i"] = &SpritesProxySession{cancel: func() { cancelled = true }}
		exec.tokens["i"] = "token"

		exec.cleanupOnFailure(context.Background(), &sprites.Sprite{}, "i", false)

		if !cancelled {
			t.Fatal("the proxy session must be cancelled")
		}
		if _, tracked := exec.proxies["i"]; tracked {
			t.Fatal("the proxy must be dropped")
		}
		if _, tracked := exec.tokens["i"]; tracked {
			t.Fatal("the cached token must be dropped")
		}
	})

	t.Run("failed delete is bounded and ignores caller cancellation", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.deleteStatus = http.StatusInternalServerError
		exec := newTestSpritesExecutor(nil)
		exec.spriteAPIBaseURL = api.server.URL
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := exec.cleanupOnFailure(ctx, api.client().Sprite("kandev-exact"), "i", true)
		if err == nil {
			t.Fatal("cleanup should report an unconfirmed delete")
		}
		api.mu.Lock()
		deletes := append([]string(nil), api.deleteRequests...)
		api.mu.Unlock()
		if len(deletes) != 3 {
			t.Fatalf("delete requests = %d, want three attempts", len(deletes))
		}
		for _, name := range deletes {
			if name != "kandev-exact" {
				t.Fatalf("delete targeted %q, want exact sandbox name", name)
			}
		}
	})
}

func TestSpritesAmbiguousCreateDeletesSandbox(t *testing.T) {
	for _, test := range []struct {
		name                   string
		createAfterFirstDelete bool
	}{
		{name: "create committed before response was dropped"},
		{name: "create committed after first delete", createAfterFirstDelete: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := newSpritesAPIServer(t)
			api.createDisconnect = true
			exec := newTestSpritesExecutor(nil)
			exec.spriteAPIBaseURL = api.server.URL
			const sandbox = "kandev-exact-attempt"
			if test.createAfterFirstDelete {
				api.createAfterFirstDelete = sandbox
			}
			var steps []PrepareStep
			exec.tokens["instance"] = "cached-token"
			sprite, err := exec.stepCreateSprite(context.Background(), exec.newSpritesClient("test-token"), "test-token", sandbox, nil, false,
				func(_ spritesStepKey, step PrepareStep) { steps = append(steps, step) })
			if err == nil || sprite != nil {
				t.Fatalf("stepCreateSprite() = (%v, %v), want an ambiguous create error", sprite, err)
			}
			api.mu.Lock()
			deletes := append([]string(nil), api.deleteRequests...)
			remaining := api.deleted[sandbox]
			api.mu.Unlock()
			if remaining {
				t.Fatalf("sandbox %q remains after cleanup", sandbox)
			}
			if len(deletes) == 0 {
				t.Fatal("ambiguous create did not trigger delete by name")
			}
			for _, name := range deletes {
				if name != sandbox {
					t.Fatalf("delete targeted %q, want exact sandbox name %q", name, sandbox)
				}
			}
			if test.createAfterFirstDelete && len(deletes) < 2 {
				t.Fatalf("late create was not checked after the first delete: %v", deletes)
			}
			if len(steps) < 2 {
				t.Fatalf("create step progress updates = %d, want start and completion", len(steps))
			}
			_ = exec.cleanupOnFailure(context.Background(), sprite, "instance", true)
			if _, ok := exec.tokens["instance"]; ok {
				t.Fatal("cached token was not dropped after failed create")
			}
		})
	}

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity} {
		t.Run(fmt.Sprintf("HTTP %d refusal does not delete", status), func(t *testing.T) {
			api := newSpritesAPIServer(t)
			api.createStatus = status
			exec := newTestSpritesExecutor(nil)
			exec.spriteAPIBaseURL = api.server.URL
			_, err := exec.stepCreateSprite(context.Background(), exec.newSpritesClient("test-token"), "test-token", "kandev-refused", nil, false,
				func(spritesStepKey, PrepareStep) {})
			if err == nil {
				t.Fatal("create should return the provider refusal")
			}
			api.mu.Lock()
			deletes := len(api.deleteRequests)
			api.mu.Unlock()
			if deletes != 0 {
				t.Fatalf("delete requests = %d, want none for definite refusal", deletes)
			}
		})
	}

	t.Run("unconfirmed cleanup names the remaining sandbox", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.getStatus = http.StatusInternalServerError
		api.deleteStatus = http.StatusInternalServerError
		exec := newTestSpritesExecutor(nil)
		exec.spriteAPIBaseURL = api.server.URL
		const sandbox = "kandev-abcdef012345"
		var steps []PrepareStep
		_, err := exec.CreateInstance(context.Background(), &ExecutorCreateRequest{
			InstanceID: "abcdef0123456789",
			Env:        map[string]string{"SPRITES_API_TOKEN": "test-token"},
			OnProgress: func(step PrepareStep, _, _ int) { steps = append(steps, step) },
		})
		if err == nil || !strings.Contains(err.Error(), sandbox) {
			t.Fatalf("CreateInstance error = %v, want sandbox name", err)
		}
		var createStep *PrepareStep
		for i := range steps {
			if steps[i].Kind == string(spriteStepCreateSprite) {
				createStep = &steps[i]
			}
		}
		if createStep == nil || createStep.Warning == "" || !strings.Contains(createStep.WarningDetail, sandbox) {
			t.Fatalf("final create step did not warn with sandbox name: %#v", steps)
		}
	})
}

func TestSpritesSlowProxyCloseDoesNotHoldLock(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	done := make(chan struct{})
	exec.proxies["closing"] = &SpritesProxySession{done: done}
	exec.tokens["other"] = "available"

	cleanupDone := make(chan struct{})
	go func() {
		_ = exec.cleanupOnFailure(context.Background(), &sprites.Sprite{}, "closing", false)
		close(cleanupDone)
	}()

	readDone := make(chan string, 1)
	go func() {
		exec.mu.RLock()
		readDone <- exec.tokens["other"]
		exec.mu.RUnlock()
	}()
	select {
	case got := <-readDone:
		if got != "available" {
			t.Fatalf("other instance token = %q", got)
		}
	case <-time.After(100 * time.Millisecond):
		close(done)
		<-cleanupDone
		t.Fatal("another instance could not read its token while a proxy was closing")
	}

	close(done)
	select {
	case <-cleanupDone:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not finish after proxy close completed")
	}
}

func TestSpritesCloseProxySessionIsNilSafe(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	exec.closeProxySession(nil)
	exec.closeProxySession(&SpritesProxySession{})
	cancelled := false
	exec.closeProxySession(&SpritesProxySession{cancel: func() { cancelled = true }})
	if !cancelled {
		t.Fatal("cancel must be invoked when present")
	}
}

func TestNonZeroTimePtr(t *testing.T) {
	if nonZeroTimePtr(time.Time{}) != nil {
		t.Fatal("a zero time must map to nil")
	}
	stamp := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	got := nonZeroTimePtr(stamp)
	if got == nil || !got.Equal(stamp) {
		t.Fatalf("nonZeroTimePtr = %v", got)
	}
}

func TestGetFreePortReturnsABindablePort(t *testing.T) {
	port, err := getFreePort()
	if err != nil {
		t.Fatalf("getFreePort: %v", err)
	}
	if port < 1 || port > 65535 {
		t.Fatalf("port = %d, out of range", port)
	}
}

func TestSpritesApplyNetworkPolicy(t *testing.T) {
	exec := newTestSpritesExecutor(nil)

	t.Run("no rules configured is a no-op", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		if err := exec.applyNetworkPolicy(context.Background(), api.client(), "test-token", spriteBackendV1, "kandev-abc",
			&ExecutorCreateRequest{Metadata: map[string]interface{}{}}); err != nil {
			t.Fatalf("applyNetworkPolicy: %v", err)
		}
	})

	t.Run("an empty rule list is a no-op", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		if err := exec.applyNetworkPolicy(context.Background(), api.client(), "test-token", spriteBackendV1, "kandev-abc",
			&ExecutorCreateRequest{Metadata: map[string]interface{}{
				"sprites_network_policy_rules": `[]`,
			}}); err != nil {
			t.Fatalf("applyNetworkPolicy: %v", err)
		}
	})

	t.Run("malformed rules are rejected", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		err := exec.applyNetworkPolicy(context.Background(), api.client(), "test-token", spriteBackendV1, "kandev-abc",
			&ExecutorCreateRequest{Metadata: map[string]interface{}{
				"sprites_network_policy_rules": `{not json`,
			}})
		if err == nil || !strings.Contains(err.Error(), "sprite network policy rules are invalid") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestSpritesResolvePrepareScript(t *testing.T) {
	claude := &fakeIdentityAgent{
		MockAgent: agents.NewMockAgent(), id: "claude-code", installScript: "npm i -g claude",
	}
	exec := NewSpritesExecutor(nil, &mockAgentLister{agents: []agents.Agent{claude}},
		nil, spritesAgentctlPort, newTestLogger())

	t.Run("an explicit setup script gets the branch-checkout postlude", func(t *testing.T) {
		script, err := exec.resolvePrepareScript(&ExecutorCreateRequest{
			TaskID: "task-1",
			Metadata: map[string]interface{}{
				MetadataKeySetupScript:    "printf setup > {{workspace.path}}/marker",
				MetadataKeyBaseBranch:     "main",
				MetadataKeyWorktreeBranch: "feature/task-1",
			},
		})
		if err != nil {
			t.Fatalf("resolvePrepareScript: %v", err)
		}
		if !strings.Contains(script, "printf setup > '/workspace'/marker") {
			t.Fatalf("workspace placeholder unresolved:\n%s", script)
		}
		if !strings.Contains(script, "kandev-managed: ensure session feature branch is checked out") {
			t.Fatalf("branch-checkout postlude missing:\n%s", script)
		}
		if !strings.Contains(script, "feature/task-1") {
			t.Fatalf("session branch missing:\n%s", script)
		}
	})

	t.Run("selected agents contribute their install scripts", func(t *testing.T) {
		script, err := exec.resolvePrepareScript(&ExecutorCreateRequest{
			TaskID:      "task-1",
			AgentConfig: claude,
			Metadata: map[string]interface{}{
				MetadataKeySetupScript: "{{kandev.agents.install}}",
				MetadataKeyBaseBranch:  "main",
			},
		})
		if err != nil {
			t.Fatalf("resolvePrepareScript: %v", err)
		}
		if !strings.Contains(script, "npm i -g claude") {
			t.Fatalf("agent install script missing:\n%s", script)
		}
	})
}
