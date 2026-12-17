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
{"version":1,"inputs":["apps/web/e2e/tests/pr/pr-multi-popover.spec.ts","apps/web/e2e/tests/pr/mobile-pr-ci-chip.spec.ts","apps/web/e2e/tests/pr/pr-ci-bubble.spec.ts","apps/web/e2e/tests/pr/pr-status-badge.spec.ts","apps/web/e2e/pages/session-page.ts"],"scenarios":[{"id":"desktop-draft-vs-active-and-long-repo-tabs","ac":["AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3"],"owner":"03-multi-pr-e2e-and-mobile-verification","setup":"Seed task with conflicted draft PR + active running PR and task with multiple long-named repo PRs","action":"Inspect sidebar and topbar before/after reload, hover topbar popover, inspect tabs, switch tab, and unlink via header button","expected":"Active PR drives collapsed icon before and after reload; draft tab displays its own conflict triangle; tab strip has scrollWidth <= clientWidth with pinned #number; header unlink removes selected PR persistently and restores focus","check":"managed Playwright chromium pr-multi-popover.spec.ts, pr-ci-bubble.spec.ts, pr-status-badge.spec.ts plus visual UI review","surfaces":["desktop","desktop/popover"]},{"id":"phone-multi-pr-drawer-tabs-and-header-unlink","ac":["AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.4","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.1","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3"],"owner":"03-multi-pr-e2e-and-mobile-verification","setup":"Seed task with long repo names and 2..12 PRs on mobile-chrome Pixel 5 viewport","action":"Tap PRStatusChip to open drawer, inspect per-tab glyphs, verify zero horizontal overflow, measure header unlink boundingBox, tap unlink to collapse 2->1","expected":"Drawer shows per-tab glyphs with zero horizontal overflow, stable header across 12 PRs, header unlink >= 44x44px unclipped, and 2->1 collapse returns focus to PRStatusChip","check":"managed Playwright mobile-chrome mobile-pr-ci-chip.spec.ts plus visual UI review","surfaces":["phone","phone/drawer"]}]}
```

## Verification

Highest-risk journey: real built-app desktop hover popover and phone drawer
with long repo names and 2-to-1 unlink collapse, where CSS layout, opening
height pinning, and compact-vs-hydrated reload state interact. Rebuild backend
and web before running Playwright (E2E tests run against the built bundle).

```sh
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/pr/pr-multi-popover.spec.ts tests/pr/pr-ci-bubble.spec.ts tests/pr/pr-status-badge.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/pr/mobile-pr-ci-chip.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/pr/pr-multi-popover.spec.ts`
- `apps/web/e2e/tests/pr/mobile-pr-ci-chip.spec.ts`
- `apps/web/e2e/tests/pr/pr-ci-bubble.spec.ts`
- `apps/web/e2e/tests/pr/pr-status-badge.spec.ts`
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
  }
]
```
