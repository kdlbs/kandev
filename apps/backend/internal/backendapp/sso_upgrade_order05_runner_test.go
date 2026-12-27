package backendapp

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func assertSSOOrder05TablesComplete(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	for table, want := range map[string]int{"auth_sso_schema_version": 3, "sso_unit_grant_schema_version": 2} {
		var count, version int
		require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM `+table), table)
		require.Equal(t, 1, count, table)
		require.NoError(t, raw.Get(&version, `SELECT version FROM `+table+` WHERE id = 1`), table)
		require.Equal(t, want, version, table)
	}
	var coverageDefault string
	var nullable string
	var dataType string
	err := raw.QueryRow(`SELECT dflt_value, "notnull", type FROM pragma_table_info('auth_sso_binding_revisions')
		WHERE name = 'coverage_sha256'`).Scan(&coverageDefault, &nullable, &dataType)
	if target.engine == "postgres" {
		err = raw.QueryRow(`SELECT COALESCE(column_default, ''), is_nullable, data_type
			FROM information_schema.columns WHERE table_name = 'auth_sso_binding_revisions'
			AND column_name = 'coverage_sha256'`).Scan(&coverageDefault, &nullable, &dataType)
		require.NoError(t, err)
		require.Equal(t, "NO", nullable)
		require.Equal(t, "text", dataType)
	} else {
		require.NoError(t, err)
		require.Equal(t, "1", nullable)
		require.Equal(t, "TEXT", dataType)
	}
	require.Contains(t, coverageDefault, "''")
	var populated int
	require.NoError(t, raw.Get(&populated, `SELECT COUNT(*) FROM auth_sso_binding_revisions
		WHERE coverage_sha256 <> ''`))
	require.Zero(t, populated, "pre-05 revision rows must not be backfilled")
}
