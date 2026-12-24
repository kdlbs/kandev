package backendapp

import (
	"encoding/json"
	"reflect"
	"testing"

	authstore "github.com/kandev/kandev/internal/auth/store"
)

type storedSSOAuditRoleChange struct {
	RuleID     string `json:"rule_id"`
	FromRole   string `json:"from_role"`
	ToRole     string `json:"to_role"`
	FromUnitID string `json:"from_unit_id"`
	ToUnitID   string `json:"to_unit_id"`
}

type storedSSOAuditRoleChanges struct {
	MappedAdmin         bool                       `json:"mapped_admin"`
	RuleIDs             []string                   `json:"rule_ids"`
	PreviousMappedAdmin bool                       `json:"previous_mapped_admin"`
	MappedAdminChanged  bool                       `json:"mapped_admin_changed"`
	AddedRuleIDs        []string                   `json:"added_rule_ids"`
	RevokedRuleIDs      []string                   `json:"revoked_rule_ids"`
	RoleChanges         []storedSSOAuditRoleChange `json:"role_changes"`
}

func latestSSOSuccessAudit(t *testing.T, f *refreshFixture, userID string) authstore.SSOAuditEvent {
	t.Helper()
	events := f.auditEvents(userID)
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Kind == "signin" && events[index].Outcome == "success" {
			return events[index]
		}
	}
	t.Fatalf("no signin success audit for user %s", userID)
	return authstore.SSOAuditEvent{}
}

func parseSSOAuditDelta(
	t *testing.T, event authstore.SSOAuditEvent,
) ([]string, storedSSOAuditRoleChanges) {
	t.Helper()
	var sourceIDs []string
	if err := json.Unmarshal([]byte(event.SourceIDsJSON), &sourceIDs); err != nil {
		t.Fatalf("decode audit source IDs %q: %v", event.SourceIDsJSON, err)
	}
	var changes storedSSOAuditRoleChanges
	if err := json.Unmarshal([]byte(event.RoleChangesJSON), &changes); err != nil {
		t.Fatalf("decode audit role changes %q: %v", event.RoleChangesJSON, err)
	}
	return sourceIDs, changes
}

func assertSSOAuditDelta(
	t *testing.T, f *refreshFixture, userID string,
	wantSources []string, wantChanges storedSSOAuditRoleChanges,
) authstore.SSOAuditEvent {
	t.Helper()
	event := latestSSOSuccessAudit(t, f, userID)
	sources, changes := parseSSOAuditDelta(t, event)
	if !reflect.DeepEqual(sources, wantSources) {
		t.Fatalf("stored audit source IDs = %#v, want %#v (event %+v)", sources, wantSources, event)
	}
	if !reflect.DeepEqual(changes, wantChanges) {
		t.Fatalf("stored audit role changes = %+v, want %+v (event %+v)", changes, wantChanges, event)
	}
	assertSSOAuditRedacted(t, event, map[string]bool{
		"team": true, "team-viewer": true, "platform-admin": true, "child-team": true,
		"other": true, "member@example.com": true, "refresh-subject": true,
	})
	return event
}

func assertSSOAuditUnchanged(t *testing.T, f *refreshFixture, userID string, before authstore.SSOAuditEvent) {
	t.Helper()
	after := latestSSOSuccessAudit(t, f, userID)
	if after.ID != before.ID || after.SourceIDsJSON != before.SourceIDsJSON ||
		after.RoleChangesJSON != before.RoleChangesJSON || after.Sequence != before.Sequence {
		t.Fatalf("failed refresh changed stored success audit: before=%+v after=%+v", before, after)
	}
}

func assertSSOAuditRedacted(t *testing.T, event authstore.SSOAuditEvent, forbidden map[string]bool) {
	t.Helper()
	for _, raw := range []string{event.SourceIDsJSON, event.RoleChangesJSON} {
		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatalf("decode audit payload %q: %v", raw, err)
		}
		walkSSOAuditStrings(t, value, forbidden)
	}
}

func walkSSOAuditStrings(t *testing.T, value any, forbidden map[string]bool) {
	t.Helper()
	switch typed := value.(type) {
	case string:
		if forbidden[typed] {
			t.Fatalf("audit payload leaked raw value %q", typed)
		}
	case []any:
		for _, item := range typed {
			walkSSOAuditStrings(t, item, forbidden)
		}
	case map[string]any:
		for key, item := range typed {
			if forbidden[key] {
				t.Fatalf("audit payload leaked raw key %q", key)
			}
			walkSSOAuditStrings(t, item, forbidden)
		}
	}
}
