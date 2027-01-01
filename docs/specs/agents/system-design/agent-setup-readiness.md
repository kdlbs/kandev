---
status: draft
system: agents
requirements:
  - REQ-AGENTS-SETUP-READINESS-001
---

# Agent setup readiness system design

## Purpose and boundaries

Agents owns the interpretation of host runtime and provider sign-in evidence.
The same result serves the tour, agent Settings, and compatible task drafts.
Tasks owns submission and session recovery. Executors owns remote credential
settings and launch authority.

This design uses the existing server install jobs, capability checks, and
provider login terminal. It carries their results across the UI. The
[first-run profile editor](first-run-agent-setup.md) retains its separate model
discovery and narrow draft writes. The [session recovery contract](session-authentication-recovery.md)
owns failure history, workspace recovery, and native conversation identity.

## Requirement mapping

| Criteria | Design sections |
| --- | --- |
| AC-AGENTS-SETUP-READINESS-001.1–.2 | [Evidence](#evidence), [Projection](#projection) |
| AC-AGENTS-SETUP-READINESS-001.3–.5 | [Install and sign-in](#install-and-sign-in), [Authority and diagnostics](#authority-and-diagnostics) |
| AC-AGENTS-SETUP-READINESS-001.6 | [Desktop and phone](#desktop-and-phone) |
| AC-AGENTS-SETUP-READINESS-001.7–.8 | [Task context](#task-context) |

## Evidence

Use `hostutility.Manager.Refresh` for the selected built-in agent on the
Kandev server. It already owns the bounded probe, worker lifecycle, and
in-memory result. It publishes agent-wide observations separately from
saved-profile model discovery.

Read first-party sign-in evidence in the following host contexts. Gate
positive results on a compatible runtime probe and a matching sign-in
context. For ACP, reuse the typed authentication rejection at initialization
or `session/new`. Advertised auth methods and model catalogs can exist before
sign-in.

| Runtime | Account evidence | Guidance when evidence is unavailable |
| --- | --- | --- |
| Claude Code ACP | Run the detected Claude CLI with `auth status` through the bounded `hostcli.Runner`. Parse the documented JSON and exit status. Treat its explicit first-party signed-in method as positive and its consistent signed-out result as missing sign-in. Pair the observation with the ACP result. | For an older CLI, custom provider, conflicting result, or unreadable store, offer a fresh check or profile guidance. |
| Codex ACP | Query `account/read` on the detected host Codex CLI in app-server mode. Reuse the subprocess and initialization pattern in `hostcli/codex_models.go`. Use the result only when the bridge and login CLI share their credential store. | For a custom bridge, `CODEX_PATH`, or an unproven store match, show profile guidance. Keep explicit ACP auth rejection available for recovery. |
| Codex app-server | Query `account/read` in the selected runtime's initialized probe process in `CodexAppServerInferenceExecutor.Probe`. Request no token refresh. Parse the pinned protocol. | Report unknown for an unsupported method, custom provider, or invalid response. An `npx` detection result alone is only a launcher prerequisite. |

For Codex, a first-party ChatGPT account provides positive sign-in evidence.
A missing account and `requiresOpenaiAuth: true` indicates missing sign-in
for an eligible first-party runtime. Other methods and provider routes keep
their existing configuration guidance. An ACP rejection overrides positive
native CLI evidence for the same check. A separate successful check is needed
after an established rejection. Treat a missing login CLI as an install
requirement only when the runtime needs that CLI for sign-in.

The host scope uses the backend OS account, resolved executable identity,
and effective credential settings. Resolve the CLI by the existing trusted
host detection. Compare the runtime and login command's credential context
before offering the terminal. A wrapper, ambiguous home, unsupported
provider mode, or a different credential store yields guidance with no
host sign-in action. There is no fallback to a different profile's account.

The Claude CLI's documented exit code alone is insufficient. Parse only
expected status fields and reject contradictory or malformed results. For
Codex, parse only account type, presence, and the auth requirement. Discard
email, workspace identity, and all other account fields. Bound subprocess
time and output through the existing runner. Use status-only calls and keep
the provider's sign-in action separate.

- [Claude CLI reference](https://code.claude.com/docs/en/cli-reference)
- [Pinned Codex protocol schema](../../../../apps/backend/pkg/codexappserver/schema/v0.154.0/codex_app_server_protocol.v2.schemas.json)
- [Host utility decision](../../../decisions/0002-host-utility-agentctl-for-sessionless-flows.md)

## Projection

Add an optional host setup result to `hostutility.AgentCapabilities` and
project it through `AvailableAgentDTO`, including `agent.available.updated`.
Use existing capability reads for initial state. Add a typed client for
`POST /api/v1/agent-capabilities/:type/probe` for an explicit check. Keep the
result in the current capability snapshot and the existing agent store.

The result carries the agent ID, an opaque runtime revision, check start
and completion times, a readiness state, and a stable reason. Use a
localized **Kandev server** label and the known executor name in task
contexts. The in-memory revision represents the resolved runtime and host
credential context. Expose no paths, credentials, or raw launch settings.

Derive the row state in this order:

1. Show the current install job's progress or retained error.
2. When detection establishes that the required runtime or login CLI is
   missing, show the approved install action or vendor instructions.
3. After a successful install, wait for a probe started after that job.
   Apply the same rule after a user requests a fresh sign-in check.
4. For the current runtime revision, show sign-in needed, ready, or unable
   to verify based on the current result.

Use one in-flight refresh for each open setup surface and target. The owner
is the initiating surface. Closing it cancels its browser request. A server
probe that has already started uses its existing deadline and cleanup.
Other surfaces can still read the host snapshot. Use the host capability
generation and the runtime revision to fence late publications. On the
client, reject a result for an earlier selection, job, or explicit check.
Check freshness against probe start, since an older probe can finish last.
When the check reaches its deadline, expose **Check sign-in** again.

Preserve model data and model status as separate fields. An initial boot
payload or older response without setup evidence maps to an unverified
status. There is no schema migration or additional durable credential state.

## Install and sign-in

Extract the shared install-job subscription and enqueue action from
`AgentInstallCatalog` for use by the tour and Settings. Keep using
`agent.install.*` and the job readback endpoints. The backend invalidates
detection and starts a fresh probe after install success.

Keep the initiating agent row mounted by agent ID and job ID until the
user leaves that surface. Combine the row with the matching live agent
snapshot. The same install job supplies progress and error detail after
re-render or reconnect. A failed job exposes **Retry install**. Success
exposes **Checking**, then the next action. The existing post-install
probe supplies the automatic check.

Place the primary setup action outside the tour row's model disclosure. Keep
the existing Settings link inside model discovery feedback for profile-specific
errors. Reuse the install catalog link for the rest of the agent list.

Use `AgentLoginDialog` and the server-registered `LoginCommand` for eligible
host sign-in. The existing PTY stays open after its login child exits.
Therefore, label the explicit completion action **Check sign-in** in this
flow. On that action, close the dialog and request a fresh check. The user
can also choose **Check sign-in** after a sign-in outside Kandev.

Use the current dialog cleanup and stop paths. Closing with **Cancel** keeps
the prior settled status available and returns focus to the initiating action.
The explicit check resolves the account state even when login is cancelled
or the PTY exits successfully without a completed login. An unrelated
runtime error can offer **Check sign-in** with a safe reason.

## Desktop and phone

The tour uses its existing bounded dialog and one scrolling body. Keep the
tour footer outside the scroll area. Place sign-in beside the selected
agent's status. **Next** and **Skip** keep their normal order and save rules.
Use the existing Agents settings groups for the install catalog and installed
rows. Status and its action remain visible without hover.

Phone users enter through **Settings > Agents** or the Start Task form.
Use a stacked status and single primary action. For interactive sign-in,
use the phone composition of the existing PTY dialog, with one focused
surface for multi-step terminal input. Reuse the bounded body and focus
return pattern from `AntigravityLoginDialog`. Place the header and actions
outside the terminal region and use dynamic viewport height and safe-area
insets. Touch actions measure at least 44px. Localize copy through
i18next in all supported locales.

If the provider needs a browser on the Kandev server, show how to finish
there. **Check sign-in** on the phone then reads the same host result.

Keep the [tour availability contract](../../ui/system-design/first-run-dialog-availability.md).
Phone setup works independently of the desktop tour and its completion marker.

## Task context

Place a compact setup action under the selected agent in **Start Task**.
Derive eligibility from the selected concrete profile and resolved executor
profile. Use authorized settings and existing launch-context resolution to
prove a local or worktree launch shares the default host credential context.
Keep raw settings out of the UI projection. Where a selector has incomplete
evidence, use the existing profile or executor guidance.

For an eligible host blocker, open the same setup controls within the form
flow. Keep form state with its current owner while the controls are open.
After the user closes setup, return focus to the original control. A host
result supports the setup action. The task's explicit submission and startup
retain authority over whether the task can run.

For an SSH or isolated executor, reuse the executor-specific credential
guidance. Explain the actual target by its executor name. The shared
[session recovery card](session-authentication-recovery.md) uses the
recorded execution context. For example, it can point to server setup
for a matching local failure, or keep copyable host guidance for a remote
failure. If the recorded executor is unavailable, show the generic
execution-host guidance. An in-place executable recovery action requires
a validated terminal with the same executor environment and live owner.

The existing recovery actions preserve the prepared workspace and native
conversation identity. The user chooses the eligible retry. A positive host
sign-in check updates the host setup state. Successful executor startup
clears the session error under the existing recovery contract.

## Authority and diagnostics

Use the current agent installation authorization and settings interlock.
The new in-app host terminal entry appears only for callers with
`org.config.manage` or the existing trusted single-user mode. Show
host-scoped guidance to other callers. The host PTY uses the provider's
registered command and existing host-terminal boundary.

Keep checked status, duration, and bounded reason in the existing diagnostics.
The provider owns login consent and credential storage. The terminal handles
interactive sign-in output. Keep that output separate from status, task
messages, install logs, and analytics.

## Related contracts

- [Agent setup readiness requirements](../requirements/agent-setup-readiness.md)
- [Authorized profile discovery](profile-capability-discovery.md)
- [Remote authentication admission](remote-auth-admission.md)
- [Implementation package](../../../plans/agent-setup-readiness/plan.md)
