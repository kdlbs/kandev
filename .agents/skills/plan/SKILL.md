---
name: plan
description: Turn approved requirements and designs into a reviewable implementation plan and work orders.
---

# Create an Implementation Plan

Translate requirements and system designs into a delivery plan under
`docs/plans/<initiative>/`. The plan and its work-order files are implementation
records. They are not product specifications.

Read `docs/specs/guide/plans-and-work-orders.md` and
`docs/specs/guide/traceability-and-lifecycle.md` before you write the plan.

## Inputs

Read these sources in full:

- The applicable requirement documents and `REQ-*` or `AC-*` IDs.
- The applicable system-design documents.
- Related ADRs.
- The relevant source, tests, and one similar implementation.

Use the legacy feature specification during migration only when no replacement
requirement or design exists.

Read each spec's `Implementation Plans` and related-plan links, then inventory
all existing companion plan directories. Treat linked packages as one
synchronized implementation record: reconcile every affected task scope, E2E
scenario matrix, status, and exact final verification results/counts before
completion.

For expensive checks on a shared host, follow the
[CI ownership and permission rules](../feature-workflow/references/ci.md).
Confirm coverage before deferring a check. Keep focused checks local.

## Outputs

Create:

```text
docs/plans/<initiative>/plan.md
docs/plans/<initiative>/task-<NN>-<short-slug>.md
```

`plan.md` is the work-package manifest. Each `task-*.md` file is one work order.
Follow [plan artifact limits](../../../docs/specs/guide/plans-and-work-orders.md#plan-artifacts):
plan text summaries and links, not committed screenshots or dumps.

## Solution simplicity (KISS)

Choose the simplest solution that fully satisfies current requirements and solves
the stated problem. Keep the design and work orders proportional to that problem.

- Reuse existing patterns, components, and dependencies.
- Avoid speculative abstractions, extra layers, configuration, and dependencies
  for hypothetical future needs.
- Preserve required correctness, security, compatibility, and failure handling.
- If added complexity is necessary, identify the current requirement or concrete
  constraint that needs it. Explain why a simpler approach is insufficient.
- Before handoff, remove unnecessary scope, indirection, and work-order splits.

## Workflow

### 1. Map the change

Run the `/interview-me` assumption check, reusing settled specification choices.
Resolve material blockers before decomposing the affected work. For large
uncertain initiatives, use that skill's decision-mapping reference first.

Identify:

- The required outcomes and acceptance criteria.
- The design boundaries that implementation must preserve.
- Existing models, repositories, services, handlers, clients, stores, and UI.
- Existing tests and end-to-end patterns.
- The dependency order for implementation.

For scheduling, background delivery, or task/session lifecycle changes, use the
[lifecycle evidence checklist](../tdd/references/lifecycle-evidence.md). Keep
its scenario mapping in the current work order's results.

Use `python3 scripts/list-docs.py decisions --text <capability-term> --format paths`
to locate relevant decisions. Stop when the requirements, system design, ADRs,
and code disagree on a material boundary.

Before handoff, prove any mechanism the design depends on that existing code
or tests do not already demonstrate, such as process termination, locking,
platform behavior or an external protocol. Run the smallest temporary
[experiment](../interview-me/SKILL.md) on each target environment you can use.
Record the command, observed result and untested environments in the plan's
Risks, then remove the experiment. If it fails, revise the design first. If it
cannot run now, make it the first scenario of the owning order, with
`"risk":"high"` and `"cadence":"early"`.

### 2. Write `plan.md`

Use this structure:

```markdown
---
created: YYYY-MM-DD
status: draft
requirements:
  - REQ-<SYSTEM>-<CAPABILITY>-001
system_design:
  - ../../specs/<system>/system-design/<capability>.md
legacy_specs: []
---

# Implementation Plan: <Initiative>

## Overview

State the result, the implementation order, and the reason for that order.

## Scope

### In scope

- List the owned outcomes.

### Out of scope

- List explicit exclusions. When publication belongs to a later workflow
  step, write “Publication is deferred to the assigned PR step.” Omit it
  from exclusions. Record any user restriction separately with its scope
  (for example, local-only or draft-only). Silence about PRs adds no restriction.

## Technical approach

Name exact files, symbols, schema changes, contracts, and integration points.
Organize this section by implementation boundary or vertical slice.
Explain why the approach is the simplest sufficient solution.

For a shared provider or adapter path, include a compact compatibility matrix
covering the provider, transport, identity or capability shape, intended
behavior, verification evidence, and unsupported-shape fallback. Shared
implementation does not imply that every provider is supported; state
conditional coverage explicitly.

## ASCII UI preview

Required when rendered UI changes. Follow the preview contract in
`docs/specs/guide/plans-and-work-orders.md`: show labelled views, relevant
states, desktop/phone composition, and structural requirements. Omit for
packages without UI changes.

When approved mocks exist, list each workspace-relative path with the view,
viewport and state it shows, for example `mocks/delete-dialog-phone.png`. Name
any intended difference from the mock. Keep mocks uncommitted in the workspace.

## Tests

Map every relevant acceptance criterion to its unit or integration evidence.
Name the exact test file and method.

## E2E tests

Include this section when the change has user-visible behavior. Map each flow
to the applicable `AC-*` IDs and name the Playwright file and project.

## Work orders

- [ ] [Task 01: <Title>](task-01-<slug>.md)

## Verification results

Pending.

## Risks

- Name concrete delivery or compatibility risks.

## Open questions

Delete this section when it is empty.
```

Do not place complete work-order bodies in `plan.md`.

### 3. Write work orders

Use this structure:

````markdown
---
id: "01-<slug>"
specification_version: 1
title: "<Title>"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-<SYSTEM>-<CAPABILITY>-001
acceptance_criteria:
  - AC-<SYSTEM>-<CAPABILITY>-001.1
system_design:
  - ../../specs/<system>/system-design/<capability>.md
---

# Task 01: <Title>

## Summary

State the implementation outcome in two or three sentences.

## In scope

- List the responsibilities that this work order owns.

## Out of scope

- List adjacent work that this work order does not own.

## Acceptance

- Give one to three concrete implementation conditions.

## ASCII UI preview

For a UI work order, include its relevant view or excerpt from the plan with
the same view label, a link to the full preview, and applicable AC references.
List the approved mock paths this order must match.
Omit for work orders without rendered UI changes.

## Scenarios

Replace this example with one entry per mandatory scenario. List all relevant
repo-relative source and test files in inputs, including untracked files once
created. Exclude reports and progress notes. Use an empty surfaces array only
when nothing visible changes. Keep each block under 64 KiB.

```json
{"version":1,"inputs":["scripts/plan.py"],"scenarios":[{"id":"reload","ac":["AC-<SYSTEM>-<CAPABILITY>-001.1"],"owner":"01-<slug>","setup":"seed one task","action":"reload","expected":"one card","check":"managed Playwright","surfaces":["desktop","phone"]}]}
```

## Verification

List each required scenario with its AC, setup, action, observable effect
and check per [execution and evidence](../../../docs/specs/guide/plans-and-work-orders.md#execution-and-evidence).

```bash
<exact targeted command>
```

## Files likely touched

- `path/to/file`

## Dependencies

Name prior work orders or write `None`.

## Risks

- Name concrete implementation or compatibility risks, or write `None`.

## Parallelism

`sequential`

## Inputs

- Exact requirement and system-design sections, linked by heading.
- `path/to/file.go`: `SymbolName`, and why the implementer needs it.
- `path/to/file_test.go`: `TestName`, the pattern to follow.

## Resume

Replace at handoff with completed work, evidence, remaining work, blockers
and next action. Omit before work starts.

## Results

Pending.
````

### Phased verification scenarios

When authoring scenarios, load the [phased scenario contract](../../../docs/specs/guide/plans-and-work-orders.md#phased-scenarios)
for defaults, external prerequisites, proof kinds and explicit later-gate approvals.
Use the dependency and readiness rules there before handoff.

Each work order must deliver one independently verifiable outcome in one focused
implementation pass. Prefer a narrow end-to-end slice. Split by layer only for
a real dependency or verification boundary, not because files occupy different
directories. Title wording does not determine task boundaries.

For broad migrations that cannot proceed in vertical slices, sequence compatible
expansion, bounded caller migrations, and final removal of the old contract.
If a batch cannot pass independently, keep it with its required integration in
one work order. Add only dependencies that actually block the outcome. Preserve
the exact acceptance IDs, likely files, and verification commands in each work order.

List in Inputs the files and symbols you found while planning, so the
implementer does not repeat the search. Confirm each exists. Name entry points,
callers that must change and the test to extend. Omit general background.

Use `parallel-safe` only when files are disjoint and the tasks share no schema,
migration, generated contract, lockfile, or package configuration. A wave does
not authorize subagents.

### 4. Define verification

Use [package verification](../../../docs/specs/guide/plans-and-work-orders.md#package-verification).
Use [focused verification](../../../VERIFICATION.md). Assign the smallest local
regression and changed-file checks. Identify broad CI jobs and uncovered risks.
Group expensive regressions by package, flags and invalidating inputs.
Use [batch checkpoints](../../../docs/specs/guide/plans-and-work-orders.md#batch-checkpoint) within Implement.
Name the owner and gate. Obtain explicit approval for later gates. Schedule
high-risk checkpoints early. Assign each shared journey once to an integrated
order after its contributors. Avoid repeating full suites across orders.
Group compatible specs in one managed run per project and environment.
When captures are required, enable them in that run's command
(`CAPTURE_PR_ASSETS=1`) so the passing run also produces them. Do not schedule a
separate capture run. Keep each project's captures before the next run, which
[archives earlier assets](../pr/references/screenshot-publication.md).
For repeated local host checks use [checked build reuse](../e2e/references/resource-safety.md).
For Actions changes include workflow syntax and the relevant contract tests.

Every work order needs exact commands. Use repository `make` targets when they
exist. Frontend work in a fresh worktree includes the workspace dependency
installation before the first package command.

Write each verification block so that a user can run the complete block in one
shell. If commands change directories, use one directory change or isolated
subshells.

When implementation is complete, replace `Pending` with every required command
and its result. Include specification and diff gates that run outside the
product test commands.

User-facing behavior needs end-to-end evidence somewhere in the work package.
A low-level work order does not need an artificial browser test.

After implementation and targeted checks pass, run every listed verification
command from its documented working directory. In a multi-command block, root
each command independently with `(cd <dir> && ...)` or an explicit root reset;
never rely on a preceding `cd`. Confirm each referenced path exists and stays
inside the tool or package scope, and that every changed test suite is covered
before marking Results complete. Record actual results, not planned or stale counts.

When an acceptance criterion defines a benchmark bound, keep the plan and work
order `in_progress` until the criterion's benchmark procedure satisfies every
bound. Record measured values and environment caveats; a missed or unmeasured
bound is not acceptance, and an earlier or different benchmark run cannot
substitute for it.

Before marking a new plan package complete, run `git diff --check --
docs/plans/<initiative>` and `git status --short -- docs/plans/<initiative>`;
the status check catches untracked work orders. Confirm every work order names
existing `REQ-*`/`AC-*` IDs and an existing system-design path. Also verify that
every requirement named by a work order is declared by at least one of its
referenced system designs, and that every work-order design is included by the
plan's system-design list. Run the repository's PR-documentation coverage
preflight when one is available; `list-docs` and specification lint alone do
not prove this cross-reference coverage.

Do not add generic QA, review, simplify, security or full verification as work orders.
For [feature analysis](../feature-workflow/references/analysis.md),
identify the highest-risk journey, a plausible failure and expected proof
in the owning order's Verification section. List the affected source, tests
and fixtures in scenario inputs. The checker includes linked requirements
and designs automatically. For nonvisual checks use `"surfaces":[]` and name
the boundary in the check. Reserve surfaces for rendered layouts. Keep
reviewer judgments separate from the implementer's Results.

### 5. End the design turn

For a requested feature package run the [planning check](../feature-workflow/references/analysis.md).
List each required layout and state as a distinct surface key, for example
`phone/overlay` and `phone/resized`. Include a fenced bash or sh command in
Verification. Declare deleted base files under optional `deleted` beside
`inputs`. Keep future files in `inputs`.

Leave the full design package, including requirements, system designs, ADRs,
plan, and work orders, unstaged and uncommitted so the user can review its diff
in the workspace. Do not stage or commit these files unless the user explicitly
asks. Check `git status --short` and include the changed paths in the handoff.

Report the requirement IDs, system designs, plan, work orders, dependency
order, exact checks, and open risks. For UI changes, also render a compact
ASCII preview inline in the final conversation summary; links alone are not
enough. Follow the shared preview contract, including phone composition when
it differs. Then end the turn.

Do not ask for plan approval or a model switch. The user reviews the artifacts
and sends a later explicit implementation request.
