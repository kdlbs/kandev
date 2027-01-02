---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-CARDKIT-001
  - REQ-PLUGINS-CARDKIT-002
  - REQ-PLUGINS-CARDKIT-003
---

# Cards that act, take input and remember

Requirements: [card kit](../requirements/chat-home-card-kit.md). Builds on [typed views from chat](chat-plugins.md) and [several cards](chat-home-cards.md). Paths are relative to `apps/`.

## One card type

The `status` and `tasks` recipes differ in types, module template and a required frame (`backend/internal/plugins/recipe_registry.go`, `check.go`). Replace them with one environment: one type file, one module template, no required frame. A recipe name now only selects a starter. Drafts recorded as `status` or `tasks` check against the same environment. Compiled modules of live cards are stored and do not change.

## Contract

Both work orders build to this. It is appended to the React and JSX declarations of `status.d.ts`, which become `recipes/env.d.ts`; the rest is `recipes/card.d.ts`. Declarations of `status.d.ts` and `tasks.d.ts` not listed here stay as they are.

```ts
declare function useState<T>(
  initial: T,
): [T, (next: T | ((previous: T) => T)) => void];

// Saved per card. Change the key when you change the shape.
type SaveState = {
  readonly loading: boolean;
  readonly saving: boolean;
  readonly error: string;
};
declare function useSaved<T>(
  key: string,
  initial: T,
): [T, (next: T | ((previous: T) => T)) => void, SaveState];

type TaskAction<I> = {
  run: (input: I) => Promise<boolean>; // false: see error
  readonly pending: boolean;
  readonly error: string; // "" when none, ready to show
  readonly done: boolean;
};
declare function useCreateTask(): TaskAction<{
  title: string;
  prompt?: string;
  workflow?: string;
  step?: string;
}>;
declare function useMoveTask(): TaskAction<{ taskId: string; step: string }>;
declare function useWorkflows(): {
  readonly loading: boolean;
  readonly error: string;
  readonly workflows: readonly {
    readonly name: string;
    readonly steps: readonly string[];
  }[];
};

declare function Form(props: {
  onSubmit: () => void;
  children?: React.ReactNode;
}): React.ReactElement;
declare function Input(props: {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  type?: "text" | "number";
  placeholder?: string;
}): React.ReactElement;
declare function Textarea(props: {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
}): React.ReactElement;
declare function Checkbox(props: {
  label: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
}): React.ReactElement;
declare function Select(props: {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  options: readonly { value: string; label: string }[];
}): React.ReactElement;
declare function Progress(props: {
  label: string;
  value: number; // current amount, clamped to 0..max
  max: number; // positive total; visible fill is value / max
}): React.ReactElement;
declare function EmptyState(props: {
  title: string;
  description?: string;
}): React.ReactElement;
declare function ListItem(props: {
  children?: React.ReactNode;
}): React.ReactElement;
// Badge defaults to secondary. Button defaults to primary outside rows,
// ghost and small in ListItem, and outline and small in TaskRow.
declare function Stack(props: {
  children?: React.ReactNode;
}): React.ReactElement;
```

Changes to existing declarations: `TaskRowData` gains `workflowName`; `TasksFrame` accepts `hasAddForm`; and `TaskRow` accepts trailing `children` and an `error` shown beneath the row.

**Binding.** The module template takes components from `host.ui` (`Form`, `Input`, `Textarea`, `Checkbox`, `Select`, `Progress`, `EmptyState`, `ListItem`, `Badge`, and `Button` plus today's), defines `Row` and `Stack` itself, takes `useState` from `React`, and takes `useSaved`, `useWorkflows`, `useCreateTask` and `useMoveTask` from `host.cardV1`. The host is built per card ID, so `cardV1` knows its card. `useCreateTask` and `useMoveTask` are bound only when the checker saw the name. All new names join `reservedViewNames`.

Recipe forms keep their labelled input and primary Add button on one row. On phone and coarse-pointer layouts, controls and their hit areas are at least 44 CSS pixels high. Use one primary button per card; task-row actions default to small outline buttons, ListItem actions to small ghost buttons, and badges to the secondary style. Put action errors beside the control or row that failed, with `role="alert"` and destructive text styling.

The view still cannot use `/` outside text or host globals. Hooks go at the top of the view, never inside a frame's children; the create result says so.

## Files, Markdown and confirmations

The shared card module template also binds these host-owned blocks:

- `Markdown` renders formatted text with raw HTML and images disabled. Clickable
  links use HTTP or HTTPS.
- `FilePicker` reads a local CSV, JSON, TXT or Markdown file after a user click.
  It passes the filename, text and byte size to the card and never uploads the
  file. The maximum accepted file size is 256 KiB.
- `useDownload` returns a user-clicked download action for text, CSV or JSON
  content, limited to 1 MiB. `CopyButton` copies plain text after a click and
  limits it to 128 KiB.
- `Switch` reports its selected state as soon as it changes. `ConfirmButton`
  opens a confirmation dialog and calls its handler only after the person
  confirms.

Invalid file types, oversized files or downloads, and read, copy or download
failures report errors in the card UI. Card code cannot select an arbitrary
local path or upload imported file contents through `FilePicker`.

## What a card may do

The checker derives the abilities from the names in the emitted JavaScript:
`TasksFrame` or `useWorkflows` gives `tasks`; `useCreateTask` or `useMoveTask`
gives `tasks` and `tasks.write`; `useSendToChat` gives `chat.send`.
`CardVersion.data` holds them space separated in that order. Old values (`""`,
`"tasks"`) keep their meaning.

A version is allowed when every ability is in the union of approvals for that card ID. `Reads` asks whether the version contains the ability. Allow lists one line per ability:

- `tasks`: "Read your tasks and workflows in this workspace."
- `tasks.write`: "Create and move tasks. Moving a task can start its agent if that step is set up to do so."
- `chat.send`: "Send messages to the chat that made this card when you click a button."

The browser task and chat-send functions also check that the card's live version has the needed ability and that the call happens with `navigator.userActivation.isActive` (where the browser has it). They do nothing unless the module's digest is the card's live one. Chat sending targets only the originating chat, has a 2,000-character limit and a ten-second per-card cooldown, and fails when that chat is missing or busy. These checks limit mistakes. They are not a sandbox: the server authorizes the viewer, not the card.

## Task actions

`useWorkflows` and name resolution use the app's `listWorkflows(activeWorkspaceId)` and `listWorkflowSteps(workflowId)` APIs. `TaskRowData.workflowName` is filled in the frame from that workflow list and is empty until the list loads. `TasksFrame` continues to read task rows from `host.dataV1.openTasks()`.

`useCreateTask` uses `createTask` and `useMoveTask` uses `moveTask` (`web/lib/api/domains/kanban-api.ts`), so validation, permissions, events and store updates are the app's. Names are resolved in the active workspace. Create without a workflow uses the active workflow, else the first visible one; without a step, its start step. Move resolves the step inside the task's own workflow. An unknown or ambiguous name returns an error before the call. Move calls the app's move directly, as a board drag does, and displays `Could not move the task. Open it to change its step.` if the server refuses. A step configured to start an agent is still moved into directly; the server handles its entry action. Only one move per task can be in flight. After success the hook refetches the open tasks through `host.dataV1.openTasks()`. There is no second optimistic store. `useWorkflows` lists every visible step, including completing ones that the open task list omits.

## Saved data

The plugin user-state store needs an installed plugin with a capability and does not follow Remove and Undo, so it is not used. A journal entry gains `saved`, a map of key to JSON.

- `POST /api/plugins/chat-card/v1/data {workspaceId, id, key, value}`; `null` deletes the key. Same viewer and administrator checks as other card changes, with its own body limit.
- Keys match `^[A-Za-z0-9._-]{1,64}$`. At most 32 keys and 256 KiB of JSON values per card, else 400.
- Only a card with a live version accepts writes. A write does not change the card revision, so it cannot disturb a pending change or Undo. It sends the existing card hint.
- `state` returns each card's `saved`. Last write wins per key.
- Data belongs to the card, not to a version: edits and Undo of an edit keep it. It goes when the entry is deleted.

In the browser, `useSaved` returns the stored value or `initial`, shows a write at once, coalesces quick edits per key, and keeps the screen value with an `error` when a write fails. A key change selects that key's own value, initial value, pending write and error. The setter does nothing while the first saved snapshot is loading. On page hide and unmount, the queue aborts the older request where possible and sends the newest queued value with `keepalive` without waiting for the old response. An abort cannot retract a request already accepted by the server, so a response already being committed can still race the replacement; closing the page during that narrow server-side window has no client-only ordering guarantee. It writes only while the module digest matches the card's live digest; a trial or removed version can read but cannot write.

## Agent side

`create_home_card_kandev` and a detail read of `list_home_cards_kandev` return `types`: `card.d.ts`. The create result's `recipe` accepts `status`, `tasks`, `board`, `todo`, `notes`, `summary` and `standup`, each an embedded starter that compiles in a test. By default, one create call creates, checks and applies the starter; it can accept a complete source instead. `draftOnly` retains the private draft-only flow, and neither create nor check guidance tells the agent to publish one unless the user later asks. A clean `check_home_card_kandev` applies automatically unless `draftOnly` is true; `apply_home_card_kandev` remains for checked drafts. The server captures the current per-card revision before an automatic check; it is not a tool argument. Apply compares that fixed base under the journal lock. A removed card is not auto-applied, and a concurrent change cannot be restored by a stale check. Applying an auto-applied revision after the user declined returns "The user chose Not now." A new check after the user asks again may queue a new approval request. Create and check return publication state (`live`, `needs_allow`, `waiting_for_window` or `not_on_home`) and a next sentence. List returns a neutral top-level next and puts state plus an optional action next on each card; a detail query scopes state to that card. Declined, failed and expired outcomes have distinct guidance; failures include their stored reason and say when a previous version remains live. Check diagnostics retain their file and location. The agent says "done" only for `live`, tells the user to press Allow for `needs_allow`, and tells the user the card is saved but has not yet been shown by an open Kandev window for `waiting_for_window`.

Known limitation: Retrying an old create request after its Apply receipt has been evicted from the bounded card journal can enqueue that card again.

Tool guidance makes creation one call and edits one complete-source check call. It answers list and lookup questions in chat; only something to keep and use becomes a card. Drafting stays available by setting `draftOnly`.

## Reference: Pi Roam

Pi Roam's plugin documents were read as reference. None of its code or runtime is used.

Followed:

- Page calls go through an action hook that holds pending and error (their `useAction`, our `TaskAction`).
- Typed input stays in the component. Data is kept only by an explicit write, and survives code changes.
- Recipes are small, whole, compiled examples chosen by what the person wants, and the agent grows one of them.

Different on purpose:

- A card has no server part, contract or store of its own: one generic key and value store per card.
- No versions or migrations for stored shapes. A changed shape uses a new key; the old value stays under the old key.
- No permission declarations or grants. Cards are one person's, and Allow lists what the card may do.
- The types come back with the draft instead of from a documentation tool.

## Failure and compatibility

An older build ignores `saved` and drops it on its next journal save. Approval records and journal version are unchanged. Cards remain limited to one person, as today.
