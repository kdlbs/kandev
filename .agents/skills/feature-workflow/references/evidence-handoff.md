# Evidence handoff

Keep durable implementation results in the existing
[Results and Resume format](../../planner-orchestration/SKILL.md#continue-an-authorized-package).
Use the workflow's handoff channel for a concise pointer. Keep recordings
and raw captures private and out of Git.

## Requirement changes

When an authorized decision changes a criterion, the package owner appends
a dated entry under **Decisions** in the shared plan before handing off.
Record the decision source and authority, affected criterion and scenario
IDs, previous and current expectations, reason and checks to repeat.
Update the linked requirements, design and orders where affected. Keep
earlier results and artifacts under distinct attempt paths. Recheck changed
expectations with fresh evidence.

For a changed scenario with the same ID, append the next numbered attempt
with its resolution. If a decision retires an ID, archive its definition,
attempts and proof together in the private run directory first. Verify the
copy and record its location and hashes in Decisions. Remove the retired
ID from Scenarios and its attempts from Results together. Keep shared proof
in place. Move newly added, unreferenced artifacts out of the checkout.
Preserve coverage for every active criterion and rerun the handoff check.

Include a pointer to the entry in the handoff. A different session may
never have seen the message. Compare the entry with available instructions
and the actual diff. If authority is unclear, clarify before weakening a
check or asking someone to restore a superseded assertion. A failing
test or a changed plan alone cannot authorize a new expectation.

## Implementation check

For a complete feature package replace the example path and comparison
ref with the reviewed scope. Run from the repository root.

```sh
python3 scripts/plan.py handoff docs/plans/verification-handoffs --phase implement --base origin/main --json
```

Require exit zero and `action=complete`. Pass the identity and base to the
reviewer. Reconcile all reported paths. Preserve unrelated edits in place
and use an isolated checkout for a mixed scope. Refresh evidence after any
input or executable permission change. Keep proof in a private run directory.
Retain failures with their hashes. Referenced attempts with sanitized
captures or reports under the package's evidence directory can use PNG,
JPG, WebM, TXT or JSON. Keep executable inputs explicit.

Use `next --only ID` to report partial progress. A partial selection or
legacy order without verified evidence cannot certify the entire package.

## Delivery check

After independent review, append proof for each approved delivery-gated
scenario and update its order to done. Preserve the reviewer's complete
approved JSON report. From the repository root, run:

```sh
python3 scripts/plan.py handoff docs/plans/verification-handoffs --phase delivery --base origin/main --report ~/.cache/kdev-control/runs/example/approved-review.json --json
```

Require exit zero and `action=complete`. The command validates the approved
report, checks that `reviewed_identity` still matches, and verifies every
carried obligation. Appending valid delivery proof changes `delivery_identity`
while keeping the reviewed identity; changes to code, specifications,
scenarios, approvals or reviewed attempts require fresh independent review.

## Handoff template

- **Scope** — package path, work orders, acceptance criteria and scenario IDs.
- **Tested inputs** — base, tested revision, input digests and any staged,
  unstaged or untracked changes. Identify which checkout contains the work.
- **Results** — exact commands or interactions, expected and observed behavior,
  first failures, fixes and rechecks. Link each result to its scenario.
- **Regression protection** — include the [TDD record](../../tdd/SKILL.md#2-green--minimal-code-to-pass)
  or the applicable exemption. Flag missing proof for the reviewer.
- **Experience** — viewport, state, evidence location and separate simplicity
  and visual quality verdicts with user impact, or why neither applies.
- **Review focus** — highest-risk path, exclusions, missing prerequisites
  and the next safe action.

The recipient checks the current checkout against those inputs and opens
the evidence. Regenerate missing, stale or inaccessible proof safely or
mark the affected check blocked. Do not copy private captures into a PR.
Keep the reviewer's verdict separate from implementation Results.
