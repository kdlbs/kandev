---
id: "03-frontend-summary-hydration"
title: "Reconcile 3-state provenance, hydrate canonical edits/previews, and enable web cutover"
status: completed
wave: 3
depends_on:
  - "02-backend-task-summary-projection"
plan: "plan.md"
requirements:
  - REQ-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001
acceptance_criteria:
  - AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.1
  - AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.2
  - AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.4
  - AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.5
system_design:
  - ../../specs/tasks/system-design/bounded-task-list-payloads.md
---

# Task 03: Reconcile 3-state provenance, hydrate canonical edits/previews, and enable web cutover

## Summary

Wire 3-state task provenance (`full` / `summary` / `partial`) across the shared
`taskOverview` store boundary, WebSocket task handlers, and all board/sidebar/
task-list mappers and edit-target builders; tie editor and preview readiness to
an accepted current-version canonical record with full footer/shortcut/no-close
gating; activate the frontend opt-in (`<meta name="kandev-boot-capabilities"
content="task-summary-v1" />` + `?view=summary` on HTTP and `loadBootPayload`);
and verify separate desktop (`chromium`) and phone (`mobile-chrome`) E2E suites.

## In scope

- **Wire types & shared 3-state provenance reconciliation (`full > summary > partial`):**
  - Add `projection?: "summary" | "full"` and `description_truncated?: boolean`
    to `Task` (`apps/packages/types/src/http.ts`, `apps/web/lib/types/http.ts`)
    and `projection?: "full" | "summary" | "partial"` /
    `descriptionTruncated?: boolean` to `KanbanTask` / `TaskOverview`.
  - Update `toKanbanTask(source, { defaultProjection })` in
    `apps/web/lib/kanban/map-task.ts` so omitted wire `projection` defaults to
    `"partial"` unless a known complete read boundary explicitly passes
    `{ defaultProjection: "full" }` (`fetchTask`, full HTTP list/snapshot/boot
    responses, `createTask`/`updateTask`).
  - Update `apps/web/lib/ws/handlers/tasks.ts` so event-only stubs from partial
    WebSocket lifecycle payloads (`safeProtectedTaskLifecyclePayload`) carry
    `projection: "partial"`, same-version partial patches preserve existing
    provenance (never falsely promoting to `"full"`), and partial events that
    advance `updatedAt` without supplying canonical fields downgrade an existing
    `"full"` or `"summary"` row to `"partial"`.
  - Update `apps/web/lib/state/slices/task-overview-merge.ts`
    (`mergeTaskOverviewPatch`, reused by `kanban-slice.ts` and
    `sidebar-task-page-cache.ts`): reject older `updatedAt` patches; on
    same-`updatedAt` merge, retain canonical fields when `current` is `"full"`
    and `patch` is `"summary"`, **promote** `current: "partial"` to incoming
    `"summary"`, and promote `"partial" | "summary"` to incoming `"full"`
    (explicitly clearing `descriptionTruncated: false`); on newer `updatedAt`,
    replace (including downgrading `"full"` or `"summary"` to `"partial"` on a
    newer partial lifecycle event that omits canonical fields).
- **Complete mapper & edit-target propagation:**
  - Propagate `projection` and `descriptionTruncated` in `map-task.ts`,
    `lib/ssr/mapper.ts`, `hooks/domains/kanban/use-kanban-data.ts` (active board
    card mapper), `components/kanban-card.tsx`, `components/kanban-board.tsx`
    (`KanbanBoardDialogs`), `components/kanban-with-preview.tsx`,
    `components/task-preview-panel.tsx`, `hooks/use-task-actions-menu.ts`,
    `components/task/task-actions-menu-dialogs.tsx`,
    `components/task/task-session-sidebar-edit.tsx`, and
    `components/task/fork-review-task-start.tsx`.
- **Accepted-version edit hydration & complete footer/shortcut/no-close gating (`TaskCreateDialog`):**
  - Add `useEditTaskFullHydration` wired in
    `apps/web/components/task-create-dialog-setup.ts`, scoped by
    `(editingTask.id, workspaceId, workspaceContextGeneration)` with
    `AbortController` and `beginTaskOverviewRead()` / `finishTaskOverviewRead()`,
    triggering whenever `open && mode === "edit" && editingTask?.id &&
    editingTask.projection !== "full"` (covering `summary` with long or short
    descriptions and `partial` WS stubs).
  - After `fetchTask(id)` resolves and `retainTaskOverviews` merges, verify the
    reconciled `store.getState().taskOverview.byId[id]` row is actually
    `projection === "full"` at the latest known version. If a newer v2 summary
    overtook an in-flight v1 `GET`, keep readiness closed and trigger a bounded
    re-read (up to 2 attempts, then retryable error) — never unlocking from a
    discarded v1 `GET`.
  - Wire `editCanonicalReady` into `TaskCreateDialogFooterProps`
    (`apps/web/components/task-create-dialog-footer.tsx`) so **every** rendered
    edit action (`UpdateButton`, `StartTaskSplitButton` `disabled` and
    `altDisabled`, `DefaultSubmitButton` `disabled`), `isNativeSubmitDisabled`,
    and `SHORTCUTS.SUBMIT` / `handleComposerSubmit` stay disabled until ready.
  - Gate every edit submit entry point (`handleUpdateWithoutAgent`,
    `handleSubmit`, `handleCreateWithPlanMode`, `handleComposerSubmit`) **before**
    `setIsCreatingTask(true)` / `try { ... } finally { onOpenChange(false) }`,
    keep the defensive guard inside `performTaskUpdate` before
    `issueRunnerSwitchIfChanged`, set `closeDialog = false` if
    `performTaskUpdate()` returns `null` so blocked pre-hydration submissions
    never close the dialog, and omit `description` from `PATCH /api/v1/tasks/:id`
    when `!isStartedEdit && trimmedDescription === canonicalInitialDescription.trim()`.
  - Render localized loading & retryable error UI across desktop modal and
    phone full-height dialog (`w-full h-full rounded-none`), updating all
    locales in `apps/web/src/locales/*/task.json` and regenerating `pseudo`.
- **Preview hydration, board search, and move-preview revision:**
  - Hydrate `TaskPreviewPanel` on open when `task.projection !== "full"` using
    the same accepted-version check (scoped by `task.id` +
    `workspaceContextGeneration`, aborted on switch/close), keeping
    non-canonical actions usable and gating canonical-dependent actions cleanly.
  - Update `apps/web/lib/kanban/task-projections.ts` and
    `apps/web/hooks/domains/kanban/use-kanban-data.ts` to match client-side
    board quick-search against the deterministic 512-rune preview slice
    regardless of hydration state.
  - Add `"initial_session_runtime_config_digest"` to `TASK_METADATA_KEYS` in
    `apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts`.
- **Frontend capability & `?view=summary` opt-in cutover:**
  - Add `<meta name="kandev-boot-capabilities" content="task-summary-v1" />` to
    `apps/web/index.html`.
  - Pass `?view=summary` on `GET /api/v1/app-state` in
    `apps/web/src/boot-payload.ts` (`loadBootPayload`), and on
    `fetchWorkflowSnapshot`, `listTasksByWorkspace`, and `querySidebarTasks`
    (`POST /api/v1/workspaces/${workspaceId}/sidebar/query?view=summary`,
    keeping the JSON body untouched) in
    `apps/web/lib/api/domains/kanban-api.ts`.
- **Unit & separate desktop/phone E2E suites:**
  - Unit tests covering `task-overview-merge.ts` (same-version sidebar refresh,
    newer live change during deferred `GET`, partial WS stub preceding
    same-version summary, `full` v1 → `partial` v2 → `summary` v2 verifying
    downgrade to `partial`, acceptance of v2 summary fields, and canonical
    edit/preview actions waiting for a full v2 read, short-description summary
    promotion), `map-task.ts`,
    `task-projections.ts`, `use-workflow-move-preview-revision.ts`,
    `boot-payload.test.ts`, `task-create-dialog-edit-hydration.test.tsx`
    (blocked pre-hydration submit across all footer buttons + composer +
    `handleUpdateWithoutAgent` keeping dialog open, deferred v1 `GET` overtaken
    by v2 summary keeping editor blocked until v2 resolves, lossless title-only
    edit omitting untouched `description` on unstarted long-description task,
    short-description summary missing canonical metadata/repo options, Retry),
    and `task-preview-panel-hydration.test.tsx`.
  - Shared E2E helper + separate desktop (`board-summary-edit-hydration.spec.ts`
    on `chromium`) and phone (`mobile-board-summary-edit-hydration.spec.ts` on
    `mobile-chrome`) specs testing cold boot, explicit wire
    `GET /workflows/:id/snapshot?view=summary` gzip response, blocked
    pre-hydration submit, Retry recovery on desktop & phone, and lossless
    title-only edit on an unstarted long-description task.

## Out of scope

- Changing Office's separate inline task-detail editor (already hydrates via
  `fetchTask` and `getTask`).
- Changing server-side workspace search (`GET /api/v1/workspaces/:id/tasks?query=...`).

## Acceptance

- Every edit surface (`KanbanBoardDialogs`, `TaskPreviewPanel`, desktop sidebar,
  mobile task-switcher drawer -> full-height edit dialog, fork-review start)
  hydrates any `projection !== "full"` task, disables all rendered footer
  buttons (`UpdateButton`, `StartTaskSplitButton` primary + alt,
  `DefaultSubmitButton`) and keyboard/composer/submit handlers without closing
  the dialog until an accepted current-version canonical record resolves
  (including when a v2 summary overtakes an in-flight v1 `GET`), omits untouched
  descriptions from `PATCH`, preserves full >2 KB descriptions on title-only
  edits of unstarted tasks, and recovers via Retry on desktop and phone.
- `taskOverview` preserves canonical fields across same-`updatedAt` sidebar and
  snapshot refreshes, rejects stale deferred `GET` responses, preserves
  provenance only on same-version partial WS patches while downgrading existing
  `full`/`summary` rows to `partial` when a partial event advances `updatedAt`
  without canonical fields (so a `full` v1 → `partial` v2 → `summary` v2
  sequence accepts the v2 summary and makes canonical actions wait for a full v2
  read), keeps partial WS stubs unconfirmed (`partial`), and promotes
  short-description summary rows on canonical reads.
- Client-side board quick-search produces identical results before and after
  hydration for suffix-only terms past 512 runes, move-preview revision
  invalidates on runtime-seed digest changes, and both `chromium` and
  `mobile-chrome` E2E specs pass independently.

## ASCII UI preview

Relevant excerpt from [UI-01: Task edit dialog canonical hydration](plan.md#ascii-ui-preview)
(`AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.4`):

```text
Desktop - Loading / Error (TaskCreateDialog mode="edit")
Loading: [ (spinner) Loading full task details... ]        [ Save (disabled) ]
Error:   [ ! Couldn't load full task details. [Retry] ]    [ Save (disabled) ]

Phone - Full-height dialog (w-full h-full rounded-none, 44px touch targets)
  Error state                               After Retry resolves
+----------------------------------+      +----------------------------------+
| ! Couldn't load full task        |      | Full untruncated description     |
|   details.                       |      | text loaded from canonical       |
| [            Retry             ] |      | GET /api/v1/tasks/:id...         |
+----------------------------------+      +----------------------------------+
| [ Cancel ]        [ Save (dis) ] |      | [ Cancel ]              [ Save ] |
+----------------------------------+      +----------------------------------+
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web exec vitest run src/boot-payload.test.ts lib/state/slices/task-overview-merge.test.ts lib/kanban/map-task.test.ts lib/kanban/task-projections.test.ts hooks/domains/kanban/use-workflow-move-preview-revision.test.ts components/task-create-dialog-edit-hydration.test.tsx components/task-preview-panel-hydration.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps && pnpm --filter @kandev/web run lint)
(cd apps && pnpm --filter @kandev/web run e2e:run -- --project=chromium e2e/tests/task/board-summary-edit-hydration.spec.ts)
(cd apps && pnpm --filter @kandev/web run e2e:run -- --project=mobile-chrome e2e/tests/task/mobile-board-summary-edit-hydration.spec.ts)
```

## Files likely touched

- `apps/packages/types/src/http.ts`
- `apps/web/index.html`
- `apps/web/src/boot-payload.ts`
- `apps/web/src/boot-payload.test.ts`
- `apps/web/lib/types/http.ts`
- `apps/web/lib/api/domains/kanban-api.ts`
- `apps/web/lib/state/slices/task-overview-types.ts`
- `apps/web/lib/state/slices/task-overview-merge.ts`
- `apps/web/lib/state/slices/task-overview-merge.test.ts`
- `apps/web/lib/state/slices/kanban/types.ts`
- `apps/web/lib/state/slices/kanban/kanban-slice.ts`
- `apps/web/lib/ws/handlers/tasks.ts`
- `apps/web/lib/kanban/map-task.ts`
- `apps/web/lib/kanban/map-task.test.ts`
- `apps/web/lib/kanban/task-projections.ts`
- `apps/web/lib/kanban/task-projections.test.ts`
- `apps/web/lib/ssr/mapper.ts`
- `apps/web/hooks/domains/kanban/use-kanban-data.ts`
- `apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts`
- `apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.test.ts`
- `apps/web/hooks/use-task-actions-menu.ts`
- `apps/web/components/kanban-card.tsx`
- `apps/web/components/kanban-board.tsx`
- `apps/web/components/kanban-with-preview.tsx`
- `apps/web/components/task-preview-panel.tsx`
- `apps/web/components/task-preview-panel-hydration.test.tsx`
- `apps/web/components/task/task-actions-menu-dialogs.tsx`
- `apps/web/components/task/task-session-sidebar-edit.tsx`
- `apps/web/components/task/fork-review-task-start.tsx`
- `apps/web/components/task-create-dialog-types.ts`
- `apps/web/components/task-create-dialog-setup.ts`
- `apps/web/components/task-create-dialog-submit.tsx`
- `apps/web/components/task-create-dialog-footer.tsx`
- `apps/web/components/task-create-dialog.tsx`
- `apps/web/components/task-create-dialog-edit-hydration.test.tsx`
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/task/board-summary-edit-hydration-helpers.ts`
- `apps/web/e2e/tests/task/board-summary-edit-hydration.spec.ts`
- `apps/web/e2e/tests/task/mobile-board-summary-edit-hydration.spec.ts`

## Dependencies

- Task 02 (`02-backend-task-summary-projection`) supplies `?view=summary` on
  HTTP/app-state routes, `task-summary-v1` HTML capability gating,
  `projection` / `description_truncated`, `initial_session_runtime_config_digest`,
  and `mergeBootEntity` precedence.

## Risks

- `retainTaskOverviews` returning `true` does not prove the fetched canonical
  row won reconciliation; always check `store.getState().taskOverview.byId[id]`
  has `projection === "full"` at the latest version before marking the editor
  ready.
- `useWorkflowSnapshot` skips its first HTTP fetch when boot already hydrated
  the workflow; the E2E scenario must explicitly trigger a wire
  `GET /api/v1/workflows/:id/snapshot?view=summary` in addition to asserting
  cold boot behavior.
- Remember to update all locales in `apps/web/src/locales/*/task.json`, run
  `pnpm --filter @kandev/web run i18n:pseudo`, and avoid Unicode em dashes in
  UI copy.

## Parallelism

`sequential`

## Inputs

- [Bounded Task List and Snapshot Payloads Requirements](../../specs/tasks/requirements/bounded-task-list-payloads.md)
- [Bounded Task List and Snapshot Payloads System Design](../../specs/tasks/system-design/bounded-task-list-payloads.md)
- `apps/web/index.html`
- `apps/web/src/boot-payload.ts`
- `apps/web/lib/state/slices/task-overview.ts`
- `apps/web/lib/state/slices/task-overview-merge.ts`
- `apps/web/lib/sidebar/sidebar-task-page-cache.ts`
- `apps/web/lib/ws/handlers/tasks.ts`
- `apps/web/components/kanban-board.tsx` (`KanbanBoardDialogs`)
- `apps/web/hooks/domains/kanban/use-kanban-data.ts`
- `apps/web/components/task-create-dialog-setup.ts`
- `apps/web/components/task-create-dialog-submit.tsx` (`performTaskUpdate`, `handleUpdateWithoutAgent`)
- `apps/web/components/task-create-dialog-footer.tsx`
- `apps/web/components/task-create-dialog.tsx`
- `apps/web/components/task-preview-panel.tsx`
- `apps/web/e2e/playwright.config.ts`
- `apps/web/e2e/scripts/run-e2e.sh`
- `apps/web/LOCALIZATION.md`

## Results

Completed.

- Added 3-state provenance reconciliation, projection propagation through card/edit targets, and deterministic 512-rune board search.
- Added accepted-version edit and preview hydration with full footer, shortcut, and submit gating.
- Enabled the `task-summary-v1` capability marker and `?view=summary` on app-state, snapshots, task lists, and sidebar queries.
- Added focused Vitest coverage for provenance transitions, hydration hooks, board search, boot opt-in, move-preview digest invalidation, footer gating, edit-dialog hydration, and preview hydration.
- Added the shared desktop/mobile board-summary edit-hydration Playwright helper and specs; they were not executed in this environment.
