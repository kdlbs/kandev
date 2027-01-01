---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-CHAT-001
  - REQ-PLUGINS-CHAT-002
  - REQ-PLUGINS-CHAT-003
  - REQ-PLUGINS-CHAT-004
---

# Typed views built from chat

Start with one small plugin in Home. The shell keeps the workspace picker, chat, navigation, Settings and Undo. The plugin supplies one body. It neither enables an app nor changes Home. Keep management under Plugins. Tasks and sessions remain core resources even with every app off.

## What exists on main

Evidence at `8c3c89b04dd7`. Paths below start at the repository root.

- `apps/web/lib/plugins/host-api.ts:522-567` binds React, UI, context, fetch, actions, conversation, queries, interaction receipts, theme and navigation. It passes Zustand getState, setState and subscribe straight through. `apps/web/lib/plugins/types.ts:471` types that internal surface against AppState.
- `apps/packages/plugin-sdk/src/index.ts:402-421,647-657,681-694,1513-1540` already covers workspace observation, task status and usage, without advertising that store. `apps/web/lib/plugins/host-queries.ts:20-42,109-121` fetches by ID with refetch and generation checks. A task summary cannot identify which chat is waiting.
- Of 136 properties in `apps/packages/plugin-sdk/src/index.ts:1081-1218`, 129 are unknown. Lines 1233-1237 fall back to HostComponent, itself unknown at line 33. Action and WorkspaceAgentChat already have props. Card and Badge lack them.
- Backends have exact task and session reads and moves in `pluginsdk/proto/kandev/plugin/v1/plugin.proto:149,217-219`. The SDK move shape at `apps/packages/plugin-sdk/src/index.ts:1336-1361` describes data. It grants no browser method. `apps/backend/internal/plugins/host_exact_tasks.go:385-417` checks admission, replay, version and management claim. Preserve that boundary.

## REQ-PLUGINS-CHAT-001 · A small public contract

Add optional `host.dataV1` to both host types. Ship one React adapter using useSyncExternalStore. Keep stable immutable snapshots until a change. The following is proposed SDK notation.

```ts
type Result = "ok" | "denied" | "unavailable"
type Snapshot<T> = { kind: "loading" } | { kind: "ready", value: T }
  | { kind: "error", code: "denied" | "offline" | "unavailable" | "invalidCursor" }
interface Resource<T> {
  getSnapshot(): Snapshot<T>
  subscribe(onChange: () => void): () => void
  refetch(): Promise<void>
}
type Task = { id: string, title: string, workflowId: string, stepId: string, version: string }
type Session = { id: string, taskId: string, agentLabel: string, state: State }
type Status = Pick<Session, "agentLabel" | "state">
type Page<T> = { items: readonly T[], next?: string }

interface DataV1 {
  selectedAgent(): Resource<Status | null>
  tasks(workflowId: string, cursor?: string): Resource<Page<Task>>
  sessions(taskId: string, cursor?: string): Resource<Page<Session>>
  openTask(taskId: string, sessionId?: string): Promise<Result>
  openChat(): Promise<Result>
}
```

- **Selection.** Use only the viewer's explicit active or remembered ordinary chat in this workspace. Validate ownership and membership server-side. Ownership is the creator hash in the chat task's external ID. A chat without it counts only with authentication off. No fallback to another person's most recent session. See `apps/web/hooks/use-quick-chat-launcher.ts:59-69` and `apps/backend/internal/task/service/quick_chat_sessions.go:53-89` where workspace access and per-principal creation ID projection are distinct. Map the eight states at `apps/web/lib/types/http.ts:246-254` one to one, with UNKNOWN for future values. Show WAITING_FOR_INPUT separately from IDLE, FAILED separately from a fetch failure. Never include a transcript, prompt, provider credentials or the author's session ID.
- **Scope.** Follow the [browser facade](../../../decisions/2026-09-06-browser-plugin-conversation-facade.md) and `apps/backend/internal/plugins/conversation_auth.go:10-27`. Under /api/plugins/:id/data/v1, reads are authorized per request, with no server-side subscription or cached grant. The browser's existing core events only tell the host to read again. On each read and open, check active selection, current grants, workspace read and object relationships through domain services. For regular plugins require approved api_read tasks for task pages, sessions for selected status and both for task sessions. Open delegates to core navigation after equivalent checks. Return ok, denied or unavailable. Treat foreign IDs as absent. No caller-supplied user or arbitrary URL.
- **Managed exception.** #6281 allows no capability declarations. Provide only the host's already visible selected status and Open chat to the starter through injected props, using the existing authorized chat surface. Never infer task or session listing permission. Make that baseline explicit in the trusted authoring setting. If it would add authority, require approval before trial. A later board needs independently approved task and workflow reads.
- **Live reads.** Loading, ready(value) and error(denied, offline, unavailable or invalidCursor) are exclusive. Ready(null) means no chat. Subscribe before fetching, mark dirty during fetch and reread once if dirty. Use scoped change hints and reconnect to invalidate, never forward raw events. The host owns one request per identical key. Unsubscribing one observer leaves others live. Last unsubscribe cancels. Clear synchronously on switch, revocation, unload or disconnect, ignore late generations, retry on reconnect or Retry. Scope opaque cursors to filter, viewer and revision, cap at 50, order by position then ID for tasks and newest then ID for sessions. Restart invalidated pages from page one.
- **Commands.** Navigation and refresh suffice for the card. For the board add ordered workflow steps and a human-triggered move(taskId, stepId, position, expectedVersion, requestId) returning applied, conflict, denied or unavailable. Require approved tasks write plus viewer write. Use the core workflow transition service with idempotent receipts, event publication and refetch on conflict. Never invent management claims to call MoveTaskExact. Defer creation, bulk edits and session control.
- **Compatibility.** Follow [SDK publication](../../../decisions/2026-10-09-published-plugin-sdk.md). Current record `apps/packages/plugin-sdk/sdk-release.json:1-10` pairs 0.12.0 with host 0.112.0. Ship additive declarations in the next shared SDK release, feature-detect optional methods, pin declarations by digest and require the higher of SDK and package host floors. Refuse incompatible candidates. Keep manifest v2 independent. Breaking changes get a parallel dataV2. Leave old hooks and runtime store intact. Exclude store from the recipe, warn in author tooling, inventory actual accesses by method without values, migrate examples and known consumers. Omit only on explicit new host opt-in once replacements exist. Keep a legacy adapter and an old-bundle test for supported versions.

## REQ-PLUGINS-CHAT-002 · Authoring and Check

Current AgentToolCatalog lists tools from active plugins (`apps/backend/internal/plugins/agent_tools.go:40-55`). Put authoring in core so the first tool works with none installed. Use backend-issued capability and execution-stream identity as in `apps/backend/internal/mcp/server/canvas_tools.go:25-35,233-243`. Add distinct profile admission at `apps/backend/internal/orchestrator/executor/executor_execute.go:281-323`, including resume. Never grant by Kanban surface alone. Require a private Home session bound to the initiating principal, a trusted native administrator and workspace management access on every call. Offer authoring only when no other active account can read the workspace, and with sign-in off only on a loopback-only server. Every draft call is authorized per request; nothing is cached server-side. Prevent other users reading or driving that chat, including history, events, attachments and tool output. Until proven, withhold tools. Auth-off shares one synthetic admin (`apps/backend/internal/auth/httpmw/middleware.go:277-280`). Permit only verified single-user local runtime with private session binding, otherwise require sign-in. Quarantine synthetic drafts on auth change.

| Proposed MCP name | Arguments beyond requestId on mutations | Response |
| --- | --- | --- |
| create_home_card_kandev | title, recipe, optional complete source, draftOnly | checked/applied starter and publication state, or saved draft |
| check_home_card_kandev | id, baseDraft, title, source, draftOnly | publication state after apply, or checked draft and diagnostics |
| list_home_cards_kandev | optional id or operation | scoped summaries, revisions, audience, Undo, outcome and owner source on detail |
| apply_home_card_kandev | id, draft, digest, baseSelection | operation, pending, confirmed live link or failure for a checked draft |
| undo_home_card_kandev | id, baseSelection | same, including removed |

Store one private TSX file per draft in the server's plugin data directory outside served assets. Keep immutable source keyed by version, outside the archive. Persist request ID and payload hash per principal and operation for replay. Reject changed retries. Before an automatic Check, the server observes the per-card `baseSelection` (0 for a new card), includes it in the request hash and stores it with the check result. Apply compares that fixed base under the journal lock; replay never samples a newer revision, and a removed card is not auto-applied. A new check invalidates the old candidate immediately. Compile outside the lock and commit only against unchanged draft, policy, SDK and compiler. A failed check keeps editable source. If Check returns after a newer edit, discard its output. Never expose a filesystem path as a plugin ID. Conflicts return current revision for List. Chat deletion leaves ownership intact.

**Compiler.** Kandev does not ship the compiler in server archives, the npm package, images or the desktop runtime. The first Check downloads the stable native TypeScript 7.1.2 package `@typescript/typescript-<os>-<arch>` (Go implementation, about 11 MB compressed and 30 MB unpacked on linux-x64), the way remote agentctl helpers and VS Code are fetched on demand. `apps/backend/internal/plugins/tscompiler` pins the version and the published sha512 integrity for linux, darwin and windows on x64 and arm64. It verifies the archive before unpacking, accepts only regular files below `package/` with entry and size limits, installs by atomic rename under the plugin data directory, shares one download between concurrent callers and reuses the install offline. The request carries no user, workspace or project data. Offline, corrupt or unsupported hosts get a `compiler` diagnostic (retryable except for an unsupported platform) and no revision is produced. Remote agentctl relays source and results only. No checkout, PATH lookup, npm or executor filesystem.

**Check.** Parse a single named default function in view.tsx with a pinned TSX parser. Reject imports, directives, globals outside the recipe, extra top-level code, untyped escapes and raw styling. Run strict ES2022 ESM with no DOM library, classic JSX against host React, no ambient types, fixed files, noEmitOnError, no project discovery or external resolution. Structure rules run on the emitted JavaScript after the type check, so no separate TSX parser is needed. Check the function against generated ViewProps. Append host-generated registration using its known name and initialize React before rendering (`apps/web/lib/plugins/host.ts:2-13,245-256`). Never execute output on the server. Use fresh private temporary directories, clean environment, restricted file access, no network, one worker, 64 KiB input, 256 KiB output, 10 s deadline and process memory limits. Kill and clean on cancellation. Return up to 20 sanitized diagnostics, e.g. `{phase:"type",file:"view.tsx",line:2,column:12,code:"TS2322",message:"Invalid tone",retryable:false}`. Recipe rule diagnostics have no line number. Keep wrapper offsets separate. Include stage, operation, duration and outcome in logs, never source or chat.

**Recipe.** Generate a typed subset of the existing exports at `apps/web/lib/plugins/host-api.ts:239-252,330`. Use a separate typed recipe interface to preserve legacy props. Give the agent a compiling example and prop reference for Card, CardHeader, CardTitle, CardContent, Badge and Action. A required StatusFrame owns Skeleton, empty prompt, Alert with Retry, localized text and polite status announcements. Pass only ready values into its child. Check the frame is present, reject literal colours, style, arbitrary classes and unnamed actions. Exercise missing states, long labels, dark/light themes and focus in fixtures. Review real phone and desktop captures. Static checks alone cannot judge layout. Later add step list, task row and move picker recipes.

**Tasks recipe.** A second read-only recipe `tasks` builds a task list or step board from `host.dataV1.openTasks?.()`. The browser reads `tasks?workspace_id=..&view=open&limit=N` for the active workspace. The limit starts at 50, rises by 50 per `loadMore()` call to 200, and has no cursor. The server returns `{items, total, steps}` for open tasks in visible workflows; archived, ephemeral, config and closed tasks are excluded and the list is ordered by latest update. `steps` lists every step of visible workflows that have an open task, so a step with no open task stays as an empty column. A step that completes a task on entry is left out, because no open task can be there. Each item carries the task summary fields plus `state`, `stepName`, `stepOrder` and `activity` (`working`, `background`, `waiting` or empty), and titles are cut to 200 runes. A required TasksFrame owns loading, empty, offline, denied, error, count announcement, load more and open failure states. TaskList, TaskRow, Columns and Column give a vertical list on phones and a horizontally scrolling step board on desktop, where TaskRow hides the step name inside a Column. The recipe only reads tasks; it never changes them.

## REQ-PLUGINS-CHAT-003 and REQ-PLUGINS-CHAT-004 · Run and share

**The private stage is a card journal, not a package.** `apps/backend/internal/plugins/card*.go` keeps, per author and workspace, the live module (Current), the one Undo restores (Previous) and at most one Pending change. It accepts only a draft ID, revision and digest that Check produced for that author, with today's compiler and recipe, so no manifest, backend code or permission can pass. General UI-only admission (#6281) stays closed. A card is read only by its owner. It may read the owner's selected chat status. Anything else needs the owner's consent.

1. Apply and rollback record a Pending change and send a scoped hint. Apply requires a verified solo install: sign-in off on a loopback-only server, or exactly one account. Once a second account is seen, applying stays refused.
2. One browser claims the change, reads the pinned bytes once, starts them through the existing reviewed plugin loader, renders them once and confirms. A claim or unclaimed change expires after two minutes. A restart abandons it.
3. A failed import, start or render, an expiry or a refusal leaves Current unchanged. After a lost reply the browser and List read the committed state. Report pending until confirmed.

**Consent for other data.** A recipe declares the data it reads beyond that baseline; today only `tasks`. The pinned version carries that kind, taken from the server's recipe and never from the request. A pending change for a kind the owner has not allowed reports `needsApproval`, waits up to a day and may be replaced by a newer apply. Only the browser routes `allow` and `decline` answer it; no agent tool does. Approval is recorded per draft ID and kind in the owner's workspace journal, so edits and Undo do not ask again. Claim, Entry, Confirm, Module and every data read check it. An allowed `tasks` card may read the open task list and open one of those tasks; workflow listings and sessions stay refused.

**Sharing (07).** Approval takes the exact digest the author's card pins and builds a normal UI-only package from those bytes: a generated manifest with the draft ID as package ID and a new SemVer, the module as `ui.bundle`, and checksums. That package goes through the #6281 staging, trial, approval and serving path, and audience, member versions and withdrawal live in its installation record. The journal stays the private stage: it never serves anyone but its owner, never installs and holds no published pointer. 07 must also give an approved shared card the same selected-status baseline for each viewer's own chat, because a UI-only manifest cannot declare it.

4. One-click Undo restores Previous or atomically clears a first Current. Agent MCP Undo restores Previous as before, but if undo would clear the first Current it returns the card title and asks the agent to confirm with the person before calling Remove; it must not mutate the card. Distinguish a removable first install from a consumed Undo with a persisted flag. Reject repeated Undo at the new revision. After an edit to shared A, Undo returns the owner to A without changing Published. Keep Home controls outside the plugin and provide a fresh core recovery route that skips imports. A later render failure offers the existing one-click Undo. Native JS is trusted, unsandboxed and can act as the viewer, including interfering with same-origin controls. Recovery cannot reverse side effects.
5. Persist install preference and a sticky second-human flag initialized from enrolled accounts. Serialize account activation with policy recheck, independent of tabs or workspace. Unknown counts fail closed. Default Instant runs for the author. Stricter mode requires human confirmation first. No join migrates code. One explicit admin approval in core binds workspace, digest, source diff, permissions and selection revision to Published. Reject stale approvals. Withdraw clears only Published. Audit actor, audience, digest and result.
6. Owner resolves Current even if empty, authorized peers Published, everyone else nothing. Check on inventory, bundle, deep link, notifications and reconnect. Keep source owner-only, use private no-store responses, unload on access loss and invalidate after changes. Never send peer clients the owner's status. Each renders its own selection.
