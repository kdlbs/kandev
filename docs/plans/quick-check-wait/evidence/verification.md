# Quick-check waiter verification

Local checks on 2026-12-26 used GitHub fixtures. No labels or hosted runs were requested.

- `bash scripts/pr-await.test.sh` passed. Six matching successful jobs produced quick feedback while the default wait still required the full gate. Missing and wrong-workflow jobs remained pending. Skips, failures, approval holds and the post-ready registration window prevented early success.
- `bash scripts/pr-state.test.sh` passed. A missing pinned gate stayed pending. A successful Actions status was accepted in the fixture. A different creator and a same-name check run failed policy verification.
- `python3 .github/scripts/lint-harness-files.py --all` passed.
- A read-only zero-minute quick wait for PR #6259 at 9cd83bc775ef returned exit 2 with six jobs pending and a known required-status policy. This exercises the live pending path only. It does not establish a successful hosted gate.
