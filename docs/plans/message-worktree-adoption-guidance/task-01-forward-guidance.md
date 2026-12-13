---
id: "01-forward-guidance"
title: "Forward worktree adoption guidance"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-006
acceptance_criteria:
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-006.1
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-006.2
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
---

# Forward worktree adoption guidance

## Summary

Expose `WorktreeAdoptionGuidance` on the production message adapter. Use the
orchestrator service to resolve the capability before the handler saves the
first-turn prompt.

## Scope

- The `WorktreeAdoptionGuidance` forwarding method on `orchestratorWrapper`.
- A WebSocket regression at the handler, repository, and launch boundaries.

## Acceptance

- The adapter passes the context, task ID, and session ID to the service method
  and returns the service result.
- For a Worktree or Local environment, the persisted first-turn prompt and the
  launch payload match and contain one `WORKTREE ADOPTION:` section.
- For a Local Docker environment, both outputs match and omit the section.

## Implementation

1. Add `TestWSAddMessage_WorktreeAdoptionGuidance` in the `backendapp` package.
   Use `newBootStateTestHarness` and `orchestrator.NewService` for the database and service.
   Embed the production `orchestratorWrapper` in the launch recorder.
   Override only `StartCreatedSessionWithDeliverySubmission` to capture the launch payload.
2. Call `RegisterMessageRoutes` with a WebSocket dispatcher. Send `message.add` for
   a new `CREATED` session linked to each fixture environment. Check for a
   successful response. Compare the stored message with the captured payload.
   Count the occurrences of `WORKTREE ADOPTION:` in the payload.
3. Run the regression before editing the adapter. Expect the Worktree and Local
   cases to fail on the missing section and the Local Docker case to pass.
4. Add the forwarding method in `adapters.go` beside
   `TaskSessionCanvasGuidanceEnabled`. Use the signature
   `WorktreeAdoptionGuidance(ctx context.Context, taskID, sessionID string) (bool, error)`.
5. Run the tests and lint. Record the results here and update the plan.

## Verification

Run the regression from the repository root before the correction.

```bash
(cd apps/backend && CGO_ENABLED=1 go test -trimpath -tags fts5 -count=1 -v \
  -run '^TestWSAddMessage_WorktreeAdoptionGuidance$' ./internal/backendapp)
```

After the correction, run these checks from the repository root.

```bash
(cd apps/backend && CGO_ENABLED=1 go test -trimpath -tags fts5 -count=1 \
  -run '^(TestWSAddMessage_WorktreeAdoptionGuidance|TestWSAddMessage_CanvasGuidanceResolverControlsSavedPrompt|TestFormatKandevContext_WorktreeAdoptionFollowsCapability)$' \
  ./internal/backendapp ./internal/task/handlers ./internal/sysprompt)
(cd apps/backend && CGO_ENABLED=1 go build -trimpath -tags fts5 ./...)
bash scripts/lint-go-changed \
  apps/backend/internal/backendapp/adapters.go \
  apps/backend/internal/backendapp/adapters_worktree_adoption_test.go
git diff --check -- apps/backend/internal/backendapp docs/plans/message-worktree-adoption-guidance
```

## Files likely touched

- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/backendapp/adapters_worktree_adoption_test.go`

## Dependencies

None.

## Risks

A test double that implements the resolver itself can hide the adapter
omission. The launch capture must inherit the resolver from the production
wrapper.

## Parallelism

`sequential`

## Inputs

- [Agent guidance requirements](../../specs/tasks/requirements/agent-worktree-adoption.md#req-tasks-agent-worktree-adoption-006-agent-guidance)
- [Agent guidance design](../../specs/tasks/system-design/agent-worktree-adoption.md#agent-guidance)
- [Existing message route test pattern](../../../apps/backend/internal/backendapp/restart_mcp_catalog_test.go)
- [Existing formatter test](../../../apps/backend/internal/sysprompt/mcp_discovery_test.go)

## Results

- RED: `TestWSAddMessage_WorktreeAdoptionGuidance` failed for the Worktree,
  Local, and legacy host Local cases because the persisted prompt and launch
  payload had zero `WORKTREE ADOPTION:` sections. The Local Docker and
  unresolved-environment cases passed.
- Added `WorktreeAdoptionGuidance` to `orchestratorWrapper` beside
  `TaskSessionCanvasGuidanceEnabled`. The handler now resolves the capability
  through the production adapter before saving the first-turn prompt.
- GREEN: the regression passed all five executor cases. The saved prompt and
  the launch payload matched, and supported executors received the section
  exactly once.
- `TestWSAddMessage_CanvasGuidanceResolverControlsSavedPrompt` and
  `TestFormatKandevContext_WorktreeAdoptionFollowsCapability` passed.
- `golangci-lint` reported 0 issues for `internal/backendapp`.
- `go build -tags fts5 ./...` passed.
