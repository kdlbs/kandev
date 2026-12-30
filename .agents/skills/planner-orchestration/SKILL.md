---
name: planner-orchestration
description: Keep model choice and handoffs user-controlled in one session for features, fixes, reviews and delivery.
---

# Single-Session Orchestration

The user-started primary conversation owns durable artifacts, integration
judgment, and user communication. Platform-provided explorers and other
predefined subagents may continue to serve the harness's normal investigation
workflow. This skill governs planned implementation delegation, not the
platform's general exploration behavior.

## Model Checkpoints

The user selects the model. Stay in the primary conversation by default.
When the user has configured separate workflow sessions, work only in the
session already assigned to your step. No additional workers are implied.

1. **Design checkpoint — strong model.** Use the user's strong model for
   clarification, codebase investigation, requirements, system designs, plans,
   work-order decomposition, and high-risk decisions. Default Codex guidance
   is GPT-5.6 Sol/high.
2. **Design-package handoff.** Once the requirements, system design, plan, and
   work orders are ready, summarize their paths and end the turn. Do not call
   `ask_user_question_kandev` (or an equivalent approval prompt) to ask the
   user to approve the package or switch models. The user reviews the files,
   switches the main session if desired, and sends a later explicit
   implementation request. The files may remain `draft`/`pending`; do not wait
   for a separate approval marker.
3. **Execution checkpoint.** After that explicit request, read the
   work order, mark it `in_progress`, implement with `/tdd`, run its exact
   targeted checks, and mark it `done`. Work sequentially through the plan by
   default. The user, not the harness, chooses the active implementation model.
4. **Escalation checkpoint.** Stop and ask the user to switch back to a stronger
   model before an architectural redesign, a new public contract, a migration or
   persistence boundary, or a high-impact security decision. Record a durable
   decision when the `/record` trigger applies.

Luna/low is appropriate only for clearly mechanical, read-only work such as
short status summaries or simple command-output interpretation. It is not the
default implementation or test model. The active agent must never claim a model
change occurred based on self-identification; use runtime model-usage metadata
when such confirmation is needed.

## Work-Order Workflow

For new packages run `python3 scripts/plan.py validate docs/plans/<initiative>`
at handoff and `python3 scripts/plan.py next docs/plans/<initiative> --json`
before authorized execution and after completion. Requires PyYAML. Review
start and finish blockers, current evidence and the diff before acting.
Resolve reported errors first. For legacy formats inspect the original
references manually and report ambiguity. Never infer numeric dependencies.
Eligibility does not grant authorization. Surface readiness with Kandev
rich output where available.

Feature work still follows `/spec`, `/plan`, and `/spec-driven-development`:

- Store requirements in `docs/specs/<system>/requirements/`.
- Store technical design in `docs/specs/<system>/system-design/`.
- Store `plan.md` and independently actionable sibling work orders in
  `docs/plans/<initiative>/`.
- Follow [execution and evidence](../../../docs/specs/guide/plans-and-work-orders.md#execution-and-evidence)
  for pause, cancellation, resumption and scenario verdicts.
  Use the work-order status as the durable
  execution record. The assigned implementer updates the current work order and
  the plan's status after each completed work order.
- Keep work orders small enough that the same conversation can resume from their
  acceptance criteria, owned files, and exact verification command after a user
  switches model.

Work-order files are a model-switch handoff and, if the user explicitly asks
for subagents, a compact work packet. They must include requirement IDs,
system-design references, scope, dependencies, owned files, acceptance,
verification, and risks. They must not name an agent role or model tier.

When handing work to another agent or session, link the work orders instead of
restating them. Add only authorization, limits and facts they do not contain.
Do not ask it to read the root `AGENTS.md`, which its harness already loads.

## User-Authorized Subagents

Plans may label dependency waves and parallel-safe candidates. That is planning
information only: execute sequentially unless the user explicitly asks to use
subagents after selecting the implementation model.

When the user authorizes subagents:

- Use the platform's native delegation tool, never Kandev task/session MCP APIs.
- Do not recreate project custom-agent files or pin a different worker model.
  The child must use the active model the user selected in the primary session.
- Use `fork_turns: "none"` (or the platform equivalent), not a full-history
  fork. Put the work-order path, owned files, acceptance criteria, exact command,
  and dependencies in the initial prompt.
- Launch only tasks explicitly marked parallel-safe with disjoint files and no
  shared schema, migration, generated contract, lockfile, or package config.
- Tell each child not to spawn further children. Update shared `plan.md` status
  serially in the primary session.
- Confirm model routing from runtime usage metadata, not a model's prose. If it
  does not show the user-selected model, stop the delegation and report it.

If the user does not explicitly authorize delegation, do not infer permission
from a plan's waves or parallelism labels.

The read-only `pr-poller` is a delivery exception, not an implementation
worker. Launch it only after the user explicitly asks to wait for or monitor PR
updates; it reports status to the primary conversation and never remediates,
comments, or spawns children.

## Task-Driven Validation And PR Review

Each work order owns its TDD requirement and exact unit, integration, or E2E
commands. Its completed status and recorded command results are the pre-PR
evidence; do not add a second generic validation pass here.

For an assigned [feature workflow](../feature-workflow/SKILL.md), the
implementer runs the [package check](../feature-workflow/references/evidence-handoff.md)
and supplies current proof. The assigned reviewer runs independent
code review and targeted QA. Only that reviewer can pass Review after fixes.
Otherwise keep local QA, simplification, code review, security review and
broad `/verify` opt-in or tied to an actionable PR/CI finding.

After the PR opens, follow the configured PR reviewers and `/pr-fixup`
for authorized monitoring and remediation. Rerun affected checks after
corrections. Keep the broad audit opt-in.
Treat the OpenCode App as trusted semantic evidence only when `trusted_producer=true` confirms its dedicated producer provenance.

## Guardrails

- Do not treat a plan wave as authorization to launch implementation workers;
  that decision remains with the user. This does not restrict platform-provided
  explorers or other harness-managed investigation agents.
- Do not use Kandev MCP task/session APIs as a worker mechanism. Use them only
  when the user explicitly asks to manage persistent Kandev tasks or sessions.
- Do not create worktrees solely to parallelize plan tasks unless the user has
  explicitly authorized subagents for parallel-safe tasks.
- Do not continue from the design-package handoff automatically or treat
  artifact creation as implementation authorization. Wait for a later explicit
  implementation request; the user controls any model switch between turns.
- Do not replace durable requirements, system designs, plans, work orders,
  tests, or verification with chat-only summaries.

## Continue an authorized package

After authorization use `python3 scripts/plan.py context <package> --json`
for compact navigation. Read the selected work order and its Resume. Reuse
unchanged guidance and proofs. Refresh after relevant changes, interruptions
or blockers. Use `next --json` for full diagnostics and legacy details.
Intersect `eligible` with the requested scope. For a subset repeat `--only ID` for each authorized
order. Check errors and follow `next` before continuing. Keep
`verification_pending` orders open for the [shared check](../../../docs/specs/guide/plans-and-work-orders.md#batch-checkpoint). Check that an active order is
yours. Never start a second session or delegate based on eligibility.
Compare the checkpoint with the checkout and recheck changed inputs.
On resume, reconcile current authority and the package's Decisions with the
order and actual diff. Record authorized criterion changes and checks to repeat
in the shared package; a failing test or changed plan alone does not change a
requirement.
If a prerequisite, review, permission or retry limit blocks one order,
preserve the reason and continue independent authorized work where safe.

On a blocker, record observed proof and a valid Resume checkpoint, then
recompute `python3 scripts/plan.py next <package> --json` across the full
authorized scope. Continue every safe ready order without prompting and do
not reselect blocked work. Treat `diagnostics` as read-only advice; when an
unnecessary `depends_on` edge blocks local work, ask the original planner to
reconsider it through an authorized existing channel. Never rewrite the graph
silently.

For version 1 orders keep one fenced JSON array under Results. Copy the
current digest from next after confirming the declared inputs cover the
entire affected diff. Linked requirements and designs are hashed automatically
except for their frontmatter status.
If proof is stale, reopen the order and uncheck its manifest entry, rerun
the affected checks and record fresh attempts before marking it done.
Never replace a digest on an old result. Use the actual revision. Append attempts in order
starting at 1 per scenario. Include a resolution after a failed attempt.
For every declared viewport inspect actual captures and use the
[UI guide](../qa/references/ui-review.md). Record the same fields as this
example for each viewport. Omit review only for nonvisual scenarios.

```json
[{"id":"reload","attempt":1,"revision":"abc1234","digest":"<current digest>","observed":"One persisted card after refresh","evidence":["run/summary.json"],"sha256":{"run/summary.json":"<report hash>","run/board.png":"<capture hash>"},"verdict":"pass","review":{"desktop":{"capture":"run/board.png","simplicity_verdict":"pass","simplicity":"Reload keeps the board selection without extra steps","visual_verdict":"pass","visual":"The title remains clear without clipping"}}}]
```

Before pausing put one fenced JSON object under Resume with nonempty text
fields `progress`, `files`, `evidence`, `remaining`, `next` and set
`pause_reason` in frontmatter. On resume recheck evidence and authority.
Record lowercase SHA-256 hex for every evidence and capture path in the latest passing result. Use repo-relative files or private files under the [temporary files folder](../../../TOOLING-GUIDANCE.md#temporary-files).
Treat missing, expired or unreviewed captures and uncertain impact as gaps.
For approved Review evidence follow [report-aware closure](../../../docs/specs/guide/plans-and-work-orders.md#report-aware-closure).
Keep the approved report outside the checkout. Preserve the reviewed attempts.
Only mark version 1 done when can_finish is true and the actual evidence
supports each claim. Update the checklist together with status, validate
again and recompute next. Stop when scope is complete or no safe authorized
work remains. Report the first blocker, evidence and next action.

Do not signal Implement completion when the full `handoff --phase implement`
check fails. After an approved review, use the complete approved report with
`handoff --phase delivery`; do not treat `validate` or `next` as completion
proof. A correction requested during Review returns to the assigned reviewer
with fresh evidence. Only that reviewer may approve the correction or close
Review.
