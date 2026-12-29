# Plans and Work Orders

## Purpose

Plans and work orders are delivery records. They describe how a change moves
the current system toward its requirements and system design.

They are not living product specifications.

## Plan

`docs/plans/<initiative>/plan.md` is the work-package manifest. It contains the
delivery overview, dependency order, risks, verification strategy, and links to
each work order.

A plan references the applicable requirement documents and system designs. It
does not copy their content.

## Work order

Each `task-<NN>-<slug>.md` file is one work order. A work order contains:

- A short outcome summary.
- In-scope responsibilities.
- Explicit exclusions.
- Applicable `REQ-*` and `AC-*` identifiers.
- Applicable system-design paths.
- One to three implementation acceptance conditions.
- Exact verification commands.
- Likely files and dependencies.
- Results after implementation.

Use a separate work order when work has an independent result or verification
boundary. Do not split work only by backend and frontend layers when a vertical
slice can remain functional.

## Plan artifacts

Keep `docs/plans/**` to UTF-8 text, at most 1 MiB (1,048,576 bytes) per
file. Use Markdown summaries and Mermaid source, not images (including SVG),
recordings, archives, binaries or embedded base64. Keep raw logs and traces
in temporary storage or CI artifacts. Retain private proof under
the [temporary files folder](../../../TOOLING-GUIDANCE.md#temporary-files). Stage sanitized captures for publication in
ignored `apps/web/.pr-assets/` and use the [PR skill](../../../.agents/skills/pr/SKILL.md)
to publish native GitHub attachments. Link evidence rather than copying it.

Run `python3 scripts/lint-plan-artifacts.py --staged` to check the index.
The required harness job checks the proposed merge. Untouched legacy files
and deletions pass; move new evidence out of the package before retrying.

## Execution and evidence

Use the exact sibling work-order ID or an explicit relative path to a
sibling initiative's work order. `depends_on` blocks starting until the
predecessor satisfies Implement and remains a prerequisite at each completion
phase. `finishes_after` does not block local start; it gates completion at each
phase. Prefer it when the predecessor is needed only for the finished result.
Versioned orders require evidence from dependencies; legacy-only graphs retain
status/checklist behavior. Waves describe opportunities and never authorize
execution.

For new orders use `specification_version: 1` and the
[scenario template](../../../.agents/skills/plan/SKILL.md#3-write-work-orders).
Declare all relevant repository files in inputs, including files to be
created. Missing inputs block completion. Use a single fenced JSON block
per Scenarios, Results or paused Resume section. See the [result format
and continuation rules](../../../.agents/skills/planner-orchestration/SKILL.md#continue-an-authorized-package).
Legacy orders remain readable with unknown evidence. A versioned order
requires verified prerequisites. The latest passing attempt must provide a
`sha256` map keyed by each evidence and capture path. Use nonempty files
inside the repository or that folder, without symlinks. Validate the selected package again
after updating proof, scope or dependencies.

Assign each required scenario once to the order that can observe the effect.
Record its AC, setup, user action, expected effect and exact check or
inspection procedure. Reuse an existing test that proves the effect. Check
independent readback for writes, the consuming surface for asynchronous
actions and comparable before/after measurements for performance.
For visible changes include the [UI review](../../../.agents/skills/qa/references/ui-review.md)
in that check. This does not require another broad audit.

Start pending work as in_progress. At a handoff or interruption replace
**Resume** with completed changes, evidence, remaining work, blockers and
the next concrete action. Keep in_progress when continuing. For a deliberate
pause use paused with a nonempty `pause_reason` in frontmatter. Resume only
once resolved. For explicitly removed scope use cancelled with a documented
disposition in Results and reconcile affected criteria and dependencies
before closing the package.

In Results, record each scenario's ID, command or steps, revision including
dirty inputs, observed effect, verdict and evidence location. Keep a textual
conclusion even if artifacts expire. Retain failures and explain retries.
After edits invalidate and repeat affected checks. Failed, blocked, unrun
or stale required scenarios prevent done. Check off the matching plan item
only on completion. Review retained criteria before promoting the package.

## Package verification

Group shared checks by the inputs that invalidate them. Use a final version 1
work order per independent journey group. Use a unique integrated scenario ID per package. Its Scenarios block is the shared
verification manifest. No second checklist is needed.

- Lightweight changes use focused checks such as a valid and invalid CLI case
  or a documentation example. Standard changes add the affected integration
  and browser paths. For auth, migrations, data loss, protocols, concurrency
  or a critical assumption, put an early checkpoint in the contributing order
  before other work relies on it. Keep the final journey where applicable.
- Optional scenario fields are `risk` (lightweight, standard by default, high)
  and `cadence` (focused by default, early, integrated). High risk marks the
  early checkpoint, which must pass at Implement. Use standard for the later
  integrated regression. Scheduling never overrides phase or gate approval.
- Example: orders 01-api and 02-form prove their own contracts. Order 03-create
  lists both in `depends_on`, declares the union of their inputs and deletions
  plus fixtures and shared dependencies, and owns one integrated create journey
  with desktop and phone surfaces, AC IDs, owner, phase and blocking gate.
  Exercise submit, persisted readback and recovery once on the integrated
  candidate. Add separate checks only for distinct acceptance risks.
- List every contributor directly. Include shared runtime/configuration files
  wherever they can invalidate results. Keep unrelated checks in separate
  orders. By default an input change invalidates all attempts in its order.
  Shared plan or spec edits can require wider rechecks. Preserve earlier
  attempts. Reopen stale orders and recheck adjacent behavior when needed.
- Local proof can advance eligible work. Keep unfinished obligations visible
  in Resume and use the full phase handoff for approval. A focused pass never
  substitutes for the integrated journey.

Earlier version 1 receipts may predate automatic hashing of the order and
manifest. Plain `validate` recognizes matching historical receipts and reports
`historical_receipts` without authorizing execution. On resume reopen only the
affected orders, retain the history and record new attempts. Never copy a
new digest onto old proof. Archived plans need no bulk rewrite.

## Batch checkpoint

For a version 1 `in_progress` order with coding complete, keep its checkbox
open and add `"code_complete": true` to the existing Resume JSON alongside
progress, files, evidence, remaining and next. Identify the unrun checks and
compatible orders. Remove the flag when coding resumes. Never record a pass
for a scheduled command.

`plan.py next` and `context` list eligible checkpoints in `verification_pending`.
They prefer independent coding, then return to the pending group. Run compatible
checks together and attach actual proof per scenario before closing each order.
Only unattempted, non-early Implement checks with present inputs qualify.
Failed or stale proof needs attention first. No start dependency, approval,
phase deadline or full handoff requirement changes.

## Focused receipts

Follow [focused verification](../../../VERIFICATION.md) for phase selection.
Prefer ordinary order receipts unless several focused local Implement checks
have demonstrably disjoint dependencies. Each participating scenario can list
`private_inputs`, a nonempty subset of canonical paths from the order's
`inputs` used only by that scenario. For example, two checks can each name
their own fixture. Never include a shared helper, runtime or configuration.
Review the dependency split before using it. If unsure, omit the field.

For a new attempt use the scenario's `digest` from `plan.py context` when
present, otherwise use `focus.digest`. Only opted-in checks exclude the
other participants' private paths. All declarations, shared inputs, linked
specs and workflow documents still count. Missing inputs block execution.
Early, integrated, external and CI-linked checks retain full scope. Review
and Delivery identities always bind the full order. Never relabel prior proof.

## Phased scenarios

Keep product behavior in requirements and phase-specific verification in
work-order scenarios. A scenario has an `owner` and these optional fields:

| Field | Values and defaults |
| --- | --- |
| `phase` | `implement`, `review` or `delivery`; default `implement` |
| `prerequisites` | Required resource or environment names; external checks need at least one |
| `blocking_gate` | `implement`, `review` or `delivery`; default `implement`, and not earlier than `phase` |
| `verification_kind` | `local`, `simulated`, `independent_qa`, `hosted`, `staging` or `device`; default `local` |
| `approval` | Required when `phase` or `blocking_gate` is later than `implement`; exact fields `approved_by`, `rationale`, `scope`, with scope equal to the gate |

Omitting phase metadata preserves the strict Implement gate for version 1.
Identify unavailable external prerequisites early. Do not silently defer or
waive a check, request credentials, or treat a failed result as a pass. A
passing attempt for hosted, staging or device proof records a matching
`proof_kind`; local or simulated evidence cannot satisfy those checks.

Plan inspection is read-only. `validate`, `next --json` and
`handoff --phase plan --json` expose diagnostics; `next --json` also separates
implementation, review and delivery readiness. Neither `next` nor `validate`
certifies Implement. Require the complete `handoff --phase implement` check.

When blocked, retain observed evidence and a Resume checkpoint, inspect
`python3 scripts/plan.py next <package> --json` across the authorized package,
and continue every safe independent ready order. Do not repeatedly select
blocked work or silently change its dependencies. Ask the original planner
through an authorized existing channel when a diagnostic suggests
`finishes_after` could permit local progress.

## Report-aware closure

After independent approval, use the saved **approved output** with the
original base. Keep review-only evidence in the report. Leave a nonempty
Results reference or an empty JSON array for orders without local attempts.

```bash
python3 scripts/plan.py next "$package" --base "$base" --report "$approved" --json
```

Append any approved delivery proofs without changing the reviewed attempts.
Use the same flags for validation and context. Only when `can_finish` is true
and the evidence supports closure, check the manifest and mark the order done.
Then require `handoff --phase delivery` with that base and approval.

When a predecessor relies on independent proof or later gates, also pass
`--dependency-report <package-folder> <original-merge-base> <approved-file>`
to inspection, handoff and review commands. Repeat in dependency order.
The predecessor's inputs, reviewed attempts and report are revalidated
against its own manifest. Checked boxes alone cannot prove delivery.

## ASCII UI previews

When a feature or fix package creates or changes rendered UI, include an
**ASCII UI preview** section in `plan.md` and each work order that changes UI.
Backend-only work orders do not need one. For a small copy or control change,
show only the affected row or region; do not redraw an unrelated page.

- Give each view a stable label, such as `UI-01: Recipient selector`, and name
  its entry point and state. Use fenced `text` blocks with ASCII characters.
- Show the proposed control order, grouping, hierarchy, primary action, and
  navigation. Annotate fixed versus scrolling regions outside the drawing.
- Show before/after views when a fix or rearrangement depends on the difference.
  Only label a view as current behavior when source or rendered evidence supports it.
- Include desktop and phone compositions when they differ. For shared
  composition, one preview with explicit mobile behavior notes is sufficient.
  Follow `/mobile-parity`; shrinking the desktop drawing is not a phone design.
- Show changed empty, error, disabled, loading, or expanded states when they
  materially affect the requested interaction. Do not add unrelated states.
- State which structural choices are requirements and which details are
  illustrative. ASCII spacing is not a pixel specification. Use existing UI
  primitives and design tokens, and keep user-facing copy localized.
- Map the preview to the applicable `AC-*` criteria and targeted rendered checks.
  Drawings supplement behavior, accessibility, and responsive requirements;
  they do not replace them or prove the implementation works.

The plan owns the combined preview. Each UI work order includes its relevant
view or excerpt with the same label and a link to the plan. This keeps the
implementation packet usable without conversation history. If the design
changes, update both copies and the affected criteria together. A preview must
not silently contradict its requirement or system design.

In the conversation's final design-package summary, render a compact version
of the proposed UI inline, including a distinct phone view when needed. Link
the complete preview and identify material assumptions. File links alone do
not provide the requested visual review. A sketch does not add an approval
checkpoint or authorize implementation or delegation.

Implementers read the assigned preview before changing UI and compare the
rendered result against its structural requirements during the work order's
existing verification. Record any unresolved difference or update the package
when the user's direction changes; do not silently drift from the reviewed UI.

## Verification

Every work order owns the verification that proves its implementation result.
Use unit, integration, or end-to-end tests at the appropriate boundary.

A user-facing requirement needs end-to-end evidence somewhere in the work
package. A low-level work order does not need an artificial browser test.

Reference acceptance-criterion IDs from tests when that reference improves
traceability.
