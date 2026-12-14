package jira

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/secretadapter"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

// The fixture exposes the same atomic contract as native storage. Its value
// remains locked until the SQL commit, so readers cannot see a partial pair.
func (f *fakeSecretStore) CommitWorkspaceIntegrationCredential(ctx context.Context, writer *sqlx.DB, id, _, value string, apply func(*sqlx.Tx) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	tx, err := writer.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := apply(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	f.secrets[id] = value
	return nil
}

func (s *replacementFailureStore) CommitWorkspaceIntegrationCredential(ctx context.Context, writer *sqlx.DB, id, name, value string, apply func(*sqlx.Tx) error) error {
	if id == s.failKey {
		return fmt.Errorf("credential write rejected")
	}
	atomic, ok := s.SecretStore.(workspaceCredentialCommitter)
	if !ok {
		return fmt.Errorf("atomic credential fixture unavailable")
	}
	return atomic.CommitWorkspaceIntegrationCredential(ctx, writer, id, name, value, apply)
}

type nativeCredentialFixture struct {
	service     *Service
	store       *Store
	credentials *secretadapter.Adapter
	encrypted   secrets.SecretStore
	probed      chan struct{}
}

func newNativeCredentialFixture(t *testing.T, engine string) nativeCredentialFixture {
	t.Helper()
	var database *sqlx.DB
	if engine == "postgres" {
		database = testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	} else {
		raw, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "credentials.db"))
		require.NoError(t, err)
		raw.SetMaxOpenConns(1)
		database = sqlx.NewDb(raw, "sqlite3")
		t.Cleanup(func() { _ = database.Close() })
	}
	store, err := NewStore(database, database)
	require.NoError(t, err)
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	encrypted, cleanup, err := secrets.Provide(database, database, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	credentials := secretadapter.New(encrypted)
	service := NewService(store, credentials, func(*JiraConfig, string) Client { return &fakeClient{} }, logger.Default())
	service.SetWorkspaceDecisionAuthorizer(func(context.Context, string) (authz.Decision, error) {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	probed := make(chan struct{}, 4)
	service.SetProbeHook(func() { probed <- struct{}{} })
	return nativeCredentialFixture{service: service, store: store, credentials: credentials, encrypted: encrypted, probed: probed}
}

func rejectNativeCredentialMetadata(t *testing.T, database *sqlx.DB) {
	t.Helper()
	if dialect.IsPostgres(database.DriverName()) {
		_, err := database.Exec(`CREATE FUNCTION reject_jira_change() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.site_url='https://new.example' THEN RAISE EXCEPTION 'config write rejected'; END IF; RETURN NEW; END $$`)
		require.NoError(t, err)
		_, err = database.Exec(`CREATE TRIGGER reject_config_change BEFORE INSERT OR UPDATE ON jira_configs FOR EACH ROW EXECUTE FUNCTION reject_jira_change()`)
		require.NoError(t, err)
	} else {
		_, err := database.Exec(`CREATE TRIGGER reject_config_change BEFORE INSERT ON jira_configs WHEN NEW.site_url='https://new.example' BEGIN SELECT RAISE(ABORT,'config write rejected'); END`)
		require.NoError(t, err)
	}
}

func TestFailedAuthMethodMetadataWriteRestoresPreviousCredential(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			for _, mode := range []string{"previous", "missing", "new"} {
				t.Run(mode, func(t *testing.T) { checkAtomicCredentialRollback(t, engine, mode) })
			}
		})
	}
}

func checkAtomicCredentialRollback(t *testing.T, engine, mode string) {
	t.Helper()
	f := newNativeCredentialFixture(t, engine)
	ctx := t.Context()
	key := SecretKeyForWorkspace("default")
	if mode != "new" {
		require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "default", &JiraConfig{TeamManaged: true, SiteURL: "https://old.example", Email: "owner@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}))
	}
	if mode == "previous" {
		require.NoError(t, f.credentials.Set(ctx, key, "previous", "previous-token"))
	}
	before, err := f.store.GetConfigForWorkspace(ctx, "default")
	require.NoError(t, err)
	rejectNativeCredentialMetadata(t, f.store.db)
	_, err = f.service.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
	require.ErrorContains(t, err, "config write rejected")
	after, err := f.store.GetConfigForWorkspace(ctx, "default")
	require.NoError(t, err)
	require.Equal(t, before, after)
	exists, err := f.credentials.Exists(ctx, key)
	require.NoError(t, err)
	require.Equal(t, mode == "previous", exists)
	observed := ""
	f.service.clientFn = func(cfg *JiraConfig, token string) Client { observed = cfg.SiteURL + " " + token; return &fakeClient{} }
	_, err = f.service.ProbeAuthForWorkspace(ctx, "default")
	require.NoError(t, err)
	if mode == "previous" {
		require.Equal(t, "https://old.example previous-token", observed)
	} else {
		require.Empty(t, observed)
	}
	// A later save on the same native stores remains usable after transaction rollback.
	_, err = f.store.db.Exec(`DROP TRIGGER reject_config_change` + map[bool]string{true: " ON jira_configs", false: ""}[dialect.IsPostgres(f.store.db.DriverName())])
	require.NoError(t, err)
	_, err = f.service.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
	require.NoError(t, err)
	waitForNativeCredentialProbe(t, f)
	committed, err := f.store.GetConfigForWorkspace(ctx, "default")
	require.NoError(t, err)
	require.Equal(t, "https://new.example", committed.SiteURL)
	token, err := f.credentials.Reveal(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "replacement-token", token)
	require.Equal(t, "https://new.example replacement-token", observed)
}

type credentialCommitHook struct {
	SecretStore
	atomic       workspaceCredentialCommitter
	beforeConfig func()
	beforeReveal func()
}

func (s *credentialCommitHook) CommitWorkspaceIntegrationCredential(ctx context.Context, writer *sqlx.DB, id, name, value string, apply func(*sqlx.Tx) error) error {
	return s.atomic.CommitWorkspaceIntegrationCredential(ctx, writer, id, name, value, func(tx *sqlx.Tx) error {
		if s.beforeConfig != nil {
			s.beforeConfig()
		}
		return apply(tx)
	})
}

func (s *credentialCommitHook) Reveal(ctx context.Context, id string) (string, error) {
	if s.beforeReveal != nil {
		s.beforeReveal()
	}
	return s.SecretStore.Reveal(ctx, id)
}

func TestAtomicCredentialCancellationKeepsPreviousPair(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			f := newNativeCredentialFixture(t, engine)
			key := SecretKeyForWorkspace("default")
			require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), "default", &JiraConfig{TeamManaged: true, SiteURL: "https://old.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer}))
			require.NoError(t, f.credentials.Set(t.Context(), key, "previous", "previous-token"))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.service.secrets = &credentialCommitHook{SecretStore: f.credentials, atomic: f.credentials, beforeConfig: cancel}
			_, err := f.service.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
			require.Error(t, err)
			row, err := f.store.GetConfigForWorkspace(t.Context(), "default")
			require.NoError(t, err)
			require.Equal(t, "https://old.example", row.SiteURL)
			token, err := f.credentials.Reveal(t.Context(), key)
			require.NoError(t, err)
			require.Equal(t, "previous-token", token)
		})
	}
}

func TestCredentialAssemblyWaitsForMethodReplacement(t *testing.T) {
	f := newNativeCredentialFixture(t, "sqlite")
	ctx := t.Context()
	require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "default", &JiraConfig{TeamManaged: true, SiteURL: "https://old.example", Email: "owner@example.com", AuthMethod: AuthMethodAPIToken, InstanceType: InstanceTypeCloud}))
	require.NoError(t, f.credentials.Set(ctx, SecretKeyForWorkspace("default"), "previous", "previous-token"))
	reading := make(chan struct{})
	release := make(chan struct{})
	writing := make(chan struct{})
	var once sync.Once
	f.service.secrets = &credentialCommitHook{SecretStore: f.credentials, atomic: f.credentials, beforeConfig: func() { close(writing) }, beforeReveal: func() { once.Do(func() { close(reading); <-release }) }}
	observed := make(chan string, 4)
	f.service.clientFn = func(cfg *JiraConfig, token string) Client {
		observed <- cfg.SiteURL + " " + token
		return &fakeClient{}
	}
	probed := make(chan error, 1)
	go func() { _, err := f.service.ProbeAuthForWorkspace(ctx, "default"); probed <- err }()
	<-reading
	saved := make(chan error, 1)
	go func() {
		_, err := f.service.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
		saved <- err
	}()
	var premature bool
	select {
	case <-writing:
		premature = true
		require.NoError(t, <-saved)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	require.NoError(t, <-probed)
	if !premature {
		require.NoError(t, <-saved)
	}
	require.False(t, premature, "writer must not commit between config selection and credential read")
	require.Equal(t, "https://old.example previous-token", <-observed)
	waitForNativeCredentialProbe(t, f)
}

func waitForNativeCredentialProbe(t *testing.T, f nativeCredentialFixture) {
	t.Helper()
	select {
	case <-f.probed:
	case <-time.After(5 * time.Second):
		t.Fatal("background credential probe did not settle")
	}
}

type nonAtomicCredentialStore struct{ SecretStore }

func TestCredentialCommitRejectsUnsupportedStorageBeforeEffects(t *testing.T) {
	for _, mode := range []string{"missing-capability", "different-writer"} {
		t.Run(mode, func(t *testing.T) {
			f := newNativeCredentialFixture(t, "sqlite")
			ctx := t.Context()
			key := SecretKeyForWorkspace("default")
			require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "default", &JiraConfig{TeamManaged: true, SiteURL: "https://old.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer}))
			require.NoError(t, f.credentials.Set(ctx, key, "previous", "previous-token"))
			if mode == "missing-capability" {
				f.service.secrets = &nonAtomicCredentialStore{f.credentials}
			} else {
				f.service.secrets = newNativeCredentialFixture(t, "sqlite").credentials
			}
			_, err := f.service.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
			require.Error(t, err)
			row, err := f.store.GetConfigForWorkspace(ctx, "default")
			require.NoError(t, err)
			require.Equal(t, "https://old.example", row.SiteURL)
			token, err := f.credentials.Reveal(ctx, key)
			require.NoError(t, err)
			require.Equal(t, "previous-token", token)
			if mode == "missing-capability" {
				_, err = f.service.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: row.SiteURL, AuthMethod: row.AuthMethod, InstanceType: row.InstanceType, DefaultProjectKey: "NEW"})
				require.NoError(t, err)
				waitForNativeCredentialProbe(t, f)
			}
		})
	}
}

func TestAtomicCredentialWriteFailurePreservesConfig(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			f := newNativeCredentialFixture(t, engine)
			ctx := t.Context()
			key := SecretKeyForWorkspace("default")
			require.NoError(t, f.store.UpsertConfigForWorkspace(ctx, "default", &JiraConfig{TeamManaged: true, SiteURL: "https://old.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer}))
			require.NoError(t, f.credentials.Set(ctx, key, "previous", "previous-token"))
			before, err := f.store.GetConfigForWorkspace(ctx, "default")
			require.NoError(t, err)
			if engine == "postgres" {
				_, err = f.store.db.Exec(`CREATE FUNCTION reject_jira_secret() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'credential write rejected'; END $$`)
				require.NoError(t, err)
				_, err = f.store.db.Exec(`CREATE TRIGGER reject_secret_change BEFORE INSERT ON secrets FOR EACH ROW EXECUTE FUNCTION reject_jira_secret()`)
			} else {
				_, err = f.store.db.Exec(`CREATE TRIGGER reject_secret_change BEFORE INSERT ON secrets BEGIN SELECT RAISE(ABORT,'credential write rejected'); END`)
			}
			require.NoError(t, err)
			_, err = f.service.SetConfigForWorkspace(ctx, "default", &SetConfigRequest{SiteURL: "https://new.example", AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer, Secret: "replacement-token"})
			require.ErrorContains(t, err, "credential write rejected")
			after, err := f.store.GetConfigForWorkspace(ctx, "default")
			require.NoError(t, err)
			require.Equal(t, before, after)
			token, err := f.credentials.Reveal(ctx, key)
			require.NoError(t, err)
			require.Equal(t, "previous-token", token)
		})
	}
}

type nonAtomicEncryptedStore struct{ secrets.SecretStore }

func TestCopyRejectsUnsupportedCredentialsWithoutResettingHealth(t *testing.T) {
	for _, wrapped := range []bool{false, true} {
		t.Run(fmt.Sprintf("adapter=%t", wrapped), func(t *testing.T) {
			f := newNativeCredentialFixture(t, "sqlite")
			seedNativeCopyPair(t, f)
			if wrapped {
				f.service.secrets = secretadapter.New(&nonAtomicEncryptedStore{f.encrypted})
			} else {
				f.service.secrets = &nonAtomicCredentialStore{f.credentials}
			}
			_, err := f.store.db.Exec(`CREATE TRIGGER reject_early_health BEFORE UPDATE OF last_ok ON jira_configs BEGIN SELECT RAISE(ABORT,'health changed before credential rejection'); END`)
			require.NoError(t, err)
			_, err = f.service.CopyConfigToWorkspace(t.Context(), "source", "default")
			require.ErrorContains(t, err, "atomic workspace integration credential storage is unavailable")
			assertNativeCopyTargetUnchanged(t, f)
		})
	}
}

func seedNativeCopyPair(t *testing.T, f nativeCredentialFixture) {
	t.Helper()
	for _, pair := range []struct{ workspace, site, token string }{{"source", "https://new.example", "source-token"}, {"default", "https://old.example", "target-token"}} {
		require.NoError(t, f.store.UpsertConfigForWorkspace(t.Context(), pair.workspace, &JiraConfig{TeamManaged: true, SiteURL: pair.site, AuthMethod: AuthMethodPAT, InstanceType: InstanceTypeServer}))
		require.NoError(t, f.credentials.Set(t.Context(), SecretKeyForWorkspace(pair.workspace), "Jira token", pair.token))
	}
	require.NoError(t, f.store.UpdateAuthHealthForWorkspace(t.Context(), "default", true, "", time.Now().UTC()))
}

func assertNativeCopyTargetUnchanged(t *testing.T, f nativeCredentialFixture) {
	t.Helper()
	cfg, err := f.store.GetConfigForWorkspace(t.Context(), "default")
	require.NoError(t, err)
	require.Equal(t, "https://old.example", cfg.SiteURL)
	require.True(t, cfg.LastOk)
	token, err := f.credentials.Reveal(t.Context(), SecretKeyForWorkspace("default"))
	require.NoError(t, err)
	require.Equal(t, "target-token", token)
}

func TestAtomicCopyKeepsTargetHealthUntilCommit(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			f := newNativeCredentialFixture(t, engine)
			seedNativeCopyPair(t, f)
			rejectNativeCredentialMetadata(t, f.store.db)
			_, err := f.service.CopyConfigToWorkspace(t.Context(), "source", "default")
			require.ErrorContains(t, err, "config write rejected")
			assertNativeCopyTargetUnchanged(t, f)
			_, err = f.store.db.Exec(`DROP TRIGGER reject_config_change` + map[bool]string{true: " ON jira_configs", false: ""}[engine == "postgres"])
			require.NoError(t, err)
			cfg, err := f.service.CopyConfigToWorkspace(t.Context(), "source", "default")
			require.NoError(t, err)
			require.Equal(t, "https://new.example", cfg.SiteURL)
			require.False(t, cfg.LastOk, "successful copy returns pending health before its probe")
			token, err := f.credentials.Reveal(t.Context(), SecretKeyForWorkspace("default"))
			require.NoError(t, err)
			require.Equal(t, "source-token", token)
			waitForNativeCredentialProbe(t, f)
		})
	}
}
