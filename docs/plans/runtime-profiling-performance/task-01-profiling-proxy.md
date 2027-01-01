---
id: "01-profiling-proxy"
specification_version: 1
title: "Authenticated agentctl profiling"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-001
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-001.1
  - AC-PLATFORM-RUNTIME-PROFILING-001.2
  - AC-PLATFORM-RUNTIME-PROFILING-001.3
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 01: Authenticated agentctl profiling

## Summary

Download process-wide helper profiles through an administrator-only backend bridge without exposing credentials or tying session control to download speed.

## In scope

Implement the closed heap/allocs/memory route, explicit backend profiling gate, profile-only nonblocking client acquisition, bounded private staging and one-request admission. Add the supported procedure to operations.md, including the independent helper gate and planned-restart requirement.

## Out of scope

CPU/trace routes, forced GC, raw core dumps, automatic helper restart, configuration changes and generic reverse proxying. Queue changes belong to order 12.

## Acceptance

- A real isolated backend/helper capture produces parseable heap/allocs and memory JSON using existing credentials.
- Authorization, both independent profiling gates, clean error mapping, bounded staging and cleanup are proven.
- A stalled downstream reader holds no lifecycle lock; stop/replacement and other client calls complete while that reader is paused.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/debug/agentctl_profile.go",
    "apps/backend/internal/debug/agentctl_profile_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/agentctl_profile_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_debug.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_debug_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/agentctl/client_profile.go",
    "apps/backend/internal/agent/runtime/agentctl/client_profile_test.go",
    "docs/public/operations.md",
    "apps/backend/internal/auth/authn/identity.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_agentctl_profile.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_profile_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_profile_external_test.go"
  ],
  "scenarios": [
    {
      "id": "01-profiling-proxy-access",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-001.1",
        "AC-PLATFORM-RUNTIME-PROFILING-001.2",
        "AC-PLATFORM-RUNTIME-PROFILING-001.3"
      ],
      "owner": "01-profiling-proxy",
      "setup": "Debug on/off, admin/non-admin, scoped/legacy instance auth, unknown target and query.",
      "action": "Request each allowlisted profile through the actual backend router; try an upstream redirect and helper 404/auth failure.",
      "expected": "Correct backend statuses; helper 404 maps to 503; no unauthorized upstream call or credential exposure.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/debug ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle ./internal/backendapp -run 'Test.*(AgentctlProfile|AgentCtlProfile|ProfileProxy|ExportACPDebug)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "01-profiling-proxy-lifetime",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-001.1",
        "AC-PLATFORM-RUNTIME-PROFILING-001.2",
        "AC-PLATFORM-RUNTIME-PROFILING-001.3"
      ],
      "owner": "01-profiling-proxy",
      "setup": "Isolated helper and deterministic upstream/downstream blocking readers; capture slot already occupied in a second case.",
      "action": "Pause downstream after completed staging, request stop/replacement and another client call, then unblock the reader; separately stall upstream and cancel.",
      "expected": "Session calls finish before downstream release; upstream timeout releases lease; 429 bounds concurrency; all temporary files removed.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/debug ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle ./internal/backendapp -run 'Test.*(AgentctlProfile|AgentCtlProfile|ProfileProxy|ExportACPDebug)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "01-profiling-proxy-real-capture",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-001.1",
        "AC-PLATFORM-RUNTIME-PROFILING-001.2",
        "AC-PLATFORM-RUNTIME-PROFILING-001.3"
      ],
      "owner": "01-profiling-proxy",
      "setup": "Owned isolated debug backend and real local agentctl, no user sessions.",
      "action": "Download heap, allocs and memory; validate profile files with go tool pprof -top; disable helper profiling in a separate fixture.",
      "expected": "Valid profiles with process scope; disabled helper gives 503 without restart.",
      "check": "Real isolated HTTP capture test TestAgentctlProfileWithExternalHelper (lifecycle/manager_profile_external_test.go, profile_integration tag, KANDEV_TEST_AGENTCTL_BINARY set) and go tool pprof -top on each saved profile.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

From the repository root after implementing the named new fixtures:

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/debug ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle ./internal/backendapp -run 'Test.*(AgentctlProfile|AgentCtlProfile|ProfileProxy|ExportACPDebug)' -count=1)
```

The lifetime test uses synchronization barriers, not speed assertions: after upstream
capture and before unblocking the downstream reader, stop/replacement and another
client operation must signal completion. Separately test a two-second upstream
stall, contention at nonblocking lease acquisition, size overflow, temp-write
failure and one-request admission. No entire-profile RAM buffer is permitted.
For the isolated real-helper fixture, save owned profiles in private scratch and
run `go tool pprof -top` on heap and allocs; missing toolchain support is blocked,
not a successful parse. Test helper 404 -> 503 and backend dev-only/pprof-off -> 404.
Update operations.md and validate its links:

```bash
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/debug/agentctl_profile.go`
- `apps/backend/internal/debug/agentctl_profile_test.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/backendapp/agentctl_profile_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_debug.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_agentctl_profile.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_profile_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_profile_external_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_debug_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/agentctl/client_profile.go`
- `apps/backend/internal/agent/runtime/agentctl/client_profile_test.go`
- `docs/public/operations.md`

## Dependencies

None. This diagnostic bridge is independent of performance-tool development,
foreground margin approval and the Linux optimization benchmark.

## Risks

Holding the lifecycle read lock while a downstream client stalls; credentials escaping via redirect, error or logging.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/runtime-profiling-performance.md),
[design](../../specs/platform/system-design/runtime-profiling-performance.md), and
all source/test/context paths in Scenarios. Proposed new files are intentional.
Update inputs for any additional changed wiring or fixture before verification.

## Resume

```json
{
  "progress": "Implemented allowlisted authenticated client requests, nonblocking lifecycle acquisition, bounded private staging, administrator route, independent profiling gate and public operations guidance.",
  "files": "Agentctl client_profile files; lifecycle manager_agentctl_profile.go and manager_profile_test.go; debug agentctl_profile files; backendapp helpers/main/test; docs/public/operations.md; this order.",
  "evidence": "Focused client, lifecycle, debug and backendapp tests passed, including injected staging-write failure. A separate isolated backend started a mock session and captured heap, allocs and memory from its agentctl over the authenticated proxy; standalone google/pprof parsed both binary profiles. Public docs validators passed.",
  "remaining": "This Go toolchain has no go tool pprof, so standalone google/pprof was used; the prescribed go tool pprof check remains unavailable. Final scenario receipt and implementation handoff remain.",
  "next": "Run the prescribed go tool pprof check when a suitable toolchain is available, then record a fresh scenario receipt."
}
```

## Results

The focused proxy tests and documentation validators passed. An isolated backend
process captured heap, allocation and memory profiles from its agentctl, and
standalone pprof parsed both binary profiles. The prescribed go tool pprof check
remains unavailable on this host. This did not capture the user's live instance.
