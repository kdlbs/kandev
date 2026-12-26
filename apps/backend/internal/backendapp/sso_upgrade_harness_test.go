package backendapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/plugins"
)

const (
	ssoUpgradePriorRevision            = "a56c3eea74571fd69b15190db39f349849bee6da"
	ssoUpgradeOrder02PriorRevision     = "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713"
	ssoUpgradeOrder03PriorRevision     = "79fe054cfb9111e0585be78526c5fd16822efee6"
	ssoUpgradeOrder04PriorRevision     = "d644dac4783aa387ff09727083d3bda8cbc083aa"
	ssoUpgradeOrder05PriorRevision     = "5292bb9219da4b7b86107cfe478bbc5736319ca3"
	ssoUpgradeOrder06PriorRevision     = "2fa6783a19bb5030ad2b17544837afc8cb75cf63"
	ssoUpgradeControlRevision          = "b5d683e292bd3982a079a3bc94d930c2961cdced"
	ssoUpgradeOrder03ControlRevision   = "2414ef406edbf9efdad0f32394a96f1385e61e52"
	ssoUpgradeOrder04ControlRevision   = "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6"
	ssoUpgradeOrder05ControlRevision   = "5292bb9219da4b7b86107cfe478bbc5736319ca3"
	ssoUpgradeOrder06ControlRevision   = "cabaad17fe37d17665789095db3683ad616fea60"
	ssoUpgradeFixtureRevision          = "upgrade-01-prior-1"
	ssoUpgradeOrder02FixtureRevision   = "upgrade-02-prior-1"
	ssoUpgradeOrder03FixtureRevision   = "upgrade-03-prior-1"
	ssoUpgradeOrder04FixtureRevision   = "upgrade-04-prior-1"
	ssoUpgradeOrder05FixtureRevision   = "upgrade-05-prior-1"
	ssoUpgradeOrder06FixtureRevision   = "upgrade-06-prior-1"
	ssoUpgradePriorRevisionEnv         = "KANDEV_SSO_UPGRADE_PRIOR_REVISION"
	ssoUpgradeOrderEnv                 = "KANDEV_SSO_UPGRADE_ORDER"
	ssoUpgradeCellEnv                  = "KANDEV_SSO_UPGRADE_CELL"
	ssoUpgradeSQLiteFixture            = "testdata/team-sso/upgrade-01/prior-sqlite.sql"
	ssoUpgradePostgresFixture          = "testdata/team-sso/upgrade-01/prior-postgres.sql"
	ssoUpgradeManifestFixture          = "testdata/team-sso/upgrade-01/manifest.json"
	ssoUpgradeOrder02ManifestFixture   = "testdata/team-sso/upgrade-02/manifest.json"
	ssoUpgradeOrder03ManifestFixture   = "testdata/team-sso/upgrade-03/manifest.json"
	ssoUpgradeOrder04ManifestFixture   = "testdata/team-sso/upgrade-04/manifest.json"
	ssoUpgradeOrder05ManifestFixture   = "testdata/team-sso/upgrade-05/manifest.json"
	ssoUpgradeOrder06ManifestFixture   = "testdata/team-sso/upgrade-06/manifest.json"
	ssoUpgradeSeedPassword             = "correct-horse-battery"
	ssoUpgradePriorSourceEnv           = "KANDEV_SSO_UPGRADE_PRIOR_SOURCE"
	ssoUpgradeEditorOverlaySourceEnv   = "KANDEV_SSO_EDITOR_OVERLAY_SOURCE"
	ssoUpgradePriorBinaryOutputEnv     = "KANDEV_SSO_UPGRADE_PRIOR_BINARY_OUTPUT"
	ssoUpgradeControlBinaryOutputEnv   = "KANDEV_SSO_UPGRADE_CONTROL_BINARY_OUTPUT"
	ssoUpgradeCandidateBinaryOutputEnv = "KANDEV_SSO_UPGRADE_CANDIDATE_BINARY_OUTPUT"
)

var ssoUpgradePriorSourceDigests = map[string]string{
	"apps/backend/internal/plugins/sso.go":               "93b9dcfaa285835ffaae2544fd0a544a2ebed52e269017885fe19d58b22a675b",
	"apps/backend/internal/plugins/manifest/manifest.go": "1ec1100ae4d3fc792f67dc01d686624dc394202e099f97fddfa97ab68af22c7d",
	"pluginsdk/plugin.go":                                "d59324f1694558ba7bd8869860e853c4db20a81365af35d460a626fdd1faed94",
}

var ssoUpgradeOrder02PriorSourceDigests = map[string]string{
	"apps/backend/internal/plugins/sso.go":               "8d2b079bb75dae2af9a6c9dd53039fed8fb504f5317a3737a13804c2fd4aa182",
	"apps/backend/internal/plugins/manifest/manifest.go": "a9f208508cf59cf8f2bf27aa4a34b1daeee61fd5650a8948fc85bdacb76da60f",
	"pluginsdk/plugin.go":                                "cd81eddce5bedf414b7d49631d181053f2e34fc9615cecb613987dfe77c0bfdd",
}

var ssoUpgradeOrder03PriorSourceDigests = map[string]string{
	"apps/backend/internal/plugins/sso.go":               "642a9905a079281a97e3a5ac656cdaac03740e1b6a062bc632debaeefc90d832",
	"apps/backend/internal/plugins/manifest/manifest.go": "a9f208508cf59cf8f2bf27aa4a34b1daeee61fd5650a8948fc85bdacb76da60f",
	"pluginsdk/plugin.go":                                "cd81eddce5bedf414b7d49631d181053f2e34fc9615cecb613987dfe77c0bfdd",
}

var ssoUpgradeOrder04PriorSourceDigests = map[string]string{
	"apps/backend/internal/plugins/sso.go":               "642a9905a079281a97e3a5ac656cdaac03740e1b6a062bc632debaeefc90d832",
	"apps/backend/internal/plugins/manifest/manifest.go": "64568f6982750c78962879c09628d5a806d9b521f1bb55361a054ec6fc087b52",
	"pluginsdk/plugin.go":                                "cd81eddce5bedf414b7d49631d181053f2e34fc9615cecb613987dfe77c0bfdd",
}

var ssoUpgradeOrder05PriorSourceDigests = map[string]string{
	"apps/backend/internal/plugins/sso.go":               "9e1d02ce37691c3aeea1a6de858d76e370edc0c5ec84aab36565b700a0300a21",
	"apps/backend/internal/plugins/manifest/manifest.go": "64568f6982750c78962879c09628d5a806d9b521f1bb55361a054ec6fc087b52",
	"pluginsdk/plugin.go":                                "cd81eddce5bedf414b7d49631d181053f2e34fc9615cecb613987dfe77c0bfdd",
}

var ssoUpgradeOrder06PriorSourceDigests = map[string]string{
	"apps/backend/internal/plugins/sso.go":               "9e1d02ce37691c3aeea1a6de858d76e370edc0c5ec84aab36565b700a0300a21",
	"apps/backend/internal/plugins/manifest/manifest.go": "64568f6982750c78962879c09628d5a806d9b521f1bb55361a054ec6fc087b52",
	"pluginsdk/plugin.go":                                "cd81eddce5bedf414b7d49631d181053f2e34fc9615cecb613987dfe77c0bfdd",
}

func ssoUpgradeSelectedOrder() string {
	order := strings.TrimSpace(os.Getenv(ssoUpgradeOrderEnv))
	if order == "" {
		return "01"
	}
	return order
}

func ssoUpgradeEditorOverlaySource(t *testing.T) string {
	t.Helper()
	path := strings.TrimSpace(os.Getenv(ssoUpgradeEditorOverlaySourceEnv))
	if path == "" {
		t.Fatalf("deterministic editor store overlay is required; set %s", ssoUpgradeEditorOverlaySourceEnv)
	}
	absPath, err := filepath.Abs(path)
	require.NoError(t, err)
	info, err := os.Stat(absPath)
	require.NoError(t, err, "read deterministic editor store overlay")
	require.False(t, info.IsDir(), "deterministic editor store overlay must be a file")
	return absPath
}

func assertSSOEditorStoreSourceMatchesCandidate(t *testing.T, sourceDir, buildName string) {
	t.Helper()
	command := exec.Command("git", "rev-parse", "--show-toplevel")
	command.Dir = filepath.Join("..", "..", "..")
	repoRoot, err := command.Output()
	require.NoError(t, err)
	candidatePath := filepath.Join(strings.TrimSpace(string(repoRoot)), "apps/backend/internal/editors/store/sqlite.go")
	buildPath := filepath.Join(sourceDir, "apps/backend/internal/editors/store/sqlite.go")
	candidateSource, err := os.ReadFile(candidatePath)
	require.NoError(t, err, "read candidate editor store source")
	buildSource, err := os.ReadFile(buildPath)
	require.NoError(t, err, "read %s editor store source", buildName)
	candidateDigest := sha256.Sum256(candidateSource)
	buildDigest := sha256.Sum256(buildSource)
	require.Equalf(t, hex.EncodeToString(candidateDigest[:]), hex.EncodeToString(buildDigest[:]),
		"editor store source differs in %s build", buildName)
}

func ssoUpgradeSelectedPriorRevision() string {
	if revision := strings.TrimSpace(os.Getenv(ssoUpgradePriorRevisionEnv)); revision != "" {
		return revision
	}
	switch ssoUpgradeSelectedOrder() {
	case "02":
		return ssoUpgradeOrder02PriorRevision
	case "03":
		return ssoUpgradeOrder03PriorRevision
	case "04":
		return ssoUpgradeOrder04PriorRevision
	case "05":
		return ssoUpgradeOrder05PriorRevision
	case "06":
		return ssoUpgradeOrder06PriorRevision
	default:
		return ssoUpgradePriorRevision
	}
}

func ssoUpgradeSelectedControlRevision() string {
	return ssoUpgradeControlRevisionForOrder(ssoUpgradeSelectedOrder())
}

func ssoUpgradeControlRevisionForOrder(order string) string {
	switch order {
	case "03":
		return ssoUpgradeOrder03ControlRevision
	case "04":
		return ssoUpgradeOrder04ControlRevision
	case "05":
		return ssoUpgradeOrder05ControlRevision
	case "06":
		return ssoUpgradeOrder06ControlRevision
	default:
		return ssoUpgradeControlRevision
	}
}

func ssoUpgradeManifestForOrder(t *testing.T, order string) (string, string) {
	t.Helper()
	switch order {
	case "01":
		return ssoUpgradeManifestFixture, ssoUpgradeFixtureRevision
	case "02":
		return ssoUpgradeOrder02ManifestFixture, ssoUpgradeOrder02FixtureRevision
	case "03":
		return ssoUpgradeOrder03ManifestFixture, ssoUpgradeOrder03FixtureRevision
	case "04":
		return ssoUpgradeOrder04ManifestFixture, ssoUpgradeOrder04FixtureRevision
	case "05":
		return ssoUpgradeOrder05ManifestFixture, ssoUpgradeOrder05FixtureRevision
	case "06":
		return ssoUpgradeOrder06ManifestFixture, ssoUpgradeOrder06FixtureRevision
	default:
		t.Fatalf("unsupported SSO upgrade order %q", order)
		return "", ""
	}
}

type ssoUpgradeBuild struct {
	Name      string
	Revision  string
	SourceDir string
}

type ssoUpgradeMode struct {
	Auth         bool
	MultiTenancy bool
	LegacyPlugin bool
	UsageHistory bool
}

type ssoUpgradeCell struct {
	Name   string
	Engine string
	Mode   ssoUpgradeMode
}

type ssoUpgradeHarness struct {
	order              string
	prior              ssoUpgradeBuild
	control            ssoUpgradeBuild
	candidate          ssoUpgradeBuild
	fixtureRevision    string
	priorBinary        string
	controlBinary      string
	priorOverlayPath   string
	controlOverlayPath string
	report             *ssoUpgradeReport
}

type ssoUpgradePriorRequest struct {
	Action     string           `json:"action"`
	Revision   string           `json:"revision,omitempty"`
	Engine     string           `json:"engine"`
	Home       string           `json:"home"`
	Mode       ssoUpgradeMode   `json:"mode"`
	SQLitePath string           `json:"sqlite_path,omitempty"`
	Postgres   postgresConnInfo `json:"postgres,omitempty"`
	PostgresDB string           `json:"postgres_database,omitempty"`
	ResultPath string           `json:"result_path,omitempty"`
}

type ssoUpgradeReport struct {
	FixtureRevision string                           `json:"fixture_revision"`
	PriorRevision   string                           `json:"prior_revision"`
	ControlRevision string                           `json:"control_revision"`
	CandidateRev    string                           `json:"candidate_revision"`
	Provenance      *ssoUpgradeReportProvenance      `json:"provenance,omitempty"`
	Cells           map[string]*ssoUpgradeCellReport `json:"cells"`
}

type ssoUpgradeBuildProvenance struct {
	Revision     string `json:"revision"`
	SourceTree   string `json:"source_tree"`
	SourceDigest string `json:"source_digest,omitempty"`
	BinarySHA256 string `json:"binary_sha256"`
}

type ssoUpgradeReportProvenance struct {
	Prior                   ssoUpgradeBuildProvenance `json:"prior"`
	Control                 ssoUpgradeBuildProvenance `json:"control"`
	Candidate               ssoUpgradeBuildProvenance `json:"candidate"`
	EditorOverlaySHA        string                    `json:"editor_overlay_sha256"`
	PriorHelperOverlaySHA   string                    `json:"prior_helper_overlay_sha256"`
	ControlHelperOverlaySHA string                    `json:"control_helper_overlay_sha256"`
	CandidateOverlaySHA     string                    `json:"candidate_overlay_sha256"`
	OIDCArchiveSHA          string                    `json:"oidc_archive_sha256"`
	OIDCArchiveBytes        int64                     `json:"oidc_archive_bytes"`
	OIDCPackageTree         string                    `json:"oidc_package_tree"`
}

type ssoUpgradeCellReport struct {
	Engine         string                      `json:"engine"`
	EngineVersion  string                      `json:"engine_version"`
	Checkpoints    map[string]*ssoUpgradeCheck `json:"checkpoints"`
	BaselineProbes *ssoCellProbes              `json:"baseline_probes"`
	RetryEffects   map[string]int              `json:"retry_effects,omitempty"`
}

type ssoUpgradeCheck struct {
	Revision       string            `json:"revision"`
	SchemaVersion  string            `json:"schema_version"`
	TableCount     int               `json:"table_count"`
	TableDigest    string            `json:"table_digest"`
	FileDigest     string            `json:"file_digest"`
	ProbeDigest    string            `json:"probe_digest"`
	MatchBaseline  bool              `json:"match_baseline"`
	Details        map[string]string `json:"details,omitempty"`
	tableDigests   map[string]string
	tableRowCounts map[string]int
}

type ssoUpgradeTarget struct {
	engine    string
	root      string
	home      string
	cfg       *config.Config
	dbInfo    postgresConnInfo
	pgDBName  string
	adminDSN  string
	rawDBOnce sync.Once
	rawDBConn *sqlx.DB
	rawDBErr  error
}

func newSSOUpgradeTarget(t *testing.T, engine string) *ssoUpgradeTarget {
	t.Helper()
	root, err := os.MkdirTemp(t.TempDir(), "sso-upgrade-"+engine+"-")
	require.NoError(t, err)
	home := filepath.Join(root, "home")
	require.NoError(t, os.MkdirAll(filepath.Join(home, "data"), 0o700))
	target := &ssoUpgradeTarget{engine: engine, root: root, home: home}
	if filepath.Dir(home) == os.TempDir() || strings.Contains(home, string(filepath.Separator)+".kandev"+string(filepath.Separator)) {
		t.Fatalf("refusing shared upgrade home target %q", home)
	}
	switch engine {
	case "sqlite":
		path := filepath.Join(home, "data", "kandev.db")
		target.cfg = &config.Config{HomeDir: home}
		target.cfg.Database.Driver = "sqlite"
		target.cfg.Database.Path = path
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("preserving failed upgrade SQLite target %s", root)
				return
			}
			_ = os.RemoveAll(root)
		})
	case "postgres":
		if target.adminDSN == "" {
			target.adminDSN = os.Getenv("KANDEV_TEST_POSTGRES_DSN")
		}
		if target.adminDSN == "" {
			t.Fatal("KANDEV_TEST_POSTGRES_DSN is required; upgrade-01 never skips PostgreSQL cells")
		}
		info, err := parsePostgresConnInfo(target.adminDSN)
		require.NoError(t, err)
		target.dbInfo = info
		target.pgDBName = "kandev_sso_upgrade_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if !strings.HasPrefix(target.pgDBName, "kandev_sso_upgrade_") {
			t.Fatal("refusing shared PostgreSQL target")
		}
		admin := openPostgresAdmin(t, target.adminDSN)
		if _, err := admin.Exec("CREATE DATABASE " + target.pgDBName); err != nil {
			t.Fatalf("create isolated PostgreSQL upgrade database: %v", err)
		}
		t.Cleanup(func() {
			_, _ = admin.Exec("DROP DATABASE IF EXISTS " + target.pgDBName + " WITH (FORCE)")
		})
		target.cfg = &config.Config{HomeDir: home}
		target.cfg.Database = config.DatabaseConfig{
			Driver: "postgres", Host: info.Host, Port: info.Port, User: info.User,
			Password: info.Password, DBName: target.pgDBName, SSLMode: info.SSLMode,
			MaxConns: 3, MinConns: 1,
		}
	default:
		t.Fatalf("unknown upgrade engine %q", engine)
	}
	return target
}

func (target *ssoUpgradeTarget) rawDB(t *testing.T) *sqlx.DB {
	t.Helper()
	target.rawDBOnce.Do(func() {
		var conn *sql.DB
		var driver string
		if target.engine == "sqlite" {
			conn, target.rawDBErr = sql.Open("sqlite3", target.cfg.Database.Path)
			driver = "sqlite3"
		} else {
			dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s default_query_exec_mode=simple_protocol",
				target.dbInfo.Host, target.dbInfo.Port, target.dbInfo.User, target.dbInfo.Password,
				target.pgDBName, target.dbInfo.SSLMode)
			conn, target.rawDBErr = sql.Open("pgx", dsn)
			driver = "pgx"
		}
		if target.rawDBErr != nil {
			return
		}
		conn.SetMaxOpenConns(1)
		if target.engine == "sqlite" {
			_, _ = conn.Exec(`PRAGMA synchronous = OFF`)
		}
		target.rawDBConn = sqlx.NewDb(conn, driver)
		t.Cleanup(func() { _ = target.rawDBConn.Close() })
	})
	require.NoError(t, target.rawDBErr)
	return target.rawDBConn
}

func (target *ssoUpgradeTarget) priorSchemaScript(t *testing.T) string {
	t.Helper()
	path := ssoUpgradeSQLiteFixture
	if target.engine == "postgres" {
		path = ssoUpgradePostgresFixture
	}
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return filterPriorSchemaSQL(target.engine, string(data))
}

func (target *ssoUpgradeTarget) applySchemaScript(t *testing.T, tx *sqlx.Tx, script string) {
	t.Helper()
	if _, err := tx.Exec(script); err == nil {
		return
	} else if target.engine == "sqlite" {
		t.Fatalf("apply prior sqlite schema: %v", err)
	}
	for _, statement := range ssoSplitSQL(script) {
		if _, execErr := tx.Exec(statement); execErr != nil {
			t.Fatalf("apply prior %s schema statement: %v\n%s", target.engine, execErr, truncateSQL(statement))
		}
	}
}

func (target *ssoUpgradeTarget) applyPriorSchema(t *testing.T) {
	t.Helper()
	raw := target.rawDB(t)
	tx, err := raw.Beginx()
	require.NoError(t, err)
	target.applySchemaScript(t, tx, target.priorSchemaScript(t))
	require.NoError(t, tx.Commit())
}

func filterPriorSchemaSQL(engine, script string) string {
	if engine == "sqlite" {
		return script
	}
	var out []string
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(line, "\\") {
			continue
		}
		if strings.HasPrefix(line, "SET ") || strings.HasPrefix(line, "SELECT pg_catalog.set_config") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func ssoSplitSQL(script string) []string {
	var statements []string
	var current strings.Builder
	inSingle := false
	inLineComment := false
	dollarTag := ""
	for index := 0; index < len(script); index++ {
		char := script[index]
		if inLineComment {
			current.WriteByte(char)
			if char == '\n' {
				inLineComment = false
			}
			continue
		}
		if dollarTag != "" {
			if strings.HasPrefix(script[index:], dollarTag) {
				current.WriteString(dollarTag)
				index += len(dollarTag) - 1
				dollarTag = ""
				continue
			}
			current.WriteByte(char)
			continue
		}
		if !inSingle && char == '-' && index+1 < len(script) && script[index+1] == '-' {
			inLineComment = true
			current.WriteByte(char)
			continue
		}
		if !inSingle && char == '$' {
			if tag := ssoDollarQuoteTag(script[index:]); tag != "" {
				dollarTag = tag
				current.WriteString(tag)
				index += len(tag) - 1
				continue
			}
		}
		if char == '\'' {
			inSingle = !inSingle
		}
		if char == ';' && !inSingle {
			stmt := strings.TrimSpace(current.String())
			if stmt != "" {
				statements = append(statements, stmt)
			}
			current.Reset()
			continue
		}
		current.WriteByte(char)
	}
	if stmt := strings.TrimSpace(current.String()); stmt != "" {
		statements = append(statements, stmt)
	}
	return statements
}

func ssoDollarQuoteTag(rest string) string {
	if !strings.HasPrefix(rest, "$") {
		return ""
	}
	for index := 1; index < len(rest); index++ {
		char := rest[index]
		if char == '$' {
			return rest[:index+1]
		}
		if !isDollarQuoteTagByte(char) {
			return ""
		}
	}
	return ""
}

func isDollarQuoteTagByte(char byte) bool {
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '_'
}

func truncateSQL(statement string) string {
	if len(statement) > 300 {
		return statement[:300] + "..."
	}
	return statement
}

type ssoUpgradeRuntime struct {
	target   *ssoUpgradeTarget
	pool     *db.Pool
	repos    *Repositories
	authSvc  *auth.Service
	pluginSv *plugins.Service
	cleanups []func() error
	closed   bool
}

func (rt *ssoUpgradeRuntime) close() error {
	if rt.closed {
		return nil
	}
	rt.closed = true
	var errs []error
	for index := len(rt.cleanups) - 1; index >= 0; index-- {
		if rt.cleanups[index] != nil {
			if err := rt.cleanups[index](); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (h *ssoUpgradeHarness) boot(ctx context.Context, build ssoUpgradeBuild, target *ssoUpgradeTarget, cell ssoUpgradeCell) (*ssoUpgradeRuntime, error) {
	log := newTestLogger()
	cfg := &config.Config{HomeDir: target.home}
	cfg.Database = target.cfg.Database
	cfg.Features.Auth = cell.Mode.Auth
	cfg.Features.MultiTenancy = cell.Mode.MultiTenancy
	cfg.Features.UsageHistory = cell.Mode.UsageHistory
	cfg.Auth.SessionTTLHours = 720
	pool, repos, cleanups, err := provideRepositories(ctx, cfg, log, build.Revision)
	if err != nil {
		for i := len(cleanups) - 1; i >= 0; i-- {
			if cleanups[i] != nil {
				_ = cleanups[i]()
			}
		}
		return nil, err
	}
	if cfg.Features.Auth != cell.Mode.Auth ||
		cfg.Features.MultiTenancy != cell.Mode.MultiTenancy ||
		cfg.Features.UsageHistory != cell.Mode.UsageHistory {
		for i := len(cleanups) - 1; i >= 0; i-- {
			if cleanups[i] != nil {
				_ = cleanups[i]()
			}
		}
		return nil, fmt.Errorf(
			"resolved feature flags do not match selected SSO upgrade cell %s: got auth=%t multi_tenancy=%t usage_history=%t, want auth=%t multi_tenancy=%t usage_history=%t",
			cell.Name,
			cfg.Features.Auth, cfg.Features.MultiTenancy, cfg.Features.UsageHistory,
			cell.Mode.Auth, cell.Mode.MultiTenancy, cell.Mode.UsageHistory,
		)
	}
	rt := &ssoUpgradeRuntime{target: target, pool: pool, repos: repos, cleanups: cleanups}
	fail := func(err error) (*ssoUpgradeRuntime, error) {
		_ = rt.close()
		return nil, err
	}
	orgSvc, err := buildOrgService(cfg, pool, repos, nil, log)
	err = recordRequiredStore(ctx, repos.RequiredStores, "organizations", err)
	if err != nil {
		return fail(fmt.Errorf("org service: %w", err))
	}
	if _, err := orgSvc.EnsureDefaultOrg(ctx, "Default organization"); err != nil {
		return fail(fmt.Errorf("tenancy migration: %w", err))
	}
	if _, err := buildOrgUnitService(pool, repos.Task, repos.UserAccounts, log); err != nil {
		return fail(fmt.Errorf("org unit service: %w", err))
	}
	authSvc, err := provideAuthService(ctx, cfg, nil, repos, log)
	if err != nil {
		return fail(fmt.Errorf("auth service: %w", err))
	}
	authSvc.SetAdminCreatedHook(orgSvc.ClaimSetupAdmin)
	authSvc.SetOrgStatusChecker(organizationStatusChecker(orgSvc))
	rt.authSvc = authSvc
	pluginSvc, pluginCleanup, err := plugins.Provide(cfg, pool, nil, nil, log)
	if err != nil {
		return fail(fmt.Errorf("plugin service: %w", err))
	}
	rt.pluginSv = pluginSvc
	if pluginCleanup != nil {
		rt.cleanups = append(rt.cleanups, pluginCleanup)
	}
	if cell.Mode.MultiTenancy && !cell.Mode.Auth {
		return fail(errors.New("invalid cell: tenancy requires auth"))
	}
	recordSchemaVersion(pool.Writer(), target.engine, build.Revision, log)
	return rt, nil
}

func (h *ssoUpgradeHarness) preparePriorBinary(t *testing.T) {
	t.Helper()
	sourceDir := strings.TrimSpace(os.Getenv(ssoUpgradePriorSourceEnv))
	if sourceDir == "" {
		t.Fatalf("pinned prior source is required; set %s to the extracted %s source tree", ssoUpgradePriorSourceEnv, h.prior.Revision)
	}
	absSource, err := filepath.Abs(sourceDir)
	require.NoError(t, err)
	expectedDigests := ssoUpgradePriorSourceDigests
	switch h.order {
	case "02":
		expectedDigests = ssoUpgradeOrder02PriorSourceDigests
	case "03":
		expectedDigests = ssoUpgradeOrder03PriorSourceDigests
	case "04":
		expectedDigests = ssoUpgradeOrder04PriorSourceDigests
	case "05":
		expectedDigests = ssoUpgradeOrder05PriorSourceDigests
	case "06":
		expectedDigests = ssoUpgradeOrder06PriorSourceDigests
	}
	if err := validateSSOUpgradePriorSourceDigests(absSource, expectedDigests); err != nil {
		t.Fatalf("validate full-history prior source for order %s: %v", h.order, err)
	}
	if _, err := os.Stat(filepath.Join(absSource, "apps/backend/go.mod")); err != nil {
		t.Fatalf("prior source %s must contain apps/backend and pluginsdk: %v", absSource, err)
	}
	if _, err := os.Stat(filepath.Join(absSource, "pluginsdk/go.mod")); err != nil {
		t.Fatalf("prior source %s must contain apps/backend and pluginsdk: %v", absSource, err)
	}
	assertSSOEditorStoreSourceMatchesCandidate(t, absSource, "historical prior")
	h.prior.SourceDir = absSource
	buildDir := t.TempDir()
	if outputDir := strings.TrimSpace(os.Getenv(ssoUpgradePriorBinaryOutputEnv)); outputDir != "" {
		require.NoError(t, os.MkdirAll(outputDir, 0o700))
		buildDir = outputDir
	}
	packageDir, err := os.Getwd()
	require.NoError(t, err)
	packageDir, err = filepath.Abs(packageDir)
	require.NoError(t, err)
	overlay := ssoUpgradeTestOverlayReplacements(
		absSource, packageDir, ssoUpgradePriorOverlayTestFiles(), ssoUpgradeEditorOverlaySource(t),
	)
	overlayPath := filepath.Join(buildDir, "overlay.json")
	overlayBytes, err := json.Marshal(struct {
		Replace map[string]string
	}{Replace: overlay})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(overlayPath, overlayBytes, 0o600))
	h.priorOverlayPath = overlayPath
	h.priorBinary = filepath.Join(buildDir, "prior-backendapp.test")
	t.Setenv("KANDEV_TEST_SSO_LEGACY_BINARY", h.priorBinary)
	command := exec.Command("go", "test", "-p=1", "-trimpath", "-tags", "fts5", "-overlay", overlayPath,
		"-c", "-o", h.priorBinary, "./internal/backendapp")
	command.Dir = filepath.Join(absSource, "apps/backend")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("compile pinned prior backendapp test helper (%s): %v\n%s", h.prior.Revision, err, output)
	}
}

func ssoUpgradePriorOverlayTestFiles() []string {
	return []string{
		"sso_upgrade_harness_test.go", "sso_upgrade_snapshot_test.go", "sso_upgrade_seed_test.go",
		"sso_upgrade_prior_runner_test.go", "sso_upgrade_access_test.go", "sso_upgrade_legacy_test.go",
		"sso_upgrade_overlay_support_test.go",
	}
}

func validateSSOUpgradePriorSourceDigests(sourceDir string, expectedDigests map[string]string) error {
	if sourceDir == "" || len(expectedDigests) == 0 {
		return errors.New("pinned prior source directory and digests are required")
	}
	for relative, expected := range expectedDigests {
		data, err := os.ReadFile(filepath.Join(sourceDir, filepath.FromSlash(relative)))
		if err != nil {
			return fmt.Errorf("read pinned prior source %s: %w", relative, err)
		}
		digest := sha256.Sum256(data)
		actual := hex.EncodeToString(digest[:])
		if actual != expected {
			return fmt.Errorf("prior source mismatch at %s: got %s want %s", relative, actual, expected)
		}
	}
	return nil
}
func (h *ssoUpgradeHarness) runPriorAction(t *testing.T, target *ssoUpgradeTarget, cell ssoUpgradeCell, action string) *ssoCellProbes {
	t.Helper()
	return h.runBuildAction(t, h.prior, h.priorBinary, target, cell, action)
}

func (h *ssoUpgradeHarness) runControlAction(t *testing.T, target *ssoUpgradeTarget, cell ssoUpgradeCell, action string) *ssoCellProbes {
	t.Helper()
	return h.runBuildAction(t, h.control, h.controlBinary, target, cell, action)
}

func (h *ssoUpgradeHarness) runBuildAction(
	t *testing.T, build ssoUpgradeBuild, binary string, target *ssoUpgradeTarget, cell ssoUpgradeCell, action string,
) *ssoCellProbes {
	t.Helper()
	require.NotEmpty(t, binary, "%s helper binary must be built before running upgrade cells", build.Name)
	resultPath := filepath.Join(t.TempDir(), build.Name+"-probes.json")
	request := ssoUpgradePriorRequest{
		Action: action, Revision: build.Revision, Engine: target.engine, Home: target.home, Mode: cell.Mode,
		SQLitePath: target.cfg.Database.Path, Postgres: target.dbInfo,
		PostgresDB: target.pgDBName, ResultPath: resultPath,
	}
	requestData, err := json.Marshal(request)
	require.NoError(t, err)
	command := exec.Command(binary, "-test.v", "-test.run=^TestSSOPriorUpgradeBaselineRunner$")
	command.Dir = filepath.Join(build.SourceDir, "apps/backend/internal/backendapp")
	command.Env = append(os.Environ(), "KANDEV_SSO_UPGRADE_PRIOR_RUNNER=1")
	command.Stdin = bytes.NewReader(requestData)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("pinned %s runtime %s %s action failed: %v\n%s", build.Name, cell.Name, action, err, output)
	}
	if action != "probe" {
		return nil
	}
	data, err := os.ReadFile(resultPath)
	require.NoError(t, err, "prior probe result")
	var probes ssoCellProbes
	require.NoError(t, json.Unmarshal(data, &probes))
	return &probes
}

func ssoHashPassword(t *testing.T, password string) string {
	t.Helper()
	hash, err := auth.HashPassword(password)
	require.NoError(t, err)
	return hash
}

func ssoSeedUserRow(id, email, role, status, orgID string, operator bool) map[string]any {
	operatorFlag := 0
	if operator {
		operatorFlag = 1
	}
	return map[string]any{
		"id": id, "email": email, "display_name": "Seed " + id, "role": role, "status": status,
		"org_id": orgID, "is_operator": operatorFlag, "settings": "{}", "settings_revision": 0,
		"created_at": ssoSeedTime(), "updated_at": ssoSeedTime(),
	}
}

func ssoSeedTime() time.Time {
	return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
}
