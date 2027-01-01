---
status: active
system: plugins
created: 2026-11-30
owners:
  - kandev
---

# Source-issue provider write-back requirements

## Overview

A tracker plugin can associate a task with its issue. An authorized caller can
then read capabilities, post a comment, change status, or log session work
through the same Host API it uses for native trackers.

The plugin system owns provider registration, link ownership, and the Host SDK
contract. The integration system owns native tracker credentials and APIs. This
extends the existing [managed coordination write-back requirement](managed-coordination.md#req-plugins-managed-coordination-008-linked-issue-writeback).

## Terminology

- A **source-issue link** associates one task with an external issue in the task's workspace.
- A **provider** is a native integration or the installed plugin that serves a source-issue link.
- A **worklog** records a duration and start time for work on an issue. It can include a comment.

## Requirements

### REQ-PLUGINS-SOURCE-ISSUE-001: Provider ownership and task links

An installed tracker plugin can register a provider and link a task to one of
its issues.

- **AC-PLUGINS-SOURCE-ISSUE-001.1:** A plugin shall declare its provider IDs. Kandev shall reject claims on Jira, Linear, or an ID held by another active installation.
- **AC-PLUGINS-SOURCE-ISSUE-001.2:** An approved provider shall be able to link a task in its workspace. Kandev shall retain the provider, owning installation, issue ID, and URL across restarts.
- **AC-PLUGINS-SOURCE-ISSUE-001.3:** Repeating an identical link request shall succeed without creating a second link. A foreign workspace, a different owner, or a conflicting source link shall receive a rejection.
- **AC-PLUGINS-SOURCE-ISSUE-001.4:** When a link's owner is inactive, unavailable, or replaced, operations on the link shall fail without dispatch to any other installation.

### REQ-PLUGINS-SOURCE-ISSUE-002: Provider-neutral comment and transition

An approved caller uses the existing Host SDK methods for an issue linked by a
tracker plugin.

- **AC-PLUGINS-SOURCE-ISSUE-002.1:** The capability read shall report the issue identity, title, URL, current state, supported operations, and available transitions for the task's linked issue.
- **AC-PLUGINS-SOURCE-ISSUE-002.2:** An approved comment or transition shall return the existing write-back receipt. Changed versions, unsupported operations, and unadvertised transitions shall fail before a provider mutation.
- **AC-PLUGINS-SOURCE-ISSUE-002.3:** Provider calls shall use the task's workspace and the owning installation. Each call shall have a 15-second deadline, and a stalled provider shall allow an unrelated write-back to complete.
- **AC-PLUGINS-SOURCE-ISSUE-002.4:** Jira and Linear callers shall continue to resolve their existing links, use workspace credentials, and receive the existing comment, transition, and conflict results.

### REQ-PLUGINS-SOURCE-ISSUE-003: Optional session worklogs

An approved caller can log work from a task session when its provider supports
worklogs.

- **AC-PLUGINS-SOURCE-ISSUE-003.1:** Capabilities shall advertise `worklog` for Jira and plugins that support it. Kandev shall return `UNSUPPORTED` if the provider omits `worklog`, including for Linear.
- **AC-PLUGINS-SOURCE-ISSUE-003.2:** A worklog shall require explicit workspace approval, a session on the task, a positive duration, a start time, and an idempotency key. A comment is optional.
- **AC-PLUGINS-SOURCE-ISSUE-003.3:** Repeating the same worklog shall return the stored result across concurrent calls and restarts. The key shall be scoped to the calling installation, workspace, task, and session. Changed input under that key shall return `CONFLICT`.
- **AC-PLUGINS-SOURCE-ISSUE-003.4:** If a worklog may have reached the tracker and its result is unknown, Kandev shall report `UNCERTAIN` and suppress another send for that key.

## Out of scope

- Issue intake, watch scheduling, new workflow triggers, and automatic time calculation.
- Link reassignment, unlinking, and adoption of links from a prior installation.
- New task UI controls or changes to tracker plugins outside this repository.

## Related documents

- [System design](../system-design/source-issue-writeback.md)
- [Implementation plan](../../../plans/source-issue-writeback/plan.md)
- [GitHub issue #5611](https://github.com/kdlbs/kandev/issues/5611)
