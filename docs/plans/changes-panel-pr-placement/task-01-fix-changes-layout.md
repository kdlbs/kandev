---
id: "01-fix-changes-layout"
specification_version: 1
title: "Correct Changes section spacing and PR placement"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-ROOTS-001
acceptance_criteria:
  - AC-UI-CHANGES-ROOTS-001.2
  - AC-UI-CHANGES-ROOTS-001.5
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
---

# Task 01 – Correct Changes section spacing and PR placement

## Summary

Reserve the correct height before Outside repositories and show each provider
PR once in the Changes panel. The shared panel body supplies both fixes on
desktop and phone.

## In scope

- Timeline height calculation, PR presentation grouping and regression checks.

## Out of scope

- Backend associations, PR creation policy, commit history reconstruction,
  repository attachment lifecycle and unrelated UI layout.

## Acceptance

- With the task-wide PR list visible, the final rendered timeline row ends
  above the workspace files section. Both sets of controls take input after
  repository collapse and re-expansion.
- One PR has one display location with known status and a valid target.
  Several real PRs and several real checkouts remain independently reachable.
- The appearance or relocation of a badge leaves branch-scoped Create PR
  availability governed by the existing checkout association.

## ASCII UI preview

### UI-01 Changes with a task-wide PR and workspace files

```text
Pull requests
  other/project #33
> project              #12 #13
v second checkout
  Commits (2)
v Outside repositories
  reports/
```

The toolbar is fixed above one shared scroller. The phone entry point is Views
then Changes, with existing touch targets and overflow controls. See the
[before and after preview](plan.md#ui-01-changes-with-a-task-wide-pr-and-workspace-files)
for AC-UI-CHANGES-ROOTS-001.2 and .5.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6359.json",
    "apps/web/components/task/changes-root-pull-requests.ts",
    "apps/web/components/task/changes-root-pull-requests.test.ts",
    "apps/web/components/task/changes-root-header.tsx",
    "apps/web/components/task/changes-panel-data.tsx",
    "apps/web/components/task/changes-panel-helpers.test.ts",
    "apps/web/components/task/changes-panel-body.tsx",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/components/task/changes-timeline-viewport.tsx",
    "apps/web/components/task/mobile/mobile-changes-panel.tsx",
    "apps/web/e2e/tests/git/workspace-root-files.helpers.ts",
    "apps/web/e2e/tests/git/workspace-root-files.spec.ts",
    "apps/web/e2e/tests/git/mobile-workspace-root-files.spec.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/pnpm-lock.yaml"
  ],
  "scenarios": [
    {
      "id": "canonical-pr-placement",
      "ac": ["AC-UI-CHANGES-ROOTS-001.2"],
      "owner": "01-fix-changes-layout",
      "setup": "Seed one provider PR across two repository IDs, matching recognized URLs with mixed-case repository paths and query/fragment differences, an opaque URL shape, a nested GitLab project path containing a valid pull/2026 group segment with merge requests 24 and 25, Azure short modern and legacy links, the longer modern-project and legacy-collection routes, and a query-bearing sync variant.",
      "action": "Derive header groups before and after pending links become confirmed and after only the second association refreshes its status.",
      "expected": "One recognized PR badge remains through the pending-to-confirmed transition and uses the freshest complete status presentation, including after reload when sibling status rows were directly updated without sync timestamps. Hosts and repositories remain distinct, opaque URL shapes keep their own identity, nested GitLab project paths and merge request IDs remain distinct, Azure short and long route forms retain one identity across query-bearing sync, pending labels use the merge request ID from the parsed route, and branch-scoped actions use original associations.",
      "check": "Vitest changes-root-pull-requests.test.ts and changes-panel-helpers.test.ts, asserting display groups, pending identity, fresh status selection, opaque URL preservation, nested GitLab route identity and pending numbers, table-driven Azure short/long modern and legacy routes through sync, and URLs used for branch actions. Chromium workspace-root-files.spec.ts verifies one badge changes from Open to Merged after updating only the second association and reloading.",
      "surfaces": []
    },
    {
      "id": "timeline-section-boundary",
      "ac": ["AC-UI-CHANGES-ROOTS-001.2", "AC-UI-CHANGES-ROOTS-001.5"],
      "owner": "01-fix-changes-layout",
      "setup": "Seed a multi-checkout task with an outside file, recent commits in the final checkout, an unmatched task PR and a scoped PR.",
      "action": "Open Changes, wait for the top link and repository rows, scroll to the end and collapse and expand the last checkout.",
      "expected": "The unmatched task-wide PR is outside and above the timeline; the scoped PR appears once under its expected checkout. The outside-files section begins below the last timeline row in both states, and the outside file opens independently.",
      "check": "Managed Playwright in chromium and mobile-chrome. Compare element bounds in the same scroll owner and exercise the file control. Inspect the rendered states against UI-01.",
      "surfaces": ["desktop/changes-dock", "phone/changes"]
    }
  ]
}
```

## Verification

Use the two existing workspace-root-files browser specs and the shared fixture.
The case `keeps the last repository above outside files` must assert the
task-wide URL exactly once outside and above the timeline, and the scoped URL
exactly once under its expected checkout. Keep the unmatched PR visible before
measuring. Compare the section top against the bottom of the final rendered
repository row and confirm that the outside file opens. Keep the normal commit
and root collapses in the fixture. The baseline regression must fail on that
geometry and the grouping regression must fail on repeated PR presence. Capture
one rendered state per viewport in the run evidence.

Run from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/changes-panel-helpers.test.ts components/task/changes-root-pull-requests.test.ts components/task/changes-timeline-model.test.ts components/task/changes-timeline-measurement.test.ts)
(cd apps/web && pnpm e2e:run --host --project chromium tests/git/workspace-root-files.spec.ts -- --grep 'shows the freshest status for duplicate checkout PR associations|keeps the last repository above outside files')
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/git/mobile-workspace-root-files.spec.ts -- --grep 'keeps the last repository above outside files')
git diff --check
```

The managed runs build the affected application and reuse checked outputs on
stable inputs. Run them sequentially on the shared host. Broader coverage is
handled by normal PR CI after publication.

## Files likely touched

- `apps/web/components/task/changes-timeline-viewport.tsx`
- `apps/web/components/task/changes-root-pull-requests.ts`
- `apps/web/components/task/changes-panel-data.tsx`
- `apps/web/components/task/changes-panel-helpers.test.ts`
- `apps/web/components/task/changes-root-pull-requests.test.ts`
- `apps/web/e2e/tests/git/workspace-root-files.spec.ts`
- `apps/web/e2e/tests/git/mobile-workspace-root-files.spec.ts`
- `apps/web/e2e/tests/git/workspace-root-files.helpers.ts`

## Dependencies

None. The layout and grouping corrections share one rendered verification journey.

## Risks

Distinct hosts can use the same project and PR number. A single global group per
number would hide links. Check the original URL and verified host in the grouping
regression. A dedicated unmatched link guarantees positive scroll margin in the
browser regression.

## Parallelism

Sequential.

## Inputs

- [Changes by repository requirements](../../specs/ui/requirements/changes-repository-sections.md)
- [Changes by repository design](../../specs/ui/system-design/changes-repository-sections.md)
- [Bounded Changes rendering](../../specs/ui/system-design/bounded-changes-rendering.md)
- [Workspace root files design](../../specs/tasks/system-design/workspace-root-files.md)

## Results

```json
[
  {
    "id": "canonical-pr-placement",
    "attempt": 1,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "4fc05453c1ec215a83c8cdbcaa59f97ee7e7d7ec7492eebd45fd6616c44280dd",
    "observed": "The baseline grouping regression reproduced a repeated provider PR across checkout IDs. Final grouping displays one PR, keeps its original checkout associations for branch actions, preserves same-number PRs across hosts and repositories, and de-duplicates pending links. Both focused Vitest suites passed (42 tests).",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.vitest.H87InT4D.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.vitest.H87InT4D.log": "db07e583021bdf2529834024d02f1a9173dd8ccfd6bf2ff5c38739a93fa00531"
    },
    "verdict": "pass"
  },
  {
    "id": "timeline-section-boundary",
    "attempt": 1,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "4fc05453c1ec215a83c8cdbcaa59f97ee7e7d7ec7492eebd45fd6616c44280dd",
    "observed": "The baseline gap was -40px on desktop and -60px on phone. With a visible task-wide PR and a checkout-scoped PR, the final row stayed above Outside repositories through collapse and re-expansion, both links appeared once in the correct sections, and the outside file opened on each viewport. Both managed browser scenarios passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.dQXmYuub.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.2unLX80M.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/desktop-changes-boundary.png",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/phone-changes-boundary.png"
    ],
    "review": {
      "desktop/changes-dock": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/desktop-changes-boundary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task-wide and checkout PR links remain in their intended sections, and collapse and file-open controls work without extra steps.",
        "visual_verdict": "pass",
        "visual": "The final commit row and Outside repositories heading have a clear visible gap with no overlap."
      },
      "phone/changes": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/phone-changes-boundary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both PR links and outside-file controls remain reachable in the existing Changes view after collapsing and reopening the checkout.",
        "visual_verdict": "pass",
        "visual": "The final commit row and Outside repositories heading are separated, and the file rows remain readable below them."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.dQXmYuub.log": "7f0fce9be90706f7d4db2b43adcd4cae4f268e6675d8c7c79f53d9a596008498",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.2unLX80M.log": "cb37a4d3b891886073d7a39c75b80d161bdde3af753fb31dd2dd70a1e77814c0",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/desktop-changes-boundary.png": "cd219851567b467e7e116a57f59f35d8078d6836a2ec0f144840ae9047322113",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/phone-changes-boundary.png": "706faa38b83414095791940822377ee8167b311f4534135345c2f11b89657762"
    },
    "verdict": "pass"
  },
  {
    "id": "canonical-pr-placement",
    "attempt": 2,
    "revision": "d781c9dbf3a3b8a6044d9e2abe7609d5e21d55db",
    "digest": "5a22acad74fd8c4eacb1c28a39ad27d5c8df2904cc8d20c5e2a0205ab8d33e8d",
    "observed": "On the rebased candidate, provider observations across repository IDs produce one display while original checkout associations still govern branch actions. Same-number PRs remain separate across hosts and repositories, and pending links are de-duplicated. Both focused Vitest suites passed (42 tests).",
    "resolution": "Refreshed the E2E inputs for PR capture, rebased onto current origin/main, and reran the focused suites on the new candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.vitest.ZPKMcBVV.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.vitest.ZPKMcBVV.log": "341fb750a9218145b08f723fadd980b358c44de9a3291e924ccbbd646bd7f032"
    },
    "verdict": "pass"
  },
  {
    "id": "timeline-section-boundary",
    "attempt": 2,
    "revision": "d781c9dbf3a3b8a6044d9e2abe7609d5e21d55db",
    "digest": "5a22acad74fd8c4eacb1c28a39ad27d5c8df2904cc8d20c5e2a0205ab8d33e8d",
    "observed": "On the rebased candidate, the task-wide PR and checkout-scoped PR appear once in their intended sections. The final row stayed above Outside repositories through collapse and re-expansion, and the outside file opened on desktop and phone. Both managed browser scenarios passed.",
    "resolution": "Refreshed the E2E inputs for PR capture, rebased onto current origin/main, and reran the focused suites on the new candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.N98x1AG4.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.tBKQRBJ1.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/desktop-changes-boundary.png",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/phone-changes-boundary.png"
    ],
    "review": {
      "desktop/changes-dock": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/desktop-changes-boundary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task-wide and checkout PR links remain in their intended sections, and collapse and file-open controls work without extra steps.",
        "visual_verdict": "pass",
        "visual": "The final commit row and Outside repositories heading have a clear visible gap with no overlap."
      },
      "phone/changes": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/phone-changes-boundary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both PR links and outside-file controls remain reachable in the existing Changes view after collapsing and reopening the checkout.",
        "visual_verdict": "pass",
        "visual": "The final commit row and Outside repositories heading are separated, and the file rows remain readable below them."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.N98x1AG4.log": "4fcf170f0f1440079d54dbb171b457363e061de39f344cbe12d5f2a4dfce9dd3",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/kandev-run.e2e.tBKQRBJ1.log": "3244a49aa9900b4986bbafb75510fe4726e7ebb1b17d272521ef9a1907ccbc47",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/desktop-changes-boundary.png": "ef8b266ca7335d2ee979f35c6137b96a06978a618b3f9f159a215b8289b5e862",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/phone-changes-boundary.png": "95c34e9dcb9bdef77a7fd01ac09408801f0b18e5aa7e255ce07dd7719029b021"
    },
    "verdict": "pass"
  },
  {
    "id": "canonical-pr-placement",
    "attempt": 3,
    "revision": "a6d0d87a78a446590d866fc5d901b91ab04f7b88",
    "digest": "1cc456252e08cf0d727c26cf1de2d2f7cc72d610d02abbcf5b0ffd0e68a10651",
    "observed": "Normalized recognized provider URLs keep one display badge across a pending-to-confirmed association transition; opaque links, hosts and repositories remain distinct. The latest status-bearing association is selected by last_synced_at, with persisted updated_at as fallback when no status row has a sync timestamp. Missing pending repository metadata shows the URL as the task-wide label. Three focused Vitest files passed all 69 tests. Chromium passed the merged-status reload regression (one of two desktop tests). Targeted ESLint, Prettier, and documentation validation passed.",
    "resolution": "Refreshed the implementation receipts with the current input digest and real retained proof files after the handoff gate rejected command descriptions as evidence.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-vitest.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-desktop.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-vitest.log": "6d71b9fdf0e4f4cc80f528897d29ca5019ba46a1e6038c6e750f101b8b3c0c5c",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-desktop.log": "553f31757c737d9a5512d9fb6985fed1b4c18633d3f5303ecbdbe36237184bd8"
    },
    "verdict": "pass"
  },
  {
    "id": "timeline-section-boundary",
    "attempt": 3,
    "revision": "a6d0d87a78a446590d866fc5d901b91ab04f7b88",
    "digest": "1cc456252e08cf0d727c26cf1de2d2f7cc72d610d02abbcf5b0ffd0e68a10651",
    "observed": "The task-wide PR appears once above the timeline and the checkout-scoped PR appears once under its expected checkout. Desktop passed the merged-status reload regression and placement journey; the phone passed placement, collapse/reopen, outside-file visibility and activation.",
    "resolution": "Refreshed the implementation receipts with the current input digest and current desktop and phone capture files after the handoff gate rejected command descriptions as evidence.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-desktop.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-phone.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-desktop-changes-boundary.png",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-phone-changes-boundary.png"
    ],
    "review": {
      "desktop/changes-dock": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-desktop-changes-boundary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The final checkout row and Outside repositories remain visible and independently usable after the desktop Changes panel is scrolled to the section boundary.",
        "visual_verdict": "pass",
        "visual": "The final repository row and Outside repositories heading have a clear gap with no overlap."
      },
      "phone/changes": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-phone-changes-boundary.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task-wide PR appears above the timeline, the scoped PR stays under its checkout, and outside files remain reachable after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The task-wide PR, checkout row and Outside repositories section are clearly separated, with outside files visible below."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-desktop.log": "553f31757c737d9a5512d9fb6985fed1b4c18633d3f5303ecbdbe36237184bd8",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-phone.log": "0d6ea8eeaa9eed7f53696bad83790b31e7dac7071b68adef8295a3bedc3bde23",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-desktop-changes-boundary.png": "d2e1f3ea935323167a8f49fe40edcdfa9692a19b15d4d91cdb5170e7d8b2e430",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/fixup-a6d0d87-phone-changes-boundary.png": "7e80facd8f91e03f60058599dcb5c1fa99c664b0a204cf6ac6eb917e1694165b"
    },
    "verdict": "pass"
  },
  {
    "id": "canonical-pr-placement",
    "attempt": 4,
    "revision": "6c3e78e3f8e1b788c5b8ae3bad88c206783c6ce7",
    "digest": "ce26054db3ff6597a13ef9fc85052dfc2e889616fd8e76f35338e1dd86a10767",
    "observed": "The nested GitLab project path containing pull/2026 preserves merge requests 24 and 25, keeps merge request 24 in a separate sibling project, coalesces a mixed-case/query/fragment pending URL with confirmed merge request 24, and gives a pending-only badge number 25. Four focused Vitest files passed all 80 tests; the existing GitHub transition, freshness, host/repository and opaque URL cases passed, and Chromium passed the Open-to-Merged reload check.",
    "resolution": "The route probe on the prior candidate showed expected [24, 25], confirmed [24], and pending [2026] (/home/worker/.cache/kdev-control/runs/changes-review-6359-followup.5sJPrAlh/route-probe-137e302.json). The parser now recognizes the full GitLab /-/merge_requests/<iid> route before provider pull routes and takes pending numbers from that same parsed route.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-review-6359-followup.5sJPrAlh/route-probe-137e302.json",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/vitest.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/desktop.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-review-6359-followup.5sJPrAlh/route-probe-137e302.json": "f7fc31b4af15a8acdeb97a9a3ad7a7f88306553f6aca8d90aeaec811ad88ff56",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/vitest.log": "2219608b4a79df624a0e6b0e7e32bc3cc097bda0a7c876b21565e576ef509c29",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/desktop.log": "6285cbda2fe8810b65ccc859b5762e98d0f6ea8ad18d426c14698a751edb056c"
    },
    "verdict": "pass"
  },
  {
    "id": "timeline-section-boundary",
    "attempt": 4,
    "revision": "6c3e78e3f8e1b788c5b8ae3bad88c206783c6ce7",
    "digest": "ce26054db3ff6597a13ef9fc85052dfc2e889616fd8e76f35338e1dd86a10767",
    "observed": "The fresh desktop run passed status reload and placement; the phone run passed placement, collapse/reopen and outside-file activation. The task-wide PR remained above the timeline, the scoped PR stayed under its checkout, and Outside repositories remained separated below the final row.",
    "resolution": "Repeated the desktop and phone journeys against the route parser correction; the shared GitHub placement and file-action paths stayed intact.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/desktop.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/phone.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/desktop/git-workspace-root-files-k-cd989-ository-above-outside-files-chromium/changes-boundary-expanded.png",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/phone/git-mobile-workspace-root--da010-ository-above-outside-files-mobile-chrome/changes-boundary-expanded.png"
    ],
    "review": {
      "desktop/changes-dock": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/desktop/git-workspace-root-files-k-cd989-ository-above-outside-files-chromium/changes-boundary-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task-wide and checkout-scoped PRs stay in their intended sections, and the outside-file action remains usable after the checkout collapses and reopens.",
        "visual_verdict": "pass",
        "visual": "The final commit row and Outside repositories heading have a clear visible gap with no overlap."
      },
      "phone/changes": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/phone/git-mobile-workspace-root--da010-ository-above-outside-files-mobile-chrome/changes-boundary-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task-wide PR, checkout PR and outside-file controls remain reachable through the phone Changes view, including after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The PR list, repository row and Outside repositories section are clearly separated, and the outside files remain readable below."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/desktop.log": "6285cbda2fe8810b65ccc859b5762e98d0f6ea8ad18d426c14698a751edb056c",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/phone.log": "782fd5695af73f867e8cc7efa68951ba9d7236fd489467b39f75818c88862186",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/desktop/git-workspace-root-files-k-cd989-ository-above-outside-files-chromium/changes-boundary-expanded.png": "464b24494f0a0d490577834788317fe6edacdbafb064dbcf99f0282a2f7ca8ff",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/route-correction-137e302-stable/phone/git-mobile-workspace-root--da010-ository-above-outside-files-mobile-chrome/changes-boundary-expanded.png": "ac3abd549c774a97ab471806e813111bf4d18eed8a5b783608db58d4debb4fdd"
    },
    "verdict": "pass"
  },
  {
    "id": "canonical-pr-placement",
    "attempt": 5,
    "revision": "d19058eccf15311b2c05222a0f9e34b353b9e680",
    "digest": "312f1f088feaaf4006d71179e984a8318412de93ef3f702ef8f4058d13df451f",
    "observed": "The modern short, legacy short, modern project and legacy collection Azure DevOps routes each retain PR 41 through a pending URL with query and fragment becoming a confirmed sibling association. The pending links render once and the synced merged observation is selected. Existing GitHub pending-to-confirmed and freshness cases, nested GitLab merge requests 24 and 25, host/repository distinctions and opaque URLs passed; four focused Vitest files passed all 84 tests.",
    "resolution": "Reproduced the short-route failure before the fix. Azure route recognition now accepts _git at path segment 1 while preserving the parsed organization, project, repository and PR number. Added table-driven coverage for all four route forms through query-bearing sync.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-review-6359-final.SxtMKYTp/azure-legacy-regression.json",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-compat-66bab9d/red.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/vitest.final.stdout.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/quick-checks.json",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/release-validation.json",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/format.final.stdout.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-review-6359-final.SxtMKYTp/azure-legacy-regression.json": "b0110d7a6c4f38c2ccbdbc4aaceb202ff39bb325842b0fc3d5d41f001e21eeb2",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-compat-66bab9d/red.log": "9663073e8bba09eac1100807c4cfa48e763ca3e4ec3811f30e5f6dd1b616d636",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/vitest.final.stdout.log": "645da1a13552ceec37177791f31a64474d77585661b00b940041a14bfc1b4280",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/quick-checks.json": "03d887581851dada6e6c71bedbc8d853c60f8b3b0e08159e738e9754a31ad618",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/release-validation.json": "f744dd0b6a1967f8791bbee4414bca1b4fbbb0c2198aca7cdbf42eba3e66e4df",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/format.final.stdout.log": "d86dc82155190a618ddb8c35b3fd3f1e54668061a0093cd2b30b72fbe760690c"
    },
    "verdict": "pass"
  },
  {
    "id": "timeline-section-boundary",
    "attempt": 5,
    "revision": "d19058eccf15311b2c05222a0f9e34b353b9e680",
    "digest": "312f1f088feaaf4006d71179e984a8318412de93ef3f702ef8f4058d13df451f",
    "observed": "The fresh desktop run passed both the latest duplicate-association status reload and outside-files boundary journeys. The phone run passed the outside-files boundary journey with collapse/reopen and file activation. Captures were inspected: the final row remained above Outside repositories, and the file rows were readable.",
    "resolution": "Repeated the desktop and phone journeys with a fresh frontend build on the Azure route correction; the Changes layout and file interactions remain correct.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/desktop.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/phone.log",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/desktop-output/git-workspace-root-files-k-cd989-ository-above-outside-files-chromium/changes-boundary-expanded.png",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/phone-output/git-mobile-workspace-root--da010-ository-above-outside-files-mobile-chrome/changes-boundary-expanded.png",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/quick-checks.json",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/format.final.stdout.log"
    ],
    "review": {
      "desktop/changes-dock": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/desktop-output/git-workspace-root-files-k-cd989-ository-above-outside-files-chromium/changes-boundary-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task-wide PR and checkout timeline stay in their intended sections, and the outside-file action remains usable.",
        "visual_verdict": "pass",
        "visual": "The final repository row and Outside repositories heading have a clear visible gap with no overlap."
      },
      "phone/changes": {
        "capture": "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/phone-output/git-mobile-workspace-root--da010-ository-above-outside-files-mobile-chrome/changes-boundary-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The PR and outside-file controls remain reachable after collapse and reopen.",
        "visual_verdict": "pass",
        "visual": "The PR row, checkout row and Outside repositories section are separated, and the outside files remain readable."
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/desktop.log": "73edcfd7c7b9dcfc253d8610c412e45b16d4669a2253a2e0ee9188bdf18e2daa",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/phone.log": "9df953a5b1638aca19b0e0d97815a1cbb54cf524701f6ef33f32d9a8fe722774",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/desktop-output/git-workspace-root-files-k-cd989-ository-above-outside-files-chromium/changes-boundary-expanded.png": "c0bcbdd4a427f195db3f5167f836022c2b60b7b3dd601cb44136abb2a7f4020b",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/phone-output/git-mobile-workspace-root--da010-ository-above-outside-files-mobile-chrome/changes-boundary-expanded.png": "b7330752b4633ac96b9537759e368fe9ee949c9041160263925da9999e9a4a38",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/quick-checks.json": "03d887581851dada6e6c71bedbc8d853c60f8b3b0e08159e738e9754a31ad618",
      "/home/worker/.cache/kdev-control/runs/changes-panel-pr-placement-2026-12-28/azure-route-fix-66bab9d/format.final.stdout.log": "d86dc82155190a618ddb8c35b3fd3f1e54668061a0093cd2b30b72fbe760690c"
    },
    "verdict": "pass"
  }
]
```
