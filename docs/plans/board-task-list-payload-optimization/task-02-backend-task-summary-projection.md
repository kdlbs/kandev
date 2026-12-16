---
id: "02-backend-task-summary-projection"
title: "Add opt-in backend task summary projection and boot delivery coupling"
status: completed
wave: 2
depends_on:
  - "01-http-gzip-middleware"
plan: "plan.md"
requirements:
  - REQ-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001
acceptance_criteria:
  - AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.1
  - AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.3
  - AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.6
system_design:
  - ../../specs/tasks/system-design/bounded-task-list-payloads.md
---

# Task 02: Add opt-in backend task summary projection and boot delivery coupling

## Summary

Implement the strictly typed, size-bounded backend task summary projection
(`models.ListTaskMetadata`, `dto.ProjectTaskListSummary`), expose it uniformly
via `?view=summary` on multi-task HTTP snapshot, list,
`POST /api/v1/workspaces/:id/sidebar/query` (leaving its JSON body untouched),
and `GET /api/v1/app-state` endpoints, gate HTML shell boot summaries on an
explicit `task-summary-v1` capability marker in the served `index.html`, and
enforce canonical-over-summary precedence in `internal/webapp/payload.go`.

## In scope

- Add `models.ListTaskMetadata` in
  `apps/backend/internal/task/models/public_metadata.go` over
  `PublicTaskMetadata` enforcing the exact type, sub-key, and byte-size table in
  the system design (scalars `<= 256`B, `issue_url <= 2048`B, finite integer
  `issue_number`, `workspace.{mode,orphaned}`,
  `workflow_initial_session.{session_id,agent_profile_id}`,
  `workflow_session_route.{operation_id,destination_step_id,entry_identity,destination_session_id,phase}`,
  and server-computed 64-byte SHA-256 `initial_session_runtime_config_digest`).
- Add `Projection string` (`json:"projection,omitempty"`) and
  `DescriptionTruncated bool` (`json:"description_truncated,omitempty"`) to
  `dto.TaskDTO` in `apps/backend/internal/task/dto/dto.go`.
- Add `TaskProjectionSummary = "summary"`, `MaxListDescriptionRunes = 512`,
  `ProjectTaskListSummary`, and `ProjectTaskListSummaries` in
  `apps/backend/internal/task/dto/task_list_projection.go` (UTF-8 rune-safe
  truncation, `ListTaskMetadata`, stripped `repositories[].metadata` and
  `checkout_options`).
- Add uniform `?view=summary` query-parameter parsing (`""` or `"full"` = full
  `TaskDTO`; `"summary"` = `ProjectTaskListSummaries`; invalid explicit value =
  HTTP `400`) to:
  - `GET /api/v1/workflows/:id/snapshot` and `GET /api/v1/workspaces/:id/snapshot`
    (`apps/backend/internal/task/handlers/workflow_handlers.go`)
  - `GET /api/v1/workflows/:id/tasks` and `GET /api/v1/workspaces/:id/tasks`
    (`apps/backend/internal/task/handlers/task_http_handlers.go`)
  - `POST /api/v1/workspaces/:id/sidebar/query`
    (`apps/backend/internal/task/handlers/sidebar_task_http.go` — reads
    `c.Query("view")` on the URL and leaves `models.SidebarTaskViewQuery` and
    `decodeSidebarTaskQuery`'s JSON body schema completely unchanged!)
  - `GET /api/v1/app-state` (`apps/backend/internal/backendapp/helpers.go`)
- Add `webapp.BootPayloadOptions{TaskSummary bool}` and
  `webapp.HTMLSupportsTaskSummary(html []byte) bool` (checking for
  `<meta name="kandev-boot-capabilities" content="...task-summary-v1..." />`) in
  `apps/backend/internal/webapp/payload.go`, `handler.go`, and `dev_handler.go`:
  - `webapp.Handler.ServeHTTP` and `webapp.DevHandler.ServeHTTP` inspect the
    served `index.html` bytes and pass explicit `BootPayloadOptions{TaskSummary}`
    into `bootPayload`, so older `KANDEV_WEB_DIST_DIR` or Vite bundles without
    the marker always receive full boot tasks.
  - Thread `BootPayloadOptions.TaskSummary` through `boot_state.go`
    (`workflowSnapshotState`), `boot_state_routes.go` (`tasksForWorkspace` and
    `mapKanbanTaskState` emitting `projection` and `descriptionTruncated`), and
    `boot_state_task_detail.go` (`taskDetailSidebarTaskPage`, skipping the
    active `task.ID`).
- Update `mergeBootEntity` in `apps/backend/internal/webapp/payload.go` to
  enforce explicit canonical-over-summary precedence (deleting stale
  `projection`, `description_truncated`, and `descriptionTruncated` keys
  whenever canonical data wins).
- Add unit and integration tests covering:
  - Legacy/malformed/oversized metadata values and UTF-8 boundary truncation.
  - Opt-in `?view=summary` vs un-opted full default vs invalid `view=400`,
    including `POST /api/v1/workspaces/:id/sidebar/query?view=summary`
    mixed-version tests (new-client/old-server compatibility with strict
    `DisallowUnknownFields()`, and old-client/new-server full default).
  - `mergeBootEntity` collision orderings (full-then-summary and
    summary-then-full) and `HTMLSupportsTaskSummary`.
  - Serialized `/t/:id` boot round-trip where the active task also appears in
    the sidebar (stays full without stale summary flags) while another sidebar
    task stays bounded, plus a compatibility boot test (legacy HTML without
    capability marker + unnegotiated `/api/v1/app-state` with a long
    description) proving older bundles receive full records.
  - Real HTTP `GET /api/v1/workflows/:id/snapshot` 400-task fixture comparison
    (old full identity vs `?view=summary` identity >= 80% reduction vs
    `?view=summary` + gzip >= 95% reduction).

## Out of scope

- Switching default un-opted HTTP or `/api/v1/app-state` responses to summary.
- Adding `<meta name="kandev-boot-capabilities" content="task-summary-v1" />`
  to `apps/web/index.html` or `?view=summary` to web callers (owned by Task 03,
  so between Task 02 and Task 03 the app continues serving full boot & HTTP
  payloads seamlessly).

## Acceptance

- Requesting `?view=summary` on snapshot, list, `POST /workspaces/:id/sidebar/query`
  (with unchanged JSON body), and `/api/v1/app-state` returns bounded summary
  rows (`projection: "summary"`, 512-rune cap, strictly typed/bounded
  `ListTaskMetadata` with `initial_session_runtime_config_digest`, stripped repo
  metadata); un-opted calls and HTML shells lacking `task-summary-v1` return
  full canonical records; invalid `view` returns HTTP `400`.
- Serialized `/t/:id` boot round-trip with `task-summary-v1` keeps the active
  task canonical without stale summary flags even when also present in
  `sidebarTaskPage`, while unrelated sidebar tasks remain bounded; legacy HTML
  without `task-summary-v1` and unnegotiated `/api/v1/app-state` return full
  untruncated descriptions.
- Real HTTP `GET /api/v1/workflows/:id/snapshot` test on the 400-task synthetic
  fixture (30 KB description + heavy non-list metadata + repo metadata per task)
  proves >= 80% reduction from full identity to `?view=summary` identity and
  >= 95% wire reduction with Task 01 gzip middleware.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/models -run '^Test(Public|List)TaskMetadata' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/dto -run '^TestProjectTaskListSummary' -count=1)
(cd apps/backend && go test -trimpath ./internal/webapp -run '^Test(MergeBootEntity|HTMLSupportsTaskSummary)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/task/handlers -run '^Test(TaskListSummaryProjection|WorkflowSnapshot|ListTasks|SidebarTask)' -count=1)
(cd apps/backend && go test -trimpath ./internal/backendapp -run '^TestBootStateTaskSummary' -count=1)
bash scripts/lint-go-changed apps/backend/internal/task/models/public_metadata.go apps/backend/internal/task/models/public_metadata_test.go apps/backend/internal/task/dto/dto.go apps/backend/internal/task/dto/task_list_projection.go apps/backend/internal/task/dto/task_list_projection_test.go apps/backend/internal/task/handlers/task_http_handlers.go apps/backend/internal/task/handlers/workflow_handlers.go apps/backend/internal/task/handlers/sidebar_task_http.go apps/backend/internal/task/handlers/task_list_projection_test.go apps/backend/internal/webapp/payload.go apps/backend/internal/webapp/handler.go apps/backend/internal/webapp/dev_handler.go apps/backend/internal/webapp/payload_test.go apps/backend/internal/backendapp/helpers.go apps/backend/internal/backendapp/boot_state.go apps/backend/internal/backendapp/boot_state_routes.go apps/backend/internal/backendapp/boot_state_task_detail.go apps/backend/internal/backendapp/boot_state_task_summary_test.go
```

## Files likely touched

- `apps/backend/internal/task/models/public_metadata.go`
- `apps/backend/internal/task/models/public_metadata_test.go`
- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/task/dto/task_list_projection.go`
- `apps/backend/internal/task/dto/task_list_projection_test.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/workflow_handlers.go`
- `apps/backend/internal/task/handlers/sidebar_task_http.go`
- `apps/backend/internal/task/handlers/task_list_projection_test.go`
- `apps/backend/internal/webapp/payload.go`
- `apps/backend/internal/webapp/handler.go`
- `apps/backend/internal/webapp/dev_handler.go`
- `apps/backend/internal/webapp/payload_test.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/boot_state.go`
- `apps/backend/internal/backendapp/boot_state_routes.go`
- `apps/backend/internal/backendapp/boot_state_task_detail.go`
- `apps/backend/internal/backendapp/boot_state_task_summary_test.go`

## Dependencies

- Task 01 (`01-http-gzip-middleware`) for the real-handler combined gzip +
  summary 400-task wire-size test.

## Risks

- Never add `view` to `models.SidebarTaskViewQuery`'s JSON body; older servers
  run `decoder.DisallowUnknownFields()` and would reject new clients with `400`.
  Use URL query param `?view=summary` exclusively.
- `initial_session_runtime_config_digest` must be computed deterministically
  from canonical JSON (Go's `json.Marshal` sorts map keys) so identical configs
  never churn move-preview revisions.

## Parallelism

`sequential`

## Inputs

- [Bounded Task List and Snapshot Payloads Requirements](../../specs/tasks/requirements/bounded-task-list-payloads.md)
- [Bounded Task List and Snapshot Payloads System Design](../../specs/tasks/system-design/bounded-task-list-payloads.md)
- `apps/backend/internal/task/models/public_metadata.go`
- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/task/handlers/workflow_handlers.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/sidebar_task_http.go`
- `apps/backend/internal/webapp/payload.go`
- `apps/backend/internal/webapp/handler.go`
- `apps/backend/internal/webapp/dev_handler.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/boot_state.go`
- `apps/backend/internal/backendapp/boot_state_routes.go`
- `apps/backend/internal/backendapp/boot_state_task_detail.go`

## Results

Completed.

- Added bounded `ListTaskMetadata`, `ProjectTaskListSummary`, and projection fields.
- Wired uniform `?view=summary` across snapshot, list, sidebar, and app-state routes with invalid-view `400`.
- Added capability-gated HTML boot delivery, active-task exception, and canonical-over-summary boot merge precedence.
- Added metadata, projection, boot round-trip, compatibility, and 400-task reduction tests.
