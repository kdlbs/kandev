package launcher

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	orgstore "github.com/kandev/kandev/internal/org"
	userModel "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type priorPostgresConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	SSLMode  string
}

type priorPostgresWriterRequest struct {
	Action     string              `json:"action"`
	Engine     string              `json:"engine"`
	Home       string              `json:"home"`
	Mode       map[string]bool     `json:"mode"`
	Postgres   priorPostgresConfig `json:"postgres"`
	PostgresDB string              `json:"postgres_database"`
}

type priorBackendProcess struct {
	stdin    io.WriteCloser
	cancel   context.CancelFunc
	done     chan struct{}
	pings    chan priorBackendPing
	pid      int
	mu       sync.Mutex
	err      error
	stopOnce sync.Once
}

type priorBackendPing struct {
	pid   int
	value string
	err   error
}

type postgresCommitAckProxy struct {
	listener       net.Listener
	upstream       string
	port           int
	dropNext       atomic.Bool
	dropUpdates    atomic.Int32
	connectionLost chan struct{}
	lossOnce       sync.Once
	close          sync.Once
	workers        sync.WaitGroup
}

func startPostgresCommitAckProxy(t *testing.T, host string, port int) *postgresCommitAckProxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for isolated PostgreSQL acknowledgement proxy: %v", err)
	}
	proxy := &postgresCommitAckProxy{
		listener:       listener,
		upstream:       net.JoinHostPort(host, strconv.Itoa(port)),
		port:           listener.Addr().(*net.TCPAddr).Port,
		connectionLost: make(chan struct{}),
	}
	proxy.workers.Add(1)
	go proxy.accept()
	t.Cleanup(func() {
		proxy.close.Do(func() { _ = proxy.listener.Close() })
		proxy.workers.Wait()
	})
	return proxy
}

func (proxy *postgresCommitAckProxy) accept() {
	defer proxy.workers.Done()
	for {
		client, err := proxy.listener.Accept()
		if err != nil {
			return
		}
		proxy.workers.Add(1)
		go func() {
			defer proxy.workers.Done()
			proxy.forward(client)
		}()
	}
}

func (proxy *postgresCommitAckProxy) forward(client net.Conn) {
	defer func() { _ = client.Close() }()
	server, err := net.DialTimeout("tcp", proxy.upstream, 5*time.Second)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	go func() {
		_, _ = io.Copy(server, client)
	}()
	for {
		message, err := readPostgresBackendMessage(server)
		if err != nil {
			return
		}
		if message[0] == 'C' && bytes.HasPrefix(message[5:], []byte("UPDATE ")) && proxy.dropAfterUpdateComplete() {
			proxy.lossOnce.Do(func() { close(proxy.connectionLost) })
			return
		}
		if message[0] == 'C' && bytes.Equal(message[5:], []byte("COMMIT\x00")) && proxy.dropNext.CompareAndSwap(true, false) {
			// The server has committed, but closing both sockets before forwarding
			// CommandComplete makes the client's commit outcome genuinely unknown.
			return
		}
		if err := writePostgresProxyMessage(client, message); err != nil {
			return
		}
	}
}

func readPostgresBackendMessage(connection net.Conn) ([]byte, error) {
	header := make([]byte, 5)
	if _, err := io.ReadFull(connection, header); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(header[1:])
	if length < 4 || length > 16<<20 {
		return nil, fmt.Errorf("invalid PostgreSQL backend message length %d", length)
	}
	message := make([]byte, 1+int(length))
	copy(message, header)
	if _, err := io.ReadFull(connection, message[5:]); err != nil {
		return nil, err
	}
	return message, nil
}

func writePostgresProxyMessage(connection net.Conn, message []byte) error {
	_, err := io.Copy(connection, bytes.NewReader(message))
	return err
}

func (proxy *postgresCommitAckProxy) DropNextCommitAcknowledgement() {
	proxy.dropNext.Store(true)
}

func (proxy *postgresCommitAckProxy) DropConnectionAfterUpdates(count int32) {
	proxy.dropUpdates.Store(count)
}

func (proxy *postgresCommitAckProxy) dropAfterUpdateComplete() bool {
	for remaining := proxy.dropUpdates.Load(); remaining > 0; remaining = proxy.dropUpdates.Load() {
		if proxy.dropUpdates.CompareAndSwap(remaining, remaining-1) {
			return remaining == 1
		}
	}
	return false
}

func requirePinnedPriorBackendInputs(t *testing.T) (string, string) {
	t.Helper()
	binaryPath := strings.TrimSpace(os.Getenv("KANDEV_TEST_SSO_PRIOR_BACKEND_BINARY"))
	if binaryPath == "" {
		t.Fatal("set KANDEV_TEST_SSO_PRIOR_BACKEND_BINARY to the pinned #5950 backend test helper")
	}
	binary, err := os.Stat(binaryPath)
	if err != nil || !binary.Mode().IsRegular() || binary.Mode()&0o111 == 0 {
		t.Fatalf("pinned #5950 backend test helper is unavailable or not executable: %v", err)
	}
	priorSource := strings.TrimSpace(os.Getenv("KANDEV_TEST_SSO_PRIOR_BACKEND_SOURCE"))
	if priorSource == "" {
		t.Fatal("set KANDEV_TEST_SSO_PRIOR_BACKEND_SOURCE to the extracted pinned #5950 source tree")
	}
	if source, err := os.Stat(filepath.Join(priorSource, "apps/backend/internal/backendapp")); err != nil || !source.IsDir() {
		t.Fatalf("pinned #5950 backend source is unavailable: %v", err)
	}
	return binaryPath, priorSource
}

func startPinnedPriorBackend(t *testing.T, fixture *postgresRecoveryFixture, binaryPath, priorSource, home string) *priorBackendProcess {
	t.Helper()
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatalf("create pinned backend home: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	command := exec.CommandContext(ctx, binaryPath, "-test.run=^TestSSOPriorUpgradeBaselineRunner$", "-test.timeout=80s")
	command.Dir = filepath.Join(priorSource, "apps/backend/internal/backendapp")
	command.Env = append(os.Environ(), "KANDEV_SSO_UPGRADE_PRIOR_RUNNER=1", "KANDEV_SSO_UPGRADE_ORDER=02")
	stdin, err := command.StdinPipe()
	if err != nil {
		cancel()
		t.Fatalf("open pinned backend helper input: %v", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		cancel()
		t.Fatalf("open pinned backend helper output: %v", err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		_ = stdin.Close()
		cancel()
		t.Fatalf("start pinned #5950 backend: %v", err)
	}
	process := &priorBackendProcess{stdin: stdin, cancel: cancel, done: make(chan struct{}), pings: make(chan priorBackendPing, 2)}
	go func() {
		process.mu.Lock()
		process.err = command.Wait()
		process.mu.Unlock()
		close(process.done)
	}()
	t.Cleanup(func() { process.stop(t) })
	ready := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		readySent := false
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) == 2 && fields[0] == "PRIOR_BACKEND_READY" {
				pid, err := strconv.Atoi(fields[1])
				if err != nil {
					if !readySent {
						ready <- fmt.Errorf("parse pinned backend PID: %w", err)
					}
					return
				}
				process.pid = pid
				if !readySent {
					ready <- nil
					readySent = true
				}
				continue
			}
			if len(fields) == 3 && fields[0] == "PRIOR_BACKEND_PING" {
				pid, err := strconv.Atoi(fields[1])
				process.pings <- priorBackendPing{pid: pid, value: fields[2], err: err}
				continue
			}
		}
		if !readySent {
			if err := scanner.Err(); err != nil {
				ready <- err
			} else {
				ready <- io.EOF
			}
		}
	}()
	request := priorPostgresWriterRequest{
		Action: "hold-writer", Engine: "postgres", Home: home,
		Mode: map[string]bool{"Auth": false, "MultiTenancy": false, "LegacyPlugin": false},
		Postgres: priorPostgresConfig{
			Host: fixture.database.Host, Port: fixture.database.Port,
			User: fixture.applicationRole, Password: fixture.applicationPassword, SSLMode: fixture.database.SSLMode,
		},
		PostgresDB: fixture.database.DBName,
	}
	if err := json.NewEncoder(stdin).Encode(request); err != nil {
		process.stop(t)
		t.Fatalf("send pinned backend target: %v", err)
	}
	select {
	case err := <-ready:
		if err != nil {
			process.stop(t)
			t.Fatalf("pinned backend failed before ready: %v; stderr=%s", err, stderr.String())
		}
	case <-time.After(45 * time.Second):
		process.stop(t)
		t.Fatalf("pinned backend did not become ready; stderr=%s", stderr.String())
	case <-process.done:
		process.stop(t)
		process.mu.Lock()
		defer process.mu.Unlock()
		t.Fatalf("pinned backend exited before ready: %v; stderr=%s", process.err, stderr.String())
	}
	return process
}

func (process *priorBackendProcess) ping(t *testing.T) priorBackendPing {
	t.Helper()
	if process.stopped() {
		t.Fatal("pinned prior backend stopped before the same-connection probe")
	}
	if _, err := fmt.Fprintln(process.stdin, "PING"); err != nil {
		t.Fatalf("send same-connection probe to pinned prior backend: %v", err)
	}
	select {
	case result := <-process.pings:
		if result.err != nil {
			t.Fatalf("read same-connection probe from pinned prior backend: %v", result.err)
		}
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("pinned prior backend did not answer the same-connection probe")
		return priorBackendPing{}
	}
}

func (process *priorBackendProcess) stopped() bool {
	select {
	case <-process.done:
		return true
	default:
		return false
	}
}

func (process *priorBackendProcess) stop(t *testing.T) {
	t.Helper()
	if process == nil {
		return
	}
	process.stopOnce.Do(func() {
		_, _ = fmt.Fprintln(process.stdin, "STOP")
		_ = process.stdin.Close()
		select {
		case <-process.done:
			process.mu.Lock()
			err := process.err
			process.mu.Unlock()
			if err != nil {
				t.Errorf("stop pinned backend normally: %v", err)
			}
		case <-time.After(10 * time.Second):
			process.cancel()
			<-process.done
			t.Errorf("pinned backend did not stop after the explicit test stop request")
		}
		process.cancel()
	})
}

func recoveryDigest(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func postgresRecoverySnapshot(ctx context.Context, connection *sqlx.Conn) (string, error) {
	tables := []string{
		"auth_api_tokens", "auth_external_agent_grants", "auth_identities", "auth_mutation_guard",
		"auth_sessions", "auth_sso_attempts", "auth_sso_audit_events", "auth_sso_binding_revisions",
		"auth_sso_bindings", "auth_sso_browser_generations", "auth_sso_links", "auth_sso_mode",
		"orgs", "recovery_writer_sentinel", "runtime_flag_overrides", "settings", "users",
	}
	var snapshot strings.Builder
	for _, table := range tables {
		var rows []string
		query := `SELECT to_jsonb(row_data)::text FROM ` + table + ` AS row_data ORDER BY to_jsonb(row_data)::text`
		if err := connection.SelectContext(ctx, &rows, query); err != nil {
			return "", fmt.Errorf("snapshot %s: %w", table, err)
		}
		snapshot.WriteString(table)
		snapshot.WriteByte('\n')
		for _, row := range rows {
			snapshot.WriteString(row)
			snapshot.WriteByte('\n')
		}
	}
	return recoveryDigest(snapshot.String()), nil
}

func assertSelectedPostgresRecoveryCredentialsWith(t *testing.T, connection interface {
	GetContext(context.Context, any, string, ...any) error
}, fixture *postgresRecoveryFixture) {
	t.Helper()
	for _, check := range []struct {
		table string
		id    string
		want  int
	}{
		{table: "auth_sessions", id: fixture.targetSessionID, want: 0},
		{table: "auth_api_tokens", id: fixture.targetTokenID, want: 0},
		{table: "auth_sessions", id: fixture.unrelatedSessionID, want: 1},
		{table: "auth_api_tokens", id: fixture.unrelatedTokenID, want: 1},
	} {
		var count int
		if err := connection.GetContext(context.Background(), &count, `SELECT COUNT(*) FROM `+check.table+` WHERE id = $1`, check.id); err != nil || count != check.want {
			t.Fatalf("%s credential %q count = %d err=%v, want %d", check.table, check.id, count, err, check.want)
		}
	}
	var unrelatedHash string
	if err := connection.GetContext(context.Background(), &unrelatedHash, `SELECT password_hash FROM auth_identities WHERE user_id = $1 AND provider = 'local'`, fixture.unrelatedUserID); err != nil || unrelatedHash != fixture.unrelatedHash {
		t.Fatalf("unrelated account password changed: hash=%q err=%v", unrelatedHash, err)
	}
}

type postgresRecoveryFixture struct {
	database              config.DatabaseConfig
	targetEndpoint        config.DatabaseConfig
	commitAckProxy        *postgresCommitAckProxy
	maintenanceUser       string
	maintenancePassword   string
	applicationRole       string
	applicationPassword   string
	ordinaryOwner         string
	ordinaryOwnerPassword string
	targetPool            *sqlx.DB
	target                *sqlx.Conn
	controlPool           *sqlx.DB
	control               *sqlx.Conn
	info                  postgresRecoveryInfo
	userID                string
	oldHash               string
	newHash               string
	unrelatedUserID       string
	unrelatedHash         string
	targetSessionID       string
	targetTokenID         string
	unrelatedSessionID    string
	unrelatedTokenID      string
}

func newPostgresRecoveryFixture(t *testing.T, dsn string) *postgresRecoveryFixture {
	return newPostgresRecoveryFixtureWithOptions(t, dsn, false)
}

func newPostgresRecoveryFixtureWithCommitAckProxy(t *testing.T, dsn string) *postgresRecoveryFixture {
	return newPostgresRecoveryFixtureWithOptions(t, dsn, true)
}

func newPostgresRecoveryFixtureWithOptions(t *testing.T, dsn string, proxyCommitAck bool) *postgresRecoveryFixture {
	t.Helper()
	parsed, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse disposable PostgreSQL DSN: %v", err)
	}
	if parsed.Host == "" || parsed.Port == 0 {
		t.Fatal("PostgreSQL recovery fence test requires a disposable TCP server")
	}
	sslMode := "disable"
	if parsed.TLSConfig != nil {
		sslMode = "require"
	}
	if proxyCommitAck && sslMode != "disable" {
		t.Fatal("commit acknowledgement fault injection requires the disposable plaintext PostgreSQL endpoint")
	}
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	databaseName := "kandev_recovery_" + suffix
	appRole := "kandev_app_" + suffix
	appPassword := "application-" + suffix
	ownerRole := "kandev_owner_" + suffix
	ownerPassword := "owner-" + suffix
	adminRaw, err := db.OpenPostgres(dsn, 1, 1)
	if err != nil {
		t.Fatalf("open disposable PostgreSQL control database: %v", err)
	}
	admin := sqlx.NewDb(adminRaw, "pgx")
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.Exec(`CREATE ROLE ` + appRole + ` LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD '` + appPassword + `'`); err != nil {
		t.Fatalf("create unprivileged application role: %v", err)
	}
	if _, err := admin.Exec(`CREATE ROLE ` + ownerRole + ` LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD '` + ownerPassword + `'`); err != nil {
		_, _ = admin.Exec(`DROP ROLE IF EXISTS ` + appRole)
		t.Fatalf("create ordinary database owner role: %v", err)
	}
	if _, err := admin.Exec(`CREATE DATABASE ` + databaseName + ` OWNER ` + ownerRole); err != nil {
		_, _ = admin.Exec(`DROP ROLE IF EXISTS ` + ownerRole)
		_, _ = admin.Exec(`DROP ROLE IF EXISTS ` + appRole)
		t.Fatalf("create disposable recovery database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(`ALTER DATABASE ` + databaseName + ` WITH ALLOW_CONNECTIONS TRUE`)
		_, _ = admin.Exec(`DROP DATABASE IF EXISTS ` + databaseName)
		_, _ = admin.Exec(`DROP ROLE IF EXISTS ` + ownerRole)
		_, _ = admin.Exec(`DROP ROLE IF EXISTS ` + appRole)
	})
	database := config.DatabaseConfig{
		Driver: "postgres", Host: parsed.Host, Port: int(parsed.Port), User: appRole, Password: appPassword,
		DBName: databaseName, SSLMode: sslMode, MaxConns: 3, MinConns: 1,
	}
	setupPool := openRecoveryTargetPool(t, database, parsed.User, parsed.Password)
	users, cleanupUsers, err := userstore.Provide(setupPool, setupPool)
	if err != nil {
		if closeErr := setupPool.Close(); closeErr != nil {
			t.Errorf("close setup pool after user schema failure: %v", closeErr)
		}
		t.Fatalf("initialize disposable user schema: %v", err)
	}
	dataStore, err := authstore.New(setupPool, setupPool)
	if err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("initialize disposable auth schema: %v", err)
	}
	organizations, err := orgstore.NewStore(db.NewPool(setupPool, setupPool))
	if err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("initialize disposable organization schema: %v", err)
	}
	homeOrg, err := organizations.Create(context.Background(), "Recovery Home", "recovery-home", true)
	if err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create disposable default organization: %v", err)
	}
	otherOrg, err := organizations.Create(context.Background(), "Recovery Other", "recovery-other", false)
	if err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create disposable non-default organization: %v", err)
	}
	if homeOrg.ID == otherOrg.ID || !homeOrg.IsDefault || otherOrg.IsDefault {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("organization fixture default flags are invalid: home=%+v other=%+v", homeOrg, otherOrg)
	}
	for _, statement := range []string{
		`CREATE TABLE runtime_flag_overrides (key TEXT PRIMARY KEY, value INTEGER NOT NULL)`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE recovery_writer_sentinel (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO recovery_writer_sentinel (id, value) VALUES (1, 'initial')`,
		`INSERT INTO runtime_flag_overrides (key, value) VALUES ('features.auth', 1), ('features.multiTenancy', 1)`,
	} {
		if _, err := setupPool.Exec(statement); err != nil {
			_ = cleanupUsers()
			_ = setupPool.Close()
			t.Fatalf("prepare recovery schema: %v", err)
		}
	}
	createdAt := time.Now().UTC()
	if _, err := setupPool.Exec(setupPool.Rebind(`INSERT INTO auth_sso_bindings (
		id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id, group_claim,
		default_role, admission_domains_json, admission_groups_json, role_rules_json, trust_unverified_email,
		sync_role, client_secret_ref, org_id, scope_kind, package_digest, revision, enabled, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		"recovery-binding", "recovery-plugin", "recovery-provider", "https://idp.example.test",
		"https://idp.example.test/authorize", "https://idp.example.test", "recovery-client", "groups", "member",
		"[]", "[]", "[]", false, false, "recovery-client-secret", "", "instance", "recovery-package", 1, true,
		createdAt, createdAt); err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create disposable instance SSO binding: %v", err)
	}
	if _, err := setupPool.Exec(setupPool.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, created_at) VALUES (?, ?, ?, ?, ?)`),
		"recovery-binding", 1, strings.Repeat("a", 64), strings.Repeat("b", 64), createdAt); err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create disposable SSO binding revision: %v", err)
	}
	user := &userModel.User{
		ID: "recovery-admin", Email: "recovery@example.test", Role: userModel.RoleAdmin,
		Status: userModel.StatusActive, OrgID: homeOrg.ID, IsOperator: true,
	}
	if err := users.CreateUser(context.Background(), user); err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create recovery target: %v", err)
	}
	oldHash, err := auth.HashPassword("initial-password")
	if err != nil {
		t.Fatalf("hash initial password: %v", err)
	}
	newHash, err := auth.HashPassword("recovered-password")
	if err != nil {
		t.Fatalf("hash replacement password: %v", err)
	}
	if err := dataStore.CreateIdentity(context.Background(), &authstore.LoginIdentity{
		UserID: user.ID, Provider: authstore.ProviderLocal, Subject: user.Email, PasswordHash: oldHash,
	}); err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create local recovery credential: %v", err)
	}
	unrelatedUser := &userModel.User{ID: "unrelated-member", Email: "unrelated@example.test", Role: userModel.RoleMember, Status: userModel.StatusActive}
	if err := users.CreateUser(context.Background(), unrelatedUser); err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create unrelated account: %v", err)
	}
	unrelatedHash, err := auth.HashPassword("unrelated-password")
	if err != nil {
		t.Fatalf("hash unrelated password: %v", err)
	}
	if err := dataStore.CreateIdentity(context.Background(), &authstore.LoginIdentity{
		UserID: unrelatedUser.ID, Provider: authstore.ProviderLocal, Subject: unrelatedUser.Email, PasswordHash: unrelatedHash,
	}); err != nil {
		_ = cleanupUsers()
		_ = setupPool.Close()
		t.Fatalf("create unrelated local credential: %v", err)
	}
	now := time.Now().UTC()
	targetSessionID, unrelatedSessionID := "recovery-target-session", "recovery-unrelated-session"
	for _, session := range []*authstore.Session{
		{ID: targetSessionID, UserID: user.ID, TokenHash: recoveryDigest("target-session-token"), CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastSeenAt: now, UserAgent: "recovery-test", IP: "127.0.0.1"},
		{ID: unrelatedSessionID, UserID: unrelatedUser.ID, TokenHash: recoveryDigest("unrelated-session-token"), CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastSeenAt: now, UserAgent: "recovery-test", IP: "127.0.0.1"},
	} {
		if err := dataStore.CreateSession(context.Background(), session); err != nil {
			_ = cleanupUsers()
			_ = setupPool.Close()
			t.Fatalf("create recovery test session %q: %v", session.ID, err)
		}
	}
	targetTokenID, unrelatedTokenID := "recovery-target-token", "recovery-unrelated-token"
	for _, token := range []*authstore.APIToken{
		{ID: targetTokenID, UserID: user.ID, Name: "target token", Prefix: "target", TokenHash: recoveryDigest("target-api-token")},
		{ID: unrelatedTokenID, UserID: unrelatedUser.ID, Name: "unrelated token", Prefix: "unrelated", TokenHash: recoveryDigest("unrelated-api-token")},
	} {
		if err := dataStore.CreateAPIToken(context.Background(), token); err != nil {
			_ = cleanupUsers()
			_ = setupPool.Close()
			t.Fatalf("create recovery test API token %q: %v", token.ID, err)
		}
	}
	if _, err := admin.Exec(`GRANT CONNECT ON DATABASE ` + databaseName + ` TO ` + appRole); err != nil {
		t.Fatalf("grant application role target connection: %v", err)
	}
	if _, err := setupPool.Exec(`GRANT USAGE, CREATE ON SCHEMA public TO ` + appRole); err != nil {
		t.Fatalf("grant application schema access: %v", err)
	}
	var tables []string
	if err := setupPool.Select(&tables, `SELECT tablename FROM pg_catalog.pg_tables WHERE schemaname = 'public'`); err != nil {
		t.Fatalf("list disposable recovery tables: %v", err)
	}
	for _, table := range tables {
		if _, err := setupPool.Exec(`ALTER TABLE ` + (pgx.Identifier{"public", table}).Sanitize() + ` OWNER TO ` + (pgx.Identifier{appRole}).Sanitize()); err != nil {
			t.Fatalf("assign application ownership of test table %q: %v", table, err)
		}
	}
	var sequences []string
	if err := setupPool.Select(&sequences, `SELECT sequence_name FROM information_schema.sequences WHERE sequence_schema = 'public'`); err != nil {
		t.Fatalf("list disposable recovery sequences: %v", err)
	}
	for _, sequence := range sequences {
		if _, err := setupPool.Exec(`ALTER SEQUENCE ` + (pgx.Identifier{"public", sequence}).Sanitize() + ` OWNER TO ` + (pgx.Identifier{appRole}).Sanitize()); err != nil {
			t.Fatalf("assign application ownership of test sequence %q: %v", sequence, err)
		}
	}
	_ = cleanupUsers()
	if err := setupPool.Close(); err != nil {
		t.Fatalf("close schema setup pool: %v", err)
	}

	fixture := &postgresRecoveryFixture{
		database: database, maintenanceUser: parsed.User, maintenancePassword: parsed.Password,
		applicationRole: appRole, applicationPassword: appPassword,
		ordinaryOwner: ownerRole, ordinaryOwnerPassword: ownerPassword,
		userID: user.ID, oldHash: oldHash, newHash: newHash,
		unrelatedUserID: unrelatedUser.ID, unrelatedHash: unrelatedHash,
		targetSessionID: targetSessionID, targetTokenID: targetTokenID,
		unrelatedSessionID: unrelatedSessionID, unrelatedTokenID: unrelatedTokenID,
	}
	targetEndpoint := database
	if proxyCommitAck {
		fixture.commitAckProxy = startPostgresCommitAckProxy(t, parsed.Host, int(parsed.Port))
		targetEndpoint.Host = "127.0.0.1"
		targetEndpoint.Port = fixture.commitAckProxy.port
	}
	fixture.targetEndpoint = targetEndpoint
	fixture.targetPool, fixture.target, err = openPinnedRecoveryDatabase(targetEndpoint, parsed.User, parsed.Password, databaseName)
	if err != nil || fixture.target == nil {
		t.Fatal("open pinned recovery target connection")
	}
	if err := setRecoverySessionTimeouts(context.Background(), fixture.target); err != nil {
		t.Fatalf("bound target recovery session: %v", err)
	}
	controlName := postgresRecoveryControlDatabase("", databaseName)
	fixture.controlPool, fixture.control, err = openPinnedRecoveryDatabase(database, parsed.User, parsed.Password, controlName)
	if err != nil || fixture.control == nil {
		closePinnedRecoveryDatabase(fixture.targetPool, fixture.target)
		t.Fatal("open pinned recovery control connection")
	}
	if err := setRecoverySessionTimeouts(context.Background(), fixture.control); err != nil {
		t.Fatalf("bound control recovery session: %v", err)
	}
	t.Cleanup(func() { closePinnedRecoveryDatabase(fixture.controlPool, fixture.control) })
	t.Cleanup(func() { closePinnedRecoveryDatabase(fixture.targetPool, fixture.target) })
	ctx := context.Background()
	info, err := preflightPostgresAuthRecovery(ctx, fixture.target, fixture.control, database, controlName, fixture.userID,
		auth.OfflineRecoveryFeatures{AuthValue: true})
	if err != nil {
		t.Fatalf("disposable PostgreSQL recovery preflight: %v", err)
	}
	major := info.ServerVersion / 10000
	if major != 16 && major != 18 {
		t.Fatalf("PostgreSQL server major version = %d, want 16 or 18", major)
	}
	t.Logf("disposable PostgreSQL server version=%d database=%s OID=%d", info.ServerVersion, info.Database, info.DatabaseOID)
	fixture.info = info
	t.Cleanup(func() {
		_, _ = admin.Exec(`ALTER DATABASE ` + databaseName + ` WITH ALLOW_CONNECTIONS TRUE`)
	})
	return fixture
}

func openRecoveryTargetPool(t *testing.T, database config.DatabaseConfig, user, password string) *sqlx.DB {
	t.Helper()
	pool, err := openRecoveryTargetPoolError(database, user, password)
	if err != nil {
		t.Fatalf("open disposable PostgreSQL target pool: %v", err)
	}
	return pool
}

func openRecoveryTargetPoolError(database config.DatabaseConfig, user, password string) (*sqlx.DB, error) {
	endpoint := database
	endpoint.User, endpoint.Password = user, password
	dsn, err := recoveryPostgresDSN(endpoint)
	if err != nil {
		return nil, err
	}
	raw, err := db.OpenPostgres(dsn, 1, 1)
	if err != nil {
		return nil, err
	}
	pool := sqlx.NewDb(raw, "pgx")
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	return pool, nil
}

func (fixture *postgresRecoveryFixture) closeAdmission(t *testing.T) {
	t.Helper()
	if _, err := fixture.control.ExecContext(context.Background(), `ALTER DATABASE `+fixture.database.DBName+` WITH ALLOW_CONNECTIONS FALSE`); err != nil {
		t.Fatalf("DBA close target admission: %v", err)
	}
}

func (fixture *postgresRecoveryFixture) restoreAdmission(t *testing.T) {
	t.Helper()
	if _, err := fixture.control.ExecContext(context.Background(), `ALTER DATABASE `+fixture.database.DBName+` WITH ALLOW_CONNECTIONS TRUE`); err != nil {
		t.Fatalf("DBA restore target admission: %v", err)
	}
}

func requireRecoveryGate(t *testing.T, fixture *postgresRecoveryFixture) {
	t.Helper()
	if err := verifyPostgresRecoveryGate(context.Background(), fixture.target, fixture.control, fixture.info); err != nil {
		t.Fatalf("prove closed PostgreSQL recovery gate: %v", err)
	}
}

func requireDBAClosedGateWithoutTarget(t *testing.T, fixture *postgresRecoveryFixture) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var allowConnections bool
		if err := fixture.control.GetContext(context.Background(), &allowConnections,
			`SELECT datallowconn FROM pg_catalog.pg_database WHERE oid = $1`, fixture.info.DatabaseOID); err != nil {
			t.Fatalf("read DBA-controlled target admission state: %v", err)
		}
		var targetSessions int
		if err := fixture.control.GetContext(context.Background(), &targetSessions,
			`SELECT COUNT(*) FROM pg_catalog.pg_stat_activity WHERE datid = $1`, fixture.info.DatabaseOID); err != nil {
			t.Fatalf("read target sessions after recovery connection loss: %v", err)
		}
		if !allowConnections && targetSessions == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("target admission or a target connection remained after the recovery connection was lost")
}

func startFreshProvenRecoveryWindow(t *testing.T, fixture *postgresRecoveryFixture) {
	t.Helper()
	if fixture.targetPool != nil || fixture.target != nil {
		closePinnedRecoveryDatabase(fixture.targetPool, fixture.target)
		fixture.targetPool, fixture.target = nil, nil
	}
	fixture.restoreAdmission(t)
	targetPool, target, err := openPinnedRecoveryDatabase(fixture.database, fixture.maintenanceUser,
		fixture.maintenancePassword, fixture.database.DBName)
	if err != nil {
		t.Fatalf("open fresh recovery target connection: %v", err)
	}
	if err := setRecoverySessionTimeouts(context.Background(), target); err != nil {
		closePinnedRecoveryDatabase(targetPool, target)
		t.Fatalf("bound fresh recovery target session: %v", err)
	}
	controlName := postgresRecoveryControlDatabase("", fixture.database.DBName)
	info, err := preflightPostgresAuthRecovery(context.Background(), target, fixture.control, fixture.database,
		controlName, fixture.userID, auth.OfflineRecoveryFeatures{AuthValue: true})
	if err != nil {
		closePinnedRecoveryDatabase(targetPool, target)
		t.Fatalf("preflight fresh recovery target: %v", err)
	}
	fixture.targetPool, fixture.target, fixture.info = targetPool, target, info
	fixture.targetEndpoint = fixture.database
	fixture.closeAdmission(t)
	requireRecoveryGate(t, fixture)
}

func beginRecoveryFenceTransaction(t *testing.T, fixture *postgresRecoveryFixture) *sqlx.Tx {
	t.Helper()
	tx, err := fixture.target.BeginTxx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin PostgreSQL recovery transaction: %v", err)
	}
	if err := setRecoveryTransactionTimeouts(context.Background(), tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("set PostgreSQL recovery transaction timeouts: %v", err)
	}
	return tx
}

func assertPostgresRecoveryPassword(t *testing.T, fixture *postgresRecoveryFixture, expectedHash, password string) {
	t.Helper()
	var hash string
	if err := fixture.target.GetContext(context.Background(), &hash, `SELECT password_hash FROM auth_identities WHERE user_id = $1 AND provider = 'local'`, fixture.userID); err != nil {
		t.Fatalf("read local recovery password: %v", err)
	}
	if hash != expectedHash {
		t.Fatalf("password hash changed unexpectedly")
	}
	if err := auth.VerifyPassword(password, hash); err != nil {
		t.Fatalf("verify expected recovery password: %v", err)
	}
}
