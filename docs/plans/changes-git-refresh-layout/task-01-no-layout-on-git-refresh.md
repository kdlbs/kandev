---
id: "01-no-layout-on-git-refresh"
specification_version: 1
title: "Read no layout on git refresh"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-BOUNDED-CHANGES-001
acceptance_criteria:
  - AC-UI-BOUNDED-CHANGES-001.6
system_design:
  - ../../specs/ui/system-design/bounded-changes-rendering.md
---

# Task 01: Read No Layout on Git Refresh

## Summary

A git status update must not read layout from the Changes scroll owner while
the listed rows keep their place. Live updates still preserve the visible
anchor (`AC-UI-BOUNDED-CHANGES-001.6`).

## Acceptance

1. Re-rendering the timeline with the same rows, or equal rows in a new array,
   keeps the scroll position and reads neither `scrollTop` nor `scrollHeight`.
   This also applies immediately after a scroll event.
2. A membership refresh keeps the working tree's layout key while files are
   listed, and still changes it when nothing is listed.
3. In the browser, a git status update that changes listed files reads no
   `scrollHeight` or `getBoundingClientRect` from the scroll owner.
4. Existing anchor, measurement, and empty-state tests stay green.
5. Two consecutive row updates before the next scroll event keep the same visible anchor.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/changes-panel-body.tsx",
    "apps/web/components/task/changes-panel-body-context.test.tsx",
    "apps/web/components/task/changes-panel-body-layout-key.test.ts",
    "apps/web/components/task/changes-timeline-measurement.ts",
    "apps/web/components/task/changes-timeline-measurement.test.ts",
    "apps/web/components/task/changes-timeline-viewport.tsx",
    "apps/web/components/task/changes-timeline-viewport.test.tsx",
    "apps/web/e2e/tests/git/changes-commit-spacing-helpers.ts",
    "apps/web/e2e/tests/git/changes-git-refresh-layout.spec.ts",
    "apps/web/e2e/tests/git/large-changes-virtualization.spec.ts",
    "apps/web/e2e/tests/git/mobile-large-changes-virtualization.spec.ts"
  ],
  "scenarios": [
    {
      "id": "layout-key-stability",
      "ac": ["AC-UI-BOUNDED-CHANGES-001.6"],
      "owner": "01-no-layout-on-git-refresh",
      "setup": "Show files in the Changes working tree while Git membership refreshes.",
      "action": "Toggle membership readiness during a status update.",
      "expected": "The layout key is stable with listed files and follows readiness when the list is empty.",
      "check": "Run changes-panel-body-layout-key.test.ts.",
      "surfaces": []
    },
    {
      "id": "unchanged-row-reads",
      "ac": ["AC-UI-BOUNDED-CHANGES-001.6"],
      "owner": "01-no-layout-on-git-refresh",
      "setup": "Render a timeline and observe its scroll owner.",
      "action": "Render the same rows and render equal rows again before and immediately after scrolling.",
      "expected": "The viewport keeps its scroll position with no scrollTop or scrollHeight reads.",
      "check": "Run the focused changes-timeline-viewport.test.tsx cases.",
      "surfaces": []
    },
    {
      "id": "consecutive-row-updates",
      "ac": ["AC-UI-BOUNDED-CHANGES-001.6"],
      "owner": "01-no-layout-on-git-refresh",
      "setup": "Scroll to a row partway down the timeline.",
      "action": "Prepend rows twice before a scroll event. Scroll again and refresh equal rows.",
      "expected": "Both prepends keep the visible anchor. The next refresh respects the new scroll position.",
      "check": "Run the consecutive row updates case in changes-timeline-viewport.test.tsx.",
      "surfaces": []
    },
    {
      "id": "browser-refresh-anchor",
      "ac": ["AC-UI-BOUNDED-CHANGES-001.6"],
      "owner": "01-no-layout-on-git-refresh",
      "setup": "Open the Changes panel and instrument its live scroll owner.",
      "action": "Refresh the file list in the browser after editing a listed file.",
      "expected": "The file updates with no layout reads from the same scroll owner.",
      "check": "Run the Git refresh E2E test.",
      "surfaces": []
    },
    {
      "id": "browser-history-spacing",
      "ac": ["AC-UI-BOUNDED-CHANGES-001.6"],
      "owner": "01-no-layout-on-git-refresh",
      "setup": "Open the virtual commit history on desktop and phone.",
      "action": "Scroll, refresh measurements, resize the viewport and reopen Changes.",
      "expected": "The history keeps its visible anchor and contiguous spacing.",
      "check": "Run the desktop and phone commit spacing E2E tests.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
cd apps/web
pnpm exec vitest run components/task/changes-timeline-viewport.test.tsx components/task/changes-timeline-measurement.test.ts components/task/changes-panel-body-layout-key.test.ts components/task/changes-panel-body-context.test.tsx
pnpm run typecheck
pnpm run build:e2e
pnpm e2e:run --host --no-build --project chromium tests/git/large-changes-virtualization.spec.ts tests/git/changes-git-refresh-layout.spec.ts --retries=0 --grep 'keeps commit spacing contiguous|updates listed files without reading layout'
pnpm e2e:run --host --no-build --project mobile-chrome tests/git/mobile-large-changes-virtualization.spec.ts --retries=0 --grep 'keeps phone commit spacing measured'
```

## Files likely touched

- `apps/web/components/task/changes-timeline-viewport.tsx`
- `apps/web/components/task/changes-timeline-viewport.test.tsx`
- `apps/web/components/task/changes-panel-body.tsx`
- `apps/web/components/task/changes-panel-body-layout-key.test.ts`
- `apps/web/components/task/changes-timeline-measurement.ts`
- `apps/web/e2e/tests/git/changes-git-refresh-layout.spec.ts`

## Dependencies

None.

## Results

The contributor's WebKit benchmark measured 3127 to 3382 ms in forced layout
inside WebSocket handlers per 30 s before the original optimization, and
402 to 483 ms after it. The follow-up checks cover layout reads and anchor
behavior on the corrected branch.

```json
[
  {
    "id": "layout-key-stability",
    "attempt": 1,
    "revision": "c001968565cb with the follow-up working tree",
    "digest": "655c8be5ee7eb10c66d988dbaf6529dee4cc7bf64c541c4d86c8e0639720b974",
    "observed": "Both membership readiness cases passed.",
    "evidence": [
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt"
    ],
    "sha256": {
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt": "460646a0f0501708e24fdf1f61c1c52e104f6959fd3ed6e8ffcced9e30b28080"
    },
    "verdict": "pass"
  },
  {
    "id": "unchanged-row-reads",
    "attempt": 1,
    "revision": "c001968565cb with the follow-up working tree",
    "digest": "655c8be5ee7eb10c66d988dbaf6529dee4cc7bf64c541c4d86c8e0639720b974",
    "observed": "The viewport kept its offset and performed zero layout reads for unchanged rows after scrolling.",
    "evidence": [
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt"
    ],
    "sha256": {
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt": "460646a0f0501708e24fdf1f61c1c52e104f6959fd3ed6e8ffcced9e30b28080"
    },
    "verdict": "pass"
  },
  {
    "id": "consecutive-row-updates",
    "attempt": 1,
    "revision": "c001968565cb with the follow-up working tree",
    "digest": "655c8be5ee7eb10c66d988dbaf6529dee4cc7bf64c541c4d86c8e0639720b974",
    "observed": "Two prepends kept the original anchor. The next scroll held its new position through a refresh.",
    "evidence": [
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt"
    ],
    "sha256": {
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt": "460646a0f0501708e24fdf1f61c1c52e104f6959fd3ed6e8ffcced9e30b28080"
    },
    "verdict": "pass"
  },
  {
    "id": "browser-refresh-anchor",
    "attempt": 1,
    "revision": "c001968565cb with the follow-up working tree",
    "digest": "655c8be5ee7eb10c66d988dbaf6529dee4cc7bf64c541c4d86c8e0639720b974",
    "observed": "Chromium showed the updated file with the same scroll owner and zero monitored layout reads.",
    "evidence": [
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt"
    ],
    "sha256": {
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt": "460646a0f0501708e24fdf1f61c1c52e104f6959fd3ed6e8ffcced9e30b28080"
    },
    "verdict": "pass"
  },
  {
    "id": "browser-history-spacing",
    "attempt": 1,
    "revision": "c001968565cb with the follow-up working tree",
    "digest": "655c8be5ee7eb10c66d988dbaf6529dee4cc7bf64c541c4d86c8e0639720b974",
    "observed": "Desktop and mobile Chromium preserved anchor and spacing through refresh and resizing.",
    "evidence": [
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt"
    ],
    "sha256": {
      "docs/plans/changes-git-refresh-layout/evidence/scroll-anchor-checks.txt": "460646a0f0501708e24fdf1f61c1c52e104f6959fd3ed6e8ffcced9e30b28080"
    },
    "verdict": "pass"
  }
]
```
