---
id: "02-docs"
specification_version: 1
title: "Isolate documentation queues"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-003]
acceptance_criteria: [AC-CI-VERIFY-003.1]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---


# Task 02: Isolate documentation queues

## Summary

Remove the global lock from ordinary work. Preserve exact member and
exception semantics for group writes.

## In scope

Filter before job locks, split validation and publication, update the current
docs design and scoped guidance together. Keep manual reevaluation and changelog.

## Out of scope

No new documentation exception or candidate code execution.

## Acceptance

- Two unrelated heads progress independently; 101 unrelated label events take no shared slot.
- Reversing an exception mid-evaluation never leaves stale green on a group.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/pr-docs.yml",
    ".github/scripts/pr-docs.cjs",
    ".github/scripts/pr-docs.test.cjs",
    ".github/scripts/pr-docs-workflow-contract_test.py",
    "scripts/check-workflows.py",
    ".github/AGENTS.md",
    "docs/specs/ci/system-design/pull-request-documentation-coverage.md"
  ],
  "scenarios": [
    {
      "id": "docs-race",
      "owner": "02-docs",
      "ac": [
        "AC-CI-VERIFY-003.1"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Two PRs, one group, 101 unrelated labels and a pending exception removal",
      "action": "Interleave pending fence, ordinary publication, group failure, label reversal and late publication",
      "expected": "Separate PR lanes; ordinary writers stay pending until the current group result is terminal, with no stale approval",
      "check": "Exercise publication ordering and generation fencing in pr-docs.test.cjs and job locks in workflow contract",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/check-workflows.py .github/workflows/pr-docs.yml
python3 .github/scripts/pr-docs-workflow-contract_test.py
node --test .github/scripts/pr-docs.test.cjs .github/scripts/pr-docs-git.test.cjs
```

## Files likely touched

`pr-docs.yml`, `pr-docs.cjs`, contract tests and linked guidance above.

## Dependencies

None.

## Risks

A PR-only concurrency key alone breaks group serialization.

## Parallelism

Sequential.

## Inputs

Independent feedback; existing PR documentation coverage design.

## Results
```json
[
  {
    "id": "docs-race",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "914ce0847fc0fa0260005bb437117a0dad65da63b5424575a86ad8a7c0f16b6e",
    "observed": "Unrelated label events are filtered before concurrency jobs. Ordinary and exception PR status writes share a per-PR queue; exception group updates share the target-branch queue with merge-group status writes. The PR is marked pending before group evaluation, then reread under the final PR lane. Tests prove stale exception removal fails group evidence and infrastructure errors produce an error verdict.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/02-docs-validation.md"
    ],
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation.md": "65260a25847b7c7a7da6d56e0b18d4b96f83738722006a1f90b390fc028c3617"
    },
    "verdict": "pass"
  },
  {
    "id": "docs-race",
    "attempt": 2,
    "observed": "Rechecked the isolated documentation queues with the compatibility checker bound as an input. Workflow syntax and publication contracts pass; ordinary PR lanes and group exception updates remain serialized on their intended keys.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/02-docs-validation.md"
    ],
    "verdict": "pass",
    "resolution": "Refreshed the receipt after adding scripts/check-workflows.py to the scenario inputs; the existing behavior and focused checks remain valid.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "6d12acfffd555d16ce541f707bb1db6aef82de47ec3eb4c4f7d47d2f791b7dc0",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation.md": "0854f815e45007b6586438bdd12828b16ccfb1541db988b4fff7dcc0b3cc15e4"
    }
  },
  {
    "id": "docs-race",
    "attempt": 3,
    "observed": "The run-ID fence keeps ordinary PR writers pending during exception group reevaluation. A group failure remains terminal, and a late final writer cannot overwrite a newer exception generation. The 120-test validator suite and 8-test workflow contract pass; actual changed-workflow checks pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation.md"],
    "verdict": "pass",
    "resolution": "Fixed the stale-green race found in review by fencing ordinary writers and validating the current generation before final publication.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "cceb905833090f9b57b297146740d4b92707a0a2db90b958f96b2ca5f0e2fd0e",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation.md": "c59147987baf58221340bbeb30245b14fa78ba7a7f4a9ef2d45dc1be0ae20482"
    }
  }
  ,{
    "id": "docs-race",
    "attempt": 4,
    "observed": "After the shared CI design contract changed, the documentation publication behavior remains correct. The Node suite passes 120 tests, the workflow contract 8, and the actual workflow checker passes for pr-docs.yml.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed the receipt after shared system-design changes; the documentation queue checks remain green.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a58e7bbf0f12eccf1b6bce23c6e6fc429b8d6f93ca0c812ad72c4f500e6358b3",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation.md": "8c118429b663fa70bd7abf043d4a8b0c70b5566449fa662d90d0c21677575aeb"
    }
  }
  ,{
    "id": "docs-race",
    "attempt": 5,
    "observed": "Backfilled the omitted attempt-5 result from its retained evidence. The changed-workflow checker, workflow contract, documentation suites, and diff check passed; no hosted settings or experiments changed.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-05.md"],
    "verdict": "pass",
    "resolution": "Restored the missing sequential result entry from the preserved attempt-5 verification receipt.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "8027d5103b94223c4f39cc87ffb5d7d7c58c47cd4f79778d59ac4ea5ae67767f",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-05.md": "3672efc92b68052fcc77c2d5c093f6a249e319ef3c9d1518ac216e127b0a3511"
    }
  },{
    "id": "docs-race",
    "attempt": 6,
    "observed": "The documentation queue behavior remains green after adding narrowly scoped support for GitHub's self-repository workflow syntax in the changed-workflow checker: the pr-docs workflow checker passes, the workflow contract passes 8 tests, and both PR documentation suites pass 120 tests.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-06.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after the shared workflow checker gained self-repository syntax compatibility.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "8027d5103b94223c4f39cc87ffb5d7d7c58c47cd4f79778d59ac4ea5ae67767f",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-06.md": "3ed2da10748a25e6a04b2d557fcdd3e6ee6c8770a82f79aa5468b47879471a6f"
    }
  }
  ,{
    "id": "docs-race",
    "attempt": 7,
    "observed": "The strict local-workflow compatibility checks and documentation behavior pass on the current inputs: checker tests 6, documentation workflow contract 8, both documentation suites 120, pinning tests 11, and all 35 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-07.md"],
    "verdict": "pass",
    "resolution": "Refreshed the documentation receipt after tightening self-repository workflow compatibility validation.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "2217b38c4484e42d138f3c647e4f319e8260b9cbc9676ad76c3b5460fac14e39",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-07.md": "9315a740639424288a2f0572889b90f7dc8cf6a1da091f4fe56e583907210100"
    }
  },
  {
    "id": "docs-race",
    "attempt": 8,
    "observed": "The documentation queue contract remains green on current inputs: changed-workflow checker and workflow contract pass, and the two documentation suites pass 120 tests.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-08.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after shared workflow-checker and review-first CI changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "398847bb71abe067f71ca0a9a1fceb07f27f28a0b91e99a9b684d12234e7a70e",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-08.md": "b1f91e729a69c2eab250c539b68feba3c78b75219d2330c360ffca1d9b41baf3"
    }
  },
  {
    "id": "docs-race",
    "attempt": 9,
    "observed": "The current documentation queue checks pass: the workflow checker, workflow contract (8), and documentation suites (120).",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-09.md"],
    "verdict": "pass",
    "resolution": "Refreshed the receipt against the current linked CI design and workflow-checker inputs.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "53cb584e8920018da4e0b911c21a0b62f4438d4cc0f21c637c5e01e62f732789",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-09.md": "dd4e978a077e8648001b1eeca16bba32f9de488bfc1dd6b8f5c2f317e5edbdbd"
    }
  },
  {
    "id": "docs-race",
    "attempt": 10,
    "observed": "The documentation queue behavior passes against current linked design and workflow-checker inputs: the changed-workflow checker, eight contract tests and both documentation suites (120 tests) pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-10.md"],
    "verdict": "pass",
    "resolution": "Refreshed the stale documentation receipt after shared CI design changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "0d0f7026b0d5388d314983e7679c36d9f2476b8a99c1336de6accb8aa81fb7f5",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-10.md": "61d44dc6abd2ea59bf3e6721c90b09dee69d99b88dadff726854689a64fc4aee"
    }
  },
  {
    "id": "docs-race",
    "attempt": 11,
    "observed": "The documentation queue behavior passes against the latest linked CI design and workflow-checker inputs: the changed-workflow checker, eight contract tests and both documentation suites (120 tests) pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-11.md"],
    "verdict": "pass",
    "resolution": "Refreshed the receipt after the shared review-signal identity and status-queue design changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "8ee646b8feb9fdb83c612a231ebb67a8a89cb45a9a75ddb76f6e03df34f9622f",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-11.md": "7a8c28d1a9bd891b473850070f6aa6e09c4bc6b834827d42671e9b366920031a"
    }
  }
  ,{
    "id": "docs-race",
    "attempt": 12,
    "observed": "The workflow checker passes, the documentation workflow contract passes 8 tests, and the documentation suites pass 120 tests on the refreshed linked design.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-12.md"],
    "verdict": "pass",
    "resolution": "Revalidated the documentation queue contracts after the shared review-signal failure behavior was tightened.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "427d18dd37b82941af8a211a837b5858b081a3a6c2873ae3cc5d5437c6f37171",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-12.md": "3f161c4e10eee50c72c2dcfd7073e04c974c31fc9e0e9b58757f91893918ef96"
    }
  },
  {
    "id": "docs-race",
    "attempt": 13,
    "observed": "Rebased PR and group publication contracts and documentation evaluator fixtures passed.",
    "resolution": "Rechecked serialization and exception transitions on the new base.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "08d2f055e4b599f91d9b2df7a7fdc91c6b66254a050016c42113219f919ab815",
    "evidence": ["docs/plans/review-first-ci/evidence/rebase-53e9dcc.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/rebase-53e9dcc.md": "15830f6a83caf5bf37720e31302a144a8fdcc7dcd41cefb9bb2ec0b21aaab408"}
  },
  {
    "id": "docs-race",
    "attempt": 14,
    "observed": "The current documentation workflow checker passes, the workflow contract passes 8 tests, and both documentation suites pass 120 tests.",
    "resolution": "Refreshed the documentation receipt against the rebased CI candidate and current workflow inputs.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "eeadff8400b8d3d431b77f404afe67975481967fc64bdc8c9d63c358fb22dde2",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-14.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/02-docs-validation-attempt-14.md": "c21d59d8b5e6c8c5571dc2c32de7ac03d4087a7531fd5e9804cc89c6a7a60e31"}
  },
  {
    "id": "docs-race",
    "attempt": 15,
    "observed": "The current documentation workflow checker passes, its contract passes 8 tests, and both documentation suites pass 120 tests.",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-15.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after removing the out-of-package follow-up link from the plan.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "69f7f2b72df23407e4591d3a3ca41ac4b222beae6753fdbcb87a376cfd7496f2",
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-15.md": "7e2d1e14e07f138ce8c10fe75104311148442e12571e945b7447616956797245"
    }
  },
  {
    "id": "docs-race",
    "attempt": 16,
    "observed": "On the refreshed main base, the documentation workflow contract passes 8 tests, both documentation suites pass 120, the changed-workflow checker and its 3 tests pass, and all 36 workflow files pass action pinning.",
    "resolution": "Reran the documentation publication checks on the rebased CI-only candidate and recorded the current base.",
    "verdict": "pass",
    "revision": "c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f+dirty",
    "digest": "69f7f2b72df23407e4591d3a3ca41ac4b222beae6753fdbcb87a376cfd7496f2",
    "evidence": ["docs/plans/review-first-ci/evidence/02-docs-validation-attempt-16.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/02-docs-validation-attempt-16.md": "06039c2346818c38c125a6a72a82eebb263be4aa77f3140210bb3511b06f8db9"
    }
  },
  {
    "id": "docs-race",
    "attempt": 17,
    "observed": "A completed group failure no longer overwrites a passing PR verdict. Operational and stale-generation cases remain fenced.",
    "resolution": "Reran the documentation validator and workflow contract after separating group and PR outcomes.",
    "verdict": "pass",
    "revision": "8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba+dirty",
    "digest": "da61cb1cee55972fc71578437b24f1568822f40c11c55483c44efc3b87ce1f08",
    "evidence": ["docs/plans/review-first-ci/evidence/pr-6239-fixup.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/pr-6239-fixup.md": "de4db1f53385e467c38e111079a273b20e03fde9f1e031264d408223b0477d76"
    }
  }
]
```
