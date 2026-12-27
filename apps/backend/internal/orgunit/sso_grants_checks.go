package orgunit

import (
	"context"
	"fmt"
	"slices"

	"github.com/kandev/kandev/internal/db"
)

// unitGrantCheck is a CHECK constraint the grant schema must carry: a
// constraint over Column whose literal values are exactly Values, in order.
type unitGrantCheck struct {
	Column string
	Values []string
}

var unitGrantChecks = map[string][]unitGrantCheck{
	"sso_unit_grant_schema_version": {
		{Column: "id", Values: []string{"1"}},
	},
	"sso_unit_grants": {
		{Column: "scope_kind", Values: []string{"instance", "organization"}},
		{Column: "role", Values: []string{"viewer", "collaborator", "maintainer"}},
	},
	"sso_unit_rule_targets": {
		{Column: "scope_kind", Values: []string{"instance", "organization"}},
	},
}

func validateUnitGrantChecks(ctx context.Context, conn unitGrantSchemaQuerier, table string, want []unitGrantCheck) error {
	if len(want) == 0 {
		return nil
	}
	got, err := db.TableCheckDefinitionsContext(ctx, conn, table)
	if err != nil {
		return fmt.Errorf("read SSO unit grant check constraints %s: %w", table, err)
	}
	for _, check := range want {
		if !slices.ContainsFunc(got, func(definition string) bool { return unitGrantCheckMatches(definition, check) }) {
			return fmt.Errorf("SSO unit grant table %s is missing the CHECK constraint on %s", table, check.Column)
		}
	}
	return nil
}

func unitGrantCheckMatches(definition string, check unitGrantCheck) bool {
	op := "IN"
	if check.Column == "id" {
		op = "="
	}
	return db.MatchesColumnCheck(definition, check.Column, op, check.Values)
}
