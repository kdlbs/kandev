---
id: "01-plugin-eligibility"
title: "Correct plugin eligibility"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-PLUGIN-001
acceptance_criteria:
  - AC-EXECUTORS-PLUGIN-001.9
system_design:
  - ../../specs/executors/system-design/remote-executor-plugins.md
---

# Task 01: Correct plugin eligibility

## Summary

Restore agent selection for plugin environments that supply their own credentials.

## In scope

First add `allows a catalogued agent on an empty plugin profile` using
`isAgentConfiguredOnExecutor`, a Claude spec with file and env methods and
an empty plugin config. Confirm false instead of true. Extend with the cases below.
In `evalAgentCompat` preserve existing successes, then check profile-wide
emptiness before `no-creds`. Retain decode validity separately from fallback
collections. Extend the reason union and comments with `plugin-owned`.

## Out of scope

Caller overrides, new settings, manifest flags, runtime policy and credential transfer.

## Acceptance

1. Omitted or cleared fields, serialized empty collections and a map of only
   null or empty values allow Claude. Unrelated plugin settings do not matter.
2. One unrelated file or one unrelated non-empty secret among cleared entries
   blocks Claude. Matching files and env references pass. Malformed JSON and
   wrong shapes do not grant the exception or throw.
3. Preserve missing-spec rejection, methodless success, remote classification,
   local success and rejection for empty Docker, Sprites and Kubernetes profiles.

## ASCII UI preview

[Full views](plan.md#ascii-ui-preview) for AC-EXECUTORS-PLUGIN-001.9 on desktop and phone.

```text
UI-01  Create task > plugin profile   Agent [Claude v]   [Start]
UI-02  Session > Handoff              Claude (selectable)
```

## Verification

Run the first test command before and after the change, then run the caller suites.

```bash
(cd apps && pnpm install --frozen-lockfile)
cd apps/web
pnpm exec vitest run lib/agent-executor-compat.test.ts
pnpm exec vitest run components/task-create-dialog-computed.test.ts components/task/handoff-profile-menu-items.test.ts
```

With a preconfigured plugin and no selected credentials, inspect UI-01 and
UI-02 with an enabled Claude profile. Repeat with only another agent's
credential and verify incompatibility. Record fixture availability and results.

## Files likely touched

- `apps/web/lib/agent-executor-compat.ts`
- `apps/web/lib/agent-executor-compat.test.ts`

## Dependencies

None.

## Risks

Checking only the current agent's keys admits mismatched profiles. Removing
the remote classification bypasses catalog checks.

## Parallelism

Sequential.

## Inputs

[Requirement](../../specs/executors/requirements/remote-executor-plugins.md),
[design](../../specs/executors/system-design/remote-executor-plugins.md)
and [reproduction](plan.md#overview).

## Results

Red test first: `lib/agent-executor-compat.test.ts` failed 7 of 31 cases before the
change. An empty plugin profile resolved `false`, and an object-shaped
`remote_credentials` value threw `TypeError: object is not iterable`.

Implementation: `evalAgentCompat` now decodes `remote_credentials` and
`remote_auth_secrets` into a validated value plus an empty fallback. The new
`plugin-owned` reason applies after the per-agent file and env checks and before
`no-creds`, only for `plugin_remote` when both documents decode cleanly, no
method ID is selected, and no secret binding is non-empty. One case puts a
cleared Claude binding before a live Codex binding in the same
`remote_auth_secrets` document, so the profile-wide scan cannot regress to
checking only the first entry. Local executors, catalog lookup, methodless
specs, and the other remote executor types are unchanged.

Verification:

```bash
(cd apps && pnpm install --frozen-lockfile)
cd apps/web
pnpm exec vitest run lib/agent-executor-compat.test.ts
# 1 file, 31 tests passed
pnpm exec vitest run components/task-create-dialog-computed.test.ts components/task/handoff-profile-menu-items.test.ts
# 2 files, 43 tests passed
pnpm exec oxlint -c oxlint.config.mjs --deny-warnings lib/agent-executor-compat.ts lib/agent-executor-compat.test.ts
# passed
pnpm run typecheck
# passed
pnpm run build
# passed (Vite production build)
```

Manual UI-01 and UI-02 inspection remains pending: this task environment has no
installed provider plugin, provider credentials, or running app instance. The
handoff suite mocks compatibility, so the predicate suite is the correction
evidence for AC-EXECUTORS-PLUGIN-001.9. Delivery remains in progress until the
manual creation and handoff check required by the plan's E2E section is recorded
with a real provider and a methods-bearing agent.
