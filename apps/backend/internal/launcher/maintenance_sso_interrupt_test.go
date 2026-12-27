package launcher

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/stretchr/testify/require"
)

// Exit inside the real transaction so neither rollback nor close can run.
func TestSSOPrepareProcessExit(t *testing.T) {
	if engine := os.Getenv("KANDEV_TEST_SSO_CHILD_ENGINE"); engine != "" {
		var database *sqlx.DB
		var err error
		if engine == "sqlite" {
			database, err = openExistingSQLiteSSOPrepare(os.Getenv("KANDEV_TEST_SSO_CHILD_TARGET"))
		} else {
			conn, openErr := db.OpenPostgres(os.Getenv("KANDEV_TEST_SSO_CHILD_TARGET"), 1, 1)
			require.NoError(t, openErr)
			database = sqlx.NewDb(conn, "pgx")
		}
		require.NoError(t, err)
		err = prepareSSOPairInTransaction(t.Context(), database, "", "", "", func(phase string) error {
			if phase == "grants" {
				os.Exit(82)
			}
			return nil
		})
		t.Fatalf("did not exit at the preparation boundary: %v", err)
	}
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			database, cfg, _ := newSSOPrepareFixture(t, engine)
			ctx := t.Context()
			schema, rows, err := ssoprepareDatabaseDigest(ctx, database)
			require.NoError(t, err)
			target := cfg.Database.Path
			if engine == "postgres" {
				target, err = recoveryPostgresDSN(cfg.Database)
				require.NoError(t, err)
				database.SetMaxIdleConns(0)
			}
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSSOPrepareProcessExit$")
			child.Env = append(os.Environ(), "KANDEV_TEST_SSO_CHILD_ENGINE="+engine, "KANDEV_TEST_SSO_CHILD_TARGET="+target)
			output, err := child.CombinedOutput()
			require.Error(t, err)
			require.Equal(t, 82, child.ProcessState.ExitCode(), "%s", output)
			afterSchema, afterRows, err := ssoprepareDatabaseDigest(ctx, database)
			require.NoError(t, err)
			require.Equal(t, schema, afterSchema)
			require.Equal(t, rows, afterRows)
			require.NoError(t, prepareSSOPairInTransaction(ctx, database, schema, rows, "", nil))
		})
	}
}

func TestSSOPrepareCancellationAndDrift(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			database, _, _ := newSSOPrepareFixture(t, engine)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			schema, rows, err := ssoprepareDatabaseDigest(ctx, database)
			require.NoError(t, err)
			require.Error(t, prepareSSOPairInTransaction(ctx, database, schema, rows, "", func(string) error { cancel(); return ctx.Err() }))
			afterSchema, afterRows, err := ssoprepareDatabaseDigest(t.Context(), database)
			require.NoError(t, err)
			require.Equal(t, schema, afterSchema)
			require.Equal(t, rows, afterRows)
			_, err = database.Exec("UPDATE auth_sso_mode SET revision=revision+1 WHERE id=1")
			require.NoError(t, err)
			require.ErrorContains(t, prepareSSOPairInTransaction(t.Context(), database, schema, rows, "", nil), "changed after")
			profile, err := readSSOPrepareProfile(t.Context(), database)
			require.NoError(t, err)
			require.Equal(t, 1, profile.AuthVersion)
			require.Equal(t, 1, profile.GrantVersion)
		})
	}
}

func TestSSOPrepareCommand(t *testing.T) {
	database, cfg, home := newSSOPrepareFixture(t, "sqlite")
	require.NoError(t, database.Close())
	t.Chdir(home)
	require.NoError(t, os.WriteFile(filepath.Join(home, "config.yaml"), []byte("database:\n  driver: sqlite\n  path: "+cfg.Database.Path+"\n"), 0600))
	args := maintenanceAuthPrepareSSOArgs{HomeDir: home}
	require.Zero(t, runMaintenanceAuthPrepareSSOCommand(args))
	source, err := inspectSQLiteSSOPrepareTarget(cfg, home)
	require.NoError(t, err)
	args.Execute, args.AcceptNoV0110Rollback, args.ConfirmOffline = true, true, true
	args.ConfirmTarget = "wrong"
	require.NotZero(t, runMaintenanceAuthPrepareSSOCommand(args))
	require.NoDirExists(t, filepath.Join(home, "maintenance", "sso-preparation"))
	args.ConfirmTarget = source.targetToken
	require.Zero(t, runMaintenanceAuthPrepareSSOCommand(args))
	prepared, err := inspectSQLiteSSOPrepareTarget(cfg, home)
	require.NoError(t, err)
	require.Equal(t, 3, prepared.profile.AuthVersion)
	require.Equal(t, 2, prepared.profile.GrantVersion)
	args.ConfirmTarget = prepared.targetToken
	require.Zero(t, runMaintenanceAuthPrepareSSOCommand(args))
	entries, err := os.ReadDir(filepath.Join(home, "maintenance", "sso-preparation"))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestSSOPrepareInterruptedStartup(t *testing.T) {
	database, _, _ := newSSOPrepareFixture(t, "sqlite")
	for _, table := range []string{"sso_unit_user_grant_generations", "sso_unit_link_authority", "sso_unit_grants", "sso_unit_grant_schema_version"} {
		_, err := database.Exec("DROP TABLE " + table)
		require.NoError(t, err)
	}
	require.ErrorContains(t, prepareSSOPairInTransaction(t.Context(), database, "", "", "", nil), "ordinary startup")
}

func TestSSOPrepareRefusesChangedBackup(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "snapshot")
	require.NoError(t, os.WriteFile(file, []byte("original"), 0600))
	digest, err := privateStateDigest(file)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file, []byte("tampered"), 0600))
	require.Error(t, recordVerifiedSSOBackup(&ssoPrepareSource{}, dir, file, digest))
	require.NoFileExists(t, filepath.Join(dir, "verified.json"))
}

func TestSSOPrepareRejectsUppercaseRoot(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			database, _, _ := newSSOPrepareFixture(t, engine)
			_, err := database.Exec("DROP INDEX uniq_org_units_root")
			require.NoError(t, err)
			_, err = database.Exec("CREATE UNIQUE INDEX uniq_org_units_root ON org_units(org_id) WHERE kind = 'ROOT'")
			require.NoError(t, err)
			ctx := t.Context()
			schema, rows, err := ssoprepareDatabaseDigest(ctx, database)
			require.NoError(t, err)
			require.ErrorContains(t, prepareSSOPairInTransaction(ctx, database, schema, rows, "", nil), "incompatible predicate")
			after, data, err := ssoprepareDatabaseDigest(ctx, database)
			require.NoError(t, err)
			require.Equal(t, schema, after)
			require.Equal(t, rows, data)
		})
	}
}

func TestSSOPrepareToolEnv(t *testing.T) {
	replaced := []string{"PGHOST", "PGPORT", "PGUSER", "PGPASSWORD", "PGSSLMODE", "PGHOSTADDR", "PGSERVICE"}
	for _, key := range replaced {
		t.Setenv(key, "unexpected")
	}
	certs := []string{"PGSSLROOTCERT", "PGSSLCERT", "PGSSLKEY"}
	for _, key := range certs {
		t.Setenv(key, "path/"+key)
	}
	cfg := config.DatabaseConfig{Host: "local", Port: 5433, SSLMode: "verify-full"}
	env := postgresSSOPrepareToolEnv(cfg, "recovery", "selected")
	for _, key := range replaced {
		require.False(t, slices.Contains(env, key+"=unexpected"), key)
	}
	for _, key := range certs {
		require.True(t, slices.Contains(env, key+"=path/"+key), key)
	}
	for _, expected := range []string{"PGHOST=local", "PGPORT=5433", "PGUSER=recovery", "PGPASSWORD=selected", "PGSSLMODE=verify-full"} {
		require.True(t, slices.Contains(env, expected), expected)
	}
}

func TestSSOPrepareBackupDirectorySync(t *testing.T) {
	home := canonicalTempDir(t)
	dir, err := newSSOPrepareBackupDir(home)
	require.NoError(t, err)
	plugins := filepath.Join(dir, "plugins")
	host := filepath.Join(plugins, ".host")
	require.NoError(t, os.MkdirAll(host, 0700))

	var synced []string
	err = syncSSOBackupDirectories(dir, func(path string) error {
		synced = append(synced, path)
		return syncSSODirectory(path)
	})
	require.NoError(t, err)
	require.Equal(t, []string{host, plugins, dir, filepath.Dir(dir), filepath.Join(home, "maintenance"), home}, synced)
	for _, failure := range synced {
		err = syncSSOBackupDirectories(dir, func(path string) error {
			if path == failure {
				return os.ErrPermission
			}
			return nil
		})
		require.ErrorIs(t, err, os.ErrPermission)
	}
}
