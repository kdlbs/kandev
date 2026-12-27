package backendapp

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func compareSSOOrder04RollbackTables(baseline, current *ssoSnapshot, markerTable string) error {
	for name, original := range baseline.Tables {
		if name == markerTable {
			continue
		}
		actual, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("pre-commit rollback removed table %s", name)
		}
		if err := compareSSOTableWithAdditions(name, original, actual, nil); err != nil {
			return fmt.Errorf("pre-commit rollback changed %s: %w", name, err)
		}
		if err := compareSSOIndexSet(name, original.Indexes, actual.Indexes, nil); err != nil {
			return fmt.Errorf("pre-commit rollback changed indexes on %s: %w", name, err)
		}
		if err := compareSSOForeignKeySet(name, original.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return fmt.Errorf("pre-commit rollback changed foreign keys on %s: %w", name, err)
		}
	}
	return nil
}

func TestSSOCandidateSchemaAdditionsClassifyOrder04Tables(t *testing.T) {
	order02Rollback := &ssoSnapshot{Tables: map[string]ssoTableData{
		"auth_sso_schema_version":   ssoSchemaMarkerSnapshot(1),
		"auth_sso_user_watermarks":  {},
		"auth_sso_retired_subjects": {},
	}}
	tables, columns := ssoCandidateSchemaAdditions(order02Rollback)
	require.True(t, tables["auth_sso_schema_version"])
	require.False(t, tables["auth_sso_user_watermarks"], "table presence must not promote an auth v1 marker")
	require.False(t, tables["auth_sso_retired_subjects"], "table presence must not promote an auth v1 marker")
	require.False(t, tables["sso_unit_rule_targets"])
	require.NotContains(t, columns, "auth_sso_bindings")
	require.Contains(t, columns, "auth_sessions")
	require.NotContains(t, columns, "sso_unit_link_authority")

	full := &ssoSnapshot{Tables: map[string]ssoTableData{
		"auth_sso_schema_version":       ssoSchemaMarkerSnapshot(2),
		"auth_sso_user_watermarks":      {},
		"auth_sso_retired_subjects":     {},
		"sso_unit_grant_schema_version": ssoSchemaMarkerSnapshot(2),
		"sso_unit_rule_targets":         {},
		"org_deletions":                 {},
	}}
	tables, columns = ssoCandidateSchemaAdditions(full)
	for _, name := range []string{"auth_sso_user_watermarks", "sso_unit_rule_targets", "org_deletions"} {
		require.True(t, tables[name], name)
	}
	require.Contains(t, columns, "sso_unit_link_authority")
	require.True(t, columns["sso_unit_link_authority"]["mapped_org_admin"].HasDefault)
	require.NotContains(t, columns["auth_sso_binding_revisions"], "coverage_sha256", "auth v2 must not allow the v3 coverage column")

	latest := cloneSSOSnapshot(full)
	latest.Tables["auth_sso_schema_version"] = ssoSchemaMarkerSnapshot(3)
	revisionTable := latest.Tables["auth_sso_binding_revisions"]
	revisionTable.Columns = []string{"id", "coverage_sha256"}
	latest.Tables["auth_sso_binding_revisions"] = revisionTable
	tables, columns = ssoCandidateSchemaAdditions(latest)
	require.True(t, tables["sso_unit_rule_targets"])
	require.True(t, columns["auth_sso_binding_revisions"]["coverage_sha256"].HasDefault)
}

func TestSSOOrder04OrdinaryAdditions(t *testing.T) {
	auth, grants, tables, columns := ssoOrdinaryProfileForOrder("04", &ssoSnapshot{})
	require.Equal(t, 1, auth)
	require.Equal(t, 1, grants)
	require.Equal(t, map[string]bool{"org_deletions": true}, tables)
	require.Empty(t, columns)
}
