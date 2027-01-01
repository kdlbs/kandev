---
id: "01-job-count"
specification_version: 1
title: "Synchronize paused wakeups with the running count"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-004
acceptance_criteria:
  - AC-AGENTS-WAKEUP-HOLD-004.1
  - AC-AGENTS-WAKEUP-HOLD-004.2
  - AC-AGENTS-WAKEUP-HOLD-004.3
  - AC-AGENTS-WAKEUP-HOLD-004.4
  - AC-AGENTS-WAKEUP-HOLD-004.5
  - AC-AGENTS-WAKEUP-HOLD-004.6
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
---

# Task 01. Synchronize paused wakeups with the running count

## Summary

Use the running count in SessionBackgroundWork to decide when to show the
paused control. Preserve the independent blocked alert and existing actions.

## In scope

- Write the failing count transition first. Move the control beside the summary,
  outside its positive-count conditional. Retain the session key, detail guard,
  focus callback and position before the queue. Pass the count predicate only
  to the held visibility check. Update direct component callers and tests.
- Track desktop focus across the trigger and portal. Distinguish count changes
  from unmount and hold release. Keep SessionBackgroundWork within 100 lines
  and files within 600 counted lines, extracting a small helper if necessary.
- Add a dedicated background-work-wakeup-hold.test.tsx using the real
  StateProvider, captured store and useBackgroundWork as in the clear-window
  suite. Mock only listBackgroundWorkloads and executeBackgroundAction there.
  Give background-work.test.tsx a minimal no-hold state-provider mock for
  its existing isolated tests. Its global workloads stub cannot prove isolation.
- Update the guide per the plan. In both commands specs explicitly check
  wakeup-hold-held remains visible after stopping sleep 32 while sleep 31 runs.

## Out of scope

Server hold lifecycle, job detection, new fetches, settings and translations.

## Acceptance

- Held visibility follows the current session's running count, including after reload.
- Removing the last job dismisses open UI without releasing the hold or losing the draft. Restore desktop focus only for a focused disappearing control. A late job restores a closed badge.
- A blocked wakeup still offers Resume agent with zero jobs.

## ASCII UI preview

[UI-01. Task chat after Stop](plan.md#ascii-ui-preview), both layouts (004.1 through 004.6).

```text
Running    [1 background] [Wakeups paused] [1 queued]
Finished   [1 queued]
Late job   [1 background] [Wakeups paused] [1 queued]
Blocked    [Wakeup blocked    Resume agent]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/background-work/wakeup-hold.tsx",
    "apps/web/components/task/chat/background-work/wakeup-hold.test.tsx",
    "apps/web/hooks/domains/session/use-background-work.ts",
    "apps/web/lib/background-work/workload-views.ts",
    "apps/web/lib/background-work/turn-process-groups.ts",
    "apps/web/lib/ws/handlers/background-work.ts",
    "apps/web/e2e/tests/task/wakeup-hold-helpers.ts",
    "apps/web/e2e/tests/task/wakeup-hold.spec.ts",
    "apps/web/e2e/tests/task/mobile-wakeup-hold.spec.ts",
    "apps/web/e2e/tests/task/wakeup-hold-commands.spec.ts",
    "apps/web/e2e/tests/task/mobile-wakeup-hold-commands.spec.ts",
    "apps/backend/cmd/mock-agent/wakeup_hold_fixture.go",
    "apps/backend/cmd/mock-agent/wakeup_hold_commands_fixture.go",
    "docs/public/agents-and-profiles.md",
    "apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx",
    "apps/web/components/task/chat/background-work/background-work-wakeup-hold.test.tsx",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/backend/internal/office/testharness/background_work.go",
    "apps/web/lib/background-work/wakeup-hold.ts",
    "apps/web/hooks/domains/session/use-wakeup-hold-action.ts"
  ],
  "scenarios": [
    {
      "id": "job-count",
      "owner": "01-job-count",
      "ac": [
        "AC-AGENTS-WAKEUP-HOLD-004.1",
        "AC-AGENTS-WAKEUP-HOLD-004.3",
        "AC-AGENTS-WAKEUP-HOLD-004.4",
        "AC-AGENTS-WAKEUP-HOLD-004.6"
      ],
      "setup": "Mount held session A with no rows and running work in B.",
      "action": "Exercise waiting, unknown, ended, generic process hint and verified running group separately. Drive two jobs to one to zero, then a late job. Repeat removal with focus on trigger, popover and elsewhere. Compare switching sessions, inactive detail and unmount. Test blocked at zero.",
      "expected": "Only running rows in A including verified groups qualify in A. Restore desktop focus once for focused removal only. Late badge starts closed. Blocked shows only the alert.",
      "check": "Focused Vitest command below, retain assertion output for count, isolation and alert logic.",
      "surfaces": []
    },
    {
      "id": "cancel-empty",
      "owner": "01-job-count",
      "ac": [
        "AC-AGENTS-WAKEUP-HOLD-004.1",
        "AC-AGENTS-WAKEUP-HOLD-004.3",
        "AC-AGENTS-WAKEUP-HOLD-004.6"
      ],
      "setup": "Open the unreported wakeup fixture with a draft and no listed jobs.",
      "action": "Cancel, confirm held, reload, release the fixture, reload the blocked alert and select Resume agent.",
      "expected": "No paused badge after cancellation or reload. The alert is announced and survives reload. Resume sends one message.",
      "check": "Both wakeup-hold browser specs. Check the settled job list, hold readback, draft before reload, alert role, transcript and UI-01 captures.",
      "surfaces": [
        "desktop/empty",
        "phone/empty",
        "desktop/blocked",
        "phone/blocked"
      ]
    },
    {
      "id": "last-job",
      "owner": "01-job-count",
      "ac": [
        "AC-AGENTS-WAKEUP-HOLD-004.1",
        "AC-AGENTS-WAKEUP-HOLD-004.2",
        "AC-AGENTS-WAKEUP-HOLD-004.4",
        "AC-AGENTS-WAKEUP-HOLD-004.5",
        "AC-AGENTS-WAKEUP-HOLD-004.6"
      ],
      "setup": "Seed two running jobs in the session, keep a draft and cancel.",
      "action": "Finish one, open the paused control, finish the other without a wakeup, reload at zero, then add a late job. Exercise Allow and failed action recovery with running jobs.",
      "expected": "One badge until zero. Both chips and overlay vanish, draft intact and hold retained. Desktop focus returns, phone accepts taps. Reload stays quiet. Late job restores a closed badge.",
      "check": "Run both Playwright projects below. Compare UI-01 before and after, read back held metadata and retain captures and test logs. Check surviving commands and separate Allow paths.",
      "surfaces": [
        "desktop/popover",
        "phone/drawer",
        "desktop/finished",
        "phone/finished",
        "desktop/late",
        "phone/late",
        "desktop/retry"
      ]
    }
  ]
}
```

## Verification

The highest risk is hiding a real blocked wakeup after the last job exits.
Keep the unreported fixture for cancel-empty. It only reports work on the
finish signal. Before Stop and again before reload, arm a response waiter
for GET `/api/v1/task-sessions/:id/background-work` for this session. Match
the held revision in `turn_process_groups.hold_revision`. Confirm
`expectWakeupHoldState(..., "held")` and wait via `__KANDEV_E2E_STORE__` for
`backgroundWork.turnProcessGroupsBySessionId[id].hold_revision` to match
and `loadingBySessionId[id] === false`. Then assert zero running jobs and
zero held controls. Keep the existing blocked message and turn checks.

For last-job on both projects, use `apiClient.recordBackgroundWorkload` with
two distinct running work IDs. Advance each to ended with a higher revision
and the same identity. Observe the actual job count moving from two to one
to zero through published updates. Open the paused overlay at one, then check
live removal, draft and server hold before reload. On desktop assert editor
focus. On phone assert no autofocus, then tap `.tiptap.ProseMirror` and
verify focus to catch a stuck drawer lock. After the settled zero reload,
record a new running ID and check the badge returns with no open overlay.

Seed running work the same way for Allow and retry. Keep the existing failure
interception scoped to the action. Verify explanation, desktop keyboard and
24px height, phone 44px targets, retry and successful release. In both
commands specs return to chat after stopping sleep 32 and assert the badge
remains visible alongside the surviving sleep 31 job. Compare spacing and
overflow against UI-01. Use checked build reuse for both sequential local
runs on a trusted single-writer checkout with stable tools and dependencies.
Save captures and logs privately under
`~/.cache/kdev-control/runs/` with the scenario verdicts.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/background-work/{background-work,background-work-clear-window,background-work-wakeup-hold,wakeup-hold}.test.tsx components/task/chat/chat-status-bar.test.tsx)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/{chat-status-bar.tsx,chat-status-bar.test.tsx,background-work/{background-work-chip,wakeup-hold,wakeup-hold.test,background-work.test,background-work-clear-window.test,background-work-wakeup-hold.test}.tsx} e2e/tests/task/*wakeup-hold*.ts)
(cd apps/web && pnpm typecheck)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/wakeup-hold-commands.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

The chat components, component tests, wakeup hold browser specs, helper and
public guide listed in Scenarios. The hook, selectors, WS handler and Go
fixtures are read-only inputs.

## Dependencies

None.

## Risks

An empty initial render can make a negative assertion pass too early.
A generic process hint can exist without any identified running workload.

## Parallelism

sequential

## Inputs

[Hold presentation](../../specs/agents/requirements/wakeup-hold.md#req-agents-wakeup-hold-004-hold-presentation)
and [Client projection](../../specs/agents/system-design/wakeup-hold.md#client-projection).

## Results

```json
[
  {
    "id": "job-count",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "4e812e7d0e63547e2ca896768a68191fba7c6fac74c6be005d6b06147c64605e",
    "observed": "The initial regression failed because the held control remained at zero. After gating only the held branch, 64 tests passed across five suites. Session isolation, projected commands, closed restoration, focus ownership and blocked recovery passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/hold-visibility-95a63/red",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/vitest",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/lint",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/types",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/docs"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/hold-visibility-95a63/red": "16c5deeba65a3a1815118be309553bc4852c592bad3e182f8670850e2dfe81dc",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/vitest": "884a29cde47561339f017b500c32649624fca5da793953813c487f47c8c8b9ff",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/lint": "8f561c0b2714b49c1d411712a1273ed1ac95a17232398da6b032b7099251127d",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/types": "56fec2d87cdfab847e7c998aa1d47d04e1f713204d0bef6fe4cfec0798f0e610",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/docs": "ce3cfb9ca47fe9cde28ce74a407082cd156e5b51b2dae5ffb4ad76f2342dc5b0"
    }
  },
  {
    "id": "cancel-empty",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "4e812e7d0e63547e2ca896768a68191fba7c6fac74c6be005d6b06147c64605e",
    "observed": "Both browsers showed no badge after Stop or reload with zero jobs. A later blocked wakeup offered Resume and delivered one message.",
    "evidence": [
      "~/.cache/kdev-control/runs/hold-visibility-95a63/desktop",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/phone"
    ],
    "verdict": "pass",
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "No action is needed after Stop.",
        "visual_verdict": "pass",
        "visual": "The draft and remaining controls are unobstructed."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "No action is needed after Stop.",
        "visual_verdict": "pass",
        "visual": "The draft and remaining controls are unobstructed."
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume stays directly available.",
        "visual_verdict": "pass",
        "visual": "The alert fits above the draft with readable details."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume stays directly available.",
        "visual_verdict": "pass",
        "visual": "The alert fits above the draft with readable details."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/hold-visibility-95a63/desktop": "91bc3b9e578ec3adbb12b613c7b1f7b512775f69a90e73ef72246c4e3bc924fa",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/phone": "63223d95b96d92c50610bab1cafa093bdf531bbd808806adf97edba91f6006a5",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--held-desktop.png": "a05f71675062c75641096b5ef3ace6425c859d8460caf41d2e60446413454f5e",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--held-phone.png": "2f04b30db24dc40f7ac882c8c26c3972b22a67845245a6c76322d6add9fc5fd6",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--blocked-desktop.png": "801f9f26acef700b6cfb09152ca1fd930c7c2ca905a86dedab6df3342d0b015a",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--blocked-phone.png": "201b77ad4de696b1ef73d520d27870c067883664e2ee7f109cc3258388b2bbc2"
    }
  },
  {
    "id": "last-job",
    "attempt": 1,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "4e812e7d0e63547e2ca896768a68191fba7c6fac74c6be005d6b06147c64605e",
    "observed": "Both browsers followed two jobs down to zero, retained the hold and draft, restored a closed control for late work and allowed wakeups. Desktop focus returned and phone taps worked. The command tests retained the badge for a surviving sibling.",
    "evidence": [
      "~/.cache/kdev-control/runs/hold-visibility-95a63/desktop",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/phone"
    ],
    "verdict": "pass",
    "review": {
      "desktop/popover": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--last-job-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow is next to the explanation.",
        "visual_verdict": "pass",
        "visual": "The popover sits above the count and does not cover the editor."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--last-job-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap exposes Allow.",
        "visual_verdict": "pass",
        "visual": "The explanation wraps above a full-width touch target."
      },
      "desktop/finished": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--last-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The overlay closes when the job ends.",
        "visual_verdict": "pass",
        "visual": "The draft remains visible with no backdrop or empty badge."
      },
      "phone/finished": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--last-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The overlay closes when the job ends.",
        "visual_verdict": "pass",
        "visual": "The draft remains visible with no backdrop or empty badge."
      },
      "desktop/late": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--late-job.png",
        "simplicity_verdict": "pass",
        "simplicity": "The badge returns without opening its explanation.",
        "visual_verdict": "pass",
        "visual": "The count and paused control fit side by side."
      },
      "phone/late": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--late-job.png",
        "simplicity_verdict": "pass",
        "simplicity": "The badge returns without opening its explanation.",
        "visual_verdict": "pass",
        "visual": "The count and paused control fit side by side."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--failed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can retry in place.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly below Allow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/hold-visibility-95a63/desktop": "91bc3b9e578ec3adbb12b613c7b1f7b512775f69a90e73ef72246c4e3bc924fa",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/phone": "63223d95b96d92c50610bab1cafa093bdf531bbd808806adf97edba91f6006a5",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--last-job-open.png": "bd8d734f647eae42444716e4cdfc025a4765d15cd4b19c84c83a241f2f97723f",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--last-job-open.png": "f092124b066dec56052ff015411fc126aba5d62d8065a800b10aa4b872c9fcf2",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--last-job-finished.png": "04e05c8d577c93b9d2527ae3fa1222f537553a88bae613b7144909335fb54cae",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--last-job-finished.png": "a036a036a58a553853738fbaaf0b4f1a972a4a9523e1a2d5e6a1317d68216b5d",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--late-job.png": "cf127827f2a24e1e58640fe86768cc2480ccbe86b528f68b4bcbd1c1bb58e6e0",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/mobile-wakeup-hold--late-job.png": "55c7ef8de70134d92d3f38083d1198556485369ca2bdc6d2ed74c71d9c47d973",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/wakeup-hold--failed-desktop.png": "da9dcb461f995bb470887b00c08f04a8016105e5982fe05222c758c5fab859e6"
    }
  },
  {
    "id": "job-count",
    "attempt": 2,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "cd82e49c79765fc1ad132da10a6b24e12484fe69eb7546aa6b379ff887e0e030",
    "observed": "Both new Allow cases reproduced stale state before the change. All 68 focused tests passed after the fix, including failure and pending reset on job return.",
    "evidence": [
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/red",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/vitest",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/lint",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/types",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/docs"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/red": "7ec1475a2eecc5ef82d18c8f4b73f78ee76b61bcd68d3975521f791dd527ff90",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/vitest": "2e3d0cb1116f1adc5af4a00625c9b434de30f51d7ab22c5275c991ad602a8a25",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/lint": "8f561c0b2714b49c1d411712a1273ed1ac95a17232398da6b032b7099251127d",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/types": "56fec2d87cdfab847e7c998aa1d47d04e1f713204d0bef6fe4cfec0798f0e610",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/docs": "ce3cfb9ca47fe9cde28ce74a407082cd156e5b51b2dae5ffb4ad76f2342dc5b0"
    },
    "resolution": "Moved action state into the controls so it expires on unmount. Checked touch, sibling focus and blocked recovery through the session store."
  },
  {
    "id": "cancel-empty",
    "attempt": 2,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "cd82e49c79765fc1ad132da10a6b24e12484fe69eb7546aa6b379ff887e0e030",
    "observed": "Both browsers showed no badge after Stop or reload with zero jobs. A later blocked wakeup offered Resume and delivered one message.",
    "evidence": [
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/desktop",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/phone"
    ],
    "verdict": "pass",
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "No action is needed after Stop.",
        "visual_verdict": "pass",
        "visual": "The draft and remaining controls are unobstructed."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "No action is needed after Stop.",
        "visual_verdict": "pass",
        "visual": "The draft and remaining controls are unobstructed."
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume stays directly available.",
        "visual_verdict": "pass",
        "visual": "The alert fits above the draft with readable details."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume stays directly available.",
        "visual_verdict": "pass",
        "visual": "The alert fits above the draft with readable details."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/desktop": "3dd79a16420eed5f3f1e4445a1867fceb4ebac5f0b3f2ab68cfe1ab6b74229ee",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/phone": "8fa0725bd71e5d8394a1622a9c4c914985c92d7d24aaf24dfb655c23b56de816",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--held-desktop.png": "4391b019f114cdddcb5d3113ffcfb73635a245fd1abeab3a6e166c43b059ef1a",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--held-phone.png": "cf1389710031b0b24c4b066facea541cfc27e7a12b6a4ca0210c5394057cf6d1",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--blocked-desktop.png": "6133252307f019b35763593e2fbc363887627497d689cd100102882e71764587",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--blocked-phone.png": "5df893876cf5c705e86a9105123b79f5428d9753933534c97b15b0e94c41ab27"
    },
    "resolution": "Guarded aborted responses and missing stores, matched client hold and workload revisions to the server, restored phone cancellation by tap and checked phone overflow with the badges and drawer."
  },
  {
    "id": "last-job",
    "attempt": 2,
    "revision": "01e62e077864591da2f951bd23843af723a06aa5 + working tree",
    "digest": "cd82e49c79765fc1ad132da10a6b24e12484fe69eb7546aa6b379ff887e0e030",
    "observed": "Both browsers followed two jobs down to zero, retained the hold and draft, restored a closed control for late work and allowed wakeups. Desktop focus returned and phone taps worked. The command tests retained the badge for a surviving sibling.",
    "evidence": [
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/desktop",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/phone"
    ],
    "verdict": "pass",
    "review": {
      "desktop/popover": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--last-job-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow is next to the explanation.",
        "visual_verdict": "pass",
        "visual": "The popover sits above the count and does not cover the editor."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--last-job-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap exposes Allow.",
        "visual_verdict": "pass",
        "visual": "The explanation wraps above a full-width touch target."
      },
      "desktop/finished": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--last-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The overlay closes when the job ends.",
        "visual_verdict": "pass",
        "visual": "The draft remains visible with no backdrop or empty badge."
      },
      "phone/finished": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--last-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The overlay closes when the job ends.",
        "visual_verdict": "pass",
        "visual": "The draft remains visible with no backdrop or empty badge."
      },
      "desktop/late": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--late-job.png",
        "simplicity_verdict": "pass",
        "simplicity": "The badge returns without opening its explanation.",
        "visual_verdict": "pass",
        "visual": "The count and paused control fit side by side."
      },
      "phone/late": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--late-job.png",
        "simplicity_verdict": "pass",
        "simplicity": "The badge returns without opening its explanation.",
        "visual_verdict": "pass",
        "visual": "The count and paused control fit side by side."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--failed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can retry in place.",
        "visual_verdict": "pass",
        "visual": "The error is readable directly below Allow."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/desktop": "3dd79a16420eed5f3f1e4445a1867fceb4ebac5f0b3f2ab68cfe1ab6b74229ee",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/phone": "8fa0725bd71e5d8394a1622a9c4c914985c92d7d24aaf24dfb655c23b56de816",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--last-job-open.png": "fa8e1a0d1fe8421e2febff0edbf6235c82da10ac5cd0785991c9536bfdaf9d86",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--last-job-open.png": "1fc026da40551d66322206f6cd384d7bfb4a6756bc70b8ea1dbeb9821f7f3045",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--last-job-finished.png": "592190ca55cecf025ae74edb2973929beddd2d73a87d57e3264506d2556ae8e4",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--last-job-finished.png": "cd69fba2dde912d842ba235dc94d4fb42e9b37bb2688f25717f6bc2007ceb231",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--late-job.png": "bbea8a695f2b6695dd92afee8fae19bd95012e16a7dbb11c750b16a483264790",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/mobile-wakeup-hold--late-job.png": "f8e8e4da948770b1e2c1231879d434d33e276a20cb8fcf7fac6c88ba00c6845a",
      "~/.cache/kdev-control/runs/hold-visibility-95a63/recheck/wakeup-hold--failed-desktop.png": "e7e2c6826c8a8edf33b2b21dd85a5a1347fdfdd49f1525df5288aa547669fc7c"
    },
    "resolution": "Guarded aborted responses and missing stores, matched client hold and workload revisions to the server, restored phone cancellation by tap and checked phone overflow with the badges and drawer."
  }
]
```
