---
id: "01-preserve-valid-evidence"
specification_version: 1
title: "Remove base-only refresh advice"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-CI-VERIFY-002
acceptance_criteria:
  - AC-CI-VERIFY-002.1
system_design:
  - ../../specs/ci/system-design/review-first-verification.md
---

# Task 01: Remove base-only refresh advice

## Summary

Keep live-tip-only movement from triggering an unnecessary branch refresh or
CI request when current hosted evidence still matches the exact tested merge.
When GitHub regenerates that merge SHA, preserve the current marker blocker and
give targeted recovery without pretending old results cover it.

## In scope

- Align `CONTRIBUTING.md` and
  `.agents/skills/feature-workflow/references/ci.md`.
- Make the advanced-base steps in
  `.agents/skills/pr-fixup/references/merge-conflicts.md` progressive and
  explicitly advisory to hosted evidence.
- Update only base-specific pending/advance messaging in
  `.github/scripts/full-ci-gate.py` and `scripts/pr-await`; preserve their
  strict current-SHA/status decisions.
- Add focused tests for same-candidate live-tip movement, regenerated SHA
  without current markers, actual `BLOCKED` causes and progressive local
  review. Keep `pr-state` semantics unchanged.
- Verify that quick admission, publisher identity, `ci_evidence.py` and
  merge-group exact-SHA proof stay strict.

## Out of scope

- Reusing successful checks from a different merge SHA, local compatibility
  attestations, or any alternate Full CI admission path.
- Modifying #6284 / the local quick-admission caller, publisher evidence logic,
  `ci_evidence.py`, workflow triggers, merge groups or fork-association policy.
- PR branch mutation, rebase/merge, live labels, hosted reruns, workflow
  dispatch, approvals, repository settings, rulesets or publication.
- Any edit to parent or sibling worktrees.

## Acceptance

- Instructions and tools say that movement of the live base alone needs no
  branch update, rebase, label cycle or CI set while source head, tested merge
  SHA and successful hosted markers are unchanged. `pr-await` adds no blocker
  from its ancestry flag.
- A regenerated merge SHA without its own successful markers stays blocked and
  the message names the check. Recovery is targeted, or a manual authorized
  branch update when nothing ran for that SHA (see the plan's Decisions). No
  old marker counts and no branch, label or CI loop starts automatically.
  Review, trust, association, approval and merge-group protections are
  unchanged, and `MERGEABLE/BLOCKED` is not reported as a conflict.
- Local merge review runs after mergeability and hosted evidence inspection,
  skips heavy work for a disjoint change and never satisfies a hosted marker.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "CONTRIBUTING.md",
    ".agents/skills/pr-fixup/references/waiting.md",
    ".agents/skills/code-review/SKILL.md",
    ".agents/skills/feature-workflow/references/ci.md",
    ".agents/skills/pr-fixup/SKILL.md",
    ".agents/skills/pr-fixup/references/merge-conflicts.md",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    "scripts/ci_evidence.py",
    "scripts/ci_evidence_test.py",
    "scripts/pr-state",
    "scripts/pr-state.test.sh",
    "scripts/pr-await",
    "scripts/pr-await.test.sh",
    "docs/specs/ci/requirements/review-first-verification.md",
    "docs/specs/ci/system-design/review-first-verification.md",
    "docs/plans/review-first-base-advance/plan.md",
    "docs/plans/review-first-base-advance/task-01-preserve-valid-evidence.md"
  ],
  "scenarios": [
    {
      "id": "live-tip-same-candidate",
      "ac": ["AC-CI-VERIFY-002.1"],
      "owner": "01-preserve-valid-evidence",
      "risk": "high",
      "cadence": "early",
      "setup": "PR source head, current tested merge SHA and exact successful hosted markers are unchanged; only the live main tip moved and GitHub reports MERGEABLE/CLEAN.",
      "action": "Reconcile required checks and merge status against one stable PR snapshot.",
      "expected": "The exact current gate stays successful; no branch update/rebase, label cycle, approval renewal or new CI set is suggested.",
      "check": "FullCiGateTests live-tip-only regression and pr-await current-head terminal fixture.",
      "surfaces": []
    },
    {
      "id": "regenerated-sha-before-admission",
      "ac": ["AC-CI-VERIFY-002.1"],
      "owner": "01-preserve-valid-evidence",
      "risk": "high",
      "cadence": "early",
      "setup": "Source head is unchanged but GitHub regenerated the tested merge SHA; only older hosted markers exist. GitHub reports MERGEABLE/BLOCKED with a quick check or review still outstanding.",
      "action": "Evaluate gate/admission, inspect the exact marker and check states, then simulate an admission merge-SHA race.",
      "expected": "Old evidence keeps its old SHA. Gate/admission remain blocked for the missing current marker or actual review/check hold; do not suggest rebase or automatic label/CI loops. If no authorized current-SHA producer exists, report that and stay blocked. A mixed admission snapshot admits nothing.",
      "check": "FullCiGateTests regenerated-SHA message case and full-ci-admission.test.cjs exact-marker/race controls.",
      "surfaces": []
    },
    {
      "id": "disjoint-local-review",
      "ac": ["AC-CI-VERIFY-002.1"],
      "owner": "01-preserve-valid-evidence",
      "setup": "Mergeability and hosted markers are inspected; recorded/live base merge trees are conflict-free and changed paths are disjoint with no shared contract.",
      "action": "Compare merge-tree results and changed paths.",
      "expected": "Do not create a detached checkout, install dependencies or run tests. This local result does not change hosted evidence.",
      "check": "Focused procedure/fixture trace asserts the no-heavy-work branch.",
      "surfaces": []
    },
    {
      "id": "shared-contract-advisory",
      "ac": ["AC-CI-VERIFY-002.1"],
      "owner": "01-preserve-valid-evidence",
      "setup": "Changed paths are disjoint but affect one shared API/schema/import/config/build contract.",
      "action": "Use an isolated synthetic merge only after identifying material risk, then run the existing focused local integration check.",
      "expected": "Record the local result as advisory. If current hosted markers are absent, gate/admission remain blocked despite the local pass.",
      "check": "Existing focused integration regression confirms selection for a shared contract and exact synthetic merge; FullCiGateTests retain the current-SHA blocker.",
      "surfaces": []
    },
    {
      "id": "real-blockers",
      "ac": ["AC-CI-VERIFY-002.1"],
      "owner": "01-preserve-valid-evidence",
      "setup": "Exercise source/merge mismatch, missing marker, failure, ambiguous or absent publisher association, review/action_required hold, conflict, UNKNOWN mergeability and a merge group without its own exact proof. Include #6269's observed MERGEABLE/BLOCKED state with pending/missing checks.",
      "action": "Reconcile each actual state separately.",
      "expected": "Keep each actual blocker; missing association is identity evidence, not base drift. Old run SHA and local checks never satisfy the current hosted marker or merge-group proof.",
      "check": "FullCiGateTests, full-ci-admission.test.cjs, ci_evidence_test.py, pr-state.test.sh and pr-await.test.sh.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the focused checks from the repository root. They are local-only; do not
dispatch hosted CI.

```bash
python3 -B .github/scripts/full-ci-gate_test.py
node --test .github/scripts/full-ci-admission.test.cjs
python3 -B scripts/ci_evidence_test.py
bash scripts/pr-state.test.sh
bash scripts/pr-await.test.sh
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
if rg -n 'If `main` advances while the PR head stays the same|When `main` advances while the PR head stays the same' CONTRIBUTING.md .agents/skills/feature-workflow/references/ci.md; then exit 1; fi
git diff --check
```

## Files likely touched

- `CONTRIBUTING.md`
- `.agents/skills/feature-workflow/references/ci.md`
- `.agents/skills/pr-fixup/references/merge-conflicts.md`
- `.github/scripts/full-ci-gate.py` (base-specific description only)
- `.github/scripts/full-ci-gate_test.py`
- `scripts/pr-await` and `scripts/pr-await.test.sh`
- `docs/specs/ci/requirements/review-first-verification.md`
- `docs/specs/ci/system-design/review-first-verification.md`

## Dependencies

No repository-local predecessor. Integrate the parent guidance's action-first
request/progress descriptions when they arrive in the implementation branch.
Keep the #6284 / local quick-admission exact-SHA and first-parent changes intact;
do not add a publisher association fallback.

## Risks

- The system design integrated at `98caf844ea` is 32,555 bytes, 213 bytes
  below the 32 KiB limit and 313 bytes smaller than the earlier #6284 merge.
  The parent owns the separate guidance size budget; preserve this compact
  rule when integrating.
- Local merge checks are advisory. A regenerated SHA without exact hosted
  markers remains blocked and needs targeted hosted recovery under existing
  authorization.
- Missing/ambiguous identity, review/trust holds, failed checks and merge
  groups remain fail-closed.

## Parallelism

`sequential`

## Inputs

- `CONTRIBUTING.md`, the Feature3 CI guide and advanced-base reference.
- Full CI Gate and its focused tests; quick admission and its tests as strict
  control inputs; `ci_evidence.py` and tests; `pr-state` and `pr-await`.
- The linked CI requirement/system design and #6279/#6269 historical evidence.
- Parent and sibling worktree changes read-only.

## Results

Red before the change: the regenerated-SHA gate case and the admission summary
case failed on the old branch-update advice, and the advanced-base `pr-await`
case failed. The live-tip gate case already passed and stays as regression
coverage. All suites in Verification passed after the change.

The advanced-base change also required matching edits to
`.agents/skills/pr-fixup/SKILL.md`, `references/waiting.md` and
`.agents/skills/code-review/SKILL.md`. The admission summary in
`full-ci-gate.py` changed its advice only.

```json
[
 {
  "id": "live-tip-same-candidate",
  "attempt": 1,
  "revision": "98caf844ea+dirty",
  "digest": "8fe47d8d1311b3aed92ff6691ba7e74d8a69c1fadb5dc88ea010426509d79016",
  "observed": "Full CI Gate stays successful when only the live base moves; pr-await reports a clean head and only notes the advanced base.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/prawait.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log": "724bbd98e885fddd33e9680b355a2f053d3571af789ac199e855d1d3f5d1d2a9",
   "~/.cache/kdev-control/runs/review-first-base-advance/prawait.log": "ae9d2f1ecca6bccf81ffe9b3d5bccd8a0afc23a6318c2a27ff68fde1825abb02"
  },
  "verdict": "pass"
 },
 {
  "id": "regenerated-sha-before-admission",
  "attempt": 1,
  "revision": "98caf844ea+dirty",
  "digest": "8fe47d8d1311b3aed92ff6691ba7e74d8a69c1fadb5dc88ea010426509d79016",
  "observed": "Old-SHA evidence leaves the gate pending, naming the check and the missing result for this merge SHA; admission tests keep stale markers and a changed merge SHA denied.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log": "724bbd98e885fddd33e9680b355a2f053d3571af789ac199e855d1d3f5d1d2a9"
  },
  "verdict": "pass"
 },
 {
  "id": "disjoint-local-review",
  "attempt": 1,
  "revision": "98caf844ea+dirty",
  "digest": "8fe47d8d1311b3aed92ff6691ba7e74d8a69c1fadb5dc88ea010426509d79016",
  "observed": "Command trace on a throwaway repository: clean merge-tree, no overlapping paths, no checkout, install or test. This traces the documented commands, not an agent following them.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f"
  },
  "verdict": "pass"
 },
 {
  "id": "shared-contract-advisory",
  "attempt": 1,
  "revision": "98caf844ea+dirty",
  "digest": "8fe47d8d1311b3aed92ff6691ba7e74d8a69c1fadb5dc88ea010426509d79016",
  "observed": "Command trace: disjoint paths with a shared function contract merge cleanly, and the focused check on the synthetic merge fails. The gate test keeps the current-SHA blocker independently of local results.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh",
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f",
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log": "724bbd98e885fddd33e9680b355a2f053d3571af789ac199e855d1d3f5d1d2a9"
  },
  "verdict": "pass"
 },
 {
  "id": "real-blockers",
  "attempt": 1,
  "revision": "98caf844ea+dirty",
  "digest": "8fe47d8d1311b3aed92ff6691ba7e74d8a69c1fadb5dc88ea010426509d79016",
  "observed": "Gate, admission, CI evidence, pr-state and pr-await suites pass, keeping missing marker, failure, association, review, conflict, unknown mergeability and merge-group blockers.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/prawait.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/focused.log": "724bbd98e885fddd33e9680b355a2f053d3571af789ac199e855d1d3f5d1d2a9",
   "~/.cache/kdev-control/runs/review-first-base-advance/prawait.log": "ae9d2f1ecca6bccf81ffe9b3d5bccd8a0afc23a6318c2a27ff68fde1825abb02"
  },
  "verdict": "pass"
 },
 {
  "id": "live-tip-same-candidate",
  "attempt": 2,
  "resolution": "Rechecked after stacking on #6286 and the recovery decision in the plan.",
  "revision": "6fa4b0eccb+dirty",
  "digest": "0b7c82b3c3d129ac0a6dc5c95af411bc32a4175eeb01a7403403aaac080329a6",
  "observed": "Stacked on #6286: gate and pr-await suites still pass for an unchanged candidate with a moved live tip.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/stacked.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/gate.stacked.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/pr-await.stacked.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/stacked.log": "98355750d89e90d37d1176c9a1cc79277cbde4764d3dee484a5a2ceaf5a21dee",
   "~/.cache/kdev-control/runs/review-first-base-advance/gate.stacked.log": "868aed1ddd4c984700d3acae2f82e82d21efbb16c5dbb779a3124ea020fdc6f2",
   "~/.cache/kdev-control/runs/review-first-base-advance/pr-await.stacked.log": "ae9d2f1ecca6bccf81ffe9b3d5bccd8a0afc23a6318c2a27ff68fde1825abb02"
  },
  "verdict": "pass"
 },
 {
  "id": "regenerated-sha-before-admission",
  "attempt": 2,
  "resolution": "Rechecked after stacking on #6286 and the recovery decision in the plan.",
  "revision": "6fa4b0eccb+dirty",
  "digest": "0b7c82b3c3d129ac0a6dc5c95af411bc32a4175eeb01a7403403aaac080329a6",
  "observed": "Stacked on #6286: pending status names the check and asks for a branch update only if its run is done; admission suites pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/stacked.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/gate.stacked.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/admission.stacked.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/stacked.log": "98355750d89e90d37d1176c9a1cc79277cbde4764d3dee484a5a2ceaf5a21dee",
   "~/.cache/kdev-control/runs/review-first-base-advance/gate.stacked.log": "868aed1ddd4c984700d3acae2f82e82d21efbb16c5dbb779a3124ea020fdc6f2",
   "~/.cache/kdev-control/runs/review-first-base-advance/admission.stacked.log": "bbadbbbef31255c1e0cc96e9235d8ab681d750615a45779b378d79006b6f42b3"
  },
  "verdict": "pass"
 },
 {
  "id": "disjoint-local-review",
  "attempt": 2,
  "resolution": "Rechecked after stacking on #6286 and the recovery decision in the plan.",
  "revision": "6fa4b0eccb+dirty",
  "digest": "0b7c82b3c3d129ac0a6dc5c95af411bc32a4175eeb01a7403403aaac080329a6",
  "observed": "Command trace rerun: no overlapping paths, stop without checkout or tests.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f"
  },
  "verdict": "pass"
 },
 {
  "id": "shared-contract-advisory",
  "attempt": 2,
  "resolution": "Rechecked after stacking on #6286 and the recovery decision in the plan.",
  "revision": "6fa4b0eccb+dirty",
  "digest": "0b7c82b3c3d129ac0a6dc5c95af411bc32a4175eeb01a7403403aaac080329a6",
  "observed": "Command trace rerun: shared contract breaks only on the synthetic merge; gate suite keeps the current-SHA blocker.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh",
   "~/.cache/kdev-control/runs/review-first-base-advance/gate.stacked.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f",
   "~/.cache/kdev-control/runs/review-first-base-advance/gate.stacked.log": "868aed1ddd4c984700d3acae2f82e82d21efbb16c5dbb779a3124ea020fdc6f2"
  },
  "verdict": "pass"
 },
 {
  "id": "real-blockers",
  "attempt": 2,
  "resolution": "Rechecked after stacking on #6286 and the recovery decision in the plan.",
  "revision": "6fa4b0eccb+dirty",
  "digest": "0b7c82b3c3d129ac0a6dc5c95af411bc32a4175eeb01a7403403aaac080329a6",
  "observed": "Stacked on #6286: gate, ci-gates, admission, evidence, pr-state and pr-await suites pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/stacked.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/stacked.log": "98355750d89e90d37d1176c9a1cc79277cbde4764d3dee484a5a2ceaf5a21dee"
  },
  "verdict": "pass"
 },
 {
  "id": "live-tip-same-candidate",
  "attempt": 3,
  "revision": "005bf1f82d+dirty",
  "digest": "a50152ab66752ea8b81d7bde1755c8e89f083fb2d2ca09ca152f332670624e01",
  "resolution": "Rechecked after review fixes to the local review commands, work order wording and a pr-await comment.",
  "observed": "Listed suites and linters pass; the throwaway-repository trace gives the same outcomes.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log": "f2a48d1c64f14263920b643063d86c780501c39bc4e8a0b58590a77341882840",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f"
  },
  "verdict": "pass"
 },
 {
  "id": "regenerated-sha-before-admission",
  "attempt": 3,
  "revision": "005bf1f82d+dirty",
  "digest": "a50152ab66752ea8b81d7bde1755c8e89f083fb2d2ca09ca152f332670624e01",
  "resolution": "Rechecked after review fixes to the local review commands, work order wording and a pr-await comment.",
  "observed": "Listed suites and linters pass; the throwaway-repository trace gives the same outcomes.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log": "f2a48d1c64f14263920b643063d86c780501c39bc4e8a0b58590a77341882840",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f"
  },
  "verdict": "pass"
 },
 {
  "id": "disjoint-local-review",
  "attempt": 3,
  "revision": "005bf1f82d+dirty",
  "digest": "a50152ab66752ea8b81d7bde1755c8e89f083fb2d2ca09ca152f332670624e01",
  "resolution": "Rechecked after review fixes to the local review commands, work order wording and a pr-await comment.",
  "observed": "Listed suites and linters pass; the throwaway-repository trace gives the same outcomes.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log": "f2a48d1c64f14263920b643063d86c780501c39bc4e8a0b58590a77341882840",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f"
  },
  "verdict": "pass"
 },
 {
  "id": "shared-contract-advisory",
  "attempt": 3,
  "revision": "005bf1f82d+dirty",
  "digest": "a50152ab66752ea8b81d7bde1755c8e89f083fb2d2ca09ca152f332670624e01",
  "resolution": "Rechecked after review fixes to the local review commands, work order wording and a pr-await comment.",
  "observed": "Listed suites and linters pass; the throwaway-repository trace gives the same outcomes.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log": "f2a48d1c64f14263920b643063d86c780501c39bc4e8a0b58590a77341882840",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f"
  },
  "verdict": "pass"
 },
 {
  "id": "real-blockers",
  "attempt": 3,
  "revision": "005bf1f82d+dirty",
  "digest": "a50152ab66752ea8b81d7bde1755c8e89f083fb2d2ca09ca152f332670624e01",
  "resolution": "Rechecked after review fixes to the local review commands, work order wording and a pr-await comment.",
  "observed": "Listed suites and linters pass; the throwaway-repository trace gives the same outcomes.",
  "evidence": [
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/review-first-base-advance/fixup.log": "f2a48d1c64f14263920b643063d86c780501c39bc4e8a0b58590a77341882840",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.log": "8fe56cb20034693ad448e37d70a29452616941ddedb8525ccda03b4a91f45e26",
   "~/.cache/kdev-control/runs/review-first-base-advance/trace.sh": "776fef2ec70b465de2a42125c41a7db6ed0ef63cc07fa99f347ac16375615c3f"
  },
  "verdict": "pass"
 }
]
```
