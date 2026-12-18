---
id: "02-preserve-prompt-admission"
title: "Preserve prompts and execution ownership during recovery"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-003
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-002
acceptance_criteria:
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-003.1
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-003.2
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.3
system_design:
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
---

# Preserve prompts and execution ownership during recovery

## Scope

Agentctl classifies pre-admission journal refusals. The backend agentctl client
owns the retry budget. The orchestrator owns the readiness wait when another
Resume already started the execution.

Implementation and tests are in [`internal/agentctl`](../../../apps/backend/internal/agentctl),
[`internal/agent/runtime/agentctl`](../../../apps/backend/internal/agent/runtime/agentctl),
and [`internal/orchestrator`](../../../apps/backend/internal/orchestrator).

## Acceptance

1. A temporary journal refusal allows a bounded retry with the same submission
   ID and payload. The ordinary admission rules still apply.
2. A sticky storage or cancellation failure keeps its refusal. A cancelled
   request ends its scheduled retry.
3. A caller that loses a Resume race returns a temporary runtime error if
   readiness times out. The execution remains owned by the first launch.

## Verification

```bash
cd apps/backend
go test -trimpath -tags fts5 ./internal/agent/runtime/agentctl ./internal/agentctl/server/api ./internal/agentctl/server/process ./internal/orchestrator -run '^Test(Prompt(RetriesSameSubmission|GivesUpAfterBounded|DoesNotRetry|StopsRetrying|AbortsRecoveryRetry|AdmissionErrorDetails).*|IsDeliveryRecovering|DeliveryBlockedErrorClassifiesRecoverableVsSticky|AwaitRacedResume_.*)$' -count=1
```

## Results

The focused tests passed in all four packages. They cover the refusal details,
submission reuse, retry limit, cancellation, and the concurrent Resume wait.
