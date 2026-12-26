package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/secrets"
	spritesutil "github.com/kandev/kandev/internal/sprites"
	"github.com/kandev/kandev/internal/task/models"
)

type taskResetSpritesSecretStore struct {
	secrets.SecretStore
	values map[string]string
}

func (s *taskResetSpritesSecretStore) Get(_ context.Context, id string) (*secrets.Secret, error) {
	if _, ok := s.values[id]; !ok {
		return nil, errors.New("secret not found")
	}
	return &secrets.Secret{ID: id, Scope: secrets.ScopeGlobal}, nil
}

func (s *taskResetSpritesSecretStore) Reveal(_ context.Context, id string) (string, error) {
	value, ok := s.values[id]
	if !ok {
		return "", errors.New("secret not found")
	}
	return value, nil
}

type taskResetSpritesTransport struct {
	delegate http.RoundTripper
	target   *url.URL
}

type taskResetLifecycleDestroyer struct {
	*lifecycle.Manager
}

func (taskResetLifecycleDestroyer) DestroyContainer(context.Context, *models.TaskEnvironment) error {
	return nil
}

func (taskResetLifecycleDestroyer) DestroyWorktree(context.Context, string) error { return nil }

func (taskResetLifecycleDestroyer) PushEnvironmentBranch(context.Context, *models.TaskEnvironment) error {
	return nil
}

func (taskResetLifecycleDestroyer) GetContainerLiveStatus(context.Context, *models.TaskEnvironment) (*ContainerLiveStatus, error) {
	return nil, nil
}

func (t taskResetSpritesTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	redirected := request.Clone(request.Context())
	redirected.URL.Scheme = t.target.Scheme
	redirected.URL.Host = t.target.Host
	redirected.Host = t.target.Host
	return t.delegate.RoundTrip(redirected)
}

func TestResetTaskEnvironmentUsesProfileFallbackWhenRecordedSecretIsUnavailable(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-sprites-rotated", TaskID: "task-sprites-rotated", SandboxID: "sprite-rotated",
		ExecutorProfileID: "profile-sprites", SpritesTokenSecretID: "deleted-resource-secret",
	}, resetJobID: "reset-job-sprites-rotated"}
	destroyer := &metadataDestroyer{}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{
		ID:      "profile-sprites",
		EnvVars: []models.ProfileEnvVar{{Key: "SPRITES_API_TOKEN", SecretID: "replacement-profile-secret"}},
	}}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-sprites-rotated", ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment: %v", err)
	}
	if !repo.deleted {
		t.Fatal("task environment row remains after successful profile-fallback destroy")
	}
	metadata := destroyer.calls[0].metadata
	if got := metadata[lifecycle.MetadataKeySpritesTokenSecret]; got != "deleted-resource-secret" {
		t.Fatalf("resource secret metadata = %v", got)
	}
	if got := metadata["sprites_token_profile_fallback_secret"]; got != "replacement-profile-secret" {
		t.Fatalf("profile fallback metadata = %v", got)
	}
	if metadata[lifecycle.MetadataKeySpritesTokenProfileFallback] != nil {
		t.Fatalf("profile fallback marker = %v, want absent beside resource token metadata", metadata[lifecycle.MetadataKeySpritesTokenProfileFallback])
	}
}

func TestResetTaskEnvironmentKeepsRowOnProfileFallbackNotFoundWithRecordedSecret(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-sprites-rotated", TaskID: "task-sprites-rotated", SandboxID: "sprite-rotated",
		ExecutorProfileID: "profile-sprites", SpritesTokenSecretID: "deleted-resource-secret",
	}, resetJobID: "reset-job-sprites-rotated"}
	destroyer := &metadataDestroyer{metadataErr: spritesutil.ErrSpriteNotFound}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{
		ID:      "profile-sprites",
		EnvVars: []models.ProfileEnvVar{{Key: "SPRITES_API_TOKEN", SecretID: "replacement-profile-secret"}},
	}}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	err := svc.ResetTaskEnvironment(context.Background(), "task-sprites-rotated", ResetOptions{})
	if err == nil {
		t.Fatal("ResetTaskEnvironment returned nil, want ambiguous profile-fallback 404")
	}
	if repo.deleted {
		t.Fatal("task environment row deleted after profile-fallback 404")
	}
	metadata := destroyer.calls[0].metadata
	if metadata[lifecycle.MetadataKeySpritesTokenProfileFallback] != nil {
		t.Fatalf("profile fallback marker = %v, want absent beside resource token metadata", metadata[lifecycle.MetadataKeySpritesTokenProfileFallback])
	}
}

func TestResetTaskEnvironmentRealSpritesDestroyClassifies404ByUsedToken(t *testing.T) {
	tests := []struct {
		name               string
		resourceSecretID   string
		profileSecretID    string
		secretValues       map[string]string
		wantError          bool
		wantEnvironmentRow bool
		wantAuthorization  string
	}{
		{
			name:               "resolved resource token treats 404 as already gone",
			resourceSecretID:   "sprite-secret",
			profileSecretID:    "sprite-secret",
			secretValues:       map[string]string{"sprite-secret": "account-token"},
			wantEnvironmentRow: false,
			wantAuthorization:  "Bearer account-token",
		},
		{
			name:               "profile fallback 404 preserves row when recorded secret is unavailable",
			resourceSecretID:   "deleted-resource-secret",
			profileSecretID:    "replacement-profile-secret",
			secretValues:       map[string]string{"replacement-profile-secret": "account-token"},
			wantError:          true,
			wantEnvironmentRow: true,
			wantAuthorization:  "Bearer account-token",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var authorization string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				authorization = request.Header.Get("Authorization")
				w.WriteHeader(http.StatusNotFound)
			}))
			t.Cleanup(server.Close)
			target, err := url.Parse(server.URL)
			if err != nil {
				t.Fatalf("parse fake Sprites server URL: %v", err)
			}
			previousTransport := http.DefaultTransport
			http.DefaultTransport = taskResetSpritesTransport{delegate: previousTransport, target: target}
			t.Cleanup(func() { http.DefaultTransport = previousTransport })

			log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
			if err != nil {
				t.Fatalf("create lifecycle logger: %v", err)
			}
			secretStore := &taskResetSpritesSecretStore{values: test.secretValues}
			spritesExecutor := lifecycle.NewSpritesExecutor(secretStore, nil, nil, 8765, log)
			executorRegistry := lifecycle.NewExecutorRegistry(log)
			executorRegistry.Register(spritesExecutor)
			manager := lifecycle.NewManager(nil, nil, executorRegistry, nil, nil, nil, lifecycle.ExecutorFallbackWarn, "", log)
			t.Cleanup(func() { _ = manager.Stop() })

			repo := &stubEnvRepo{env: &models.TaskEnvironment{
				ID: "env-sprites-404", TaskID: "task-sprites-404", SandboxID: "sprite-404",
				ExecutorProfileID: "profile-sprites", SpritesTokenSecretID: test.resourceSecretID,
			}, resetJobID: "reset-job-sprites-404"}
			svc := newResetTestService(t, repo)
			svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{
				ID:      "profile-sprites",
				EnvVars: []models.ProfileEnvVar{{Key: "SPRITES_API_TOKEN", SecretID: test.profileSecretID}},
			}}
			svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
			svc.SetEnvironmentDestroyer(taskResetLifecycleDestroyer{Manager: manager})

			err = svc.ResetTaskEnvironment(context.Background(), "task-sprites-404", ResetOptions{})
			if (err != nil) != test.wantError {
				t.Fatalf("ResetTaskEnvironment error = %v, wantError %v", err, test.wantError)
			}
			gotEnvironmentRow := !repo.deleted
			if gotEnvironmentRow != test.wantEnvironmentRow {
				t.Fatalf("environment row retained = %v, want %v", gotEnvironmentRow, test.wantEnvironmentRow)
			}
			if authorization != test.wantAuthorization {
				t.Fatalf("provider authorization = %q, want %q", authorization, test.wantAuthorization)
			}
		})
	}
}
