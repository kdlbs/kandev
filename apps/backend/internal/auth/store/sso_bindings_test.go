package store

import "testing"

func TestSSOBindingPolicyMatchesNormalizesNilRoleRules(t *testing.T) {
	row := ssoBindingRow{
		AdmissionDomainsJSON: "[]",
		AdmissionGroupsJSON:  "[]",
		RoleRulesJSON:        "[]",
	}
	matched, err := ssoBindingPolicyMatches(row, SSOProviderBinding{})
	if err != nil || !matched {
		t.Fatalf("empty policy match = %v, %v; want true, nil", matched, err)
	}
}
