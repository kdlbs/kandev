---
id: "01-normalize-session-bus-overrides"
title: "Normalize unset session bus overrides"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.27
system_design:
  - ../../specs/integrations/system-design/github-cli-session-bus.md
---

# Task 01: Normalize unset session bus overrides

## Summary

Keep agentctl's explicit session bus address for every child process. Empty and `autolaunch:` overrides are removed at each environment composition point, so the child inherits the startup address. The startup-equality rediscovery is removed because it discarded concrete overrides.

## In scope

- `WithoutAutolaunchSessionBus` in `apps/backend/internal/common/subproc/session_bus_override.go`.
- Applying it to agent environment composition (`apps/backend/internal/agentctl/server/config/config.go`), shell environments (`apps/backend/internal/agentctl/server/shell/session.go`), process environment merging (`apps/backend/internal/agentctl/server/process/runner.go`), and terminals (`apps/backend/internal/agentctl/server/acp/terminal.go`).
- Restoring the original selector in `apps/backend/internal/common/subproc/gh_environment.go`.
- Tests listed below, and the design and service-guide notes.

## Out of scope

- Late legacy-bus discovery for the shim-run `gh`, which the design documents as a limitation.
- Terminating orphan daemons created before the fix.

## Acceptance

1. An empty or `autolaunch:` `DBUS_SESSION_BUS_ADDRESS` override does not replace an inherited concrete address in agent, shell, process, or terminal environments.
2. A concrete override still takes precedence, including one equal to the startup address.
3. Managed GitHub CLI requests use the explicit address they inherit without startup-equality rediscovery.

## Test cases

- `TestWithoutAutolaunchSessionBusRemovesUnsetSelections` in `subproc/session_bus_override_test.go`.
- `TestAgentEnvOverrideKeepsInheritedSessionBus` in `config/session_bus_override_test.go`.
- `TestShellEnvOverrideKeepsInheritedSessionBus` in `shell/session_bus_override_test.go`.
- `TestMergeEnvKeepsInheritedSessionBus` in `process/session_bus_override_test.go`.
- The existing selection tests in `gh_environment_test.go` continue to cover explicit addresses.

## Results

Red, before implementation:

- `go test -trimpath ./internal/common/subproc -run WithoutAutolaunch`: failed for the `empty` and `autolaunch` cases (`override = ("", true)`, `want ("", false)`).
- `go test -trimpath ./internal/agentctl/server/config -run AgentEnvOverrideKeeps`: failed for `""` and `autolaunch:` (`child session bus = ""` and `"autolaunch:"`, want the inherited address).

Green, after implementation:

- `go test -trimpath ./internal/common/subproc`: pass.
- `go test -trimpath ./internal/agentctl/server/config ./internal/agentctl/server/shell`: pass.
- `go test -trimpath ./internal/agentctl/server/process -run MergeEnvKeepsInheritedSessionBus`: pass.
- `go test -trimpath -race ./internal/common/subproc ./cmd/agentctl ./internal/github -run 'GHEnv|DBus|GHAccount|GitHubCLI|Main|Shim|SessionBus|Autolaunch|WithoutAutolaunch'`: pass.
- `env -u KANDEV_PROVIDER_WORKLOAD_ID go test -trimpath -count=1 ./internal/agentctl/server/process`: pass.
- `bash scripts/lint-go-changed` on the changed Go files: 0 issues.

Environment note: `TestProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses` fails in the agent runtime because the runtime exports `KANDEV_PROVIDER_WORKLOAD_ID` into this environment. It fails identically on the committed `HEAD` sources. It passes with that variable unset.
