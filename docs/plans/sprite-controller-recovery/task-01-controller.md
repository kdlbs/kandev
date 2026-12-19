---
id: "01-controller"
specification_version: 1
title: "Recover the retained Sprite controller"
status: done
wave: 2
depends_on: []
finishes_after: ["02-transport"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-002
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-002.3
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 01: Recover the retained Sprite controller

## Summary

Allow explicit Resume to bring back the managed listener on the same Sprite. Preserve each session's independent recovery checks.

## In scope

First extend TestRemoteContinuitySprites with controller-loss. Observe the failed health wait before changing the reconnect path. Carry explicit recovery intent from the caller, verify retained bindings, serialize by Sprite and recheck under the lock. Start the managed listener once within the existing deadline only on verified absence. Continue through normal health and instance admission. Preserve safe diagnostic causes.

## Out of scope

Automatic relaunch during inventory, custom launch scripts, installation, new UI, changes to fresh setup or journal format.

## Acceptance

1. A retained workspace with a missing listener resumes without preparation, duplicate submission or loss of edits.
2. Concurrent sessions share one healthy listener and keep distinct owners.
3. Ambiguous probes, cancellation and missing expected state preserve the recovery block without destructive fallback.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_explicit_resume_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_cleanup_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_sprite_config_test.go","apps/backend/internal/agent/runtime/lifecycle/default_scripts_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_support_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_backend.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_network.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go"],"scenarios":[
{"id":"controller-loss","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.3"],"owner":"01-controller","setup":"Retain a disposable Sprite with edited and untracked files, saved conversation and journal. Stop the fixture agent and controller.","action":"Resume explicitly and send one distinct follow-up after recovery.","expected":"One managed start, same workspace, conversation and journal, no setup or replay and one new response.","check":"TestRemoteContinuitySprites/controller-loss and TestSpritesE2ERemoteContinuity/ExplicitResume. Compare file hashes, native ID, receipts and dispatch counts before and after.","surfaces":[]},
{"id":"siblings","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.3"],"owner":"01-controller","setup":"Two session owners share one Sprite with an absent listener, then repeat with a healthy listener.","action":"Race two explicit resumes behind a barrier.","expected":"One start when absent, zero when healthy, separate journals and no cross-session adoption.","check":"TestRemoteContinuitySprites/siblings under race detection with launch counts and owner readback.","surfaces":[]},
{"id":"uncertain","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.3"],"owner":"01-controller","setup":"Inject transport timeout, competing port, live slow process, missing journal, cancellation and passive inventory separately.","action":"Attempt recovery and inspect commands and retained owner.","expected":"No start, deletion, prompt or reset. Unresolved sessions stay guarded.","check":"TestRemoteContinuitySprites/uncertain checks command trace, bounded return and unchanged retained data.","surfaces":[]}
]}
```

## Verification

Record the initial failing controller-loss assertion, passing race output and disposable provider readback. Confirm the provider test ran without skips and remove only fixture resources. Update scenario inputs for any additional changed paths.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestRemoteContinuitySprites$/^controller-loss$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^Test(RemoteContinuitySprites|Sprites)' -count=1 -timeout=10m)
make -C apps/backend build-agentctl-linux build-mock-agent-linux
(cd apps/backend && \
  KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY="$PWD/bin/kandev" \
  KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY="$PWD/bin/mock-agent-linux-amd64" \
  KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" \
  go test -trimpath -tags sprites_e2e,fts5 -run '^TestSpritesE2ERemoteContinuity$/^(ExplicitResume|IdleOwnerDuplicateResumeLateResponse)$' -count=1 -v -timeout=20m ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

Under apps/backend/internal/agent/runtime/lifecycle/ use executor_sprites.go, executor_sprites_operations.go, executor_sprites_operations_test.go and executor_sprites_e2e_test.go.

## Dependencies

Use the command fixture to reproduce listener loss, simultaneous resumes and ambiguous probes. Finish only after 02-transport is done and all original checks pass.

## Risks

A lost start acknowledgement can cause duplicate processes. Reprobe before another attempt. Never infer absence from a transport error.

## Parallelism

sequential

## Inputs

[Requirement 002](../../specs/platform/requirements/remote-executor-continuity.md), [Sprite process loss](../../specs/platform/system-design/remote-executor-continuity.md), existing retained journal tests and TestSpritesE2ERemoteContinuity/ExplicitResume.

## Results

The retained controller recovery path is implemented with explicit reconnect intent, retained Sprite identity verification, a fail-closed in-VM probe, per-Sprite serialization, one managed start on confirmed absence, and normal health verification. Dirty tracked/untracked files and the saved journal are covered by the local controller-loss fixture.

Verification:

- The initial controller-loss case failed before the repair because Resume waited for a controller that was absent (`01-controller-red-iteration-1.txt`). The current exact local controller-loss test passes.
- The controller-specific race suite passes the controller-loss, sibling-owner, uncertain-probe, cancellation, and retained-journal assertions.
- `make -C apps/backend build-agentctl-linux build-mock-agent-linux` passes.
- Scoped changed-Go lifecycle lint passes with 0 issues; `git diff --check` passes.
- The work order's broader race command was also run. Its only failure was the deliberately red Task 05 `matching_running_idle_owner` regression case; the Task 05 fix is scheduled next, after Task 04. This attempt remains at `01-controller-race-final-20261217.txt`; rerun the exact broader command after Task 05.
- The required tagged `ExplicitResume` provider scenario was not run because no fresh scoped `fm2_` credential and disposable-org marker are configured. The existing credential-gate result confirms the prerequisite failure occurs before any provider request (`02-transport-live-e2e-iteration-2.txt`). Real provider readback, file hashes, receipts, and cleanup remain unverified.

Current-input evidence refresh:

- The exact controller-loss test and the targeted controller/build-profile race suite pass against input digest `9870a7e27f3283ca86ea721aa20af9bab492313e5551dddb5f22e46d1c08df3e` (`01-controller-loss-final.txt`, `01-04-targeted-race-final.txt`). The Linux helper build and scoped lifecycle lint also pass on the current controller sources.
- The work-order-wide race command still has a preserved failure in Task 05's intentionally red idle-owner case (`04-builds-race-after-policy.txt`). Rerun it after the admission repair.
- The provider check is still blocked before making a provider request by the missing fresh scoped credential and disposable-org marker. Keep this order `in_progress` until Task 02 supplies live readback and cleanup evidence.

Earlier lint failures are retained in `01-controller-go-lint-iteration-1.txt`, `01-controller-go-lint-iteration-2.txt`, and `01-controller-go-lint-postfix-20261217.txt`. Complexity and capitalized error-string findings were corrected; the current scoped lint passes. Shared transport-source edits require fresh Task 02 local evidence before package completion.

Current-input refresh after Task 05 changed the shared lifecycle test input:

- The focused controller-loss regression and broad lifecycle race suite now pass; the latter also includes the owner-admission regression. Linux agentctl/mock-agent builds and changed-Go lint pass.
- The lint first found cyclomatic complexity in the shared idle-stop method; the owner check was extracted, the failed run was retained, and the rerun passed.
- The tagged live ExplicitResume check remains unrun because the required isolated credential and disposable-org marker are not configured. No provider request was made.

Current final refresh on 2026-12-18: focused controller-loss and broad lifecycle race tests pass; current Linux backend/helpers are rebuilt and changed-Go lint passes for 49 files. Sibling and uncertain-state local scenarios pass. Controller-loss provider assertions remain blocked before API access by the absent scoped credential and disposable-org marker.

```json
[
  {
    "id": "controller-loss",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b957fdf958bfa426c7e78cb6483f9d2b2377d0c50c9aa0b2f8a341edc17f1a5e",
    "observed": "The first controller-loss assertion reproduced the incident: the retained listener was absent and the reconnect path timed out waiting for health instead of repairing it.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-red-iteration-1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-red-iteration-1.txt": "e673689ead95db8590f4a1f228544c7d871d4434276a69741916874247e23696"
    },
    "verdict": "fail",
    "resolution": "Added retained-Resume controller probing and guarded managed startup; the focused local regression now passes."
  },
  {
    "id": "controller-loss",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "736d3180ffec7755744bff525e6f5888660ec39cf12807c402cdabd99ddcb2d7",
    "observed": "The exact controller-loss local test and controller-specific race suite pass, preserving the dirty-file hashes and journal bytes with one managed start and normal health verification. The required ExplicitResume provider readback remains blocked at the fresh scoped credential and disposable-org prerequisite; no provider request was made.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-current.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-local-current.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-build-current.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-go-lint-current.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-current.txt": "cbf90e2f12a50cbce879bf5f86779bbd1c0e290c50d27476ccacd9617e2f484e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-local-current.txt": "2cf88b3f490025bd9178af2ebb6443745c5b315bef101808598ba01ddf3a1175",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-build-current.txt": "17f271d1b54f2c007d53cf18f6d9fc50ec01df124fff01bd1d22b6be243bd559",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-go-lint-current.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "The local behavior passes. Live workspace, conversation, receipt, follow-up, and cleanup readback still require the isolated provider credential."
  },
  {
    "id": "siblings",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "736d3180ffec7755744bff525e6f5888660ec39cf12807c402cdabd99ddcb2d7",
    "observed": "The race-controlled local fixture confirms two sibling owners serialize on one Sprite, start one controller, verify the second session against the healthy listener, and retain separate journal owner markers.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-local-current.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-local-current.txt": "2cf88b3f490025bd9178af2ebb6443745c5b315bef101808598ba01ddf3a1175"
    },
    "verdict": "pass"
  },
  {
    "id": "uncertain",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "736d3180ffec7755744bff525e6f5888660ec39cf12807c402cdabd99ddcb2d7",
    "observed": "The local race fixture keeps occupied, running, unknown, unmanaged, missing-workspace, timeout, cancellation, custom-launch, and lost-start-acknowledgement states blocked without a second start; passive inventory does not select controller recovery.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-local-current.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-local-current.txt": "2cf88b3f490025bd9178af2ebb6443745c5b315bef101808598ba01ddf3a1175"
    },
    "verdict": "pass"
  },
  {
    "id": "controller-loss",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9870a7e27f3283ca86ea721aa20af9bab492313e5551dddb5f22e46d1c08df3e",
    "observed": "The focused controller-loss regression and current targeted race suite pass with retained file and journal assertions. Helper builds and scoped lifecycle lint pass. The wider suite still exposes Task 05's preserved idle-owner red case. The live ExplicitResume prerequisite gate stopped before any provider request.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-final.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-build-current.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-go-lint-current.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-race-after-policy.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-final.txt": "cc959c77f3c39def785048aeabe16699d8d0b33bc79eb6d22e109e85a50d9a29",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt": "477f322068c48cc75fdcf4da82530885bc0679ff3dc4154b5b48e08b3a307679",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-build-current.txt": "17f271d1b54f2c007d53cf18f6d9fc50ec01df124fff01bd1d22b6be243bd559",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-go-lint-current.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-race-after-policy.txt": "a2b15ac527223fdcef39316ce8733c3fa976a29012a8b019f56972d652ed6d29",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "The local criteria pass. Task 05's race regression must be rerun after its fix; live provider readback, file hashes, receipts, follow-up, and cleanup still require Task 02's isolated credential."
  },
  {
    "id": "siblings",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9870a7e27f3283ca86ea721aa20af9bab492313e5551dddb5f22e46d1c08df3e",
    "observed": "The current targeted race suite confirms concurrent sibling sessions share one healthy controller while retaining distinct journal owners.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt": "477f322068c48cc75fdcf4da82530885bc0679ff3dc4154b5b48e08b3a307679"
    },
    "verdict": "pass",
    "resolution": "Refreshed the prior sibling result against the current controller and profile test inputs."
  },
  {
    "id": "uncertain",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9870a7e27f3283ca86ea721aa20af9bab492313e5551dddb5f22e46d1c08df3e",
    "observed": "The current targeted race suite preserves fail-closed behavior for occupied, running, unknown, unmanaged, missing-workspace, timeout, cancellation, custom-launch, and lost-start-acknowledgement states.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt": "477f322068c48cc75fdcf4da82530885bc0679ff3dc4154b5b48e08b3a307679"
    },
    "verdict": "pass",
    "resolution": "Refreshed the prior uncertain-state result against the current controller and profile test inputs."
  },
  {
    "id": "controller-loss",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current-input controller-loss regression passed, including retained workspace hashes and journal bytes. The current lifecycle race suite passed controller loss, sibling ownership, uncertain-state guards and the repaired idle-owner case; both Linux helper builds and changed-Go lint passed. Live ExplicitResume readback of provider state, file hashes, delivery receipts, follow-up and cleanup remains blocked before any provider request because the isolated credential and disposable-org marker are absent.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-builds-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/go-lint-post-reconcile-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-post-reconcile.txt": "6098e467bb4182e12226fd8d71455bc567a9f0bf3b72c787312c806def32d372",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt": "11ce64358fceee27e9c052ea00f0006dbc03a450f0571c048cacbd4134506667",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-builds-post-reconcile.txt": "d60a4c031c874cbb4f5544ff497c0ee96711f5b0d1a30b676d42673ed4c067c9",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/go-lint-post-reconcile-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "All available local assertions pass. The scenario remains blocked until Task 02 supplies the fresh scoped credential and disposable organization for real ExplicitResume readback and cleanup."
  },
  {
    "id": "siblings",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current-input lifecycle race suite passed concurrent sibling recovery: two session owners share one repaired controller while preserving separate journal owners.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt": "11ce64358fceee27e9c052ea00f0006dbc03a450f0571c048cacbd4134506667"
    },
    "verdict": "pass",
    "resolution": "Refreshed the local sibling result after Task 05 changed the shared lifecycle scenario input."
  },
  {
    "id": "uncertain",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current-input lifecycle race suite passed the ambiguous, occupied, cancelled, timeout and missing-state controller guards without duplicate start or destructive fallback.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt": "11ce64358fceee27e9c052ea00f0006dbc03a450f0571c048cacbd4134506667"
    },
    "verdict": "pass",
    "resolution": "Refreshed the local uncertain-state result after Task 05 changed the shared lifecycle scenario input."
  },
  {
    "id": "controller-loss",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The exact local controller-loss test and current broad lifecycle race suite pass, including retained workspace and journal assertions, sibling serialization, and uncertain-probe guards. Linux helper builds and changed-Go lint pass. The live ExplicitResume prerequisite gate still stops before any provider request.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-helper-build-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-1.txt": "0b6951553b6e631e89b6d2324de729a258a3b8ddc7833469a16cb12c796ea990",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-resume-iteration-1.txt": "06f6518403f68c07198d1a5f6e0d8a3456a03730b7f000bd6a2c92050e0a1cb6",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-helper-build-resume-iteration-1.txt": "5fe4f61871dba4386bd62dc6437d6e5cf1868d67cbd9856888212d752be40f98",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-1.txt": "cdfb1b991d58a28c40fd8d1a55ba502053fdc6e0c29199ca7b17dc4c4c2163ca",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Local recovery checks pass. Live workspace/conversation readback, file hashes, receipts, follow-up, and cleanup require the isolated provider credential and disposable-organization marker."
  },
  {
    "id": "controller-loss",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current focused controller-loss regression, broad lifecycle race suite, Linux helper builds and changed-Go lint pass. The broad race run includes retained state, sibling serialization, uncertain probes and the owner-admission regression. Live ExplicitResume readback remains blocked before provider access because no fresh scoped credential or disposable-organization marker is available.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-6.txt": "f7571dd92b499ebf207e5b2148c5a445f5edc3cd442c1a6156b033f7375cb92c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt": "94262229af5fc7671120eabd94a8523b3217b22785adad74b1fb0b3e10609aab",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt": "b206f45a533b94367b6981cb34021323310925890daf79f07de96073546acc41",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Local controller behavior and supporting checks pass. Live workspace/conversation readback, file hashes, receipts, follow-up, and cleanup remain gated on the isolated provider credential and disposable-organization marker."
  },
  {
    "id": "siblings",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current lifecycle race suite passes sibling recovery with one controller start and separate retained journal owners.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt": "94262229af5fc7671120eabd94a8523b3217b22785adad74b1fb0b3e10609aab"
    },
    "verdict": "pass",
    "resolution": "Refreshed local sibling evidence against current controller inputs."
  },
  {
    "id": "uncertain",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current lifecycle race suite preserves fail-closed behavior across ambiguous probes, cancellation, timeout, occupied ports and missing retained state without duplicate start or destructive fallback.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt": "94262229af5fc7671120eabd94a8523b3217b22785adad74b1fb0b3e10609aab"
    },
    "verdict": "pass",
    "resolution": "Refreshed local uncertain-state evidence against current controller inputs."
  },
  {
    "id": "controller-loss",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The exact controller-loss regression, broad lifecycle race suite, and both Linux helper builds pass on current inputs. The local fixture preserves retained file hashes and journal bytes. Live ExplicitResume readback and cleanup remain blocked pending the fresh scoped credential and disposable-organization marker; no provider request was made.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-7.txt": "a3a2d6477faffe30aa53c44d80b0baa9b6d5529748f69fee92e3caae85df6938",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt": "e9009ba579ce2b3cdc8bf648116f3c06a60a6b30e3b34fdb45d9433ffe489883",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-7.txt": "c49640dcbd6e7cf0f9ac5247f8e8068c1fb85b18cb963c3b43554a05b08111e5",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Local recovery behavior passes. Resume real provider readback, file/receipt checks, distinct follow-up, and cleanup only after the isolated credential and disposable-organization prerequisites are available."
  },
  {
    "id": "siblings",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current race-detected lifecycle suite passes concurrent sibling recovery with one controller start and distinct retained journal owners.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt": "e9009ba579ce2b3cdc8bf648116f3c06a60a6b30e3b34fdb45d9433ffe489883"
    },
    "verdict": "pass",
    "resolution": "The current race-detected fixture verifies one managed controller start and distinct retained owner journals."
  },
  {
    "id": "uncertain",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The current race-detected lifecycle suite passes occupied, ambiguous, canceled, timeout, and missing-state guards without duplicate starts or destructive fallback.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-7.txt": "e9009ba579ce2b3cdc8bf648116f3c06a60a6b30e3b34fdb45d9433ffe489883"
    },
    "verdict": "pass",
    "resolution": "Fail-closed local behavior remains covered for ambiguous, occupied, canceled, timeout, and missing-state probes."
  },
  {
    "id": "controller-loss",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The exact controller-loss regression, race-detected lifecycle suite, Linux helper builds and changed-Go lint pass on current inputs. The fixture retains workspace file hashes and journal bytes. Live ExplicitResume readback, follow-up and cleanup remain gated on the isolated provider credential and disposable-organization marker.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-resume-iteration-8.txt": "263fa38382ded44bf06fdb2f874dfdd34cfe60b332a2a996cd80e383c318e6ad",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt": "7be3edf159673ee807f1248495d3d040275264662de6ea31f517097e9e3ce4fb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt": "b84e5964f74b75dfb5aa12319b9413efcad9b99a386a0ae27538e8910683c493",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82e7e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Keep the local controller repair. Resume provider readback, distinct follow-up, file and receipt comparison, and cleanup only after the isolated credential and disposable-organization marker are available."
  },
  {
    "id": "siblings",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The race-detected lifecycle suite passes concurrent sibling recovery with one controller start and distinct retained journal owners.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt": "7be3edf159673ee807f1248495d3d040275264662de6ea31f517097e9e3ce4fb"
    },
    "verdict": "pass",
    "resolution": "The current race-detected fixture verifies one managed controller start and distinct retained owner journals."
  },
  {
    "id": "uncertain",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "9e4d048afe5c09b8fced2b74a18354828a2f6b5f65ce97865bb8cd9385e350a9",
    "observed": "The race-detected lifecycle suite preserves fail-closed behavior across ambiguous probes, cancellation, timeout, occupied ports and missing state without duplicate starts or destructive fallback.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt": "7be3edf159673ee807f1248495d3d040275264662de6ea31f517097e9e3ce4fb"
    },
    "verdict": "pass",
    "resolution": "Fail-closed local behavior remains covered for ambiguous, occupied, canceled, timeout, and missing-state probes."
  },
  {
    "id": "controller-loss",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6df5194d1b0beaa226afd72df60b9b6663a5c977d9c21c4e20bb0ed43f746222",
    "observed": "The exact local controller-loss regression and current lifecycle race suite pass, including retained files/journal, sibling ownership and uncertain-state guards. The revised tagged ExplicitResume source compiles and now injects owner-checked remote agentctl loss plus host SIGKILL, compares native identity and dirty-file hashes, and asserts one distinct follow-up with two prompts/submissions. The exact live run stopped at the missing scoped-token prerequisite before provider access, so those provider assertions remain unexecuted.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-after-harness-iteration-9.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-after-harness-iteration-9.txt": "df7e036c7e37aa378c4925573fd1bef6e4658d1b3524eb5ec8345401a187ef9a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt": "2b7cfa8b1af46d7e00161d8d652a9704e4b829a2cb177eb4858bd35b6aa00424",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md": "b090ef5b9dc9d683d84c8a883ec7ed1e778604ca45b2e6c19c10cb20bbe1c435"
    },
    "verdict": "blocked",
    "resolution": "Local recovery and the harness gate pass. Execute the exact revised ExplicitResume provider scenario after the fresh scoped fm2_ credential and disposable-org marker are securely configured."
  },
  {
    "id": "siblings",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6df5194d1b0beaa226afd72df60b9b6663a5c977d9c21c4e20bb0ed43f746222",
    "observed": "The refreshed race-detected lifecycle suite passes concurrent sibling recovery with one managed controller start and distinct retained journal owners.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78"
    },
    "verdict": "pass",
    "resolution": "Current-input race coverage confirms single-start serialization and separate owner journals."
  },
  {
    "id": "uncertain",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6df5194d1b0beaa226afd72df60b9b6663a5c977d9c21c4e20bb0ed43f746222",
    "observed": "The refreshed race-detected lifecycle suite preserves fail-closed behavior for ambiguous, occupied, canceled, timeout, and missing-state probes without duplicate starts or destructive fallback.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78"
    },
    "verdict": "pass",
    "resolution": "Current-input race coverage confirms the uncertain-state recovery guards."
  },
  {
    "id": "controller-loss",
    "attempt": 10,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6df5194d1b0beaa226afd72df60b9b6663a5c977d9c21c4e20bb0ed43f746222",
    "observed": "The current lifecycle race suite, all three backend/helper builds, and scoped changed-Go lint pass. The tagged ExplicitResume source contains owner-checked remote agentctl SIGKILL, host SIGKILL, explicit Resume, native-ID/file-hash comparisons, and one distinct follow-up. The exact provider command exits at the missing scoped-token prerequisite before creating a Sprite, so the provider assertions and cleanup remain unexecuted.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt": "6f60250b4d0721b3da758f7dbd2f1fc5f5f4e776501caf2f6819c7ea9724087c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt": "acb30cae882108e3d854d720ff7f15459dce07137b63003680d10576b4236410",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt": "90091d8901a2a2af3aa736d7e5bd2fd03f01f1ca352d2b5e58016f46b2491b02"
    },
    "verdict": "blocked",
    "resolution": "After secure isolated provider setup, run the exact tagged ExplicitResume command and verify retained state, provider identity, prompt/receipt counts and owner-checked cleanup."
  },
  {
    "id": "controller-loss",
    "attempt": 11,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "02f49769a1968a97045b7dcea913820461352232a54fbe2a2d0fdf2999e6bbee",
    "observed": "Focused controller-loss and shared lifecycle race tests pass, and the current Linux backend/helpers were rebuilt. The exact tagged ExplicitResume command stops before provider access because the required scoped credential and disposable-org marker are absent. Provider identity, retained-file readback, prompt counts, follow-up and cleanup remain unverified.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-focused-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-linux-binaries-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-binary-inventory-final-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-go-lint-changed-current-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-focused-current-final-iteration-1.txt": "d82a4ba346d0d59569409e36e9673c554ce363ac338d574603f8cab17659ff36",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-linux-binaries-final-iteration-1.txt": "deb2f888d1ad310ea509dee5fb5e4c42811ca201f538e34d107b648669b0ae7a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-binary-inventory-final-iteration-2.txt": "cdf2015d82abbb6b800547049baff700e048e406c03dfc9f80087f77d450320d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt": "4fc7783d5921897a21d6a59f5c9f3406f2bececed268c116da017eefd9da5f5c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-go-lint-changed-current-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md": "7f6e7c9b1912cf77ee387f02e5da7dc7cfc201d3d1ea7128ee03946fc0feefd9"
    },
    "verdict": "blocked",
    "resolution": "Keep the controller-loss scenario blocked until the same isolated provider run proves retained state, native identity, one distinct follow-up and owner-checked cleanup."
  },
  {
    "id": "siblings",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "02f49769a1968a97045b7dcea913820461352232a54fbe2a2d0fdf2999e6bbee",
    "observed": "The current race-detected lifecycle suite passes the absent-listener sibling serialization and healthy-listener cases, including independent owner/journal assertions and no duplicate managed start.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-go-lint-changed-current-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-go-lint-changed-current-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "The local race fixture passes; the live finish dependency remains Task 02."
  },
  {
    "id": "uncertain",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "02f49769a1968a97045b7dcea913820461352232a54fbe2a2d0fdf2999e6bbee",
    "observed": "The current race-detected lifecycle suite passes ambiguous probe, timeout, competing port, live process, missing journal, cancellation and passive inventory guards without starting, deleting, resetting or replaying retained work.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-focused-current-final-iteration-1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-loss-focused-current-final-iteration-1.txt": "d82a4ba346d0d59569409e36e9673c554ce363ac338d574603f8cab17659ff36"
    },
    "verdict": "pass",
    "resolution": "All local uncertain-state guards pass; live provider readback remains separately blocked by Task 02."
  },
  {
    "id": "controller-loss",
    "attempt": 12,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "2216b620b78ce61400a9bf0e88eca5f63342713ab3e342b9887ead8b0f06ea30",
    "observed": "The scoped config regression passes and the sprites_e2e package compiles. The independent Sprite 2 command stops at the mandatory missing primary credential before provider access. The controller-loss live assertions remain unrun.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt"
    ],
    "verdict": "blocked",
    "resolution": "Repeat the explicit controller-loss scenario with the dedicated disposable-org credential after provider access is securely configured.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt": "4aa2e46718f47be7cbda4032f88585e5d7528cdc71271a77be0664896626944e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt": "4fc7783d5921897a21d6a59f5c9f3406f2bececed268c116da017eefd9da5f5c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd"
    }
  },
  {
    "id": "siblings",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "2216b620b78ce61400a9bf0e88eca5f63342713ab3e342b9887ead8b0f06ea30",
    "observed": "The current local config regression passes, proving basic Sprite scenarios do not require the unrelated Sprite 1/list-only fixtures. Existing race-detected sibling owner serialization and healthy listener assertions remain green.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt"
    ],
    "verdict": "pass",
    "resolution": "Only tagged fixture selection changed; the existing local sibling race evidence remains applicable.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd"
    }
  },
  {
    "id": "uncertain",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "2216b620b78ce61400a9bf0e88eca5f63342713ab3e342b9887ead8b0f06ea30",
    "observed": "The scenario-scoped config regression and current tagged compile pass. Existing race-detected ambiguous probe, timeout, competing port, live process, missing journal, cancellation and passive inventory guards remain unchanged and passing.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt"
    ],
    "verdict": "pass",
    "resolution": "Only tagged fixture selection changed; local uncertain-state behavior is unchanged.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd"
    }
  },
  {
    "id": "controller-loss",
    "attempt": 13,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "e97a2f35de9a38307318fa71f11727a646b28c6bbac5a5215ac5fe97d018fd4a",
    "observed": "Managed Sprite 2 resumed the saved native conversation after both controllers stopped. Dirty file hashes, one original dispatch and the follow-up response passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-77395.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-781932.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-1104813.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-1133592.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-1378631.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1406839.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-77395.txt": "ed0ae018ddb7dd5e3ce1c9403fbc5d1777f23d90844c25e8f2800a967ef55d0d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-781932.txt": "62a69ffab77984dc7c2fbefae98a1341d4154f42eb3686b8eefa6ce11f8f0f4e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-1104813.txt": "74b33362d7355f9f873ab13ea414f2f9f4fadb04abf4f220181f0d0e46d20546",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-1133592.txt": "de83345e076f3b8d4de1edfd5ff91e804a2c9cc82718262fdf113a0717711e3f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-Sprite2Resume-1378631.txt": "66f11fcb33aed347bbf077948be65ab645062b755aba1d6aebf4ecc8e5ed29c1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1406839.txt": "a3368c93e677ee250d6def1b878b73b55333ac3d25cdb7f66cb80de124a0262a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt": "659a0e36754c75d8dd77b6f22f90f0d987d1e37af8dd3b2427259141191ebd1a"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "siblings",
    "attempt": 10,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "e97a2f35de9a38307318fa71f11727a646b28c6bbac5a5215ac5fe97d018fd4a",
    "observed": "The race suite verified one start on shared listener loss, healthy reuse and separate sibling journals.",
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
    "id": "uncertain",
    "attempt": 10,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "e97a2f35de9a38307318fa71f11727a646b28c6bbac5a5215ac5fe97d018fd4a",
    "observed": "The race suite refused uncertain probes, custom launches and guarded requests with a pending delivery or mismatched identity.",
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
    "id": "controller-loss",
    "attempt": 14,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "a4e7ed58c9cdfa3e0bdb6a88c5ee484e71965b62ae2bfa8df4269f47d2f1b77c",
    "observed": "Managed Sprite 2 resumed the saved native conversation after both controllers stopped. Dirty file hashes, one original dispatch and the follow-up response passed.",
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
    "id": "siblings",
    "attempt": 11,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "a4e7ed58c9cdfa3e0bdb6a88c5ee484e71965b62ae2bfa8df4269f47d2f1b77c",
    "observed": "The race suite verified one start on shared listener loss, healthy reuse and separate sibling journals.",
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
    "id": "uncertain",
    "attempt": 11,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "a4e7ed58c9cdfa3e0bdb6a88c5ee484e71965b62ae2bfa8df4269f47d2f1b77c",
    "observed": "The race suite refused uncertain probes, custom launches and guarded requests with a pending delivery or mismatched identity.",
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
    "id": "controller-loss",
    "attempt": 15,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "228b8f8f568539a20bedad9b5c0f596f240bb949abd19aee198c26e0d7ab9af1",
    "observed": "Managed Resume recovered the same native session after host and guest controller loss, preserved both file hashes and dispatched the new follow-up once.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  },
  {
    "id": "siblings",
    "attempt": 12,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "228b8f8f568539a20bedad9b5c0f596f240bb949abd19aee198c26e0d7ab9af1",
    "observed": "The race suite verified shared listener restart, healthy reuse and sibling preservation.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  },
  {
    "id": "uncertain",
    "attempt": 12,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "228b8f8f568539a20bedad9b5c0f596f240bb949abd19aee198c26e0d7ab9af1",
    "observed": "Local tests guarded uncertain probes and custom controllers. Live tests passed both restart signals, missing worker and explicit stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  }
]
```

Current-session refresh: the exact controller-loss regression passes, the broad lifecycle race suite now passes with the owner-admission regression, both Linux helpers build, and changed-Go lint passes across all modified backend packages. The tagged live `ExplicitResume` check remains blocked before any provider request by the missing fresh scoped credential and disposable-organization marker.

Current-session verification refresh: the focused controller-loss test, broad lifecycle race suite, Linux helper builds, and changed-Go lint all pass. The tagged live ExplicitResume readback is still blocked before provider access by the missing fresh scoped credential and disposable-organization marker.

Current-input refresh on 2026-12-18: the exact controller-loss regression and race-detected lifecycle suite passed; both Linux helper builds succeeded and changed-Go lint reported 0 issues. The live ExplicitResume readback, distinct follow-up, file/receipt comparison, and cleanup remain blocked by the required isolated credential and disposable-organization marker. See iteration 8 in the evidence directory.

Current-input refresh on 2026-12-18: the focused controller-loss regression and full lifecycle race suite pass. The live harness changes compile, but its provider controller-loss, retained-file, native-session, and distinct follow-up checks remain blocked at the isolated credential gate.

Current-input refresh on 2026-12-18: the lifecycle race suite, current backend/helper builds, and scoped changed-Go lint pass. ExplicitResume still stops before provider access at the missing fresh scoped token; see Task 02 audit iteration 4 for the complete live-coverage matrix.

Live verification on 2026-12-19. Managed Sprite 2 resumed the saved native conversation after both controllers stopped. Dirty file hashes, one original dispatch and the follow-up response passed. The separate retained Sprite 1 fixture is still required by 02-transport.

The final refactor passed the focused race suite, tagged lint, the Linux backend build and both live Sprite 2 scenarios on 2026-12-19.

The integrated controller and private transport passed the live restart and recovery cases on 2026-12-19.
