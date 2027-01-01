---
status: active
system: executors
created: 2026-11-30
owners:
  - kandev
---

# Kubernetes HTTP diagnostic requirements

## Overview

Administrators need the result of a completed Kubernetes connection diagnostic even when valid diagnostic work takes longer than the ordinary HTTP response timeout. Executors own this diagnostic contract; this adds only the response-lifetime guarantee missing from the [Kubernetes foundation](../../kubernetes-executor/spec.md).

## Requirements

### REQ-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001: Deliver completed diagnostics

**Intent:** A slow diagnostic returns its existing structured result rather than failing solely because the ordinary HTTP response-write budget elapsed during diagnostic work.

#### Acceptance criteria

- **AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.1:** When an authorized valid HTTP diagnostic completes successfully after the ordinary server write timeout, while its client and intermediary remain connected and permit the operation, the response shall deliver the existing successful diagnostic result.
- **AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.2:** Under the same transport conditions, a failed diagnostic, including a diagnostic timeout followed by bounded cleanup, shall deliver the existing unsuccessful diagnostic result.
- **AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.3:** Extending response availability shall preserve diagnostic work cancellation on request cancellation at context-aware stages, existing cleanup ownership and bounds, and existing executor timeout configuration. It shall not make a new guarantee that discovery is immediately cancellable.
- **AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.4:** The final response shall retain a finite configured server write allowance when supported; servers with no positive configured write timeout shall retain their existing behavior.
- **AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.5:** Unauthenticated, unauthorized, and malformed requests shall retain their current rejection behavior. Diagnostic status codes and response fields shall remain compatible.

## Out of scope

Global server timeout changes, background diagnostic jobs, automatic retries, WebSocket behavior, session inventory deadlines, task archive, deployment, and attribution of earlier operational failures.
