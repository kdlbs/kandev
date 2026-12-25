---
id: "01-inline"
specification_version: 1
title: "Keep commit summaries inline"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMMIT-FILE-NAV-001
acceptance_criteria:
  - AC-UI-COMMIT-FILE-NAV-001.14
system_design:
  - ../../specs/ui/system-design/commit-file-navigation.md
---

# Task 01: Keep commit summaries inline

## Summary

Replace the narrow desktop and phone stack with one flexible line.
Preserve keyboard access and independent touch actions.

## In scope

Commit summary geometry and its existing Playwright regressions.

## Out of scope

Other Changes sections, Git data, action permissions and inline file layout.

## Acceptance

- Keep the subject, supplied counts and Open commit aligned at rest without overflow.
- Keep eligible actions reachable without moving the next row or clipping the toggle.
- Preserve expansion across dock resize and the phone detail sheet entry.

## ASCII UI preview

UI-01: Changes > Commits, desktop and phone, AC-UI-COMMIT-FILE-NAV-001.14.
[Full preview](plan.md#ascii-ui-preview).

```text
Before  o a3c3967 feat(costs): index...
        +706 -150                   [>]
After   o a3c3967 feat(co... +706 -150 [>]
```

The subject yields space. Keep the separate open icon and 44px phone targets.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/commit-row.tsx",
    "apps/web/components/task/commit-row.test.tsx",
    "apps/web/e2e/tests/git/commit-file-navigation.spec.ts",
    "apps/web/e2e/tests/git/changes-panel-narrow-dock.ts",
    "apps/web/e2e/tests/git/changes-panel-roots.ts",
    "apps/web/e2e/tests/git/changes-panel-multi-repo-indent.spec.ts",
    "apps/web/e2e/tests/git/git-changes-panel.spec.ts",
    "apps/web/e2e/tests/git/mobile-commit-file-navigation.spec.ts"
  ],
  "scenarios": [
    {
      "id": "dock",
      "owner": "01-inline",
      "ac": ["AC-UI-COMMIT-FILE-NAV-001.14"],
      "setup": "Long local subject with +706 -150 and all eligible actions; PR-only commit without counts",
      "action": "Resize through 299, 300 and 368px content widths, test 194 and 268px docks, tab through actions, hover, leave and widen while expanded",
      "expected": "One line with a visible subject, exact supplied counts at rest, no invented counts, stable next row and reachable actions. Widening restores subject space and retains expansion.",
      "check": "Chromium bounding boxes, elementFromPoint, aria-expanded and screenshots",
      "surfaces": ["desktop/narrow","desktop/focus","desktop/hover","desktop/restored","desktop/provider"]
    },
    {
      "id": "phone",
      "owner": "01-inline",
      "ac": ["AC-UI-COMMIT-FILE-NAV-001.14"],
      "setup": "Long subject in mobile Changes on Pixel 5",
      "action": "Expand Commits, tap the toggle then Open commit",
      "expected": "Inline summary, files below it, independent detail sheet, contained 44px targets and no horizontal overflow",
      "check": "Mobile Chrome computed flex direction, centerlines, target bounds and screenshots",
      "surfaces": ["phone/summary","phone/expanded","phone/detail"]
    }
  ]
}
```

## Verification

For UI-01 compare screenshots and vertical centers at rest and after pointer
leave. Replace the old 299px two-line expectation with the compact 300px
height bound (26px row). Check no subject collapse or overlap at 194px with
all local controls focused in turn. Retain hit testing and scroll stability;
only expect metadata when displayed. Check phone controls inside the row and
compare computed direction on either side of 768px as well as on Pixel 5.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/commit-row.test.tsx)
export CAPTURE_PR_ASSETS=1
export TMPDIR="$(realpath "${TMPDIR:-/tmp}")"
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/git/commit-file-navigation.spec.ts tests/git/changes-panel-multi-repo-indent.spec.ts tests/git/git-changes-panel.spec.ts -- --grep 'commit-file-navigation.spec.ts|changes-panel-multi-repo-indent.spec.ts|PR-only commit uses GitHub details'
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/git/mobile-commit-file-navigation.spec.ts
git diff --check
```

## Files likely touched

`apps/web/components/task/commit-row.tsx` and the scenario's narrow dock
helper and desktop/mobile navigation specs.

## Dependencies

None.

## Risks

An invisible action strip can starve the subject. Keep keyboard focus usable
when reclaiming that space; do not clip the entire row.

## Parallelism

`sequential`

## Inputs

[Requirement](../../specs/ui/requirements/commit-file-navigation.md) and
[inline design](../../specs/ui/system-design/commit-file-navigation.md#inline-commit-files-in-changes).

## Results

Before the change the Chromium navigation test measured a 34px toggle at
299px instead of 18px. The first integrated run also found missing worktrees
in the session summary and movement from other sections loading. Read the
ready environment, use the canonical macOS temp path for cleanup and compare
adjacent row offsets. At 194px the invisible action strip initially left
zero subject width; collapse it until hover or focus. Compare widened and
narrow subjects with the pointer off the row in both measurements.

The Verification commands passed on the dirty checkout: frozen install,
9 Vitest cases, 4 Chromium cases, 1 mobile-chrome case and diff check.
Web typecheck and changed-file lint passed. Captures are local and ignored.

```json
[
  {
    "id":"dock","attempt":1,"revision":"4852921e10+dirty","digest":"be7a117aa85fda65b4b480d69daf8190b17ea0ddf0b1fab3a10ddb983a932acb",
    "observed":"Chromium: 18px toggle at 299, 300 and 368px. Expansion survived widening. At 194px Tab and hover exposed the local actions without shifting adjacent rows. Provider time and Open remained separate. Phone sizing switched at 767/768px.",
    "verdict":"pass","evidence":["apps/web/test-results/commit-rows/commit-file-navigation--commit-summary-299.png"],
    "sha256":{
      "apps/web/test-results/commit-rows/commit-file-navigation--commit-summary-299.png":"6fbd89ee11e4f0d492257b8fe812fcace410c9d0013cb89eed8a426b52beed4c",
      "apps/web/test-results/commit-rows/commit-file-navigation--narrow-commit-focus.png":"f3a2b9a076edeeca56c557102fc43fbf801da7b4fef89168606700e58392bdda",
      "apps/web/test-results/commit-rows/commit-file-navigation--narrow-commit-hover.png":"97109f08dc1ea56a918851d94e6f935f5152a6f2eeeec3d02c7bf7247a76f440",
      "apps/web/test-results/commit-rows/commit-file-navigation--narrow-commit-leave.png":"f03255acd9572cd0f649c2a62f3d2913900a8bafaf706e4cc92ce1ec63649175",
      "apps/web/test-results/commit-rows/git-changes-panel--provider-commit-194-hover.png":"e1d8ed0aeaea9a83eb44211b1c6af0658c56a77f2c51bdba906ce27e36d51d29"
    },
    "review":{
      "desktop/narrow":{"capture":"apps/web/test-results/commit-rows/commit-file-navigation--commit-summary-299.png","simplicity_verdict":"pass","simplicity":"Read stats without opening the commit.","visual_verdict":"pass","visual":"SHA, shortened subject, +706 -150 and icon share one line."},
      "desktop/focus":{"capture":"apps/web/test-results/commit-rows/commit-file-navigation--narrow-commit-focus.png","simplicity_verdict":"pass","simplicity":"Tab reaches Reset directly.","visual_verdict":"pass","visual":"Focus outline is visible beside Open."},
      "desktop/hover":{"capture":"apps/web/test-results/commit-rows/commit-file-navigation--narrow-commit-hover.png","simplicity_verdict":"pass","simplicity":"Three commands replace metadata without a menu.","visual_verdict":"pass","visual":"Subject and controls remain separate."},
      "desktop/restored":{"capture":"apps/web/test-results/commit-rows/commit-file-navigation--narrow-commit-leave.png","simplicity_verdict":"pass","simplicity":"Counts return without a click.","visual_verdict":"pass","visual":"Both counts fit before Open."},
      "desktop/provider":{"capture":"apps/web/test-results/commit-rows/git-changes-panel--provider-commit-194-hover.png","simplicity_verdict":"pass","simplicity":"Open is available without local commands.","visual_verdict":"pass","visual":"Time is clear of the clipped subject."}
    }
  },
  {
    "id":"phone","attempt":1,"revision":"4852921e10+dirty","digest":"be7a117aa85fda65b4b480d69daf8190b17ea0ddf0b1fab3a10ddb983a932acb",
    "observed":"Pixel 5 emulation: counts and message aligned, both controls at least 44px high. Closing the sheet retained the expanded list and tapping the file focused its header.",
    "verdict":"pass","evidence":["apps/web/test-results/commit-rows/mobile-commit-file-navigation--mobile-commit-summary.png"],
    "sha256":{
      "apps/web/test-results/commit-rows/mobile-commit-file-navigation--mobile-commit-summary.png":"58af438371c0d80386a4a8142de08c0a1bd2de44c170bd3ccf632dc84f3eb425",
      "apps/web/test-results/commit-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-inline.png":"a5fe07add70026e991e91a6cc0e03f792107883af611d0de3485eb4a91174279",
      "apps/web/test-results/commit-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-detail.png":"be7e84b7dc389cd7dc45bd268ef7bd4f013c3e43c517ddb053f7e4c4787e3fdd"
    },
    "review":{
      "phone/summary":{"capture":"apps/web/test-results/commit-rows/mobile-commit-file-navigation--mobile-commit-summary.png","simplicity_verdict":"pass","simplicity":"No swipe needed to find Open.","visual_verdict":"pass","visual":"One centered row with counts and icon visible."},
      "phone/expanded":{"capture":"apps/web/test-results/commit-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-inline.png","simplicity_verdict":"pass","simplicity":"Tap reveals files in place.","visual_verdict":"pass","visual":"Files start below the summary without overlap."},
      "phone/detail":{"capture":"apps/web/test-results/commit-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-detail.png","simplicity_verdict":"pass","simplicity":"Close returns to the list.","visual_verdict":"pass","visual":"Full subject readable in the sheet with visible Close."}
    }
  },
{
  "id": "dock",
  "attempt": 2,
  "revision": "4852921e10+dirty",
  "digest": "132c16ea918c25ee59d86aac271d83e860d90bea3afd7418f970ad8617230728",
  "observed": "Chromium: 18px toggle at 299, 300 and 368px. Expansion survived widening. At 194px Tab and hover exposed the local actions without shifting adjacent rows. Provider time and Open remained separate. Phone sizing switched at 767/768px.",
  "verdict": "pass",
  "evidence": [
    "apps/web/test-results/pr-rows/commit-file-navigation--commit-summary-299.png"
  ],
  "sha256": {
    "apps/web/test-results/pr-rows/commit-file-navigation--commit-summary-299.png": "51f91ec3fcda9bcd3dec511f96d531fe54b5c15473b1155513703ef1de4cda3e",
    "apps/web/test-results/pr-rows/commit-file-navigation--narrow-commit-focus.png": "bd420cc8bb238fff3ce273bce7935b5ccbb45660f9127bc85270dc96934c9ac8",
    "apps/web/test-results/pr-rows/commit-file-navigation--narrow-commit-hover.png": "1f997d346f33794c06e84b97d7cac615b76f7fc79e4e64ca36f235f687d52d3b",
    "apps/web/test-results/pr-rows/commit-file-navigation--narrow-commit-leave.png": "628621f285c83e6136074c72cd6a6c068c1b88cd2a49afa12c2575b4d2210ef6",
    "apps/web/test-results/pr-rows/git-changes-panel--provider-commit-194-hover.png": "242042420fc7f62ab25c61dfa73faeed930586c3f03271c6caa55529130a476f"
  },
  "review": {
    "desktop/narrow": {
      "capture": "apps/web/test-results/pr-rows/commit-file-navigation--commit-summary-299.png",
      "simplicity_verdict": "pass",
      "simplicity": "Read stats without opening the commit.",
      "visual_verdict": "pass",
      "visual": "SHA, shortened subject, +706 -150 and icon share one line."
    },
    "desktop/focus": {
      "capture": "apps/web/test-results/pr-rows/commit-file-navigation--narrow-commit-focus.png",
      "simplicity_verdict": "pass",
      "simplicity": "Tab reaches Reset directly.",
      "visual_verdict": "pass",
      "visual": "Focus outline is visible beside Open."
    },
    "desktop/hover": {
      "capture": "apps/web/test-results/pr-rows/commit-file-navigation--narrow-commit-hover.png",
      "simplicity_verdict": "pass",
      "simplicity": "Three commands replace metadata without a menu.",
      "visual_verdict": "pass",
      "visual": "Subject and controls remain separate."
    },
    "desktop/restored": {
      "capture": "apps/web/test-results/pr-rows/commit-file-navigation--narrow-commit-leave.png",
      "simplicity_verdict": "pass",
      "simplicity": "Counts return without a click.",
      "visual_verdict": "pass",
      "visual": "Both counts fit before Open."
    },
    "desktop/provider": {
      "capture": "apps/web/test-results/pr-rows/git-changes-panel--provider-commit-194-hover.png",
      "simplicity_verdict": "pass",
      "simplicity": "Open is available without local commands.",
      "visual_verdict": "pass",
      "visual": "Time is clear of the clipped subject."
    }
  },
  "resolution": "Repeated the managed run and inspected fresh captures after extracting the row group class for lint."
},
{
  "id": "phone",
  "attempt": 2,
  "revision": "4852921e10+dirty",
  "digest": "132c16ea918c25ee59d86aac271d83e860d90bea3afd7418f970ad8617230728",
  "observed": "Pixel 5 emulation: counts and message aligned, both controls at least 44px high. Closing the sheet retained the expanded list and tapping the file focused its header.",
  "verdict": "pass",
  "evidence": [
    "apps/web/test-results/pr-rows/mobile-commit-file-navigation--mobile-commit-summary.png"
  ],
  "sha256": {
    "apps/web/test-results/pr-rows/mobile-commit-file-navigation--mobile-commit-summary.png": "21d3650aa860aa54d7a91f2926ccc809916678eb4e06e20b412d8c9041e62286",
    "apps/web/test-results/pr-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-inline.png": "c123c9629064efa28040413146fd8418b02e1c8deba4b328973e98310fbefb1c",
    "apps/web/test-results/pr-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-detail.png": "d775e9990eb203e2385aa1ec43a7cdb6b9242e9f4b70fd29daf981b74dac3369"
  },
  "review": {
    "phone/summary": {
      "capture": "apps/web/test-results/pr-rows/mobile-commit-file-navigation--mobile-commit-summary.png",
      "simplicity_verdict": "pass",
      "simplicity": "No swipe needed to find Open.",
      "visual_verdict": "pass",
      "visual": "One centered row with counts and icon visible."
    },
    "phone/expanded": {
      "capture": "apps/web/test-results/pr-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-inline.png",
      "simplicity_verdict": "pass",
      "simplicity": "Tap reveals files in place.",
      "visual_verdict": "pass",
      "visual": "Files start below the summary without overlap."
    },
    "phone/detail": {
      "capture": "apps/web/test-results/pr-rows/mobile-commit-file-navigation--commit-file-navigation-mobile-detail.png",
      "simplicity_verdict": "pass",
      "simplicity": "Close returns to the list.",
      "visual_verdict": "pass",
      "visual": "Full subject readable in the sheet with visible Close."
    }
  },
  "resolution": "Repeated the managed run and inspected fresh captures after extracting the row group class for lint."
}
]
```
