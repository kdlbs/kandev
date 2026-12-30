# Implementation

Confirm authorization for the reviewed scope. Read the work orders, current
diff and any Resume checkpoint. Follow [spec-driven development](../../spec-driven-development/SKILL.md)
and [TDD](../../tdd/SKILL.md) in dependency order. Before editing production
code, apply the test-value gate. Group expensive failing cases by shared
inputs and preserve the first failure. Use the [batch checkpoint](../../../../docs/specs/guide/plans-and-work-orders.md#batch-checkpoint)
to continue independent coding before the grouped green run.

Use `python3 scripts/plan.py context <package> --json` for navigation.
Read the selected order, applicable criteria and missing guidance. Reuse
unchanged sections already in context. Start searches with scoped paths,
file names or counts. Open only relevant line ranges. Keep verbose command
output in private logs, preserve exit status and inspect failures selectively.
Use the [Go queue budget](ci.md#local-go-queue-budget) for contention.
Wait for active builds and reuse outputs only after checking their inputs.
Refresh context on a change of scope, blocker or interruption. Avoid polling,
repeated package validation and broad audits after every local edit.

Use the selected scenario's advisory `evidence` field on resume. Inspect
`current` results before reuse. Run `missing` checks by their assigned gate.
Resolve `refresh` gaps and rerun invalidated checks. A changed order digest
invalidates every result bound to it. For explicitly independent scenarios
use the [scoped digest](../../../../docs/specs/guide/plans-and-work-orders.md#focused-receipts). Never skip mandatory checks, independent
review or the final handoff based on this hint.

Before a costly integrated run, reproduce the failure with a focused test
and check related paths sharing the same state or decision. For timing bugs,
vary event order, partial loads, local edits and delayed replies. Check other
writers and readers, including compact responses and recovery. Fix related
in-scope failures together, then run the required journeys on stable inputs.

For changed GitHub Actions workflows run `python3 scripts/check-workflows.py`
with the changed YAML paths before the expensive checks. Run the corresponding
`.github/scripts/*-workflow-contract_test.py` tests in a trusted environment.
Record missing actionlint coverage. Syntax checks alone cannot prove behavior.
Batch compatible browser specs by project and environment. Follow
[resource safety](../../e2e/references/resource-safety.md) for checked reuse.

Keep captures outside the package and summarize results per
[plan artifact limits](../../../../docs/specs/guide/plans-and-work-orders.md#plan-artifacts).
Before expensive checks or final evidence, [format task-owned inputs](evidence-handoff.md#formatting-before-evidence).
Include new tests and helpers. After formatting, refresh any affected
generated or embedded artifacts before capturing proof or hashing inputs.
Repeat after relevant edits.

Use [bounded waits](evidence-handoff.md#waiting-for-verification) for long checks.

1. Run the exact checks due at Implement. Run cheap checks and high-risk
   prerequisites early. Before handoff prove the affected build or runnable
   path once. Reuse passing checks with equivalent coverage. For guidance
   or non-executable changes run relevant validation instead. Leave approved
   Review journeys and Delivery checks to their owners. For nonvisual changes, prove behavior
   at the affected boundary. For CLI changes check command output, exit
   status and side effects in isolation. For rendered proof due now use
   [E2E](../../e2e/SKILL.md) and [isolated controls](../../control-kandev/SKILL.md)
   to prove the outcome in the running app. Check persistence or recovery
   where applicable. Stop disposable instances after use.
2. When rendered proof is due now, capture it and check usability at the
   rendered journey. The initial reviewer owns full design QA. Apply the [UI guide](../../qa/references/ui-review.md) to affected desktop
   and phone views. Record simplicity and visual quality separately or explain
   why neither applies.
3. Keep the first failure. Fix authorized issues and repeat failed and
   adjacent checks. Follow [recovery and retry limits](../../qa/references/ui-review.md#select-and-recheck).
   On a blocker, record observed proof and a Resume checkpoint, recompute
   `plan.py next <package> --json` across the authorized scope, and continue
   every safe independent ready order without prompting. Do not reselect
   blocked work or rewrite dependencies. Ask the original planner through an
   authorized existing channel when diagnostics identify an unnecessary
   start dependency. Finish independent checks even if one remains blocked.
4. Include new helpers and fixtures in the inputs. Update Results and the
   manifest. Mark only verified orders `done` and check their manifest items.
   For incomplete work, leave its item unchecked, record the blocker and next
   safe action in Resume, and stop that order without signaling completion.
   Continue other safe authorized ready orders.
5. Immediately before handing off the versioned package, run the full
   [implementation check](evidence-handoff.md#implementation-check).
   Include `--check-format` in trusted implementation environments.
   Require exit zero and `action=complete`. Neither `validate` nor `next`
   proves completion. If the check fails, keep Implement open. Include
   the command, action, base and identity in a successful handoff.
   When a later step owns publication, say it is deferred to that step.
   Pass on explicit user limits separately. An uncommitted candidate or
   unrun hosted CI describes current state only.

## Asking the initial agent

Use when the assigned step authorizes messages to the task's initial session.
Ask instead of guessing when the plan is unclear or contradicts the code, the
design cannot work, a design, UX, data or security choice is not covered, or
the same problem survives two attempts. First check that the plan and code do
not already answer it.

- **Implementer:** find the oldest session with `list_task_sessions_kandev` and
  send one `message_task_kandev` with the question, evidence, attempts, options,
  recommendation and your session ID. Continue independent work. Otherwise end
  the turn without signaling and resume on the reply. After two replies without
  a resolution, report the question to the user.
- **Initial agent:** check the evidence against the code, then reply to that
  session with one decision and its reason. Record a design change under
  [Decisions](evidence-handoff.md#requirement-changes) and update the affected
  orders. Do not edit product code or advance the step. Ask the user before
  changing scope, requirements or permissions.

## Repairs and corrections

Own repairs to blocked builds and QA environments. Independently inspect
any [reviewer patch](review.md#localized-corrections) against its base and
exercise the affected behavior on the integrated candidate. Reject stale
or unsafe edits and report why. Return the patch verdict and proof with
the tested identity. Combine accepted patches, behavior fixes, quick-check
failures and external feedback. Refresh affected and invalidated evidence
once on stable inputs, preserving earlier attempts and valid results. If authorized
to update the open PR during Review, use normal hooks, push one batch and
report the verified new head. Never race a reviewer editing the checkout.
Reproduce review findings first. Add regression coverage when appropriate
and refresh affected evidence. Follow the [correction wait](../../pr-fixup/references/waiting.md#correction-wait)
for assigned CI. As soon as the reviewer can recheck, explicitly reply to
the requesting session when authorized. Identify the tested candidate by
verified remote SHA after a push, or by local identity and tested inputs
for unpublished changes. Include proof and name the owner of pending checks.
If blocked before recheck, send the blocker and next action immediately.

If you retain checks after that reply, send the requesting session the final
results for that candidate or the blocker and next action before yielding.
For a transfer, confirm the new owner has accepted the outstanding checks
and tell the requester who took over. Confirm message acceptance. Yield
without advancing Review. For Delivery corrections use [renewal](renewal.md).
