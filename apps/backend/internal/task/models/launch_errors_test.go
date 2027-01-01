package models

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadLastAgentErrorUsesExplicitStampAndNormalizesRecoveryFields(t *testing.T) {
	metadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: map[string]interface{}{
			"message":            "base branch is missing",
			"occurred_at":        "2026-08-19T10:00:00Z",
			"stamp":              "pr-state-1",
			"task_repository_id": "task-repo-1",
			"recovery_actions":   []string{"retry_default", "retry_default", "unknown", "pick_base_branch", "mark_review_done"},
		},
	}

	lastError, ok := LoadLastAgentError(metadata)
	require.True(t, ok)
	require.Equal(t, "pr-state-1", lastError.Stamp())
	require.Equal(t, "task-repo-1", lastError.TaskRepositoryID)
	require.Equal(t, []string{
		RecoveryActionRetryDefault,
		RecoveryActionPickBaseBranch,
		RecoveryActionMarkReviewDone,
	}, lastError.RecoveryActions)
}

func TestNormalizeRecoveryActionsForCategoryFiltersActionsByLaunchCause(t *testing.T) {
	tests := []struct {
		name     string
		category string
		input    []string
		want     []string
	}{
		{
			name:     "generic launch failure",
			category: LaunchErrorCategoryGenericLaunchFailure,
			input:    []string{RecoveryActionRetryDefault, RecoveryActionPickBaseBranch, RecoveryActionMarkReviewDone},
			want:     []string{RecoveryActionRetryLaunch},
		},
		{
			name:     "workspace checkout failure",
			category: LaunchErrorCategoryWorkspaceCheckoutFailed,
			input:    []string{RecoveryActionRetryDefault, RecoveryActionRetryLaunch},
			want:     []string{RecoveryActionRetryLaunch},
		},
		{
			name:     "missing base branch",
			category: LaunchErrorCategoryBaseBranchMissing,
			input:    []string{RecoveryActionRetryLaunch, RecoveryActionRetryDefault, RecoveryActionPickBaseBranch},
			want:     []string{RecoveryActionRetryDefault, RecoveryActionPickBaseBranch},
		},
		{
			name:     "closed pull request",
			category: LaunchErrorCategoryPRAlreadyClosed,
			input:    []string{RecoveryActionRetryLaunch, RecoveryActionMarkReviewDone},
			want:     []string{RecoveryActionMarkReviewDone},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, NormalizeRecoveryActionsForCategory(test.category, test.input))
		})
	}
}

func TestTaskLaunchErrorStoreIsNoOpForSameStamp(t *testing.T) {
	firstTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	secondTime := firstTime.Add(time.Minute)
	metadata := map[string]interface{}{}

	first := TaskLaunchError{
		Message:          "base branch is missing",
		OccurredAt:       firstTime,
		StampValue:       "pr-state-1",
		TaskRepositoryID: "task-repo-1",
		RecoveryActions:  []string{RecoveryActionRetryDefault},
	}
	require.True(t, SetTaskLaunchError(metadata, first))

	second := first
	second.OccurredAt = secondTime
	second.Message = "a newer message for the same PR state"
	require.False(t, SetTaskLaunchError(metadata, second))

	stored, ok := LoadTaskLaunchError(metadata)
	require.True(t, ok)
	require.Equal(t, firstTime, stored.OccurredAt)
	require.Equal(t, first.Message, stored.Message)
	require.Equal(t, first.StampValue, stored.Stamp())
}

func TestTaskLaunchErrorClearRequiresMatchingStamp(t *testing.T) {
	metadata := map[string]interface{}{}
	require.True(t, SetTaskLaunchError(metadata, TaskLaunchError{
		Message:    "base branch is missing",
		OccurredAt: time.Now().UTC(),
		StampValue: "pr-state-1",
	}))

	require.False(t, ClearTaskLaunchError(metadata, "pr-state-old"))
	require.True(t, ClearTaskLaunchError(metadata, "pr-state-1"))
	_, ok := LoadTaskLaunchError(metadata)
	require.False(t, ok)
}

func TestStableLaunchErrorStampIsDeterministicAndBounded(t *testing.T) {
	first := StableLaunchErrorStamp("repo-1", "123", "open")
	second := StableLaunchErrorStamp("repo-1", "123", "open")
	require.Equal(t, first, second)
	require.Len(t, first, 32)
	require.NotEqual(t, first, StableLaunchErrorStamp("repo-1", "123", "closed"))
}

func TestLaunchErrorNormalizationBoundsPersistedMessages(t *testing.T) {
	longMessage := strings.Repeat("x", maxLaunchErrorMessageBytes+100)

	taskMetadata := map[string]interface{}{
		MetaKeyLastLaunchError: TaskLaunchError{Message: longMessage},
	}
	taskError, ok := LoadTaskLaunchError(taskMetadata)
	require.True(t, ok)
	require.Len(t, taskError.Message, maxLaunchErrorMessageBytes)

	sessionMetadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: LastAgentError{Message: longMessage},
	}
	sessionError, ok := LoadLastAgentError(sessionMetadata)
	require.True(t, ok)
	require.Len(t, sessionError.Message, maxLaunchErrorMessageBytes)
}

func TestLaunchErrorMatchesStampDoesNotFallBackWhenExplicitStampExists(t *testing.T) {
	occurredAt := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	legacyStamp := occurredAt.Format(time.RFC3339Nano) + ":boom"

	taskError := TaskLaunchError{Message: "boom", OccurredAt: occurredAt, StampValue: "explicit-task"}
	require.True(t, taskError.MatchesStamp("explicit-task"))
	require.False(t, taskError.MatchesStamp(legacyStamp))

	sessionError := LastAgentError{Message: "boom", OccurredAt: occurredAt, StampValue: "explicit-session"}
	require.True(t, sessionError.MatchesStamp("explicit-session"))
	require.False(t, sessionError.MatchesStamp(legacyStamp))
}

func TestLastAgentErrorNormalizesBootstrapCorrelationAndCauses(t *testing.T) {
	metadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: map[string]interface{}{
			"message":      "The agent could not start.",
			"occurred_at":  "2026-09-11T10:00:00Z",
			"phase":        "bootstrap",
			"execution_id": strings.Repeat("e", maxLaunchErrorIDBytes+20),
			"turn_id":      strings.Repeat("t", maxLaunchErrorIDBytes+20),
			"attempt_id":   strings.Repeat("a", maxLaunchErrorIDBytes+20),
			"details":      strings.Repeat("d", maxLaunchErrorDetailsBytes),
			"causes": []map[string]interface{}{
				{
					"operation": "resume",
					"code":      AgentErrorCauseCodePermissionDenied,
					"detail":    strings.Repeat("r", maxAgentErrorCauseDetailBytes+20),
				},
				{
					"operation": "restore_workspace",
					"code":      AgentErrorCauseCodeTransportUnavailable,
					"detail":    "workspace access failed",
				},
				{
					"operation": "resume",
					"code":      "raw-provider-error",
					"detail":    "must be ignored",
				},
			},
		},
	}

	lastError, ok := LoadLastAgentError(metadata)
	require.True(t, ok)
	require.Equal(t, LaunchErrorPhaseBootstrap, lastError.Phase)
	require.Len(t, lastError.ExecutionID, maxLaunchErrorIDBytes)
	require.Len(t, lastError.TurnID, maxLaunchErrorIDBytes)
	require.Len(t, lastError.AttemptID, maxLaunchErrorIDBytes)
	require.Len(t, lastError.Causes, 2)
	require.Len(t, lastError.Causes[0].Detail, maxAgentErrorCauseDetailBytes)
	require.Equal(t, AgentErrorCauseCodePermissionDenied, lastError.Causes[0].Code)
	require.Equal(t, AgentErrorCauseCodeTransportUnavailable, lastError.Causes[1].Code)
	require.LessOrEqual(t, len(lastError.Details)+sumCauseDetailBytes(lastError.Causes), maxLaunchErrorDetailsBytes)
}

func TestLoadLastAgentErrorIgnoresMalformedOptionalBootstrapFields(t *testing.T) {
	metadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: map[string]interface{}{
			"message":      "The agent could not start.",
			"occurred_at":  "2026-09-11T10:00:00Z",
			"phase":        map[string]interface{}{"unexpected": true},
			"execution_id": []string{"unexpected"},
			"turn_id":      []string{"unexpected"},
			"attempt_id":   42,
			"causes":       "not-a-cause-list",
		},
	}

	lastError, ok := LoadLastAgentError(metadata)
	require.True(t, ok)
	require.Equal(t, "", lastError.Phase)
	require.Equal(t, "", lastError.ExecutionID)
	require.Equal(t, "", lastError.TurnID)
	require.Equal(t, "", lastError.AttemptID)
	require.Empty(t, lastError.Causes)
}

func TestLoadLastAgentErrorKeepsCauseWhenOptionalEvidenceIsMalformed(t *testing.T) {
	metadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: map[string]interface{}{
			"message":     "The agent could not start.",
			"occurred_at": "2026-09-30T10:00:00Z",
			"causes": []map[string]interface{}{{
				"operation":       AgentErrorCauseOperationStart,
				"code":            AgentErrorCauseCodeModelUnavailable,
				"detail":          "The requested model is unavailable.",
				"reason":          AgentErrorCauseReasonRequestedNotAdvertised,
				"requested_model": map[string]interface{}{"unexpected": true},
				"effective_model": 42,
				"prompt_not_sent": "true",
			}},
		},
	}

	lastError, ok := LoadLastAgentError(metadata)
	require.True(t, ok)
	require.Len(t, lastError.Causes, 1)
	cause := lastError.Causes[0]
	require.Equal(t, AgentErrorCauseCodeModelUnavailable, cause.Code)
	require.Equal(t, AgentErrorCauseReasonRequestedNotAdvertised, cause.Reason)
	require.Empty(t, cause.RequestedModel)
	require.Empty(t, cause.EffectiveModel)
	require.Nil(t, cause.PromptNotSent)
}

func TestCopilotPluginPreparationCauseRoundTripsSafeEvidence(t *testing.T) {
	metadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: map[string]interface{}{
			"message":     "The selected Copilot plugins could not be prepared.",
			"occurred_at": "2026-11-05T10:00:00Z",
			"causes": []map[string]interface{}{{
				"operation":       AgentErrorCauseOperationStart,
				"code":            "plugin_preparation_failed",
				"detail":          "The selected Copilot plugins could not be prepared.",
				"reason":          "invalid_inventory",
				"runtime_version": "9.9.9",
			}},
		},
	}

	lastError, ok := LoadLastAgentError(metadata)
	require.True(t, ok)
	require.Len(t, lastError.Causes, 1)
	encoded, err := json.Marshal(lastError.Causes[0])
	require.NoError(t, err)
	var cause map[string]interface{}
	require.NoError(t, json.Unmarshal(encoded, &cause))
	require.Equal(t, "plugin_preparation_failed", cause["code"])
	require.Equal(t, "invalid_inventory", cause["reason"])
	require.Equal(t, "9.9.9", cause["runtime_version"])
}

func TestCopilotPluginPreparationCauseDropsInvalidEvidence(t *testing.T) {
	metadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: map[string]interface{}{
			"message":     "The agent could not start.",
			"occurred_at": "2026-11-05T10:00:00Z",
			"causes": []map[string]interface{}{{
				"operation":       AgentErrorCauseOperationStart,
				"code":            "plugin_preparation_failed",
				"detail":          "private native document /home/private",
				"reason":          "private_native_document",
				"runtime_version": "9.9.9 /home/private",
			}},
		},
	}

	lastError, ok := LoadLastAgentError(metadata)
	require.True(t, ok)
	require.Len(t, lastError.Causes, 1)
	encoded, err := json.Marshal(lastError.Causes[0])
	require.NoError(t, err)
	var cause map[string]interface{}
	require.NoError(t, json.Unmarshal(encoded, &cause))
	require.Equal(t, "plugin_preparation_failed", cause["code"])
	require.NotContains(t, cause, "reason")
	require.NotContains(t, cause, "runtime_version")
	require.NotContains(t, string(encoded), "private native document")
	require.Equal(t, AgentErrorCausePluginPreparationDetail, cause["detail"])
}

func TestSafeAgentErrorRuntimeVersionMatchesManagedSelector(t *testing.T) {
	for _, version := range []string{"1.0.104", "10.20.30+build.7"} {
		require.Equal(t, version, safeAgentErrorRuntimeVersion(version))
	}
	for _, version := range []string{
		"1.2.3-beta.1", "latest", "^1.2.3", "@github/copilot@1.2.3", "1.2.3 /home/private", "1.2.3\x00",
	} {
		require.Empty(t, safeAgentErrorRuntimeVersion(version), "version %q must be rejected", version)
	}
}

func TestNonPluginAgentErrorCausesDropRuntimeVersionEvidence(t *testing.T) {
	causes := NormalizeAgentErrorCauses([]AgentErrorCause{
		{
			Operation:      AgentErrorCauseOperationStart,
			Code:           AgentErrorCauseCodeModelUnavailable,
			Reason:         AgentErrorCauseReasonRequestedNotAdvertised,
			RequestedModel: "provider-model",
			RuntimeVersion: "1.0.105 /private/path",
		},
		{
			Operation:      AgentErrorCauseOperationStart,
			Code:           AgentErrorCauseCodePermissionModeFailed,
			Reason:         AgentErrorCauseReasonApplicationFailed,
			RequestedMode:  "safe",
			RuntimeVersion: "1.0.105 /private/path",
		},
	})
	require.Len(t, causes, 2)
	for _, cause := range causes {
		require.Empty(t, cause.RuntimeVersion)
	}
}

func TestSelectionCauseRoundTrip(t *testing.T) {
	metadata := map[string]interface{}{
		SessionMetaKeyLastAgentError: map[string]interface{}{
			"message":     "The agent could not start.",
			"occurred_at": "2026-09-30T10:00:00Z",
			"causes": []map[string]interface{}{{
				"operation":       AgentErrorCauseOperationStart,
				"code":            AgentErrorCauseCodeModelUnavailable,
				"reason":          "requested_not_advertised",
				"requested_model": "anthropic/claude-opus-4-8",
				"effective_model": "provider-default",
				"prompt_not_sent": true,
			}},
		},
	}

	lastError, ok := LoadLastAgentError(metadata)
	require.True(t, ok)
	encoded, err := json.Marshal(lastError)
	require.NoError(t, err)
	var projection map[string]interface{}
	require.NoError(t, json.Unmarshal(encoded, &projection))
	causes := projection["causes"].([]interface{})
	cause := causes[0].(map[string]interface{})
	require.Equal(t, "requested_not_advertised", cause["reason"])
	require.Equal(t, "anthropic/claude-opus-4-8", cause["requested_model"])
	require.Equal(t, "provider-default", cause["effective_model"])
	require.Equal(t, true, cause["prompt_not_sent"])
}

func TestNormalizeAgentErrorDetailsCountsAttemptedModelInBudget(t *testing.T) {
	cause := AgentErrorCause{
		Operation:      AgentErrorCauseOperationStart,
		Code:           AgentErrorCauseCodeModelSelectionFailed,
		Reason:         AgentErrorCauseReasonApplicationFailed,
		RequestedModel: "vendor/primary",
		AttemptedModel: "vendor/fallback",
	}
	causes := NormalizeAgentErrorCauses([]AgentErrorCause{cause})
	require.Len(t, causes, 1)
	causes = []AgentErrorCause{causes[0]}

	details := NormalizeAgentErrorDetails(strings.Repeat("d", maxLaunchErrorDetailsBytes), causes)
	cause = causes[0]
	evidenceBytes := len(cause.Operation) + len(cause.Code) + len(cause.Detail) + len(cause.Reason) +
		len(cause.RequestedModel) + len(cause.EffectiveModel) + len(cause.AttemptedModel) +
		len(cause.RequestedMode) + len(cause.EffectiveMode)
	require.LessOrEqual(t, len(details)+evidenceBytes, maxLaunchErrorDetailsBytes)
}

func TestNormalizeSelectionCauseRejectsUnsafeSelectorIDs(t *testing.T) {
	unsafeSelectors := []string{
		"model\u0085id",
		"model@credential-host",
		".config/agent/credentials.json",
		strings.Repeat("opaque", 8),
		strings.Repeat("m", maxAgentErrorSelectorBytes+1),
		"https://user:secret@example.test/model",
	}
	for index, selector := range unsafeSelectors {
		t.Run(string(rune('a'+index)), func(t *testing.T) {
			lastError, ok := LoadLastAgentError(map[string]interface{}{
				SessionMetaKeyLastAgentError: map[string]interface{}{
					"message":     "The agent could not start.",
					"occurred_at": "2026-09-30T10:00:00Z",
					"causes": []map[string]interface{}{{
						"operation":       AgentErrorCauseOperationStart,
						"code":            AgentErrorCauseCodeModelUnavailable,
						"reason":          AgentErrorCauseReasonRequestedNotAdvertised,
						"requested_model": selector,
						"prompt_not_sent": true,
					}},
				},
			})
			require.True(t, ok)
			require.Len(t, lastError.Causes, 1)
			require.Empty(t, lastError.Causes[0].RequestedModel)
			require.NotNil(t, lastError.Causes[0].PromptNotSent)
			require.True(t, *lastError.Causes[0].PromptNotSent)
		})
	}
}

func TestNormalizeAgentErrorCausesKeepsDistinctPromptEvidence(t *testing.T) {
	promptNotSent := true
	promptMayHaveBeenSent := false
	causes := NormalizeAgentErrorCauses([]AgentErrorCause{
		{
			Operation:      AgentErrorCauseOperationStart,
			Code:           AgentErrorCauseCodeModelUnavailable,
			Reason:         AgentErrorCauseReasonRequestedNotAdvertised,
			RequestedModel: "anthropic/claude-opus-4-8",
			PromptNotSent:  &promptNotSent,
		},
		{
			Operation:      AgentErrorCauseOperationStart,
			Code:           AgentErrorCauseCodeModelUnavailable,
			Reason:         AgentErrorCauseReasonRequestedNotAdvertised,
			RequestedModel: "anthropic/claude-opus-4-8",
			PromptNotSent:  &promptMayHaveBeenSent,
		},
	})
	require.Len(t, causes, 2)
	require.NotNil(t, causes[0].PromptNotSent)
	require.True(t, *causes[0].PromptNotSent)
	require.NotNil(t, causes[1].PromptNotSent)
	require.False(t, *causes[1].PromptNotSent)
}

func sumCauseDetailBytes(causes []AgentErrorCause) int {
	total := 0
	for _, cause := range causes {
		total += len(cause.Detail)
	}
	return total
}
