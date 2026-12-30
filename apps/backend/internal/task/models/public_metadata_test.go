package models

import (
	"math"
	"strings"
	"testing"
)

// The transient workflow-move marker carries an internal move ID and encoded
// one-shot instruction text. A public projection (task.updated events, REST
// DTOs while a WIP move is pending) must never expose it.
func TestPublicTaskMetadataStripsWorkflowMoveMarker(t *testing.T) {
	metadata := map[string]interface{}{
		"title_generated":     true,
		MetaKeyDeferredLaunch: map[string]interface{}{DeferredLaunchSkipDependencyRecoveryKey: true},
		MetaKeyWorkflowMovePending: map[string]interface{}{
			"from_step_id": "step-1",
			"move_id":      "move-abc",
			"options":      `{"instructions":"secret reviewer note"}`,
		},
		MetaKeyTaskManagementDeferredFence: map[string]interface{}{
			"installation_id": "manager",
			"instance_key":    "instance",
			"generation":      int64(2),
		},
	}

	public := PublicTaskMetadata(metadata)

	if _, leaked := public[MetaKeyDeferredLaunch].(map[string]interface{})[DeferredLaunchSkipDependencyRecoveryKey]; leaked {
		t.Fatal("dependency recovery state is internal")
	}
	if _, leaked := public[MetaKeyWorkflowMovePending]; leaked {
		t.Fatal("public metadata must not carry the transient workflow_move_pending marker")
	}
	if _, leaked := public[MetaKeyTaskManagementDeferredFence]; leaked {
		t.Fatal("public metadata must not carry the task management fence")
	}
	if _, ok := public["title_generated"]; !ok {
		t.Fatal("public metadata must preserve unrelated keys")
	}
	// The source map is never mutated by the projection.
	if _, ok := metadata[MetaKeyWorkflowMovePending]; !ok {
		t.Fatal("PublicTaskMetadata must not mutate the source metadata map")
	}
}

func TestPublicTaskMetadataRedactsInterruptedSessionOwnership(t *testing.T) {
	metadata := map[string]interface{}{
		MetaKeyInterruptedAt: "2026-11-25T10:00:00Z",
		MetaKeyInterruptedSessions: map[string]interface{}{
			"session-1": map[string]interface{}{
				"incarnation_id": "private-incarnation",
				"interrupted_at": "2026-11-25T10:00:00Z",
				"token":          "private-token",
			},
		},
		MetaKeyLegacyInterruptedAt: "2026-11-24T10:00:00Z",
	}

	public := PublicTaskMetadata(metadata)
	if _, ok := public[MetaKeyInterruptedSessions]; ok {
		t.Fatal("public metadata must not expose session interruption ownership")
	}
	if _, ok := public[MetaKeyLegacyInterruptedAt]; ok {
		t.Fatal("public metadata must not expose the legacy interruption timestamp")
	}
	if got := public[MetaKeyInterruptedAt]; got != metadata[MetaKeyInterruptedAt] {
		t.Fatalf("interrupted projection = %v, want %v", got, metadata[MetaKeyInterruptedAt])
	}
}

func TestPublicTaskMetadataRedactsStepHandoffCarry(t *testing.T) {
	metadata := map[string]interface{}{
		"ordinary": "visible",
		MetaKeyStepHandoffCarry: StepHandoffCarryToken{
			Handoff: "private handoff",
			StepID:  "step-next",
			Stamp:   "private-stamp",
		},
	}

	public := PublicTaskMetadata(metadata)
	if _, ok := public[MetaKeyStepHandoffCarry]; ok {
		t.Fatalf("public metadata must not expose %q", MetaKeyStepHandoffCarry)
	}
	if got := public["ordinary"]; got != "visible" {
		t.Fatalf("ordinary metadata = %v, want visible", got)
	}
	if _, ok := metadata[MetaKeyStepHandoffCarry]; !ok {
		t.Fatal("redaction must not mutate stored metadata")
	}
}

func TestPublicTaskMetadataNilAndEmpty(t *testing.T) {
	if got := PublicTaskMetadata(nil); got != nil {
		t.Fatalf("nil metadata must project to nil, got %v", got)
	}
	got := PublicTaskMetadata(map[string]interface{}{})
	if got == nil || len(got) != 0 {
		t.Fatalf("empty metadata must project to an empty map, got %v", got)
	}
}

func TestListTaskMetadataAllowlistBoundsAndMalformedValues(t *testing.T) {
	metadata := map[string]interface{}{
		"review_watch_id":                  "watch-1",
		"issue_watch_id":                   strings.Repeat("x", 257),
		"issue_url":                        strings.Repeat("u", 2049),
		"issue_number":                     float64(42),
		"config_mode":                      true,
		MetaKeyPortForwardingEnabled:       true,
		MetaKeyManagedConversationDetached: true,
		MetaKeyForkPRRequiresManualStart:   true,
		"workspace": map[string]interface{}{
			"mode":     "inherit_parent",
			"orphaned": true,
			"secret":   "drop",
		},
		MetaKeyWorkflowInitialSession: WorkflowInitialSessionSnapshot{
			SessionID:      "session-1",
			AgentProfileID: "profile-1",
		},
		MetaKeyWorkflowSessionRoute: WorkflowSessionRoute{
			OperationID:       "operation-1",
			DestinationStepID: "step-1",
			EntryIdentity:     "entry-1",
			TargetKind:        "session",
			DestinationID:     "session-2",
			Phase:             "prepared",
		},
		MetaKeyInitialSessionRuntimeConfig: map[string]interface{}{
			"model":  "one",
			"effort": "high",
		},
		MetaKeyInitialSessionRuntimeConfigProfileID: "profile-seed",
		"unknown_blob":      map[string]interface{}{"secret": "drop"},
		"last_launch_error": map[string]interface{}{"message": "drop"},
	}

	projected := ListTaskMetadata(metadata)
	if projected["review_watch_id"] != "watch-1" {
		t.Fatalf("review_watch_id = %v", projected["review_watch_id"])
	}
	if _, ok := projected["issue_watch_id"]; ok {
		t.Fatal("oversized scalar was retained")
	}
	if _, ok := projected["issue_url"]; ok {
		t.Fatal("oversized issue_url was retained")
	}
	if projected["issue_number"] != int64(42) {
		t.Fatalf("issue_number = %v (%T)", projected["issue_number"], projected["issue_number"])
	}
	if projected["config_mode"] != true || projected[MetaKeyPortForwardingEnabled] != true ||
		projected[MetaKeyManagedConversationDetached] != true ||
		projected[MetaKeyForkPRRequiresManualStart] != true {
		t.Fatal("boolean list metadata was not retained")
	}
	workspace := projected["workspace"].(map[string]interface{})
	if workspace["mode"] != "inherit_parent" || workspace["orphaned"] != true {
		t.Fatalf("workspace = %v", workspace)
	}
	if _, ok := workspace["secret"]; ok {
		t.Fatal("workspace extra key was retained")
	}
	initial := projected[MetaKeyWorkflowInitialSession].(map[string]interface{})
	if initial["session_id"] != "session-1" || initial["agent_profile_id"] != "profile-1" {
		t.Fatalf("workflow_initial_session = %v", initial)
	}
	route := projected[MetaKeyWorkflowSessionRoute].(map[string]interface{})
	if route["operation_id"] != "operation-1" || route["destination_session_id"] != "session-2" {
		t.Fatalf("workflow_session_route = %v", route)
	}
	if _, ok := route["target_kind"]; ok {
		t.Fatal("route target_kind was retained")
	}
	digest := projected["initial_session_runtime_config_digest"]
	if digest == nil {
		t.Fatal("runtime config digest missing")
	}
	for _, key := range []string{
		MetaKeyInitialSessionRuntimeConfig, "unknown_blob", "last_launch_error",
	} {
		if _, ok := projected[key]; ok {
			t.Fatalf("excluded metadata key %q was retained", key)
		}
	}

	reordered := map[string]interface{}{
		MetaKeyInitialSessionRuntimeConfig: map[string]interface{}{
			"effort": "high",
			"model":  "one",
		},
	}
	if got := ListTaskMetadata(reordered)["initial_session_runtime_config_digest"]; got != digest {
		t.Fatalf("digest is not key-order deterministic: %v != %v", got, digest)
	}
}

func TestListTaskMetadataRejectsOutOfRangeIssueNumbers(t *testing.T) {
	cases := []struct {
		name  string
		value float64
		want  bool
	}{
		{"min int64", float64(math.MinInt64), true},
		{"below min int64", math.Nextafter(float64(math.MinInt64), math.Inf(-1)), false},
		{"2^63", math.Ldexp(1, 63), false},
		{"largest float below 2^63", math.Nextafter(math.Ldexp(1, 63), 0), true},
	}
	for _, tc := range cases {
		projected := ListTaskMetadata(map[string]interface{}{"issue_number": tc.value})
		_, retained := projected["issue_number"]
		if retained != tc.want {
			t.Fatalf("%s: retained = %v, want %v", tc.name, retained, tc.want)
		}
	}
}

func TestListTaskMetadataDropsMalformedObjectsAndEmpty(t *testing.T) {
	projected := ListTaskMetadata(map[string]interface{}{
		"workspace":                                 map[string]interface{}{"mode": "bogus", "orphaned": "yes"},
		MetaKeyWorkflowInitialSession:               map[string]interface{}{"session_id": 7},
		MetaKeyWorkflowSessionRoute:                 "not-an-object",
		"issue_number":                              math.NaN(),
		MetaKeyInitialSessionRuntimeConfigProfileID: "profile",
	})
	if _, ok := projected["workspace"]; ok {
		t.Fatal("malformed workspace object was retained")
	}
	if _, ok := projected[MetaKeyWorkflowInitialSession]; ok {
		t.Fatal("malformed initial session object was retained")
	}
	if _, ok := projected[MetaKeyWorkflowSessionRoute]; ok {
		t.Fatal("malformed route object was retained")
	}
	if _, ok := projected["issue_number"]; ok {
		t.Fatal("NaN issue_number was retained")
	}
	if len(projected) != 1 {
		t.Fatalf("projected = %v, want only the valid profile id", projected)
	}
}
