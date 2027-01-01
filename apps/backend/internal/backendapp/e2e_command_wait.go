package backendapp

import (
	"time"

	"github.com/gin-gonic/gin"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

const commandWaitFixtureExplicitJob = "explicit"

// The mock ACP binary has no OpenCode plugin API. Inject only the observations
// exercised by packaged conformance at the agent stream boundary.
func handleCommandWaitFixture(repo *sqliterepo.Repository, eventBus bus.EventBus) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		id := c.Param("session")
		row, err := repo.GetTaskSession(ctx, id)
		if err != nil || row == nil {
			c.Status(404)
			return
		}
		job, phase := c.Param("job"), c.Param("phase")
		if !isCommandWaitFixtureJob(job) {
			c.Status(400)
			return
		}
		start := row.StartedAt.UTC()
		obs := streams.WorkloadRunObservation{SessionID: id, WorkID: job, RunID: job, SourceCallID: "call-" + job, Title: commandWaitFixtureTitle(job), Kind: streams.WorkloadKindShell, CommandWait: phase, CommandGeneration: 1, StartedAt: &start, Capabilities: streams.InspectionOnlyWorkloadCapabilities()}
		if !setCommandWaitFixturePhase(&obs, phase, job) {
			c.Status(400)
			return
		}

		if prior, err := repo.GetBackgroundWorkload(ctx, id, job); err == nil && prior != nil && prior.OriginTurnID != "" {
			obs.OriginTurnID = prior.OriginTurnID
		} else if turn, err := repo.GetLatestTurnBySessionID(ctx, id); err == nil && turn != nil {
			obs.OriginTurnID = turn.ID
		}
		payload := agentruntime.AgentStreamEventPayload{TaskID: row.TaskID, SessionID: id, AgentType: "opencode-acp", AgentID: row.AgentExecutionID, ExecutionID: row.AgentExecutionID, Data: &agentruntime.AgentStreamEventData{Type: streams.EventTypeBackgroundWorkUpdated, BackgroundWork: &obs}}
		if err := eventBus.Publish(ctx, events.BuildAgentStreamSubject(id), bus.NewEvent(events.AgentStream, "agent-manager", payload)); err != nil {
			c.Status(500)
			return
		}
		c.Status(204)
	}
}

func isCommandWaitFixtureJob(job string) bool {
	switch job {
	case "timeout", commandWaitFixtureExplicitJob, "manual", string(streams.WorkloadActionStop):
		return true
	default:
		return false
	}
}

func setCommandWaitFixturePhase(obs *streams.WorkloadRunObservation, phase, job string) bool {
	switch phase {
	case streams.CommandWaitLive, streams.CommandWaitConfirmed:
		obs.CommandConfirmed = time.Now().UnixMilli()
		obs.State = streams.RunStateRunning
	case streams.CommandWaitLost:
		obs.State = streams.RunStateUnknown
	case streams.CommandWaitExited, streams.CommandWaitConsumed:
		now := time.Now().UTC()
		obs.FinishedAt = &now
		obs.State = streams.RunStateCompleted
		if job == commandWaitFixtureExplicitJob {
			obs.State = streams.RunStateFailed
		}
	default:
		return false
	}
	return true
}

func commandWaitFixtureTitle(job string) string {
	switch job {
	case "timeout":
		return "Run backend tests"
	case commandWaitFixtureExplicitJob:
		return "Build web app"
	default:
		return "Shell"
	}
}
