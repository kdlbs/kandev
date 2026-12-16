---
status: current
system: platform
requirements:
  - REQ-PLATFORM-CONVERGENCE-001
  - REQ-PLATFORM-CONVERGENCE-002
---

# Runtime control convergence design

## Purpose and boundaries

Platform resolves installation controls. Coordinator retains its policy checks,
Agents owns candidate selection and Office owns run settlement.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-CONVERGENCE-001 | [Coordinator level](#coordinator-level) |
| REQ-PLATFORM-CONVERGENCE-002 | [Parent controls](#parent-controls) |

## Coordinator level

Resolve each existing bit in order (coordinator, Phase2, Phase3, Phase31)
with explicit environment over persisted override over profile. Count consecutive
true values from the start. Map 0 through 4 to disabled, proposals, control,
autonomy and measured autonomy. For example, 1011 gives proposals. Production
and development remain disabled, E2E retains autonomy. Do this separately for
the startup snapshot and requested state. Never combine bits across snapshots.

Use one level in backend composition and derive cumulative permissions for
service options, route registration, tools, jobs and feature boot data.
Preserve existing ledger recording below the read threshold. Use the same
effective capabilities for web hooks. Unknown levels fail closed. Keep all
coordinator-specific grants, spend limits and project scopes.

### Data and persistence

The existing SQL override column only accepts 0 or 1. Keep the four keys as
compatibility encoding and retain old API reads. Expose one level control in
Settings. Add an admin-only PUT /api/v1/runtime-flags/coordinator-level accepting
a required level token (disabled, proposals, control, autonomy, measured) or
explicit null for reset. Reject missing or unknown values. Write the canonical
prefix (for example 1110) or clear all four rows in one existing-store transaction
on SQLite and PostgreSQL. Roll back on any error, and fail closed when the store
does not implement atomic batch writes. Reject individual coordinator PATCH
writes with migration guidance. Document this API change. No second stored
level or independent registry. This reduces visible controls, retaining four
underlying identities for compatibility.

### Control flow and recovery

Lock the selector and reset if any constituent is environment-controlled.
Show the locking names. Enforce the lock and existing settings management scope
server-side. Return refreshed states after commit. On failure reload persisted
values and show a localized error. On success show the requested level and
restart indication without enabling new actions in the running process.
Use existing settings primitives, localized options, keyboard focus and
wrapped labels on narrow screens. Explain the top level includes pause,
project scope and history access. Reuse existing high-risk confirmation.

## Parent controls

Remove dynamicProfileTiers and officeAgentErrorSessionVerdict across profiles,
typed config, registry, API, web defaults, UI and tests. Append their exact
key and environment pairs to retiredRuntimeFlagIdentities. Preserve old rows.
Keep parent defaults and restart behavior. Leave all candidate flags intact.

### Routing

Before retirement, use the last effective tiers setting in the upgrade path
to identify installations with saved but inactive tier rules. Preserve those
selection subdocuments and unknown metadata. Require an explicit profile
activation in the editor for those policies. Persist that decision on the
existing profile, independently of later restarts. If prior state cannot be
determined, keep the flat path and surface a review prompt. Never rewrite
active chains. For profiles without tier metadata preserve legacy traversal.
Gate tier editing, runtime selection and usage refresh on routing. Keep
generation checks, candidate ordering and committed history.

### Office

Install the verdict guard only inside Office startup. Reuse session-state
events, bounded rechecks and claimed-run reconciliation. Check persisted
session and current run ownership after restart before acting. A read error
keeps work pending for retry. A successor supersedes the failure. A terminal
failure settles through the existing conditional claim transition before
dispatch. Test duplicate events racing the timeout and process restart.
Do not enable the change until restart recovery is demonstrated.

## Security and observability

Preserve org settings authorization, environment precedence, canvas isolation,
SSH trust and background action permissions. Use existing runtime state source
and restart indicators, routing history and Office run events to diagnose
decisions. Do not log prompts or credentials.

## Related decisions

- [Runtime flags](../../../decisions/0007-runtime-feature-flags.md)
- [Overrides](../../../decisions/0018-runtime-settings-overrides.md)
- [Restart](../../../decisions/0019-restart-supervisor.md)
