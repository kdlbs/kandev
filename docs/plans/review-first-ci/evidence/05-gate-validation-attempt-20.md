# Task 05 validation, attempt 20

Candidate base: `53e9dccbfb7f8e77467ba3f4b23700da1d642b49` plus local changes.

- Red reproduction: the newer failed admission with a skipped dependent marker incorrectly returned the older successful Full CI result.
- `python3 -B .github/scripts/full-ci-gate_test.py` passed (88 tests), including failed-admission blocking and successful no-op fallback.
- `python3 -B .github/scripts/ci-gates_test.py` passed (8 tests).
- `python3 -B .github/scripts/lint-action-pinning_test.py` passed (11 tests); the actual pinning validator passed for all 36 workflow files.
- The changed-workflow checker passed for `full-ci.yml`, `full-ci-gate.yml`, and `full-ci-review-signal.yml`.
- The CI-pinned `zizmor 1.25.2` scan passed all three Full CI workflows with no findings. Its verified release asset SHA-256 was `624ef0e09521aecd862126be0f6d7754669af2646750d68ac48a114be33c3146`.
- A separate local `zizmor 1.33.1` run recommends newer `$/` self-repository syntax; that syntax is not accepted by the CI-pinned scanner, so the workflow retains the compatible `./.github/workflows/...` form.
- Hosted fork artifact transfer, queue ordering, and live enforcement remain unproven and unauthorized.
