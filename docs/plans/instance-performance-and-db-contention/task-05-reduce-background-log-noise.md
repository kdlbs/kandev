---
id: "05-reduce-background-log-noise"
title: "Reduce high-volume background and poll log noise"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-EXPECTED-RUNTIME-LOG-SEVERITY-001
acceptance_criteria:
  - AC-PLATFORM-EXPECTED-RUNTIME-LOG-SEVERITY-001.25
  - AC-PLATFORM-EXPECTED-RUNTIME-LOG-SEVERITY-001.26
system_design:
  - ../../specs/platform/system-design/expected-runtime-log-severity.md
---

# Task 05: Reduce high-volume background and poll log noise

## Summary

Eliminate the highest-volume non-actionable background log churn observed in
production (~376k `agentctl-instance` HTTP poll debug lines, ~24k no-op
comparison-target INFO lines, and ~3.9k routine push-redirect INFO lines per
16h) while keeping all errors, warnings, slow quiet-path requests (at `DEBUG`),
and state-changing reconciliations fully visible in logs and diagnostic
bundles.

## In scope

- `apps/backend/internal/github/service_comparison_target.go` and
  `apps/backend/internal/gitlab/service_comparison_target.go`:
  - Log `models.ComparisonTargetSameRepository` and
    `models.ComparisonTargetNoMatch` outcomes at `Debug`; keep
    `models.ComparisonTargetMatched` and `models.ComparisonTargetAmbiguous` at
    `Info`, and failures at `Warn`.
- `apps/backend/internal/orchestrator/event_handlers_git.go`:
  - Change `"redirecting push-detected PR/MR association to workspace group
    owner"` from `Info` to `Debug`.
- `apps/backend/internal/common/httpmw/logging.go` and
  `apps/backend/internal/agentctl/server/api/server.go`:
  - Define named constant `defaultQuietPathSlowThreshold = 250 * time.Millisecond`
    and add `RequestLoggerWithQuietPaths(log *logger.Logger, serverName string,
    slowThreshold time.Duration, quietPaths ...string) gin.HandlerFunc`
    (leaving `RequestLogger` behavior unchanged for existing callers).
  - On quiet paths, skip `DEBUG` log emission only when `status >= 200 &&
    status < 300` and `latency < slowThreshold`; slow quiet-path `2xx` requests
    (`latency >= slowThreshold`) retain `DEBUG` HTTP logging (not promoted to
    `INFO`), `>= 400` responses (except existing 404/499 behavior) retain
    `WARN`, and all non-quiet endpoints keep existing logging.
  - Wire `agentctl-instance` in `server.go` to use `RequestLoggerWithQuietPaths`
    with `defaultQuietPathSlowThreshold` and the five quiet paths: `/health`,
    `/api/v1/status`, `/api/v1/system/metrics`, `/api/v1/agent/delivery`, and
    `/api/v1/agent/delivery/stream/ack`.
- Observer-backed unit tests in `apps/backend/internal/common/httpmw/`,
  `apps/backend/internal/github/`, `apps/backend/internal/gitlab/`, and
  `apps/backend/internal/orchestrator/`.

## Out of scope

- Any database query, schema, or polling cadence change.
- `agentctl-control` (`internal/agentctl/server/api/control_server.go`) HTTP
  request logging (low volume; retains `RequestLogger`).
- Kandev's main HTTP API server request logging (`server: "kandev"`).
- Suppressing any `WARN` or `ERROR` log entry.

## Acceptance

- `ComparisonTargetSameRepository` and `ComparisonTargetNoMatch` log at `Debug`
  (not `Info`) in GitHub and GitLab comparison-target reconciliation, while
  `ComparisonTargetMatched` and `ComparisonTargetAmbiguous` remain `Info`.
- `"redirecting push-detected PR/MR association to workspace group owner"` logs
  at `Debug`.
- Fast (`< 250 ms`) `2xx` requests to the five quiet `agentctl-instance` poll
  paths emit no HTTP log line, slow (`>= 250 ms`) quiet-path `2xx` requests
  emit their `DEBUG` HTTP log line, `4xx`/`5xx` errors (excluding 404/499) emit
  `WARN`, and non-quiet paths and `agentctl-control` remain unchanged.

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/common/httpmw -count=1 -v)
(cd apps/backend && go test -tags fts5 ./internal/github -run 'ComparisonTarget' -count=1 -v)
(cd apps/backend && go test -tags fts5 ./internal/gitlab -run 'ComparisonTarget' -count=1 -v)
(cd apps/backend && go test -tags fts5 ./internal/agentctl/server/api -run 'Health|Status|Logger' -count=1)
(cd apps/backend && go vet ./internal/common/httpmw/... ./internal/github/... ./internal/gitlab/... ./internal/agentctl/server/api/... ./internal/orchestrator/...)
```

## Files likely touched

- `apps/backend/internal/common/httpmw/logging.go`
- `apps/backend/internal/common/httpmw/logging_test.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/github/service_comparison_target.go`
- `apps/backend/internal/github/service_comparison_target_test.go`
- `apps/backend/internal/gitlab/service_comparison_target.go`
- `apps/backend/internal/gitlab/service_comparison_target_test.go`
- `apps/backend/internal/orchestrator/event_handlers_git.go`

## Dependencies

None.

## Risks

- A caller inspecting `agentctl-instance` debug logs specifically for fast
  `2xx` `/health`, `/api/v1/status`, `/api/v1/system/metrics`,
  `/api/v1/agent/delivery`, or `/api/v1/agent/delivery/stream/ack` polls will
  no longer see them unless latency reaches `250 ms` or status is non-2xx; all
  slow polls and errors remain fully logged.

## Parallelism

`parallel-safe`

## Inputs

- `docs/specs/platform/requirements/expected-runtime-log-severity.md`
- `docs/specs/platform/system-design/expected-runtime-log-severity.md`
- `apps/backend/internal/common/httpmw/logging.go`
- `apps/backend/internal/agentctl/server/api/server.go`
- `apps/backend/internal/github/service_comparison_target.go`
- `apps/backend/internal/gitlab/service_comparison_target.go`
- `apps/backend/internal/orchestrator/event_handlers_git.go`

## Results

Implemented:

- `internal/common/httpmw/logging.go` adds
  `DefaultQuietPathSlowThreshold = 250 * time.Millisecond` and
  `RequestLoggerWithQuietPaths(log, serverName, slowThreshold, quietPaths...)`.
  Fast quiet-path `2xx` requests emit no line; slow quiet-path `2xx` requests
  keep `DEBUG`; `4xx`/`5xx` keep the existing `WARN` classification (404 and
  499 remain `DEBUG`); `RequestLogger` behavior is unchanged.
- `internal/agentctl/server/api/server.go` wires `agentctl-instance` with the
  five quiet paths `/health`, `/api/v1/status`, `/api/v1/system/metrics`,
  `/api/v1/agent/delivery`, and `/api/v1/agent/delivery/stream/ack`.
  `agentctl-control` still uses `RequestLogger`.
- GitHub and GitLab comparison-target reconciliation log `same_repository` and
  `no_match` at `DEBUG`; `matched` and `ambiguous` stay at `INFO`; failures stay
  at `WARN`.
- The routine push-detected workspace-group owner redirect logs at `DEBUG`.

Tests added: `internal/common/httpmw/logging_test.go` (fast/slow quiet `2xx`,
quiet `4xx`/`5xx`/404/499, non-quiet paths, plain `RequestLogger`),
`internal/github/service_comparison_target_log_test.go`,
`internal/gitlab/service_comparison_target_log_test.go`, and
`internal/orchestrator/event_handlers_git_push_redirect_log_test.go`
(observer-backed level assertions).

Verification (from `apps/backend`):

- `go test -trimpath -tags fts5 ./internal/common/httpmw -count=1 -v` — pass.
- `go test -trimpath -tags fts5 ./internal/github -run 'ComparisonTarget' -count=1` — pass.
- `go test -trimpath -tags fts5 ./internal/gitlab -run 'ComparisonTarget' -count=1` — pass.
- `go test -trimpath -tags fts5 ./internal/orchestrator -run 'TestPushTaskRedirectLogsAtDebug' -count=1` — pass.
- `go vet ./internal/common/httpmw/... ./internal/github/... ./internal/gitlab/... ./internal/agentctl/server/api/... ./internal/orchestrator/...` — pass.

