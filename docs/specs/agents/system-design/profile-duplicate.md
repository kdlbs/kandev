---
status: draft
system: agents
requirements:
  - REQ-AGENTS-PROFILE-DUPLICATE-001
  - REQ-AGENTS-PROFILE-DUPLICATE-002
---

# Profile Duplicate System Design

## Current behavior

`Controller.DuplicateProfile` copies a saved profile by ID and always names it `<source> Copy`.
The profile page calls `saveAll()` on the source first, so duplicating also saves unfinished edits to the original.
The list action creates the copy at once and does not open it.

## API contract

`POST /api/v1/agent-profiles/:id/duplicate` accepts an optional JSON body. An empty body keeps today's result.

| Field | Type | Meaning |
| --- | --- | --- |
| `changes` | `ProfileUpdateRequest` | Partial values applied to the copy only |
| `mcp_config` | Existing MCP config update body | Replaces the copied MCP config |

Omitted fields copy the saved source. Explicit empty values keep their meaning from a normal update, except that an empty `name` returns `400`.
The server rejects `changes.dynamic` and ignores `changes.id` and `changes.force`.
A malformed body or a value rejected by profile validation returns `400` with the message of a normal update.
Existing `404` and `409` responses, the settings interlock, authorization, and the `agent.profile.created` event do not change.

The endpoint is still not idempotent. The client blocks repeated activation and does not retry automatically.

## Server flow

1. Load the source and apply the existing workspace, dynamic, and disabled-agent checks.
2. Apply `changes` to an in-memory copy of the source with the same validation as `UpdateProfile`.
3. Build the clone with `duplicateClone`, which assigns new workspace secret slot IDs.
4. Call `repo.DuplicateAgentProfile` with the unmodified source, the clone, and the MCP config.

Extract step 2 from `UpdateProfile` as one method, `applyProfileChanges`. It covers the concrete-profile fields and performs no writes.
`UpdateProfile` keeps dynamic routing, in-use checks for disabling, and persistence. In-use checks do not apply to a copy.
Validation compares against saved source values, so an unchanged legacy conflict stays allowed, as it is for an update.

The transaction still compares the stored source with the unmodified source and rolls back on a mismatch.
The retry loop reapplies the changes to the reloaded source. The repository, schema, and migrations do not change.

## Client flow

`ProfileDuplicateDialog` uses `SettingsDialog`, `SettingsField`, and the existing model and mode fields.
Both entry points open it. It keeps its own draft, so Cancel does not touch the page draft.

The profile page passes its unsaved patch from the same function that builds a save request, plus the MCP draft when it is dirty.
Dialog values override that patch. If the MCP draft is invalid, the dialog shows its reason and does not submit.
The page no longer calls `saveAll()` before duplication.

After success the client merges the copy with `applyProfileDuplicated`. The list stays open and moves focus to the new row.
The profile page navigates to the copy with the navigation guard bypassed.
The page drafts are discarded because they now belong to the copy.
A draft the copy does not receive, an unsaved workspace MCP server selection, keeps the normal leave warning. If navigation fails, the copy stays in the list and the page keeps its drafts.

The dialog loads model choices through the same capability hook as the profile page. While they load, or when they fail, the saved model stays selected and the user can still create the copy.

## Security

Workspace-owned profiles stay hidden with `404` before any MCP read.
Secret references in `changes` use the same reference checks as an update. Secret values are never returned or logged.

## Verification

Controller tests cover patched fields, validation parity, workspace slot IDs, an unchanged source, a concurrent source edit, and rollback.
Handler tests cover an empty body, a malformed body, and status codes. Browser tests cover both entry points, unsaved changes, failure, and the phone sheet.

## Related contracts

- [Settings forms](../../ui/system-design/settings-forms.md)
- [Profile page](profile-settings-page.md)
