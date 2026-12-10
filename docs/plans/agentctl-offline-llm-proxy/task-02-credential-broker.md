---
id: "02-credential-broker"
title: "Authorize and revoke broker bindings"
status: completed
wave: 2
depends_on:
  - "01-proxy-admission"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 02 · Authorize and revoke broker bindings

## Summary

Build the backend broker with one admission check for install, refresh, and
Mode A2 streams. The broker owns the route registry and revokes access for
the exact execution and credential generation.

## In scope

### Admission and credential generations

- Build the broker in `internal/agent/llmproxy`. Accept a typed peer from
  the lifecycle manager after it authenticates the instance. Use the same
  peer authority for Mode A2 and push operations. Treat wire identities as
  evidence to compare with the captured peer.
- Read the live task and session from the repository. Require matching task
  ownership and `ArchivedAt == nil`. Allow only `TaskSessionStateStarting`,
  `TaskSessionStateRunning`, and `TaskSessionStateWaitingForInput`.
  Deny `CREATED`, `IDLE`, `COMPLETED`, `FAILED`, `CANCELLED`, unknown states,
  and unavailable authority. The task lookup and admission ceiling use
  different state sets.
- Compare the live execution and harness generation. For fresh creation or
  a planned successor, verify the owned launch attempt and delivery generation
  selected by `applyDeliveryIdentity` before the native ID exists. Admit
  retained peers only after the authenticated association matches the
  committed SQL generation. Reject stale bootstrap attempts and old peers.
- Keep a broker-owned `credential_generation` for the binding set. Store only
  references, mode, owner tuple, and a positive revision in session metadata.
  Increase the revision on rotation or revoke. Use the existing conditional
  metadata write path for updates to that record.
  Retain a revocation marker so delayed retry or restart cannot reinstall
  the previous revision. Recheck live owner and state during a transition.
- Resolve material from an authorized credential source with the current
  revision and optional expiry. Use the existing scoped secret access for a
  static secret reference. A short-lived token arrives through the same
  contract with an expiry. Recheck owner and revision after resolution and
  before releasing material or admitting a stream. Use a CAS on installation
  at the peer as well, so delayed pushes cannot overwrite newer generations.
- Use `executor_resume.go` as the resume boundary. Keep the existing
  `validateAndLockResume` and `beforeCredentialLease` ordering. A terminal
  resume must have a persisted `STARTING` claim before issuance. A failed
  resume rolls back only its own attempt and discards its pending binding.

### Routing and revocation

- Build the immutable route registry from the origins in the plan.
  Accept gateway entries only from the trusted server registry.
  Resolve approved route IDs before constructing an upstream request.
  Join the validated relative suffix within the configured HTTPS path.
- Resolve each binding's upstream auth header kind before reading credential
  material. Allow only the enum values `Authorization: Bearer`, `x-api-key`,
  and `x-goog-api-key` and enforce the route's allowed subset. Use
  `x-api-key` for `/anthropic` and `x-goog-api-key` for `/gemini` by default.
  Both routes also accept a binding that selects `Authorization: Bearer`.
  The broker uses the selected kind for A2 and includes it in the direct
  binding snapshot. The route registry supplies the upstream origin in both modes.
- Use one shared validation path for both egress modes. Reject unknown routes,
  absolute or authority-form targets, path traversal, and ambiguous escapes.
  Choose TLS host and port from the matched registry entry. Reject redirect
  instructions with a `Location` and block upstream proxy environment overrides.
  Reject URL userinfo and credential query parameters. Keep ordinary
  provider request parameters and permitted headers.
- Validate the resolved addresses at dial time. Dial a checked address and
  verify TLS against the registered host. Deny loopback, link-local,
  multicast, unspecified, and reserved addresses. Permit a private address
  only if the trusted gateway entry pins that exact destination. The TLS
  fixtures inject test DNS and dial behavior. Retain the production address
  checks in those tests.
- Invalidate the broker binding on stop, archive, terminal transition, or
  explicit revoke. After a successful mutation, cancel admitted streams for
  that owner and request agentctl RAM invalidation on reachable control.
  Use the existing exact-owner stop and cleanup paths. Event publication
  alone is insufficient proof of revocation.
- Recheck generation on both sides of any blocking lookup before dispatch.
  Serialize updates and stream admission for one owner. A late stop or revoke
  for an old owner must leave the successor intact. Record disconnected
  revocation in authoritative state so reconnect applies it before new prompts.
  Use the authenticated exact-owner cleanup path for ineligible retained peers.
- Return bounded `401` with `{"code":"auth_required"}` for an authoritative
  revoked or expired binding. Use the existing typed startup failure and
  `routingerr.CodeAuthRequired` recovery boundaries with captured ownership.
  Preserve `DownstreamACPSessionID` and `metadata.acp.session_id`.
  Report transport loss and unavailable reads as retryable failures.

The existing Git credential broker checks scope and generation before and
after resolving a credential. Use its ordering as a precedent. The LLM
broker uses its own binding and transport.

## Out of scope

- Task 03 owns process RAM and the control RPC implementation for direct delivery.
- Task 04 owns the Mode A2 tunnel and metrics exposition.
- Later work owns admin-only secret-use handles and enterprise credential minters.

## Acceptance

1. Install, refresh, and hairpin admission share the same authorization. The
   state test ranges over `models.AllTaskSessionStates`. Wrong tuples,
   archives, stale revisions, and unproven peers receive no credential.
2. Security and race tests show that attacker-supplied targets cannot reach
   an upstream. Stop or revoke cancels the exact owner. Late updates cannot
   re-enable a revoked binding or affect its successor.
3. An authorized terminal resume issues only after the guarded `STARTING`
   transition. A binding rejection reaches authentication recovery with the
   same native conversation identity. An unavailable broker stays retryable.

## Verification

Use the real repository for persisted state, resume ordering, and native
identity assertions. Use a controlled credential source for expiry and
rotation. Pause resolution between the two checks to force the race.
In `TestLLMProxyRouteSecurity`, exercise the default and Bearer selections
for Anthropic and Gemini. Verify rejection of unknown or disallowed kinds
before credential lookup. Verify that only the registry supplies the origin.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout=6m \
  ./internal/agent/llmproxy ./internal/agent/runtime/lifecycle \
  ./internal/orchestrator/executor ./internal/orchestrator \
  -run '^(TestLLMProxy(BrokerAuthorization|CredentialFence|BrokerRevoke|BrokerRouteSecurity|ResumeAdmission|AuthRecovery)|TestResumeSession_PersistsStartingBeforeCredentialLease|TestResumeSession_RollsBackStartingWhenCredentialLeaseFails)$')
(cd apps/backend && go test -trimpath -tags fts5 -race -p=2 -count=1 -timeout=6m \
  ./internal/agent/llmproxy ./internal/orchestrator/executor \
  -run '^TestLLMProxy(BrokerAuthorization|CredentialFence|BrokerRevoke|ResumeAdmission)$')
```

## Files likely touched

- `apps/backend/internal/agent/llmproxy/{broker,routes,metadata,tunnel}.go` with `broker_test.go` and `hairpin_test.go`.
- `apps/backend/internal/agentctl/types/llmproxy/` for bounded binding updates and results shared with agentctl.
- `apps/backend/internal/agent/runtime/lifecycle/` for broker wiring, exact-owner stop, provisioning, reconciliation, and typed bootstrap classification in `bootstrap_failure.go`.
- `apps/backend/internal/orchestrator/executor/` for the resume and rollback seam and `executor_resume_test.go`.
- `apps/backend/internal/orchestrator/` for owned recovery evidence if needed.
- `apps/backend/internal/backendapp/llm_proxy_wiring.go` for the broker dependencies.

## Dependencies

Task 01 provides the typed launch intent and protected instance admission.

## Risks

- A first or successor native generation can be uncommitted at launch.
  Accept only the current checked attempt during that window.
- An archived task can retain an executor record. Read `ArchivedAt` and the
  canonical state even when the execution is present in RAM.
- A binding generation change can overlap credential resolution or a lost
  push response. Verify with a delayed resolver and a restarted broker.

## Parallelism

`sequential`

## Inputs

- [Broker authorization and recovery](../../specs/executors/system-design/remote-agent-credentials.md#failure-and-recovery)
- [Typed session authentication recovery](../../specs/agents/system-design/session-authentication-recovery.md)
- `task/models/models.go`, `task/repository/sqlite/session.go`, and `secrets/selected.go`.
- `githubauth/broker_request.go`, `gitcredentials/broker.go` and `github/credential_broker.go`.
- `executor_delivery_identity.go` and `TestResumeSession_PersistsStartingBeforeCredentialLease`.

## Results

Implemented the broker in `internal/agent/llmproxy` with the closed route
registry, live task/session/archive/state/generation admission, session
metadata compare-and-swap records and revocation markers, direct and Mode A2
credential resolution, redirect and auth-header containment, and the bounded
broker metric families. The tests use the real SQLite task repository and a
controllable credential resolver.

Verification:

- `(cd apps/backend && go test -tags fts5 ./internal/agent/llmproxy)` (all
  broker, route, fence, revoke, resume admission, auth recovery, metrics, and
  Mode A2 hairpin tests)
- `(cd apps/backend && go test -tags fts5 -race ./internal/agent/llmproxy
  -run '^TestLLMProxy')`

The state table ranges over `models.AllTaskSessionStates`. A delayed resolver
is held open while a revoke commits; the delayed install is rejected with a
generation conflict and the revoked binding is not resurrected.
