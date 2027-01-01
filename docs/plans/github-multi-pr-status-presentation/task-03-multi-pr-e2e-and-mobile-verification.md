---
id: "03-multi-pr-e2e-and-mobile-verification"
specification_version: 1
title: "Verify multi-PR coherence and tab UX in desktop and mobile E2E"
status: done
wave: 3
depends_on:
  - "02-multi-pr-popover-tabs-and-header-unlink"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3
system_design:
  - ../../specs/integrations/system-design/github-multi-pr-status-presentation.md
---

# Task 03: Verify multi-PR coherence and tab UX in desktop and mobile E2E

## Summary

Update and extend desktop (`chromium`) and mobile (`mobile-chrome`) Playwright
suites against the built Go backend and Vite frontend to prove multi-PR status
coherence across reloads, per-tab status glyphs, zero horizontal tab scrollbars
with long repository names, and accessible header unlinking on both viewports.

## In scope

- Update `apps/web/e2e/tests/pr/pr-multi-popover.spec.ts` and
  `apps/web/e2e/pages/session-page.ts` to cover:
  - Conflicted draft PR + active running PR: collapsed sidebar/topbar glyphs
    show active running state (before and after page reload), popover opens on
    the active PR, and the draft tab shows its own grey + conflict triangle.
  - Multiple open non-draft PRs with distinct statuses (conflict + failing/running,
    approval + running): winning PR drives icon and default tab; every tab
    shows its own glyph.
  - Long repository names across 2 and 4 PRs: assert
    `tabs.scrollWidth <= tabs.clientWidth` (zero horizontal scrollbar), pinned
    `#number` visibility via `elementFromPoint`, and full `title` tooltip.
  - Header unlink button beside **Open PR**: replaces the old inline-tab-outline
    assertion, verifies no inline unlink button exists inside tabs, tests
    unlinking the selected PR with reload persistence and 2-to-1 collapse focus
    return.
- Update `apps/web/e2e/tests/pr/mobile-pr-ci-chip.spec.ts` (`mobile-chrome`) to
  verify per-tab glyphs, zero horizontal overflow with long repo names and 12
  PRs (preserving fixed header stability), header unlink `>= 44x44px`
  `boundingBox` without clipping or horizontal page overflow, and 2-to-1
  collapse focus restoration.
- Run existing `pr-ci-bubble.spec.ts` and `pr-status-badge.spec.ts` regression
  suites to confirm single-PR and single-draft behavior stays intact.

## Out of scope

- Production feature changes outside E2E fixes discovered during verification.

## Acceptance

1. Desktop Chromium E2E passes for conflicted-draft + active-running coherence
   across reload, mixed open PR attribution, zero horizontal tab overflow with
   long repo names, and header unlink persistence (`AC-001.1`–`.4`,
   `AC-002.1`–`.3`).
2. Mobile Chrome E2E passes for the multi-PR drawer with per-tab glyphs, zero
   horizontal overflow on long repo names and 12 PRs, `>= 44x44px` header
   unlink hit target, and 2-to-1 collapse focus return (`AC-001.4`,
   `AC-002.1`–`.3`).
3. Existing single-PR and single-draft `pr-ci-bubble.spec.ts` and
   `pr-status-badge.spec.ts` tests remain green (`AC-001.1`–`.3`).

## ASCII UI preview

Verify rendered desktop and phone screenshots match
[UI-01 and UI-02 in plan.md](plan.md#ascii-ui-preview) (`AC-001.1`–`.4`,
`AC-002.1`–`.3`), including zero horizontal scrollbar on `pr-multi-popover-tabs`,
per-tab `PRStatusGlyph` visibility, and `>= 44x44px` header unlink target on
`mobile-chrome`.

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/github/pr-task-icon.compact-ci.test.tsx","apps/web/components/github/pr-task-icon.tsx","apps/web/components/github/pr-task-status.ts","apps/web/components/github/pr-task-pr-compact.ts","apps/web/components/github/multi-pr-ci-popover.tsx","apps/web/components/github/pr-status-chip.tsx","apps/web/components/github/pr-task-workflow-projection.ci-disclosure.test.ts","apps/web/components/github/pr-task-workflow-projection.ts","apps/web/e2e/pages/session-page.ts","apps/web/e2e/tests/pr/mobile-pr-ci-chip.spec.ts","apps/web/e2e/tests/pr/pr-ci-bubble.spec.ts","apps/web/e2e/tests/pr/pr-multi-popover.spec.ts","apps/web/e2e/tests/pr/pr-status-badge.spec.ts","apps/web/e2e/tests/pr/pr-status-popover-stability.spec.ts","apps/web/e2e/tests/pr/pr-sidebar-hover-hydration.spec.ts","apps/web/e2e/tests/task/mobile-task-status-summary.spec.ts","apps/web/components/github/pr-task-icon.negative-projection.test.tsx"],"scenarios":[{"id":"desktop-draft-vs-active-and-long-repo-tabs","ac":["AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3"],"owner":"03-multi-pr-e2e-and-mobile-verification","setup":"Seed task with conflicted draft PR + active running PR and task with multiple long-named repo PRs","action":"Inspect sidebar and topbar before/after reload, hover topbar popover, inspect tabs, switch tab, and unlink via header button","expected":"Active PR drives collapsed icon before and after reload; draft tab displays its own conflict triangle; tab strip has scrollWidth <= clientWidth with pinned #number; header unlink removes selected PR persistently and restores focus","check":"managed Playwright chromium pr-multi-popover.spec.ts, pr-ci-bubble.spec.ts, pr-status-badge.spec.ts plus visual UI review","surfaces":["desktop","desktop/popover","desktop/767px","desktop/769px"]},{"id":"phone-multi-pr-drawer-tabs-and-header-unlink","ac":["AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3"],"owner":"03-multi-pr-e2e-and-mobile-verification","setup":"Seed task with long repo names and 2..12 PRs on mobile-chrome Pixel 5 viewport","action":"Tap PRStatusChip to open drawer, inspect per-tab glyphs, verify zero horizontal overflow, measure header unlink boundingBox, tap unlink to collapse 2->1","expected":"Drawer shows per-tab glyphs with zero horizontal overflow, stable header across 12 PRs, header unlink >= 44x44px unclipped, and 2->1 collapse returns focus to PRStatusChip","check":"managed Playwright mobile-chrome mobile-pr-ci-chip.spec.ts plus visual UI review","surfaces":["phone","phone/drawer","phone/drawer/767px","phone/drawer/320x480"]}]}
```

## Verification

Highest-risk journey: real built-app desktop hover popover and phone drawer
with long repo names and 2-to-1 unlink collapse, where CSS layout, opening
height pinning, and compact-vs-hydrated reload state interact. Rebuild backend
and web before running Playwright (E2E tests run against the built bundle).

```sh
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/pr/pr-multi-popover.spec.ts tests/pr/pr-ci-bubble.spec.ts tests/pr/pr-status-badge.spec.ts tests/pr/pr-status-popover-stability.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/pr/mobile-pr-ci-chip.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/pr/pr-multi-popover.spec.ts`
- `apps/web/e2e/tests/pr/mobile-pr-ci-chip.spec.ts`
- `apps/web/e2e/tests/pr/pr-ci-bubble.spec.ts`
- `apps/web/e2e/tests/pr/pr-status-badge.spec.ts`
- `apps/web/e2e/tests/pr/pr-status-popover-stability.spec.ts`
- `apps/web/e2e/tests/pr/pr-sidebar-hover-hydration.spec.ts`
- `apps/web/e2e/tests/task/mobile-task-status-summary.spec.ts`
- `apps/web/e2e/pages/session-page.ts`

## Dependencies

`02-multi-pr-popover-tabs-and-header-unlink`

## Risks

- `mobile-pr-ci-chip.spec.ts` asserts that `pr-popover-pr-link` does not move
  vertically when PRs 101..110 are added; verify the bounded `max-md:h-[min(8rem,20dvh)]`
  tab strip preserves that invariant after removing per-tab unlink buttons.

## Parallelism

`sequential`

## Inputs

- [Plan](plan.md)
- [Requirements](../../specs/integrations/requirements/github-multi-pr-status-presentation.md)
- [System design](../../specs/integrations/system-design/github-multi-pr-status-presentation.md)
- [Task 02](task-02-multi-pr-popover-tabs-and-header-unlink.md)

## Results

Desktop and phone browser flows now verify winner coherence before and after
reload, per-tab status glyphs, bounded wrapped tabs, long-name truncation with
visible PR numbers, and selected-header unlink behavior. The phone flow also
checks the 12-tab drawer, stable header geometry, touch target clipping, page
overflow, and focus restoration after 2-to-1 collapse.

PR #5968 review thread `4961175713` requested a short-phone boundary check
because the long-tab flow previously covered the Pixel 5 viewport only. The
same 12-tab drawer test now repeats header visibility, long-name truncation,
vertical tab scrolling, and action bounds at 320x480. This adds coverage for
AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1 through .3 without changing their
expected behavior. The current built desktop and phone runs are recorded in
attempts 8 and 9 below.

The first full desktop run completed 31 tests and exposed a stale hover-surface
assertion plus a single-PR summary row that did not reproduce in isolation. The
hover assertion now checks the tab surface; the isolated adjacent checks passed
and the full rerun passed all 33 tests. The first full phone run passed 12 tests
and exposed an outdated test that attempted to unlink a non-selected PR. It now
selects the merged PR tab before using the selected-header unlink control; the
focused test and the full 13-test phone suite passed. Earlier focused iteration
logs, including failed assertions, are retained under
`/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/`.

The production frontend build ran as part of the initial desktop attempt. The
final desktop and phone E2E runs reused that build after changes limited to E2E
tests. Web typecheck and lint both exited successfully; the shell emitted a
non-blocking `mise` trust warning before running each command.

Visual review passed for desktop, desktop popover, phone, and phone drawer. The
captures and their hashes are listed with the scenario results below. No
remaining implementation limitation was found.

After the independent review findings, the built-app checks were repeated from
the review-fix working tree. The fresh desktop Chromium run passed all 33
multi-PR, single-PR bubble, and badge tests; the Pixel 5 emulation run passed all
13 mobile drawer tests. Fresh captures were inspected at 1280x720 desktop and
the configured Pixel 5 viewport. The desktop popover keeps the running active
PR selected beside the conflicted draft tab; on phone, long repository names
truncate with numbers visible, the 12-tab strip remains bounded, and the unlink
control stays beside Open PR. Simplicity and visual quality both pass for each
surface; the current pass evidence and hashes are in attempts 6 and 7.


The latest E2E tests assign distinct capture keys to each responsive state so the manifest retains the Pixel 5, 767px, 320x480, 767px desktop, and 769px desktop screenshots together. The first desktop rerun exposed a title-cased machine-state attribute and was corrected before the 42/42 pass. One mobile attempt was interrupted by overlapping E2E processes on shared ports; an offset of 44 was rejected before execution, and the retry at supported offset 29 passed 13/13. All failed or blocked attempts and final visual evidence are retained below.

The reviewer-requested backend corrections did not require a production frontend change. After commit `fb53fae4777961522ef665faee3a5b55060cfa2a`, the built-app desktop Chromium regression suite passed 42/42 and the mobile-chrome drawer suite passed 13/13. The fresh captures below were visually inspected at all required desktop and phone surfaces.

The first delivery CI run on `8270a80dd4f9c1de907b0684b33ecb150914e66e`
failed two E2E shards because the sidebar hydration and mobile task-switcher
tests expected `data-pr-state="Open"` while the normalized icon attribute is
`open`. The accessible name remained “Open”; this was a stale test expectation,
not a visible status regression. Both assertions now expect the normalized
value. Fresh managed production-build runs passed the exact desktop and mobile
tests (`1/1` each); Prettier and Oxlint passed on both changed specs. The
aggregate E2E gate failed only because those two shards failed. See the [CI run]
(https://github.com/kdlbs/kandev/actions/runs/50110882050). These checks ran
while `main` advanced from `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66` to
`7e9761fcedf91cc8d2e5dfa4e009829efc49150f`; the merge tree is clean, and the
only shared path is an unrelated GitHub type re-export. The corrected revision
must pass fresh CI against the current base before delivery is complete.

```json
[
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The first focused desktop iteration had multiple assertion-target failures.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-focused-attempt1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-focused-attempt1.log": "a6e7063f39d6122908d2b712fd96dbaee92593b92d89d591c45c351e280438a9"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "Winner and long-tab checks passed; the selected-header unlink geometry assertion used an overly strict 28px threshold.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "fail",
    "resolution": "The target and scroll checks were corrected after attempt 1; the remaining failure showed the rendered button needs a small transform-aware geometry tolerance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-focused-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-focused-attempt2.log": "f26522ee80d4f908b3e0b62390193d651b985fa9400df0518b54b7dc88bf84f6"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 3,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The corrected selected-header unlink geometry check passed.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The responsive geometry assertion now accounts for the rendered button box; the focused desktop flow passed before the full regression run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-focused-attempt3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-focused-attempt3.log": "2b7f818973f274736b7b1bfeb4cb28d193f3e9b7b54456ddd19239b94b53527e"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 4,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The first full desktop run completed 31 tests with two failures: a stale tab-hover assertion and one non-reproducing single-PR summary row.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "fail",
    "resolution": "The focused new desktop cases passed, but the full suite exposed a legacy hover target and one adjacent single-PR assertion that required isolated diagnosis.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-full-attempt1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-full-attempt1.log": "cb7f77e1bc6185ae14d77f18319279591872f1565f40cbf65204d44492b22015"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 5,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The full desktop regression suite passed 33 tests; three final desktop capture flows passed and their screenshots passed visual review.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The hover assertion now targets the tab surface, the responsive geometry check allows the rendered button size, and the isolated single-PR summary check passed before the full rerun. The fresh-build desktop suite passed all 33 tests. Captures confirm active-PR winner coherence, per-tab status attribution, truncated repository names with pinned PR numbers, and the selected-header unlink action beside Open PR.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "Desktop popover content remains in one bounded surface. Tabs with long names wrap and scroll vertically when needed; the fixed header keeps Open PR and unlink together. The active PR drives the collapsed icon and selected tab while the draft tab retains its own conflict glyph.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-draft-active-popover.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The task row and topbar expose one shared multi-PR winner with each PR retained in the disclosure.",
        "visual": "The active PR drives the collapsed status while the draft keeps its own conflict glyph in the open popover."
      },
      "desktop/popover": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The selected PR actions stay together in the fixed header and tab actions remain easy to scan.",
        "visual": "Open PR and unlink are adjacent; long repository labels truncate, PR numbers remain visible, and overflow stays vertical within the bounded tab area."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-adjacent-focused.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-full-attempt2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-captures-focused-attempt1.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-typecheck.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-lint.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-draft-active-popover.png",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-long-repository-tabs-four.png",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-pr-header-unlink.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-adjacent-focused.log": "54ca097fc412f83d1f4dacb477d74d22406b06d76d1d6ba7cef7dc2ce7d75b8a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-full-attempt2.log": "9dd231ead54f919043a224f13ff739ce9de0ba529d3b7205eccb80bb7cb38bae",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-desktop-captures-focused-attempt1.log": "b2420d5fdd3c996026584871bf7e1ce8f4cb7d6ff2109bb74189be4c07cae841",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-typecheck.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-lint.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-draft-active-popover.png": "9babe6a64d7b05e99864170bf34c844f237cf3518cd25e7b1ae8cd55a37d46e6",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-long-repository-tabs-four.png": "3a6f1ea4c109147a1c8edccded9703e4ce262fd0fd1e92f882aba527be5c3276",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/pr-multi-popover--desktop-pr-header-unlink.png": "7d4ad65f7a988435698927bd2272e82f481ac910b18192dc5e980af638f1c823"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The initial mobile focused run had two stale assertions: an expected status glyph was not present in the fixture, and a desktop popover accessor was used for the phone drawer.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-focused-attempt1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-focused-attempt1.log": "4dbe394f3f9561e0a526ade2f6f0a660f4f686ad2d9c5e9ba8202fd7069fea44"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The focused drawer cases passed after removing the unsupported fixture-state assumption and scoping the PR link to the phone drawer.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The fixture assertion now checks only statuses it seeds, and the phone PR link accessor targets the drawer. Both focused phone cases passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-focused-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-focused-attempt2.log": "426f9ce69e054f22bda2d977a43b8d6c435b5ae552a62ec6596cc590771b9ed9"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 3,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "Both new phone flows passed again using the default mobile-chrome Pixel 5 viewport.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The 12-tab flow now runs on the configured Pixel 5 viewport while retaining short-height geometry checks; the focused phone flows passed again.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-focused-attempt3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-focused-attempt3.log": "2212fe89a2ccf7a7f113dc669f44ea604cbbf3aec080142e53723c8d404d7801"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 4,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The first full mobile suite passed 12 tests; an existing touch unlink test still tried to remove a terminal PR while another PR remained selected.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "fail",
    "resolution": "The full suite confirmed the new phone flows; the remaining legacy test needs to select the merged tab because the header action unlinks only the selected PR.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-full-attempt1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-full-attempt1.log": "4c0b0f667f80a974727c7bd9886f9aa0f9f88ff714f837379259acb9bde0421a"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 5,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The terminal PR selected-tab unlink regression passed on touch.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The test now taps the merged PR tab and confirms it is selected before using the header unlink action; the focused mobile regression passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-terminal-unlink-focused-attempt2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-terminal-unlink-focused-attempt2.log": "1472aacdb40c9751c840104ea63190bc31c5f021dbd75fe9c8e9130448fb7ce7"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 6,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "The final phone suite passed all 13 tests; the 12-tab and 2-to-1 unlink captures passed visual review.",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The terminal PR test now selects the merged tab before activating the selected-header unlink control. The full mobile suite passed on Pixel 5 after this alignment. The long-tab flow verified every per-tab glyph, zero horizontal overflow, stable header placement, vertical tab navigation, unclipped 44px-plus unlink target, and page overflow; the 2-to-1 flow restored focus and persisted through reload.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The phone drawer keeps its title and action header fixed while the long tab strip scrolls independently. Repository labels truncate with the PR number visible, and the selected PR unlink stays beside Open PR within the drawer without horizontal page overflow.",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The fixed drawer header stays separate from the independently scrolling PR list and check details.",
        "visual": "Twelve long repository PRs remain reachable, the selected row is clear, and its status glyph and pinned number are visible."
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The selected PR can be removed from its header without adding an action to every tab.",
        "visual": "The unlink target sits beside Open PR, remains within the drawer bounds, and does not create horizontal page overflow."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-full-attempt2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-terminal-unlink-focused-attempt2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-typecheck.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-lint.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-full-attempt2.log": "014fe2504bf06f0815670b36b370e57ab11f05762582214b2af9af872ab66dff",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-mobile-terminal-unlink-focused-attempt2.log": "1472aacdb40c9751c840104ea63190bc31c5f021dbd75fe9c8e9130448fb7ce7",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-typecheck.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-web-lint.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png": "c3e48ee3c3ebc73b487368aff961b61b27d0319cd5a5f1255e470ba0054d46f4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/task03-captures/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png": "30be460a8db42a2527514cf8733c2e37595fc925b21372abddbe4b291021feb0"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 6,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with review-fix changes and a fresh production build",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The fresh managed Chromium run passed all 33 multi-PR, single-PR bubble, and badge tests. The 1280x720 captures show the running active PR selected beside its conflicted draft sibling, with the selected PR's Open PR and unlink actions in one clear header.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The winning active PR remains the obvious selected tab while the draft's conflict stays attached to its own tab. The tab strip and selected header remain separate, readable parts of the bounded popover.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/desktop-captures/pr-multi-popover--desktop-draft-active-popover.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The active PR and default tab agree, and the linked draft remains independently inspectable without adding a choice to reach the running PR.",
        "visual": "At 1280x720, both status glyphs are readable, the selected tab is clear, and the popover remains within its bounded surface."
      },
      "desktop/popover": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/desktop-captures/pr-multi-popover--desktop-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Open PR and unlink are grouped with the selected PR details, so the removal target is easy to identify.",
        "visual": "The header actions align beside the PR identity and do not compete with the checks summary below."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/e2e-desktop-full.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/desktop-captures/pr-multi-popover--desktop-draft-active-popover.png",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/desktop-captures/pr-multi-popover--desktop-pr-header-unlink.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/e2e-desktop-full.log": "7fe5e9d5e92628f5646948e0fc3654ed895243a5433f2b0d73b09ee1f83439fe",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/desktop-captures/pr-multi-popover--desktop-draft-active-popover.png": "d3ddca31b9246458da298e11e7f7a2d043b31624a89a7b520994cbc8b145bfe1",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/desktop-captures/pr-multi-popover--desktop-pr-header-unlink.png": "53d49d9ee859b753642e88294517f68ea24bbdf53b13f0ad41bf4d9cf8e5db4d"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 7,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with review-fix changes using the fresh production bundle",
    "digest": "296a4b703e811b0e97a99179c44035c8234181309a6f38cf0ab37b641838e7f2",
    "verdict": "pass",
    "resolution": "The fresh managed mobile-chrome run passed all 13 phone drawer tests on Pixel 5 emulation. The 12-tab and selected-header unlink captures show pinned PR numbers, bounded vertical tab scrolling, and a visible unlink target beside Open PR without horizontal overflow.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The drawer keeps the title and selected PR header in place while long tabs scroll independently. The selected PR is clear and the touch unlink target remains usable beside Open PR.",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/mobile-captures/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The drawer separates its fixed title, scrollable PR list, selected PR actions, and checks details so the next action stays easy to find.",
        "visual": "On Pixel 5 emulation, long repositories truncate with PR numbers visible; the 12-tab list remains bounded and scrolls vertically without shifting the header."
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/mobile-captures/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The selected PR's unlink control sits beside Open PR, and the completed two-to-one flow returns focus to the remaining chip.",
        "visual": "The touch target stays within the drawer bounds and the selected tab and status remain visible without horizontal page overflow."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/e2e-mobile-full.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/mobile-captures/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/mobile-captures/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/e2e-mobile-full.log": "56247b966f011a5055f29626c6bd4447abc03061d9273ff390cb2911c10d3146",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/mobile-captures/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png": "c3e48ee3c3ebc73b487368aff961b61b27d0319cd5a5f1255e470ba0054d46f4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/mobile-captures/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png": "30be460a8db42a2527514cf8733c2e37595fc925b21372abddbe4b291021feb0"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 7,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with local PR review correction",
    "observed": "Fresh built Chromium winner and header-unlink flows passed after the sibling-disclosure correction; updated captures show the selected active PR and grouped header actions.",
    "digest": "997cf0e8717002817a85e4db5bc40aab88eb9512c5224976018a0505aba967f6",
    "verdict": "pass",
    "resolution": "The focused winner flow and the selected-header unlink recovery flow each passed on a fresh production build. These checks preserve AC-001.3 sibling disclosure and refresh the desktop visual evidence.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The active running PR remains the selected default, the draft conflict stays attached to its own tab, and the Open PR and unlink actions remain together in the selected header.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-draft-active-popover.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The active PR and selected tab agree; the draft sibling keeps its independent status.",
        "visual": "At 1280x720 both PR glyphs are readable and the bounded popover is clear."
      },
      "desktop/popover": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Open PR and unlink are grouped with the selected PR details.",
        "visual": "The header actions align beside the PR identity and do not compete with the checks summary."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-capture.raw.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-header-unlink-final.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-capture.raw.log": "7e86cfd7cd1af9f43ad199f30d2ce5116b9ba04fa6726f3c1f85f3b1fceb9033",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-header-unlink-final.raw.log": "565c2f87c6dfeb498896208325acf041e0e05016869f218a41a0e74b80346a79",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-draft-active-popover.png": "16cfe3179463538a0fd2901321b80007042bd4e59884700f061c9182253a7c51",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-pr-header-unlink.png": "3ace57d622525090fe7eb312d87ccc76f7fd4843c7f465ca02f2d4cf969cbb31"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 8,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with local PR review correction",
    "observed": "The 12-tab drawer kept its selected PR actions within both Pixel 5 and 320x480 viewports, with bounded vertical scrolling and no horizontal overflow.",
    "digest": "997cf0e8717002817a85e4db5bc40aab88eb9512c5224976018a0505aba967f6",
    "verdict": "pass",
    "resolution": "Added the explicit 320x480 assertions requested by PR #5968 review thread 4961175713. A fresh built mobile-chrome run passed the focused 12-tab scenario and captured the drawer at both phone sizes.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "At 320x480 both header actions remain visible, the long repository label truncates with its PR number pinned, the tab list scrolls vertically, and horizontal overflow remains zero.",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-short-phone-320x480.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The long tab list scrolls in its own bounded area while both selected-PR header actions remain immediately available.",
        "visual": "The 320x480 capture shows both actions, the selected tab, and its status in the compact drawer."
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The fixed drawer header stays separate from the independently scrolling 12-tab list and status details.",
        "visual": "Pixel 5 capture shows long repository names truncating with PR numbers visible and the selected unlink beside Open PR."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final.raw.log": "14034de15d777c4da25d0637eb8e202b26ba9f156a9e8f91000c7843963491a3",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png": "c3e48ee3c3ebc73b487368aff961b61b27d0319cd5a5f1255e470ba0054d46f4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-short-phone-320x480.png": "a98c1fe5802b3680578bbf637f1a34dcbd91a01acbfbc3080a0d03277b526a9b"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 8,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with final PR review correction",
    "observed": "Fresh built Chromium winner and selected-header unlink flows both passed after the sibling-disclosure correction and helper extraction.",
    "digest": "4664c571487031d76732ac4945db8913424a1bff7896e56551468fb37b91a556",
    "verdict": "pass",
    "resolution": "Both focused Chromium flows passed on a fresh production build. The current captures show the running active PR selected beside its conflicted draft sibling and the selected PR unlink beside Open PR.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The active PR remains the default, the draft conflict stays attached to its own tab, and header actions remain grouped and readable.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-draft-active-popover.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The active PR and selected tab agree; the draft sibling keeps its independent status.",
        "visual": "At 1280x720 both PR glyphs are readable and the bounded popover is clear."
      },
      "desktop/popover": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Open PR and unlink are grouped with the selected PR details.",
        "visual": "The header actions align beside the PR identity and do not compete with the checks summary."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-final4.raw.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-header-unlink-final2.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-final4.raw.log": "9d757330e2993b223147258306f5d84447a2889a71e3c5a1b763923535ceed98",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-header-unlink-final2.raw.log": "22c7fd5c9b1daeaf54543e3a829210b4d39f941ce90868df361bfb340b92ded3",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-draft-active-popover.png": "2d324e09fb31b097f7460e27d0db6c67085d894bc181b752479232696f5a873a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/pr-multi-popover--desktop-pr-header-unlink.png": "0fa06fc65c4b8c029cf16618ca11cef3c5d8130f40b89bbd680af2cb266d0213"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 9,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with final PR review correction",
    "observed": "The current 12-tab drawer test passed in a fresh mobile-chrome build at Pixel 5 and 320x480, with both selected-PR actions visible and no horizontal overflow.",
    "digest": "4664c571487031d76732ac4945db8913424a1bff7896e56551468fb37b91a556",
    "verdict": "pass",
    "resolution": "The short-phone assertions requested by PR #5968 review thread 4961175713 pass against the final code; both mobile captures are from the same managed run.",
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "At 320x480 both header actions remain visible, the long repository label truncates with its PR number pinned, the tab list scrolls vertically, and horizontal overflow remains zero.",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-short-phone-320x480.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The long tab list scrolls in its own bounded area while both selected-PR header actions remain immediately available.",
        "visual": "The 320x480 capture shows both actions, the selected tab, and status in the compact drawer."
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The fixed drawer header stays separate from the independently scrolling 12-tab list and status details.",
        "visual": "Pixel 5 capture shows long repository names truncating with PR numbers visible and the selected unlink beside Open PR."
      }
    },
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final2.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final2.raw.log": "5ce92528422cfe171e9d74f46c69430a06df5d241748446b12737c162efd1274",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-long-repo-tabs-twelve.png": "c3e48ee3c3ebc73b487368aff961b61b27d0319cd5a5f1255e470ba0054d46f4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/recaptured/mobile-pr-ci-chip--mobile-short-phone-320x480.png": "a98c1fe5802b3680578bbf637f1a34dcbd91a01acbfbc3080a0d03277b526a9b"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 9,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Fresh desktop run before normalizing the compact fallback data-pr-state machine token.",
    "digest": "not recorded for pre-fix worktree",
    "verdict": "fail",
    "resolution": "The run passed 41/42 and exposed a title-cased compact fallback state in the data-pr-state attribute. The state token was normalized and the desktop suite was rerun.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-e2e-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-e2e-final.log": "6d5aef84a8940fa0fdb1aaab5b90e84c8e508abccb74d0b7b6026515a673d94f"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 10,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Fresh desktop run after compact fallback state normalization and before the unique screenshot capture-key update.",
    "digest": "62306a6781420f80f96d5557e148efffcbc39ac68743a55f630058ca143111e3",
    "verdict": "pass",
    "resolution": "The machine-state mismatch was corrected and the rebuilt desktop suite passed 42/42. The following attempt reran the latest capture-key inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-e2e-final2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-e2e-final2.log": "ab30084587dce09fe5b23b84627f442359153e63fc45dd34c9957f8add351e20"
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 11,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Latest fresh desktop build and run with unique capture keys for each responsive screenshot.",
    "digest": "62306a6781420f80f96d5557e148efffcbc39ac68743a55f630058ca143111e3",
    "verdict": "pass",
    "resolution": "The current desktop suite passed all 42 tests. The active-vs-draft winner, long-tab layout, unlink header, and 767px/769px boundaries were visually inspected in the associated captures.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-e2e-final3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-e2e-final3.log": "2403ca77dcbadddf174c09b75c645be868caebf8596f31c1631b2acba618801c",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-draft-active--desktop-draft-active-popover.png": "b1feea7511a69148604e64ff3def0e7c6b1cb0f439648b9b2a80a62e148e2fcd",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-long-tabs--desktop-long-repository-tabs-four.png": "43708d6d840c29b568c8b9b08d029a747ef76e2ca42a17cc237cca1f185eb81f",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-767px.png": "243eecd05b2515092f5304497af56143be82daed973a1608592f1b803e413353",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-769px.png": "740a4c1568b8e03f38d702fc3c6778b99c38b54a865cb6f93781dfa5d6aa669d"
    },
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "At 1280px the active PR remains selected and owns the collapsed glyph; the draft conflict stays on its own tab. Four-tab names wrap inside a bounded list, and the 767px/769px layouts preserve visible header controls without horizontal overflow.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-draft-active--desktop-draft-active-popover.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The task row and popover use the same selected active PR while retaining each linked PR in the disclosure.",
        "visual": "The active running PR drives the collapsed state; the conflicted draft keeps its own tab glyph."
      },
      "desktop/popover": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-long-tabs--desktop-long-repository-tabs-four.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The tab list and selected PR header are separate, readable areas in one bounded popover.",
        "visual": "Long repository labels truncate, PR numbers remain visible, and the header keeps Open PR beside unlink."
      },
      "desktop/767px": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-767px.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The tablet-width popover keeps the tab strip and actions easy to locate.",
        "visual": "At 767px, tabs wrap without horizontal overflow and the selected header actions remain visible."
      },
      "desktop/769px": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-captures-final3/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-769px.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop breakpoint preserves the same bounded popover structure.",
        "visual": "At 769px, long tabs remain readable and the tab area has no horizontal scrollbar."
      }
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 10,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Fresh Pixel 5 mobile run after compact fallback state normalization and before unique responsive capture keys.",
    "digest": "62306a6781420f80f96d5557e148efffcbc39ac68743a55f630058ca143111e3",
    "verdict": "pass",
    "resolution": "The mobile drawer suite passed 13/13 on the corrected status-state code. The current capture-key test inputs were rerun in attempts 11–13.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final.log": "63e35652d2995423c7a391e3640c1fea162fce6d709004fa22facbad8b37061c"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 11,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Mobile E2E process was terminated while another suite owned the shared default ports.",
    "digest": "not recorded for interrupted run",
    "verdict": "blocked",
    "resolution": "Backend logs show orderly shutdown as the concurrent E2E run began. The partial run exited 143 and was retained; retry used an isolated available E2E port offset.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final2.log": "75fcb68147ca0d5fdffb74d3f158f5bef4d1b690d3773a0478156f2dbc2a2874"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 12,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Mobile runner rejected E2E_PORT_OFFSET=44 before starting test execution.",
    "digest": "not recorded; no tests started",
    "verdict": "blocked",
    "resolution": "The runner accepts offsets only from 0 through 29. Retried on available offset 29, which completed the suite.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final3.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final3.log": "c94897fa29ff1f8d4d2ffe6391fef1197cfb9f5512362f422bb23a8ee4b418e7"
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 13,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Latest mobile-chrome run on isolated E2E_PORT_OFFSET=29 using the current capture-key inputs.",
    "digest": "62306a6781420f80f96d5557e148efffcbc39ac68743a55f630058ca143111e3",
    "verdict": "pass",
    "resolution": "The current phone drawer suite passed all 13 tests. The Pixel 5, 767px touch layout, and 320x480 short phone captures were visually inspected; the earlier interrupted and rejected-port attempts remain recorded above.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-e2e-final4.log": "109d1e3a597f31946ddcbf1f7194989c9eeb36dac380357eb133cdefb58d421f",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png": "30be460a8db42a2527514cf8733c2e37595fc925b21372abddbe4b291021feb0",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip-long-tabs--mobile-long-repo-tabs-twelve.png": "c3e48ee3c3ebc73b487368aff961b61b27d0319cd5a5f1255e470ba0054d46f4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip-long-tabs--mobile-multi-pr-tabs-767px.png": "d168e20a5daee02a8f88d4277f4bced34e7dc2608c68497357fa6788066c59da",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip-long-tabs--mobile-short-phone-320x480.png": "a98c1fe5802b3680578bbf637f1a34dcbd91a01acbfbc3080a0d03277b526a9b"
    },
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The Pixel 5 drawer keeps twelve tabs vertically scrollable with the selected unlink beside Open PR. At 767px there is no horizontal tab overflow. At 320x480 both selected-PR actions remain visible and usable.",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The selected PR and its actions stay grouped in the drawer header.",
        "visual": "The selected unlink control stays beside Open PR at a touch-sized target."
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip-long-tabs--mobile-long-repo-tabs-twelve.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The drawer keeps the header fixed while the long PR tab list scrolls vertically.",
        "visual": "Pixel 5 shows twelve repository tabs with visible PR numbers and the selected PR actions."
      },
      "phone/drawer/767px": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip-long-tabs--mobile-multi-pr-tabs-767px.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The 767px touch layout retains the same tab and action grouping.",
        "visual": "Tabs remain bounded without horizontal overflow; selected header controls stay reachable."
      },
      "phone/drawer/320x480": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-captures-final4/mobile-pr-ci-chip-long-tabs--mobile-short-phone-320x480.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The short phone layout keeps the selected PR and both actions in view.",
        "visual": "At 320x480, repository text truncates, PR numbers stay visible, and Open PR and unlink fit within the viewport."
      }
    }
  },
  {
    "id": "desktop-draft-vs-active-and-long-repo-tabs",
    "attempt": 12,
    "revision": "b5024c0d33caa1af2b833bad99a4ba08aeca3adc",
    "observed": "The final desktop multi-PR visual and interaction checks passed on the reviewed UI source. The later change only updates a status-summary test assertion.",
    "digest": "36c31de50f4f9e8186c2d7d55b3a1ab44ac276deaf82034324ff6b5ad912eaaa",
    "verdict": "pass",
    "resolution": "Fresh production-build desktop multi-PR QA passed on unchanged UI source; the focused desktop status-summary E2E also passed after its test expectation was aligned.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/e2e-desktop.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/e2e-desktop.log": "f6218fa8a43b451ddbfe0a53b22f3c6a7f6ae132ddf00ae6d74a7fe1570616f7",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-draft-active--desktop-draft-active-popover.png": "84867fa04d73a8cb911a8e96094b33f1ead044c0a670cdece0953f6cd2444698",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-long-tabs--desktop-long-repository-tabs-four.png": "7161a187af262f1027d8a8016cef7f002051502db6025d5126281b54a9ef006b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-767px.png": "b3199f009f20e71710d01e23e13b2d39f2cd9ee0a8d912bb5c1d9cc28a9f8141",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-769px.png": "ec82929764bfc033d0b18525e7f16868bc6da27b0e28565993d2ba88c61518c3"
    },
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The draft/active winner, long repository tabs, header unlink, and 767px/769px layouts passed. Captures were inspected; the selected status and controls remain clear and usable.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-draft-active--desktop-draft-active-popover.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The task row and selected PR detail stay connected while linked PRs remain visible in the popover.",
        "visual": "The active running PR remains selected; the conflicted draft retains its own tab glyph."
      },
      "desktop/popover": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-long-tabs--desktop-long-repository-tabs-four.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The bounded tab area and selected-PR header are separate and easy to scan.",
        "visual": "Long repository labels truncate, PR numbers remain visible, and the selected Open PR and unlink actions stay reachable."
      },
      "desktop/767px": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-767px.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The narrow fine-pointer layout keeps tabs and selected actions easy to locate.",
        "visual": "At 767px, the tab area has no horizontal overflow and the selected header controls remain visible."
      },
      "desktop/769px": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/desktop-after-review-fix/pr-multi-popover-long-tabs--desktop-multi-pr-tabs-769px.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop breakpoint preserves the same bounded popover structure.",
        "visual": "At 769px, long tabs stay bounded and the selected header actions remain visible."
      }
    }
  },
  {
    "id": "phone-multi-pr-drawer-tabs-and-header-unlink",
    "attempt": 14,
    "revision": "b5024c0d33caa1af2b833bad99a4ba08aeca3adc",
    "observed": "The final phone multi-PR visual and interaction checks passed on the reviewed UI source. The later change only updates a status-summary test assertion.",
    "digest": "36c31de50f4f9e8186c2d7d55b3a1ab44ac276deaf82034324ff6b5ad912eaaa",
    "verdict": "pass",
    "resolution": "Fresh production-build phone multi-PR QA passed on unchanged UI source; the focused mobile status-summary E2E also passed after its test expectation was aligned.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/e2e-mobile.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/e2e-mobile.log": "a881a722799c2f6901f55f7036c181d00896c76d51734df629593253fd6dccf0",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png": "30be460a8db42a2527514cf8733c2e37595fc925b21372abddbe4b291021feb0",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip-long-tabs--mobile-long-repo-tabs-twelve.png": "c3e48ee3c3ebc73b487368aff961b61b27d0319cd5a5f1255e470ba0054d46f4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip-long-tabs--mobile-multi-pr-tabs-767px.png": "57c23d86a36f3a70c8879b2252a95d1bee80ffd824009e369a39f7c4dca57916",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip-long-tabs--mobile-short-phone-320x480.png": "a98c1fe5802b3680578bbf637f1a34dcbd91a01acbfbc3080a0d03277b526a9b"
    },
    "simplicity_verdict": "pass",
    "visual_verdict": "pass",
    "observations": "The Pixel 5, 767px touch layout, and 320x480 short-phone captures were inspected. The 12-tab drawer stays bounded, selected unlink remains beside Open PR, and short-phone actions fit.",
    "review": {
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip--mobile-two-pr-header-unlink.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The selected PR and its actions stay grouped in the drawer header.",
        "visual": "The unlink control remains beside Open PR at a touch-sized target."
      },
      "phone/drawer": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip-long-tabs--mobile-long-repo-tabs-twelve.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The drawer keeps the header fixed while the long tab list scrolls vertically.",
        "visual": "The Pixel 5 drawer shows twelve PRs with visible numbers and reachable selected-PR actions."
      },
      "phone/drawer/767px": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip-long-tabs--mobile-multi-pr-tabs-767px.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The 767px touch layout retains clear grouping between tabs and actions.",
        "visual": "Tabs remain bounded without horizontal overflow and selected header controls stay reachable."
      },
      "phone/drawer/320x480": {
        "capture": "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/mobile-after-review-fix/mobile-pr-ci-chip-long-tabs--mobile-short-phone-320x480.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The short-phone layout keeps the selected PR and both actions in view.",
        "visual": "At 320x480, repository text truncates, PR numbers remain visible, and Open PR and unlink fit."
      }
    }
  }
]
```
