# Task 05 validation, attempt 21

Candidate base: `53e9dccbfb7f8e77467ba3f4b23700da1d642b49` plus local changes.

- Red reproduction: an unrelated label natively skips both `Admit Full CI Request` and its dependent `Full CI Request Admitted` marker. When this run was newer than a successful admitted run, both gate evaluation and evidence collection incorrectly treated the skipped marker as a failed admission.
- Added regressions for native all-skipped unrelated-label runs both before and after a valid request. They preserve the admitted evidence; failed and cancelled admission jobs remain blocking.
- `python3 -B .github/scripts/full-ci-gate_test.py` passed (89 tests); `python3 -B scripts/ci_evidence_test.py` passed (25); `python3 -B .github/scripts/ci-gates_test.py` passed (8); `python3 -B scripts/plan.test.py` passed (43).
- Action pinning tests passed (11) and the validator passed for all 36 workflow files. The changed-workflow checker passed for the three Full CI workflows. Python compilation and `git diff --check` passed.
- Focused local zizmor 1.33.1 with `--min-severity medium` reported no medium-or-higher findings. Its default scan exits nonzero on four low-severity recommendations to use newer self-repository syntax. That syntax is incompatible with the CI-pinned zizmor 1.25.2; the unchanged workflow files passed the pinned 1.25.2 scan in attempt 20.
- Hosted fork artifact transfer, queue ordering, and live enforcement remain unproven and unauthorized.
