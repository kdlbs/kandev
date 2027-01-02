---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-TRUSTED-RECOVERY-001
---

# Recovery boundaries for trusted plugins

## Purpose and mapping

This applies the [replacement boundary decision](../../../decisions/2026-12-25-plugin-replacement-boundaries.md)
to REQ-PLUGINS-TRUSTED-RECOVERY-001. Browser publication covers .1, native
recovery covers .2 and .3, command admission covers .4 and the trust tiers
and release gates cover .5. The policy describes support limits. It adds
no enforcement switch, package format, grant or recovery service.

## Trust tiers and threat model

Protect task and session continuity, credentials, workspace data and operator
control when an extension fails, retains stale state or requests an effect
outside its approval. A faulty trusted extension can still use ambient
authority. The host cannot contain hostile code on these execution paths.

| Tier | Admission policy | Authority and recovery |
| --- | --- | --- |
| Host core and built-in defaults | Shipped with Kandev | Own identity, policy, approvals, execution and native fallback. Keep recovery independent of provider callbacks. |
| Explicitly trusted executable | Operator accepts the actual code and dependencies with browser or OS authority. Apply the same rule to official, owner-built and individually reviewed community artifacts. | Use the supported paths below. Origin confers no extra Host grant. Reassess changed code and privileges before activation. |
| Unreviewed or untrusted | Includes unknown community packages, forks and agent output until independently reviewed and explicitly accepted | No supported execution, build, preview or automatic activation on a trusted host. Keep as inert source for review. |

Installation, enabling and choosing a view have different consequences.
Installation itself can start a runtime. Review before installing. An
[archive checksum](../requirements/package-integrity.md) establishes
consistency only. Neither a catalog entry nor a capability digest authenticates
a publisher or binds a human decision to all executable bytes.

## Browser publication

In `apps/web/lib/plugins/host.ts`, `loadPlugins` stages contributions until
the current initializer succeeds. The registry preserves the published
generation on rejected replacement. A timeout closes registration even if
the promise completes later. Without a prior generation there is nothing to
restore. On a responsive desktop or phone the
[Changes fallback in PR 6217](https://github.com/kdlbs/kandev/pull/6217) shows native files for missing, throwing
or invalid projections. Restore default clears the choice without asking the
provider. Retaining the choice permits later reuse.

A same-origin module shares the DOM, session and main thread. Cleanup reaches
tracked handles and requests only. A timeout cannot preempt synchronous work,
undo imports or cancel a committed action. A blocked tab has no guaranteed
in-page escape. No dedicated interruptible worker is assumed. The separate
[web app contract](isolated-web-app-contributions.md) governs iframe policy
and tokens, including trusted same-origin execution. It supplies no isolation
for imported modules.

## Native recovery

The native child uses go-plugin RPC and the OS permissions available to the
child. Process supervision separates crashes but supplies no general filesystem,
network, process, secret, CPU or memory confinement.

1. For an installed disabled plugin, `Service.Enable` in
   `internal/plugins/service_lifecycle.go` starts the process with a timeout.
   A failed start returns an error. When persistence succeeds, expect
   `StatusError`, `LastError` and `LastErrorAt`. On write failure inspect the
   warning and reconcile the stored record before assuming recovery.
2. Keep the failed plugin out of use. Correct the cause and explicitly retry
   the trusted installation. Successful activation persists `StatusActive`
   and clears both diagnostic fields. Recheck storage separately from the
   live registry. Do not copy raw diagnostic payloads into evidence.
3. For an already supervised process, `runtime/process.go` bounds attempts
   per failure episode and honors stop during backoff. Exhaustion reports
   failure. A successful respawn followed by another crash can start another
   episode. There is no lifetime crash budget implied here.

An upgrade can stop its predecessor before activation. Save or approval
failure permits best-effort recovery. A new persisted version may remain in
error. Retained files do not reverse schema changes. Never infer backend
rollback from a working tab, restart an agent to repair a view, or retry a
command of unknown outcome before checking authoritative state.

## Command admission

For `pluginHost.UpdateTaskExact` in `internal/plugins/host_exact.go`, the
Host binds the installation, compares the manifest digest and authorizes
`host.v2.write:tasks` for the requested workspace under the approval effect
lock. [Approval checks](capability-approval.md) require a current active
revision and manifest intersection. Missing, revoked or stale approval denies
a new effect before the writer. A new grant for the same capability cannot
revive the old revision. Revocation serializes with admission and does not
undo a completed write. Receipt replay has separate semantics.

This check cannot establish general actor rights, session ownership or process
generation. An installation can span respawns. Event retries can cross them.
A bounded in-memory queue can lose events. Reconcile from core after gaps.
Browser IDs, view selection and generation numbers never prove entitlement.

## Release gates

Keep untrusted execution and wider executable distribution closed until a
separate reviewed design and defensive evidence establish all of the following.

- Verify provenance and dependencies, bind explicit human approval to exact
  bytes and grants, isolate build and preview, and require renewed consent
  for privilege changes. Exclude secrets and private state from exports.
- Constrain browser origin and messaging, restrict native filesystem, network,
  credentials and child processes, and enforce measured time, queue, storage,
  memory and concurrency limits with termination and cleanup.
- At each privileged effect enforce actor rights intersected with approved
  capabilities and workspace policy. Prove resource and session ownership,
  disabled and retired generation denial, revocation and fail-closed required
  gates independently of the UI.
- Prove host-only startup without loading failed code, recovery from failed
  downloads, builds, incompatible state and repeated crashes, and continuity
  of active sessions. Verify recovery across restart and reconnect before
  claiming safe mode or downgrade support.

These are conditions for future expansion. Existing trusted package flows
and native defaults remain unchanged.
