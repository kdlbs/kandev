# Task 05 trusted gate validation — attempt 17

Candidate: `4852921e10c86d637aa5f5b95e2ffef219358d24+dirty`.

The re-review raised a missing-artifact ambiguity: a workflow-run PR
association may not preserve the source head at review-event time. The
association-only regression first failed because the resolver accepted a
refreshed `HEAD_B` for the live PR. After the fix, the same test requires
manual reconciliation when the event-time artifact is missing.

- `python3 -B .github/scripts/full-ci-gate_test.py -k review_signal_missing_artifact` — RED: failed with `GateError not raised`; GREEN: passed.
- `python3 -B .github/scripts/full-ci-gate_test.py` — 87 tests passed.
- `python3 -B .github/scripts/ci-gates_test.py` — 8 tests passed.
- `python3 -B .github/scripts/lint-action-pinning_test.py` — 11 tests passed.
- `python3 -B .github/scripts/lint-action-pinning.py` — all 36 workflow files passed.
- `python3 scripts/check-workflows.py .github/workflows/full-ci-gate.yml` — passed.
- Focused `zizmor` scan of the gate and signal workflows — no findings.
- Python compilation, `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all`, and `git diff --check` — passed.
- Standalone actionlint 1.7.12 rejects `concurrency.queue: max` in both the
  changed gate and existing `pr-docs.yml`; the repository workflow checker
  filters this known unsupported field, while the gate contract asserts
  `queue: max`.

No hosted experiment or repository setting changed. Disposable X/Y/Z
serialization and public-fork artifact/permission proof remain outstanding.
