---
status: active
system: agents
created: 2026-12-23
owners:
  - kandev
---

# Claude Background Jobs

## Purpose and ownership

Agents owns Claude's background job identity, names and controls. This extends
the shared [background-work requirements](background-work.md), which still
govern lifecycle, counts, output, controls and layout.

## Requirements

### REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001: One identifiable, stoppable job

**Intent:** Show each command Claude runs in the background once, by a useful name, and let users stop it.

- **AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1:** When Claude launches a detached shell in any turn, including one it starts itself, later output and exit reports shall update that one job after the turn ends or while another turn runs. Retained duplicates of one launch shall become one job when the session's jobs are next loaded.
- **AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2:** When Claude supplies a description for a detached shell, job lists, tabs and the running-work summary shall name the job by it. The command shall remain available in details. Without a description, the command shall remain the name.
- **AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3:** When the connected Claude bridge advertises cancellation for a running detached shell, its desktop and phone details shall offer Stop. Stop shall target only that job. The job shall stay running until the bridge reports its exit. A rejected or uncertain Stop shall be shown and shall not be retried automatically.
- **AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.4:** When Claude reports that a background shell failed to launch over ACP v2, Background Work shall show that job as failed and remove it from the running count immediately. A successful launch alone shall leave the job open.

## Exclusions

Exit codes the bridge does not report, controls for subagents or Monitors, and
suppressing Claude's own follow-up turn after a job ends.

## Related contracts

- [System design](../system-design/claude-background-shell-terminal-evidence.md)
