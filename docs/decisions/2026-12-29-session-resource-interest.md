# ADR-2026-12-29-session-resource-interest: Scope resource collection to visible work

**Status:** accepted
**Date:** 2026-12-29
**Area:** platform, frontend, protocol

## Context

[ADR 0017](0017-resource-metrics-sampling.md) treats local agentctl machine readings as duplicate host observations. A compiler's process tree is distinct from machine utilization. The existing execution setting can poll every remote execution. Activating that setting for one task would change other users' collection and could survive a browser crash.

## Decision

Amend ADR 0017 for attributed work. A visible focused session with When active or Always requests only its own process usage, including local and worktree executions. When active includes quiet probes to detect new work. Off releases passive interest. A visible native Task Manager temporarily replaces that viewer's session request with the visible Tasks page, one Processes session or one Performance source. This diagnostic demand works for local and remote work without writing settings or launching executors. Hidden and disconnected viewers hold no such leases. Stop on last release.

Keep [selected task status metrics](2026-12-18-selected-task-system-metrics.md) and its instance-wide collect_execution switch separate. Instance-wide machine readings serve the status bar, task environment panel, plugins and other existing consumers. Preserve its default off, placeholders, cloud marker and authorized machine facts. Session resources alone controls passive focused sampling, local and remote. Task Manager uses temporary interest independent of both settings. Pressure evidence can accompany a focused read without enabling instance-wide polling.

## Consequences

Administrators who leave the global switch off will still see scoped sampling while authorized users inspect work or focus a session with passive display enabled. A strict instance-wide prohibition would need a separate administrative policy outside this package. There is a small cost to detecting bursts in quiet sessions. Limit that cost with shared process inventories, bounded demand and slower idle reads. No process samples are collected for unfocused sessions outside explicit inspection. History starts cold after inactivity. Changing the status preference alone does not disable explicit diagnostics.

## Alternatives Considered

Persisting a temporary settings change creates global side effects. Sharing the broad execution loop would scan unrelated machines. Using only the host plugin misses remote process ownership. Continuous background histories spend resources where nobody is looking.
