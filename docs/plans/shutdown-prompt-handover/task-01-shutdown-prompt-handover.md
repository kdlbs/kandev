---
id: "01-shutdown-prompt-handover"
specification_version: 1
title: "Drain admitted prompts before graceful detach"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
acceptance_criteria:
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.3
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4
requirements:
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-002
system_design:
  - ../../specs/platform/system-design/durable-agent-delivery.md
---

# Task 01: Drain admitted prompts before graceful detach

## Summary

In session.go, sendPrompt releases the initial client lease before turnChangeAdmitted captures Git state. StopAgentWithReason can detach the client during that checkpoint. The later triggerPrompt then finds no client and no answer can be replayed. The Remote Docker seed closes its Git server before worker use, masking this interleaving.

## In scope

Platform owns delivery to agentctl. In types.go and session.go protect a per-execution closing flag and active completion channel with one short mutex. Register inside promptMu after previous completion, before capture waits and admission callbacks. Refuse late registration as unsent. Signal once at markPromptDispatched and defer the same release for errors and cancellation. Never take promptMu from shutdown because it can span the whole turn.

In manager_interaction.go reuse the exact backend-shutdown detach predicates for recoverable remote and survival-enabled non-passthrough standalone. Close registration and snapshot the channel atomically before remoteInstanceLifecycleMu. Wait without locks using the shorter of five seconds and caller budget. Preserve caller cancellation and existing lock and ownership checks. Distinguish handover in stop_wait_diagnostic.go. Warn with execution identity only on expiry and follow normal stop context semantics. Preserve uncertainty and never retry dispatch. Scope state to that execution so replacement cannot inherit a closed gate. If detach aborts while still owned, release the closing fence safely after the last waiter exits.

Move HTTP Git fixture ownership around seed and worker use with finally cleanup even on seed failure. Assert a real checkout before the second send. Keep the restart trigger at RUNNING.

## Out of scope

No new storage, automatic retry, hard-kill guarantee, queue policy, pause/resume changes or steer changes. No rendered UI change. The drain starts at lifecycle registration. Earlier handler work has no registered handover.

## Acceptance

- An admitted prompt reaches the surviving peer before detach without waiting for turn completion.
- Failure, cancellation, timeout, competing registration and explicit Stop have bounded, distinct outcomes.
- Both restart cases exercise a checkout and recover one answer without another send.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/prompt_handover.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
    "apps/web/e2e/fixtures/ssh-image.ts",
    "apps/web/e2e/helpers/remote-docker.ts",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/helpers/session.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/stop_wait_diagnostic.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_prompt_handover_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_stop_detach_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/initial_delivery_persistence_test.go",
    "apps/web/e2e/fixtures/remote-docker-test-base.ts",
    "apps/web/e2e/helpers/http-git-server.ts",
    "apps/web/e2e/tests/remote-docker/remote-docker-live-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "shutdown-prompt-handover-boundary",
      "owner": "01-shutdown-prompt-handover",
      "ac": [
        "AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.3",
        "AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4"
      ],
      "setup": "Reuse initialDeliveryPersistenceFixture and newDetachTestManager for remote and surviving standalone. Block beforePromptDispatchHook with channels.",
      "action": "Start shutdown and observe the wait phase, race a late registration, release dispatch and hold the reply. Repeat with dispatch failure, caller cancellation, timeout and replacement.",
      "expected": "TestPromptHandoverBeforeDetach proves the client survives until acceptance and detach completes before reply. Late work is refused, failures release waiters, expiry warns without retry and stale stop cannot remove a successor.",
      "check": "Run the focused Go command. Assert causal ordering via channels with bounded test deadlines, no sleeps. Include shorter caller budget, idle, explicit Stop, passthrough and survival-disabled controls.",
      "cadence": "early",
      "risk": "high",
      "surfaces": []
    },
    {
      "id": "shutdown-prompt-handover-docker",
      "owner": "01-shutdown-prompt-handover",
      "ac": [
        "AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.3",
        "AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4"
      ],
      "setup": "Start Remote Docker over SSH with HTTP Git available through teardown. Complete turn one and verify git rev-parse HEAD in /workspace.",
      "action": "Send the second message through chat. Restart immediately on RUNNING with and without disconnect using the existing two cases.",
      "expected": "After reconnect the original session and container yield exactly one answer and no duplicated submission.",
      "check": "Run both restart cases below. Retain the checkout assertion, original and recovered IDs, API transcript count and visible reply after reload. This checks delivery through existing chat without changing presentation.",
      "cadence": "focused",
      "risk": "standard",
      "surfaces": []
    }
  ]
}
```

## Verification

RUNNING can precede registration. A restart in that interval remains a risk. If observed, retain the failure, trace the earlier admission owner and revisit scope before closure. Never delay restart to hide it. Run the boundary regression first and retain its failing assertion and passing rerun. Use a Docker host with Chromium and reachable fixture networking. Skips leave the order open. Retain sanitized output and observations for each scenario.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestPromptHandover.*|TestStopAgentWithReason.*|TestPluginExecutorDetachesOnBackendShutdown)$' ./internal/agent/runtime/lifecycle)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/remote-docker/remote-docker-live-recovery.spec.ts -g 'one answer .restart')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/prompt_handover.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/stop_wait_diagnostic.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_prompt_handover_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_stop_detach_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/initial_delivery_persistence_test.go`
- `apps/web/e2e/fixtures/remote-docker-test-base.ts`
- `apps/web/e2e/helpers/http-git-server.ts`
- `apps/web/e2e/tests/remote-docker/remote-docker-live-recovery.spec.ts`

## Dependencies

None.

## Risks

RUNNING can precede registration. A restart in that interval remains a risk. If observed, retain the failure, trace the earlier admission owner and revisit scope before closure. Never delay restart to hide it.

## Parallelism

Sequential.

## Inputs

[PLATFORM-DURABLE-AGENT-DELIVERY-002](../../specs/platform/requirements/durable-agent-delivery.md) and the linked design. Use the existing fixtures listed in Scenarios.

## Resume

```json
{
  "progress": "Implemented per-execution drain, cancellation and ownership checks. Fixed HTTP Git fixture lifetime.",
  "files": "See Scenarios inputs and git diff for this order.",
  "evidence": "Both pre-dispatch shutdown cases failed on baseline. Focused go test now passes both, cancellation and replacement, bounded deadlines, unsent refusal and stop controls. Remote Docker over fixture SSH with a mock agent. Both restart and restart with SSH disconnect started from a verified Git checkout, retained execution and container identity and returned one answer after reload.",
  "remaining": "No implementation work remaining.",
  "next": "Hosted checks and review for the updated PR."
}
```

## Results

```json
[
  {
    "id": "shutdown-prompt-handover-boundary",
    "attempt": 1,
    "revision": "27b524f6603d52a85a460ad5ed0b9e2627ca63c1 + working tree",
    "digest": "6370b912e8aa1352ffa2ad100ab09ec9dc216e85cbd0bf25ecb976a49b0a957c",
    "observed": "Both pre-dispatch shutdown cases failed on baseline. Focused go test now passes both, cancellation and replacement, bounded deadlines, unsent refusal and stop controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6298/red",
      "/root/.cache/kdev-control/runs/k6298/green",
      "/root/.cache/kdev-control/runs/k6298/race"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6298/red": "d2ddf6bc85a3d6362b64fcb569656c73cde371ebba4df88cfd35a04eeee46d27",
      "/root/.cache/kdev-control/runs/k6298/green": "0d25b403527dedf72791d6c54d9b7f52095f350dc2c5d6895f92d5370af9f9d8",
      "/root/.cache/kdev-control/runs/k6298/race": "617931eba01d147ab259d1137fcdc85a3762ad7bfccfd4318dbfed540a792466"
    },
    "verdict": "pass"
  },
  {
    "id": "shutdown-prompt-handover-docker",
    "attempt": 1,
    "revision": "27b524f6603d52a85a460ad5ed0b9e2627ca63c1 + working tree",
    "digest": "6370b912e8aa1352ffa2ad100ab09ec9dc216e85cbd0bf25ecb976a49b0a957c",
    "observed": "Remote Docker over fixture SSH with a mock agent. Both restart and restart with SSH disconnect started from a verified Git checkout, retained execution and container identity and returned one answer after reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6298/docker-summary"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6298/docker-summary": "afe5dc94be56164fcbd639f542a5b727b607711eb03f9c51aea6d33a0d7d5758"
    },
    "verdict": "pass"
  },
  {
    "id": "shutdown-prompt-handover-boundary",
    "attempt": 2,
    "revision": "18d5d836c07c337ed33a8e3cc877d55146ad043e + working tree",
    "digest": "31308b4237efeadb75014976d5249f15cf2cd7456bcbde3b72359bd810bca2be",
    "resolution": "Addressed PR review feedback and reran affected verification.",
    "observed": "Focused lifecycle tests pass under the race detector. A missing acknowledgment releases the client lease at expiry without resending. A sender waiting for the reply no longer holds detach.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6298/pr-6305/race-verified"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6298/pr-6305/race-verified": "93559bb17c281c0e35dd441f7ae4fb70ea55c218cf6c1a26f1370f46f75b87f2"
    },
    "verdict": "pass"
  },
  {
    "id": "shutdown-prompt-handover-docker",
    "attempt": 2,
    "revision": "18d5d836c07c337ed33a8e3cc877d55146ad043e + working tree",
    "digest": "31308b4237efeadb75014976d5249f15cf2cd7456bcbde3b72359bd810bca2be",
    "resolution": "Addressed PR review feedback and reran affected verification.",
    "observed": "Both Remote Docker restart spec cases passed with the revised backend, preserving the execution and container and showing one reply after reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6298/pr-6305/docker-summary"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6298/pr-6305/docker-summary": "b9bc9f0c6c1d27738e03e5018158124d9488272aa3f532d7642b5420fc4a5832"
    },
    "verdict": "pass"
  }
]
```
