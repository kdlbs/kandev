---
id: "01-store"
specification_version: 1
title: "Validate and commit saved changes"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CARDDATA-001
  - REQ-PLUGINS-CARDDATA-002
  - REQ-PLUGINS-CARDDATA-003
acceptance_criteria:
  - AC-PLUGINS-CARDDATA-001.2
  - AC-PLUGINS-CARDDATA-001.3
  - AC-PLUGINS-CARDDATA-002.2
  - AC-PLUGINS-CARDDATA-003.1
  - AC-PLUGINS-CARDDATA-003.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-data.md
---

# Task 01 · Validate and commit saved changes

## Summary

Add checked declarations and a single journal operation for conditional data edits. Prepare the viewer-bound browser route and a separate data inverse. Keep the existing private key path.

## In scope

- Persist the optional declaration through `DraftStore.CheckDraft` and `Candidate`, including in the Check request hash. Validate the candidate in Apply and Confirm. Keep comparable version identity with the canonical declaration. Add key-specific Allow checks. Version 3 journals carry the new metadata. Read old journal fixtures.
- Add `CardStore.ReadChatData`, `ChangeChatData` and `UndoChatData`. The latter two share the lock, target conflict checks, validation, atomic commit and receipt path. The browser route calls the same change operation as the agent handler will. Browser identity cannot create a chat inverse. Return revisioned committed values and status without projecting journal metadata.
- Retire data generations in Apply promotion, removal, restore and slot reuse. Keep code Undo and page Undo independent. Guard the legacy SaveData path before mutating a managed key. Test a commit whose reply is lost on either side of rename.

## Out of scope

MCP registration, compiler overloads, starter defaults and browser rendering.

## Acceptance

1. An adopted legacy to-do retains its rows and numbers. Unknown fields, invalid values and over-quota batches leave the journal untouched. Pending and declined declarations grant no access.
2. In a second store instance, the winning revision, idempotency receipt and safe inverse agree. Disjoint edits from two old bases land. Overlapping edits, expired bases and generation mismatch refuse the entire batch.
3. Data Undo preserves unrelated rows and never changes the card or page. A changed target, removed card or restored generation blocks old Undo and writes.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/plugins/card_chat_data.go",
    "apps/backend/internal/plugins/card_chat_data_schema.go",
    "apps/backend/internal/plugins/card_chat_data_test.go",
    "apps/backend/internal/plugins/card_data.go",
    "apps/backend/internal/plugins/card_store.go",
    "apps/backend/internal/plugins/card.go",
    "apps/backend/internal/plugins/card_trial.go",
    "apps/backend/internal/plugins/card_approval.go",
    "apps/backend/internal/plugins/card_handlers.go",
    "apps/backend/internal/plugins/card_handlers_test.go",
    "apps/backend/internal/plugins/card_data_test.go",
    "apps/backend/internal/plugins/card_data_reuse_test.go",
    "apps/backend/internal/plugins/card_journal_save_test.go",
    "apps/backend/internal/plugins/draft_types.go",
    "apps/backend/internal/plugins/draft.go",
    "apps/backend/internal/plugins/draft_candidate.go",
    "apps/backend/internal/plugins/draft_test.go"
  ],
  "scenarios": [
    {
      "id": "shape-and-allow",
      "ac": ["AC-PLUGINS-CARDDATA-001.2", "AC-PLUGINS-CARDDATA-001.3"],
      "owner": "01-store",
      "risk": "high",
      "cadence": "early",
      "setup": "Version 2 legacy to-do with one item, a private key and no chat grant",
      "action": "Check and Apply an opt-in edit. Decline once, then Allow and promote. Send a bad type, unknown key, extra field, unsafe integer, duplicate ID and oversized value, each after a valid edit in the same batch. Try a legacy blind write and a shape edit with the old key.",
      "expected": "Only the compatible declared value is exposed after promotion. Every rejected batch leaves values, revision and hint count unchanged. A fresh key can be approved without losing the old value.",
      "check": "TestChatCardDataSchemaAndGrant, TestChatCardDataHTTP",
      "surfaces": []
    },
    {
      "id": "store-races",
      "ac": ["AC-PLUGINS-CARDDATA-002.2", "AC-PLUGINS-CARDDATA-003.1", "AC-PLUGINS-CARDDATA-003.2"],
      "owner": "01-store",
      "risk": "high",
      "cadence": "early",
      "setup": "One approved to-do with Bread and Eggs, an independent page and a store with injectable save steps",
      "action": "Race two appends, two writes to Bread and writes to different rows. Undo Add Milk and Tick Bread after Eggs is changed. Repeat with Bread changed back, expired base, code change and remove then restore. Retry identical request after restart and inject errors before and after rename.",
      "expected": "One sequential commit order. Both appends are unique, overlaps and expired bases fail, safe Undo preserves Eggs and the page. A stale generation never writes. A replay neither adds nor undoes twice. A pre-rename error changes nothing.",
      "check": "TestChatCardDataConflictsAndReplay, TestChatCardDataUndoAndLifecycle",
      "surfaces": []
    }
  ]
}
```

## Verification

Make the named cases fail first. Start with a batch whose second edit is invalid and assert the unchanged journal and zero hint. Then hold a request across Remove and Restore and assert it cannot update the new instance. Use the existing save fault hooks for the post-rename replay. Compare reloaded values and lifecycle flags, in addition to the response.

```bash
cd apps/backend
go test -trimpath -tags fts5 ./internal/plugins -run '^(TestChatCardData(SchemaAndGrant|HTTP|ConflictsAndReplay|UndoAndLifecycle)|TestCardDataSurvivesEditsRemoveUndoAndReload|TestCardDataIsClearedWhenEmptyEntryIsReused|TestCardDataDoesNotExpandAcrossReload)$' -count=1
```

## Files to edit

- `apps/backend/internal/plugins/card_chat_data.go`, `card_chat_data_schema.go` and `card_chat_data_test.go` in the same directory (new).
- `apps/backend/internal/plugins/card_data.go`, `card_store.go`, `card.go`, `card_trial.go`, `card_approval.go`, `card_handlers.go`, `card_handlers_test.go`, `draft_types.go`, `draft.go`, `draft_candidate.go` and `draft_test.go` in the same directory.

## Inputs

- [Declaration, commit and Undo contracts](../../specs/plugins/system-design/chat-home-card-data.md).
- `apps/backend/internal/plugins/card_data_test.go` has the existing persistence and scope cases. `card_journal_save_test.go` has save-step fault injection. `card_data_reuse_test.go` covers resetting a reused entry.
- `apps/backend/internal/plugins/card.go:551-567` compares current and pending versions. Keep value-based comparison when adding a declaration.

## Dependencies and screens

None to start. This is server proof. Task 03 captures Allow, declined or failed saves, restored values and the shape-edit refusal at 1440 and 390, light and dark.

## Results

Pending.
