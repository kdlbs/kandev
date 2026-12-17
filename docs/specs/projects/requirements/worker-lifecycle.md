---
status: draft
system: projects
created: 2026-12-15
owners:
  - kandev
---

# Project coordinator and worker lifecycle

## Overview

A developer should be able to leave CI running in one project worker, resolve
another worker's question, and review its revised work from one persistent chat.

## Requirements

### REQ-PROJECTS-WORKERS-001: Delegate and review project work

**Intent:** Keep the coordinator available and preserve the work it accepts.

#### Acceptance criteria

- **AC-PROJECTS-WORKERS-001.1:** With Projects enabled, create a project, delegate to two direct workers, reopen the chat and recover their separate histories and shared notes on desktop and phone. Disabled Projects expose no entry point or executable tools. Preserve ordinary Kanban, Office and workspace Coordinator behavior.
- **AC-PROJECTS-WORKERS-001.2:** With automatic processing enabled and no question barrier, process two distinct reports once each in order and answer a worker question before a sibling CI job finishes, without Send Now. Preserve pending reports across restart, pause and live user clarification. Worker inactivity alone cannot start a turn.
- **AC-PROJECTS-WORKERS-001.3:** Show advisory or enforced delegation on both layouts. Enforced coordinators can message workers and save notes but cannot run an attached shell. Refuse unverified starts and resumes before submitting input, without downgrade. Workers using the same profile retain their normal tools.
- **AC-PROJECTS-WORKERS-001.4:** Keep automatic archive off by default. Allow revision on the same worker ID and explicit acceptance by its coordinator or an authorized operator only for the latest successful report. A queued revision invalidates acceptance. Never infer acceptance from silence, cancellation, failure, a blocked question or loss of the parent.
- **AC-PROJECTS-WORKERS-001.5:** After acceptance, preserve the report and artifact references, expose one handoff in project history and archive an opted-in worker once even across restart. Keep archived history readable. If preservation or cleanup is uncertain, retain the worker and show the reason and retry action. Never remove shared resources or change sibling state.

## Lifecycle details

For .2, queue ordinary reports and worker questions even for idle coordinators.
Manual mode waits for operator processing. Restart never launches the agent.
Resume drains eligible messages without replaying consumed reports.
For .3, changing mode requires an idle coordinator and a fresh provider session.
Enforced review uses only project notes and worker evidence.
For .4, show the immutable automatic archive choice during worker creation
and in detail. Accepted ordinary workers allow further work or manual archive.
For .5, preserve blocked input drafts until cleanup is cancelled. Unpublished
or local-only work stays available. A project archive suspends pending actions.
Deletion cannot create acceptance. Desktop and phone must expose the same
decisions, reasons and recovery paths in settings and worker detail.

## Out of scope

Kanban workflow transitions, automatic deletion, general workspace autonomy and nested project workers.

## References

- [Worker lifecycle design](../system-design/worker-lifecycle.md)
- [Delivery plan](../../../plans/project-worker-lifecycle/plan.md)
- [Coordinator availability](https://github.com/kdlbs/kandev/issues/5938)
- [Worker acceptance](https://github.com/kdlbs/kandev/issues/5940)
