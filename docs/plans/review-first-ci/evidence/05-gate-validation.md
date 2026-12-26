# Task 05 gate validation

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

- `python3 .github/scripts/full-ci-gate_test.py` — 13 tests passed.
- `python3 .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 scripts/check-workflows.py .github/workflows/full-ci-gate.yml` — passed.
- `git diff --check` — passed.

The contract fixtures verify that an old completion cannot pass a moved head,
required evidence must be affirmative and complete, and synthetic candidates
need their own proof. The workflow retains a metadata-only publisher and does
not execute pull request code with status-write credentials.

The full workflow security scan is recorded in
[`04-admission-validation.md`](04-admission-validation.md). The invalid
reusable-workflow references were corrected before the final scan.
No live status publisher or ruleset was changed.

## Review blocker revalidation

The gate queries PR workflow history by source-head SHA and repository ID,
and matches each REST job's `head_sha` to that immutable source head. It
verifies the tested merge SHA through a separate successful workflow step
named `Verify tested revision <github.sha>`.
It ignores verified non-admissions with skipped markers, requires the
distinct `Full CI Request Admitted` marker, and includes backend, frontend,
E2E, architecture, pinning, and harness checks in the trusted quick inventory.
Cleanup preserves a live current-head run and only cancels an older run bound
to the same PR and source repository. The production-shaped gate suite passes
20 tests, including no-op placeholders after both passing and failed sets.

The workflow checker passed on `full-ci.yml` and `full-ci-gate.yml`; pinning
and whitespace checks passed. No live status publisher or ruleset was changed.

## REST source identity and tested revision

Pull-request run and job `head_sha` values are matched to the immutable source
head and source repository ID. The gate reads a separate successful
`Verify tested revision <github.sha>` step and compares its value with the
current PR merge SHA. Checked-out test jobs validate `git rev-parse HEAD`
against that GitHub revision; candidate-verdict jobs record the same runtime
revision. Old-base results with the same source head are ignored, including
for Full CI evidence. Admission and suite markers use the same revision rule.

Review-first PR mode requires `Backend quick checks`, `Frontend quick checks`,
and `E2E quick checks` plus the three common gates. Legacy PR mode and merge
groups keep their original terminal names. The gate suite passes 25 tests,
including actual workflow-name assertions, missing/stale revision evidence,
same-head base movement, and a live current-head run surviving cleanup. The
admission suite passes 31; all nine affected workflows pass the actual
workflow checker, and the pinning linter passes for all 35 workflows.

## Base refresh and status-writer revalidation

When main advances without moving the PR source head, the gate rejects quick
checks that verified the previous merge revision and directs the contributor
to refresh the PR branch, wait for six current quick checks, then re-add the
request label. A fixture confirms fresh quick and full evidence passes after
the branch refresh. The publisher resolves the live target SHA before its
non-cancelling SHA-keyed concurrency group; an old writer that sees a moved
head publishes no status. A same-head positive control confirms publication
still occurs. Direct and empty-fallback multi-PR associations fail closed in
the gate and manual reconciliation path. The gate suite passes 35 tests, the
admission suite 33, and the CI gate suite 8. The actual workflow checker
passes on the nine affected workflows; pinning passes for all 35.

## Independent-review correction

The gate now binds each run to the active repository workflow ID as well as
its expected path, source identity and tested SHA. The latest applicable
quick/full run is authoritative: a missing, failed or cancelled newer result
cannot fall through to older green evidence; explicit skipped Full CI
admissions remain non-admissions. Full CI requires the reusable suite calls,
their candidate-verified child verdict jobs, and all three parent terminal
gates. The gate independently compares changed-file metadata with the PR's
`changed_files` count, includes both names for renames, and requires a
successful backend selector verdict before accepting an SSO skip.

The gate suite passes 49 tests, including wrong workflow IDs, missing/failed/
stale child verdicts, applicable SSO, incomplete SSO path evidence, failed
quick runs, and cancelled Full CI runs after older successful evidence.
`ci-gates_test.py` passes 8 tests and the actual checker passes for
`full-ci-gate.yml`. No hosted settings or rulesets were changed.
`zizmor` reports no findings for `full-ci.yml` and `full-ci-gate.yml`.
The required repository-wide scan exits 14 on existing findings in other
workflows; the prior baseline comparison records no newly introduced finding.

## Re-review correction

The gate no longer expects standalone REST job rows for reusable-workflow
calls. It validates the exact allowlisted `referenced_workflows` inventory,
requires each executed child workflow definition SHA to equal the tested
candidate SHA, and checks its qualified child verdict plus the parent terminal
gate. Unknown or incomplete changed-file impact requires a successful SSO
child verdict; SSO may be omitted only when complete file metadata proves the
paths irrelevant and the backend selector step succeeds.

The initial focused regressions reproduced the false missing-suite error for
expanded reusable-workflow jobs, acceptance of missing or stale child
definition references, and rejection of successful SSO evidence when file
metadata was incomplete. After the fixes, the Full CI gate suite passes 53
tests, CI gate tests pass 8, `check-workflows.py` passes on
`full-ci-gate.yml`, Python compilation passes, and `git diff --check` passes.
No live workflow settings, publishers, or rulesets were changed.
