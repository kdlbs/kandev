---
status: draft
system: agents
requirements:
  - REQ-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001
---

# Native code review writer exclusion

## Purpose

With `features.reviewWriterExclusion` on, a workflow-step review runs on a
reviewer distinct from the execution that wrote the change, and so does a
manual review an agent starts through MCP. With the flag off, or for reviews
started from the UI and agent-published findings, nothing changes.

## Writer identity

`review.Runner` receives `ExcludeWorkflowWriter` and an `OriginLookup` from
`backendapp/review_wiring.go`. After the runner resolves the reviewed session,
a workflow-step run reads that session's writer: logical and concrete profile
IDs, and the agent and model from the session's profile snapshot when the
snapshot belongs to the concrete profile. When the snapshot does not carry
them, the concrete profile is read directly, without dynamic selection, so a
writer's dynamic profile is never resolved into a new candidate. A session with
no agent writer, or an unreadable one, fails the launch with
`review_agent_unavailable` before a run row exists.

## Selection

The writer travels on the run's context. `Resolver.resolveDistinct` keeps the
existing precedence and moves to the next level only when the current level's
reviewer is the writer. A candidate with no model takes the same-agent utility
default, read once per run, and the identity and route keep that model.

For a profile with execution routing, `reviewProfileLookup` adds a request-
scoped candidate filter (`agentruntime.WithExecutionCandidateFilter`). The
resolver disables matching dynamic candidates in its loaded copy of the
profile, and rejects an excluded concrete profile, with
`ErrExecutionCandidateExcluded`. It does not change stored profiles, route
order, health, or policy, and does not consume a route or probe. An excluded
profile maps to `ErrNoDistinctReviewer` so the resolver tries the next level.

## Execution

The detached run carries the same exclusion. Before each attempt,
`reviewInference` re-reads the concrete profile and refuses it when its agent
or effective model changed since selection, or when it is the writer. Dynamic
fallback after a classified failure loads the filtered profile. Under
exclusion the session and host profile prompts receive the checked model
(`ExecuteInferenceProfileModelPrompt`, `ExecuteProfileModelPrompt`), so a
profile with no model cannot fall back to the agent's probed default. Without
exclusion both pass an empty model and keep the profile's own model.

## Limits

The writer is the reviewed session's recorded execution. A step entered after
several sessions changed the workspace compares only with that session.

## Manual reviews started through MCP

`handleRunTaskReview` sets `RunRequest.Origin` only for an MCP caller. A task
session caller (an `mcpscope` principal) reviews its own session, ignoring any
payload session, and its writer is read from that session record; a review of
another task uses that task's primary session. Such a request sets
`OriginRequired`, so an unreadable writer refuses the run. A trusted external
MCP caller uses the target task's primary session writer and does not require
one when the session has no agent profile. With the flag on, the runner builds
the same exclusion from `Origin` for a non-workflow trigger; with it off, the
field is ignored. A UI request sets neither field.
