package backendapp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/config"
)

func TestSSOPriorUpgradeBaselineRunner(t *testing.T) {
	if os.Getenv("KANDEV_SSO_UPGRADE_PRIOR_RUNNER") != "1" {
		t.Skip("only run by the pinned prior-build compatibility harness")
	}
	var request ssoUpgradePriorRequest
	require.NoError(t, json.NewDecoder(os.Stdin).Decode(&request))
	t.Logf("prior runtime request action=%s engine=%s auth=%t tenancy=%t legacy=%t usage=%t",
		request.Action, request.Engine, request.Mode.Auth, request.Mode.MultiTenancy, request.Mode.LegacyPlugin, request.Mode.UsageHistory)
	target := &ssoUpgradeTarget{engine: request.Engine, home: request.Home, pgDBName: request.PostgresDB, dbInfo: request.Postgres}
	target.cfg = &config.Config{HomeDir: request.Home}
	switch request.Engine {
	case "sqlite":
		target.cfg.Database.Driver = "sqlite"
		target.cfg.Database.Path = request.SQLitePath
	case "postgres":
		target.cfg.Database = config.DatabaseConfig{
			Driver: "postgres", Host: target.dbInfo.Host, Port: target.dbInfo.Port,
			User: target.dbInfo.User, Password: target.dbInfo.Password,
			DBName: target.pgDBName, SSLMode: target.dbInfo.SSLMode, MaxConns: 3, MinConns: 1,
		}
	default:
		t.Fatalf("unknown engine %q", request.Engine)
	}
	cell := ssoUpgradeCell{Name: "prior-baseline", Engine: request.Engine, Mode: request.Mode}
	if request.Action == "seed-snapshot" {
		target.seed(t, cell)
	}
	harness := &ssoUpgradeHarness{}
	revision := request.Revision
	if revision == "" {
		revision = ssoUpgradeSelectedPriorRevision()
	}
	runtime, err := harness.boot(t.Context(), ssoUpgradeBuild{Name: "prior", Revision: revision}, target, cell)
	require.NoError(t, err)
	authConfigEnabled := reflect.ValueOf(runtime.authSvc).Elem().FieldByName("cfg").Elem().FieldByName("Features").FieldByName("Auth").Bool()
	t.Logf("prior runtime effective auth config=%t service mode=%s", authConfigEnabled, runtime.authSvc.Mode())
	defer func() { require.NoError(t, runtime.close()) }()
	if request.Action == "seed-snapshot" && request.Mode.Auth {
		runtime.revokeSeededCredentials(t)
	}
	if request.Action == "snapshot" || request.Action == "seed-snapshot" {
		return
	}
	if request.Action == "hold-writer" {
		require.Equal(t, "postgres", request.Engine)
		connection, err := runtime.pool.Writer().Connx(t.Context())
		require.NoError(t, err)
		defer func() { require.NoError(t, connection.Close()) }()
		result, err := connection.ExecContext(t.Context(),
			`UPDATE recovery_writer_sentinel SET value = 'prior-backend-write' WHERE id = 1`)
		require.NoError(t, err)
		rows, err := result.RowsAffected()
		require.NoError(t, err)
		require.EqualValues(t, 1, rows)
		var backendPID int
		require.NoError(t, connection.GetContext(t.Context(), &backendPID, `SELECT pg_backend_pid()`))
		_, err = fmt.Fprintf(os.Stdout, "PRIOR_BACKEND_READY %d\n", backendPID)
		require.NoError(t, err)
		reader := bufio.NewReader(os.Stdin)
		for {
			line, err := reader.ReadString('\n')
			require.NoError(t, err)
			switch strings.TrimSpace(line) {
			case "PING":
				var observedPID int
				var value string
				require.NoError(t, connection.QueryRowxContext(t.Context(),
					`SELECT pg_backend_pid(), value FROM recovery_writer_sentinel WHERE id = 1`).Scan(&observedPID, &value))
				_, err = fmt.Fprintf(os.Stdout, "PRIOR_BACKEND_PING %d %s\n", observedPID, value)
				require.NoError(t, err)
			case "STOP":
				return
			default:
				t.Fatalf("unknown pinned-backend command %q", strings.TrimSpace(line))
			}
		}
	}
	require.Equal(t, "probe", request.Action)
	probes := runtime.probes(t, cell)
	data, err := json.Marshal(probes)
	require.NoError(t, err)
	require.NotEmpty(t, request.ResultPath)
	require.NoError(t, os.WriteFile(request.ResultPath, data, 0o600))
}
