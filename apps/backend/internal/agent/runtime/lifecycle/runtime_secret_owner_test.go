package lifecycle

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

func newRuntimeSecretOwnerManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.OpenSQLite(filepath.Join(dir, "secrets.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlxDB := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	crypto, err := secrets.NewMasterKeyProvider(dir)
	if err != nil {
		t.Fatalf("master key: %v", err)
	}
	store, closeStore, err := secrets.Provide(sqlxDB, sqlxDB, crypto)
	if err != nil {
		t.Fatalf("secret store: %v", err)
	}
	t.Cleanup(func() { _ = closeStore() })
	log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	return &Manager{logger: log, secretStore: store}
}

func userContext(userID string) context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: userID, Role: authn.RoleMember})
}

// Runtime secrets are owned by the lifecycle manager, so a session launched by
// one user resumes for another and its secrets are cleaned up by either.
func TestRuntimeSecretsResolveAcrossUsers(t *testing.T) {
	m := newRuntimeSecretOwnerManager(t)
	instance := &ExecutorInstance{InstanceID: "exec-owner-scope", AuthToken: "ssh-token"}
	execution := &AgentExecution{metadata: make(map[string]interface{})}

	m.persistAuthToken(userContext("user-a"), instance, execution)

	metadata := execution.MetadataSnapshot()
	req := &LaunchRequest{ExecutorType: string(models.ExecutorTypeSSH)}
	got, err := m.resolveLaunchAuthToken(userContext("user-b"), req, metadata)
	if err != nil {
		t.Fatalf("resolveLaunchAuthToken as another user: %v", err)
	}
	if got != "ssh-token" {
		t.Fatalf("token = %q, want ssh-token", got)
	}

	if err := m.deleteKubernetesRuntimeSecrets(userContext("user-b"), metadata); err != nil {
		t.Fatalf("delete as another user: %v", err)
	}
	if _, err := m.resolveLaunchAuthToken(userContext("user-a"), req, metadata); err == nil {
		t.Fatal("secret still resolves after delete")
	}
}
