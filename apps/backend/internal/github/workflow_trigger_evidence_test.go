package github

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWorkflowTriggerEvidence(t *testing.T) {
	t.Run("provider-1", func(t *testing.T) {
		t.Run("repository CI workflow files have complete ordinary PR triggers", func(t *testing.T) {
			for _, name := range []string{"backend-tests.yml", "e2e-tests.yml"} {
				data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", ".github", "workflows", name))
				require.NoError(t, err)
				definition, err := ParseWorkflowTriggerDefinition(data)
				require.NoError(t, err)
				pullRequest, ok := definition.Events["pull_request"]
				require.True(t, ok)
				require.Equal(t, []string{"main"}, pullRequest.Branches)
				require.False(t, pullRequest.Unsupported)
			}
		})

		t.Run("current ordinary PR run is registered for the exact fork head", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    branches: [main]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			input.ReadyEpochKnown = false
			input.ReadyEpochEventID = ""
			result := EvaluateWorkflowTriggerEvidence(input)
			require.True(t, result.Known)
			require.True(t, result.Registered)
			require.Equal(t, "head_only_pull_request", result.Reason)
		})

		t.Run("exact head push is accepted only on the candidate branch", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  push:\n    branches: [feature/*]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "push")
			input.HeadBranch = "feature/green"
			input.Run.HeadBranch = input.HeadBranch
			result := EvaluateWorkflowTriggerEvidence(input)
			require.True(t, result.Known)
			require.True(t, result.Registered)
			input.HeadBranch = "main"
			input.Run.HeadBranch = "main"
			result = EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "workflow_branch_mismatch", result.Reason)
		})

		t.Run("wrong PR association cannot register a check", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on: [pull_request]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			input.Run.PullRequests[0].Number++
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "workflow_candidate_association_unknown", result.Reason)
		})

		t.Run("non-head event types cannot register current candidate checks", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    types: [closed]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "workflow_trigger_action_unsupported", result.Reason)
		})
	})

	t.Run("provider-2", func(t *testing.T) {
		t.Run("ready-only workflow registers after the latest promotion", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    types: [ready_for_review]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			input.ReadyEpochKnown = true
			input.ReadyEpochEventID = "ready-2"
			input.ReadyEpochStartedAt = time.Date(2026, 12, 20, 6, 31, 0, 0, time.UTC)
			input.Run.CreatedAt = input.ReadyEpochStartedAt.Add(time.Second)
			result := EvaluateWorkflowTriggerEvidence(input)
			require.True(t, result.Known)
			require.True(t, result.Registered)
			require.Equal(t, "ready_epoch_run", result.Reason)
		})

		t.Run("pre-promotion or same-time run cannot satisfy the new epoch", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    types: [ready_for_review]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			input.ReadyEpochKnown = true
			input.ReadyEpochEventID = "ready-2"
			input.ReadyEpochStartedAt = time.Date(2026, 12, 20, 6, 31, 0, 0, time.UTC)
			input.Run.CreatedAt = input.ReadyEpochStartedAt
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "ready_run_not_registered", result.Reason)
		})

		t.Run("mixed PR actions cannot prove which event started the run", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    types: [opened, ready_for_review]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			input.ReadyEpochKnown = true
			input.ReadyEpochEventID = "ready-2"
			input.ReadyEpochStartedAt = time.Date(2026, 12, 20, 6, 31, 0, 0, time.UTC)
			input.Run.CreatedAt = input.ReadyEpochStartedAt.Add(time.Second)
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "workflow_trigger_action_ambiguous", result.Reason)
		})

		t.Run("second promotion requires the newer epoch and latest attempt", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    types: [ready_for_review]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			input.ReadyEpochKnown = true
			input.ReadyEpochEventID = "ready-3"
			input.ReadyEpochStartedAt = time.Date(2026, 12, 20, 7, 23, 0, 0, time.UTC)
			input.Run.CreatedAt = input.ReadyEpochStartedAt.Add(time.Second)
			input.LatestAttempt = false
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "workflow_attempt_stale", result.Reason)
		})
	})

	t.Run("provider-3", func(t *testing.T) {
		t.Run("definition revision without provenance remains unknown", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on: [push]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "push")
			input.DefinitionRevisionProven = false
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "workflow_definition_unknown", result.Reason)
		})

		t.Run("unsupported path filter remains unknown", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    paths: [apps/**]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "workflow_trigger_filter_unsupported", result.Reason)
		})

		t.Run("opened-ready history without a ready epoch cannot satisfy a ready-only job", func(t *testing.T) {
			definition, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    types: [ready_for_review]\n"))
			require.NoError(t, err)
			input := workflowTriggerInput(definition, "pull_request")
			input.ReadyEpochKnown = false
			input.ReadyEpochEventID = ""
			result := EvaluateWorkflowTriggerEvidence(input)
			require.False(t, result.Known)
			require.Equal(t, "ready_epoch_unknown", result.Reason)
		})
	})
}

func workflowTriggerInput(definition WorkflowTriggerDefinition, eventName string) WorkflowTriggerEvidenceInput {
	now := time.Date(2026, 12, 20, 6, 31, 2, 0, time.UTC)
	return WorkflowTriggerEvidenceInput{
		WorkflowID: 11, DefinitionRevision: "workflow-commit", DefinitionRevisionProven: true,
		Definition: definition, LatestAttempt: true, PullRequestNumber: 42, HeadSHA: "head-sha",
		HeadBranch: "feature/green", BaseBranch: "main", HeadRepositoryID: 22,
		Run: WorkflowRun{
			ID: 501, RunAttempt: 1, WorkflowID: 11, Event: eventName, Status: "completed", Conclusion: "success",
			HeadSHA: "head-sha", HeadBranch: "feature/green", HeadRepoID: 22, CreatedAt: now,
			PullRequests: []WorkflowRunPullRequest{{
				Number: 42, HeadSHA: "head-sha", HeadBranch: "feature/green", HeadRepoID: 22,
			}},
		},
	}
}
