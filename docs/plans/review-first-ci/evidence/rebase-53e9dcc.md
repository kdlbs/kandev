# CI redesign rebase verification

Candidate: `53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty`.

The upstream worktree test now uses an isolated repository. The prior browser
fixture edits are not part of this change. The SSO conflict was resolved by
keeping both path sets and the upstream order 05 matrix and E2E fixture.
The initial admission run failed two assertions that classified `apps/web`
as irrelevant. Both selectors now follow the merged workflow and the rename
test uses a genuinely unrelated documentation path.

From repository root, the following local checks passed:

- `node --test .github/scripts/{full-ci-admission,pr-docs,pr-docs-git,claude-initial-review}.test.cjs`
  (207). After switching reusable calls to the repository's `./` syntax,
  `node --test .github/scripts/full-ci-admission.test.cjs` passed all 39.
- `python3 -B .github/scripts/pr-docs-workflow-contract_test.py` (8);
  direct invocation replaced an empty discovery selection. PR publication
  and exception/group ordering were checked separately.
- `python3 -B .github/scripts/automatic-review-inputs_test.py` (11),
  `python3 -B .github/scripts/claude-code-review-workflow-contract_test.py` (14),
  `python3 -B .github/scripts/claude-post-pr-review_test.py` (4).
  Moved-head suppression remains distinct from real preparation failures.
- `python3 -B .github/scripts/ci-gates_test.py` (8), including the regression
  for skipped label runs claiming automatic required check names. The check
  failed before conditional job names were applied.
- `python3 -B .github/scripts/ci-impact_test.py` (3),
  `python3 -B .github/scripts/external-runner-workflow-contract_test.py` (8),
  `python3 -B .github/scripts/e2e-tests-workflow-contract_test.py` (30),
  `python3 -B .github/scripts/frontend-tests-workflow-contract_test.py` (16),
  `python3 -B .github/scripts/sso_test_results_test.py` (42).
- `python3 -B .github/scripts/full-ci-gate_test.py` (87). The local contract
  retains exact-head proof, an event-time review locator and manual holds.
- `python3 -B scripts/check-workflows.test.py` (6),
  `python3 -B .github/scripts/lint-action-pinning_test.py` (11),
  `python3 -B .github/scripts/lint-action-pinning.py` (36 workflows).
- `python3 -B scripts/check-workflows.py .github/workflows/{full-ci,full-ci-gate,full-ci-review-signal,backend-tests,frontend-tests,e2e-tests,sso-account-lifecycle-validation,pr-docs,claude-code-review,architecture-lint,lint-action-pinning,lint-harness-files}.yml`
  with actionlint 1.7.12. `zizmor .github/workflows/{full-ci,full-ci-gate,full-ci-review-signal}.yml`
  passed with 1.25.2 after normalizing the unsupported `$/` spelling.
- `python3 -B scripts/plan.test.py` (43), `python3 -B scripts/ci_evidence_test.py`
  (21), `env -u BASH_ENV bash scripts/pr-state.test.sh` and
  `env -u BASH_ENV PR_AWAIT_NO_TIMEOUT=1 bash scripts/pr-await.test.sh`.
  Review fixes are grouped before requesting a run. A held fork needs a
  maintainer; recovered sibling evidence remains scoped to the same run.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.test.py`,
  `python3 scripts/lint-spec-files.py --all` and `git diff --check`.

`zizmor .github/workflows` exited 14 with two informational, three low and
seven high findings outside the three new workflows. It is not a passing
repository-wide scan. No live activation, PR, fork or repository was created
for these checks. Live PR evidence belongs to the follow-up plan.
