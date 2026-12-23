package service

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/user/models"
)

func applyWF(t *testing.T, settings *models.UserSettings, req *UpdateUserSettingsRequest) error {
	t.Helper()
	return applyWorkspaceAndTaskListPreferences(settings, req)
}

func TestWorkflowFilterIDsWriteRules(t *testing.T) {
	two := []string{"a", "b"}
	tests := []struct {
		name       string
		stored     models.UserSettings
		req        UpdateUserSettingsRequest
		wantIDs    []string
		wantLegacy string
	}{
		{"ids set legacy follows sole id", models.UserSettings{}, UpdateUserSettingsRequest{WorkflowFilterIDs: ptr([]string{"x"})}, []string{"x"}, "x"},
		{"ids many legacy empty", models.UserSettings{}, UpdateUserSettingsRequest{WorkflowFilterIDs: ptr(two)}, two, ""},
		{"ids normalized", models.UserSettings{}, UpdateUserSettingsRequest{WorkflowFilterIDs: ptr([]string{" b ", "", "a", "b"})}, two, ""},
		{"empty array clears", models.UserSettings{WorkflowFilterIDs: two}, UpdateUserSettingsRequest{WorkflowFilterIDs: ptr([]string{})}, []string{}, ""},
		{"omitted keeps", models.UserSettings{WorkflowFilterIDs: two}, UpdateUserSettingsRequest{}, two, ""},
		{"legacy only changed", models.UserSettings{WorkflowFilterIDs: two}, UpdateUserSettingsRequest{WorkflowFilterID: ptr("z")}, []string{"z"}, "z"},
		{"legacy only empty clears", models.UserSettings{WorkflowFilterIDs: []string{"q"}, WorkflowFilterID: "q"}, UpdateUserSettingsRequest{WorkflowFilterID: ptr("")}, []string{}, ""},
		{"legacy only unchanged keeps set", models.UserSettings{WorkflowFilterIDs: two}, UpdateUserSettingsRequest{WorkflowFilterID: ptr("")}, two, ""},
		{"selection wins on disagreement", models.UserSettings{}, UpdateUserSettingsRequest{WorkflowFilterIDs: ptr(two), WorkflowFilterID: ptr("zz")}, two, ""},
		{"workspace change clears despite legacy", models.UserSettings{WorkspaceID: "w1", WorkflowFilterIDs: two}, UpdateUserSettingsRequest{WorkspaceID: ptr("w2"), WorkflowFilterID: ptr("a")}, []string{}, ""},
		{"workspace change with ids keeps ids", models.UserSettings{WorkspaceID: "w1"}, UpdateUserSettingsRequest{WorkspaceID: ptr("w2"), WorkflowFilterIDs: ptr(two)}, two, ""},
		{"first workspace write does not clear", models.UserSettings{WorkflowFilterIDs: two}, UpdateUserSettingsRequest{WorkspaceID: ptr("w2"), WorkflowFilterID: ptr("")}, two, ""},
		{"same workspace does not clear", models.UserSettings{WorkspaceID: "w1", WorkflowFilterIDs: two}, UpdateUserSettingsRequest{WorkspaceID: ptr("w1")}, two, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.stored
			if err := applyWF(t, &s, &tt.req); err != nil {
				t.Fatal(err)
			}
			if len(s.WorkflowFilterIDs) != len(tt.wantIDs) || (len(tt.wantIDs) > 0 && !reflect.DeepEqual(s.WorkflowFilterIDs, tt.wantIDs)) {
				t.Fatalf("ids = %#v, want %#v", s.WorkflowFilterIDs, tt.wantIDs)
			}
			if s.WorkflowFilterID != tt.wantLegacy {
				t.Fatalf("legacy = %q, want %q", s.WorkflowFilterID, tt.wantLegacy)
			}
		})
	}
}

func TestWorkflowFilterIDsLimits(t *testing.T) {
	mk := func(n int, prefix string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = prefix + strings.Repeat("0", 5) + string(rune('a'+i%26)) + strings.Repeat("x", i/26)
		}
		return out
	}
	stored := models.UserSettings{WorkflowFilterIDs: []string{"keep1", "keep2"}}
	for name, ids := range map[string][]string{
		"501 distinct": mk(501, "id"),
		"129 bytes":    {strings.Repeat("a", 129)},
	} {
		s := stored
		if err := applyWF(t, &s, &UpdateUserSettingsRequest{WorkflowFilterIDs: ptr(ids)}); err == nil {
			t.Fatalf("%s: want error", name)
		}
		if !reflect.DeepEqual(s.WorkflowFilterIDs, stored.WorkflowFilterIDs) {
			t.Fatalf("%s: stored changed", name)
		}
	}
	dup := append(mk(500, "id"), mk(500, "id")...)
	s := stored
	if err := applyWF(t, &s, &UpdateUserSettingsRequest{WorkflowFilterIDs: ptr(dup)}); err != nil {
		t.Fatalf("duplicates dedupe under limit: %v", err)
	}
	if len(s.WorkflowFilterIDs) != 500 {
		t.Fatalf("len = %d", len(s.WorkflowFilterIDs))
	}
}

func TestLegacyWorkflowFilterWriteIsNormalized(t *testing.T) {
	stored := models.UserSettings{WorkflowFilterIDs: []string{"keep1", "keep2"}}
	s := stored
	if err := applyWF(t, &s, &UpdateUserSettingsRequest{WorkflowFilterID: ptr(strings.Repeat("a", 129))}); err == nil {
		t.Fatal("oversized legacy id must be rejected")
	}
	if !reflect.DeepEqual(s.WorkflowFilterIDs, stored.WorkflowFilterIDs) {
		t.Fatalf("stored changed: %#v", s.WorkflowFilterIDs)
	}
	if err := applyWF(t, &s, &UpdateUserSettingsRequest{WorkflowFilterID: ptr("  z ")}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.WorkflowFilterIDs, []string{"z"}) || s.WorkflowFilterID != "z" {
		t.Fatalf("ids = %#v legacy = %q", s.WorkflowFilterIDs, s.WorkflowFilterID)
	}
}

func TestRepositoryIDsAreNormalizedAndBounded(t *testing.T) {
	s := models.UserSettings{}
	if err := applyBasicSettings(&s, &UpdateUserSettingsRequest{RepositoryIDs: ptr([]string{" b ", "a", "b", ""})}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.RepositoryIDs, []string{"a", "b"}) {
		t.Fatalf("repository ids = %#v", s.RepositoryIDs)
	}
	many := make([]string, 501)
	for i := range many {
		many[i] = "r" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)
	}
	if err := applyBasicSettings(&s, &UpdateUserSettingsRequest{RepositoryIDs: ptr(many)}); err == nil {
		t.Fatal("501 repository ids must be rejected")
	}
}
