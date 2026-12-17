---
created: 2026-12-15
status: implemented
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
legacy_specs: []
---

# Preserve the SSH diagnostic hop type

## Overview

[Issue #5904](https://github.com/kdlbs/kandev/issues/5904) breaks classic
TypeScript checking at `DiagnosticRow` in
`apps/web/components/settings/ssh-connections/diagnostic-issues.tsx:103`.
One work order restores the type of the validated hop before the row passes it
to `onRemedy`. The [active requirement](../../specs/executors/requirements/ssh-connection-manager.md#req-executors-ssh-connections-004-guided-setup-and-diagnostics)
and [diagnostics design](../../specs/executors/system-design/ssh-connection-management-ui.md#diagnostics-with-honest-scope-and-remedies)
already cover the intended behavior.

## Scope

Change only the presentation helper. Keep the preflight API, remedy callback,
rendered UI, compiler settings and CI unchanged.

## Technical approach

`SSHPreflight.checks` supplies a string. In `diagnostic-presentation.ts`,
`diagnosticIssue` already filters it to `"bastion"`, `"destination"` or
`undefined`. TypeScript widens the mutable object's inferred `hop` property
to `string | undefined`. The row uses `ReturnType<typeof diagnosticIssue>`,
so the wider type reaches `RemedyAction`.

Move the existing guard into a private `diagnosticHop(hop?: string): SSHHop | undefined`
in the same module. Use its result for the property. This follows the typed
return pattern in `operationHop` in `apps/web/hooks/domains/settings/use-ssh-connections.ts`
and keeps validation where raw checks enter the presentation layer.

## Tests

- **AC-EXECUTORS-SSH-CONNECTIONS-004.2** and **AC-EXECUTORS-SSH-CONNECTIONS-004.18**
  rely on preserving the reported hop through remedy selection. The regression
  check is `make typecheck-web` compiling `onRemedy(remedy, issue.hop)` in
  `DiagnosticRow`. It must go from TS2345 to a clean exit.
- Run the existing `diagnostic-presentation.test.ts` cases “maps %s to an
  existing non-mutating destination” and “keeps unknown codes safe and never
  invents a hop or repair action” for remedy mapping and fallback behavior.
  The compiler already checks the real consumer. A second runtime assertion
  cannot detect widening.

## Work orders

- [x] [Task 01 – Preserve the validated hop](task-01-preserve-hop.md)

## Verification results

Implemented the `diagnosticHop` helper in `diagnostic-presentation.ts`.
Before the change, classic TypeScript 5.9.3 reported TS2345 at
`diagnostic-issues.tsx(103,43)` after web generation. After the change,
`pnpm run typecheck`, `make typecheck-web`, all 11 presenter tests in
`diagnostic-presentation.test.ts`, `python3 scripts/list-docs.py validate`,
`python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.

## Risks

Narrowing the wire input would hide unexpected values. A cast at the callback
would hide future validation mistakes. A fresh checkout also needs generated
release notes and changelog data before the classic check.
