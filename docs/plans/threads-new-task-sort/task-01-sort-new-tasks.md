---
id: "01-sort-new-tasks"
specification_version: 1
title: "Reapply the active sort on first match"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-THREADS-SAVED-VIEWS-003
acceptance_criteria:
  - AC-UI-THREADS-SAVED-VIEWS-003.8
  - AC-UI-THREADS-SAVED-VIEWS-003.19
  - AC-UI-THREADS-SAVED-VIEWS-003.20
system_design:
  - ../../specs/ui/system-design/threads-saved-views.md
---

# Task 01. Reapply the active sort on first match

## Summary

The current stable order retains every surviving column before it applies
the limit. Use the existing sorted result when a new task first matches.
Keep ordinary updates stable.

## In scope

- Start with the page regression in the [plan](plan.md#tests). Confirm the
  old order fails before changing the hook.
- Use workspace-scoped IDs from the first ready snapshot and subsequent
  committed matches. Keep the existing reset path for view changes and
  explicit reapplication. Update the scoped Threads guidance.
- Verify reader recovery on desktop and phone with live task creation.

## Out of scope

Changes to comparators, eligibility, settings, server events or layout.

## Acceptance

1. A batch of new matches produces the same order as one manual reapplication,
   including a full limit and any reserved deep-link slot.
2. Nonmatches, repeated snapshots, replies and known returning tasks preserve
   the order of surviving columns.
3. The board and phone picker agree. The current conversation stays visible
   if admitted. Otherwise the existing fallback selects a valid conversation.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview). Both views cover 003.19 and 003.20.
In Title ascending order, Alpha replaces Charlie at the limit of two.

```text
UI-01  Desktop   [Bravo] [Charlie]  ->  [Alpha] [Bravo]
UI-02  Phone     1/2 [Bravo v]      ->  2/2 [Bravo v]
       Picker    [  Alpha] [x Bravo]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/threads/threads-page-client.tsx",
    "apps/web/app/threads/threads-page-client.test.tsx",
    "apps/web/app/threads/threads-page-archive.test.tsx",
    "apps/web/hooks/domains/kanban/workflow-snapshot-readiness.ts",
    "apps/web/lib/threads/active-threads.ts",
    "apps/web/lib/threads/thread-view-query.ts",
    "apps/web/lib/threads/thread-view-query.test.ts",
    "apps/web/lib/threads/stable-order.ts",
    "apps/web/lib/threads/stable-order.test.ts",
    "apps/web/lib/threads/thread-selection-fallback.ts",
    "apps/web/lib/threads/thread-selection-fallback.test.ts",
    "apps/web/components/threads/THREADS-GUIDANCE.md",
    "apps/web/components/threads/threads-board.tsx",
    "apps/web/components/threads/use-thread-selection-recovery.ts",
    "apps/web/components/threads/use-mobile-thread-position.ts",
    "apps/web/components/threads/mobile-thread-picker.tsx",
    "apps/web/components/threads/mobile-thread-pagination.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/task/threads-presentation-helpers.ts",
    "apps/web/e2e/tests/task/threads-view.spec.ts",
    "apps/web/e2e/tests/task/mobile-threads-view.spec.ts"
  ],
  "scenarios": [
    {
      "id": "first-match",
      "owner": "01-sort-new-tasks",
      "ac": ["AC-UI-THREADS-SAVED-VIEWS-003.19", "AC-UI-THREADS-SAVED-VIEWS-003.8"],
      "setup": "Render a ready newest-first view with B and A. Repeat with no limit and with a two-chat cap.",
      "action": "Add C without a session, supply its active primary session, then replay the snapshot. Repeat with an activity sort and update A's rank.",
      "expected": "Only the first match triggers sorting. Expect C B A or C B. Known task updates retain those slots.",
      "check": "Vitest page and stable order tests compare ordered task IDs at each render, including a separate changing activity sort.",
      "surfaces": []
    },
    {
      "id": "live-deck",
      "owner": "01-sort-new-tasks",
      "cadence": "focused",
      "ci": {
        "workflow": "e2e-tests.yml",
        "job": "Build",
        "step": "Build backend and web",
        "approval": {
          "scope": "delivery",
          "approved_by": "planner",
          "rationale": "The user requires passing PR CI and limits local runs to 4 GB. Verify the standard Vite build on the PR."
        }
      },
      "ac": ["AC-UI-THREADS-SAVED-VIEWS-003.19", "AC-UI-THREADS-SAVED-VIEWS-003.20", "AC-UI-THREADS-SAVED-VIEWS-003.8"],
      "setup": "Open Title ascending with Bravo and Charlie, limit two. Read Bravo.",
      "action": "Create Alpha while Threads remains open. On phone inspect the picker, select Alpha, return to Bravo and create Aardvark. Exercise the existing desktop reply test.",
      "expected": "Alpha precedes Bravo, which remains visible at 2/2. Picking Alpha shows 1/2. When Aardvark displaces Bravo, Alpha remains as its predecessor at 2/2. A reply alone preserves order.",
      "check": "Run the two Playwright commands below. Inspect task IDs, current chat, pager, picker, focus and captures.",
      "surfaces": ["desktop/sorted", "desktop/reply", "phone/sorted", "phone/picker", "phone/selected", "phone/recovery"]
    }
  ]
}
```

## Verification

The highest risk is a full phone view that silently retains the wrong two
chats. Check exact IDs before any navigation or reload. A refresh masks
the defect.

1. For first-match, record the failing and passing Vitest output. Include
   a filtered task, a batch, a hidden match that later gains rank, and a
   valid deep link. Check that known inactive tasks and archive rollback
   do not cause a reset. Verify a workspace switch starts a fresh history.
2. For live-deck, use `seedThreadPresentation` and `startPresentationThread`.
   Restore original settings in cleanup. Wait for task delivery and the
   primary session. Check column IDs and the surviving session on desktop.
3. On the configured Pixel 5, verify exactly one active chat, picker order,
   current row, tap selection, indicator and recovery. Check focus return
   and document overflow. Capture each listed state. Record separate
   simplicity and visual quality verdicts for each layout.

Run from the repository root. The managed runner normally builds the app.
Under the 4 GB local limit, run it with `--no-build` on a fresh low-memory
bundle. Require the standard web build and both browser specs on the PR
before merge. See the [verification decision](plan.md#decisions).

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run app/threads/threads-page-client.test.tsx app/threads/threads-page-archive.test.tsx lib/threads/stable-order.test.ts lib/threads/thread-view-query.test.ts lib/threads/thread-selection-fallback.test.ts)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings app/threads/threads-page-client.tsx app/threads/threads-page-client.test.tsx lib/threads/stable-order.ts lib/threads/stable-order.test.ts e2e/tests/task/threads-view.spec.ts e2e/tests/task/mobile-threads-view.spec.ts)
(cd apps/web && pnpm run typecheck)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-threads-view.spec.ts -- --grep 'sorts a newly created task' --retries=0
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/threads-view.spec.ts -- --grep 'sorts a newly created task|holds a column' --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Under `apps/web/`:

- `app/threads/threads-page-client.tsx` and `app/threads/threads-page-client.test.tsx`
- `lib/threads/stable-order.ts` and `lib/threads/stable-order.test.ts`
- `components/threads/THREADS-GUIDANCE.md`
- `e2e/tests/task/threads-view.spec.ts` and `e2e/tests/task/mobile-threads-view.spec.ts`

## Dependencies

None.

## Risks

Using visible IDs alone misclassifies hidden tasks as new on every update.
Recording IDs during render can consume the arrival before React commits it.

## Parallelism

`sequential`

## Inputs

- [Sort and chat limit](../../specs/ui/requirements/threads-saved-views.md#req-ui-threads-saved-views-003-sort-and-chat-limit)
- [Live task arrivals](../../specs/ui/system-design/threads-saved-views.md#live-task-arrivals)
- The page test for initial snapshot readiness and the desktop reply test.

## Results

Before the fix, the newest task appeared last or stayed hidden at the
limit. Both browser tests kept Bravo and Charlie after the creation event
for Alpha. The first failures are in the private logs below.

The hook now uses the same sorted list as Reapply sort on the first match.
The focused tests, formatting, lint (including the presentation helper),
type checking, documentation checks and whitespace check passed.

The standard Vite build ran out of memory during transformation. A single
worker and a separate vendor build also reached the limit. All heavy runs
used systemd with a 4 GB maximum and no swap. For browser evidence, a
temporary script bundled the app with esbuild and used Vite for the shell,
styles and vendor assets. Both Playwright commands used `--no-build` with
that bundle before and after the fix. The backend used the mock agent.
No build settings changed in the repository. The PR must pass the standard
build before merge.

```json
[
  {"id": "first-match", "attempt": 1, "revision": "443305d47a3163850688179355581d279712b78d with local changes", "digest": "99543e659fa50d6e15b8b884123a9974e2f4bc04ab0f2b95f9854e189ec1f36d", "observed": "All 78 tests passed. C only moved ahead of B and A when its primary session arrived. The cap kept C and B. Draft filters, a reserved deep link, hidden matches, repeat updates, workspace changes and archive recovery passed.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/red.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/extended-red.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/targeted.log"], "verdict": "pass", "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/red.log": "88ad85c8ede8ee4a01ed0defc2e58507c53025d9a030d719519f31788a7f9fbc", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/extended-red.log": "f416714f9b9f5f7bf42f7dc19bc38428f3a05e7d8bcff7d5d8eb94644ae8e946", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/targeted.log": "24c5a8dd30c290441ccef93a361ced9e02e76896e28388f44db5e6a966b032f4"}},
  {"id": "live-deck", "attempt": 1, "revision": "443305d47a3163850688179355581d279712b78d with local changes", "digest": "99543e659fa50d6e15b8b884123a9974e2f4bc04ab0f2b95f9854e189ec1f36d", "observed": "All three browser tests passed with the low-memory bundle and the managed runner using --no-build. The standard Vite build hit the 4 GB limit during transformation. The two commands with the standard build remain unverified.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/systemd.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.9lWuMOyc.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.nHLlOWDz.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.5vaJM7xj.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/browser-green.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.44QAEtRf.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.suH7cGDh.log"], "verdict": "blocked", "proof_environment": "local_simulated", "simulated_provider": true, "review": {"desktop/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/desktop-sorted.png", "simplicity_verdict": "pass", "simplicity": "Alpha replaces Charlie without a refresh. Bravo keeps its session.", "visual_verdict": "pass", "visual": "Alpha and Bravo have readable headers and separate composers. The count shows one hidden chat."}, "desktop/reply": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/desktop-reply.png", "simplicity_verdict": "pass", "simplicity": "A reply leaves both columns and the scroll position in place.", "visual_verdict": "pass", "visual": "The right composer retains its focus outline below the working chat."}, "phone/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-sorted.png", "simplicity_verdict": "pass", "simplicity": "The reader stays on Bravo when Alpha arrives.", "visual_verdict": "pass", "visual": "The header shows 2/2 above Bravo. Only one chat fills the screen."}, "phone/picker": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-picker.png", "simplicity_verdict": "pass", "simplicity": "One tap opens the sorted list with Alpha above Bravo.", "visual_verdict": "pass", "visual": "Bravo has a check mark and a shaded row. Both rows fit in the sheet."}, "phone/selected": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-selected.png", "simplicity_verdict": "pass", "simplicity": "Tapping Alpha returns focus to its picker button.", "visual_verdict": "pass", "visual": "The title reads Alpha and the indicator shows 1/2. The composer remains visible."}, "phone/recovery": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-recovery.png", "simplicity_verdict": "pass", "simplicity": "After Aardvark displaces Bravo, the reader moves to Alpha without an extra tap.", "visual_verdict": "pass", "visual": "Alpha fills the screen at 2/2 without horizontal document overflow."}}, "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/systemd.log": "3f5458b573cd6a6aa05102db6a50a7fcb69e8e2d3ae8fff9461e07ccb48746e3", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.9lWuMOyc.log": "a387b688faca67b9546d14eb1ab09a0d33ed7a911fb9f2dda674f00db8397542", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.nHLlOWDz.log": "5ecc7b7e79e5656f9bcbef8b02fe6239a8765c185ab93358aa840618e6bdb7e3", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.5vaJM7xj.log": "f2c87051b378d4359f5415e901badf1fc73a16a964fef1af81a88dc300fbee03", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/browser-green.log": "05af9b744aa008871f268c027d1f492425561213b9bb72756a3d553732ff0131", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.44QAEtRf.log": "3a819ea6352dc3e6ada0b88ab1435e87a09e21d0ddc2cf0c7e66a1e321572518", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.suH7cGDh.log": "0896346574ad66f2a0f860549c2d914585d414eeaad1866431b4e447b2419b8d", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/desktop-sorted.png": "510adb023d0fca5a21da45d7a753b190abba58aa3b242271651bcfaf499cd490", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/desktop-reply.png": "b332bdca06032fc201258e2b6af3832438ea23de1c563463b2e0785356a9359a", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-sorted.png": "32f3ff65d696df38548c7084a6c749f960802b1840bba829ca809dca6024d7c6", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-picker.png": "6f7c336f5d2c6962889a051eead4f48ace9e3c2392cf3b96b0388009f1802941", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-selected.png": "9164df7e23a6f1b0f82d36a70890ecbedcca911357ce5c258557b9696a1192bc", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/phone-recovery.png": "998e21c4e4c516d1226cee13774f13575129d23af0024218fb0a735888791860"}},
  {"id": "first-match", "attempt": 2, "revision": "443305d47a3163850688179355581d279712b78d with local changes", "digest": "b5b47a2b5ee98bbbdc62c064b77c7fc3a766a1b74709ec478aa680a266f9892b", "observed": "All 78 tests passed. C only moved ahead of B and A when its primary session arrived. The cap kept C and B. Draft filters, a reserved deep link, hidden matches, repeat updates, workspace changes and archive recovery passed.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish-test.log"], "verdict": "pass", "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish-test.log": "1d6b707fa199473f2c5ae4095daee4ef8080b7f3f5da75e9be148342d6a63252"}, "resolution": "Reran all five suites for the updated verification plan."},
  {"id": "live-deck", "attempt": 2, "revision": "443305d47a3163850688179355581d279712b78d with local changes", "digest": "b5b47a2b5ee98bbbdc62c064b77c7fc3a766a1b74709ec478aa680a266f9892b", "observed": "Three tests passed. Alpha replaced Charlie. Bravo kept its session. Phone selection, focus return and recovery passed. The desktop reply kept both order and scroll position.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish-test.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.wykoYDAe.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.vT1zCl8I.log"], "verdict": "pass", "proof_environment": "local_simulated", "simulated_provider": true, "review": {"desktop/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/desktop-sorted.png", "simplicity_verdict": "pass", "simplicity": "Alpha replaces Charlie without a refresh. Bravo keeps its session.", "visual_verdict": "pass", "visual": "Alpha and Bravo have readable headers and separate composers. The count shows one hidden chat."}, "desktop/reply": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/desktop-reply.png", "simplicity_verdict": "pass", "simplicity": "A reply leaves both columns and the scroll position in place.", "visual_verdict": "pass", "visual": "The right composer retains its focus outline below the working chat."}, "phone/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-sorted.png", "simplicity_verdict": "pass", "simplicity": "The reader stays on Bravo when Alpha arrives.", "visual_verdict": "pass", "visual": "The header shows 2/2 above Bravo. Only one chat fills the screen."}, "phone/picker": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-picker.png", "simplicity_verdict": "pass", "simplicity": "One tap opens the sorted list with Alpha above Bravo.", "visual_verdict": "pass", "visual": "Bravo has a check mark and a shaded row. Both rows fit in the sheet."}, "phone/selected": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-selected.png", "simplicity_verdict": "pass", "simplicity": "Tapping Alpha returns focus to its picker button.", "visual_verdict": "pass", "visual": "The title reads Alpha and the indicator shows 1/2. The composer remains visible."}, "phone/recovery": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-recovery.png", "simplicity_verdict": "pass", "simplicity": "After Aardvark displaces Bravo, the reader moves to Alpha without an extra tap.", "visual_verdict": "pass", "visual": "Alpha fills the screen at 2/2 without horizontal document overflow."}}, "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/desktop-sorted.png": "510adb023d0fca5a21da45d7a753b190abba58aa3b242271651bcfaf499cd490", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/desktop-reply.png": "b332bdca06032fc201258e2b6af3832438ea23de1c563463b2e0785356a9359a", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-sorted.png": "32f3ff65d696df38548c7084a6c749f960802b1840bba829ca809dca6024d7c6", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-picker.png": "6f7c336f5d2c6962889a051eead4f48ace9e3c2392cf3b96b0388009f1802941", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-selected.png": "96ffe3c405466ec60f947e8f37c983d677fecb3be7434a5ff4172e4fe57967f3", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish/phone-recovery.png": "998e21c4e4c516d1226cee13774f13575129d23af0024218fb0a735888791860", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/finish-test.log": "1d6b707fa199473f2c5ae4095daee4ef8080b7f3f5da75e9be148342d6a63252", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.wykoYDAe.log": "f1dc08ff43a040c00cc48765aa0d43a7f8e0b0247b46a76b948096a3cf384f18", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/kandev-run.e2e.vT1zCl8I.log": "5b1d12d0063ad48cc3ae3a8000ceedab54fa4501e5eb6ed00664d99a9502be9f"}, "resolution": "Reran both browser commands with --no-build. The PR must also pass the standard build and both specs."},
  {"id": "first-match", "attempt": 3, "revision": "443305d47a3163850688179355581d279712b78d with local changes", "digest": "813535839dd5971a9a67247bb85318894145b302f8c592712af45af6f4bd5a14", "observed": "All 78 tests passed. C only moved ahead of B and A when its primary session arrived. The cap kept C and B. Draft filters, a reserved deep link, hidden matches, repeat updates, workspace changes and archive recovery passed.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate.log"], "verdict": "pass", "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate.log": "b952c038425a6c4522bfa1d36d9fea58c43a8ec6d8f1e43308869367f544e06d"}, "resolution": "Included the Threads guidance in the input list and repeated the checks."},
  {"id": "live-deck", "attempt": 3, "revision": "443305d47a3163850688179355581d279712b78d with local changes", "digest": "813535839dd5971a9a67247bb85318894145b302f8c592712af45af6f4bd5a14", "observed": "Three tests passed. Alpha replaced Charlie. Bravo kept its session. Phone selection, focus return and recovery passed. The desktop reply kept both order and scroll position.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate.log"], "verdict": "pass", "proof_environment": "local_simulated", "simulated_provider": true, "review": {"desktop/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/desktop-sorted.png", "simplicity_verdict": "pass", "simplicity": "Alpha replaces Charlie without a refresh. Bravo keeps its session.", "visual_verdict": "pass", "visual": "Alpha and Bravo have readable headers and separate composers. The count shows one hidden chat."}, "desktop/reply": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/desktop-reply.png", "simplicity_verdict": "pass", "simplicity": "A reply leaves both columns and the scroll position in place.", "visual_verdict": "pass", "visual": "The reply appears in the right column, directly above its composer."}, "phone/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-sorted.png", "simplicity_verdict": "pass", "simplicity": "The reader stays on Bravo when Alpha arrives.", "visual_verdict": "pass", "visual": "The header shows 2/2 above Bravo. Only one chat fills the screen."}, "phone/picker": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-picker.png", "simplicity_verdict": "pass", "simplicity": "One tap opens the sorted list with Alpha above Bravo.", "visual_verdict": "pass", "visual": "Bravo has a check mark and a shaded row. Both rows fit in the sheet."}, "phone/selected": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-selected.png", "simplicity_verdict": "pass", "simplicity": "Tapping Alpha returns focus to its picker button.", "visual_verdict": "pass", "visual": "The title reads Alpha and the indicator shows 1/2. The composer remains visible."}, "phone/recovery": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-recovery.png", "simplicity_verdict": "pass", "simplicity": "After Aardvark displaces Bravo, the reader moves to Alpha without an extra tap.", "visual_verdict": "pass", "visual": "Alpha fills the screen at 2/2 without horizontal document overflow."}}, "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/desktop-sorted.png": "510adb023d0fca5a21da45d7a753b190abba58aa3b242271651bcfaf499cd490", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/desktop-reply.png": "8b7cc35b49ee4bfd97beb7e74223bceb6f1f5ee4f78c241277cd78df6dc7a8a3", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-sorted.png": "32f3ff65d696df38548c7084a6c749f960802b1840bba829ca809dca6024d7c6", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-picker.png": "6f7c336f5d2c6962889a051eead4f48ace9e3c2392cf3b96b0388009f1802941", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-selected.png": "96ffe3c405466ec60f947e8f37c983d677fecb3be7434a5ff4172e4fe57967f3", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate/phone-recovery.png": "998e21c4e4c516d1226cee13774f13575129d23af0024218fb0a735888791860", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/gate.log": "b952c038425a6c4522bfa1d36d9fea58c43a8ec6d8f1e43308869367f544e06d"}, "resolution": "Included the Threads guidance in the input list and repeated the checks."},
  {"id": "first-match", "attempt": 4, "revision": "c934ee0efb5fb385dd56b1050069943e7a1e6089 with review changes", "digest": "0faf78d8e378cffd35f2537fbb2cc3d2bfa1e3e13a466ebf8e807361fb0cb7e7", "observed": "All 78 tests passed. C only moved ahead of B and A when its primary session arrived. The cap kept C and B. Draft filters, a reserved deep link, hidden matches, repeat updates, workspace changes and archive recovery passed.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/updtests.log"], "verdict": "pass", "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/updtests.log": "3620c3ad395fec8607cb512bb1053719b2a8fba34ec3c9b7739328f8666094a6"}, "resolution": "Waited for the gateway subscription before creating a task. Repeated the checks on the PR web build."},
  {"id": "live-deck", "attempt": 4, "revision": "c934ee0efb5fb385dd56b1050069943e7a1e6089 with review changes", "digest": "0faf78d8e378cffd35f2537fbb2cc3d2bfa1e3e13a466ebf8e807361fb0cb7e7", "observed": "Three tests passed. Alpha replaced Charlie. Bravo kept its session. Phone selection, focus return and recovery passed. The desktop reply kept both order and scroll position.", "evidence": ["~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/updtests.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/subscription-red.log", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/subscription-green.log"], "verdict": "pass", "proof_environment": "local_simulated", "simulated_provider": true, "review": {"desktop/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/desktop-sorted.png", "simplicity_verdict": "pass", "simplicity": "Alpha replaces Charlie without a refresh. Bravo keeps its session.", "visual_verdict": "pass", "visual": "Alpha and Bravo have readable headers and separate composers. The count shows one hidden chat."}, "desktop/reply": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/desktop-reply.png", "simplicity_verdict": "pass", "simplicity": "A reply leaves both columns and the scroll position in place.", "visual_verdict": "pass", "visual": "The reply appears in the right column, directly above its composer."}, "phone/sorted": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-sorted.png", "simplicity_verdict": "pass", "simplicity": "The reader stays on Bravo when Alpha arrives.", "visual_verdict": "pass", "visual": "The header shows 2/2 above Bravo. Only one chat fills the screen."}, "phone/picker": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-picker.png", "simplicity_verdict": "pass", "simplicity": "One tap opens the sorted list with Alpha above Bravo.", "visual_verdict": "pass", "visual": "Bravo has a check mark and a shaded row. Both rows fit in the sheet."}, "phone/selected": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-selected.png", "simplicity_verdict": "pass", "simplicity": "Tapping Alpha returns focus to its picker button.", "visual_verdict": "pass", "visual": "The title reads Alpha and the indicator shows 1/2. The composer remains visible."}, "phone/recovery": {"capture": "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-recovery.png", "simplicity_verdict": "pass", "simplicity": "After Aardvark displaces Bravo, the reader moves to Alpha without an extra tap.", "visual_verdict": "pass", "visual": "Alpha fills the screen at 2/2 without horizontal document overflow."}}, "sha256": {"~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/desktop-sorted.png": "510adb023d0fca5a21da45d7a753b190abba58aa3b242271651bcfaf499cd490", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/desktop-reply.png": "c574471ea2aa055f4e8f52c6d114134680df642a6c8a535bfda82c95de9b6dfa", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-sorted.png": "f4492553f4bfb89583b0ac1cbb50e88094f503d106775df4383f44be85203b0e", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-picker.png": "6f7c336f5d2c6962889a051eead4f48ace9e3c2392cf3b96b0388009f1802941", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-selected.png": "96ffe3c405466ec60f947e8f37c983d677fecb3be7434a5ff4172e4fe57967f3", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/update/phone-recovery.png": "998e21c4e4c516d1226cee13774f13575129d23af0024218fb0a735888791860", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/updtests.log": "3620c3ad395fec8607cb512bb1053719b2a8fba34ec3c9b7739328f8666094a6", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/subscription-red.log": "c8d75bd6cd590152ad537151220948157441dc55f003d8676f594ec493f63000", "~/.cache/kdev-control/runs/threads-sort.ILSSBxxi/subscription-green.log": "ea946d78355c7b9565bb15943b02f5466d5c9a5179d18dc3c3453c2851eaaf2b"}, "resolution": "Waited for the gateway subscription before creating a task. Repeated the checks on the PR web build."}
]
```
