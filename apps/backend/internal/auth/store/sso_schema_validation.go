package store

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/db"
)

func validateSSOSchemaVersion(ctx context.Context, conn ssoSchemaQuerier, version int) error {
	if version < 1 || version > currentSSOSchemaVersion {
		return fmt.Errorf("unsupported SSO schema version %d", version)
	}
	if err := validateSSOColumnDefinitions(ctx, conn, version); err != nil {
		return err
	}
	if err := validateSSOForeignKeys(ctx, conn, version); err != nil {
		return err
	}
	if err := validateSSOChecks(ctx, conn, version); err != nil {
		return err
	}
	if err := validateSSOIndexes(ctx, conn, version == 1); err != nil {
		return err
	}
	if err := validateSSOSingletonRows(ctx, conn); err != nil {
		return err
	}
	if version == 1 {
		for _, table := range []string{"auth_sso_user_watermarks", "auth_sso_retired_subjects"} {
			exists, err := db.TableExists(conn, table)
			if err != nil {
				return fmt.Errorf("check SSO table %s: %w", table, err)
			}
			if exists {
				return fmt.Errorf("SSO schema version 1 has later table %s", table)
			}
		}
	}
	return nil
}

type ssoColumnExpectation struct {
	name       string
	typeName   string
	nullable   bool
	primaryKey int
	defaultVal string
}

func ssoColumn(name, typeName string, primaryKey int, defaultValue string) ssoColumnExpectation {
	return ssoColumnExpectation{name: name, typeName: typeName, primaryKey: primaryKey, defaultVal: defaultValue}
}

func nullableSSOColumn(name, typeName string) ssoColumnExpectation {
	return ssoColumnExpectation{name: name, typeName: typeName, nullable: true}
}

func validateSSOColumnDefinitions(ctx context.Context, conn ssoSchemaQuerier, version int) error {
	expected := map[string][]ssoColumnExpectation{
		"auth_sso_schema_version": {
			ssoColumn("id", "integer", 1, ""), ssoColumn("version", "integer", 0, ""),
		},
		"auth_sessions": {
			ssoColumn("id", "text", 1, ""), ssoColumn("user_id", "text", 0, ""),
			ssoColumn("token_sha256", "text", 0, ""), ssoColumn("credential_provenance", "text", 0, "'legacy'"),
			ssoColumn("created_at", "timestamp", 0, ""), ssoColumn("expires_at", "timestamp", 0, ""),
			ssoColumn("last_seen_at", "timestamp", 0, ""), ssoColumn("user_agent", "text", 0, "''"),
			ssoColumn("ip", "text", 0, "''"), ssoColumn("sso_browser_sha256", "text", 0, "''"),
			ssoColumn("sso_generation", "bigint", 0, "0"),
		},
		"auth_sso_mode": {
			ssoColumn("id", "integer", 1, ""), ssoColumn("mode", "text", 0, ""),
			ssoColumn("revision", "bigint", 0, ""), ssoColumn("updated_at", "timestamp", 0, ""),
		},
		"auth_mutation_guard": {ssoColumn("id", "integer", 1, "")},
		"auth_sso_bindings": {
			ssoColumn("id", "text", 1, ""), ssoColumn("plugin_id", "text", 0, ""),
			ssoColumn("provider_id", "text", 0, ""), ssoColumn("issuer", "text", 0, ""),
			ssoColumn("authorization_endpoint", "text", 0, ""), ssoColumn("canonical_origin", "text", 0, ""),
			ssoColumn("client_id", "text", 0, ""), ssoColumn("group_claim", "text", 0, ""),
			ssoColumn("default_role", "text", 0, ""), ssoColumn("admission_domains_json", "text", 0, ""),
			ssoColumn("admission_groups_json", "text", 0, ""), ssoColumn("role_rules_json", "text", 0, ""),
			ssoColumn("trust_unverified_email", "boolean", 0, "false"), ssoColumn("sync_role", "boolean", 0, "false"),
			ssoColumn("client_secret_ref", "text", 0, ""), ssoColumn("org_id", "text", 0, ""),
			ssoColumn("scope_kind", "text", 0, ""), ssoColumn("package_digest", "text", 0, ""),
			ssoColumn("revision", "bigint", 0, ""), ssoColumn("enabled", "boolean", 0, "false"),
			ssoColumn("created_at", "timestamp", 0, ""), ssoColumn("updated_at", "timestamp", 0, ""),
		},
		"auth_sso_binding_revisions": {
			ssoColumn("binding_id", "text", 1, ""), ssoColumn("revision", "bigint", 2, ""),
			ssoColumn("config_sha256", "text", 0, ""), ssoColumn("approved_digest", "text", 0, ""),
			ssoColumn("created_at", "timestamp", 0, ""),
		},
		"auth_sso_browser_generations": {
			ssoColumn("browser_id", "text", 1, ""), ssoColumn("generation", "bigint", 0, ""),
			ssoColumn("updated_at", "timestamp", 0, ""),
		},
		"auth_sso_attempts": {
			ssoColumn("id", "text", 1, ""), ssoColumn("binding_id", "text", 0, ""),
			ssoColumn("state_sha256", "text", 0, ""), ssoColumn("browser_sha256", "text", 0, ""),
			ssoColumn("intent", "text", 0, ""), ssoColumn("binding_revision", "bigint", 0, ""),
			ssoColumn("package_digest", "text", 0, "''"), ssoColumn("runtime_generation", "bigint", 0, "0"),
			ssoColumn("nonce", "text", 0, ""), ssoColumn("expires_at", "timestamp", 0, ""),
			ssoColumn("browser_generation", "bigint", 0, ""),
			ssoColumn("predecessor_session_id", "text", 0, "''"), ssoColumn("predecessor_user_id", "text", 0, "''"),
			ssoColumn("credential_revision", "text", 0, "''"), ssoColumn("anonymous_marker", "text", 0, "''"),
			nullableSSOColumn("consumed_at", "timestamp"), ssoColumn("status", "text", 0, "'pending'"),
		},
		"auth_sso_links": {
			ssoColumn("id", "text", 1, ""), ssoColumn("binding_id", "text", 0, ""),
			ssoColumn("issuer", "text", 0, ""), ssoColumn("subject", "text", 0, ""),
			ssoColumn("user_id", "text", 0, ""), ssoColumn("mapped_org_admin", "boolean", 0, "false"),
			ssoColumn("credential_provenance", "text", 0, ""), ssoColumn("created_at", "timestamp", 0, ""),
		},
		"auth_sso_audit_events": {
			ssoColumn("id", "text", 1, ""), ssoColumn("operation_id", "text", 0, ""),
			ssoColumn("actor_user_id", "text", 0, "''"), ssoColumn("kind", "text", 0, ""),
			ssoColumn("binding_id", "text", 0, "''"), ssoColumn("user_id", "text", 0, "''"),
			ssoColumn("outcome", "text", 0, ""), ssoColumn("created_at", "timestamp", 0, ""),
		},
	}
	if version >= 2 {
		expected["auth_mutation_guard"] = append(expected["auth_mutation_guard"], ssoColumn("sequence", "bigint", 0, "0"))
		expected["auth_sso_bindings"] = append(expected["auth_sso_bindings"],
			ssoColumn("suspended", "boolean", 0, "false"), ssoColumn("pending_write_id", "text", 0, "''"),
			ssoColumn("pending_write_revision", "bigint", 0, "0"))
		expected["auth_sso_binding_revisions"] = append(expected["auth_sso_binding_revisions"], ssoColumn("slot_revision", "text", 0, "''"))
		expected["auth_sso_attempts"] = append(expected["auth_sso_attempts"], ssoColumn("start_sequence", "bigint", 0, "0"))
		expected["auth_sso_links"] = append(expected["auth_sso_links"],
			ssoColumn("link_generation", "bigint", 0, "0"), ssoColumn("last_sequence", "bigint", 0, "0"))
		expected["auth_sso_audit_events"] = append(expected["auth_sso_audit_events"],
			ssoColumn("binding_revision", "bigint", 0, "0"), ssoColumn("sequence", "bigint", 0, "0"),
			ssoColumn("tenant_id", "text", 0, "''"), ssoColumn("reason_code", "text", 0, "''"),
			ssoColumn("source_ids_json", "text", 0, "'[]'"), ssoColumn("role_changes_json", "text", 0, "'{}'"))
		expected["auth_sso_user_watermarks"] = []ssoColumnExpectation{
			ssoColumn("user_id", "text", 1, ""), ssoColumn("generation", "bigint", 0, "0"),
			ssoColumn("last_sequence", "bigint", 0, "0"),
		}
		expected["auth_sso_retired_subjects"] = []ssoColumnExpectation{
			ssoColumn("binding_id", "text", 1, ""), ssoColumn("issuer", "text", 2, ""),
			ssoColumn("subject", "text", 3, ""), ssoColumn("retired_at", "timestamp", 0, ""),
		}
	}
	if version >= 3 {
		expected["auth_sso_binding_revisions"] = append(expected["auth_sso_binding_revisions"], ssoColumn("coverage_sha256", "text", 0, "''"))
	}
	for table, wanted := range expected {
		actual, err := db.TableSchemaContext(ctx, conn, table)
		if err != nil {
			return fmt.Errorf("read SSO table %s definitions: %w", table, err)
		}
		if len(actual) != len(wanted) {
			return fmt.Errorf("SSO table %s has %d columns, want %d", table, len(actual), len(wanted))
		}
		gotByName := make(map[string]db.ColumnSchema, len(actual))
		for _, column := range actual {
			gotByName[column.Name] = column
		}
		for _, want := range wanted {
			got, ok := gotByName[want.name]
			if !ok || normalizeSSOColumnType(got.Type) != want.typeName ||
				got.PrimaryKeyOrder != want.primaryKey ||
				(want.primaryKey == 0 && got.Nullable != want.nullable) ||
				normalizeSSODefault(got.Default) != normalizeSSODefault(want.defaultVal) {
				return fmt.Errorf("SSO table %s column %s has incompatible definition: %+v", table, want.name, got)
			}
		}
	}
	return nil
}

func normalizeSSOColumnType(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch {
	case strings.Contains(normalized, "timestamp") || normalized == "datetime":
		return "timestamp"
	case normalized == "int" || normalized == "integer" || normalized == "int4":
		return "integer"
	case normalized == "bigint" || normalized == "int8":
		return "bigint"
	case normalized == "bool" || normalized == "boolean":
		return "boolean"
	case normalized == "text" || strings.HasPrefix(normalized, "varchar") || strings.HasPrefix(normalized, "character varying"):
		return "text"
	default:
		return normalized
	}
}

func normalizeSSODefault(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	for strings.HasPrefix(normalized, "(") && strings.HasSuffix(normalized, ")") {
		normalized = strings.TrimSpace(normalized[1 : len(normalized)-1])
	}
	if at := strings.Index(normalized, "::"); at >= 0 {
		normalized = strings.TrimSpace(normalized[:at])
	}
	return normalized
}

func validateSSOForeignKeys(ctx context.Context, conn ssoSchemaQuerier, version int) error {
	expected := map[string][]db.ForeignKeySchema{
		"auth_sso_binding_revisions": {{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"}},
		"auth_sso_attempts":          {{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"}},
		"auth_sso_links":             {{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"}},
	}
	if version >= 2 {
		expected["auth_sso_retired_subjects"] = []db.ForeignKeySchema{{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"}}
	}
	for table, want := range expected {
		got, err := db.ForeignKeysContext(ctx, conn, table)
		if err != nil {
			return fmt.Errorf("read SSO table %s foreign keys: %w", table, err)
		}
		if !sameSSOForeignKeys(got, want) {
			return fmt.Errorf("SSO table %s has incompatible foreign keys", table)
		}
	}
	return nil
}

func sameSSOForeignKeys(got, want []db.ForeignKeySchema) bool {
	key := func(fk db.ForeignKeySchema) string {
		return strings.Join(fk.Columns, ",") + "->" + fk.ReferencedTable + "(" +
			strings.Join(fk.ReferencedColumns, ",") + "):" + strings.ToUpper(fk.OnDelete)
	}
	gotKeys := make([]string, len(got))
	wantKeys := make([]string, len(want))
	for index := range got {
		gotKeys[index] = key(got[index])
	}
	for index := range want {
		wantKeys[index] = key(want[index])
	}
	sort.Strings(gotKeys)
	sort.Strings(wantKeys)
	return slices.Equal(gotKeys, wantKeys)
}

type ssoSchemaCheck struct {
	column string
	values []string
}

func validateSSOChecks(ctx context.Context, conn ssoSchemaQuerier, version int) error {
	expected := map[string][]ssoSchemaCheck{
		"auth_sso_schema_version": {{column: "id", values: []string{"1"}}},
		"auth_sso_mode": {
			{column: "id", values: []string{"1"}},
			{column: "mode", values: []string{"legacy", "active"}},
			{column: "revision", values: []string{"0"}},
		},
		"auth_mutation_guard": {{column: "id", values: []string{"1"}}},
		"auth_sso_bindings": {
			{column: "scope_kind", values: []string{"instance", "organization"}},
			{column: "revision", values: []string{"0"}},
		},
		"auth_sso_binding_revisions":   {{column: "revision", values: []string{"0"}}},
		"auth_sso_browser_generations": {{column: "generation", values: []string{"0"}}},
		"auth_sso_attempts": {
			{column: "intent", values: []string{"signin", "connect"}},
			{column: "status", values: []string{"pending", "reserved", "consumed", "expired"}},
		},
		"auth_sso_links": {{column: "credential_provenance", values: []string{"sso", "local_password"}}},
	}
	if version >= 2 {
		expected["auth_sso_user_watermarks"] = nil
		expected["auth_sso_retired_subjects"] = nil
	}
	for table, wanted := range expected {
		got, err := db.TableCheckDefinitionsContext(ctx, conn, table)
		if err != nil {
			return fmt.Errorf("read SSO table %s checks: %w", table, err)
		}
		if len(got) != len(wanted) {
			return fmt.Errorf("SSO table %s has %d checks, want %d", table, len(got), len(wanted))
		}
		matched := make([]bool, len(got))
		for _, want := range wanted {
			found := false
			for index, definition := range got {
				if !matched[index] && ssoCheckMatches(definition, want) {
					matched[index] = true
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("SSO table %s is missing expected CHECK on %s", table, want.column)
			}
		}
	}
	return nil
}

func ssoCheckMatches(definition string, want ssoSchemaCheck) bool {
	op := "IN"
	switch want.column {
	case "id":
		op = "="
	case "revision":
		op = ">"
	case "generation":
		op = ">="
	}
	return db.MatchesColumnCheck(definition, want.column, op, want.values)
}

func validateSSOIndexes(ctx context.Context, conn ssoSchemaQuerier, versionOne bool) error {
	uniqueIndexes := map[string]string{
		"idx_auth_sso_bindings_provider":      "plugin_id, provider_id",
		"idx_auth_sso_attempts_state":         "state_sha256",
		"idx_auth_sso_links_subject":          "binding_id, issuer, subject",
		"idx_auth_sso_links_user":             "binding_id, user_id",
		"idx_auth_sso_binding_revisions_pair": "binding_id, revision",
		"idx_auth_sso_audit_operation":        "operation_id",
	}
	indexes := map[string]string{
		"idx_auth_sso_attempts_browser": "browser_sha256, expires_at",
		"idx_auth_sso_links_account":    "user_id",
	}
	if !versionOne {
		indexes["idx_auth_sso_audit_binding_sequence"] = "binding_id, sequence"
	}
	for index, expected := range uniqueIndexes {
		definition, err := db.IndexDefinitionContext(ctx, conn, index)
		if err != nil {
			return fmt.Errorf("validate SSO index %s: %w", index, err)
		}
		normalized := strings.ToLower(strings.Join(strings.Fields(definition), " "))
		if !strings.Contains(normalized, "unique") {
			return fmt.Errorf("SSO index %s is not unique", index)
		}
		if !ssoIndexColumnsMatch(normalized, expected) || strings.Contains(normalized, " where ") || strings.Contains(normalized, " include ") {
			return fmt.Errorf("SSO index %s has incompatible definition", index)
		}
	}
	for index, expected := range indexes {
		definition, err := db.IndexDefinitionContext(ctx, conn, index)
		if err != nil {
			return fmt.Errorf("validate SSO index %s: %w", index, err)
		}
		normalized := strings.ToLower(strings.Join(strings.Fields(definition), " "))
		if strings.Contains(normalized, "unique") || !ssoIndexColumnsMatch(normalized, expected) ||
			strings.Contains(normalized, " where ") || strings.Contains(normalized, " include ") {
			return fmt.Errorf("SSO index %s has incompatible definition", index)
		}
	}
	return nil
}

func validateSSOSingletonRows(ctx context.Context, conn ssoSchemaQuerier) error {
	for _, table := range []string{"auth_sso_schema_version", "auth_sso_mode", "auth_mutation_guard"} {
		var rows, singleton int
		if err := conn.GetContext(ctx, &rows, "SELECT COUNT(1) FROM "+table); err != nil {
			return fmt.Errorf("validate SSO singleton %s: %w", table, err)
		}
		if rows != 1 {
			return fmt.Errorf("SSO singleton %s row count is %d, want one", table, rows)
		}
		if err := conn.GetContext(ctx, &singleton, "SELECT COUNT(1) FROM "+table+" WHERE id = 1"); err != nil {
			return fmt.Errorf("validate SSO singleton %s id: %w", table, err)
		}
		if singleton != 1 {
			return fmt.Errorf("SSO singleton %s id 1 is missing", table)
		}
	}
	return nil
}

func ssoIndexColumnsMatch(definition, columns string) bool {
	compactDefinition := strings.NewReplacer(" ", "", "`", "", "\"", "").Replace(definition)
	compactColumns := strings.NewReplacer(" ", "", "`", "", "\"", "").Replace(columns)
	return strings.Contains(compactDefinition, "("+compactColumns+")")
}
