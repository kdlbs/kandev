---
id: external-agent-access-02
title: External task submission and launch
status: done
wave: 2
depends_on:
  - external-agent-access-01
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.1
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.3
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.4
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.5
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.3
system_design:
  - ../../specs/integrations/system-design/external-agent-access.md
---

# External task submission and launch

## Scope

Mount the external POST with a narrow request and response. Use the existing
task creation and launch path for Kanban and Office creation. Check the Office
project in the selected workspace. Use only Kanban for explicit launch at
creation. Task edits, arbitrary compute selection, and runner assignment stay
outside the route.

Define the create operation in the OpenAPI file and regenerate the routes
and client in the same change.

## Acceptance

1. The endpoint creates a visible Kanban task or an Office project task.
   A submission token can admit a task that triggers configured automation.
   Explicit launch at creation requires the higher grant.
2. The endpoint requires write access and checks workflow, project, repository,
   and profile references before accepting new work. Launch uses the current
   user scopes and existing executor and session checks.
3. A lost response or concurrent retry returns the existing task with its
   settlement flags before new-task validation. Replay with a changed body
   returns the original task. A replay adds no session start.

## Files and dependencies

- `apps/backend/internal/backendapp/{external_agent_api.go,external_agent_api_create_test.go}`
- `apps/backend/internal/task/handlers/{external_agent_create.go,task_http_handlers.go}`
- `apps/backend/internal/externalagent/apiv1/{openapi.yaml,contract.gen.go}`
- Existing task services, create tests, and orchestrator fixtures for the
  durable create and deferred launch path.

Work order 01 provides the verified principal, routes, and response projection.
Retain the existing creation settlement ordering and the task service's
authorization. Use a raw external-ID envelope before decoding the generated
create type. The current REST handler starts with `ShouldBindJSON` on its full
DTO. Share the create work after binding. A test must distinguish the saved
task from a prepared, queued, or started session.
[Task creation protocol](../../specs/tasks/system-design/task-creation-protocol.md)

## Verification

Use `TestExternalAgentAPICreate*` at the production route boundary. Cover
default create and explicit start, Office project placement, a read-only token,
removed write or prompt access, and cross-workspace references. Submit with a
`create` token to an eligible Office step with a configured runner. Verify
the normal assignment wake and absence of an explicit launch. Verify that
a `create` token for Kanban gets 403 on a new request with `start_agent: true`.

Exercise both settled and unsettled replay with an ID-only body, a changed
title, and stale destination or launch fields. Count admissions and launch
dispatches. Confirm 401 after revocation, 403 after loss of submission access,
and 404 after loss of workspace access. With submission access intact, replay
still returns Found when launch access is unavailable. Check that a caller
disconnect after acceptance preserves the task. The shared lifecycle owns
pause, resume, and shutdown recovery after admission.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp \
  ./internal/task/handlers ./internal/task/service \
  -run '^(TestExternalAgentAPICreate.*|TestHTTPCreateTask_ExternalIDGoldenPath|TestHTTPCreateTaskWithExternalIDDeniesUnauthorizedWorkspace|TestCreateTaskWithExternalIDConcurrentRaceYieldsOneWinner)$' -count=1)
make -C apps/backend check-external-openapi
```

Record entry path, retry, and recovery evidence against AC-003.1 through
AC-003.5. Re-run the equivalent regular HTTP path if a shared create
component moves.

## Results

Implemented external task submission on top of the shared REST create
sequence. The raw envelope resolves `external_id` before strict new-task
decoding, so ID-only and stale replays return the existing task without
creating a session. Submission requires the create grant and current
`task.write`; explicit launch additionally requires `create_and_start` and
current `session.prompt`.

Evidence:

- `go test -trimpath -tags fts5 ./internal/backendapp ./internal/task/handlers ./internal/task/service -run '^(TestExternalAgentAPI.*|TestHTTPCreateTask_ExternalIDGoldenPath|TestHTTPCreateTaskWithExternalIDDeniesUnauthorizedWorkspace|TestCreateTaskWithExternalIDConcurrentRaceYieldsOneWinner)$' -count=1`
- `make -C apps/backend check-external-openapi`

`TestExternalAgentAPICreateReplayAndRevoke` covers default create, ID-only
replay with a changed body, unknown-field rejection, read-only denial,
create-token launch denial, task read, and 401 after revocation.


Review follow-up: Office admission now uses the workspace Office workflow as
well as `project_id`, task options hide explicit launch for Office, profile
selection is limited to an authorized Kanban launch, and launch profiles and
the effective executor are validated before allocation. Project create opts
into the guarded membership check, so missing and foreign projects return the
same 404 without allocating a task. Tests cover explicit launch, denials,
invalid-profile zero allocation, Office project and workflow destinations,
foreign projects, scope loss, settled/unsettled replay, and concurrent replay.
