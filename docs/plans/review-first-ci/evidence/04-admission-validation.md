# Task 04 admission validation

Revision checked: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The focused admission, event-routing and fork-hold checks passed:

- `node --test .github/scripts/full-ci-admission.test.cjs` — 23 tests.
- `python3 .github/scripts/ci-gates_test.py` — 8 tests.
- `python3 .github/scripts/ci-impact_test.py` — 3 tests.
- `python3 .github/scripts/external-runner-workflow-contract_test.py` — 8 tests.
- `python3 .github/scripts/lint-action-pinning_test.py` — 9 tests.
- `python3 scripts/check-workflows.test.py` — 2 compatibility tests.
- `scripts/check-workflows.py` on the new gate, admission and suite workflows — passed.
- `scripts/check-workflows.py` on all nine changed workflows — passed with actionlint 1.7.12.

The first local validation found four invalid reusable-workflow references and
an actionlint compatibility suppression that hid them. Those references were
replaced with valid `./.github/workflows/...` paths, and the self-reference
suppression was removed. The checker retains only a narrow compatibility
filter for actionlint 1.7.12's unsupported job-level `concurrency.queue` key;
unrelated diagnostics still fail. The actual checker passes the current files
without rewriting copies. No hosted workflow mode or branch protection setting
was changed.

## Review blocker revalidation

Admission history is now queried by exact immutable source head and
`pull_request` event before pagination. Candidate checks bind the run to source
repository ID, branch, PR number, and base identity; empty fork associations
are resolved through the immutable head commit. Refreshed association heads
are not trusted as the run identity. Fixtures cover more than 1,000 unrelated
history records, changed association heads, empty fork associations, and an
unrelated pending workflow with skipped placeholders. `full-ci-admission` now
passes 29 tests; `ci-gates`, `ci-impact`, and external-runner contracts pass 8,
3, and 8 tests respectively.

All reusable workflow calls now use `./.github/workflows/...`; the checker no
longer suppresses invalid self-references. The actual pinning script reports
35 workflows with no violations. The changed-workflow checker and its two
compatibility tests pass without rewriting workflow copies.

## Candidate revision and mode revalidation

Admission now records the candidate merge SHA from the Actions context in the
admitted job's step metadata. Deduplication compares that record with the
current live PR merge SHA, so an active run for the same source head and an
older base does not suppress a new candidate. The tests cover this case and a
completed prior run without revision evidence. The admission suite passes 31
tests. Review-first PR quick-check names are tested independently from legacy
and merge-group names; the gate, suite workflow contracts and actual workflow
checker pass.

Final local revalidation passed 31 admission tests; backend, frontend and E2E
workflow contracts passed 34, 16 and 30 tests. CI gate and impact suites passed
8 and 3, external-runner contracts passed 8, and the workflow checker passed
its 2 compatibility tests. The pinning linter passed all 35 workflow files.
Admission queries remain filtered by immutable head and event before
pagination, with current candidate SHA deduplication.

## Unique association revalidation

Direct PR associations and empty-association commit fallback now use the same
unique attribution rule: one associated PR, matching source repository ID and
branch plus current base repository, ref and SHA. Ambiguous associations do
not admit work or satisfy gate/evidence checks. Refreshed association head
values do not replace immutable run identity. Current results: admission 33
tests, backend workflow contract 34, frontend contract 16, E2E contract 30,
CI gate 8, external-runner 8, and workflow checker 2 compatibility tests; the
actual checker passes for nine affected workflows and pinning passes for all
35 workflows.

## Independent-review correction

The SSO selector now checks both sides of renames and requires the fetched
file count and path metadata to be complete before omitting SSO. A mismatch or
incomplete record selects SSO with an unknown-impact reason. The admission
suite passes 39 tests, including renamed-in/out-of-scope paths, incomplete
rename metadata and changed-file count mismatch. CI gate and impact tests pass
8 and 3; external-runner, frontend and E2E workflow contracts pass 8, 16 and
30; workflow-checker compatibility passes 2. The actual workflow checker
passes for the five admission and reusable-suite workflows. The E2E contract
suite emitted two non-fatal `go: command not found` messages from its local
make fixtures; its 30 assertions passed.
