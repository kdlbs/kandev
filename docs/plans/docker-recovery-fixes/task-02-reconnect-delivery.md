---
id: 02-reconnect-delivery
specification_version: 1
title: Reconnect Remote Docker delivery after transport loss
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-001
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-001.1
  - AC-PLATFORM-REMOTE-CONTINUITY-001.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Reconnect Remote Docker delivery after transport loss

## Summary

Fix [issue #6272](https://github.com/kdlbs/kandev/issues/6272).

## Evidence and root cause

Only SSHExecutor implements ReconnectDeliveryInstance. StreamManager.deliveryBudget grants its transport recovery window only to RuntimeSSH. Remote Docker watchdog loss leaves the target retained but no session transport, so live delivery cannot rebuild the tunnel although restart recovery can.

Read-only source trace confirms the reported branch conditions. The issue's
patched runs are reporter evidence, not locally executed results. Begin implementation
by extending the existing named test fixtures below and observing the expected failure.

## In scope

Extract authenticated connect-and-verify from restart recovery, preserving existing cleanup on every failure. Implement deliveryInstanceReconnector on RemoteDockerExecutor with staged commit/abort. Revalidate target, cancellation and competing connection at commit under existing manager ownership. Close aborted clients/tunnels, leave published connections intact, and start watchdog only after commit. Include Remote Docker in the existing SSH delivery budget. Do not broaden saved-SSH recovery paths without a failing case proving it necessary.

Mode A2 inference tunnel retries use the newly published client after a Remote Docker transport replacement. If transport drops after restart adoption but before the updates socket attaches, reconnect the active submission through the same reconciler.

## Out of scope

New retry policy, Kubernetes behavior, ACP version rollout, UI layout or copy,
and recovery after provider deletion. Publication is deferred to the assigned PR step.

## Acceptance

- The success journey preserves the original workspace or execution as applicable.
- Cancellation, stale ownership and explicit cleanup pass their negative controls.
- Existing restart recovery and journal validation retain their semantics.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/llm_proxy_broker.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/llm_proxy_docker_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_delivery_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_ssh_delivery_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_delivery_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_delivery_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/ssh_delivery_reattach_test.go",
    "apps/web/e2e/tests/remote-docker/remote-docker-live-recovery.spec.ts",
    "apps/web/e2e/fixtures/remote-docker-test-base.ts",
    "apps/web/e2e/fixtures/docker-test-base.ts",
    "apps/web/e2e/helpers/http-git-server.ts",
    "apps/web/e2e/helpers/remote-docker.ts"
  ],
  "scenarios": [
    {
      "id": "02-reconnect-delivery-reconnect",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-001.1",
        "AC-PLATFORM-REMOTE-CONTINUITY-001.2"
      ],
      "owner": "02-reconnect-delivery",
      "setup": "Recorded live container and execution with a lost transport",
      "action": "Reconnect, commit, then invoke late abort",
      "expected": "Same authenticated execution is published; no create/start/prompt calls and committed client stays usable",
      "check": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestRemoteDocker|TestSSHDelivery|TestDeliveryReconciliation)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "02-reconnect-delivery-ownership",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-001.1",
        "AC-PLATFORM-REMOTE-CONTINUITY-001.2"
      ],
      "owner": "02-reconnect-delivery",
      "setup": "Staged connection with cancellation, Stop, identity mismatch or competing connection before commit",
      "action": "Attempt publication",
      "expected": "No stale publication or revival; staged resources close and winner remains usable",
      "check": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestRemoteDocker|TestSSHDelivery|TestDeliveryReconciliation)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "02-reconnect-delivery-journey",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-001.1",
        "AC-PLATFORM-REMOTE-CONTINUITY-001.2"
      ],
      "owner": "02-reconnect-delivery",
      "setup": "Mock 45-second turn with recorded dispatch count and retained output",
      "action": "Cut SSH tunnel, restore it, repeat disconnect during catch-up; reload history",
      "expected": "One dispatch and one ordered answer from original container, with no controller restart; unreachable owner remains unresolved",
      "check": "Run isolated mock-agent journey described in Verification; retain container ID, file hash, dispatch count and persisted transcript readback.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestRemoteDocker|TestSSHDelivery|TestDeliveryReconciliation)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^(TestDockerReplacementRevokesProxyBinding|TestRemoteDockerProxyRedialsPublishedClient|TestRemoteDockerRecoveredStreamDialLossReconcilesPendingTurn)' -count=1)
# On an ARM64 Docker daemon, build the matching helper first.
make -C apps/backend build-agentctl-linux-arm64
# Set TMPDIR to a short directory shared with the Docker VM on macOS.
KANDEV_E2E_CONTAINERS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project containers tests/remote-docker/remote-docker-live-recovery.spec.ts
python3 scripts/plan.py handoff docs/plans/docker-recovery-fixes --phase implement --base "$(git merge-base HEAD origin/main)" --check-format --summary
```

Extend the existing recovery fixtures before implementation. For #6271 reuse
TestDockerRecoverableFailureRetainsEstablishedContainer and
TestRemoteDockerRecoverableFailurePreservesRuntime plus remote_continuity_docker_test.go.
For #6272 add TestRemoteDockerReconnectsDeliveryAfterTransportLoss in the new
executor_remote_docker_delivery_recovery_test.go and extend delivery budget tests.
Keep tests out of already oversized files. Verify missing/foreign resources and
unconfirmed stop, not merely a successful predicate result.

Run the journey on an isolated test instance using the repository's dev-isolated
procedure, a disposable Docker daemon and, for Remote Docker, a disposable SSH host.
Use mock-agent credentials and capture independent persisted transcript/file readback.
For delivery test normal disconnect, 60-second outage, controller restart, and
restart plus disconnect. Test supported v1 and negotiated v2 without enabling a
new production capability. Missing infrastructure blocks implementation completion;
no external evidence is claimed here. The highest-risk failure is data loss or
publication after Stop. Exercise Stop between connection staging and publication.
No rendered layout changes: desktop and phone consume the unchanged transcript API.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_delivery_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_ssh_delivery_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_delivery_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_delivery_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation_test.go`

## Dependencies

None. Execute sequentially with the other order to avoid shared lifecycle conflicts.

## Risks

Container-not-found must not be confused with journal-path-not-found. A stale
transport must not replace a successor. Do not weaken existing ownership checks.

## Parallelism

sequential

## Inputs

- [Requirements](../../specs/platform/requirements/remote-executor-continuity.md)
- [System design](../../specs/platform/system-design/remote-executor-continuity.md)
- Current lifecycle source and recovery fixtures listed above.

## Results

Production corrections and focused regression coverage are implemented. The baseline
regressions failed before production changes; focused lifecycle and Docker path
checks now pass, including the expanded lifecycle selection with -race.

The live matrix passed Remote Docker account fallback and four interruption cases:
disconnect, a fixed 60-second outage, backend restart, and restart plus disconnect.
Each recovery kept its execution/container and rendered one answer after reload.
The current runtime capability rollout was preserved; no Remote Docker v2
capability was enabled for this work.

Historical Local Docker runs retained the container but stalled during successor
launch. The first failures and the goroutine dump remain in the receipts below.
After fixing session guard ownership and journal reopening, both Docker account
fallback journeys passed end to end. The earlier Remote Docker runs did not
independently prove SSH loss or that disconnect followed restart. The corrected
journey checks both before accepting the answer.

The first post-review restart-and-disconnect run exposed transport loss after
authenticated adoption but before the updates socket attached. The focused
lifecycle regression reproduces that boundary without waiting for SSH probes.

The log paths below identify private local captures. On another machine, rerun
the Verification commands and record new attempts for evidence you cannot open.

```json
[
  {
    "id": "02-reconnect-delivery-reconnect",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "d56c23df63e340da0692f9d29cc55e96904965450427bb515db223565e2fbc39",
    "observed": "Lifecycle regression suite passed with -race, including authenticated staged adoption, no creation calls and late abort preserving the committed client.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-fixes-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-fixes-race.log": "52aa5ea75606bc1e6f07948cadb1a95739ee394e4842daecbedfbc1f10754f04"
    },
    "verdict": "pass"
  },
  {
    "id": "02-reconnect-delivery-ownership",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "d56c23df63e340da0692f9d29cc55e96904965450427bb515db223565e2fbc39",
    "observed": "Lifecycle regression suite passed with -race, including cancellation, stop before commit and competing connection protection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-fixes-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-fixes-race.log": "52aa5ea75606bc1e6f07948cadb1a95739ee394e4842daecbedfbc1f10754f04"
    },
    "verdict": "pass"
  },
  {
    "id": "02-reconnect-delivery-reconnect",
    "attempt": 2,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "e660fa28b8f43ac41beaf4a172154e1ba097c143f15ac0ba45c84eac89331276",
    "observed": "Authenticated staged reconnect and shared transport budget regression checks pass with -race. Production inputs are unchanged since the final focused race run.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log": "337d281b6d48db5a3d344c85a5d7cb2284e695208f0b17960c84a2422b42b95f"
    },
    "verdict": "pass",
    "resolution": "Refreshed final package evidence; production inputs and focused race coverage are unchanged. Independent live recovery checks were repeated against the final test file."
  },
  {
    "id": "02-reconnect-delivery-ownership",
    "attempt": 2,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "e660fa28b8f43ac41beaf4a172154e1ba097c143f15ac0ba45c84eac89331276",
    "observed": "Cancellation, stop-before-commit, competing connection and late-abort checks pass with -race. Production inputs are unchanged since the final focused race run.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log": "337d281b6d48db5a3d344c85a5d7cb2284e695208f0b17960c84a2422b42b95f"
    },
    "verdict": "pass",
    "resolution": "Refreshed final package evidence; production inputs and focused race coverage are unchanged. Independent live recovery checks were repeated against the final test file."
  },
  {
    "id": "02-reconnect-delivery-journey",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "e660fa28b8f43ac41beaf4a172154e1ba097c143f15ac0ba45c84eac89331276",
    "observed": "Final live matrix passed disconnect, 60-second outage, backend restart, and restart plus disconnect. Each retained its execution/container and displayed one recovered answer after reload. Current runtime capabilities were unchanged.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.epVKL9Gp.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.epVKL9Gp.log": "cdde2c6993f52b591bc507ade3616629cfc58e24798489433210eb5bca621120"
    },
    "verdict": "pass"
  },
  {
    "id": "02-reconnect-delivery-reconnect",
    "attempt": 3,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "a0b696eb60a965b0b2b54dccc1cf08ff8f354567aaa7d8988ea3ce4592fa4701",
    "observed": "Authenticated staged reconnect and delivery transport budget pass the focused race selection on final production inputs.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "02-reconnect-delivery-ownership",
    "attempt": 3,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "a0b696eb60a965b0b2b54dccc1cf08ff8f354567aaa7d8988ea3ce4592fa4701",
    "observed": "Stop, cancellation, competing connection and late abort controls pass race checks. Reconnect does not create containers or resend the prompt.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "02-reconnect-delivery-journey",
    "attempt": 2,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "a0b696eb60a965b0b2b54dccc1cf08ff8f354567aaa7d8988ea3ce4592fa4701",
    "observed": "Final six-case managed matrix passed disconnect, sustained outage, backend restart, and restart plus disconnect. Each retained its execution/container and displayed one recovered answer after reload.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log": "edfac945f6261deaf53f40da11275e94f87de0819de4bff46e529f036824e496"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "02-reconnect-delivery-reconnect",
    "attempt": 4,
    "revision": "be01b8d1bfb90eaf66b4225341ef96c9cd9de95c (dirty inputs)",
    "digest": "d089cb834a66a8920e152e94852a63970886def1c05a050d441a48dbe54b5c78",
    "observed": "Authenticated staged reconnect and delivery transport budget pass the focused race selection on final production inputs.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "02-reconnect-delivery-ownership",
    "attempt": 4,
    "revision": "be01b8d1bfb90eaf66b4225341ef96c9cd9de95c (dirty inputs)",
    "digest": "d089cb834a66a8920e152e94852a63970886def1c05a050d441a48dbe54b5c78",
    "observed": "Stop, cancellation, competing connection and late abort controls pass race checks. Reconnect does not create containers or resend the prompt.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "02-reconnect-delivery-journey",
    "attempt": 3,
    "revision": "be01b8d1bfb90eaf66b4225341ef96c9cd9de95c (dirty inputs)",
    "digest": "d089cb834a66a8920e152e94852a63970886def1c05a050d441a48dbe54b5c78",
    "observed": "Final six-case managed matrix passed disconnect, sustained outage, backend restart, and restart plus disconnect. Each retained its execution/container and displayed one recovered answer after reload.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log": "edfac945f6261deaf53f40da11275e94f87de0819de4bff46e529f036824e496"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "02-reconnect-delivery-reconnect",
    "attempt": 5,
    "revision": "7fba9e8ad294dd730ad882f11326b8e080de03a7 (review fixes)",
    "digest": "191cff2f695e0dc73405b131ae18c64dc8642c8f3df469a0d295d9f2bed22015",
    "observed": "Authenticated staged reconnect and delivery transport budget pass the focused race selection on final production inputs.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the managed credential review fixes. The prior container journeys used the mock agent without managed proxy bindings. The focused race check verifies the new authenticated proxy behavior and adjacent recovery paths."
  },
  {
    "id": "02-reconnect-delivery-ownership",
    "attempt": 5,
    "revision": "7fba9e8ad294dd730ad882f11326b8e080de03a7 (review fixes)",
    "digest": "191cff2f695e0dc73405b131ae18c64dc8642c8f3df469a0d295d9f2bed22015",
    "observed": "Stop, cancellation, competing connection and late abort controls pass race checks. Reconnect does not create containers or resend the prompt.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the managed credential review fixes. The prior container journeys used the mock agent without managed proxy bindings. The focused race check verifies the new authenticated proxy behavior and adjacent recovery paths."
  },
  {
    "id": "02-reconnect-delivery-journey",
    "attempt": 4,
    "revision": "7fba9e8ad294dd730ad882f11326b8e080de03a7 (review fixes)",
    "digest": "191cff2f695e0dc73405b131ae18c64dc8642c8f3df469a0d295d9f2bed22015",
    "observed": "Final six-case managed matrix passed disconnect, sustained outage, backend restart, and restart plus disconnect. Each retained its execution/container and displayed one recovered answer after reload.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log": "edfac945f6261deaf53f40da11275e94f87de0819de4bff46e529f036824e496",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the managed credential review fixes. The prior container journeys used the mock agent without managed proxy bindings. The focused race check verifies the new authenticated proxy behavior and adjacent recovery paths."
  },
  {
    "id": "02-reconnect-delivery-reconnect",
    "attempt": 6,
    "revision": "641a112717bee5e3a2a391a47009c8f281497237 (live test review corrections)",
    "digest": "dfd8f16389f6bdac36540283ca8fa730c29f4fd29f02d279a139ed7fbd5fb87a",
    "observed": "Authenticated staged reconnect and delivery transport budget pass the focused race selection on final production inputs.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log": "d4840b4130659b1e6f8a1193dff36683c8617e29d4f67e7c0de8cc96b9f0c54b",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-green.log": "d4d6fd9a12b73797383de0202e016d0fc8f8f739bbe233e07bebb4e8d9055eef"
    },
    "verdict": "pass",
    "resolution": "Refreshed after review. The live test now requires observed transport loss and asserts restart adoption before interrupting the replacement transport."
  },
  {
    "id": "02-reconnect-delivery-ownership",
    "attempt": 6,
    "revision": "641a112717bee5e3a2a391a47009c8f281497237 (live test review corrections)",
    "digest": "dfd8f16389f6bdac36540283ca8fa730c29f4fd29f02d279a139ed7fbd5fb87a",
    "observed": "Stop, cancellation, competing connection and late abort controls pass race checks. Reconnect does not create containers or resend the prompt.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-remote-race.log": "7d44144a317f5b40f36051063d76f102754dea60ecbf7accea3e7225b602f56f",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log": "d4840b4130659b1e6f8a1193dff36683c8617e29d4f67e7c0de8cc96b9f0c54b",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-green.log": "d4d6fd9a12b73797383de0202e016d0fc8f8f739bbe233e07bebb4e8d9055eef"
    },
    "verdict": "pass",
    "resolution": "Refreshed after review. The live test now requires observed transport loss and asserts restart adoption before interrupting the replacement transport."
  },
  {
    "id": "02-reconnect-delivery-journey",
    "attempt": 5,
    "revision": "641a112717bee5e3a2a391a47009c8f281497237 (live test review corrections)",
    "digest": "c22a4f9319787eb5925320dc09e1e3e0b60637a8b04b50c4ed52703fd120965d",
    "observed": "After restart adoption, SSH loss before the updates socket attached left the accepted turn waiting on a retired endpoint.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.3AL7SxIl.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-runtime-milestones.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-red.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.3AL7SxIl.log": "fe0eff935d0f6b4e71152353eb5045e79bec73e8b4ebb70adbfe2fd44ad34f82",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-runtime-milestones.log": "f00a7b850c4f183df200148c8b22905052f60f3b7df7a94e5d2c1e2469f3e7d4",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-red.log": "ddff04f0c9353e7589cedc2c20bb97cbb7695ce4b029026993acda6064bffbf0"
    },
    "verdict": "fail",
    "resolution": "Confirmed transport loss sequence and reproduced the missing stream-dial retry in a focused lifecycle regression."
  },
  {
    "id": "02-reconnect-delivery-journey",
    "attempt": 6,
    "revision": "641a112717bee5e3a2a391a47009c8f281497237 (live test review corrections)",
    "digest": "dfd8f16389f6bdac36540283ca8fa730c29f4fd29f02d279a139ed7fbd5fb87a",
    "observed": "The managed matrix passed confirmed SSH disconnect, sustained SSH outage, backend restart, and authenticated restart adoption followed by confirmed SSH disconnect. Each journey retained its execution and container and rendered one answer after reload.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.3AL7SxIl.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.31yp79DY.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.3AL7SxIl.log": "fe0eff935d0f6b4e71152353eb5045e79bec73e8b4ebb70adbfe2fd44ad34f82",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.31yp79DY.log": "d7b06af0fd9945ac5367baf0a8e66a020f39cff04994a49be38841db4b4866dd",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-restart-dial-green.log": "d4d6fd9a12b73797383de0202e016d0fc8f8f739bbe233e07bebb4e8d9055eef"
    },
    "verdict": "pass",
    "resolution": "Routed failed stream reattachment for a pending Remote Docker turn into the owned delivery reconciler. Both restart journeys passed on the corrected backend. Reused the successful live disconnect and outage results because those cases never enter restart reattachment."
  }
]
```

## Resume

```json
{
  "progress": "Implementation and final focused race/live verification passed.",
  "files": "Scenario inputs and current task diff.",
  "evidence": "Final versioned Results above; six-case container matrix and focused race logs.",
  "remaining": "Refresh hosted PR review and CI for the verified corrections.",
  "next": "Use the PR review and CI results for the current candidate."
}
```
