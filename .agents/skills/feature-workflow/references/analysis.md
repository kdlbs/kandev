# Analysis

Follow [spec-driven development](../../spec-driven-development/SKILL.md)
with [spec](../../spec/SKILL.md) and [plan](../../plan/SKILL.md). Capture
requirements, system design, the package manifest and work orders together.

Check [local and CI coverage](ci.md) before assigning expensive verification.

For each acceptance criterion, identify the owning scenario, setup, user
action, observable outcome, exact check and required evidence. Name the
most consequential likely failure and a way to expose it. Include affected
viewports and recovery states. Record nonvisual scope explicitly.

For example, after creating a task, reload the board and check for one
persisted card. Cancel another creation and check that no card appears.
Capture the relevant desktop and phone states. A successful API response
alone does not establish either board outcome.

Compare each linked criterion with the requested journey. For example,
unsubmitted draft cancellation cannot prove recovery of a submitted task.
A task-board plan alone is insufficient. Run from the repository root:

```sh
python3 scripts/plan.py handoff "docs/plans/<initiative>" --phase plan --json
```

Replace the placeholder. Require exit zero and `action=ready`. Resolve
errors and rerun before the handoff. Present paths, assumptions, risks and required
[UI mock images](../../../../docs/specs/guide/ui-mocks.md) to the user. Stop at the design checkpoint until a later explicit
implementation request.

This plan gate checks package readiness; it does not certify implementation.
Read `next --json` diagnostics without rewriting dependencies. If a start edge
blocks independent work, ask the original planner to reconsider it through an
authorized existing channel.
