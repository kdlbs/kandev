---
status: draft
system: agents
requirements:
  - REQ-AGENTS-CODEX-LOGIN-001
---

# Native ChatGPT sign-in for Codex

## Purpose and boundaries

Extend [host setup](agent-setup-readiness.md) for eligible local or open-source Codex use. Codex owns OAuth, storage and renewal. The native dialog replaces the PTY only for this supported path. Kandev never accepts provider tokens. Hosted and commercial services cannot use this app-server path under [OpenAI's documented boundary](https://developers.openai.com/codex/app-server/). Open-source Kandev enables the flow by default. Operators are responsible for checking eligibility. Kandev neither classifies deployments by hostname nor requires an opt-in. Authorization, runtime and credential checks still apply.

Browser authorization returns to a local callback on the Codex machine. Device authorization uses outbound requests from Codex and requires no public Kandev endpoint. A registered [Sign in with ChatGPT](https://developers.openai.com/siwc) application is a separate integration.

## Requirement mapping

| Criteria | Design sections |
| --- | --- |
| AC-AGENTS-CODEX-LOGIN-001.1, AC-AGENTS-CODEX-LOGIN-001.6 | [Components](#components-and-responsibilities), [Control flow](#control-flow) |
| AC-AGENTS-CODEX-LOGIN-001.2, AC-AGENTS-CODEX-LOGIN-001.3 | [Contracts](#data-and-contracts), [Control flow](#control-flow) |
| AC-AGENTS-CODEX-LOGIN-001.4, AC-AGENTS-CODEX-LOGIN-001.5 | [Recovery](#failure-and-recovery), [Security](#security) |

## Components and responsibilities

Follow the Antigravity login route and manager pattern in agent/capabilities/handlers and agent/hostutility. Add a scoped Codex attempt with a dedicated short-lived app-server process. Reuse host_setup_readiness runtime selection and hostcli process supervision. CheckCodexAuth is a bounded read-only probe, so keep its deadline and scanner separate from interactive login. For ACP resolve the underlying Codex binary and verify the shared home. Preserve native runtime flags and identity.

AgentHostSetupActions chooses the supported path using capability data. AgentLoginDialog retains the fallback. Use a settings hook and typed API client for attempt state. Keep shared availability in the existing store. Reuse the task context matcher and focus fallback. No broad provider framework or new durable account store.

## Data and contracts

Use POST /api/v1/codex/login with agent name, observed runtime revision and requested method. Resolve executable, home, permissions and allowed method server-side. Return an opaque attempt ID, method, state, expiry and only the active interaction fields. GET and DELETE /api/v1/codex/login/:attemptID read or cancel. Require org.config.manage on all three and the existing mutation interlock on writes. Use private no-store responses. Unknown or foreign attempts return 404. Conflict returns 409 without disclosing the other flow.

States are starting, waiting, verifying, succeeded, failed, cancelled and expired. Waiting carries a browser URL or verification URL and user code. Errors use stable localized reasons. Poll only while open, with one request in flight, one second between reads and bounded backoff on transient failure. The server caps attempts at ten minutes or earlier provider expiry. Keep terminal status without interaction data for up to one minute.

## Control flow

1. Bind the attempt to the initiating authenticated session, organization, effective credential home and runtime revision. For single-user mode bind to a private per-client context. Derive the revision from the selected command, login executable and credential environment. Probe metadata can change after sign-in. Preserve the last setup during probing and keep an open dialog bound to its original target until a different revision arrives. Serialize writers across both adapters sharing a home. Reject an unresolved or overridden context.
2. Prefer browser mode for a confirmed same-machine desktop runtime. A browser reaching a forwarded localhost port cannot prove that condition. Default to device mode on phones, remote browsers and uncertain connections. Allow an explicit local browser choice for a co-located user. Show the server target before approval.
3. Initialize the selected Codex app server. Register the notification reader before account/login/start with chatgpt or chatgptDeviceCode. Correlate responses by RPC ID and completion by loginId, including early delivery. Validate method and provider HTTPS destination before displaying a link. Open via the existing external-link helper. Device mode keeps a selectable code and copy action visible. Never scrape terminal output.
4. On account/login/completed success, confirm ChatGPT mode via account/read and refresh existing capability evidence for the same runtime. An API key, changed revision or failed read cannot establish success. Refresh models through the existing login completion path. Publish only existing sanitized readiness. Restore focus to the opener or agent selector if it disappears.
5. Desktop uses a compact dialog. Phone uses a focused sheet with safe-area padding, a scrolling body and reachable Cancel. Use localized live text, no repeated announcements per poll, and no new ready banner in a draft.

## Failure and recovery

Cancel sends account/login/cancel for the active ID and stops and reaps the child even when the RPC fails. Treat concurrent close, replacement, runtime changes and expiry as terminal before processing late events. On method switch, cancel before starting again. Closing the surface requests cancellation. Keep a random client ID in tab session storage. If storage is unavailable, keep it in memory. A new start from the same identity and client cancels and reaps its own outstanding attempt before issuing a fresh code. A foreign client receives a conflict. Never persist the interaction URL, code or provider response. Restart discards attempts and rechecks provider state. Never promise that cancelling revokes an already completed login.

Offer terminal login for unsupported protocol versions only where permitted. For a failed start or verification, preserve retry and an explicit terminal option. For disabled device login explain the policy and offer local browser sign-in where reachable. Keep retry and cancel available after errors. Never auto-submit, retry task launch or replace another login.

## Persistence

Only Codex writes its own credential store. Keep attempt data in memory and clear interaction fields when waiting ends. No migration. Existing executor profile selections remain independent. A browser on another machine approving a code authorizes the Kandev server, with no change to remote readiness.

## Security

Enforce owner checks on each operation, block cross-origin mutations using existing controls and recheck permission before completion. Bound child output and input sizes. Never accept caller-specified commands, account material, arbitrary callback URLs or executor destinations. Keep links and codes out of caches, logs, traces and shared snapshots. Explain that other jobs using that OS account may share the login.

## Observability

Record method, adapter, elapsed time and bounded outcome only. Test error redaction with synthetic markers. Do not retain provider errors, child output or identifiers as labels.

## Related decisions

- [Codex ACP bridge](../../../decisions/0034-agentclientprotocol-codex-acp.md)
- [Native Codex normalization](../../../decisions/2026-09-24-native-codex-normalization.md)
- [Implementation plan](../../../plans/codex-chatgpt-login/plan.md)
