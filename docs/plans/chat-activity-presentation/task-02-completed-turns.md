---
id: "02-completed-turns"
specification_version: 1
title: "Completed turn disclosure"
status: done
wave: 2
depends_on: []
finishes_after: ["01-live-headers"]
plan: "plan.md"
requirements:
  - REQ-UI-COMPACT-ACTIVITY-005
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-005.1
  - AC-UI-COMPACT-ACTIVITY-005.2
---

# Task 02: Completed turn disclosure

## Summary

Fold eligible completed work around the existing grouped items and retain independent inspection and navigation. Keep the final reply on its existing rendering path.

## In scope

Native desktop and phone transcripts in Task Chat and Quick Chat. Cover the states in UI-02 and localize new labels.

## Out of scope

No provider changes, new persistence, coordinator redesign, permission changes or terminal renderer replacement.

## Acceptance

- Final response appears once. Only eligible work folds. Duration, fallback, order and child state are correct. Direct answers stay flat.
- No action or inspection disappears. Navigation opens the correct owner. Paused content stays within one pixel when reachable and following still shows the reply.

## ASCII UI preview

### UI-02: Completed task or Quick Chat, desktop and phone

```text
Before                    After
User prompt               User prompt
Progress update           Worked for 2m 5s >
4 tool calls              Final response
Final response
2m 5s

Reopened
Worked for 2m 5s v
Progress update
[brain] Thought for 3s
[folder] Read 4 files
Final response
```

The duration opens the intermediate history. Keep direct replies and actionable failures visible without an extra step. Use a neutral activity toggle if timing is unknown. Check 005.1 and 005.2 during completion, navigation and replay.

Both layouts keep one transcript scroll area and the composer in place. On phone retain a visible disclosure cue and 44px touch targets. Ellipsize only long details. The labels and spacing illustrate the hierarchy. Respect reduced motion.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/chat/completed-turn-helpers.ts",
    "apps/web/components/task/chat/completed-turns.ts",
    "apps/web/components/task/chat/completed-turns.test.ts",
    "apps/web/components/task/chat/types.ts",
    "apps/web/components/task/chat/types.test.ts",
    "apps/web/components/task/chat/completed-turn-details.tsx",
    "apps/web/components/task/chat/message-list-footer.tsx",
    "apps/web/components/task/chat/messages/agent-status.tsx",
    "apps/web/e2e/tests/chat/shell-output-echo.spec.ts",
    "apps/web/e2e/tests/chat/tool-completion.spec.ts",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/message-list-native.test.tsx",
    "apps/web/components/task/chat/message-list-shared.tsx",
    "apps/web/components/task/chat/message-list-shared.test.tsx",
    "apps/web/components/task/chat/messages/activity-disclosure.tsx",
    "apps/web/components/task/chat/message-list-native-scroll.ts",
    "apps/web/components/task/chat/message-list-native-scroll.test.ts",
    "apps/web/hooks/use-processed-messages.ts",
    "apps/web/hooks/use-processed-messages.test.ts",
    "apps/web/lib/turn-duration.ts",
    "apps/web/e2e/tests/chat/compact-activity-helpers.ts",
    "apps/web/e2e/tests/chat/quick-chat-compact-activity-helpers.ts",
    "apps/web/e2e/tests/chat/compact-activity.spec.ts",
    "apps/web/e2e/tests/chat/mobile-compact-activity.spec.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/pseudo/chat.json"
  ],
  "scenarios": [
    {
      "id": "fold",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-005.1"
      ],
      "owner": "02-completed-turns",
      "setup": "Seed successful turns with and without intermediate work, including one missing duration",
      "action": "Finish a streaming turn at latest, expand the duration, open a group, close and reopen the turn, then reload",
      "expected": "Final response appears once. Only eligible work folds. Duration, fallback, order and child state are correct. Direct answers stay flat.",
      "check": "Exercise completed turn disclosure in both compact activity projects. Count visible answers and compare nested IDs and timing with the fixture.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "preserve",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-005.2"
      ],
      "owner": "02-completed-turns",
      "setup": "Seed two sessions, paused history and active groups with pending, failed, interrupted and partial variants",
      "action": "Inspect during completion, resolve an approval, switch sessions, prepend history and jump to a hidden result",
      "expected": "No action or inspection disappears. Navigation opens the correct owner. Paused content stays within one pixel when reachable and following still shows the reply.",
      "check": "Use reading-stability frame probes and keyboard and touch navigation in compact activity helpers. Verify Quick Chat failure inspection and full session isolation.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the mapped component and scroll regressions first. Capture the scenarios above at 1280px and 390px, including 320px overflow checks. Record frame measurements and review status visibility, clipping and focus. Order 02 owns the integrated browser batch before completion of both orders. Refresh input lists and evidence for shared changes.

```bash
cd apps/web
pnpm exec vitest run components/task/chat/message-list-native.test.tsx components/task/chat/completed-turns.test.ts components/task/chat/types.test.ts components/task/chat/message-list-native-scroll.test.ts
pnpm run typecheck
pnpm run lint
pnpm e2e:run --host --shards 1 --project chromium tests/chat/shell-output-echo.spec.ts tests/chat/tool-completion.spec.ts
```

## Files likely touched

- `apps/web/components/task/chat/message-list-native.tsx`
- `apps/web/components/task/chat/message-list-native.test.tsx`
- `apps/web/components/task/chat/message-list-shared.tsx`
- `apps/web/components/task/chat/message-list-shared.test.tsx`
- `apps/web/components/task/chat/messages/activity-disclosure.tsx`
- `apps/web/components/task/chat/message-list-native-scroll.ts`
- `apps/web/components/task/chat/message-list-native-scroll.test.ts`
- `apps/web/hooks/use-processed-messages.ts`
- `apps/web/hooks/use-processed-messages.test.ts`
- `apps/web/lib/turn-duration.ts`

- Shared compact activity helpers and chat locale catalogs listed in scenario inputs.

## Dependencies

Turn folding can start with existing groups. Verify integrated settlement after 01-live-headers supplies the updated nested rows.

## Risks

Automatic folding can hide active inspection or shift scroll. Complete a turn while paused with a nested command open.

## Parallelism

Sequential due to common browser fixtures and locale catalogs.

## Inputs

Use the linked design and the existing compact activity and reading stability helpers.

## Results

The mock agent and seeded transcript cases ran on Chromium and emulated mobile Chrome. Earlier checks exposed the old header labels and a misclassification of successful turn metadata.

```json
[
  {
    "id": "fold",
    "attempt": 1,
    "revision": "5292bb9219 + local chat activity changes",
    "digest": "135c353efc977ef90cd7d7033915b8ef49518204b6a03214b0df24b238c04e80",
    "observed": "A completed turn showed the prompt, one duration and one answer. Opening and reloading restored order and the default collapsed view. Unit checks cover direct answers and missing timing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt": "bf2c37031320715f217aacd8101578de37d26758501b8d92fef88859dbb871af",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt": "8cf9a9aa9ca7e7557f7e986694e096ab8c3eeb980a4e59ba57c20be60ee720e7",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt": "e4eaf24c8aa4c5ccc63c40fac31c23bb5047bbedc6035e943fcc7aa13c193a91",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt": "2a928e540d23885917412fca20444068fbfe375b22877cea43c27adbcc3f702f",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt": "758934ccae98cc91f09b9a067d1b323d97cd60c9b8aa752b0570382bebf7d112",
      "/root/.cache/kdev-control/runs/activity-58920/desktop-fold.png": "745254cfceaf9319a36b05159959bcd4c8e199284ba252d24f2a6dcb66539afb",
      "/root/.cache/kdev-control/runs/activity-58920/phone-fold.png": "c65d74c5d65a562be0f135f0819ea8d50e0fcb2c63d4beeb12d7fd2e3161a86d"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/desktop-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The quiet duration sits above the reply and the composer stays in place."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/phone-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The quiet duration sits above the reply and the composer stays in place."
      }
    }
  },
  {
    "id": "preserve",
    "attempt": 1,
    "revision": "5292bb9219 + local chat activity changes",
    "digest": "135c353efc977ef90cd7d7033915b8ef49518204b6a03214b0df24b238c04e80",
    "observed": "A real mock agent completed while its command was open. The same command remained visible. Separate live, history, session change, interruption and Quick Chat checks passed. Unit checks excluded failed, pending and permission-bound activity.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt": "bf2c37031320715f217aacd8101578de37d26758501b8d92fef88859dbb871af",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt": "8cf9a9aa9ca7e7557f7e986694e096ab8c3eeb980a4e59ba57c20be60ee720e7",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt": "e4eaf24c8aa4c5ccc63c40fac31c23bb5047bbedc6035e943fcc7aa13c193a91",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt": "2a928e540d23885917412fca20444068fbfe375b22877cea43c27adbcc3f702f",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt": "758934ccae98cc91f09b9a067d1b323d97cd60c9b8aa752b0570382bebf7d112",
      "/root/.cache/kdev-control/runs/activity-58920/desktop-preserve.png": "f8b0047075e178335872422a026f73b77298f9dbdf7def2da13157d9999cb84b",
      "/root/.cache/kdev-control/runs/activity-58920/phone-preserve.png": "72754ab227231cba24c79b72e614329d95fa21b28c4b230e2a8054e2b6c89232"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/desktop-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The inspected command remains expanded under the duration, with the answer available below it."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/phone-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The inspected command remains expanded under the duration, with the answer available below it."
      }
    }
  },
  {
    "id": "fold",
    "attempt": 2,
    "revision": "f87c9372bd plus local PR fixup changes",
    "digest": "bb13f44ab10cf6b81db32459b1efabd6fa778176b31e798ab56337ff2b651ca3",
    "observed": "Only completed assistant text without rendered rich metadata folds. Agent messages with images, diffs, or todos stay visible; the duration, final reply, order and nested state remain correct.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt": "bf2c37031320715f217aacd8101578de37d26758501b8d92fef88859dbb871af",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt": "8cf9a9aa9ca7e7557f7e986694e096ab8c3eeb980a4e59ba57c20be60ee720e7",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt": "e4eaf24c8aa4c5ccc63c40fac31c23bb5047bbedc6035e943fcc7aa13c193a91",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt": "2a928e540d23885917412fca20444068fbfe375b22877cea43c27adbcc3f702f",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt": "758934ccae98cc91f09b9a067d1b323d97cd60c9b8aa752b0570382bebf7d112",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt": "532b7b4f380ee8bcfa22d7d7643e0cfc5f3db622e29c1f001d2e65cc87044edd",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt": "d5b9aa73e4e6c1fbf72bb94c90593581fc097b514ad93fdd50ab95d7dca000ca",
      "/root/.cache/kdev-control/runs/activity-58920/desktop-fold.png": "745254cfceaf9319a36b05159959bcd4c8e199284ba252d24f2a6dcb66539afb",
      "/root/.cache/kdev-control/runs/activity-58920/phone-fold.png": "c65d74c5d65a562be0f135f0819ea8d50e0fcb2c63d4beeb12d7fd2e3161a86d"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/desktop-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The quiet duration sits above the reply and the composer stays in place."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/phone-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The quiet duration sits above the reply and the composer stays in place."
      }
    },
    "resolution": "Added the shared visible-rich-content predicate and kept completed-turn rows as keyed siblings. Added unit coverage for rendered rich metadata, row identity, retained expanded state and stable initial disclosure state."
  },
  {
    "id": "preserve",
    "attempt": 2,
    "revision": "f87c9372bd plus local PR fixup changes",
    "digest": "bb13f44ab10cf6b81db32459b1efabd6fa778176b31e798ab56337ff2b651ca3",
    "observed": "The same keyed read/tool row keeps its expanded output and focus through live completion. Closing the summary hides rows without unmounting them; reopening preserves nested state, and navigation opens the correct completed turn.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt": "bf2c37031320715f217aacd8101578de37d26758501b8d92fef88859dbb871af",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt": "8cf9a9aa9ca7e7557f7e986694e096ab8c3eeb980a4e59ba57c20be60ee720e7",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt": "e4eaf24c8aa4c5ccc63c40fac31c23bb5047bbedc6035e943fcc7aa13c193a91",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt": "2a928e540d23885917412fca20444068fbfe375b22877cea43c27adbcc3f702f",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt": "758934ccae98cc91f09b9a067d1b323d97cd60c9b8aa752b0570382bebf7d112",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt": "532b7b4f380ee8bcfa22d7d7643e0cfc5f3db622e29c1f001d2e65cc87044edd",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt": "d5b9aa73e4e6c1fbf72bb94c90593581fc097b514ad93fdd50ab95d7dca000ca",
      "/root/.cache/kdev-control/runs/activity-58920/desktop-preserve.png": "fafef4b7e7fe6c1ca5704668cd2f5fa763f2ee83f28fc3e22c89d335c0ef8601",
      "/root/.cache/kdev-control/runs/activity-58920/phone-preserve.png": "abf5b2991b2a75b16b05950f86b66824fa1f86e694e9261e9d4df5e18d88d00c"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/desktop-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The inspected command remains expanded under the duration, with the answer available below it."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/phone-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The inspected command remains expanded under the duration, with the answer available below it."
      }
    },
    "resolution": "Kept each transcript row in the same keyed sibling list and drove the summary and row visibility from one-time disclosure state. Updated scroll-to-message to activate the matching completed-turn button."
  },
  {
    "id": "fold",
    "attempt": 3,
    "revision": "0e8e53b08c + local activity fixups",
    "digest": "364605afb690208fe15990b617356a92ea721c153c05acdaade51884e9135bc8",
    "observed": "Timed completed work folded around one final reply and reopened in order. The unit regression confirms an untimed tail keeps the footer status visible; the desktop and phone fold journeys passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-unit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-desktop-e2e.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-mobile-e2e.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-typecheck.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt": "bf2c37031320715f217aacd8101578de37d26758501b8d92fef88859dbb871af",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt": "8cf9a9aa9ca7e7557f7e986694e096ab8c3eeb980a4e59ba57c20be60ee720e7",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt": "e4eaf24c8aa4c5ccc63c40fac31c23bb5047bbedc6035e943fcc7aa13c193a91",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt": "2a928e540d23885917412fca20444068fbfe375b22877cea43c27adbcc3f702f",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt": "758934ccae98cc91f09b9a067d1b323d97cd60c9b8aa752b0570382bebf7d112",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt": "532b7b4f380ee8bcfa22d7d7643e0cfc5f3db622e29c1f001d2e65cc87044edd",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt": "d5b9aa73e4e6c1fbf72bb94c90593581fc097b514ad93fdd50ab95d7dca000ca",
      "/root/.cache/kdev-control/runs/activity-58920/desktop-fold.png": "745254cfceaf9319a36b05159959bcd4c8e199284ba252d24f2a6dcb66539afb",
      "/root/.cache/kdev-control/runs/activity-58920/phone-fold.png": "c65d74c5d65a562be0f135f0819ea8d50e0fcb2c63d4beeb12d7fd2e3161a86d",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-unit.txt": "0c95689f4a8d69d92bcef2f5d22b6f90c78c26701eea0bfbb2f58e143bd76f63",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-desktop-e2e.txt": "11297496f1d8c36ca1f8e55cfd81aa03842e003f450b7690253ea1f3692cc6d5",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-mobile-e2e.txt": "1e32edb5549e964166ad86ded25796a4e33530d74ba46dc25fca19afd643be92",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--desktop-fold.png": "745254cfceaf9319a36b05159959bcd4c8e199284ba252d24f2a6dcb66539afb",
      "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--phone-fold.png": "c65d74c5d65a562be0f135f0819ea8d50e0fcb2c63d4beeb12d7fd2e3161a86d"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--desktop-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The quiet duration sits above the reply and the composer stays in place."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--phone-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The quiet duration sits above the reply and the composer stays in place."
      }
    },
    "resolution": "Reran the mapped activity and completed-turn checks after refreshing the verification inputs."
  },
  {
    "id": "preserve",
    "attempt": 3,
    "revision": "0e8e53b08c + local activity fixups",
    "digest": "364605afb690208fe15990b617356a92ea721c153c05acdaade51884e9135bc8",
    "observed": "The browser helper armed a session.turn.completed wait before releasing the mock agent. Desktop and phone kept the inspected command expanded after completion, with the final answer available below.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-unit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-desktop-e2e.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-mobile-e2e.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-typecheck.txt",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-lint.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt": "bf2c37031320715f217aacd8101578de37d26758501b8d92fef88859dbb871af",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt": "8cf9a9aa9ca7e7557f7e986694e096ab8c3eeb980a4e59ba57c20be60ee720e7",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt": "e4eaf24c8aa4c5ccc63c40fac31c23bb5047bbedc6035e943fcc7aa13c193a91",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt": "2a928e540d23885917412fca20444068fbfe375b22877cea43c27adbcc3f702f",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt": "758934ccae98cc91f09b9a067d1b323d97cd60c9b8aa752b0570382bebf7d112",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-unit.txt": "532b7b4f380ee8bcfa22d7d7643e0cfc5f3db622e29c1f001d2e65cc87044edd",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-e2e.txt": "d5b9aa73e4e6c1fbf72bb94c90593581fc097b514ad93fdd50ab95d7dca000ca",
      "/root/.cache/kdev-control/runs/activity-58920/desktop-preserve.png": "fafef4b7e7fe6c1ca5704668cd2f5fa763f2ee83f28fc3e22c89d335c0ef8601",
      "/root/.cache/kdev-control/runs/activity-58920/phone-preserve.png": "abf5b2991b2a75b16b05950f86b66824fa1f86e694e9261e9d4df5e18d88d00c",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-unit.txt": "0c95689f4a8d69d92bcef2f5d22b6f90c78c26701eea0bfbb2f58e143bd76f63",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-desktop-e2e.txt": "11297496f1d8c36ca1f8e55cfd81aa03842e003f450b7690253ea1f3692cc6d5",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-mobile-e2e.txt": "1e32edb5549e964166ad86ded25796a4e33530d74ba46dc25fca19afd643be92",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--desktop-preserve.png": "fafef4b7e7fe6c1ca5704668cd2f5fa763f2ee83f28fc3e22c89d335c0ef8601",
      "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--phone-preserve.png": "abf5b2991b2a75b16b05950f86b66824fa1f86e694e9261e9d4df5e18d88d00c"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--desktop-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The inspected command remains expanded under the duration, with the answer available below it."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/completed-turn-helpers--phone-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The inspected command remains expanded under the duration, with the answer available below it."
      }
    },
    "resolution": "Reran the mapped activity and completed-turn checks after refreshing the verification inputs."
  },
  {
    "id": "fold",
    "resolution": "Rechecked the affected desktop and phone flows after rebasing and correcting disclosure alignment.",
    "attempt": 4,
    "revision": "155af6d93c + alignment and preparation fixes",
    "digest": "2b4461bef3a559ae6df7b6449b691063f0ba4fc1ce3c5076451f8759c5a8d80e",
    "observed": "Both widths folded intermediate work while retaining the final answer and session preparation. The setup script test also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt": "b8ecdceb07927d75d7ba1fc9b3d8988c641ec193e1f32cce0a1601c9a2f524b1",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt": "c2eb0b2d2ca9bbf74484f4134820c616816af8d9b394c29e5cf88f075a70c71a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt": "5c74a54fc2c6aa19e0609fb47dcefbb36b2750794546d2a74cb84b051ea19179",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-fold.png": "34c3acb8b45bce16a37ca004e1917fb17a78645400b42ef7f8ac4e57a76db710",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-fold.png": "34c843dc3f18c20b04c00dbd8f27106254a013ec2549270f0e4387ade99dc1f9"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths folded intermediate work while retaining the final answer and session preparation. The setup script test also passed."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-fold.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths folded intermediate work while retaining the final answer and session preparation. The setup script test also passed."
      }
    }
  },
  {
    "id": "preserve",
    "resolution": "Rechecked the affected desktop and phone flows after rebasing and correcting disclosure alignment.",
    "attempt": 4,
    "revision": "155af6d93c + alignment and preparation fixes",
    "digest": "2b4461bef3a559ae6df7b6449b691063f0ba4fc1ce3c5076451f8759c5a8d80e",
    "observed": "The command being inspected stayed visible through completion on both widths.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt": "b8ecdceb07927d75d7ba1fc9b3d8988c641ec193e1f32cce0a1601c9a2f524b1",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt": "c2eb0b2d2ca9bbf74484f4134820c616816af8d9b394c29e5cf88f075a70c71a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt": "5c74a54fc2c6aa19e0609fb47dcefbb36b2750794546d2a74cb84b051ea19179",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-preserve.png": "1c00dbb6038783bced80dcd79bfc0a417e2ac92b6b65e03284bd345e4447b914",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-preserve.png": "7dfd1d7bff029a69c4bc6731e7d1e3b41f559736713efcae3926467b1116707e"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "The command being inspected stayed visible through completion on both widths."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-preserve.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "The command being inspected stayed visible through completion on both widths."
      }
    }
  }
]
```
