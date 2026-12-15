---
id: "01-preserve-hop"
title: "Preserve the validated SSH diagnostic hop"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
acceptance_criteria:
  - AC-EXECUTORS-SSH-CONNECTIONS-004.2
  - AC-EXECUTORS-SSH-CONNECTIONS-004.18
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
---

# Task 01 – Preserve the validated SSH diagnostic hop

## Summary

Restore classic web type checking for [#5904](https://github.com/kdlbs/kandev/issues/5904).
Keep the current mapping from raw preflight strings to the two recognized hops
or an unspecified hop.

## In scope

1. Reproduce TS2345 at `DiagnosticRow` using the baseline commands below.
2. Extract the existing conditional from `diagnosticIssue` into a local
   `diagnosticHop(hop?: string): SSHHop | undefined`. Return the input for
   `"bastion"` and `"destination"` and `undefined` otherwise. Set the issue's
   `hop` to `diagnosticHop(hop)`.
3. Run the checks below and record the results here and in [the plan](plan.md).

## Out of scope

API and backend changes, remedy navigation, UI markup, additional test fixtures,
CI and compiler configuration.

## Acceptance

- Classic TypeScript accepts the unchanged `onRemedy(remedy, issue.hop)`
  call without a type assertion, suppression or wider callback parameter.
- Both valid hop strings retain their identity. Missing and unexpected values
  stay `undefined`. Code and remedy mapping stay unchanged.
- The default and classic web checks and existing presenter suite pass.

## Verification

From the repository root, prepare the workspace and confirm that the last
command fails with TS2345 at `diagnostic-issues.tsx(103,43)` before editing.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run pretypecheck)
NODE_OPTIONS=--max-old-space-size=8192 make typecheck-web
```

After the change, run from the repository root. The default typecheck also
generates the JSON inputs required by the classic check.

```bash
(cd apps/web && pnpm run typecheck)
NODE_OPTIONS=--max-old-space-size=8192 make typecheck-web
(cd apps/web && pnpm exec vitest run components/settings/ssh-connections/diagnostic-presentation.test.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/settings/ssh-connections/diagnostic-presentation.ts`
- This work order and its plan for status and results.

## Dependencies

None.

## Risks

The default checker currently misses this error. Keep the classic check in
the verification sequence and allow enough heap for a cold run.

## Parallelism

`sequential`

## Inputs

- [Guided setup and diagnostics](../../specs/executors/requirements/ssh-connection-manager.md#req-executors-ssh-connections-004-guided-setup-and-diagnostics)
  and [diagnostic remedies](../../specs/executors/system-design/ssh-connection-management-ui.md#diagnostics-with-honest-scope-and-remedies).
- `SSHPreflight` in `apps/web/lib/types/http-ssh-connections.ts`, plus
  `diagnostic-issues.tsx` and `diagnostic-presentation.test.ts` beside the presenter.

## Results

Replaced the inline hop guard with `diagnosticHop(hop?: string): SSHHop | undefined`
in `diagnostic-presentation.ts`. Missing and unexpected values still map to
`undefined`; `"bastion"` and `"destination"` are preserved.

Baseline classic `make typecheck-web` failed with TS2345 at
`diagnostic-issues.tsx(103,43)`. After the change, `pnpm run typecheck`,
`make typecheck-web`, the 11 existing tests in
`diagnostic-presentation.test.ts`, `python3 scripts/list-docs.py validate`,
`python3 scripts/lint-spec-files.py --all`, and `git diff --check` all passed.
