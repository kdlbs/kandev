---
created: 2026-12-12
status: in_progress
requirements:
  - REQ-EXECUTORS-PLUGIN-001
system_design:
  - ../../specs/executors/system-design/remote-executor-plugins.md
legacy_specs: []
---

# Implementation Plan: Plugin-provided agent credentials

## Overview

[Issue #5845](https://github.com/kdlbs/kandev/issues/5845) affects selection before launch.
Calling the current helper with a catalogued Claude agent requiring a file
returned `no-creds` for both omitted fields and serialized empty collections.
Adding the matching method returned `files-match`. The shared predicate treats
an empty plugin profile exactly like a configured profile with no matching method.

## Scope

Apply [AC-EXECUTORS-PLUGIN-001.9](../../specs/executors/requirements/remote-executor-plugins.md)
in the [shared selection rule](../../specs/executors/system-design/remote-executor-plugins.md).
Exclude changes to provider capabilities, backend admission, settings, copy and layout.

## Technical approach

Test the predicate first, then narrow its final rejection. Task creation
(`task-create-dialog-computed.ts`), handoff (`handoff-profile-menu-items.tsx`)
and `use-compatible-agent-profiles.ts` already consume it. Keep the remote
classification and every caller intact. No transport or identity changes.

## ASCII UI preview

UI-01 and UI-02 show the same choices on desktop and phone with an available
plugin and one enabled, catalogued Claude profile. Existing controls stay in place.

```text
UI-01  Create task > plugin profile
Before  [No compatible agent profiles]
After   Agent [Claude v]   [Start]

UI-02  Session > Handoff
Before  Claude (disabled)
After   Claude (selectable)
```

Other launch prerequisites still apply. An unrelated configured credential
keeps both views in their previous incompatible state.

## Tests

For AC-EXECUTORS-PLUGIN-001.9 extend `apps/web/lib/agent-executor-compat.test.ts`
with `allows a catalogued agent on an empty plugin profile` and the controls
in the work order. The handoff suite mocks compatibility, so its passing alone
cannot demonstrate this correction.

## E2E tests

For AC-EXECUTORS-PLUGIN-001.9 use a manual check of both views with a real
provider and a methods-bearing agent. The existing Chromium fixture in
`apps/web/e2e/tests/plugins/remote-executor-plugin.spec.ts` provides plugin
lifecycle context. A methodless mock passes before the fix and cannot prove it.
No new browser scenario is required for the pure predicate.

## Work orders

- [ ] [Task 01: Correct plugin eligibility](task-01-plugin-eligibility.md)

## Verification results

Task 01 implementation and targeted verification are complete.
`lib/agent-executor-compat.test.ts` passes 31 cases, the task-create and handoff
caller suites pass 43 cases, and both changed files pass oxlint with warnings
denied. `pnpm run typecheck` and `pnpm run build` pass. Delivery remains in
progress pending the manual creation and handoff check required by the E2E tests
section with a real provider and a methods-bearing agent; this environment has
no provider plugin or credentials.

## Risks

An empty profile cannot prove that the destination is logged in. Provider
errors may still occur at launch. Never infer emptiness from a decode failure.

## Open questions

None.
