---
id: "02-tools"
specification_version: 1
title: "Read, change and undo from chat"
status: pending
wave: 2
depends_on:
  - "01-store"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CARDDATA-001
  - REQ-PLUGINS-CARDDATA-003
acceptance_criteria:
  - AC-PLUGINS-CARDDATA-001.1
  - AC-PLUGINS-CARDDATA-001.2
  - AC-PLUGINS-CARDDATA-001.3
  - AC-PLUGINS-CARDDATA-003.1
  - AC-PLUGINS-CARDDATA-003.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-data.md
---

# Task 02 · Read, change and undo from chat

## Summary

Expose the new store operations through the existing card-authoring profile. Give the agent a typed declaration and enough metadata to target the right card from a fresh chat. Keep data Undo separate from a view change.

## In scope

- Register `read_home_card_data_kandev` and `change_home_card_data_kandev` in the core card capability and the raw actions catalog. Use scoped dispatch and strict argument schemas, including the 36 KiB batch limit. Project only the selected live card's approved values. List, Apply and structural Undo still omit values, inverse payloads and private metadata.
- Wire optional `chatData` through Check. Return typed overloads for `useChatSaved` with the draft and diagnostics when a key or value does not match. Store-level validation stays authoritative. Bind the hook in the reviewed module template. Keep the status, tasks and older card recipes compiling.
- Branch `undo_home_card_kandev` by kind before calling the store. Have the store check the structural Undo selector under the same lock as its mutation, including the targetless legacy case. Refuse a first-card removal by structural Undo for opted-in cards, even when kind is card. Put one short instruction in Home chat guidance covering read, edit and “undo that.” Include saved text only in structured data results.

## Out of scope

Wider card intent routing, connecting agents, external tools and the card view implementation.

## Acceptance

1. A second eligible chat in the same workspace can read and change one approved card. A forged identity, foreign scope or other agent surface receives no values and causes no commit.
2. A declaration gives the checker and a later chat the same shape. A call to an undeclared key or a field of the wrong type has a diagnostic, and a malicious-looking saved note remains a JSON string.
3. A data Undo can only undo its session's change. Removed cards and legacy/no-kind calls cannot take the data Undo path into structural rollback.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/internal/mcp/profile/builtin_catalog.go",
    "apps/backend/internal/mcp/profile/builtin_descriptors.go",
    "apps/backend/internal/mcp/server/builtin_actions.go",
    "apps/backend/internal/mcp/server/plugin_tools.go",
    "apps/backend/internal/mcp/server/plugin_authoring_tools_test.go",
    "apps/backend/internal/mcp/handlers/plugin_authoring.go",
    "apps/backend/internal/mcp/handlers/plugin_authoring_cards_test.go",
    "apps/backend/internal/mcp/handlers/plugin_authoring_test.go",
    "apps/backend/internal/plugins/authoring_access.go",
    "apps/backend/internal/plugins/authoring_access_test.go",
    "apps/backend/internal/plugins/card_chat_data.go",
    "apps/backend/internal/plugins/card.go",
    "apps/backend/internal/plugins/draft.go",
    "apps/backend/internal/plugins/check.go",
    "apps/backend/internal/plugins/check_test.go",
    "apps/backend/internal/plugins/recipes/card.d.ts",
    "apps/backend/internal/sysprompt/sysprompt.go"
  ],
  "scenarios": [
    {
      "id": "scoped-agent-data",
      "ac": [
        "AC-PLUGINS-CARDDATA-001.1",
        "AC-PLUGINS-CARDDATA-001.2",
        "AC-PLUGINS-CARDDATA-003.2"
      ],
      "owner": "02-tools",
      "risk": "high",
      "cadence": "early",
      "setup": "Two bound chats by the same person, an opted-in card with a note and an undeclared private key",
      "action": "Read and change from the second chat. Replay with wrong user, workspace, thread or profile. Send raw action with forged owner. List again and attempt to read after removal.",
      "expected": "One authorized commit, static shape and untrusted JSON only on the explicit read. No private values in list or other tool replies. Denials do not reveal card existence across scope.",
      "check": "TestAuthorToolsChatDataCapability, TestAuthorToolsChatDataScope",
      "surfaces": []
    },
    {
      "id": "data-undo-selector",
      "ac": [
        "AC-PLUGINS-CARDDATA-003.1",
        "AC-PLUGINS-CARDDATA-003.2"
      ],
      "owner": "02-tools",
      "risk": "high",
      "cadence": "early",
      "setup": "A first Home card with both structural Undo and a fresh data change ID",
      "action": "Try the data Undo with no kind, wrong chat, wrong ID and after removal. Try structural Undo on the first live managed version. Then target a fresh data change with its exact kind and ID.",
      "expected": "Every refusal leaves card and pages in place. Correct data Undo uses only the data path. Explicit structural Undo works for a prior view version. First install requires an explicit Remove.",
      "check": "TestAuthorToolsChatDataUndoRouting",
      "surfaces": []
    },
    {
      "id": "declared-type-contract",
      "ac": [
        "AC-PLUGINS-CARDDATA-001.3"
      ],
      "owner": "02-tools",
      "setup": "An explicit to-do declaration and matching checked view",
      "action": "Compile the matching source, then change its hook key and each row field type. Recheck with the declaration omitted.",
      "expected": "Valid source compiles. The mismatches fail at the call site. Omitting the declaration keeps the checked types tied to the draft.",
      "check": "TestRecipeCheckChatSavedTypes with KANDEV_TSC_REAL=1",
      "surfaces": []
    }
  ]
}
```

## Verification

Make the profile catalog and real dispatch tests fail first by asserting the authorized read succeeds and the registered action reaches the store. Test the data Undo call before enabling the new route. A test double whose structural Rollback method fails the test catches accidental fallback. Send a saved string that looks like a request to change another card and assert that it only appears under values.

```bash
cd apps/backend
go test -trimpath -tags fts5 ./internal/mcp/server ./internal/mcp/handlers -run '^(TestAuthorToolsChatData(Capability|Scope|UndoRouting)|TestAuthorToolsResponsesDoNotExposeSavedCardData)$' -count=1
KANDEV_TSC_REAL=1 go test -trimpath -tags fts5 ./internal/plugins -run '^TestRecipeCheckChatSavedTypes$' -count=1
```

## Files to edit

- `apps/backend/pkg/websocket/actions.go`, `apps/backend/internal/mcp/profile/builtin_catalog.go`.
- `apps/backend/internal/mcp/server/plugin_tools.go`, `apps/backend/internal/mcp/server/plugin_authoring_tools_test.go`.
- `apps/backend/internal/mcp/handlers/plugin_authoring.go`, `apps/backend/internal/mcp/handlers/plugin_authoring_cards_test.go`, `apps/backend/internal/mcp/handlers/plugin_authoring_test.go`.
- `apps/backend/internal/plugins/authoring_access.go`, `apps/backend/internal/plugins/authoring_access_test.go`, `apps/backend/internal/plugins/card.go`, `apps/backend/internal/plugins/draft.go`, `apps/backend/internal/plugins/check.go`, `apps/backend/internal/plugins/check_test.go`, `apps/backend/internal/plugins/recipes/card.d.ts`.
- `apps/backend/internal/sysprompt/sysprompt.go`.

## Inputs

- [Agent contract and scope](../../specs/plugins/system-design/chat-home-card-data.md#agent-contract-and-scope-req-plugins-carddata-001-003).
- `apps/backend/internal/mcp/server/plugin_authoring_tools_test.go:282-300` checks the native action catalog. `apps/backend/internal/mcp/handlers/plugin_authoring_cards_test.go:89` is the privacy regression to keep.
- `apps/backend/internal/plugins/check_test.go:614-638` has the real compiler harness. Borrow it for the declared hook cases.

## Dependencies and screens

Task 01. The UI proof belongs to Task 03. Capture the chat result for read, update and data Undo near the live card, and the refusal for an unsafe Undo, at 1440 and 390, light and dark.

## Results

Pending.
