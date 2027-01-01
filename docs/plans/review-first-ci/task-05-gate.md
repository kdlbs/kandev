---
id: "05-gate"
specification_version: 1
title: "Publish trusted candidate verdict"
status: done
wave: 2
depends_on: [04-admission]
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-002]
acceptance_criteria: [AC-CI-VERIFY-002.1]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---


# Task 05: Publish trusted candidate verdict

## Summary

Compute Full CI Gate from authoritative run and job records. Support legacy
automatic evidence during migration and rollback.

## In scope

Base-only publisher, pending instructions, exact identity, protected status,
manual reconciliation, obsolete-run cancellation and synthetic group evidence.

## Out of scope

No privileged execution of candidate code, production activation or merging.

## Acceptance

- Late A cannot pass B; held, skipped-required, missing and cancelled evidence block. A base-only advance invalidates quick evidence until the PR branch is refreshed and all six quick checks pass on the new tested revision.
- Reconciled success requires the complete current inventory and trusted publisher.
- Repository-qualified workflow paths are accepted only for the current base repository. A complete irrelevant-path decision plus a successful backend selector permits an SSO skip even when its reusable workflow is declared.
- A changed workflow definition requires a non-author current-head approval from a repository member before Full CI can pass; incomplete file metadata cannot prove that no workflow changed.
- Every declared reusable-workflow definition, including a skipped SSO call, must match the tested revision. Review submissions, edits, and dismissals re-evaluate same-head eligibility through a permissionless signal and trusted publisher; neutral comments do not replace decisive reviews.
- A failed review-signal hold survives unrelated same-head events and CI completions. Only trusted manual reconciliation can clear it; unavailable hold history remains pending.
- Review signals bind the event-time PR source SHA, reject conflicting association metadata, and do not publish on a newer head. The same-SHA status publisher uses `queue: max` so later events cannot replace a queued failed-signal hold.
- Cancellation of one observer does not abandon work; a replacement head stops only its obsolete PR work. Run attribution rejects multiple PR associations in direct and empty fallback paths; manual reconciliation uses the same rule.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "GITHUB-OPERATIONS.md",
    "docs/decisions/2026-12-23-review-first-ci.md",
    "docs/specs/ci/README.md",
    ".github/workflows/full-ci-gate.yml",
    ".github/workflows/full-ci-review-signal.yml",
    ".github/workflows/full-ci.yml",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/architecture-lint.yml",
    ".github/workflows/lint-action-pinning.yml",
    ".github/scripts/lint-action-pinning.py",
    ".github/scripts/lint-action-pinning_test.py",
    ".github/workflows/lint-harness-files.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/scripts/ci-gates_test.py",
    "docs/decisions/2026-12-25-fork-safe-review-status-relay.md",
    "docs/specs/ci/system-design/review-first-verification.md",
    ".agents/skills/feature-workflow/references/ci.md",
    "CONTRIBUTING.md",
    "scripts/check-workflows.py",
    "scripts/check-workflows.test.py"
  ],
  "scenarios": [
    {
      "id": "gate-race",
      "owner": "05-gate",
      "ac": [
        "AC-CI-VERIFY-002.1"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "A running, B pushed, synthetic C, missing pages and an unrelated same-name check",
      "action": "Replay out-of-order completions, cancel one observer, advance the base without moving the source head, refresh the PR branch and its quick checks, then submit, approve, dismiss, and request changes through the review signal relay",
      "expected": "No A or stale-base success on B or C; old quick checks remain pending until a source branch refresh produces six current checks; same-head review changes are freshly reconciled through the trusted publisher; only complete independent proof passes and reconciliation is idempotent",
      "check": "full-ci-gate_test.py checks status writes, selected jobs, cancellation targets, read-only review signaling, and trusted workflow_run publication",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/check-workflows.py .github/workflows/full-ci-gate.yml .github/workflows/full-ci-review-signal.yml
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/lint-action-pinning_test.py
python3 .github/scripts/lint-action-pinning.py
zizmor .github/workflows/full-ci-gate.yml .github/workflows/full-ci-review-signal.yml
```

## Files likely touched

`full-ci-gate.yml`, `full-ci-review-signal.yml`, `.github/scripts/full-ci-gate.py`, workflow contract tests, CI system design, decision record, and `GITHUB-OPERATIONS.md`.

## Dependencies

04-admission supplies the workflow identity and terminal names.

## Risks

GitHub can accept skipped checks. Require affirmative evidence, not absence
of red. Keep the gate out of its own dependency set.

## Parallelism

Sequential.

## Inputs

Evidence and recovery; trusted metadata pattern in `pr-docs.yml`.

## Results
```json
[
  {
    "id": "gate-race",
    "attempt": 1,
    "observed": "Gate fixtures reject stale completion after a head move, unrelated or skipped checks, incomplete required evidence and spoofed candidate results. Reconciliation and observer cancellation contracts pass; the status publisher runs from trusted workflow metadata.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/05-gate-validation.md"
    ],
    "verdict": "pass",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "394546cdfeec305993eb1485213c716725fd7285d83c632bc65a4973d9c045d8",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation.md": "204c372917472f90d7aaa53928e8a3817f41555295af02238a46531b14ab8641"
    }
  },
  {
    "id": "gate-race",
    "attempt": 2,
    "observed": "The gate binds run identity to the PR source head and repository ID while requiring every job to match the tested merge SHA. It requires the admitted marker, ignores skipped non-admissions, preserves active current-head work during cleanup, and enforces all six trusted quick checks. Twenty production-shaped tests pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation.md"],
    "verdict": "pass",
    "resolution": "Corrected the run-versus-job SHA identity and required a distinct admission marker before counting full-suite terminal jobs.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "4bd66565314d2fa1c69ed98e0d58109e7f7315b670e793e9fe0a3eb8ce115109",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation.md": "6a239ae896d0b3e0bff83d21cdba262604662f669acaa6be769224eebf63d0c6"
    }
  },
  {
    "id": "gate-race",
    "attempt": 3,
    "observed": "The production-shaped gate suite passes 25 tests and admission passes 31. REST run and job head_sha values are matched to the immutable source head; tested merge SHA is verified through the successful candidate-revision step. Review-first quick names are distinct from legacy and merge-group names. The workflow checker passes the affected workflows and the pinning linter passes all 35 files.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation.md"],
    "verdict": "pass",
    "resolution": "Replaced REST job merge-SHA assumptions with explicit tested-revision evidence and separated review-first terminal names from legacy and merge-group inventories.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "9117ce3aab8c9318088a51da9edf2855a2fc9efd6c9afc5623674dd2b6defde7",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation.md": "0c3988cef4d7007b8d9c11b9779a4e9ccd7da03230844e4d2e7d743d475dd86d"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 4,
    "observed": "The gate suite passes 35 tests covering same-head base movement, refresh recovery, old-writer suppression with a positive publication control, unique PR attribution, manual reconciliation, and quick-check inventories. Admission passes 33, CI gates 8, workflow checker passes nine affected workflows, and pinning passes all 35.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation.md"],
    "verdict": "pass",
    "resolution": "Added base-refresh instructions and SHA-resolved publication serialization; aligned direct and empty-fallback attribution across gate paths.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "c9cd3c7f7a099d112de66605bbcd0702cf12fc2e83864c05d3c56c13971699d7",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation.md": "c8df593238ea7e09bdcac59d1ae80d2ef90b194d053fad3e7a41139683d0950e"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 5,
    "observed": "Latest-run regressions pass: a newer failed quick check and cancelled Full CI run cannot reuse older green evidence. The gate validates active workflow IDs, required reusable calls and candidate-verified child verdicts, and requires complete changed-file evidence plus a successful backend SSO selector step before accepting an SSO skip. Gate tests pass 49 and CI gate tests pass 8; the actual checker passes for full-ci-gate.yml.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation.md"],
    "verdict": "pass",
    "resolution": "Made newest applicable run evidence authoritative, checked the active workflow ID, verified the required nested suite inventory, and independently confirmed SSO applicability or exclusion.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a15b1ab899366a4fe4e311582fc9795a7746e9c9117a79d1a335f3abbdec9004",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation.md": "356c1727359b8719f065a79b286119d72ea369ea3290c737337812ac8ece2a6e"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 6,
    "observed": "The required full workflow security scan reported repository-wide findings on other workflows (exit 14); the focused zizmor scan of full-ci.yml and full-ci-gate.yml reported no findings. The actual pinning linter passes all 35 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation.md"],
    "verdict": "pass",
    "resolution": "Recorded the required workflow security scan and focused scan results; no live settings or workflows changed in this revalidation.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a15b1ab899366a4fe4e311582fc9795a7746e9c9117a79d1a335f3abbdec9004",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation.md": "4181b124d673b57ab043b59902ce066351b46657aba9091ab920e4f2ad4d830a"
    }
  },
  {
    "id": "gate-race",
    "attempt": 7,
    "observed": "The re-review regressions now pass against expanded reusable-workflow job records: Full CI checks the exact allowlisted referenced-workflow inventory and definition SHA, then validates qualified child verdicts and parent gates without synthetic wrapper rows. Unknown SSO impact requires a passing SSO child; exclusion still needs complete irrelevant-path evidence and the successful backend selector step. The gate suite passes 53 tests, CI gates 8, the Full CI gate workflow checker passes, Python compilation passes, and git diff --check passes.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation.md"],
    "verdict": "pass",
    "resolution": "Replaced synthetic reusable-workflow call-job assumptions with immutable referenced-workflow evidence and made uncertain SSO impact require execution.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "fe5609e208065be8d10cff55bd11c3d5e85ad997dfcd2d2ee8980e38f6884c6e",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation.md": "4feca8d98166fec9448e2101106430f46e734992edd54d2441ead415e58a8642"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 8,
    "observed": "The caller full-ci.yml definition revision is now checked against the tested candidate through a successful admission-job step, in addition to the allowlisted referenced child-workflow SHAs. The gate passes 55 tests, CI gates 8, the changed-workflow checker passes, pinning covers all 35 workflows, and focused zizmor has no findings.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-08.md"],
    "verdict": "pass",
    "resolution": "Closed the remaining workflow-definition identity gap and refreshed the shared Full CI workflow contracts.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "df9471686c85eb69bf9e568a1773212dd89be91504de57ef1408751070a16924",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-08.md": "26a32b26d2fc0b0a6d460b11d8ff036884f89dfee2ca89960feab83d6242b360"
    }
  },
  {
    "id": "gate-race",
    "attempt": 9,
    "observed": "Independent review found repository-qualified workflow paths were rejected, an SSO reusable-workflow reference could turn a valid SSO exclusion into a required child verdict, and workflow SHA equality did not prove independent review of changed workflow definitions. The new regressions failed before production changes.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-review-findings-attempt-09.md"],
    "verdict": "fail",
    "resolution": "Normalize only current-repository-qualified workflow paths, honor the successful SSO selector when impact is irrelevant, and require an independent current-head repository-member review before trusting changed workflow definitions.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "42bd3dd4c679905851f951c5d95fa7d02d71ee25a3d021e7133d1d46f8e0ab5a",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-review-findings-attempt-09.md": "ae0ab9b73d90132630fda20c01a9a909f2b9e769c6755be13b4c19d92d4aecc4"
    }
  },
  {
    "id": "gate-race",
    "attempt": 10,
    "observed": "The review regressions pass: repository-qualified paths from the current base repo normalize, irrelevant SSO can be excluded with complete file evidence and a successful selector, and changed workflow definitions require a current independent human repository-member approval. Full CI gate tests pass 63; CI gates 8; CI evidence 21; admission 39; workflow checker, all-35 pin linter, focused zizmor, Python compilation and diff checks pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-10.md"],
    "verdict": "pass",
    "resolution": "Closed the three independent review findings and preserved exact-head workflow identity and SSO selection requirements.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "f5855d03021712c79de7cb8a1ba91338b3b0079c6999895fdf8f38d2d22b9be2",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-10.md": "1032d7e8c4ce1def78f6cca449bc08b9baff89d40ddcb91b57c8b3f49696a941"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 11,
    "observed": "Backfilled the omitted attempt-11 result from retained evidence. Neutral-review reduction, review-event reconciliation, declared child workflow validation, the 72-test gate suite, 21 evidence tests, 39 admission tests, pinning and changed-workflow checks pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-11.md"],
    "verdict": "pass",
    "resolution": "Restored the sequential receipt entry from the preserved attempt-11 verification record.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a2c05386f85413149b1b8681c231aa5bbfebfacfaff4181361b15794669c575e",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-11.md": "86cd4593ea54ea8d321832d429c7f7f1fe538cf5235fc70426bab3de23c42e09"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 12,
    "observed": "The latest gate regressions pass: Full CI gate 72 tests, CI gates 8, evidence collector 21, admission 39, checker compatibility 4, pin-linter tests 10 and all 35 workflow files. The changed-workflow checker and focused zizmor pass; Python compilation passes.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-12.md"],
    "verdict": "pass",
    "resolution": "Revalidated neutral review reduction, review-event reconciliation, complete declared reusable-workflow checks, and the supported self-repository workflow syntax.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a2c05386f85413149b1b8681c231aa5bbfebfacfaff4181361b15794669c575e",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-12.md": "0bbb7ab26e745471401805f1cffafac98553c71b86e0b98e607d80fb8d32da8c"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 13,
    "observed": "Local gate, admission, evidence and validator checks pass. Independent review found the public-fork pull_request_review token is read-only, so the current publisher cannot reliably write status for review events.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-13.md"],
    "verdict": "blocked",
    "resolution": "Keep the gate blocked until review events use a metadata-only signal and a trusted publisher that revalidates the live PR, repository and source head.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "470726ea4b90cd046348b893f85c881391cb71eb2e4308a54409136f36e2eb06",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-13.md": "4eec77facb1fd97042c9df8c5e13b3c473311a735c52dc7bc3dd39049128cb7d"
    }
  },
  {
    "id": "gate-race",
    "attempt": 14,
    "observed": "The fork-safe review signal and trusted publisher pass the local gate suite (83), CI gate contracts (8), changed-workflow checks, pinning tests (11) and all 36 workflow files. Focused zizmor and diff checks are clean. Hosted proof remains outstanding.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-14.md"],
    "verdict": "pass",
    "resolution": "Replaced direct fork review-event status writes with a read-only signal and separate trusted publisher, then refreshed local gate evidence.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "957b7d1406db36088d287b0ec9ab2e205927a3c05057623eebb669432fa513ac",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-14.md": "fa8b6d7850e5c07fc39a6fbc439c014fdfa933d98362d5943c508cf9827e68ae"
    }
  },
  {
    "id": "gate-race",
    "attempt": 15,
    "observed": "The current fork-safe review-signal hold passes local validation: gate tests 85, CI-gate tests 8, pinning tests 11, all 36 workflow files, changed-workflow checks, focused zizmor, and diff checks pass. Hosted fork-token proof remains outstanding.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-15.md"],
    "verdict": "pass",
    "resolution": "Preserved failed-signal pending status across unrelated CI completions and documented that only trusted manual reconciliation clears the hold.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "1c993a7b1297543697f6d33f810183d5e4ed2b40d983a0429ce51988b07218ad",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-15.md": "103f39bec5d3d29396c579619a7a9d0919038f190980ed5ba32da21938ac9911"
    }
  },
  {
    "id": "gate-race",
    "attempt": 16,
    "observed": "The current review-signal identity and status-writer ordering checks pass locally: gate tests 87, CI gate contracts 8, pinning tests 11, all 36 workflow files, changed-workflow checks, focused zizmor, and diff checks pass. The disposable-repository X/Y/Z proof remains outstanding.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-16.md"],
    "verdict": "pass",
    "resolution": "Bound review signals to their event-time source head and set queue: max to prevent later same-head events from replacing a queued hold.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "ed5054204ffabb69113786be650735ea908dc571db1871e2193f9d2441aaefaa",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-16.md": "6882ee9d2b1c83ab2162370b15be1341e31bfe296759188dd1edcfac9ce525b5"
    }
  }
  ,{
    "id": "gate-race",
    "attempt": 17,
    "observed": "The missing-artifact association regression fails closed; gate tests pass 87, CI gate contracts 8, pinning tests 11 and all 36 workflow pins pass. The changed-workflow checker, focused security scan, spec checks and diff check pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-17.md"],
    "verdict": "pass",
    "resolution": "Stopped using mutable workflow-run PR associations as event-time source-head evidence; missing artifacts now require visible manual reconciliation.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "60776a822ae302800b4cad34144bb0ce380d0045ef89962b106959c30b77b682",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-17.md": "d75c9d4658d1a3b3bf8ae1b2b64c4f4694150800d427576877e8de57e33a3f1f"
    }
  },
  {
    "id": "gate-race",
    "attempt": 18,
    "observed": "87 gate cases pass on the merged selector and workflow definitions. Live enforcement is not claimed.",
    "resolution": "Verified current candidate identity and hold handling locally. Follow-up 10 observes real PRs.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "84217bf862cf7d3badcbd0d31a905179ee501e0726eb9d0bdd9ec117790b23ff",
    "evidence": ["docs/plans/review-first-ci/evidence/rebase-53e9dcc.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/rebase-53e9dcc.md": "15830f6a83caf5bf37720e31302a144a8fdcc7dcd41cefb9bb2ec0b21aaab408"}
  },
  {
    "id": "gate-race",
    "attempt": 19,
    "observed": "The current gate suite passes 87 tests, CI gates 8, pinning tests 11 and all 36 workflow pins; the changed-workflow checker and focused zizmor scan pass.",
    "resolution": "Refreshed local gate verification on the rebased candidate; hosted X/Y/Z scheduling and public-fork artifact transfer remain unproven.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "8973e722b9f26b2f9cbe932a531bf1a2ec5748460a3bd294b1043c296db314f8",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-19.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/05-gate-validation-attempt-19.md": "e85311f9825833b61dde78b879b1619dc7cb63ff44e83bbf6625903bcb3abfb9"}
  },
  {
    "id": "gate-race",
    "attempt": 20,
    "observed": "The stale fallback regression is fixed: 88 gate tests and 8 CI-gate tests pass; pinning tests pass 11 and all 36 workflow files pass. The changed-workflow checker and CI-pinned zizmor 1.25.2 scan pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-20.md"],
    "verdict": "pass",
    "resolution": "Failed newest admission now blocks older-green fallback; skipped no-op fallback requires an explicit successful admission and successful parent run. Full CI uses syntax accepted by pinned zizmor 1.25.2.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "6bf1dfa43926f44ed3c0d58b1ef08d4254692874aa6788a20ef837b0a32ebf4b",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-20.md": "062cb8debb38f1b2b8533e9ef6be2ba154316d05caf7382b59beb0776152f45e"
    }
  },
  {
    "id": "gate-race",
    "attempt": 21,
    "observed": "The native unrelated-label all-skipped run now behaves as a benign no-op before and after an admitted request. Full CI gate tests pass 89, evidence collector 25, CI gates 8, pinning tests 11 and all 36 workflow pins.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-21.md"],
    "verdict": "pass",
    "resolution": "Treat only completed all-skipped runs as benign no-ops; keep failed and cancelled admission blocking.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "06517d85228820ffe466a7d2318f124289610cae18977310d2b4d07c5c4652bf",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-21.md": "7475a7dfa83593c737f83c1559823fbba0dda216267b9784721a1824eed64749"
    }
  },
  {
    "id": "gate-race",
    "attempt": 22,
    "observed": "The actual completed/skipped aggregate no-op passes the gate regression. Gate tests pass 90, collector 26, CI gates 8, pinning tests 11 and all 36 workflow pins; cancelled all-skipped runs still block.",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-22.md"],
    "verdict": "pass",
    "resolution": "Accept completed/skipped aggregate results only for the strict all-jobs-skipped no-op, leaving real run validation success-only.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "99553730993e0981f8ee514c773006780ed7cf1d7e779349c5f34649d75d9892",
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-22.md": "553a3d5c86c93c6a32a2dd442ad0e79f2477a1a2338939df8cbb0e6a1c6f0f0d"
    }
  },
  {
    "id": "gate-race",
    "attempt": 23,
    "observed": "On the refreshed main base, the gate suite passes 90, evidence collector 26, and CI gate contracts 8. The changed-workflow checker passes, pinning covers all 36 workflows, and zizmor 1.33.1 reports no medium-or-higher findings. Its default scan exits 12 on four low syntax recommendations; the CI-pinned 1.25.2 scan passed the unchanged Full CI workflow definitions in attempt 20.",
    "resolution": "Reran gate, collector, workflow, and pinning checks on the rebased CI-only candidate; retained compatible reusable-workflow syntax.",
    "verdict": "pass",
    "revision": "c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f+dirty",
    "digest": "99553730993e0981f8ee514c773006780ed7cf1d7e779349c5f34649d75d9892",
    "evidence": ["docs/plans/review-first-ci/evidence/05-gate-validation-attempt-23.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/05-gate-validation-attempt-23.md": "21b24568820c7eee51f16326e07e1c6280018fdfa220ce017e804d422b302c8b"
    }
  },
  {
    "id": "gate-race",
    "attempt": 24,
    "observed": "The gate uses attempt-specific history, selecting the newest result for each job and retaining untouched jobs. Gate and workflow contracts pass; hosted relay proof is unchanged.",
    "resolution": "Reran gate regressions after adding explicit retry lineage.",
    "verdict": "pass",
    "revision": "8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba+dirty",
    "digest": "a9a7c73b6ce58a1faaccea1185d0a0546f92dbd14383e7be9fc65a702299c2c3",
    "evidence": ["docs/plans/review-first-ci/evidence/pr-6239-fixup.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/pr-6239-fixup.md": "de4db1f53385e467c38e111079a273b20e03fde9f1e031264d408223b0477d76"
    }
  }
]
```
