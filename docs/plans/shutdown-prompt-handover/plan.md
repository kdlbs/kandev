---
created: 2026-12-27
status: implemented
legacy_specs: []
requirements:
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-002
system_design:
  - ../../specs/platform/system-design/durable-agent-delivery.md
---

# Implementation Plan: Drain admitted prompts before graceful detach

## Overview

[Issue #6298](https://github.com/kdlbs/kandev/issues/6298) at `27b524f6603d`. In session.go, sendPrompt releases the initial client lease before turnChangeAdmitted captures Git state. StopAgentWithReason can detach the client during that checkpoint. The later triggerPrompt then finds no client and no answer can be replayed. The Remote Docker seed closes its Git server before worker use, masking this interleaving.

## Scope

Deliver [PLATFORM-DURABLE-AGENT-DELIVERY-002](../../specs/platform/requirements/durable-agent-delivery.md) (AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.3, AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4) in one independent order. Prove the failure locally before the Docker journey.

### Out of scope

No new storage, automatic retry, hard-kill guarantee, queue policy, pause/resume changes or steer changes. No rendered UI change. The drain starts at lifecycle registration. Earlier handler work has no registered handover.

## Technical approach

Platform owns delivery to agentctl. In types.go and session.go protect a per-execution closing flag and active completion channel with one short mutex. Register inside promptMu after previous completion, before capture waits and admission callbacks. Refuse late registration as unsent. Signal once at markPromptDispatched and defer the same release for errors and cancellation. Never take promptMu from shutdown because it can span the whole turn.

In manager_interaction.go reuse the exact backend-shutdown detach predicates for recoverable remote and survival-enabled non-passthrough standalone. Close registration and snapshot the channel atomically before remoteInstanceLifecycleMu. Wait without locks using the shorter of five seconds and caller budget. Preserve caller cancellation and existing lock and ownership checks. Distinguish handover in stop_wait_diagnostic.go. Warn with execution identity only on expiry and follow normal stop context semantics. Preserve uncertainty and never retry dispatch. Scope state to that execution so replacement cannot inherit a closed gate. If detach aborts while still owned, release the closing fence safely after the last waiter exits.

Move HTTP Git fixture ownership around seed and worker use with finally cleanup even on seed failure. Assert a real checkout before the second send. Keep the restart trigger at RUNNING.

## Tests

AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.3, AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4 share the focused regression in [the work order](task-01-shutdown-prompt-handover.md#verification).

TestPromptHandoverBeforeDetach proves the client survives until acceptance and detach completes before reply. Late work is refused, failures release waiters, expiry warns without retry and stale stop cannot remove a successor. Run `(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestPromptHandover.*|TestStopAgentWithReason.*|TestPluginExecutorDetachesOnBackendShutdown)$' ./internal/agent/runtime/lifecycle)`.

## E2E tests

The containers project verifies AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.3, AC-PLATFORM-DURABLE-AGENT-DELIVERY-002.4 with `(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/remote-docker/remote-docker-live-recovery.spec.ts -g 'one answer .restart')`.
After reconnect the original session and container yield exactly one answer and no duplicated submission.

## Work orders

- [x] [Task 01: Drain admitted prompts before graceful detach](task-01-shutdown-prompt-handover.md)

## Verification results

The two shutdown regressions failed before the fix. Focused lifecycle tests passed normally and with the race detector. Both Remote Docker restart journeys passed with mock agents, including an SSH disconnect rerun after the combined runner exited with code 143. Each verified a real checkout before sending and retained the execution and container with one reply in the API and after reload. The restart trigger remains RUNNING.

PR review found that an acknowledgement wait could keep the client read lease after the handover budget. Expiry now cancels the acknowledgement wait and keeps the outcome uncertain for reconciliation. The race run covered both the unacknowledged request and a sender still waiting for a reply. Both restart cases passed separately after the combined shell session was interrupted. The backend and frontend were rebuilt and the existing mock and remote agent fixtures were reused.

## Risks

RUNNING can precede registration. A restart in that interval remains a risk. If observed, retain the failure, trace the earlier admission owner and revisit scope before closure. Never delay restart to hide it.
