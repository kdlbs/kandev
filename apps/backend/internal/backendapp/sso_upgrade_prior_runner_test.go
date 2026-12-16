package backendapp

import (
	"encoding/json"
	"os"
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
	runtime, err := harness.boot(t.Context(), ssoUpgradeBuild{Name: "prior", Revision: ssoUpgradePriorRevision}, target, cell)
	require.NoError(t, err)
	defer func() { require.NoError(t, runtime.close()) }()
	if request.Action == "seed-snapshot" && request.Mode.Auth {
		runtime.revokeSeededCredentials(t)
	}
	if request.Action == "snapshot" || request.Action == "seed-snapshot" {
		return
	}
	require.Equal(t, "probe", request.Action)
	probes := runtime.probes(t, cell)
	data, err := json.Marshal(probes)
	require.NoError(t, err)
	require.NotEmpty(t, request.ResultPath)
	require.NoError(t, os.WriteFile(request.ResultPath, data, 0o600))
}
