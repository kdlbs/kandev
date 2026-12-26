---
id: "01-claim-prepared-session"
specification_version: 1
title: "Start the unused prepared session"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001
acceptance_criteria:
  - AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.6
  - AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.9
  - AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.11
  - AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.12
  - AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.13
system_design:
  - ../../specs/agents/system-design/spawn-session-effective-profile.md
---

# Task 01: Start the unused prepared session

## Summary

An explicit spawn starts the task's sole unused prepared session when profile
and executor match. This keeps the inherited model and prevents a duplicate
session. All other explicit spawns stay distinct.

## In scope

- The spawn claim and its call in `startTask`.
- Handler regressions, including preparation in progress and concurrent spawns.
- Tool description and public documentation.

## Out of scope

- New request or response fields, schema, or frontend changes.
- Seed consumption, workflow routing, and dependency-launch behavior.

## Acceptance

- The incident sequence yields one session that launches with the inherited
  model and options.
- Every ineligible case yields a distinct session and an unchanged prepared one.
- Existing spawn, binding, and dependency-launch tests pass without edits to
  their assertions.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/dependency_prepared_session.go","apps/backend/internal/orchestrator/dependency_prepared_session_test.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/mcp/handlers/spawn_session.go","apps/backend/internal/mcp/handlers/spawn_session_prepared_test.go","apps/backend/internal/mcp/handlers/spawn_session_integration_test.go","apps/backend/internal/mcp/handlers/spawn_session_binding_test.go","apps/backend/internal/mcp/server/server.go","apps/backend/internal/mcp/server/spawn_session_tool_test.go","docs/public/agent-communication.md","docs/public/automation-and-mcp.md",".changelog/pr-6241.json"],"scenarios":[{"id":"start-prepared","ac":["AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.11"],"owner":"01-claim-prepared-session","setup":"Seed a task runtime override, then prepare its first session; cover completed and in-progress preparation","action":"Spawn with the same profile through the MCP handler","expected":"One persisted session, returned and launched once with the seeded model and options","check":"Go handler integration test with SQLite","surfaces":[]},{"id":"ineligible-stays-distinct","ac":["AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.9","AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.12"],"owner":"01-claim-prepared-session","setup":"Prepared session with a different profile or executor, a message, a turn, a sibling, or a workflow route or binding","action":"Spawn through the MCP handler","expected":"One added distinct session and an unchanged prepared session","check":"Table-driven Go handler integration test plus existing spawn tests","surfaces":[]},{"id":"concurrent-claim","ac":["AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.13"],"owner":"01-claim-prepared-session","setup":"One eligible prepared session","action":"Run two spawns with different prompts concurrently","expected":"Two sessions in total, distinct returned IDs, and one matching prompt per session","check":"Go handler integration test with the race detector","surfaces":[]},{"id":"contract-text","ac":["AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.6"],"owner":"01-claim-prepared-session","setup":"Registered MCP tool and public docs","action":"Read the tool description and run the docs validator","expected":"Both state the prepared-session exception","check":"Tool registration test and public docs validation","surfaces":[]}]}
```

## Verification

The highest-risk case is a spawn during preparation. A second runtime launch or
a second session row in `start-prepared` exposes it.

```bash
(cd apps/backend && go test -trimpath -race ./internal/mcp/handlers -run 'TestHandleSpawnSession' -count=1)
(cd apps/backend && go test -trimpath ./internal/mcp/server -run 'SpawnSession' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'Prepared|Spawn|ProfileExplicit|Dependenc' -count=1)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/dependency_prepared_session.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/mcp/handlers/spawn_session.go` (comment only)
- `apps/backend/internal/mcp/handlers/spawn_session_prepared_test.go` (new)
- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/server/spawn_session_tool_test.go`
- `docs/public/agent-communication.md`

## Dependencies

None.

## Risks

- `startTask` is already long. Keep the new branch to a single helper call.
- The claim holds the session lifecycle lock through launch. Confirm that the
  launch path does not acquire that lock again, as the dependency claim does.

## Parallelism

`sequential`

## Inputs

- System design, "Prepared initial session".
- `claimPreparedDependencyPrimary` and its tests.
- `newSpawnReuseFixture` in `spawn_session_integration_test.go`.

## Results

First failure, before the production change:
`go test -trimpath ./internal/mcp/handlers -run 'TestHandleSpawnSession_(StartsUnused|KeepsIneligible|ConcurrentSpawns)'`
failed `StartsUnusedPreparedSession` (both variants) and `ConcurrentSpawnsClaimPreparedSessionOnce`
because each spawn returned a new session ID. The ineligible table passed, as expected for
unchanged behavior. After the change all Verification commands passed. No existing
assertion changed; the tool registration test gained one assertion for the exception.

Review follow-up: the step's `configure_session` rule overwrote a claimed session's model.
`TestHandleSpawnSession_PreparedSessionKeepsConfigOverWorkflowRule/reused_session` failed
with `workflow-model` before the fix. The race tests now gate on the runtime boundary and
assert launch and start counts.

A UI prepare records no workflow source binding, so steps with a pinned profile also qualify.

```json
[{"id": "start-prepared", "attempt": 1, "revision": "a259c5fe30", "digest": "0f9d7e2f71023c0a70074a0fbf6217cc0a2c5b82956eb301f4a665ea9fa19cf6", "observed": "One session, returned and launched with the seeded override, after completed and in-progress preparation", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log": "45f9ddd9855016539ad5dc7aea2b8b09a1295690fe3c4de149370c3a368299f2"}, "verdict": "pass"}, {"id": "ineligible-stays-distinct", "attempt": 1, "revision": "a259c5fe30", "digest": "0f9d7e2f71023c0a70074a0fbf6217cc0a2c5b82956eb301f4a665ea9fa19cf6", "observed": "Each ineligible case added one distinct session and left the prepared one unstarted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log": "45f9ddd9855016539ad5dc7aea2b8b09a1295690fe3c4de149370c3a368299f2"}, "verdict": "pass"}, {"id": "concurrent-claim", "attempt": 1, "revision": "a259c5fe30", "digest": "0f9d7e2f71023c0a70074a0fbf6217cc0a2c5b82956eb301f4a665ea9fa19cf6", "observed": "Two sessions, one reusing the prepared row, each receiving only its own prompt, with -race", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log": "45f9ddd9855016539ad5dc7aea2b8b09a1295690fe3c4de149370c3a368299f2"}, "verdict": "pass"}, {"id": "contract-text", "attempt": 1, "revision": "a259c5fe30", "digest": "0f9d7e2f71023c0a70074a0fbf6217cc0a2c5b82956eb301f4a665ea9fa19cf6", "observed": "Tool registration test and public docs validation passed", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-20261226002216/verify.log": "45f9ddd9855016539ad5dc7aea2b8b09a1295690fe3c4de149370c3a368299f2"}, "verdict": "pass"}, {"id": "start-prepared", "attempt": 2, "revision": "565a8d4322", "digest": "463fe0c8952d4fb49a572b0f6f262a8832b7ef98f400c0ea2cff7994fc87f0cb", "observed": "One session, returned and launched with the seeded override, after completed and in-progress preparation", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Reran after the review fixup on the rebased branch"}, {"id": "ineligible-stays-distinct", "attempt": 2, "revision": "565a8d4322", "digest": "463fe0c8952d4fb49a572b0f6f262a8832b7ef98f400c0ea2cff7994fc87f0cb", "observed": "Each ineligible case added one distinct session and left the prepared one unstarted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Reran after the review fixup on the rebased branch"}, {"id": "concurrent-claim", "attempt": 2, "revision": "565a8d4322", "digest": "463fe0c8952d4fb49a572b0f6f262a8832b7ef98f400c0ea2cff7994fc87f0cb", "observed": "Two sessions, one reusing the prepared row, each receiving only its own prompt, with -race", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Reran after the review fixup on the rebased branch"}, {"id": "contract-text", "attempt": 2, "revision": "565a8d4322", "digest": "463fe0c8952d4fb49a572b0f6f262a8832b7ef98f400c0ea2cff7994fc87f0cb", "observed": "Tool registration test and public docs validation passed", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Reran after the review fixup on the rebased branch"}, {"id": "start-prepared", "attempt": 3, "revision": "35eb3dc3b3", "digest": "7953659be63853c1e3a630f1cc7108a6db8a149a3e255e9da2af3844cd03d1d2", "observed": "One session, returned and launched with the seeded override, after completed and in-progress preparation", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Declared the changed docs and release note as inputs"}, {"id": "ineligible-stays-distinct", "attempt": 3, "revision": "35eb3dc3b3", "digest": "7953659be63853c1e3a630f1cc7108a6db8a149a3e255e9da2af3844cd03d1d2", "observed": "Each ineligible case added one distinct session and left the prepared one unstarted", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Declared the changed docs and release note as inputs"}, {"id": "concurrent-claim", "attempt": 3, "revision": "35eb3dc3b3", "digest": "7953659be63853c1e3a630f1cc7108a6db8a149a3e255e9da2af3844cd03d1d2", "observed": "Two sessions, one reusing the prepared row, each receiving only its own prompt, with -race", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Declared the changed docs and release note as inputs"}, {"id": "contract-text", "attempt": 3, "revision": "35eb3dc3b3", "digest": "7953659be63853c1e3a630f1cc7108a6db8a149a3e255e9da2af3844cd03d1d2", "observed": "Tool registration test and public docs validation passed", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/spawn-reuse-prepared-fixup-20261226103922/verify.log": "c3437f5af028dec5ad25ff9de1e1f801c8632b31a07dbd0aa9df361ef857b44c"}, "verdict": "pass", "resolution": "Declared the changed docs and release note as inputs"}]
```
