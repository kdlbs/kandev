---
created: 2026-12-26
status: implemented
requirements:
  - REQ-CI-VERIFY-002
system_design:
  - ../../specs/ci/system-design/review-first-verification.md
legacy_specs: []
---

# Implementation Plan: Review-first base advancement

## Overview

Remove the rule that main movement alone requires branch refresh or CI restart.
Keep the publisher and admission bound to exact hosted tested-SHA markers.
Align human and agent instructions, make local merge-compatibility review
progressive and advisory, and report a regenerated merge SHA as the actual
missing-evidence blocker.

## Scope

### In scope

- Update `AC-CI-VERIFY-002.1` and its system design with exact-SHA and
  regenerated-merge recovery rules.
- Align `CONTRIBUTING.md` and
  `.agents/skills/feature-workflow/references/ci.md` so live-tip movement
  alone does not call for rebase, label cycling or reruns.
- Make `.agents/skills/pr-fixup/references/merge-conflicts.md` progressive:
  inspect mergeability and hosted evidence first; then use merge-tree and
  paths/contracts; create a detached checkout and run an existing focused
  local test only for material integration risk. Keep these checks advisory.
- Fix base-specific pending guidance in `.github/scripts/full-ci-gate.py`
  and base-advance reporting in `scripts/pr-await`. The current gate,
  admission and evidence rules remain strict.
- Keep `scripts/pr-state` field meanings and exact evidence consumers clear.
  Add regressions for same-candidate live-tip movement and regenerated SHA
  with missing current markers.

### Out of scope

- Cross-SHA reuse, compatibility attestations or an alternate admission path.
- Changes to publisher evidence decisions, #6284 / local quick-admission
  identity or exact-SHA checks, `ci_evidence.py`, or merge-group requirements.
- A publisher-side fork-association fallback. Missing or ambiguous publisher
  association remains an identity blocker.
- Branch rules/settings, live label writes, PR updates, hosted reruns,
  workflow dispatch, approval changes, merges, new workflows or status contexts.
- Edits to parent or sibling worktrees. Integrate their shared-file changes
  only after they are available in the implementation branch.

## Technical approach

A live-tip-only scenario is no refresh: PR head and tested merge SHA are
unchanged, required hosted checks carry successful exact markers, and GitHub
reports mergeable/clean. A pending quick check never proves base drift.
`MERGEABLE/BLOCKED` can reflect a required check or review hold; it is not
itself a conflict.

If GitHub regenerates `merge_commit_sha` at the same head, old checks remain
attributed to their own tested SHA. The strict gate and admission continue to
require markers for the new current SHA. If those markers are absent, remain
blocked and name the missing/current pending checks. Wait for already-running
current-SHA checks; otherwise recover only the required missing or failed
checks under the existing authorization. After all six current quick markers
and review eligibility pass, admit at most one full set through the existing
request path. Do not automatically rebase, cycle the label or loop admission.

For local integration review, first inspect GitHub mergeability and existing
hosted markers, then run `git merge-tree --write-tree` for the PR-recorded and
live base snapshots and compare changed paths/shared contracts. A disjoint,
conflict-free case needs no isolated checkout, dependency installation or
test. A material shared-contract interaction may justify an existing focused
local test on a synthetic merge. That result informs the reviewer only; it
cannot satisfy a required hosted exact-SHA marker, Full CI admission or merge
group.

Historical #6279 records head
`bd64c7f2e2b5d640eb9b718d452d98e864fae128`, tested merge
`25516d064bbb1ce0be635b8a42cef8681c198077`, actual first parent
`7c758edb95e22746a1b5c09edb651948a4314c26`, later main
`7ca90f46b3a770c22ad6133067f065fd4689276b`, and merge
`ce3a7f5f2fd7dbc2a26c72fcfa3563b5bfdc0007`. It shows no later quick/Full CI
run for that head. It does not show that the old result tested the later main
or supply a current exact marker.

## Targeted recovery details

Capture one current snapshot before diagnosing a regenerated SHA:

```bash
gh api repos/<owner>/<repo>/pulls/<PR> \
  --jq '{head_sha:.head.sha,recorded_base_sha:.base.sha,merge_sha:.merge_commit_sha}'
scripts/pr-state --compact <PR>
scripts/pr-await <PR> --mode quick-checks --format json
```

Match each required quick run to this PR and source head. For each matching
run, inspect its jobs and `Verify tested revision <github.sha>` step:

```bash
gh api repos/<owner>/<repo>/actions/runs/<run-id>/jobs --paginate \
  --jq '.jobs[] | {id,name,status,conclusion,markers:[.steps[] | select(.name | startswith("Verify tested revision ")) | {name,status,conclusion}]}'
```

Compare the marker SHA with the snapshot's `merge_sha`; retain the run's source
head and the tested merge's actual first parent separately. Let matching
current-SHA jobs finish. Retry a diagnosed failed job only through the
existing authorized retry policy, for example `gh run rerun <run-id> --failed`
for a failed current-head run. Never rerun an older-SHA run to make its result
look current. If no existing authorized job can produce the missing current
markers, report the PR head, recorded base, live base tip, current merge SHA,
missing check names and actual check/review state; explicitly say that no
authorized current-SHA producer is available and remain blocked. Do not
dispatch a workflow, cycle a label or use local checks as a substitute. Once
all six exact quick markers and review eligibility exist, the standard
explicitly authorized Full CI request may proceed once through its existing
path.

Coordination: #6269 is merged in `8439cce20e`; #6284 is merged at current
`origin/main` `98caf844ea` (on #6283 `8b8ef74eb8`). The parent-local guidance
change owns action-first request/progress descriptions and final-read behavior;
preserve those when fixing only the stale base-specific advice. #6284 keeps
current-SHA admission strict, verifies the merge's first parent for backend
static comparison, and has an admission-only fork association fallback. Do not
duplicate these changes or add that fallback to the publisher. A missing
publisher association is an identity/evidence hold, not a base-drift diagnosis.

## Tests

- `AC-CI-VERIFY-002.1`: Full CI Gate succeeds without refresh when source
  head, tested merge SHA and successful hosted markers are unchanged despite
  live-tip movement.
- `AC-CI-VERIFY-002.1`: a regenerated merge SHA without its own hosted
  markers stays pending before admission; old markers do not count, the message
  names the real check state, and no branch/label/CI loop is suggested.
- `AC-CI-VERIFY-002.1`: quick admission still denies stale/missing current
  markers and a merge SHA that changes during its snapshot; publisher
  association ambiguity and absent evidence still fail closed.
- `AC-CI-VERIFY-002.1`: `pr-await` does not add a base-only blocker when the
  exact current gate is green, and still blocks on a pending current-SHA check,
  approval/review hold, conflict or unknown mergeability.
- `AC-CI-VERIFY-002.1`: local disjoint-path review invokes no detached
  checkout/install/test. A distinct shared-contract case with disjoint paths
  invokes only an existing focused local check; neither local result satisfies
  hosted exact-SHA evidence.
- `ci_evidence_test.py` and merge-group tests retain exact marker and
  synthetic-SHA requirements.

## Work orders

- [x] [Task 01: Remove base-only refresh advice](task-01-preserve-valid-evidence.md)

## Decisions

- 2026-12-26, user: publish this work stacked on #6286 (persistent
  `run-full-ci` label, on top of #6289). Criterion `AC-CI-VERIFY-002.1`,
  scenario `regenerated-sha-before-admission`. A rerun keeps its original SHA,
  so the earlier "report and remain blocked" outcome had no way forward. When
  nothing ran for a regenerated SHA, recovery is now a manual, authorized PR
  branch update; without that authority it stays blocked. Live-tip movement
  alone still needs no update. This supersedes the recovery text under
  Targeted recovery details, the label-cycle guidance and the earlier size
  figure in Risks. All scenarios are rechecked on the stacked candidate.

## Verification results

Task 01 is done. Its Results record the checks. Hosted CI has not run.

## Risks

- The system design integrated at `98caf844ea` is 32,555 bytes: 213 bytes
  below the 32 KiB limit and 313 bytes smaller than the earlier 32,868-byte
  integration of the #6284 version. The parent owns the separate guidance size
  budget; preserve this compact replacement when integrating.
- A local clean merge-tree or focused test cannot prove a hosted run tested a
  generated merge SHA. Missing current markers remain blocked.
- A missing/ambiguous association, changed source, actual failed check,
  approval/trust hold or merge-group SHA remains strict.
