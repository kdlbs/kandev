---
id: "03-live"
specification_version: 1
title: "Update open cards and prove the journey"
status: pending
wave: 3
depends_on:
  - "01-store"
  - "02-tools"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CARDDATA-001
  - REQ-PLUGINS-CARDDATA-002
  - REQ-PLUGINS-CARDDATA-003
acceptance_criteria:
  - AC-PLUGINS-CARDDATA-001.1
  - AC-PLUGINS-CARDDATA-001.2
  - AC-PLUGINS-CARDDATA-001.3
  - AC-PLUGINS-CARDDATA-002.1
  - AC-PLUGINS-CARDDATA-002.2
  - AC-PLUGINS-CARDDATA-003.1
  - AC-PLUGINS-CARDDATA-003.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-data.md
---

# Task 03 · Update open cards and prove the journey

## Summary

Bind the host hook to Home and full card pages, and update the To-do and Notes starters. Join the managed browser and chat write paths in one two-device journey.

## In scope

- Extend the card snapshot with approved declarations and generation/revision metadata. In `buildChatCardHostContext` and `applyServerState`, keep the committed state distinct from local drafts. Share the queue in a tab across the Home and page views. Guard scoped replies, honor reconnect and keep existing private saves working. For a live managed save, the UI takes the committed snapshot from the server.
- Use `useChatSaved` in the two starters and give Create their declarations. Add the approval line and an inline conflict control below the input, using the existing panel, form and button primitives. User-entered text is always text. Put all new host copy in the plugins locale namespace.
- Integrate against the real backend and bound mock-agent MCP stream. Use an empty, repo-free workspace, and leave the default workflow alone. Set Kanban and Office off explicitly. Assert that condition before sending the first card command.

## Out of scope

A redesigned Home, chat transcript widget, new sidebar items or a drawer for conflicts.

## Acceptance

1. Allow identifies the approved key. Both surfaces update in one hint and fetch cycle without a reload or remount. A delayed response, reconnect or account/workspace switch cannot bring old data back.
2. While a save is held, a disjoint chat edit shows immediately and preserves the user's draft and focus. A same-field edit keeps both versions visible and gives a safe explicit resolution. Reject stale generations and show the reason.
3. Browser readback, both views and reload agree after chat Undo. Other items, the card and its page survive. A conflicting Undo and a blocked data write have visible refusals.

## UI mocks

[Open the mock source](mocks.html). **UI-01** puts the new permission above Allow and Not now (AC-PLUGINS-CARDDATA-001.2). **UI-02** puts the conflict and saved version below the focused editor (AC-PLUGINS-CARDDATA-002.2). Keep the existing desktop card column, compact pending card and full-screen phone card. The conflict stays in the normal scroll flow. Buttons wrap for long translations, with 44px active targets on phones and no clipping or horizontal scroll.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/handlers/plugin_authoring.go",
    "apps/backend/internal/mcp/handlers/plugin_authoring_cards_test.go",
    "apps/backend/internal/mcp/handlers/plugin_authoring_test.go",
    "apps/backend/internal/mcp/profile/builtin_catalog.go",
    "apps/backend/internal/mcp/profile/builtin_descriptors.go",
    "apps/backend/internal/mcp/server/builtin_actions.go",
    "apps/backend/internal/mcp/server/plugin_authoring_tools_test.go",
    "apps/backend/internal/mcp/server/plugin_tools.go",
    "apps/backend/internal/plugins/authoring_access.go",
    "apps/backend/internal/plugins/authoring_access_test.go",
    "apps/backend/internal/plugins/card.go",
    "apps/backend/internal/plugins/card_approval.go",
    "apps/backend/internal/plugins/card_chat_data.go",
    "apps/backend/internal/plugins/card_chat_data_schema.go",
    "apps/backend/internal/plugins/card_chat_data_test.go",
    "apps/backend/internal/plugins/card_data.go",
    "apps/backend/internal/plugins/card_data_reuse_test.go",
    "apps/backend/internal/plugins/card_data_test.go",
    "apps/backend/internal/plugins/card_handlers.go",
    "apps/backend/internal/plugins/card_handlers_test.go",
    "apps/backend/internal/plugins/card_journal_save_test.go",
    "apps/backend/internal/plugins/card_store.go",
    "apps/backend/internal/plugins/card_trial.go",
    "apps/backend/internal/plugins/check.go",
    "apps/backend/internal/plugins/check_test.go",
    "apps/backend/internal/plugins/draft.go",
    "apps/backend/internal/plugins/draft_candidate.go",
    "apps/backend/internal/plugins/draft_test.go",
    "apps/backend/internal/plugins/draft_types.go",
    "apps/backend/internal/plugins/recipe_registry.go",
    "apps/backend/internal/plugins/recipes/card.d.ts",
    "apps/backend/internal/plugins/recipes/notes.tsx",
    "apps/backend/internal/plugins/recipes/todo.tsx",
    "apps/backend/internal/sysprompt/sysprompt.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/web/components/plugins/card-saved-conflict.tsx",
    "apps/web/components/plugins/chat-card-home.tsx",
    "apps/web/components/plugins/chat-card-page.tsx",
    "apps/web/components/plugins/chat-card-panel.test.tsx",
    "apps/web/components/plugins/chat-card-panel.tsx",
    "apps/web/components/plugins/recipe-ui.ts",
    "apps/web/e2e/fixtures/chat-plugin-compiler/card-chat-data-notes-view.js",
    "apps/web/e2e/fixtures/chat-plugin-compiler/card-chat-data-todo-view.js",
    "apps/web/e2e/helpers/chat-plugin-solo.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/plugins/card-chat-data.spec.ts",
    "apps/web/e2e/tests/plugins/card-kit.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-card-chat-data.spec.ts",
    "apps/web/eslint.i18n.options.mjs",
    "apps/web/lib/plugins/card-chat-data.test.tsx",
    "apps/web/lib/plugins/card-chat-data.ts",
    "apps/web/lib/plugins/card-host.ts",
    "apps/web/lib/plugins/card-saved.ts",
    "apps/web/lib/plugins/chat-card-api.ts",
    "apps/web/lib/plugins/chat-card-host-context.ts",
    "apps/web/lib/plugins/chat-card-module.ts",
    "apps/web/lib/plugins/chat-card-modules.ts",
    "apps/web/lib/plugins/chat-card-saved-state.ts",
    "apps/web/lib/plugins/chat-card-session.ts",
    "apps/web/lib/plugins/chat-card-types.ts",
    "apps/web/lib/plugins/chat-card.ts",
    "apps/web/src/locales/en/plugins.json",
    "apps/web/src/locales/fr/plugins.json",
    "apps/web/src/locales/ja/plugins.json",
    "apps/web/src/locales/ko/plugins.json",
    "apps/web/src/locales/pseudo/plugins.json",
    "apps/web/src/locales/pt-pt/plugins.json",
    "apps/web/src/locales/zh-cn/plugins.json",
    "apps/web/src/locales/zh-hk/plugins.json",
    "apps/web/src/locales/zh-tw/plugins.json"
  ],
  "scenarios": [
    {
      "id": "stale-save-draft",
      "ac": [
        "AC-PLUGINS-CARDDATA-002.1",
        "AC-PLUGINS-CARDDATA-002.2"
      ],
      "owner": "03-live",
      "risk": "high",
      "cadence": "early",
      "setup": "Two committed revisions, an in-flight browser save and a newer draft in the same editor",
      "action": "Deliver a newer server snapshot, an older GET response and a late acknowledgement in controlled order. Reconnect and switch workspace during a pending send.",
      "expected": "Committed revision never regresses. The displayed draft and selection survive. No write can update the previous workspace or wrong generation.",
      "check": "card-chat-data.test.tsx with fake timers and deferred replies",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "blank-to-live-and-undo",
      "ac": [
        "AC-PLUGINS-CARDDATA-001.1",
        "AC-PLUGINS-CARDDATA-001.2",
        "AC-PLUGINS-CARDDATA-001.3",
        "AC-PLUGINS-CARDDATA-002.1",
        "AC-PLUGINS-CARDDATA-002.2",
        "AC-PLUGINS-CARDDATA-003.1",
        "AC-PLUGINS-CARDDATA-003.2"
      ],
      "owner": "03-live",
      "cadence": "integrated",
      "setup": "Fresh solo workspace, both apps off, desktop Home, phone full card and two bound chats",
      "action": "Build To-do. Decline, then Allow. Open its page. Add Bread from phone. From a different chat, read Bread, append Milk and tick Bread in one call. Hold phone input while that commit lands. Add Eggs on desktop, then undo the chat batch. Reload, remove and restore. Check a stale write and a bad schema edit.",
      "expected": "Both views update without navigation. Local typing is intact. Undo restores Bread and keeps Eggs and the page. A different generation rejects the stale write, reloaded data matches, and the previous version remains live after an invalid edit.",
      "check": "card-chat-data.spec.ts via sendAgentCommand and a separate state readback",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "phone-note-conflict",
      "ac": [
        "AC-PLUGINS-CARDDATA-002.1",
        "AC-PLUGINS-CARDDATA-002.2"
      ],
      "owner": "03-live",
      "cadence": "integrated",
      "setup": "A savable note on the phone with a paused outgoing write",
      "action": "Type a draft, let chat change the same note, then release the paused write. Compare saved and draft text, choose Use saved value and repeat with Save my edit.",
      "expected": "Text and focus survive the race. Both actions are visible and measure at least 44 CSS px as touch targets. The selected outcome persists on reload. No horizontal overflow.",
      "check": "mobile-card-chat-data.spec.ts with the mobile-chrome project, 390 px and narrow fine pointer",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

Make the first unit case fail before adding production sync logic. Change a remote value while a save is pending and assert that the committed slot advances while the dirty input stays put. The browser test must fail first on “Milk appears in the already-open card without reload.” For pressure cases, hold sends and resolve them by route interception or deferred promises. Use no timed sleeps.

```bash
pnpm --dir apps/web test -- card-chat-data card-saved card-host chat-card-panel
pnpm --dir apps/web run typecheck
pnpm --dir apps/web run i18n:check
(cd apps/backend && KANDEV_TSC_REAL=1 go test -trimpath -tags fts5 ./internal/plugins -run '^(TestRecipeCheckChatSavedTypes|TestRecipeCheckRealCompiler)$' -count=1)
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:raw --project=chromium --workers=1 tests/plugins/card-chat-data.spec.ts tests/plugins/card-kit.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:raw --project=mobile-chrome --workers=1 tests/plugins/mobile-card-chat-data.spec.ts
```

Use a dedicated `KANDEV_E2E_SCREENSHOT_DIR` under the epic runs folder. Record the command, revision and file paths when the checks run. Repeat the main read, add-and-tick and Undo prompts in an eligible real chat before making a real-agent claim. Add a second Bread row and verify an ambiguous request asks which row without a write. Use the scripted MCP journey for transport and behavior. Use plain prompts to check tool choice.

## Files to edit

- `apps/web/lib/plugins/card-chat-data.ts` and `card-chat-data.test.tsx` in that directory (new). Update `card-host.ts`, `card-saved.ts`, `chat-card-host-context.ts`, `chat-card-api.ts`, `chat-card-types.ts`, `chat-card-session.ts`, `chat-card-module.ts`, `chat-card-modules.ts`, `chat-card-saved-state.ts` and `chat-card.ts` in the same directory.
- `apps/web/components/plugins/card-saved-conflict.tsx` (new), `chat-card-panel.tsx`, `chat-card-panel.test.tsx` and `recipe-ui.ts` in the same directory. Add any new guarded copy to `apps/web/eslint.i18n.options.mjs` and the nine locale files in the manifest.
- `apps/backend/internal/plugins/recipe_registry.go`, `check.go`, `check_test.go`, `recipes/todo.tsx`, `recipes/notes.tsx` and `recipes/card.d.ts` in that subtree. Register the conflict component's type and binding there.
- `apps/web/e2e/tests/plugins/card-chat-data.spec.ts`, `apps/web/e2e/tests/plugins/mobile-card-chat-data.spec.ts`, `apps/web/e2e/fixtures/chat-plugin-compiler/card-chat-data-todo-view.js` and `apps/web/e2e/fixtures/chat-plugin-compiler/card-chat-data-notes-view.js` (new). Adapt `apps/web/e2e/tests/plugins/card-kit.spec.ts` to the new starter consent and new POST payload, and `apps/web/e2e/helpers/chat-plugin-solo.ts` to dispatch the starter and compiler fixtures.

## Inputs

- [Open browsers](../../specs/plugins/system-design/chat-home-card-data.md#open-browsers-req-plugins-carddata-002).
- `apps/web/lib/plugins/chat-card.ts:278-334` has state and request ordering. `apps/web/e2e/helpers/chat-plugin-solo.ts:366-392` sends MCP commands and reads back the backend state independently. Keep the two checks.

## Dependencies and screens

Tasks 01 and 02. Capture the working app at 1440×900 and 390×844, light and dark. Open the full card on phone, with the on-screen input focused in the draft cases.

- `allow-chat-data`, `declined-keeps-card`, `todo-empty` and `shape-refused`.
- `chat-read`, `todo-live-while-typing`, `data-undo-keeps-eggs` and `undo-conflict`.
- `notes-save-conflict`, `notes-conflict-resolved` and `restored-todo`.

The chat-only check should show the result or refusal in the transcript. For the live and Undo checks capture the card on each device, including its unchanged page entry after Undo. Confirm the empty, failure and pending states are legible, and save the recorded run under the workbench captures.

## Results

Pending.
