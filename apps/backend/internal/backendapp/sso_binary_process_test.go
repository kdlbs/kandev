//go:build linux

package backendapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	_ "github.com/mattn/go-sqlite3"
)

type ssoRollbackProcess struct {
	cmd     *exec.Cmd
	baseURL string
	logPath string
	logFile *os.File
	waited  chan struct{}
	waitErr error
	secrets []string
}

func ssoRollbackProcessFor(t *testing.T, root string, target *ssoRollbackTarget, binary, logPath string, candidate bool) *ssoRollbackProcess {
	t.Helper()
	port := target.serverPort
	command := exec.Command(binary, "__backend")
	command.Dir = target.root
	command.Env = ssoRollbackProcessEnv(t, root, target, binary, port, candidate)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatalf("create process log: %v", err)
	}
	command.Stdout = logFile
	command.Stderr = logFile
	process := &ssoRollbackProcess{
		cmd: command, baseURL: fmt.Sprintf("http://127.0.0.1:%d", port), logPath: logPath, logFile: logFile, waited: make(chan struct{}),
	}
	t.Cleanup(func() {
		_ = process.stop()
		_ = process.logText()
	})
	return process
}

func (p *ssoRollbackProcess) start() error {
	if err := p.cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", p.cmd.Path, err)
	}
	go func() {
		p.waitErr = p.cmd.Wait()
		close(p.waited)
	}()
	if err := p.logFile.Close(); err != nil {
		return fmt.Errorf("close parent process log handle: %w", err)
	}
	p.logFile = nil
	deadline := time.NewTimer(60 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	client := &http.Client{Timeout: time.Second}
	for {
		select {
		case <-p.waited:
			return fmt.Errorf("process exited before readiness: %v; log: %s", p.waitErr, p.logText())
		case <-deadline.C:
			_ = p.stop()
			return fmt.Errorf("process did not become ready; log: %s", p.logText())
		case <-ticker.C:
			response, err := client.Get(p.baseURL + "/ready")
			if err != nil {
				continue
			}
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return p.settleAfterReadiness()
			}
		}
	}
}

func (p *ssoRollbackProcess) settleAfterReadiness() error {
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-p.waited:
		return fmt.Errorf("process exited during startup activation: %v; log: %s", p.waitErr, p.logText())
	case <-timer.C:
		select {
		case <-p.waited:
			return fmt.Errorf("process exited after readiness: %v; log: %s", p.waitErr, p.logText())
		default:
			return nil
		}
	}
}

func (p *ssoRollbackProcess) stop() error {
	if p.cmd.Process == nil {
		if p.logFile != nil {
			_ = p.logFile.Close()
			p.logFile = nil
		}
		return nil
	}
	select {
	case <-p.waited:
		return p.waitErr
	default:
	}
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-p.waited:
	case <-time.After(10 * time.Second):
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		<-p.waited
		return fmt.Errorf("process did not stop after SIGTERM; log: %s", p.logText())
	}
	if p.waitErr != nil {
		return fmt.Errorf("process exited unsuccessfully: %w; log: %s", p.waitErr, p.logText())
	}
	return nil
}

func (p *ssoRollbackProcess) addSecrets(values ...string) {
	for _, value := range values {
		if value != "" {
			p.secrets = append(p.secrets, value)
		}
	}
}

func (p *ssoRollbackProcess) logText() string {
	text := ssoRollbackSanitizeLog(p.logPath, p.secrets)
	internalPath := filepath.Join(filepath.Dir(p.logPath), "home", "logs", "backend-logs.log")
	internal := ssoRollbackSanitizeLog(internalPath, p.secrets)
	if internal != "" {
		text += "\n" + internal
	}
	return text
}

func ssoRollbackSanitizeLog(path string, secrets []string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	text := string(data)
	for _, secret := range secrets {
		text = strings.ReplaceAll(text, secret, "<redacted>")
	}
	_ = os.WriteFile(path, []byte(text), 0o600)
	return text
}

func ssoRollbackProcessEnv(t *testing.T, root string, target *ssoRollbackTarget, binary string, port int, candidate bool) []string {
	t.Helper()
	env := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok && !strings.HasPrefix(key, "KANDEV_") && key != "HOME" && key != "TMPDIR" {
			env[key] = value
		}
	}
	binDir := filepath.Dir(binary)
	values := map[string]string{
		"HOME": target.root, "TMPDIR": target.root, "KANDEV_HOME_DIR": target.homeDir, "KANDEV_SERVER_HOST": "127.0.0.1",
		"KANDEV_SERVER_PORT": fmt.Sprint(port), "KANDEV_MOCK_AGENT": "only", "KANDEV_MOCK_AGENT_MCP": "false",
		"KANDEV_MOCK_GITHUB": "true", "KANDEV_MOCK_GITLAB": "true", "KANDEV_MOCK_JIRA": "true",
		"KANDEV_MOCK_LINEAR": "true", "KANDEV_FEATURES_AGENT_SURVIVAL": "false", "KANDEV_DOCKER_ENABLED": "false",
		"KANDEV_E2E_MOCK": "true", "KANDEV_FEATURES_AUTH": "true", "KANDEV_WORKTREE_ENABLED": "false",
		"KANDEV_LOG_LEVEL": "warn", "PATH": binDir + string(os.PathListSeparator) + env["PATH"],
	}
	agentInstanceBase := ssoRollbackFreePort(t)
	values["AGENTCTL_PORT"] = fmt.Sprint(ssoRollbackFreePort(t))
	values["AGENTCTL_INSTANCE_PORT_BASE"] = fmt.Sprint(agentInstanceBase)
	values["AGENTCTL_INSTANCE_PORT_MAX"] = fmt.Sprint(agentInstanceBase + 100)
	if target.engine == "postgres" {
		values["KANDEV_DATABASE_DRIVER"] = "postgres"
		values["KANDEV_DATABASE_HOST"] = target.pgConfig.Host
		values["KANDEV_DATABASE_PORT"] = fmt.Sprint(target.pgConfig.Port)
		values["KANDEV_DATABASE_USER"] = target.pgConfig.User
		values["KANDEV_DATABASE_PASSWORD"] = target.pgConfig.Password
		values["KANDEV_DATABASE_DBNAME"] = target.dbName
		values["KANDEV_DATABASE_SSLMODE"] = "disable"
	} else {
		values["KANDEV_DATABASE_DRIVER"] = "sqlite"
		values["KANDEV_DATABASE_PATH"] = target.dbPath
	}
	if candidate {
		values["KANDEV_WEB_DIST_DIR"] = filepath.Join(ssoRollbackRepoRoot(t), "apps", "web", "dist")
	}
	for key, value := range values {
		env[key] = value
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, key+"="+env[key])
	}
	return out
}

func ssoRollbackExpectVersions(t *testing.T, target *ssoRollbackTarget, expectedAuth, expectedGrants int) {
	t.Helper()
	var authVersion, grantVersion int
	var identity, session string

	if target.engine == "postgres" {
		identity, session, authVersion, grantVersion = postgresRollbackState(t, target)
	} else {
		identity, session, authVersion, grantVersion = sqliteRollbackState(t, target)
	}
	if target.identity == "" {
		target.identity, target.session = identity, session
	}
	if target.identity != identity || target.session != session || session == "" {
		t.Fatal("database or session identity changed")
	}
	t.Logf("database=%s session_id=%s profile=%d/%d", identity, session, authVersion, grantVersion)
	if authVersion != expectedAuth || grantVersion != expectedGrants {
		t.Fatalf("%s schema pair = %d/%d, want %d/%d", target.engine, authVersion, grantVersion, expectedAuth, expectedGrants)
	}
}

func ssoRollbackVerifyRelease(t *testing.T, binary string) {
	t.Helper()
	output, err := exec.Command(binary, "--version").CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "v0.110.0" {
		t.Fatalf("release binary identity = %q, err=%v; want v0.110.0 (%s)", strings.TrimSpace(string(output)), err, ssoRollbackReleaseCommit)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(binary), "agentctl")); err != nil {
		t.Fatalf("matching release agentctl is unavailable beside the binary: %v", err)
	}
}

func ssoRollbackVerifyDigest(binary, expected string) error {
	if expected != "5a75303ecda03185417e1de5ed90a258c7ce262cc47c5fe6616e19cd9392bbb2" {
		return errors.New("KANDEV_RELEASE_SHA256 must contain the verified binary SHA-256")
	}
	got, err := ssoRollbackFileSHA256(binary)
	if err != nil {
		return err
	}
	if got != expected {
		return fmt.Errorf("release binary SHA-256 = %s, want %s", got, expected)
	}
	return nil
}

func ssoRollbackFileSHA256(binary string) (string, error) {
	file, err := os.Open(binary)
	if err != nil {
		return "", fmt.Errorf("open binary for hash: %w", err)
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("hash binary: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func ssoRollbackRequiredAbsPath(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" || !filepath.IsAbs(value) {
		t.Fatalf("%s must be an absolute path", name)
	}
	return value
}

func ssoRollbackRequireBinary(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		t.Fatalf("binary %q is unavailable or not executable: %v", path, err)
	}
}

func ssoRollbackRepoRoot(t *testing.T) string {
	t.Helper()
	output, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("read repository root: %v", err)
	}
	return strings.TrimSpace(string(output))
}

func ssoRollbackGitHead(t *testing.T, root string) string {
	t.Helper()
	output, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("read repository HEAD: %v", err)
	}
	return strings.TrimSpace(string(output))
}

func ssoRollbackFreePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve local port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("release local port: %v", err)
	}
	return port
}

func ssoRollbackNonce(t *testing.T) string {
	t.Helper()
	var value [8]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatalf("generate test identity: %v", err)
	}
	return hex.EncodeToString(value[:])
}

func postgresRollbackState(t *testing.T, target *ssoRollbackTarget) (identity, session string, authVersion, grantVersion int) {
	t.Helper()
	const sessionQuery = "SELECT id FROM auth_sessions"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, target.pgConfig.Copy())
	if err != nil {
		t.Fatalf("connect PostgreSQL schema probe: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if err := conn.QueryRow(ctx, "SELECT oid::text FROM pg_database WHERE datname=current_database()").Scan(&identity); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, sessionQuery).Scan(&session); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, "SELECT version FROM auth_sso_schema_version WHERE id = 1").Scan(&authVersion); err != nil {
		t.Fatalf("read PostgreSQL auth SSO version: %v", err)
	}
	if err := conn.QueryRow(ctx, "SELECT version FROM sso_unit_grant_schema_version WHERE id = 1").Scan(&grantVersion); err != nil {
		t.Fatalf("read PostgreSQL grant SSO version: %v", err)
	}
	return identity, session, authVersion, grantVersion
}

func sqliteRollbackState(t *testing.T, target *ssoRollbackTarget) (identity, session string, authVersion, grantVersion int) {
	t.Helper()
	const sessionQuery = "SELECT id FROM auth_sessions"
	info, err := os.Stat(target.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	st := info.Sys().(*syscall.Stat_t)
	identity = fmt.Sprintf("%d/%d", st.Dev, st.Ino)
	conn, err := sql.Open("sqlite3", "file:"+target.dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open SQLite schema probe: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.QueryRow(sessionQuery).Scan(&session); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow("SELECT version FROM auth_sso_schema_version WHERE id = 1").Scan(&authVersion); err != nil {
		t.Fatalf("read SQLite auth SSO version: %v", err)
	}
	if err := conn.QueryRow("SELECT version FROM sso_unit_grant_schema_version WHERE id = 1").Scan(&grantVersion); err != nil {
		t.Fatalf("read SQLite grant SSO version: %v", err)
	}
	return identity, session, authVersion, grantVersion
}
