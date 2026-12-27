---
status: active
system: integrations
created: 2026-12-25
updated: 2026-12-25
owners:
  - cfl
---

# GitLab Review Watch Link Requirements

## Overview

A GitLab review watch creates a task for a merge request. The user and the agent
expect that task to be linked to the merge request that triggered it, as GitHub
review watches already do. This extends the
[GitLab integration](gitlab-integration.md).

## Requirements

### REQ-INTEGRATIONS-GITLAB-WATCH-LINK-001: Link the triggering merge request

**Intent:** Show and report the merge request a review-watch task was created
for without a manual link step.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.1:** When a review watch creates a task whose repository matches the merge request's workspace, configured host and full project path, Kandev shall persist the task's link to that merge request without a user action or an agent push. The task's change requests, desktop badge and phone badge shall show it, and the link shall survive restart.
- **AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.2:** When the task has no repository, several repositories without a selected one, or a repository with a different or unknown host or project, Kandev shall create the task without a link. It shall never choose a repository by merge request number alone.
- **AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.3:** A failed link shall be logged and shall not fail, repeat or delete the created task. A task that no longer owns the watch reservation shall receive no link.
- **AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.4:** The link shall keep existing behavior: one task per watch and merge request, watch cleanup and reset, manual linking and unlinking, and the existing defaults of merge request automation, which stay off until enabled.

## Exclusions

Existing tasks are not backfilled. Issue watches, workflow transitions on merge,
provider setup and GitHub are unchanged.

## System design

- [GitLab integration part 3](../system-design/gitlab-integration-03.md#review-watch-links)

## Implementation

- [Watch link package](../../../plans/acp-recovery-and-watch-links/plan.md)
