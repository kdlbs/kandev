package orgunit

import "testing"

func TestUnitGrantCheckMatches(t *testing.T) {
	role := unitGrantChecks["sso_unit_grants"][1]
	cases := []struct {
		name, definition string
		check            unitGrantCheck
		want             bool
	}{
		{"sqlite", "role IN ('viewer', 'collaborator', 'maintainer')", role, true},
		{"postgres", "CHECK ((role = ANY (ARRAY['viewer'::text, 'collaborator'::text, 'maintainer'::text])))", role, true},
		{"negated", "role NOT IN ('viewer', 'collaborator', 'maintainer')", role, false},
		{"bypassed", "role IN ('viewer', 'collaborator', 'maintainer') OR TRUE", role, false},
		{"wrong-operator", "id != 1", unitGrantChecks["sso_unit_grant_schema_version"][0], false},
		{"extra-role", "role IN ('viewer', 'collaborator', 'maintainer', 'owner')", role, false},
		{"missing-role", "role IN ('viewer', 'maintainer')", role, false},
		{"reordered", "role IN ('maintainer', 'collaborator', 'viewer')", role, false},
		{"other-column", "scope_kind IN ('viewer', 'collaborator', 'maintainer')", role, false},
		{"version-id", "CHECK ((id = 1))", unitGrantChecks["sso_unit_grant_schema_version"][0], true},
		{"version-wrong-id", "id = 2", unitGrantChecks["sso_unit_grant_schema_version"][0], false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := unitGrantCheckMatches(tc.definition, tc.check); got != tc.want {
				t.Fatalf("unitGrantCheckMatches(%q) = %v, want %v", tc.definition, got, tc.want)
			}
		})
	}
}

func testSSOGrantMissingCheckConstraint(t *testing.T, engine string) {
	env := newGrantTestEnv(t, engine)
	env.exec(`DROP TABLE sso_unit_grants`)
	env.exec(`CREATE TABLE sso_unit_grants (
		binding_id TEXT NOT NULL REFERENCES auth_sso_bindings(id) ON DELETE CASCADE,
		link_id TEXT NOT NULL REFERENCES auth_sso_links(id) ON DELETE CASCADE,
		rule_id TEXT NOT NULL,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		org_id TEXT NOT NULL,
		scope_kind TEXT NOT NULL,
		unit_id TEXT NOT NULL REFERENCES org_units(id) ON DELETE RESTRICT,
		role TEXT NOT NULL,
		binding_revision BIGINT NOT NULL,
		link_generation BIGINT NOT NULL,
		PRIMARY KEY (binding_id, link_id, rule_id))`)
	env.exec(`CREATE INDEX idx_sso_unit_grants_user ON sso_unit_grants(user_id)`)
	env.exec(`CREATE INDEX idx_sso_unit_grants_unit ON sso_unit_grants(unit_id)`)
	if _, err := NewStore(env.pool); err == nil {
		t.Fatal("grant table without its CHECK constraints was accepted")
	}
}

func TestOrdinaryUnitBaseLiteralDefaults(t *testing.T) {
	for _, literal := range []string{"'standard'", "'STANDARD'", "'standard '"} {
		if got := normalizeUnitBaseDefault(literal + "::text"); got != literal {
			t.Errorf("normalized default = %q, want %q", got, literal)
		}
	}
}
