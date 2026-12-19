package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func TestRemoteContinuitySpritesGuardedResume(t *testing.T) {
	ctx := WithResumeAttemptID(context.Background(), "explicit")
	record := &models.ExecutorRunning{TaskID: "task", SessionID: "session", AgentExecutionID: "old", Runtime: agentruntime.RuntimeSprites}
	owner := &RemoteRecoverySnapshot{SessionState: models.TaskSessionStateWaitingForInput, TaskEnvironmentID: "env"}
	req := &LaunchRequest{RecoveryAction: spriteResumeAction, TaskID: "task", SessionID: "session", TaskEnvironmentID: "env", PreviousExecutionID: "old", ACPSessionID: "native", StartAgent: true}
	require.True(t, idleSpriteResumeMatches(ctx, req, record, owner))
	require.False(t, idleSpriteResumeMatches(context.Background(), req, record, owner))
	for name, change := range map[string]func(*LaunchRequest){
		"automatic":           func(r *LaunchRequest) { r.RecoveryAction = "" },
		"another execution":   func(r *LaunchRequest) { r.PreviousExecutionID = "different" },
		"another environment": func(r *LaunchRequest) { r.TaskEnvironmentID = "different" },
		"replay":              func(r *LaunchRequest) { r.TaskDescription = "prompt" },
		"fresh":               func(r *LaunchRequest) { r.ReplaceNativeConversation = true },
		"pending":             func(r *LaunchRequest) { r.InitialDeliverySubmissionID = "queued" },
		"no native":           func(r *LaunchRequest) { r.ACPSessionID = "" },
	} {
		r := *req
		change(&r)
		require.False(t, idleSpriteResumeMatches(ctx, &r, record, owner), name)
	}
	owner.RecoverableDeliveryPending = true
	require.False(t, idleSpriteResumeMatches(ctx, req, record, owner))
	owner.RecoverableDeliveryPending = false
	owner.SessionState = models.TaskSessionStateRunning
	require.False(t, idleSpriteResumeMatches(ctx, req, record, owner))
}

func TestRemoteContinuitySpritesGuardedOwnerTransition(t *testing.T) {
	record := &models.ExecutorRunning{TaskID: "task", SessionID: "session", AgentExecutionID: "old", Runtime: agentruntime.RuntimeSprites}
	before := &RemoteRecoverySnapshot{TaskID: "task", SessionID: "session", AgentExecutionID: "old", Runtime: string(agentruntime.RuntimeSprites), SessionState: models.TaskSessionStateWaitingForInput, TaskEnvironmentID: "env"}
	current := *before
	current.SessionState = models.TaskSessionStateStarting
	require.True(t, sameStartingSpriteOwner(before, &current, record))
	require.Equal(t, models.TaskSessionStateWaitingForInput, before.SessionState)
	current.RouteGeneration++
	require.False(t, sameStartingSpriteOwner(before, &current, record))
	current.RouteGeneration--
	current.RecoverableDeliveryPending = true
	require.False(t, sameStartingSpriteOwner(before, &current, record))
	current.RecoverableDeliveryPending = false
	before.SessionState = models.TaskSessionStateRunning
	require.False(t, sameStartingSpriteOwner(before, &current, record))
}
