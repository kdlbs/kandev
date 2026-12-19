---
id: "05-reconcile"
specification_version: 1
title: "Reconcile interrupted turns"
status: done
wave: 5
depends_on: []
finishes_after: ["04-builds"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-002
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-002.4
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 05: Reconcile interrupted turns

## Summary

Handle an interrupted turn whose old process still owns the journal. Preserve the existing stopped-owner checks.

## In scope

Reconcile the exact stream before restoring the native session. Extend the existing idle admission guard to conditionally stop a verified idle agent only during authorized Resume. Recheck under admission, await stop and use owner-scoped reclaim. A mismatch alone stays blocked. Fence duplicate attempts, cancellation and ownership changes.

## Out of scope

Force-kill by PID, journal deletion, automatic fresh provisioning and changes to other providers' stop policy.

## Acceptance

1. Exactly one idle stop and one native restore occur. No prompt repeats and both file types survive.
2. Live work reattaches when verified. Unknown ownership stays blocked. No live agent is killed or stopped work revived.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/live_terminal_control_retry_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_explicit_resume_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_cleanup_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_sprite_config_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_idle_resume_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_support_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_ws_test.go","apps/backend/internal/agent/runtime/agentctl/control.go","apps/backend/internal/agent/runtime/agentctl/control_test.go","apps/backend/internal/orchestrator/session_delivery_recovery.go","apps/backend/internal/orchestrator/session_delivery_retry_test.go","apps/backend/internal/agentctl/server/api/control_server.go","apps/backend/internal/agentctl/server/api/control_instance_test.go","apps/backend/internal/agentctl/server/api/server.go","apps/backend/internal/agentctl/server/api/server_handlers_test.go","apps/backend/internal/agentctl/server/instance/instance.go","apps/backend/internal/agentctl/server/instance/manager.go","apps/backend/internal/agentctl/server/instance/manager_concurrency_test.go","apps/backend/internal/agentctl/server/instance/manager_idle_reclaim_race_test.go","apps/backend/internal/agentctl/server/process/manager.go"],"scenarios":[
{"id":"idle-owner","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.4"],"owner":"05-reconcile","setup":"Leave the exact Sprite 2 agentctl journal owner alive after its task reaches WAITING_FOR_INPUT, then SIGKILL only the host controller.","action":"Restart the controller, submit two session.recover Resume requests and release the first response after the second response.","expected":"Exactly one idle stop or reattach and one native owner remain. No prompt repeats, the original task/session and both file types survive, and the provider Sprite set is unchanged.","check":"TestRemoteContinuitySpritesReclaimsOnlyStoppedJournalOwner and TestSpritesE2ERemoteContinuity/IdleOwnerDuplicateResumeLateResponse compare execution/native IDs, task and prompt counts, dirty Git files, response correlation and exact provider Sprite names.","surfaces":[]},
{"id":"live-owner","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.4"],"owner":"05-reconcile","setup":"Race an active sibling, changed generation, unreachable agent, mismatch or explicit Stop with recovery.","action":"Request Resume at the admission barrier.","expected":"Live work reattaches when verified. Unknown ownership stays blocked. No live agent is killed or stopped work revived.","check":"TestRetrySessionDelivery and agentctl admission tests under race detection. Count stop, create and dispatch operations.","surfaces":[]}
]}
```

## Verification

Start with the failing idle-owner case. A new turn could begin between inspection and stop. Inject a barrier at admission and prove the winning turn remains alive. Save the before and after results and the independent observations named in each scenario. Require executed assertions and record any skipped prerequisite as a gap.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^Test(RemoteContinuitySprites|Sprites)' -count=1 -timeout=10m)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator ./internal/agentctl/server/api -run 'Test(RetrySessionDelivery|.*Idle.*|.*Reclaim.*)' -count=1 -timeout=10m)
make -C apps/backend build-agentctl-linux build-mock-agent-linux
(cd apps/backend && \
  KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY="$PWD/bin/kandev" \
  KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY="$PWD/bin/mock-agent-linux-amd64" \
  KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" \
  go test -trimpath -tags sprites_e2e,fts5 -run '^TestSpritesE2ERemoteContinuity$/^(ExplicitResume|IdleOwnerDuplicateResumeLateResponse)$' -count=1 -v -timeout=20m ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go`
- `apps/backend/internal/orchestrator/session_delivery_recovery.go`
- `apps/backend/internal/orchestrator/session_delivery_retry_test.go`
- `apps/backend/internal/agentctl/server/api/control_server.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/agentctl/server/api/server_handlers_test.go`

## Dependencies

Use the local agentctl and journal fixtures to exercise idle admission, ownership and concurrent recovery. Keep the integrated provider check pending. Finish only after 04-builds is done and all original checks pass.

## Risks

A new turn could begin between inspection and stop. Inject a barrier at admission and prove the winning turn remains alive.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/remote-executor-continuity.md), [system design](../../specs/platform/system-design/remote-executor-continuity.md), [provider preflight](preflight.md) and the existing fixtures listed above. Include any additional touched sources and tests in the scenario inputs before recording evidence.

## Results

The owner-scoped idle stop is implemented across Resume admission, the authenticated agentctl route, and the instance manager. The manager checks the exact task/session owner under the stop lock and closes admission atomically with the idle check. A competing admitted workspace operation stays alive and returns busy; a matching owner can be stopped once. The client does not fall back to the legacy unscoped reclaim route.

Current local verification passes:

- The lifecycle race suite passes the journal-owner Resume guard, stopped/running candidate classification, duplicate attempts, retained file/journal checks and controller scenarios.
- The owner-admission race suite passes across lifecycle, agentctl client, control API, instance manager and orchestrator packages. It covers owner mismatch, canceled and missing Resume attempts, unsupported route behavior, the admission barrier, concurrent reclaim and delivery retries.
- Linux agentctl and mock-agent helper builds pass; all changed Go files are gofmt-clean.
- The work order's earlier owner-mismatch test fixture failure is retained. The client now sends the owner-scoped route, and the corrected fixture asserts its exact task/session body and conflict response.
- The live ExplicitResume scenario remains blocked before any provider request because no fresh scoped `fm2_` credential or disposable-organization marker is configured. The real prompt count, cursor/readback, file hashes, receipt, single restore and cleanup remain unverified.

The earlier lint contention failure is preserved. After the shared lock released, the current changed-Go lint run passed with 0 issues; gofmt and `git diff --check` also pass. This order remains `in_progress` because live evidence is missing and Task 04 remains an explicit finish dependency.

Current final refresh on 2026-12-18: lifecycle, orchestrator/API, agentctl-client and instance-manager race suites pass owner admission and reclaim checks. The new tagged idle-owner duplicate-Resume/late-response case compiles but has not reached provider assertions because the isolated credentials are absent.

```json
[
  {
    "id": "idle-owner",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "The first race run exposed a stale client test fixture: its server still returned success for the old owner-inspection flow, so the changed client received no owner-mismatch response.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-post-lint.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-post-lint.txt": "d9220b2130d49b3e00e69d53beb2ebf6690e250707903912ccf1de182f29214b"
    },
    "verdict": "fail",
    "resolution": "Updated the fixture to decode the owner-scoped request and return conflict for a mismatch; the current race rerun passes."
  },
  {
    "id": "idle-owner",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "All local owner-reclaim, Resume-attempt, admission-race and helper-build checks pass. The tagged ExplicitResume provider test stopped at the missing fresh scoped credential before making a provider request, so live stream/cursor/file/receipt readback and cleanup are still open.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-lifecycle-race-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-helper-build-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-lifecycle-race-iteration-3.txt": "4bcaa9a09b613792a6cce644b850336d8d5c234bcbe091ad15d0e30d917fad24",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-iteration-3.txt": "eac59516a504bc5f9ebb0225ea066991a7a4616aa16ddb4cdd1d0104643c5b0a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-helper-build-iteration-3.txt": "76afe654887d5d702c33f1f5b6f69c0ae2f3d0b097e46c636ef0cb6688961da8",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "The local fixture failure is fixed and covered by current race tests. Resume the provider-owned scenario only after Task 02 supplies the isolated credential and disposable organization marker."
  },
  {
    "id": "live-owner",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "The current race suite passes the winning-work admission barrier, active sibling and ownership-change guards, mismatch and cancellation handling, and delivery retry checks without duplicate stop/create/dispatch operations.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-iteration-3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-iteration-3.txt": "eac59516a504bc5f9ebb0225ea066991a7a4616aa16ddb4cdd1d0104643c5b0a"
    },
    "verdict": "pass"
  },
  {
    "id": "idle-owner",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "Current local lifecycle and owner-admission race suites, Linux helper builds, and changed-Go lint across all 41 modified backend files pass. The live ExplicitResume prerequisite gate still stops before provider access; provider readback, prompt/cursor/file/receipt verification, and cleanup remain open.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-lifecycle-race-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-helper-build-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-lifecycle-race-iteration-3.txt": "4bcaa9a09b613792a6cce644b850336d8d5c234bcbe091ad15d0e30d917fad24",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-iteration-3.txt": "eac59516a504bc5f9ebb0225ea066991a7a4616aa16ddb4cdd1d0104643c5b0a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-helper-build-iteration-3.txt": "76afe654887d5d702c33f1f5b6f69c0ae2f3d0b097e46c636ef0cb6688961da8",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-1.txt": "cdfb1b991d58a28c40fd8d1a55ba502053fdc6e0c29199ca7b17dc4c4c2163ca",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "The current local implementation and lint checks pass. Resume the live owner/readback scenario only after the isolated provider credential and disposable-organization marker are supplied and Task 04 finishes."
  },
  {
    "id": "live-owner",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "The current lifecycle, orchestrator/API and instance-manager/agentctl-client race suites pass ownership, cancellation, delivery retry and admission-barrier checks without duplicate stop/create/dispatch operations.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-race-resume-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt": "94262229af5fc7671120eabd94a8523b3217b22785adad74b1fb0b3e10609aab",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-race-resume-iteration-4.txt": "67723ccd0dcaeb534486680b2a2584ef88321196bf3c0eb378dd420e116c27b5",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-4.txt": "b28ec6fbf00f95e6689b284db847cdb330372c46570ddc2384eb72cafad45ff8"
    },
    "verdict": "pass",
    "resolution": "Refreshed local owner-admission and live-work evidence against current inputs."
  },
  {
    "id": "idle-owner",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "Current lifecycle and owner-admission race suites, Linux helper builds, gofmt and changed-Go lint pass. The tagged live ExplicitResume prerequisite gate remains blocked before provider access; live prompt/cursor/file/receipt readback and cleanup remain open.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-race-resume-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt": "94262229af5fc7671120eabd94a8523b3217b22785adad74b1fb0b3e10609aab",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-race-resume-iteration-4.txt": "67723ccd0dcaeb534486680b2a2584ef88321196bf3c0eb378dd420e116c27b5",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-4.txt": "b28ec6fbf00f95e6689b284db847cdb330372c46570ddc2384eb72cafad45ff8",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt": "b206f45a533b94367b6981cb34021323310925890daf79f07de96073546acc41",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Local ownership and race assertions pass. Resume live owner/readback verification only after the isolated provider credential and disposable-organization marker are available and Task 04 finishes."
  },
  {
    "id": "live-owner",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "Current race-detected orchestrator, control API, agentctl client and instance-manager suites pass the owner admission barrier, cancellation, mismatch and retry cases without duplicate stop/create/dispatch.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-5.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt": "e9009ba579ce2b3cdc8bf648116f3c06a60a6b30e3b34fdb45d9433ffe489883",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-5.txt": "852bdd95e0e20f5902d6e1fdec7c637069b74416b36776abcba266b50fd38593",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-5.txt": "571a7028ad685dad5a57ca07c10b762578fd839114aaa92e439632014a706d17"
    },
    "verdict": "pass",
    "resolution": "The local admission path remains owner-scoped and serialized; late or mismatched attempts cannot stop active work."
  },
  {
    "id": "idle-owner",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "Current lifecycle and owner-admission race suites pass, including the admission barrier and exactly-once local stop/reclaim behavior. Live ExplicitResume prompt/cursor/file/receipt readback and cleanup remain blocked pending the fresh scoped credential and disposable-organization marker; no provider request was made.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt": "e9009ba579ce2b3cdc8bf648116f3c06a60a6b30e3b34fdb45d9433ffe489883",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-5.txt": "852bdd95e0e20f5902d6e1fdec7c637069b74416b36776abcba266b50fd38593",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-5.txt": "571a7028ad685dad5a57ca07c10b762578fd839114aaa92e439632014a706d17",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Keep this order in_progress until provider readback/cleanup and the Task 04 finish dependency pass."
  },
  {
    "id": "live-owner",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "The current race-detected orchestrator/API retry suite, agentctl client suite, instance-manager admission suite, and lifecycle race suite pass owner mismatch, canceled attempts, the admission barrier, concurrent reclaim and late-owner guards without duplicate stop/create/dispatch.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-instance-race-resume-iteration-6.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt": "7be3edf159673ee807f1248495d3d040275264662de6ea31f517097e9e3ce4fb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-6.txt": "7915a8597494367071108f58538fe782cd4efac6f2c2a7ae78302fea86e99bd2",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-6.txt": "668ca1eca1e5338e0ff595372fa50737aa23fa1047808053c94da8b245e7092e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-instance-race-resume-iteration-6.txt": "38f02d842ffc4b020f44d29298cd833d171ca702060f09489c75f450d08dfb38"
    },
    "verdict": "pass",
    "resolution": "The owner-scoped admission path stays serialized; late or mismatched attempts cannot stop active work."
  },
  {
    "id": "idle-owner",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ed9b20ecadea30ce19db32c4645358938b7aa16224d89a7ae56ed551f6555d73",
    "observed": "The lifecycle race suite confirms exactly-once local idle reclaim under the authorized Resume attempt. Helper builds, changed-Go lint, and gofmt checks pass. Live ExplicitResume prompt/cursor/file/receipt readback and cleanup remain gated by the isolated provider credential and disposable-organization marker.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-instance-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/plan-next-after-task04-record.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt": "7be3edf159673ee807f1248495d3d040275264662de6ea31f517097e9e3ce4fb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-api-orchestrator-race-resume-iteration-6.txt": "7915a8597494367071108f58538fe782cd4efac6f2c2a7ae78302fea86e99bd2",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-client-race-resume-iteration-6.txt": "668ca1eca1e5338e0ff595372fa50737aa23fa1047808053c94da8b245e7092e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-manager-instance-race-resume-iteration-6.txt": "38f02d842ffc4b020f44d29298cd833d171ca702060f09489c75f450d08dfb38",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt": "b84e5964f74b75dfb5aa12319b9413efcad9b99a386a0ae27538e8910683c493",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82e7e9d95357a739cd39aef56ba1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/plan-next-after-task04-record.json": "65b160e430b9db129889b5fa06f3c8fac7b6d6cd77eed3fc6cfb1553437df152"
    },
    "verdict": "blocked",
    "resolution": "Local idle admission and reclaim checks pass. Keep this order in_progress until provider readback/cleanup and the Task 04 finish dependency pass."
  },
  {
    "id": "idle-owner",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "da0bd0ed39fef23bfed83ab9f89fbc5c41cd3decf87f91cf3b257f2f823a77ea",
    "observed": "The refreshed lifecycle and owner-admission race suites pass local exactly-once idle reclaim, ownership checks, admission barriers, cancellation, and delivery retry guards. The tagged ExplicitResume flow is blocked before provider access; it does not create an interrupted turn with an idle old journal owner, double Resume, or a late response. Live cursor, native restore, file and receipt readback remain unverified.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-resume-after-harness-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-resume-after-harness-iteration-1.txt": "f04e46fcb7308f119c3cef0695957df28568306484610ea4f016302d912442a8",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt": "2b7cfa8b1af46d7e00161d8d652a9704e4b829a2cb177eb4858bd35b6aa00424",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md": "b090ef5b9dc9d683d84c8a883ec7ed1e778604ca45b2e6c19c10cb20bbe1c435"
    },
    "verdict": "blocked",
    "resolution": "Complete real interrupted idle-owner Resume and duplicate/late-response readback after isolated provider setup."
  },
  {
    "id": "live-owner",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "da0bd0ed39fef23bfed83ab9f89fbc5c41cd3decf87f91cf3b257f2f823a77ea",
    "observed": "The current race-detected orchestrator retry and agentctl control API suites pass active-owner, changed-generation, cancellation and ownership barriers without duplicate stop/create/dispatch.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-resume-after-harness-iteration-1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-race-resume-after-harness-iteration-1.txt": "f04e46fcb7308f119c3cef0695957df28568306484610ea4f016302d912442a8"
    },
    "verdict": "pass",
    "resolution": "Current-input race coverage preserves live and uncertain owner safety."
  },
  {
    "id": "live-owner",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "da0bd0ed39fef23bfed83ab9f89fbc5c41cd3decf87f91cf3b257f2f823a77ea",
    "observed": "The current race-detected orchestrator and agentctl control API suites pass active-owner, changed-generation, cancellation and ownership barriers without duplicate stop/create/dispatch.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-final-owner-race-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-final-owner-race-iteration-2.txt": "0da1ae03cb9b95dc97fe14e93369ab8d68c868bb469c7694ec8b3dfeef459bd8"
    },
    "verdict": "pass",
    "resolution": "Current-input local active-owner and retry guards pass under the race detector."
  },
  {
    "id": "idle-owner",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "da0bd0ed39fef23bfed83ab9f89fbc5c41cd3decf87f91cf3b257f2f823a77ea",
    "observed": "The current orchestrator/control-API owner-admission race suite passes. The tagged live ExplicitResume command exits before provider access because the scoped credential and disposable-org marker are absent. The live flow also lacks an interrupted turn with an idle old journal owner, concurrent duplicate Resume, and a late old response; local race results do not prove that provider scenario.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-final-owner-race-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-final-owner-race-iteration-2.txt": "0da1ae03cb9b95dc97fe14e93369ab8d68c868bb469c7694ec8b3dfeef459bd8",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt": "90091d8901a2a2af3aa736d7e5bd2fd03f01f1ca352d2b5e58016f46b2491b02",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md": "d85f4fa375795e26382a0fae891dd4ae20be17309415c29972e8c3ba2de1fcc2"
    },
    "verdict": "blocked",
    "resolution": "Add the real interrupted idle-owner, duplicate Resume and late-response fixture, then verify one stop/restore, unchanged prompt count, cursor, native identity and files after isolated provider setup and Task 04."
  },
  {
    "id": "idle-owner",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "05f1f817e4e3b91308a0423e5395d762d3cb9d10410c03735018c817d1a368e6",
    "observed": "Local lifecycle, orchestrator/API, agentctl and instance-manager race tests pass the owner admission, idle stop/reclaim, cancellation, duplicate attempt and late-owner guards. The tagged interrupted idle journal-owner/double-Resume/late-response scenario compiles, but its provider run is blocked before API access by the missing isolated credential and retained fixture configuration.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-instance-admission-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-agentctl-admission-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt": "35b9454d01b267f8fa1cce8c18dbbeeefb6b4b2d3ee5cbbe5a3611bf72ce7154",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-instance-admission-race-current-final-iteration-1.txt": "b69c8c1764f8bc0287c2092ec8b0a41e0cd33572b74c9e18780953389a1f877e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-agentctl-admission-race-current-final-iteration-1.txt": "1def7d1b95bc864efadd57b330fe86a903131d0a743131f61ca454e230099b5f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-current-final-iteration-1.txt": "09d24a7fea91e440a48756c6925f315305444a87c15bb526a738f86fd619f2de",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt": "4fc7783d5921897a21d6a59f5c9f3406f2bececed268c116da017eefd9da5f5c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md": "7f6e7c9b1912cf77ee387f02e5da7dc7cfc201d3d1ea7128ee03946fc0feefd9"
    },
    "verdict": "blocked",
    "resolution": "Run the interrupted idle-owner provider scenario with the dedicated Sprite credentials; verify duplicate response correlation, one owner/restore, one prompt/dispatch and unchanged files/resources."
  },
  {
    "id": "live-owner",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "05f1f817e4e3b91308a0423e5395d762d3cb9d10410c03735018c817d1a368e6",
    "observed": "Current race-detected lifecycle, orchestrator/API, agentctl-client and instance-manager tests pass active sibling, changed generation, unreachable/mismatched owner, explicit Stop, cancellation and admission-barrier cases without duplicate stop/create/dispatch.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-instance-admission-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-agentctl-admission-race-current-final-iteration-1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt": "35b9454d01b267f8fa1cce8c18dbbeeefb6b4b2d3ee5cbbe5a3611bf72ce7154",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-instance-admission-race-current-final-iteration-1.txt": "b69c8c1764f8bc0287c2092ec8b0a41e0cd33572b74c9e18780953389a1f877e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-agentctl-admission-race-current-final-iteration-1.txt": "1def7d1b95bc864efadd57b330fe86a903131d0a743131f61ca454e230099b5f"
    },
    "verdict": "pass",
    "resolution": "The local owner-admission checks pass. The idle-owner live-provider requirement remains open."
  },
  {
    "id": "idle-owner",
    "attempt": 10,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "82752f5c25e74d4ef9885fcbbd6b43b0a8cad80f40f861a69d1b4928a05507a6",
    "observed": "The tagged package compiles, and the independent Sprite 2 command no longer requests V1/list-only inputs; it stops at the required missing primary token. Local owner admission and response correlation fakes pass. The real idle-owner duplicate-Resume/late-response provider assertions have not run.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt"
    ],
    "verdict": "blocked",
    "resolution": "Run the standalone IdleOwnerDuplicateResumeLateResponse command once the isolated primary credential and disposable-org marker are supplied.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt": "4aa2e46718f47be7cbda4032f88585e5d7528cdc71271a77be0664896626944e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md": "ae0b9f0c5ee3226fad119cacef190223a974f76f500a566af013536b261c36b7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt": "35b9454d01b267f8fa1cce8c18dbbeeefb6b4b2d3ee5cbbe5a3611bf72ce7154"
    }
  },
  {
    "id": "live-owner",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "82752f5c25e74d4ef9885fcbbd6b43b0a8cad80f40f861a69d1b4928a05507a6",
    "observed": "Current tagged configuration regression and existing lifecycle, orchestrator/API, agentctl-client and instance-manager race tests pass. The live-owner local checks are unaffected by the new optional fixture selection.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-instance-admission-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-agentctl-admission-race-current-final-iteration-1.txt"
    ],
    "verdict": "pass",
    "resolution": "Local owner admission remains passing; only provider-backed idle-owner proof is blocked.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-owner-admission-race-current-final-iteration-1.txt": "35b9454d01b267f8fa1cce8c18dbbeeefb6b4b2d3ee5cbbe5a3611bf72ce7154",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-instance-admission-race-current-final-iteration-1.txt": "b69c8c1764f8bc0287c2092ec8b0a41e0cd33572b74c9e18780953389a1f877e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/05-reconcile-agentctl-admission-race-current-final-iteration-1.txt": "1def7d1b95bc864efadd57b330fe86a903131d0a743131f61ca454e230099b5f"
    }
  },
  {
    "id": "idle-owner",
    "attempt": 11,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ee9b02a136647e72aeda390df600be1f60b53f474cbb2db72ab8645874fc39b0",
    "observed": "Concurrent live Resume with a delayed response kept one native owner, one prompt, one dispatch and the same Sprite inventory. The sibling controller-loss case is recorded separately.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt": "659a0e36754c75d8dd77b6f22f90f0d987d1e37af8dd3b2427259141191ebd1a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "live-owner",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ee9b02a136647e72aeda390df600be1f60b53f474cbb2db72ab8645874fc39b0",
    "observed": "The local race suite rejected running active agents, sibling owners and ambiguous status during journal reclaim.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "idle-owner",
    "attempt": 12,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "44e796881379f6ab640ab434cf994362fe7d1b524a2e06a408849cc4920a6528",
    "observed": "Concurrent live Resume with a delayed response kept one native owner, one prompt, one dispatch and the same Sprite inventory. The sibling controller-loss case is recorded separately.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log": "36d3000a17bae7a8ec954ec476c4e202c136fb8b64ec953e1620e73f8bc6e33b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt": "f81e0ffa921ac15d5f3f4dc10f3f4ea2629d84823c4ef67da576b31426c823f7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log": "098a3cf11e6c7973450cb3933edf56334454e9fc4d76eb6718c5c4b13d384a89"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "live-owner",
    "attempt": 10,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "44e796881379f6ab640ab434cf994362fe7d1b524a2e06a408849cc4920a6528",
    "observed": "The local race suite rejected running active agents, sibling owners and ambiguous status during journal reclaim.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log": "36d3000a17bae7a8ec954ec476c4e202c136fb8b64ec953e1620e73f8bc6e33b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt": "f81e0ffa921ac15d5f3f4dc10f3f4ea2629d84823c4ef67da576b31426c823f7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log": "098a3cf11e6c7973450cb3933edf56334454e9fc4d76eb6718c5c4b13d384a89"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "idle-owner",
    "attempt": 13,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "dae0df98a4986496fa8678b141b2037e2a20727470a4b88dadf8071298f53925",
    "observed": "Delayed and simultaneous Resume requests kept one owner, one prompt and one dispatch. Restart with the one-session ceiling preserved provider inventory and the queued message.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-RestartNoDispatch-3368139.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-RestartNoDispatch-3368139.txt": "a39aefe2d19074f263bb89b500414d8d6499084c11c0389a5729d447f30f2006"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  },
  {
    "id": "live-owner",
    "attempt": 11,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "dae0df98a4986496fa8678b141b2037e2a20727470a4b88dadf8071298f53925",
    "observed": "The integrated race suite guarded active and ambiguous ownership. Owner-scoped cleanup survived a lost response and a failed checkpoint.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-RestartNoDispatch-3368139.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-RestartNoDispatch-3368139.txt": "a39aefe2d19074f263bb89b500414d8d6499084c11c0389a5729d447f30f2006"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  }
]
```

Current-session changed-Go lint refresh: 0 issues across the modified backend packages. The prior contention attempt is preserved; the clean rerun passed.

Current-session verification refresh: lifecycle, orchestrator/control API, instance manager and agentctl client race suites pass. Linux helper builds and changed-Go lint pass. Live Resume prompt/cursor/file/receipt readback and cleanup remain blocked by the isolated provider prerequisites and the Task 04 finish dependency.

Current-input refresh on 2026-12-18: the lifecycle race suite, exact orchestrator/control API race command, agentctl client race suite, and instance-manager idle-reclaim race suite pass. Linux helper builds and changed-Go lint pass; 41 modified backend Go files are gofmt-clean. Live Resume readback remains blocked before provider access, and Task 04 remains a completion dependency.

Current-input refresh on 2026-12-18: the lifecycle race suite and exact orchestrator/control-API owner-admission race command pass. Live interrupted idle-owner Resume and late-response readback remain blocked before provider access.

Current-input refresh on 2026-12-18: the exact orchestrator/control-API owner-admission race suite passes. The provider Resume command is blocked before access, and the current live harness does not create an interrupted idle journal owner or double-Resume/late-response sequence.

Live verification on 2026-12-19. The live idle-owner scenario passed, including disposal, and guarded owner regressions passed locally. Finish depends on 04-builds.

The final refactor passed the focused race suite, tagged lint, the Linux backend build and both live Sprite 2 scenarios on 2026-12-19.

The integrated race and live idle-owner checks passed on 2026-12-19.
