---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001
---

# Kubernetes HTTP diagnostic system design

## Purpose and boundaries

Implement the [response-lifetime requirement](../requirements/kubernetes-http-diagnostics.md) at `internal/kubernetes.Handler.httpTest`. The executor diagnostic owns work and cleanup; `net/http` owns transport deadlines. No new configuration, dependency, persistent state, worker, shared middleware, or cross-route abstraction is needed.

## Requirement mapping

| Criteria | Design boundary |
| --- | --- |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.1, .2 | Route response lifetime |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.3 | Cancellation and cleanup |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.4 | Finite response allowance |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.5 | Existing validation and JSON |

## Route response lifetime

Keep admin authorization and JSON binding first. Resolve the serving `*http.Server` from `http.ServerContextKey`. For a positive server `WriteTimeout`, use `http.NewResponseController` with Gin's existing writer unwrapping to clear the response write deadline around `testConnection`, then restore a fresh `now + server.WriteTimeout` allowance before the outer JSON response.

Follow `internal/plugins.Controller.installFromURL`: keep restoration in the local operation scope so a defer executes before the caller writes JSON. Keep this local; do not extract a shared HTTP deadline package for two similar call sites. Preserve the no-server-context and disabled-timeout paths used by existing fixtures and embedders.

A failure to clear the deadline must fail before diagnostic work starts, using a bounded sanitized internal error. Follow the existing plugin precedent for best-effort restoration; inspect and test the chosen error behavior without claiming that a failed transport control can enforce a deadline. Do not expose Kubernetes configuration or raw credentials through errors.

## Cancellation and cleanup

Continue passing `c.Request.Context()` into `testConnection`. Do not use `WithoutCancel` for diagnostic work. Existing detached, UID-guarded cleanup in `streaming.go` retains responsibility for probe deletion and its budget. Do not extend the executor operation timeout to match the response allowance.

The diagnostic context is not a strict total wall-clock bound: client creation precedes it, discovery calls `ServerVersion()` without a context parameter, and cleanup can outlive it. Preserve these existing boundaries in this repair. Clearing the write deadline is a transport correction, not a claim that every stage cancels promptly.

## Finite response allowance

Restore the configured write interval after work and cleanup, including unsuccessful result paths. A deadline equal to the executor work timeout is insufficient because cleanup can run afterward. An unchanged global timeout is sufficient for ordinary routes. WebSocket upgrades and task archive retain their existing deadline owners.

## Existing validation and JSON

Keep `POST /api/v1/kubernetes/test`, `TestRequest`, `TestResult`, and current successful/unsuccessful diagnostic status semantics. An asynchronous-job API would change this contract and require a different design and contribution review.

## Verification

Use the actual registered route over a real `httptest.Server` and fake Kubernetes I/O. Scale the server timeout below a delayed diagnostic stage and give the client a larger budget. Cover successful results, failure after the ordinary deadline, and timeout followed by cleanup. Separately observe restored finite deadlines, the disabled-timeout path, and unsupported deadline control with the existing writer-test approach. Reuse existing auth and cleanup fixtures. Request cancellation must reach a context-aware probe, and exact-owned cleanup must still run; do not assert prompt discovery cancellation.

The standalone investigation used a 150 ms write timeout and 450 ms fake discovery to reproduce lost success and failure results. Those experimental tests are evidence, not the production regression implementation.

## Delivery

See the [fix plan](../../../plans/kubernetes-http-diagnostic-deadline/plan.md).
