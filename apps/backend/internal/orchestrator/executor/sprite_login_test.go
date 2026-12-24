package executor

import (
	"context"
	"encoding/json"
	"errors"
	osExec "os/exec"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSpriteHostAdmission(t *testing.T) {
	for _, kind := range []string{"shared", "conflict", "fork", "unresolved", "secret", "repository"} {
		t.Run(kind, func(t *testing.T) {
			e := &Executor{spriteGitHubLogin: func(context.Context, string) (string, error) {
				t.Fatal("denied request attempted login")
				return "", nil
			}}
			e.SetManagedRuntimeSingleUserOwner(func() (string, bool) { return "owner", kind != "shared" })
			req := &LaunchAgentRequest{OwnerUserID: "owner", WorkspaceID: "workspace", TaskID: "task", SessionID: "session", ExecutorType: "sprites", ExecutorProfileResolved: true, ExecutorProfileConfig: map[string]string{"sprites_github_login": "alex"}}
			info := &repoInfo{Repository: &models.Repository{}}
			var vars []models.ProfileEnvVar
			switch kind {
			case "conflict":
				vars = []models.ProfileEnvVar{{Key: "GH_TOKEN", Value: "other"}}
			case "fork":
				info.PRNumber = 12
			case "secret":
				req.ExecutorProfileConfig["remote_auth_secrets"] = `{"gh_cli_env":"id"}`
			case "repository":
				req.Env = map[string]string{"GITHUB_TOKEN": "other"}
			}
			if err := e.configureGitCredentialBrokerForRepositoriesWithProfileEnvAndBridge(t.Context(), req, []*repoInfo{info}, vars, kind != "unresolved"); err == nil {
				t.Fatal("expected host credential denial")
			}
		})
	}
}

func TestSpriteHostJourney(t *testing.T) {
	ctx := t.Context()
	versions := []string{"first", "rotated", "", "repaired"}
	calls := 0
	e := &Executor{spriteGitHubLogin: func(_ context.Context, login string) (string, error) {
		if login != "alex" {
			t.Fatal("resolved another login")
		}
		v := versions[calls]
		calls++
		if v == "" {
			return "", errors.New("sensitive upstream message")
		}
		return v, nil
	}}
	e.SetManagedRuntimeSingleUserOwner(func() (string, bool) { return "owner", true })
	session := &models.TaskSession{ID: "session"}
	config := map[string]string{"sprites_github_login": "alex"}
	for i, want := range versions {
		req := &LaunchAgentRequest{OwnerUserID: "owner", WorkspaceID: "w", TaskID: "t", SessionID: session.ID, ExecutorType: "sprites", ExecutorProfileResolved: true, ExecutorProfileConfig: config}
		var err error
		if i == 0 {
			err = e.configureGitCredentialBrokerForRepositories(ctx, req, nil)
		} else {
			err = e.configureResumeGitHubCredentialsWithProfileEnvAndBridge(ctx, req, session, nil, nil, nil, true)
		}
		if want == "" {
			if err == nil || strings.Contains(err.Error(), "sensitive") || req.Env["GH_TOKEN"] != "" {
				t.Fatal("revocation must fail safely")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		cmd := osExec.CommandContext(ctx, "sh", "-ec", `test "$GH_TOKEN" = "$GITHUB_TOKEN" && test "$GH_TOKEN" = "$EXPECTED"`)
		cmd.Env = []string{"GH_TOKEN=" + req.Env["GH_TOKEN"], "GITHUB_TOKEN=" + req.Env["GITHUB_TOKEN"], "EXPECTED=" + want}
		if err = cmd.Run(); err != nil {
			t.Fatal("child did not receive current login")
		}
		data, _ := json.Marshal(session.Metadata)
		if strings.Contains(string(data), want) {
			t.Fatal("secret in snapshot")
		}
	}
	delete(config, "sprites_github_login")
	req := &LaunchAgentRequest{ExecutorType: "sprites", ExecutorProfileResolved: true, ExecutorProfileConfig: config, Metadata: map[string]any{"sprites_github_login": "alex"}}
	if err := e.configureGitCredentialBrokerForRepositories(ctx, req, nil); err != nil || calls != len(versions) || req.Env["GH_TOKEN"] != "" {
		t.Fatal("stale login restored")
	}
}
