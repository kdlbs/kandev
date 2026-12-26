# Work order 03 validation

## Scenario

`fork-move` for `AC-CI-VERIFY-003.2` exercises an authorized fork review whose
head moves before preparation, during history fetch, or after the review inputs
are prepared. The unchanged-head and unavailable-API controls remain failures.

## Regression proof

The initial test-first run failed four new cases: confirmed movement before
preparation, movement during history fetch, movement after preparation, and an
unavailable current-head lookup. After implementation, the expanded suite
passed all 11 cases. A positive control confirms the unchanged current head
still produces `review_result=ready`.

## Checks

- `/opt/homebrew/bin/python3 .github/scripts/automatic-review-inputs_test.py` —
  passed, 11 tests.
- `/opt/homebrew/bin/python3 .github/scripts/claude-code-review-workflow-contract_test.py`
  — passed, 14 tests.
- `/opt/homebrew/bin/node --test --test-reporter=dot .github/scripts/claude-initial-review.test.cjs`
  — passed; same-repository admission remains unchanged.
- `PATH=/opt/homebrew/bin:/usr/bin:/bin /opt/homebrew/bin/python3 .github/scripts/claude-read-pr-file_test.py`
  — passed, 9 tests. The normalized `PATH` keeps the fixture's `python3` away
  from the untrusted local mise shim.
- `PATH=/opt/homebrew/bin:/usr/bin:/bin PYTHONPATH=/private/tmp/kandev-reviewfirstci-pydeps /opt/homebrew/bin/python3 scripts/check-workflows.py .github/workflows/claude-code-review.yml`
  — passed.
- `/opt/homebrew/bin/python3 .github/scripts/lint-action-pinning_test.py` —
  passed, 9 tests.
- `/bin/bash -n .github/scripts/prepare-pr-review.sh` and `git diff --check` —
  passed.
- The first `automatic-review-inputs_test.py` run inherited the host's
  `BASH_ENV` GitHub shim and failed its six fake-`gh` cases. Rerunning with
  `BASH_ENV`, `GITHUB_REVIEWS_TOKEN` and `GH_PAGER` unset passed all 11 cases;
  the clean run is the recorded result.
- `zizmor .github/workflows/claude-code-review.yml` — exit 14 with its existing
  `dangerous-triggers` finding for `pull_request_target`; the trigger and
  trusted-checkout policy predate this change. The repository-wide scan also
  reports unrelated existing findings.

No hosted fork run or repository setting was changed. The race outcomes are
covered with local Git and API fixtures.

## Enforced posting boundary

Fork review output now goes through `claude-post-pr-review.py`, which validates
the JSON payload, rereads the live PR head, and posts one review pinned to the
prepared head only when it is still current. The adapter's four tests include
movement after preparation with no POST. Automatic input tests (11), the Claude
workflow contract (14), same-repository admission tests (48), and the adapter
tests (4) passed. The action-pinning script passed with 35 workflows and its
test suite passed (9 tests); the actual workflow checker passed.

The fork path no longer gives Claude direct comment or review tools. No hosted
fork run or repository setting was changed. The repository-wide zizmor scan
still returns existing findings; the Claude `dangerous-triggers` finding also
appears unchanged on `HEAD`.

## Review-first candidate marker revalidation

The reviewed PR workflow now records the tested GitHub revision in the
required terminal job step, and the action-pinning workflow passes the actual
pinning linter with all 35 workflow files. The focused Claude review adapter
and workflow checks remain unchanged and pass. `automatic-review-inputs_test.py`
passes 11 tests when the inherited `BASH_ENV` and GitHub token variables are
removed. The first rerun without that cleanup used the host credential shim
and failed its fake `gh` calls; those results are discarded.

Final local revalidation: the automatic input suite passed 11 tests, the
posting adapter passed 4, the Claude workflow contract passed 14, and the
same-repository admission suite passed 48. The actual workflow checker passed
for all changed workflows, and the action-pinning script passed for all 35
workflow files. The review-specific workflow now records the tested candidate
revision in a required step; REST source-head identity remains separate from
that candidate revision evidence.

## Shared CI contract revalidation

After the system design was updated, the fork review path still rejects a
movement between preparation and posting and preserves same-repository
admission. The automatic-input suite passed 11 tests, posting adapter 4,
Claude workflow contract 14, same-repository admission 48, and pinning tests
9. The actual workflow checker passed for `claude-code-review.yml`.
