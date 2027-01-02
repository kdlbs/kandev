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

Home cards are host-owned checked views created in Home chat. They require the
experimental `features.workbench` flag, which is off by default, and a
workspace with Kanban off. Current multi-card, page, saved-data, refresh and
recipe behavior lives in [several cards](chat-home-cards.md), [the card kit](chat-home-card-kit.md),
[saved data](chat-home-card-data.md), [card pages](chat-home-card-pages.md)
and [scheduled refresh](chat-home-card-refresh.md). This document records the
original typed-view and activation boundaries.

## Historical host baseline

Evidence at `8c3c89b04dd7`. Paths below start at the repository root.

These bullets describe the host before Home cards were added. Treat them as
background for the original design, not as the current card API.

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

**Recipe.** The current recipe contract is in [Cards that act, take input and remember](chat-home-card-kit.md). It uses host-owned UI blocks and card hooks, permits custom card views without a required frame, and includes task lists, task actions, saved state, chat-send actions, file import/export, Markdown, copy, confirmation and switch controls. Follow that document for the current TypeScript types and user-facing limits.

**Tasks recipe.** The current TasksFrame contract includes task reads, workflow names, create/move actions and user-visible pending, success and error states. It is defined in [the card kit](chat-home-card-kit.md); this original dataV1 proposal is not the current recipe API.

## REQ-PLUGINS-CHAT-003 and REQ-PLUGINS-CHAT-004 · Run and private ownership

**The private stage is a card journal, not a package.** `apps/backend/internal/plugins/card*.go` keeps up to 20 active card records per author and workspace, with no more than six shown on Home. Each record keeps its live module, up to five previous versions, and at most one pending change. It accepts only a draft ID, revision and digest that Check produced for that author, with the current compiler and recipe, so no manifest or backend code can pass. A card is visible only to its owner.

1. Apply and rollback record a Pending change and send a scoped hint. Apply requires a verified solo install: sign-in off on a loopback-only server, or exactly one account. Once a second account is seen, applying stays refused.
2. One browser claims the change, reads the pinned bytes once, starts them through the existing reviewed plugin loader, renders them once and confirms. A claim or unclaimed change expires after two minutes. A restart abandons it.
3. A failed import, start or render, an expiry or a refusal leaves Current unchanged. After a lost reply the browser and List read the committed state. Report pending until confirmed.

**Consent for other data.** The current card abilities are `tasks`,
`tasks.write` and `chat.send`, derived from checked card source. `tasks`
allows reading tasks and workflows; `tasks.write` allows user-clicked task
creation and movement; `chat.send` allows a user-clicked message to the
originating chat. The author must press Allow for a new ability. Approval is
recorded per card ID and ability in the owner's workspace journal; no agent
tool can approve it. See [the card kit](chat-home-card-kit.md) for action and
gesture checks.

**Distribution is not implemented.** The card journal is private to one
author and workspace. Cards are not converted into installed plugins or shared
with workspace members. A new revision can go live only while the installation
has one person. A second person joining does not replace the current version,
but later Apply operations are refused.

4. Browser Undo can restore the newest prior card version or remove a first
install. Repeated Undo steps backward through at most five retained previous
versions. Agent MCP Undo asks for confirmation before removing a first install;
other card Undo operations return a pending browser trial. A later render
failure offers retry and Open chat when the originating chat is available.
Native JavaScript is trusted, unsandboxed and can act as the viewer, including
interfering with same-origin controls. Recovery cannot reverse side effects.
