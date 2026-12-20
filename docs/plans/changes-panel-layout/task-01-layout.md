---
id: "01-layout"
specification_version: 1
title: "Stabilize timeline layout"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-ROOTS-001
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
acceptance_criteria:
  - AC-UI-CHANGES-ROOTS-001.5
  - AC-UI-CHANGES-ROOTS-001.6
  - AC-UI-CHANGES-ROOTS-001.7
---

# Task 01 – Stabilize timeline layout

## Summary

Keep repository headings and commits aligned in the shared timeline.
Use the existing layout and virtual measurement paths.

## In scope

Extend the shared repository fixture with overflowing commit history.
Implement the three changes in the [technical approach](plan.md#technical-approach).

## Out of scope

Git data, permissions, new controls and nested scrolling.

## Acceptance

- Headings travel with their rows, including after keyboard focus.
- Hover preserves vertical geometry and exposes eligible actions.
- At 194px, the desktop dock keeps commit identity and metadata separate and
  leaves open/actions usable on hover and by keyboard.
- Only neighboring headings receive the extra gap.

## ASCII UI preview

### UI-01 Changes in the task workbench

```text
Before scrolling defect     Desktop after scrolling     Narrow desktop dock
[v repo A over commit]        abc123 Fix... 5d [open]      abc1234 Investigate...
[> repo B]                  [> repo B]                      +1 -0 [open][edit][revert][reset]
[> repo C]                  [> repo C]

Phone Changes
abc123 Fix... [open]
+8 -2
[> repo B]
[> repo C]
```

The toolbar stays outside the scrolling list. Heading A has left the view.
The hover line replaces stats with time and eligible actions without moving B.
The narrow dock keeps the identity on one line and reserves its metadata/action
line before hover or keyboard focus. Labels and spacing are illustrative. Check
scrolling, hover and separation against criteria 5 through 7 in the rendered
journeys below. Phone keeps
the full-height MobileChangesPanel for deep lists, one safe-area-aware
scroll region and 44px targets for expanding and opening commits.

See the [full preview](plan.md#ascii-ui-preview) for AC-UI-CHANGES-ROOTS-001.5, AC-UI-CHANGES-ROOTS-001.6, AC-UI-CHANGES-ROOTS-001.7.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/changes-timeline-model.ts",
    "apps/web/components/task/changes-timeline-viewport.tsx",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/components/task/commit-row.tsx",
    "apps/web/components/task/changes-timeline-model.test.ts",
    "apps/web/components/task/changes-timeline-repository-spacing.test.ts",
    "apps/web/components/task/changes-root-header.tsx",
    "apps/web/components/task/changes-timeline-history-model.ts",
    "apps/web/components/task/mobile/mobile-changes-panel.tsx",
    "apps/web/e2e/tests/git/changes-panel-roots.ts",
    "apps/web/e2e/tests/git/changes-panel-narrow-dock.ts",
    "apps/web/e2e/tests/git/changes-panel-multi-repo-indent.spec.ts",
    "apps/web/e2e/tests/task/mobile-changes-panel.spec.ts"
  ],
  "scenarios": [
    {
      "id": "scroll",
      "ac": ["AC-UI-CHANGES-ROOTS-001.5"],
      "owner": "01-layout",
      "setup": "Use two roots with enough history to overflow Changes",
      "action": "Scroll by more than a heading height, cross roots and reverse, then focus a disclosure by keyboard",
      "expected": "Heading travels with rows or unmounts, commits stay unobscured and focus returns to the correct root",
      "check": "Compare heading displacement with scroll delta and hit-test visible commits in both projects",
      "surfaces": ["desktop/scrolled", "phone/scrolled"]
    },
    {
      "id": "hover",
      "ac": ["AC-UI-CHANGES-ROOTS-001.6"],
      "owner": "01-layout",
      "setup": "Show latest and older actionable commits with long subjects in a narrow desktop panel",
      "action": "Hover each and leave, including while partly scrolled",
      "expected": "Actions and time appear, then stats return with stable row height, next row top and scroll offset",
      "check": "Compare bounding boxes and scrollTop before, during and after hover in Chromium",
      "surfaces": ["desktop/rest", "desktop/hover", "desktop/leave"]
    },
    {
      "id": "narrow-dock",
      "ac": ["AC-UI-CHANGES-ROOTS-001.6"],
      "owner": "01-layout",
      "setup": "Open the latest local commit with all three actions and set the desktop Changes scroll owner to 194px",
      "action": "Check idle and keyboard focus, hover, and pointer leave",
      "expected": "The subject remains legible; stats or time never overlaps commit identity; open and all three actions remain hit-testable; row height, next row position and scroll offset remain stable",
      "check": "Measure subject, SHA and metadata boxes plus action hit points in Chromium",
      "surfaces": [
        "desktop/narrow-dock/rest",
        "desktop/narrow-dock/focus",
        "desktop/narrow-dock/hover",
        "desktop/narrow-dock/leave"
      ]
    },
    {
      "id": "gap",
      "ac": ["AC-UI-CHANGES-ROOTS-001.7"],
      "owner": "01-layout",
      "setup": "Start with two expanded roots",
      "action": "Collapse first then both, reopen first and reverse the sequence",
      "expected": "Adjacent bands have a 4px gap and expanded history retains its original spacing",
      "check": "Measure painted band edges and restored offsets in both projects, verify touch targets and no horizontal overflow",
      "surfaces": [
        "desktop/mixed",
        "desktop/collapsed",
        "desktop/restored",
        "phone/mixed",
        "phone/collapsed",
        "phone/restored"
      ]
    }
  ]
}
```

## Verification

Run the model regression and the shared browser assertions before editing
production files. Expect missing padding, a pinned heading, hover growth and
a zero-width subject with overlapping metadata in the 194px dock. Repeat after
the fix. The highest risk is a visible commit intercepting clicks
through a misplaced heading. Verify the commit owns the hit point and opens
the intended detail. Capture each state and compare with UI-01 using the
[UI review](../../../.agents/skills/qa/references/ui-review.md). Check phone
safe areas, keyboard focus and the single scroll region.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/changes-timeline-model.test.ts components/task/changes-timeline-repository-spacing.test.ts components/task/commit-row.test.tsx)
(cd apps/web && pnpm exec oxlint components/task/changes-timeline-model.ts components/task/changes-timeline-viewport.tsx components/task/changes-timeline-working-tree.tsx components/task/commit-row.tsx components/task/changes-timeline-model.test.ts components/task/changes-timeline-repository-spacing.test.ts e2e/tests/git/changes-panel-roots.ts e2e/tests/git/changes-panel-multi-repo-indent.spec.ts e2e/tests/task/mobile-changes-panel.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/git/changes-panel-multi-repo-indent.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-changes-panel.spec.ts -g 'keeps repository actions scoped')
git diff --check
```

## Files likely touched

- apps/web/components/task/changes-timeline-model.ts
- apps/web/components/task/changes-timeline-viewport.tsx
- apps/web/components/task/changes-timeline-working-tree.tsx
- apps/web/components/task/commit-row.tsx
- apps/web/components/task/changes-timeline-model.test.ts
- apps/web/components/task/changes-timeline-repository-spacing.test.ts
- apps/web/e2e/tests/git/changes-panel-roots.ts
- apps/web/e2e/tests/git/changes-panel-narrow-dock.ts
- apps/web/e2e/tests/git/changes-panel-multi-repo-indent.spec.ts
- apps/web/e2e/tests/task/mobile-changes-panel.spec.ts

## Dependencies

None.

## Risks

Avoid doubling history padding or clipping wrapped PR links.

## Parallelism

sequential

## Inputs

[Repository requirements](../../specs/ui/requirements/changes-repository-sections.md)
and [responsive rendering](../../specs/ui/system-design/changes-repository-sections.md#responsive-rendering).
Reuse existing history spacing and focus handling.

## Resume

```json
{
  "progress": "Fixed the 194px desktop dock overlap with a rendered geometry and hit-target regression for idle, keyboard focus, hover and leave. Focused web tests are 31/31; changed-file Oxlint, formatting, desktop Chromium and mobile Chrome journeys pass. The phone retains its stacked identity and stats layout.",
  "files": "apps/web/components/task/commit-row.tsx; apps/web/e2e/tests/git/changes-panel-narrow-dock.ts; apps/web/e2e/tests/git/changes-panel-roots.ts; apps/web/e2e/tests/git/changes-panel-multi-repo-indent.spec.ts; docs/plans/changes-panel-layout/plan.md; docs/plans/changes-panel-layout/task-01-layout.md",
  "evidence": "Fresh desktop, phone, unit, lint, formatting and diff-check logs plus reviewed captures are under ~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/. The pre-fix narrow regression measured a zero-width subject; the final run passes at 194px. Hosted CI will rerun on the pushed head.",
  "remaining": "Hosted CI and exact-head review must be refreshed on draft PR #6049 after delivery. Keep the PR draft while those results are pending.",
  "next": "Report the pushed SHA, refreshed screenshots and fresh CI state to the reviewer; leave readiness and merge decisions to Delivery."
}
```

## Results

```json
[
  {
    "id": "scroll",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "c532a3857b15f99244e4c043b0215dfbd18e84a72d2ebc2285e099f95e9790e0",
    "observed": "Five post-fix Chromium runs and one mobile-chrome run ended at the 180-second Playwright deadline before the unmounted virtual row was guarded. A partial phone scrolled capture was produced. The intentional Stage all index-lock toast is fixture behavior, not the timeout cause.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-01.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-02.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-03.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-04.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-05.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-mobile-chrome-01.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-pr-assets-manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-timeline-scrolled.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-01.log": "da01561a80a0533a196cf5c6331fd4f5ac2b3f9a5d09ff4155d64d16c4a90fcf",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-02.log": "f272d7950b0c91e2fa0101bc30d289fede2b69c7617a92cae89d077182d02e38",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-03.log": "bad3bb14c24afa0065e3f2a9906a4269551ea9aecf23001c12774133a840d802",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-04.log": "bd203837f3ef101ecffbc2374a654b41a07f28040023fcb6aa93d01c0d5b596e",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-05.log": "152559bb023218cface33da2c3eb83d457d760c7f3f8230cee8b4f9ff50f7299",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-mobile-chrome-01.log": "56a12cd23d7b88d82ad6ecb34d20656288306f6bdfa3e5f7d9cedef2e9ac5d30",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-pr-assets-manifest.json": "ad12d45ade772162d987fdde8822d0cd65e642c08427b629d039c8ac896e741d",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-timeline-scrolled.png": "bc8f8813612d93992f8f66259d6ab3af85a890eb01974d97114c826d86f49494"
    },
    "verdict": "blocked"
  },
  {
    "id": "scroll",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "5b36f59041639d3ee25dcf792fa3c753fab9d4fce3e53a0ba7a6f1ece27b3b40",
    "resolution": "Added a visibility guard before measuring virtual rows and scrolled to mounted controls before reading them. The final Chromium and mobile-chrome cases passed with commit hit tests for both repositories.",
    "observed": "Desktop Chromium passed, mobile Chrome passed, and the final desktop capture run passed. Headings moved with the list; the visible commit center in each repository hit its own row; keyboard focus remained on the disclosure through scrolling.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/checks-summary.md",
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.DsLHBZuR.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-hit-test-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-capture-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-hit-test-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-assets-manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-assets-manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-timeline-scrolled.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-timeline-scrolled.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-08-hit-point-timeout.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-09-virtual-history-timeout.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-10-secondary-toggle-timeout.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/checks-summary.md": "00651018a4ad95aa3ee7883b99f964663dbc52307abd0688d1631530990160fd",
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.DsLHBZuR.log": "f5592566f539062f97bb5289e24efc22c133ebe9f5d4e280ff611a860883df5b",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-hit-test-pass.log": "a0bbff5d33b85d5ebab5351e1e1c17520bddd7cf9a89a84d356d91b18a2bdedf",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-capture-pass.log": "bf622185d52435f24806de0c1d9abfe36ea20baaaf27053feb206ce859544057",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-hit-test-pass.log": "d9ea0aca8e4e4e45fa97019e445345b3a193d2aa5bfb8e455d2136e85669039b",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-assets-manifest.json": "7a892d1a6f9a77bd33c586968a8b02ca3723c42ddb0ebc199dade1d35948ffbf",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-assets-manifest.json": "482786379e6d237ccc8894a5480a1014f9802d19dfdc8bd0d753efeb92b84398",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-timeline-scrolled.png": "fce220930efe23b92cb4247560d367c21b2b4145324d4119ed73cabff8dfc41d",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-timeline-scrolled.png": "6fad9940b6c62502030c2aa8260dccb7862c265797e1605cb293122a6af805a4",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-08-hit-point-timeout.log": "5b11164820d5a66d2ea456e633e4a6819769f86ee6fd9b62b809e34285b9cc16",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-09-virtual-history-timeout.log": "5996cfcbbc120988eccbb87c6ba36abcd9c780f35b0ad53b21231f7b06dba3c8",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-10-secondary-toggle-timeout.log": "ef245e935a0b9285964730d491832f37a5a0df4b3dd79cebd873eed971582d75"
    },
    "review": {
      "desktop/scrolled": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-timeline-scrolled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The heading leaves view while commits stay reachable.",
        "visual_verdict": "pass",
        "visual": "Commit rows remain clear below the fixed toolbar."
      },
      "phone/scrolled": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-timeline-scrolled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long history remains accessible in the single panel scroll region.",
        "visual_verdict": "pass",
        "visual": "Rows stay readable within the phone width below the fixed toolbar."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "hover",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "c532a3857b15f99244e4c043b0215dfbd18e84a72d2ebc2285e099f95e9790e0",
    "observed": "Five post-fix Chromium runs timed out before completing the desktop hover and leave geometry checks.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-01.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-02.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-03.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-04.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-05.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-01.log": "da01561a80a0533a196cf5c6331fd4f5ac2b3f9a5d09ff4155d64d16c4a90fcf",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-02.log": "f272d7950b0c91e2fa0101bc30d289fede2b69c7617a92cae89d077182d02e38",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-03.log": "bad3bb14c24afa0065e3f2a9906a4269551ea9aecf23001c12774133a840d802",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-04.log": "bd203837f3ef101ecffbc2374a654b41a07f28040023fcb6aa93d01c0d5b596e",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-05.log": "152559bb023218cface33da2c3eb83d457d760c7f3f8230cee8b4f9ff50f7299"
    },
    "verdict": "blocked"
  },
  {
    "id": "hover",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "5b36f59041639d3ee25dcf792fa3c753fab9d4fce3e53a0ba7a6f1ece27b3b40",
    "resolution": "The action line stays mounted at opacity zero to reserve row height. Replaced the hidden/visible assertion with opacity and pointer-events checks; the latest and older commit rows then passed hover and leave geometry checks.",
    "observed": "The final Chromium and capture runs passed. Latest and older rows reveal time and available actions on hover; row height, next-row position, and scroll offset remain stable before, during, and after hover.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/checks-summary.md",
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.DsLHBZuR.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-06-hover-assertion.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-hit-test-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-capture-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-assets-manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-rest.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-hover.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-leave.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-older-rest.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-older-hover.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-older-leave.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/checks-summary.md": "00651018a4ad95aa3ee7883b99f964663dbc52307abd0688d1631530990160fd",
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.DsLHBZuR.log": "f5592566f539062f97bb5289e24efc22c133ebe9f5d4e280ff611a860883df5b",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-06-hover-assertion.log": "7023e72174cb64d29ec9c2278435e262787aff68dfef6cff3c4f290f24cde5ac",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-hit-test-pass.log": "a0bbff5d33b85d5ebab5351e1e1c17520bddd7cf9a89a84d356d91b18a2bdedf",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-capture-pass.log": "bf622185d52435f24806de0c1d9abfe36ea20baaaf27053feb206ce859544057",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-assets-manifest.json": "7a892d1a6f9a77bd33c586968a8b02ca3723c42ddb0ebc199dade1d35948ffbf",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-rest.png": "4f326f022c022830e4d73abb557ecd8aaaf6f0eb625795b42cc8169baff03162",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-hover.png": "b1d26c2c39a6a5e8668c96083f902b619814126adeed7928c9d561c28cf63676",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-leave.png": "37a0362955849bdd6187fefee28d12388d7018ce54515c7a40e2162bb355a67c",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-older-rest.png": "37a0362955849bdd6187fefee28d12388d7018ce54515c7a40e2162bb355a67c",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-older-hover.png": "e22edb0276622aa72d4b8bed57752326d8b7f5a2ca35be76d2a02b45a9008ac9",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-older-leave.png": "37a0362955849bdd6187fefee28d12388d7018ce54515c7a40e2162bb355a67c"
    },
    "review": {
      "desktop/rest": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-rest.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stats remain visible before hover.",
        "visual_verdict": "pass",
        "visual": "The row stays aligned with its neighbor."
      },
      "desktop/hover": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "Time and eligible actions appear together.",
        "visual_verdict": "pass",
        "visual": "The action line fits without growing the row."
      },
      "desktop/leave": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-leave.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stats return when the pointer leaves.",
        "visual_verdict": "pass",
        "visual": "The next row and scroll position remain stable."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "gap",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "c532a3857b15f99244e4c043b0215dfbd18e84a72d2ebc2285e099f95e9790e0",
    "observed": "The consecutive repository spacing model test passed, but the earlier desktop and phone browser attempts timed out before painted band edges and restored offsets could be confirmed.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.YeCrNMBj.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-01.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-02.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-03.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-04.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-05.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-mobile-chrome-01.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-pr-assets-manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-timeline-scrolled.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.YeCrNMBj.log": "55c3fcd5ef561de1e55cd38ece811113d0c1363abfaeaea69fcf86fa8765eedc",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-01.log": "da01561a80a0533a196cf5c6331fd4f5ac2b3f9a5d09ff4155d64d16c4a90fcf",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-02.log": "f272d7950b0c91e2fa0101bc30d289fede2b69c7617a92cae89d077182d02e38",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-03.log": "bad3bb14c24afa0065e3f2a9906a4269551ea9aecf23001c12774133a840d802",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-04.log": "bd203837f3ef101ecffbc2374a654b41a07f28040023fcb6aa93d01c0d5b596e",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-05.log": "152559bb023218cface33da2c3eb83d457d760c7f3f8230cee8b4f9ff50f7299",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-mobile-chrome-01.log": "56a12cd23d7b88d82ad6ecb34d20656288306f6bdfa3e5f7d9cedef2e9ac5d30",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-pr-assets-manifest.json": "ad12d45ade772162d987fdde8822d0cd65e642c08427b629d039c8ac896e741d",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-timeline-scrolled.png": "bc8f8813612d93992f8f66259d6ab3af85a890eb01974d97114c826d86f49494"
    },
    "verdict": "blocked"
  },
  {
    "id": "gap",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "5b36f59041639d3ee25dcf792fa3c753fab9d4fce3e53a0ba7a6f1ece27b3b40",
    "resolution": "The first browser gap assertion measured header controls, including existing vertical padding. Changed the geometry check to compare the painted repository band edges, which verifies the designed 4px row padding.",
    "observed": "Desktop and phone checks passed in mixed, fully collapsed, and restored states. Expanded contents returned to their original offsets; phone tap targets remained 44px.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/checks-summary.md",
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.DsLHBZuR.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-07-gap-measurement.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-hit-test-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-capture-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-hit-test-pass.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-assets-manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-assets-manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-mixed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-collapsed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-restored.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-mixed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-collapsed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-restored.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/checks-summary.md": "00651018a4ad95aa3ee7883b99f964663dbc52307abd0688d1631530990160fd",
      "~/.cache/kdev-control/runs/changes-panel-layout/kandev-run.web-test.DsLHBZuR.log": "f5592566f539062f97bb5289e24efc22c133ebe9f5d4e280ff611a860883df5b",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-chromium-07-gap-measurement.log": "c540c402ab98c350549aeeca427d6900dfcd57b4fcd2b32038ada01396df6449",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-hit-test-pass.log": "a0bbff5d33b85d5ebab5351e1e1c17520bddd7cf9a89a84d356d91b18a2bdedf",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-capture-pass.log": "bf622185d52435f24806de0c1d9abfe36ea20baaaf27053feb206ce859544057",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-hit-test-pass.log": "d9ea0aca8e4e4e45fa97019e445345b3a193d2aa5bfb8e455d2136e85669039b",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-assets-manifest.json": "7a892d1a6f9a77bd33c586968a8b02ca3723c42ddb0ebc199dade1d35948ffbf",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-assets-manifest.json": "482786379e6d237ccc8894a5480a1014f9802d19dfdc8bd0d753efeb92b84398",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-mixed.png": "a221fad4330842df73b20aff2e7e279a74f1079dd500612f4292cf536e672f1b",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-collapsed.png": "95e612490b0d46959efa1b78fc077e346dae2f367cd325d00fdca54282ca534f",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-restored.png": "80770b5306a93f98ce6277d88d995e0164ddd986d206d21ee2268036f0108ae3",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-mixed.png": "f75ef5c30c1b928cf0b0645065e945ae6928f69d51cec87810c031e19d42ed88",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-collapsed.png": "b635b442643edc8592d817a359dd0d43100085fc75288c3915301e4130dce86e",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-restored.png": "e0a614f506235a375753aadac5981a3ac1eed0fe7c91bef0958b7e15cf412f43"
    },
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expanded and collapsed roots remain easy to distinguish.",
        "visual_verdict": "pass",
        "visual": "A consistent gap separates adjacent bands."
      },
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both root controls remain visible when collapsed.",
        "visual_verdict": "pass",
        "visual": "Collapsed bands are separated by the 4px gap."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expanded contents return without extra section spacing.",
        "visual_verdict": "pass",
        "visual": "Restored rows align beneath each repository heading."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both roots and their PR links remain reachable.",
        "visual_verdict": "pass",
        "visual": "Labels fit inside the phone viewport with a visible gap."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both collapsed root controls remain reachable.",
        "visual_verdict": "pass",
        "visual": "Adjacent bands retain a consistent gap without horizontal overflow."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Root contents return to their prior layout.",
        "visual_verdict": "pass",
        "visual": "The repository bands remain separated and readable."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "scroll",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "8b89aa1208f9077d43b5a758771ddb713f5e1c080d0bc9acd9b9f9b776b47401",
    "resolution": "The commit hook caught the changed-file line limit on the combined model test file. Moved the spacing case into its own focused test file and reran the regression, lint, formatting, and public desktop and phone journeys.",
    "observed": "The public Chromium and mobile Chrome repository journeys each passed. Headings moved with their content, focused disclosure stayed attached through scrolling, and visible commit hit points belonged to their rows.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/focused-vitest-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/changed-oxlint-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/format-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-implementation-recheck.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-implementation-recheck.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/docs-validation-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/spec-lint-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/focused-vitest-final.log": "7f53196ad1a0839beb45313b6832f719ef102d7302125f480104df7e88f83bc0",
      "~/.cache/kdev-control/runs/changes-panel-layout/changed-oxlint-final.log": "7da421e4a2b034c1ab6d04e31fd088ee17403bbc01198842d3a72e55af004be8",
      "~/.cache/kdev-control/runs/changes-panel-layout/format-final.log": "ea3436c195becbea2e779f48378c68c160a08619a7ae6ac6d87af6daf67d9b7c",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-implementation-recheck.log": "73a216c493359a885d15000772c66f40dfd57712f0bf8a895e75f35ba048303d",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-implementation-recheck.log": "f1eb109ee2367a4d1b51cd90a306b53a2c98eee9929572e69626dd2d71995b70",
      "~/.cache/kdev-control/runs/changes-panel-layout/docs-validation-final.log": "12843504cee34698c712ede439e1232055c85c2707126292418b272b73338710",
      "~/.cache/kdev-control/runs/changes-panel-layout/spec-lint-final.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/pr-capture-changes-panel--timeline-desktop-scrolled.png": "05124b4dacb4afe26f9a6d48a162a7a3281f7ad7fcebf43c4235d56cc9ed2f34",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/mobile-pr-capture-changes-panel--timeline-phone-scrolled.png": "09043b2d288d85a9ef4a91d93f1ade232857ae3c30600c00c8517f233220563f"
    },
    "review": {
      "desktop/scrolled": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/pr-capture-changes-panel--timeline-desktop-scrolled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The heading leaves view while commits remain reachable.",
        "visual_verdict": "pass",
        "visual": "The list remains clear under the fixed toolbar."
      },
      "phone/scrolled": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/mobile-pr-capture-changes-panel--timeline-phone-scrolled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long history remains accessible in the single panel scroll region.",
        "visual_verdict": "pass",
        "visual": "Rows stay readable within phone width under the fixed toolbar."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "hover",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "8b89aa1208f9077d43b5a758771ddb713f5e1c080d0bc9acd9b9f9b776b47401",
    "resolution": "The commit hook caught the changed-file line limit on the combined model test file. Moved the spacing case into its own focused test file and reran the regression, lint, formatting, and public desktop and phone journeys.",
    "observed": "The public Chromium repository journey passed. Latest and older rows reveal time and available actions on hover; row height, following row position, and scroll offset remain stable before, during, and after hover.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/focused-vitest-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/changed-oxlint-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/format-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-implementation-recheck.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-desktop-capture.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/focused-vitest-final.log": "7f53196ad1a0839beb45313b6832f719ef102d7302125f480104df7e88f83bc0",
      "~/.cache/kdev-control/runs/changes-panel-layout/changed-oxlint-final.log": "7da421e4a2b034c1ab6d04e31fd088ee17403bbc01198842d3a72e55af004be8",
      "~/.cache/kdev-control/runs/changes-panel-layout/format-final.log": "ea3436c195becbea2e779f48378c68c160a08619a7ae6ac6d87af6daf67d9b7c",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-implementation-recheck.log": "73a216c493359a885d15000772c66f40dfd57712f0bf8a895e75f35ba048303d",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-desktop-capture.log": "14de646a4af7907ff1a4447f521d98aa53f26136e696534d1556a57d3ab9b595",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-rest.png": "4f326f022c022830e4d73abb557ecd8aaaf6f0eb625795b42cc8169baff03162",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/pr-capture-changes-panel--commit-0-hover.png": "6017ba8bd48a2dfb8e98a75a11f017d90ab0132a1db1b864e0b2dc4b47dd93e2",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-leave.png": "37a0362955849bdd6187fefee28d12388d7018ce54515c7a40e2162bb355a67c"
    },
    "review": {
      "desktop/rest": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-rest.png",
        "simplicity_verdict": "pass",
        "simplicity": "Commit statistics remain visible before hover.",
        "visual_verdict": "pass",
        "visual": "The commit row stays aligned with its neighbor."
      },
      "desktop/hover": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/pr-capture-changes-panel--commit-0-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "Time and eligible actions appear together.",
        "visual_verdict": "pass",
        "visual": "The action line fits without growing the row."
      },
      "desktop/leave": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-commit-latest-leave.png",
        "simplicity_verdict": "pass",
        "simplicity": "Statistics return when the pointer leaves.",
        "visual_verdict": "pass",
        "visual": "The next row and scroll position remain stable."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "gap",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "8b89aa1208f9077d43b5a758771ddb713f5e1c080d0bc9acd9b9f9b776b47401",
    "resolution": "The commit hook caught the changed-file line limit on the combined model test file. Moved the spacing case into its own focused test file and reran the regression, lint, formatting, and public desktop and phone journeys.",
    "observed": "The public Chromium and mobile Chrome repository journeys each passed. Painted bands retained a visible 4px gap in mixed and collapsed lists, and reopening roots restored the original content offset; phone targets remained 44px.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/focused-vitest-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/changed-oxlint-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/format-final.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-implementation-recheck.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-implementation-recheck.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-desktop-capture.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-phone-capture.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/focused-vitest-final.log": "7f53196ad1a0839beb45313b6832f719ef102d7302125f480104df7e88f83bc0",
      "~/.cache/kdev-control/runs/changes-panel-layout/changed-oxlint-final.log": "7da421e4a2b034c1ab6d04e31fd088ee17403bbc01198842d3a72e55af004be8",
      "~/.cache/kdev-control/runs/changes-panel-layout/format-final.log": "ea3436c195becbea2e779f48378c68c160a08619a7ae6ac6d87af6daf67d9b7c",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-implementation-recheck.log": "73a216c493359a885d15000772c66f40dfd57712f0bf8a895e75f35ba048303d",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-final-implementation-recheck.log": "f1eb109ee2367a4d1b51cd90a306b53a2c98eee9929572e69626dd2d71995b70",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-desktop-capture.log": "14de646a4af7907ff1a4447f521d98aa53f26136e696534d1556a57d3ab9b595",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-phone-capture.log": "cade0d892ed81a5ac64c7b4e6651da56c56c719e58cf8515d8a2958d521f5d9b",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/pr-capture-changes-panel--root-gap-mixed.png": "c180aa611d6f149f6c392eb4686ddf91279d1175b5f10f746ba07a3288c972ab",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-collapsed.png": "95e612490b0d46959efa1b78fc077e346dae2f367cd325d00fdca54282ca534f",
      "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-restored.png": "80770b5306a93f98ce6277d88d995e0164ddd986d206d21ee2268036f0108ae3",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/mobile-pr-capture-changes-panel--root-gap-mixed.png": "5dc095a3288404d419c4e326a8e8b6bf0c878b7009a3e4533856dd0828b83aea",
      "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-collapsed.png": "b635b442643edc8592d817a359dd0d43100085fc75288c3915301e4130dce86e",
      "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/mobile-pr-capture-changes-panel--root-gap-restored.png": "29aa94eb62a074d761e8c2674f46cd154b020e41500cc2d202e54feffdb377f7"
    },
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/pr-capture-changes-panel--root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expanded and collapsed roots remain easy to distinguish.",
        "visual_verdict": "pass",
        "visual": "A consistent gap separates adjacent bands."
      },
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both root controls remain visible when collapsed.",
        "visual_verdict": "pass",
        "visual": "Collapsed bands are separated by the 4px gap."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/desktop-final-root-gap-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expanded contents return without extra section spacing.",
        "visual_verdict": "pass",
        "visual": "Restored rows align beneath each repository heading."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/mobile-pr-capture-changes-panel--root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both roots and their PR links remain reachable.",
        "visual_verdict": "pass",
        "visual": "Labels fit within phone width with a visible gap."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/phone-root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both collapsed root controls remain reachable.",
        "visual_verdict": "pass",
        "visual": "Adjacent bands retain a consistent gap without horizontal overflow."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/draft-pr-assets/mobile-pr-capture-changes-panel--root-gap-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Root contents return to their prior layout.",
        "visual_verdict": "pass",
        "visual": "Repository bands remain separated and readable."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "narrow-dock",
    "attempt": 1,
    "revision": "d74b1035602658a5a1e82c667aade29f28c5c0a1 + working tree",
    "digest": "e6b9090a06a9ce3373990e0a6b8c101e56608f419aae6186706fd4a8a0e31b48",
    "observed": "The regression was red against the pre-fix row at the 194px scroll-owner width: the subject was 0px, diff stats crossed the SHA, and hover time started over the SHA.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/run.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/rest.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/keyboard.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/hover.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/red-subject-overlap.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/red-subject-overlap.log": "ed19c46c8c174eb2248ac150913f59452c69488e4061de7ab7ff39eacc439782",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/run.log": "c170ff4b9940e8a47f6f76c3a821a13e3ef6bb54975587e5aa0ea9d8c98324d2",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/rest.png": "2a391a48e2a8048ee97109c0dd057903f90f68321028c08012a79de85aa868f1",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/keyboard.png": "04fab8bca3abb30cc238ada2fd1120a732f4af9215cd7edfe7cb267bde79551f",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/probe/hover.png": "cffe58fe75ba922ec97f8f21c139242f8a8031eb0b28be4f3a9680fb83c8373f"
    },
    "verdict": "blocked"
  },
  {
    "id": "narrow-dock",
    "attempt": 2,
    "revision": "d74b1035602658a5a1e82c667aade29f28c5c0a1 + working tree",
    "digest": "e6b9090a06a9ce3373990e0a6b8c101e56608f419aae6186706fd4a8a0e31b48",
    "resolution": "Made the existing wide timeline assertions account for commits where stats or commit time are unavailable. Kept the new latest-commit regression strict and required both metadata and actions to remain disjoint.",
    "observed": "The first integration run reached an older commit with no time element; a prior run also reached one without stats. The fixture logged an index-lock error during a staging action. These assumptions were removed from the generic older-row loop; the narrow latest-row checks remain explicit.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/narrow-dock-stats-assumption.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/narrow-dock-fixture-assumption.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/narrow-dock-stats-assumption.log": "b626c780eafd0041711785ba5708e5322c44f1cdc4a1a556753954da55351377",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/narrow-dock-fixture-assumption.log": "6a2dcf2901965bdfc3afe640016b139ede0cd420a3ed445c09db485c3fca7e19"
    },
    "verdict": "blocked"
  },
  {
    "id": "narrow-dock",
    "attempt": 3,
    "revision": "fa007305a32aee3cd29430fcb1cf6d29bddc3a6a",
    "digest": "e6b9090a06a9ce3373990e0a6b8c101e56608f419aae6186706fd4a8a0e31b48",
    "resolution": "Refreshed narrow-dock evidence from the exact post-commit candidate fa007305a32aee3cd29430fcb1cf6d29bddc3a6a.",
    "observed": "At 194px, post-commit Chromium passes geometry and hit-target checks in idle, keyboard focus, hover and leave states. The subject stays visible, metadata is below identity, the open control and all three actions remain reachable, and row geometry and scroll offset stay stable. The post-commit phone journey preserves its stacked commit layout.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-rest.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-focus.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-hover.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-leave.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/mobile-changes-panel--expanded.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md": "53542babefe37549d6a98c59729856f21cf26e50154e19c1515ca2cfe034d37d",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log": "28c0a26b3586a411622a610bcf35962804307da42aa4fa858709c8a4a547d2c0",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log": "83ee1bcfd4714cc41300ded2082f6d80f8553e0bf02ef4ef575f93a510838dbb",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log": "79e43e72a6d38dfabef330b66799c8fb995c973e2d9b7bd99a4b04af2e955aed",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/manifest.json": "19482676b3c70cd21dae387fbff23a48f6a93ea88880431a188e5e6cf2d901d9",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-rest.png": "320776dd3450ce7bf10266d2731374fa27ee46d4378d616fa732fb68c3d0d29f",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-focus.png": "590ed7dcdd184cf088bc53dbbe473e92663c0fa1379c3ac9348bc419ddb535da",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-hover.png": "9f4d4f36e825647fe82aca25b941dff56e9a77610a78b576a9e7fb942f8c54bd",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-leave.png": "626971b7efdafde877f8299612bb8f7716840545ee572b3ee538c9dcf24db821",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/mobile-changes-panel--expanded.png": "25990bfb4d816a788fd94808f0774c29197248f4dc66b1e8254c23772fa769db"
    },
    "review": {
      "desktop/narrow-dock/rest": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-rest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The subject remains visible above the stats and action line.",
        "visual_verdict": "pass",
        "visual": "Identity, metadata and all controls occupy separate hit regions."
      },
      "desktop/narrow-dock/focus": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard focus reveals each action without moving the row.",
        "visual_verdict": "pass",
        "visual": "All four actions are visible and hit-testable."
      },
      "desktop/narrow-dock/hover": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "Relative time replaces stats alongside the action group.",
        "visual_verdict": "pass",
        "visual": "The hover line remains separate from the commit identity."
      },
      "desktop/narrow-dock/leave": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/changes-panel-multi-repo-indent--narrow-commit-leave.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stats return after the pointer leaves.",
        "visual_verdict": "pass",
        "visual": "The next row and scroll position remain stable."
      },
      "phone/commits": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-published-assets/mobile-changes-panel--expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Phone commit subjects remain above their statistics.",
        "visual_verdict": "pass",
        "visual": "The phone stack remains readable with touch-sized open controls."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "scroll",
    "attempt": 4,
    "revision": "fa007305a32aee3cd29430fcb1cf6d29bddc3a6a",
    "digest": "e6b9090a06a9ce3373990e0a6b8c101e56608f419aae6186706fd4a8a0e31b48",
    "resolution": "Refreshed scroll evidence from the exact post-commit candidate fa007305a32aee3cd29430fcb1cf6d29bddc3a6a.",
    "observed": "The exact post-commit desktop Chromium and mobile Chrome journeys pass; both virtual headings follow the list and commit hit tests identify the correct rows.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--timeline-desktop-scrolled.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--timeline-phone-scrolled.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md": "53542babefe37549d6a98c59729856f21cf26e50154e19c1515ca2cfe034d37d",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log": "28c0a26b3586a411622a610bcf35962804307da42aa4fa858709c8a4a547d2c0",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log": "83ee1bcfd4714cc41300ded2082f6d80f8553e0bf02ef4ef575f93a510838dbb",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log": "79e43e72a6d38dfabef330b66799c8fb995c973e2d9b7bd99a4b04af2e955aed",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/manifest.json": "299b6a3d1285bff356fa5a221bf20d418fbe2dec92e8de7684740001292f70f2",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/manifest.json": "483743e7638be4d628a252fab0dcb09159349ef7724ed3f63226be19d84453ae",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--timeline-desktop-scrolled.png": "b2ed1bd286fce2a72e368cf370e5dd7e2910d2ffab88cd1e90f9990fde1476f4",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--timeline-phone-scrolled.png": "85faee678c3c62c2d4062aa462f627cf4e76538a42ef8b198328f3a8bf683802"
    },
    "review": {
      "desktop/scrolled": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--timeline-desktop-scrolled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The heading leaves view while commit rows remain reachable.",
        "visual_verdict": "pass",
        "visual": "Rows remain clear below the fixed toolbar."
      },
      "phone/scrolled": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--timeline-phone-scrolled.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long history remains accessible in one panel scroll region.",
        "visual_verdict": "pass",
        "visual": "Rows remain readable below the fixed toolbar."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "hover",
    "attempt": 4,
    "revision": "fa007305a32aee3cd29430fcb1cf6d29bddc3a6a",
    "digest": "e6b9090a06a9ce3373990e0a6b8c101e56608f419aae6186706fd4a8a0e31b48",
    "resolution": "Refreshed hover evidence from the exact post-commit candidate fa007305a32aee3cd29430fcb1cf6d29bddc3a6a.",
    "observed": "The exact post-commit Chromium journey passes; idle stats, hover time/actions and leave state keep row height, following-row position and scroll offset stable.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-rest.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-hover.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-leave.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md": "53542babefe37549d6a98c59729856f21cf26e50154e19c1515ca2cfe034d37d",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log": "28c0a26b3586a411622a610bcf35962804307da42aa4fa858709c8a4a547d2c0",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log": "83ee1bcfd4714cc41300ded2082f6d80f8553e0bf02ef4ef575f93a510838dbb",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log": "79e43e72a6d38dfabef330b66799c8fb995c973e2d9b7bd99a4b04af2e955aed",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/manifest.json": "299b6a3d1285bff356fa5a221bf20d418fbe2dec92e8de7684740001292f70f2",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-rest.png": "2c40850f38893b6c0f5fb1ee3bab39dde100c3153f6026065807d10a92f08f79",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-hover.png": "d5e239154142d8c5fd053735b0038748ce47ef8ff21cba43e42dfaea68d986f8",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-leave.png": "0d34ba63b0ff11af055e3b61066e1c71b4f8ab57da8866bfb244ce84a5f745b0"
    },
    "verdict": "pass",
    "review": {
      "desktop/rest": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-rest.png",
        "simplicity_verdict": "pass",
        "simplicity": "Commit statistics remain visible before hover.",
        "visual_verdict": "pass",
        "visual": "The commit row stays aligned with its neighbor."
      },
      "desktop/hover": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-hover.png",
        "simplicity_verdict": "pass",
        "simplicity": "Time and eligible actions appear together.",
        "visual_verdict": "pass",
        "visual": "The action line fits without growing the row."
      },
      "desktop/leave": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--commit-0-leave.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stats return after the pointer leaves.",
        "visual_verdict": "pass",
        "visual": "The next row and scroll position remain stable."
      }
    }
  },
  {
    "id": "gap",
    "attempt": 4,
    "revision": "fa007305a32aee3cd29430fcb1cf6d29bddc3a6a",
    "digest": "e6b9090a06a9ce3373990e0a6b8c101e56608f419aae6186706fd4a8a0e31b48",
    "resolution": "Refreshed gap evidence from the exact post-commit candidate fa007305a32aee3cd29430fcb1cf6d29bddc3a6a.",
    "observed": "The exact post-commit desktop Chromium and mobile Chrome journeys pass; neighboring repository bands keep a 4px gap and reopened rows retain spacing and touch targets.",
    "evidence": [
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/manifest.json",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-mixed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-collapsed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-restored.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-mixed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-collapsed.png",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-restored.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-checks-summary.md": "53542babefe37549d6a98c59729856f21cf26e50154e19c1515ca2cfe034d37d",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop.log": "28c0a26b3586a411622a610bcf35962804307da42aa4fa858709c8a4a547d2c0",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile.log": "83ee1bcfd4714cc41300ded2082f6d80f8553e0bf02ef4ef575f93a510838dbb",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/final-commit-hooks.log": "79e43e72a6d38dfabef330b66799c8fb995c973e2d9b7bd99a4b04af2e955aed",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/manifest.json": "299b6a3d1285bff356fa5a221bf20d418fbe2dec92e8de7684740001292f70f2",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/manifest.json": "483743e7638be4d628a252fab0dcb09159349ef7724ed3f63226be19d84453ae",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-mixed.png": "2385dddebb8c6aba4c767abb237441735e4c4392c0c15188a9a0612b29f69382",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-collapsed.png": "8ce07c11dacc5a29ef8e6300a859cec6e57bf17b655d49ced59608ad20516cb6",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-restored.png": "608509066e54026eadd79576d610c719ecf8fa8de023b401d40d184c8ed5b03e",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-mixed.png": "89d52e7707185687f2a3fb02e0d4d878625dfd00ac7cbcb92d6c375d8fc523bd",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-collapsed.png": "0121ab722eeccca16f249b6d2d7a87e4fdda00d98cda869495a1bac1932a5bd0",
      "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-restored.png": "995855c8dca0953e1083917dd611fe4ca5125b2417361e14331e4b0421483501"
    },
    "verdict": "pass",
    "review": {
      "desktop/mixed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expanded and collapsed roots remain easy to distinguish.",
        "visual_verdict": "pass",
        "visual": "A consistent gap separates adjacent bands."
      },
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both root controls remain visible when collapsed.",
        "visual_verdict": "pass",
        "visual": "Collapsed bands remain separated by four pixels."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-desktop/changes-panel-multi-repo-indent--root-gap-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expanded contents return without extra section spacing.",
        "visual_verdict": "pass",
        "visual": "Restored rows align beneath each repository heading."
      },
      "phone/mixed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both roots and their PR links remain reachable.",
        "visual_verdict": "pass",
        "visual": "Labels fit inside phone width with a visible gap."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both collapsed root controls remain reachable.",
        "visual_verdict": "pass",
        "visual": "Bands remain separated without horizontal overflow."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/changes-panel-layout/review-ca84/post-commit-mobile/mobile-changes-panel--root-gap-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Root contents return to their prior layout.",
        "visual_verdict": "pass",
        "visual": "The repository bands remain separated and readable."
      }
    }
  }
]
```
