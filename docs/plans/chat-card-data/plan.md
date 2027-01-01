---
created: 2027-01-01
status: draft
requirements:
  - REQ-PLUGINS-CARDDATA-001
  - REQ-PLUGINS-CARDDATA-002
  - REQ-PLUGINS-CARDDATA-003
system_design:
  - ../../specs/plugins/system-design/chat-home-card-data.md
legacy_specs: []
---

# Implementation plan for using saved card data in chat

## Overview

Start from an empty workspace with Kanban and Office off. Build a to-do card, add Bread on the phone and read it from a new chat. Say “Add milk and tick off bread,” then “Undo that.” The card stays open on both devices and Undo leaves other rows alone.

[Requirements](../../specs/plugins/requirements/chat-home-card-data.md) · [Design](../../specs/plugins/system-design/chat-home-card-data.md) · [Workbench gaps](gap-list.md)

## Scope

Private Home cards and their pages. First release covers declared scalar values and stable rows, the original private save path, and one data Undo. Background jobs, shared cards, external calls and layout changes are separate work.

## Technical approach

Task 01 pins the schema and makes the journal and browser route safe. Task 02 exposes two small tools, passes declarations through Check, and selects data Undo explicitly. Task 03 connects the card host and authoring starters, and owns the integrated journey after the first two commits. Ship the three together so new permissions and writes reach the user with their UI.

| Input | Result |
| --- | --- |
| Older saved card and current browser | Private values and current views continue to work. A compatible card can opt in by edit. |
| Current opted-in card and own eligible chat | One-card read, atomic named edits and one conditional data Undo. |
| Pending or removed card, stale generation or another workspace | No new values or access. A pending replacement can leave its current live version readable. |
| Old browser or older server | Guarded managed keys refuse legacy blind writes. The older server rejects a journal that contains new metadata. |

## Work orders

- [ ] [Task 01 · Validate and commit saved changes](task-01-store.md)
- [ ] [Task 02 · Read, change and undo from chat](task-02-tools.md)
- [ ] [Task 03 · Update open cards and prove the journey](task-03-live.md)

## UI mocks

[Open the mock source](mocks.html). The Before panels use the Notes frame from `card-kit/phone-390-light-notes-card.png` and approval controls from `card-kit/desktop-1440-light-allow.png`, relative to the workbench captures. Approval copy is also based on `apps/web/components/plugins/chat-card-panel.tsx:237-285`. Sample text is fictional. Render the mock with `?surface=desktop&theme=light` at 1440×900, or `?surface=phone&theme=light` at 860×844 for two 390 px crops. Use `theme=dark` for the dark variants.

- **UI-01** shows how an Allow line for saved Notes fits with existing task permissions (AC-PLUGINS-CARDDATA-001.2). Keep the permission line above Allow and Not now. Desktop uses the Home card column. Phone shows the pending card below the composer.
- **UI-02** shows two versions of a note on a conflicting save (AC-PLUGINS-CARDDATA-002.2). Keep the draft in its labelled textarea, then the conflict, read-only saved value and actions below it. On phone this is in the existing full-card scroll surface. Use one primary action and 44px touch targets.

Task 03 captures the actual app at 1440×900 and 390×844, light and dark. Its capture list also covers empty values, refusal, live updates and Undo.

## Verification

- Store and lifecycle scenarios cover validation, old data, late delivery and safe Undo. Task 01 proves data and receipt together after restart.
- Tool scenarios cover ad hoc reads in a second chat, authorization, scope and explicit Undo selection. Task 02 verifies the registered MCP surface as well as dispatch.
- Task 03 runs the app on two signed-in browser contexts with isolated storage. It tests a real backend chat stream via the mock agent, lost or out-of-order state, and an independent reload. Use the epic lock for browser runs and full builds. The exact commands and traceability are in the work orders.

## Risks and assumptions

- **Assumption.** New to-do and notes starters ask for Allow on first Apply. Existing cards require an explicit opt-in edit. The proposal keeps card data inside the owner's eligible chats. If the owner wants permission prompts on individual changes, that changes the chat and Undo journey.
- **Assumption.** One reversible agent batch per card is enough. An overlap, a newer agent batch or a card version change can invalidate it. If the owner wants a multi-step history or merging edits within a row, size that separately.
- **Assumption.** Adopting compatible values and using a fresh key for shape changes is enough. There is no automatic conversion from a legacy custom shape. An old binary cannot open a modified journal.
- A missed or late hint must not replay old text or rows over a newer commit. Test this before using the feature in a real-agent trial.

## Verification results

Design only. Implementation and captures of the working feature are pending.
