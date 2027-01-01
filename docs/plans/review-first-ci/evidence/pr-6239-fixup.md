# PR 6239 review and CI fixup

The published Harness files lint job failed its delivery CI fixture on
`8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba`. The fixture now supplies the
live PR, workflow-run, and attempt-job metadata required by the collector.
No evidence validation was relaxed.

- Docs workflow contract: 8 passed. JavaScript admission and documentation
  suites: 150 passed. A completed group policy failure stays on the group;
  an incomplete or operational failure still fences PR publication.
- Full CI Gate: 91 passed. Workflow verdict contracts: 9 passed. The SSO
  browser job follows full-suite selection, verifies the checked-out
  candidate, and participates in the verdict. All 36 workflows pass pinning.
- Plan tests: 43 passed. Review handoff: 19 passed, one skipped. CI evidence:
  27 passed, including standalone evidence with held or failed Full CI.
- Automatic review inputs: 11 passed. Guarded posting: 4 passed. Review
  workflow contracts: 14 passed. Initial review: 48 passed. The review
  fixture confirms that simultaneous history and live-head lookup failures
  retain both diagnostics; it does not prove atomic GitHub publication.
- Attempt-specific API fixtures verify that an untouched job still counts
  after a targeted retry, while the newer verdict supersedes a retried job.
  The existing hosted E2E run `51850853980` exposes both attempt endpoints;
  sparse-attempt behavior is covered locally, not established by that run.
- Local specifications validate. Focused `actionlint` passes excluding six
  `SC2094` checksum diagnostics also present on the published head. Offline
  zizmor 1.33.1 reports four low-severity reusable-workflow syntax
  recommendations already present on the published head.

Automatic same-head invalidation on a `main` advance is not implemented. A
missing review artifact still requires manual reconciliation; the resolver
does not guess the event-time PR head. Hosted fork relay and rollout
enforcement remain unverified. No policy, protection, or opt-in flag was changed.
