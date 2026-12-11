package jira

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/authz"
	"github.com/stretchr/testify/require"
)

type rollbackCredentialStore struct {
	SecretStore
	cancel           context.CancelFunc
	failRestore      bool
	afterReplacement func()
}

func (s *rollbackCredentialStore) Set(ctx context.Context, id, name, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if value != "replacement-token" && s.failRestore {
		return errors.New("rollback rejected")
	}
	if err := s.SecretStore.Set(ctx, id, name, value); err != nil {
		return err
	}
	if value == "replacement-token" && s.afterReplacement != nil {
		s.afterReplacement()
	}
	if value == "replacement-token" && s.cancel != nil {
		s.cancel()
	}
	return nil
}

func (s *rollbackCredentialStore) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.failRestore {
		return errors.New("rollback rejected")
	}
	return s.SecretStore.Delete(ctx, id)
}

func TestFailedAuthMethodMetadataWriteRestoresPreviousCredential(t *testing.T) {
	for _, scenario := range []struct {
		name         string
		previous     bool
		cancel       bool
		restoreFails bool
	}{
		{name: "retained", previous: true}, {name: "absent"},
		{name: "cancelled", previous: true, cancel: true},
		{name: "restore-failure", previous: true, restoreFails: true},
		{name: "delete-failure", restoreFails: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f := newSvcFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			key := SecretKeyForWorkspace("default")
			before := &JiraConfig{TeamManaged: true, SiteURL: "https://old.example", Email: "owner@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}
			require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "default", before))
			if scenario.previous {
				require.NoError(t, f.secrets.Set(ctx, key, "previous", "previous-token"))
			}
			credentials := &rollbackCredentialStore{SecretStore: f.secrets, failRestore: scenario.restoreFails}
			if scenario.cancel {
				credentials.cancel = cancel
			}
			f.svc.secrets = credentials
			f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
				return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
			})
			_, err := f.store.db.Exec(`CREATE TRIGGER reject_config_change BEFORE INSERT ON jira_configs WHEN NEW.site_url='https://new.example' BEGIN SELECT RAISE(ABORT,'config write rejected'); END`)
			require.NoError(t, err)
			_, err = f.svc.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
			require.Error(t, err)
			if scenario.restoreFails {
				require.ErrorContains(t, err, "rollback rejected")
				return
			}
			row, err := f.store.GetConfigForWorkspace(t.Context(), "default")
			require.NoError(t, err)
			require.Equal(t, before.SiteURL, row.SiteURL)
			require.Equal(t, before.AuthMethod, row.AuthMethod)
			exists, err := f.secrets.Exists(t.Context(), key)
			require.NoError(t, err)
			require.Equal(t, scenario.previous, exists)
			if scenario.previous {
				token, err := f.secrets.Reveal(t.Context(), key)
				require.NoError(t, err)
				require.Equal(t, "previous-token", token)
				f.svc.clientFn = func(cfg *JiraConfig, secret string) Client {
					require.Equal(t, before.SiteURL, cfg.SiteURL)
					require.Equal(t, "previous-token", secret)
					return f.client
				}
				_, err = f.svc.clientFor(t.Context(), "default")
				require.NoError(t, err)
			}
		})
	}
}

func TestCredentialAssemblyWaitsForMethodReplacement(t *testing.T) {
	f := newSvcFixture(t)
	ctx := t.Context()
	require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "default", &JiraConfig{TeamManaged: true, SiteURL: "https://old.example", Email: "owner@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}))
	require.NoError(t, f.secrets.Set(ctx, SecretKeyForWorkspace("default"), "previous", "previous-token"))
	f.svc.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	written := make(chan struct{})
	release := make(chan struct{})
	f.svc.secrets = &rollbackCredentialStore{SecretStore: f.secrets, afterReplacement: func() { close(written); <-release }}
	observed := make(chan string, 1)
	f.svc.clientFn = func(cfg *JiraConfig, secret string) Client {
		observed <- cfg.SiteURL + " " + cfg.AuthMethod + " " + secret
		return f.client
	}
	saved := make(chan error, 1)
	go func() {
		_, err := f.svc.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
		saved <- err
	}()
	<-written
	probed := make(chan error, 1)
	go func() { _, err := f.svc.ProbeAuthForWorkspace(ctx, "default"); probed <- err }()
	var premature string
	select {
	case premature = <-observed:
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	require.NoError(t, <-saved)
	require.NoError(t, <-probed)
	require.Empty(t, premature, "client assembly must not combine old site/method with the replacement token")
	select {
	case value := <-observed:
		require.Equal(t, "https://new.example pat replacement-token", value)
	case <-time.After(time.Second):
		t.Fatal("client was not constructed after commit")
	}
	waitForAuthProbe(t, f)
}
