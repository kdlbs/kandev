---
name: spec-driven-development
description: For features or behavior-changing fixes, write specs, plan and work orders. Stop before coding.
---

# Spec-Driven Development

Use this workflow for non-trivial features and behavior-changing fixes. The
user-started primary conversation performs every phase by default. Subagents
require explicit user authorization.

Apply [focused verification](../../../VERIFICATION.md) across work orders.
Group shared QA at integration and keep approved CI obligations visible.

## Core flow

```text
Intent -> Requirements -> System design -> Plan + work orders -> Design-package handoff -> Explicit implementation request -> TDD implementation -> PR review -> Report
```

Do not replace durable artifacts with chat-only notes. Do not skip from intent
to code unless the user explicitly opts out.

## Prompt-precedence gate

Before you edit production or permanent test files, make sure that one condition
is true:

1. A prior design turn produced the requirements, system design, plan, and
   current work order. The user now explicitly asks to implement them.
2. The request references existing reviewed specifications, a plan, and the
   current work order.
3. The assigned workflow step prompt explicitly states that the user approved
   this task's existing design package, and the package and current work order
   exist.
4. The user explicitly says to skip specification, plan, and work-order
   creation.

Workflow envelopes, phase labels, model names, plan status, TDD lists,
verification commands, and generic implementation prompts do not satisfy this
gate on their own.

If no condition is true, create or update the design package. Record any partial
implementation as continuation context. Stop at the design-package handoff.

When the user asks for feature planning, complete the full design package before
you return control. Stop after requirements only when the user requests a
requirements review or a material question blocks safe design.

## Phase 0: Track the work

Keep a visible task list:

1. Clarify intent.
2. Create or update requirements.
3. Create or update the system design.
4. Create the plan and work orders.
5. End the design turn.
6. Execute work orders with TDD after an explicit implementation request.
7. Open the PR, address valid findings, record changes, and report.

When task-plan MCP tools are available, use the Kandev task plan for live phase
progress and update it after each completed design phase. Keep
`docs/plans/<initiative>/plan.md` and its work orders as the durable
implementation package; neither plan replaces the other.

## Phases 1 to 4: Design

Run the `/interview-me` assumption check before drafting the package. Reuse
confirmed choices across phases; ask only about material unresolved decisions.
For large uncertain initiatives, use its optional decision-mapping reference
before creating detailed work orders. Continue the package once blockers resolve.

Apply the [solution simplicity (KISS) rules](../plan/SKILL.md#solution-simplicity-kiss)
throughout requirements, system design, and work-order decomposition.

Run the `/spec` ownership gate before you choose paths. Search adjacent systems
for the same capability. Choose the owner from the durable contract, not from
backend or frontend implementation layers. If a feature has a UI, include its
observable UI outcomes and frontend design in the feature owner's artifacts.
Create a separate UI artifact only for an independent reusable UI contract.

Create or update:

- `docs/specs/<system>/requirements/<capability>.md` through `/spec`.
- `docs/specs/<system>/system-design/<capability>.md` through `/spec`.
- `docs/plans/<initiative>/plan.md` through `/plan`.
- `docs/plans/<initiative>/task-<NN>-<short-slug>.md` through `/plan`.

During migration, use a legacy specification only when no new requirement or
system design replaces it.

Requirements define stable `REQ-*` and `AC-*` IDs. System designs map technical
behavior to those IDs. Plans define delivery order. Work orders define one
implementation result and its verification.

Keep one vertical requirement/design pair for one cohesive outcome. Work orders
can separate implementation boundaries after the specification has one owner.

Each work order must contain:

- Frontmatter with `id`, `title`, `status`, `wave`, `depends_on`, `plan`,
  `requirements`, `acceptance_criteria`, and `system_design`.
- A summary, scope, and exclusions.
- One to three implementation acceptance conditions.
- Exact targeted verification commands.
- Specific likely files, dependencies, and risks.

Work orders do not name a worker role or model tier. Waves can identify
parallel-safe candidates. They do not authorize subagents.

For rendered UI changes, include image mocks in the plan and relevant UI
work orders through `/plan`. Follow the shared contract in
`docs/specs/guide/ui-mocks.md`.

## Design-package handoff

Before implementation, report:

- Requirement documents and IDs.
- System-design paths.
- The plan and work-order paths.
- Dependency order and exact verification commands.
- Open risks and exclusions.
- For UI changes, the rendered mock images, with before and after for existing
  UI and a distinct phone view when composition differs.

Then end the turn. Do not ask the user to approve the package or switch models.
The user reviews the files and sends a later implementation request.

Recommended Codex route:

- GPT-5.6 Sol/high for intent, investigation, specifications, plans, and
  high-risk design.
- GPT-5.6 Terra/medium for implementation, TDD, and integration.
- GPT-5.6 Luna/low for short and mechanical read-only work.

The user controls model selection. Do not infer a model change from prose.

## Phase 5: Execute work orders

Follow [authorized continuation](../planner-orchestration/SKILL.md#continue-an-authorized-package) after each order, including after interruptions. Keep review and publishing boundaries intact.

For each work order, in dependency order:

Follow [execution and evidence](../../../docs/specs/guide/plans-and-work-orders.md#execution-and-evidence).
Read Resume and inspect the current diff before continuing. Save a fresh
checkpoint before interruption. Include the shared UI review for rendered
changes. Require current results for every owned scenario before step 5.

1. Read the relevant work order, requirements, design, plan and scoped
   `AGENTS.md`. Reuse unchanged sections already in context. Load shared
   journeys at their scheduled order. Run risky prerequisites early.
2. Change only that work order to `in_progress`.
3. Implement with `/tdd`. Use `/e2e` and `/mobile-parity` when applicable.
4. For related expensive checks, [checkpoint the coding work](../../../docs/specs/guide/plans-and-work-orders.md#batch-checkpoint)
   and continue independent items. Run the exact targeted checks for the group
   on stable inputs before closing any order that needs them.
5. Mark only a verified order with no open dependencies or evidence gaps
   `done`. Keep approved later obligations in Resume and continue eligible work.
6. After every linked work order passes, verify the implementation still matches
   each paired requirement and system design. If it does, promote each paired
   draft requirement to `active` and each paired draft system design to `current`,
   then change the plan to `implemented`. Record spec lifecycle in spec
   frontmatter and delivery status in plans and work orders;
   `docs/specs/INDEX.md` is a static entry page, not a per-spec delivery catalog.
   Update a system README only when its boundary or migration record changed. If
   implementation diverged or an open design issue remains, do not promote
   unresolved draft specs or mark the plan implemented; report the mismatch.

If the user authorizes subagents, launch only parallel-safe work orders in the
requested wave. Use native delegation with no full-history fork. Give each
child the work-order path, owned files, dependencies, and exact command.

If work needs a new architecture, public contract, persistence boundary, or
high-impact security decision, stop and request a strong-model design pass. Use
`/record` for a durable decision.

For an assigned implementation phase, finish with the
[evidence handoff](../feature-workflow/references/evidence-handoff.md).
If independent review is configured, wait for the reviewer's verdict
before delivery. A completed plan alone cannot pass Review.

When a required check is blocked, keep its order in progress, record observed
proof and a Resume checkpoint, recompute `plan.py next docs/plans/<initiative> --json` for
the whole authorized scope, and continue every safe independent ready order
without prompting. Do not select blocked work again. If diagnostics identify
an unnecessary start dependency, ask the original planner through an
authorized existing channel; do not rewrite the graph silently. On resume,
reconcile the current instructions and diff with the package Decisions. Record
authorized criterion changes and repeat checks there; a failing test alone
does not authorize a new expectation. A failed
`handoff --phase implement` cannot pass Implement or signal step completion.
During Review, return corrections and fresh evidence to the assigned reviewer;
the implementer cannot approve them. After approval, delivery requires the
`handoff --phase delivery` check with the complete approved report.

## Phase 6: Open the PR

After all work-order checks pass, confirm explicit user authorization for
`/commit`, `/push`, or `/pr`. Request only missing permissions.
Do not repeat a completed Review or add generic local gates during delivery.

Follow [feature delivery](../feature-workflow/references/delivery.md) when
assigned. Use `/pr-fixup` for authorized monitoring and remediation.
Run the affected work-order checks after a correction.

## Stop conditions

Stop the affected order and preserve its blocker after three focused failed
attempts. Continue other safe authorized orders. Ask the user when specs and
code disagree, implementation needs a material new design, or a model
escalation is necessary.

## Final report

Report requirement IDs, system-design and plan paths, work-order statuses,
model checkpoints, changed files, commands and results, user-authorized
subagents, PR-review evidence, and known risks.
