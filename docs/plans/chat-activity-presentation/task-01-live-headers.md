---
id: "01-live-headers"
specification_version: 1
title: "Live tool headers and activity icons"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPACT-ACTIVITY-004
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-004.1
  - AC-UI-COMPACT-ACTIVITY-004.2
  - AC-UI-COMPACT-ACTIVITY-004.3
---

# Task 01: Live tool headers and activity icons

## Summary

Use the existing activity projection and disclosure state. Separate action from safe detail, summarize by operation kind and apply the fixed icon slot to expandable rows.

## In scope

Native desktop and phone transcripts in Task Chat and Quick Chat. Cover the states in UI-01 and localize new labels.

## Out of scope

No provider changes, new persistence, coordinator redesign, permission changes or terminal renderer replacement.

## Acceptance

- One row updates without opening, wrapping, stale motion, sensitive arguments or count drift. Manual expansion survives.
- Icons change without text displacement. File types, exact counts, commands, failure outcomes and original actions are reachable.

## ASCII UI preview

### UI-01: Live task or Quick Chat, desktop and phone

```text
Before   >  3  Running command pnpm
After    [grid] 3  Running command  pnpm run typecheck...
Gap      [term] 3  Last command     pnpm run typecheck...
Settled  [term] Ran 3 commands
Hover    >      Ran 3 commands
Open     v      Ran 3 commands
         | [term] Check types  pnpm run typecheck
         | [term] Run tests   pnpm test
         | [term] Check UI    pnpm e2e:raw
```

These states share one row. Keep the latest action in the collapsed header while streaming. The live preview supersedes the earlier two-line mock. Only reader activation opens the list. Use muted monospace for secondary detail and the existing status footer for time. In a file group use file-type icons. Thinking uses the same fixed slot. Check 004.1 through 004.3 in the live and inspection journeys.

Both layouts keep one transcript scroll area and the composer in place. On phone retain a visible disclosure cue and 44px touch targets. Ellipsize only long details. The labels and spacing illustrate the hierarchy. Respect reduced motion.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/messages/context-compaction-message.tsx",
    "apps/web/e2e/tests/chat/context-compaction-helpers.ts",
    "apps/web/e2e/tests/chat/context-compaction.spec.ts",
    "apps/web/e2e/tests/chat/mobile-context-compaction.spec.ts",
    "apps/web/components/task/chat/messages/activity-disclosure.tsx",
    "apps/web/e2e/tests/chat/completed-turn-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-repeated-tool-activity.spec.ts",
    "apps/web/components/task/chat/messages/activity-label.ts",
    "apps/web/components/task/chat/messages/turn-group-message.tsx",
    "apps/web/components/task/chat/messages/turn-group-message.test.tsx",
    "apps/web/components/task/chat/messages/turn-group-live-activity.test.tsx",
    "apps/web/components/task/chat/messages/thinking-message.tsx",
    "apps/web/components/task/chat/messages/thinking-message.test.tsx",
    "apps/web/components/task/chat/messages/expandable-row.tsx",
    "apps/web/components/task/chat/messages/tool-read-message.tsx",
    "apps/web/components/task/chat/messages/tool-read-message.test.tsx",
    "apps/web/components/task/chat/messages/tool-search-message.tsx",
    "apps/web/hooks/chat-activity.ts",
    "apps/web/hooks/chat-activity.test.ts",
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
      "id": "latest",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-004.1"
      ],
      "owner": "01-live-headers",
      "setup": "Start closed with a read and overlapping commands in Task Chat and Quick Chat",
      "action": "Stream a long command, an older completion and a gap, then a search. Open manually and stream again",
      "expected": "One row updates without opening, wrapping, stale motion, sensitive arguments or count drift. Manual expansion survives.",
      "check": "Extend live activity updates the same row and respects manual expansion. Measure row height, count and expanded state across frames.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "inspect",
      "ac": [
        "AC-UI-COMPACT-ACTIVITY-004.2",
        "AC-UI-COMPACT-ACTIVITY-004.3"
      ],
      "owner": "01-live-headers",
      "setup": "Use completed reads, repeated and mixed tools, a failure and Thinking",
      "action": "Hover, focus, use Enter and Space, then tap on phone. Inspect file and command details and retry failed output",
      "expected": "Icons change without text displacement. File types, exact counts, commands, failure outcomes and original actions are reachable.",
      "check": "Extend inspect a compact run without moving the reader and Quick Chat failure inspection. Compare text bounds before and after hover, verify touch targets and inspect reduced motion.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the mapped component regressions first. Use the supported locale generators after translating source catalogs. Capture the scenarios above at 1280px and 390px, including 320px overflow checks. Record frame measurements and review status visibility, clipping and focus. Order 02 owns the integrated browser batch before completion of both orders. Refresh input lists and evidence for shared changes.

```bash
(cd apps && pnpm install --frozen-lockfile)
cd apps/web
pnpm exec vitest run components/task/chat/messages/turn-group-message.test.tsx components/task/chat/messages/turn-group-live-activity.test.tsx components/task/chat/messages/thinking-message.test.tsx components/task/chat/messages/tool-read-message.test.tsx hooks/chat-activity.test.ts
pnpm run i18n:zh-hant
pnpm run i18n:pseudo
pnpm run i18n:check
pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/messages/activity-label.ts components/task/chat/messages/turn-group-message.tsx components/task/chat/messages/turn-group-message.test.tsx components/task/chat/messages/turn-group-live-activity.test.tsx components/task/chat/messages/thinking-message.tsx components/task/chat/messages/thinking-message.test.tsx components/task/chat/messages/expandable-row.tsx components/task/chat/messages/tool-read-message.tsx components/task/chat/messages/tool-read-message.test.tsx components/task/chat/messages/tool-search-message.tsx hooks/chat-activity.ts hooks/chat-activity.test.ts e2e/tests/chat/compact-activity-helpers.ts e2e/tests/chat/quick-chat-compact-activity-helpers.ts e2e/tests/chat/compact-activity.spec.ts e2e/tests/chat/mobile-compact-activity.spec.ts
pnpm run typecheck
pnpm e2e:run --host --shards 1 --project chromium tests/chat/compact-activity.spec.ts
pnpm e2e:run --host --shards 1 --project chromium tests/chat/context-compaction.spec.ts
pnpm e2e:raw --project=mobile-chrome tests/chat/mobile-compact-activity.spec.ts tests/chat/mobile-repeated-tool-activity.spec.ts tests/chat/mobile-context-compaction.spec.ts
```

## Files likely touched

- `apps/web/components/task/chat/messages/activity-label.ts`
- `apps/web/components/task/chat/messages/turn-group-message.tsx`
- `apps/web/components/task/chat/messages/turn-group-message.test.tsx`
- `apps/web/components/task/chat/messages/turn-group-live-activity.test.tsx`
- `apps/web/components/task/chat/messages/thinking-message.tsx`
- `apps/web/components/task/chat/messages/thinking-message.test.tsx`
- `apps/web/components/task/chat/messages/expandable-row.tsx`
- `apps/web/components/task/chat/messages/tool-read-message.tsx`
- `apps/web/components/task/chat/messages/tool-read-message.test.tsx`
- `apps/web/components/task/chat/messages/tool-search-message.tsx`
- `apps/web/hooks/chat-activity.ts`
- `apps/web/hooks/chat-activity.test.ts`

- Shared compact activity helpers and chat locale catalogs listed in scenario inputs.

## Dependencies

None.

## Risks

An old terminal result could replace the running command. Replay out of order and verify the same header and status.

## Parallelism

Sequential due to common browser fixtures and locale catalogs.

## Inputs

Use the linked design and the existing compact activity and reading stability helpers.

## Results

The mock agent and seeded transcript cases ran on Chromium and emulated mobile Chrome. Earlier checks exposed the old header labels and a misclassification of successful turn metadata.

```json
[
  {
    "id": "latest",
    "attempt": 1,
    "revision": "5292bb9219 + local chat activity changes",
    "digest": "37a7df8f0f769c4d78059425e44d275f3f4ba86b321dcbe7aff56be99f6a8af1",
    "observed": "The header stayed closed with pnpm test between calls. A later edit retained its place after an older command failed. Manual opening and closing survived further events. The compaction label originally started 8 CSS pixels to the right of prose and tool headers. Removing the extra padding aligned all three on desktop and phone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt",
      "/root/.cache/kdev-control/runs/activity-58920/alignred.txt",
      "/root/.cache/kdev-control/runs/activity-58920/alignunit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/aligndesk.txt",
      "/root/.cache/kdev-control/runs/activity-58920/alignmobile.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt": "bf2c37031320715f217aacd8101578de37d26758501b8d92fef88859dbb871af",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt": "8cf9a9aa9ca7e7557f7e986694e096ab8c3eeb980a4e59ba57c20be60ee720e7",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt": "e4eaf24c8aa4c5ccc63c40fac31c23bb5047bbedc6035e943fcc7aa13c193a91",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt": "2a928e540d23885917412fca20444068fbfe375b22877cea43c27adbcc3f702f",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt": "758934ccae98cc91f09b9a067d1b323d97cd60c9b8aa752b0570382bebf7d112",
      "/root/.cache/kdev-control/runs/activity-58920/desktop-latest.png": "63c604228995d0760d3c146a7221ce83a392072bfa8314bc0cc6c715dd5f7a47",
      "/root/.cache/kdev-control/runs/activity-58920/phone-latest.png": "12b8ef619c03ef52ba1792151ad115760731e20d8b91eadf7732975bc6b1a730",
      "/root/.cache/kdev-control/runs/activity-58920/alignred.txt": "a31aa762b3401a173675d844a59f13ed1a429385aac0dcf33de6b8f212beb7a7",
      "/root/.cache/kdev-control/runs/activity-58920/alignunit.txt": "4a723a98512fc10fe6401126e717b95e7811ce4cfdb114b923ea2e9412008447",
      "/root/.cache/kdev-control/runs/activity-58920/aligndesk.txt": "37b1ab3cf4659d5d24f51b052a74cc005c21c3106abaa7024cd126d59a6bcc16",
      "/root/.cache/kdev-control/runs/activity-58920/alignmobile.txt": "a55b7293f80c9360ab43a3ff40a6b9405c9fcf8b149d24cc7627b4c8a08e763a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/desktop-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The latest command shares a line with the count and does not compete with the working indicator."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/phone-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The latest command shares a line with the count and does not compete with the working indicator."
      }
    }
  },
  {
    "id": "inspect",
    "attempt": 1,
    "revision": "5292bb9219 + local chat activity changes",
    "digest": "37a7df8f0f769c4d78059425e44d275f3f4ba86b321dcbe7aff56be99f6a8af1",
    "observed": "Keyboard and tap reopened the group with both file links. Hover left the desktop label bounds unchanged. Narrow mobile layout retained the full disclosure target. Quick Chat exposed paired failures and the exit status.",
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
      "/root/.cache/kdev-control/runs/activity-58920/desktop-inspect.png": "92aec54d035214fe6eb089887eaf31b67b267f765ba756237cf308bb68c23ca4",
      "/root/.cache/kdev-control/runs/activity-58920/phone-inspect.png": "933a91987e78827d430afdcbab431f6a3093af7efb46884a5369cbde79b21420"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/desktop-inspect.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "File icons and the thin guide distinguish the two files. The open group uses a downward chevron."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/phone-inspect.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "File icons and the thin guide distinguish the two files. The open group uses a downward chevron."
      }
    }
  },
  {
    "id": "latest",
    "attempt": 2,
    "revision": "0e8e53b08c + local activity fixups",
    "digest": "77bfaa86659bad65e15cde4cf3a6bf40c881cdab255276eed94871dc6309bd56",
    "observed": "Desktop and mobile retained the latest live tool row and its manual state. Desktop and mobile context-compaction timelines kept their details reachable; mobile repeated terminal commands remained grouped.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt",
      "/root/.cache/kdev-control/runs/activity-58920/alignred.txt",
      "/root/.cache/kdev-control/runs/activity-58920/alignunit.txt",
      "/root/.cache/kdev-control/runs/activity-58920/aligndesk.txt",
      "/root/.cache/kdev-control/runs/activity-58920/alignmobile.txt",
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
      "/root/.cache/kdev-control/runs/activity-58920/desktop-latest.png": "63c604228995d0760d3c146a7221ce83a392072bfa8314bc0cc6c715dd5f7a47",
      "/root/.cache/kdev-control/runs/activity-58920/phone-latest.png": "12b8ef619c03ef52ba1792151ad115760731e20d8b91eadf7732975bc6b1a730",
      "/root/.cache/kdev-control/runs/activity-58920/alignred.txt": "a31aa762b3401a173675d844a59f13ed1a429385aac0dcf33de6b8f212beb7a7",
      "/root/.cache/kdev-control/runs/activity-58920/alignunit.txt": "4a723a98512fc10fe6401126e717b95e7811ce4cfdb114b923ea2e9412008447",
      "/root/.cache/kdev-control/runs/activity-58920/aligndesk.txt": "37b1ab3cf4659d5d24f51b052a74cc005c21c3106abaa7024cd126d59a6bcc16",
      "/root/.cache/kdev-control/runs/activity-58920/alignmobile.txt": "a55b7293f80c9360ab43a3ff40a6b9405c9fcf8b149d24cc7627b4c8a08e763a",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-desktop-e2e.txt": "11297496f1d8c36ca1f8e55cfd81aa03842e003f450b7690253ea1f3692cc6d5",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-mobile-e2e.txt": "1e32edb5549e964166ad86ded25796a4e33530d74ba46dc25fca19afd643be92",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--desktop-latest.png": "362cfcefbe26d44384cbe2389d0023d0d35b7bdf35fdda3e709cbdd2847146ab",
      "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--phone-latest.png": "8bf4a743218e66ac9cf846e4211cbcff2cf8a2042594034c96bde89a889cffbf"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--desktop-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "The latest command shares a line with the count and does not compete with the working indicator."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--phone-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "The latest command shares a line with the count and retains the disclosure cue."
      }
    },
    "resolution": "Reran the mapped activity and completed-turn checks after refreshing the verification inputs."
  },
  {
    "id": "inspect",
    "attempt": 2,
    "revision": "0e8e53b08c + local activity fixups",
    "digest": "77bfaa86659bad65e15cde4cf3a6bf40c881cdab255276eed94871dc6309bd56",
    "observed": "Desktop and phone retained expanded inspection through live completion. Mobile repeated terminal activity compacted inside the expanded turn, and context-compaction details remained reachable without horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/activity-58920/actunit3.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actdesk4.txt",
      "/root/.cache/kdev-control/runs/activity-58920/actphone.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acttypes7.txt",
      "/root/.cache/kdev-control/runs/activity-58920/acti18n.txt",
      "/root/.cache/kdev-control/runs/activity-58920/activity-red.txt",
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
      "/root/.cache/kdev-control/runs/activity-58920/desktop-inspect.png": "92aec54d035214fe6eb089887eaf31b67b267f765ba756237cf308bb68c23ca4",
      "/root/.cache/kdev-control/runs/activity-58920/phone-inspect.png": "933a91987e78827d430afdcbab431f6a3093af7efb46884a5369cbde79b21420",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-desktop-e2e.txt": "11297496f1d8c36ca1f8e55cfd81aa03842e003f450b7690253ea1f3692cc6d5",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-mobile-e2e.txt": "1e32edb5549e964166ad86ded25796a4e33530d74ba46dc25fca19afd643be92",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-typecheck.txt": "05f7d7f50e3fdcc1093219b21ff9a4d3aaffcd53ff55e15b4024bd29c2f9e163",
      "/root/.cache/kdev-control/runs/activity-58920/fixup-final-lint.txt": "49941126a2844d44453979f1544eaff9263b4619b80ee34637a9515222c75635",
      "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--desktop-activity.png": "27071b3e45dd60589b9c235bb772087b5b028bce8416904d35096807bfc38a33",
      "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--phone-activity.png": "3f19ea73d3016faf94c525342cca60f05bd0b485b6a2ed50823383e35981ab35"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--desktop-activity.png",
        "simplicity_verdict": "pass",
        "simplicity": "Keyboard and pointer use the same disclosure row.",
        "visual_verdict": "pass",
        "visual": "Expanded activity remains readable within the transcript."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/activity-58920/final/compact-activity-helpers--phone-activity.png",
        "simplicity_verdict": "pass",
        "simplicity": "Touch uses the full row and a visible disclosure cue.",
        "visual_verdict": "pass",
        "visual": "Expanded activity remains reachable without horizontal overflow."
      }
    },
    "resolution": "Reran the mapped activity and completed-turn checks after refreshing the verification inputs."
  },
  {
    "id": "latest",
    "resolution": "Rechecked the affected desktop and phone flows after rebasing and correcting disclosure alignment.",
    "attempt": 3,
    "revision": "155af6d93c + alignment and preparation fixes",
    "digest": "c5bfeee5b12dd3c83bf3c6cee4e1330e3233a49c252fa388beea6ba122b1a9da",
    "observed": "Both widths kept the latest action visible while the group remained closed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt": "b8ecdceb07927d75d7ba1fc9b3d8988c641ec193e1f32cce0a1601c9a2f524b1",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt": "c2eb0b2d2ca9bbf74484f4134820c616816af8d9b394c29e5cf88f075a70c71a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt": "5c74a54fc2c6aa19e0609fb47dcefbb36b2750794546d2a74cb84b051ea19179",
      "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--desktop-latest.png": "c73ca006a379e25e7dee87333019d36eb0a749a8de6dfcf97e4e1603ba570d3a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--phone-latest.png": "d9b0519f3f42daa3512e962a2aa979c421c4189bfc95b6b149bc7e3c62bb5d0f"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--desktop-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths kept the latest action visible while the group remained closed."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--phone-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths kept the latest action visible while the group remained closed."
      }
    }
  },
  {
    "id": "inspect",
    "resolution": "Rechecked the affected desktop and phone flows after rebasing and correcting disclosure alignment.",
    "attempt": 3,
    "revision": "155af6d93c + alignment and preparation fixes",
    "digest": "c5bfeee5b12dd3c83bf3c6cee4e1330e3233a49c252fa388beea6ba122b1a9da",
    "observed": "Both widths expanded the group. The chevron and label centres differed by at most one CSS pixel in the captures.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt": "b8ecdceb07927d75d7ba1fc9b3d8988c641ec193e1f32cce0a1601c9a2f524b1",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt": "c2eb0b2d2ca9bbf74484f4134820c616816af8d9b394c29e5cf88f075a70c71a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt": "5c74a54fc2c6aa19e0609fb47dcefbb36b2750794546d2a74cb84b051ea19179",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-inspect.png": "d88724ef44cc5406b01ad689120d0aec61cb84e7e3e076a5dad080047c38806a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-inspect.png": "1d63d56da73e96bce2efff694d89d0c65e3cffb741d4535204a6ed081cb93eef"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-inspect.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths expanded the group. The chevron and label centres differed by at most one CSS pixel in the captures."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-inspect.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths expanded the group. The chevron and label centres differed by at most one CSS pixel in the captures."
      }
    }
  },
  {
    "id": "latest",
    "resolution": "Preserved the spinner in the preparation panel. Reran activity disclosure checks for the shared row.",
    "attempt": 4,
    "revision": "a0bff27c1c + preparation status fix",
    "digest": "431cfd6600356fb2c167757a609a768b60f079368341b61f56d4fa9c1542502b",
    "observed": "Both widths kept the latest action visible while the group remained closed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/prepare-spinner-followup.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt": "b8ecdceb07927d75d7ba1fc9b3d8988c641ec193e1f32cce0a1601c9a2f524b1",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt": "c2eb0b2d2ca9bbf74484f4134820c616816af8d9b394c29e5cf88f075a70c71a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt": "5c74a54fc2c6aa19e0609fb47dcefbb36b2750794546d2a74cb84b051ea19179",
      "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--desktop-latest.png": "c73ca006a379e25e7dee87333019d36eb0a749a8de6dfcf97e4e1603ba570d3a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--phone-latest.png": "d9b0519f3f42daa3512e962a2aa979c421c4189bfc95b6b149bc7e3c62bb5d0f",
      "/root/.cache/kdev-control/runs/pr6127-alignment/prepare-spinner-followup.txt": "5e04d92932bebd13880e44a841b9ff5f7a6baffb5c534cf266fd77dbe3205206"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--desktop-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths kept the latest action visible while the group remained closed."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/compact-activity-helpers--phone-latest.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths kept the latest action visible while the group remained closed."
      }
    }
  },
  {
    "id": "inspect",
    "resolution": "Preserved the spinner in the preparation panel. Reran activity disclosure checks for the shared row.",
    "attempt": 4,
    "revision": "a0bff27c1c + preparation status fix",
    "digest": "431cfd6600356fb2c167757a609a768b60f079368341b61f56d4fa9c1542502b",
    "observed": "Both widths expanded the group. The chevron and label centres differed by at most one CSS pixel in the captures.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt",
      "/root/.cache/kdev-control/runs/pr6127-alignment/prepare-spinner-followup.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6127-alignment/filelog.txt": "b8ecdceb07927d75d7ba1fc9b3d8988c641ec193e1f32cce0a1601c9a2f524b1",
      "/root/.cache/kdev-control/runs/pr6127-alignment/green.txt": "c2eb0b2d2ca9bbf74484f4134820c616816af8d9b394c29e5cf88f075a70c71a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/unit.txt": "5c74a54fc2c6aa19e0609fb47dcefbb36b2750794546d2a74cb84b051ea19179",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-inspect.png": "d88724ef44cc5406b01ad689120d0aec61cb84e7e3e076a5dad080047c38806a",
      "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-inspect.png": "1d63d56da73e96bce2efff694d89d0c65e3cffb741d4535204a6ed081cb93eef",
      "/root/.cache/kdev-control/runs/pr6127-alignment/prepare-spinner-followup.txt": "5e04d92932bebd13880e44a841b9ff5f7a6baffb5c534cf266fd77dbe3205206"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--desktop-inspect.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths expanded the group. The chevron and label centres differed by at most one CSS pixel in the captures."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6127-alignment/completed-turn-helpers--phone-inspect.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action stays within reach at this width.",
        "visual_verdict": "pass",
        "visual": "Both widths expanded the group. The chevron and label centres differed by at most one CSS pixel in the captures."
      }
    }
  }
]
```
