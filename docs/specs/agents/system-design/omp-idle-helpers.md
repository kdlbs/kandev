---
status: current
system: agents
created: 2026-12-31
requirements:
  - REQ-AGENTS-MCP-APPLY-001
owners:
  - kandev
---

# OMP idle helper design

## Purpose and mapping

This design defines which Oh My Pi (OMP) processes do not count as provider work in the
[provider replacement protocol](task-mcp-application.md#provider-replacement-protocol).

| Requirement | Design |
| --- | --- |
| REQ-AGENTS-MCP-APPLY-001 | [Recognized helpers](#recognized-helpers), [Work that still counts](#work-that-still-counts), [Limits](#limits) |

## Recognized helpers

OMP keeps three helpers alive between turns. The provider workload probe ignores each one only if its complete
argument shape matches. A process name alone is not evidence, and unreadable arguments are not a match.

| Helper | Shape |
| --- | --- |
| Python runner | Direct child of the provider: an interpreter, `-u`, and `omp-python-runner-<suffix>/runner-<hash>.py` |
| JavaScript eval process | Direct child of the provider: the OMP command and `__omp_worker_js_eval_process` |
| Shared daemon | Any parent, because it leaves the process tree: the OMP command and `__omp_worker_daemon`, with OMP's `omp daemon` process title |

The OMP command has one argument for a native binary and two when a runtime starts its script.
The rule applies only to sessions of the OMP agent, on Linux and macOS.

## Work that still counts

- Descendants of a helper count, as do all other processes in the activity window.
- The Python runner and the JavaScript eval process each lead their own process group. Every other live member
  of that group counts, even after it leaves the process tree. OMP removes the workload marker from the Python environment, so the marker scan
  cannot find such a process.
- The daemon starts a service with the environment of the session that requested it. The marker scan
  attributes the service to that session and not to the session that started the daemon.
- The adapter tracks OMP background jobs independently of processes. A running cell or job blocks replacement.

## Limits

- The interpreters end with the provider. Their variables and any threads left by a finished cell are lost.
- A command that a Python cell places in its own session and detaches from the tree cannot be attributed.
- Windows does not apply this rule and keeps deferring.
- If OMP changes a helper's shape, replacement stays pending.
