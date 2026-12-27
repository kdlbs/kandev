---
id: "17-disconnect-reconciliation"
title: "Reconcile disconnected submissions"
status: complete
wave: 17
depends_on: ["16-workflow-effect-dedup"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-006
acceptance_criteria:
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.1
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.2
system_design:
  - ../../specs/platform/system-design/durable-agent-delivery.md
---

# Task 17: Reconcile disconnected submissions

## Summary

Replace immediate disconnect failure with bounded reconciliation and visible uncertainty.

## In scope

- Reconcile the original owner, stream, and submission before terminal completion or another prompt admission.
- Reconnect within the bounded window, then preserve interrupted_unknown when evidence remains insufficient.
- Reuse recovery blocks for Office and automation consumers. Scheduler retries and queue edit-save drains cannot bypass them.
- Own agent_delivery_uncertain_submissions_total at the first transition, not on each reconciliation poll.
- Keep Stop available. Make reconnect retry a state query rather than prompt redispatch.
- Extend existing recovery notices and queue guards with localized reconnecting/uncertain states and desktop/mobile tests.

## Out of scope

New idle-timeout policy, synthetic completion signals, and automatic uncertain-prompt replay.

## Acceptance

- A transport break cannot immediately fail a completed-but-unobserved prompt or release queued work.
- Recovered terminal output appears once. Uncertain work blocks provider retry and queue auto-run.
- Desktop and mobile users can stop or retry connection recovery without another prompt dispatch.

## Verification

Run from the repository root. New test names describe required evidence, not existing passing tests.
Use TDD for implementation. Record the failing assertion before the implementation result.

```bash
(cd apps/backend && rtk go test -tags fts5 -race ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/orchestrator/... -count=1)
(cd apps/web && rtk pnpm run typecheck)
(cd apps/web && rtk pnpm run i18n:zh-hant)
(cd apps/web && rtk pnpm run i18n:check)
(cd apps/web && rtk pnpm run i18n:ratchet)
(cd apps/web && rtk pnpm e2e:run --project chromium tests/session/durable-agent-delivery.spec.ts tests/session/session-resume-prompt-queue.spec.ts)
(cd apps/web && rtk pnpm e2e:run --project mobile-chrome tests/session/mobile-durable-agent-delivery.spec.ts)
rtk make -C apps/backend lint
(cd apps/web && rtk pnpm run lint)
rtk python3 scripts/lint-spec-files.py --all
rtk git diff --check
```

Target evidence in `apps/backend/internal/agent/runtime/lifecycle/stream_reconciliation_test.go`:

- `TestDisconnectReconcilesBeforeTerminalOutcome`: `AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.1`.
- `TestUncertainSubmissionBlocksQueueAndKeepsStop`: `AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.2`.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/streams.go`
- `apps/backend/internal/agent/runtime/agentctl/agent.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/queue_dispatch_recovery.go`
- `apps/backend/internal/office/service/`
- `AGENTS.md` (complete backend delivery metric ownership).
- `apps/web/components/task/ensure-session-error.tsx`
- `apps/web/components/task/chat/messages/status-message.tsx`
- `apps/web/src/locales/`
- `apps/backend/internal/agent/runtime/lifecycle/stream_reconciliation_test.go` (new tests or extensions).

## Dependencies

[Task 16](task-16-workflow-effect-dedup.md).

## Risks

- Existing provider retry can bypass a new UI state unless backend admission owns the uncertainty guard.

## Parallelism

`sequential`

The primary session owns integration. This work order does not authorize subagents.
Preserve existing user edits and unrelated changes.

## Inputs

- [Owned system design](../../specs/platform/system-design/durable-agent-delivery.md).
- [Package manifest](plan.md), including shared regression gates and test prerequisites.
- Existing source and adjacent tests in the listed files.
- [Boundary decision](../../decisions/2026-09-10-durable-harness-session-boundaries.md).

## Results

Implemented accepted-submission identity propagation, one bounded state query, replay reconnect for
completed submissions, explicit uncertain errors, persisted recovery-block projection, and queue
retry suppression. Stop and reconnect recovery remain available on desktop and mobile. Focused
lifecycle/agentctl/orchestrator race tests, web lint and i18n checks, and mobile recovery coverage
pass. The full browser matrix remains environment-dependent.

### Standard SSH recovery

The original reconciliation window expired before the SSH watchdog detected a broken connection.
On an isolated SSH executor, a 30-second socket outage or a 90-second network pause left the
answer missing. A 30-second pause that preserved TCP already recovered.

SSH now allows up to five minutes for transport recovery. Each attempt checks the current client
against the original submission. The focused lifecycle race tests cover client replacement,
concurrent retries, cancellation and retained terminal evidence in `ssh_delivery_reattach_test.go`.
All eight SSH cases produced one answer and one terminal event from a single prompt. These runs
used a scripted ACP agent with durable delivery v1. A separate test build allowed ACP v2
negotiation on SSH and passed the same eight cases. Standard SSH still uses ACP v1.

### Keeping the session usable after replay

After a backend-only restart during a 90-second outage, the first answer appeared but the
next prompt failed on both protocols. The final owner check rejected the revision change
caused by replay. It now verifies the same submission and its complete SQL projection before
keeping the connection. The check still rejects a changed route, submission or extra revision.

The focused lifecycle race tests passed, including `TestSSHDeliveryRecoveryKeepsOwnerAfterReplay`
and `TestDeliveryReconcileWaitsOnlyForRemainingWindow`. Run the following in `apps/backend`.

```bash
go test -trimpath -p 1 -race -gcflags='github.com/kandev/kandev/internal/agent/runtime/lifecycle=-l -dwarf=false' -run '^Test(SSH(StreamDrop|RecoveryOmitted|LiveDeliveryRecovery|DeliveryRecovery)|DeliveryReconcil|RemoteSettledReattach|DurableAckReplacement|DurableAdoptionReplay|DeliveryReplayCursor|DeliveryAck|QuietRecoveredStream|StreamDropReattach|RemoteRecoverySettlesStoppedRetainedAgent)' -count=1 ./internal/agent/runtime/lifecycle
```

In the isolated SSH reruns, both protocols completed the second prompt on the same connection
after a backend-only restart. Concurrent retries during a 30-second ACP v1 outage and a
90-second ACP v2 outage also preserved the session. Each run saved both distinct answers once.

### Retry during the outage

The focused lifecycle race tests also cover Retry during a 90-second outage, cancellation
while Stop holds the lifecycle lock and a failed attachment after replay. Retry retains the
launch guard and must prove settlement before it can attach. The orchestrator tests check
the SSH deadline, cancellation and the unchanged timeout for other executors.

```bash
go test -trimpath -p 1 -race -gcflags='github.com/kandev/kandev/internal/agent/runtime/lifecycle=-l -dwarf=false' -gcflags='github.com/kandev/kandev/internal/orchestrator=-l -dwarf=false' -run '^TestRetry(Session|LegacySession)Delivery' -count=1 ./internal/orchestrator
```

On both the standard SSH executor and the ACP v2 test build, two Retry requests started
five seconds into a 90-second socket outage. Each request returned `settled` after recovery.
Each session saved the answer once and continued on the same connection. The first turn
had one terminal event. All 35 ACP v1 events and all 31 ACP v2 events had distinct sequence
numbers and reached projection. Both backend-only restart cases also passed again.
