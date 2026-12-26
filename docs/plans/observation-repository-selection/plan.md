---
created: 2026-12-26
status: done
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-002
  - REQ-INTEGRATIONS-TASK-CHANGE-LINK-MCP-001
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
  - ../../specs/integrations/system-design/task-change-link-mcp.md
legacy_specs: []
---

# Implementation Plan: Observation repository selection

## Overview

Let an agent register a PR when its workspace holds several repository entries
for the same GitHub repository. One work order replaces the uniqueness check
with a consistent choice and relaxes the matching recheck.

## Root cause

`resolveObservationRepository` lists all live workspace repositories that match
the PR host, owner and name, and rejects any count other than one. A workspace
can hold both a provider clone and a local checkout of one GitHub repository.
Every observation for that repository then returns `unavailable` before any
provider read, even when the calling task is attached to exactly one entry.
`verifyObservationTarget` repeats the same count, so both sites need the rule.

`ListRepositories` already collapses rows with the same identity key, but that
key is the local path when one is set. A provider clone and a local checkout
have different paths, so both reach the count. The regression fixture needs
distinct local paths to reproduce this.

## Scope

### In scope

- Choose one entry when several match, preferring a task-attached entry.
- Update the tool description and public documentation.

### Out of scope

- Merging, deduplicating or deleting repository entries.
- Backfilling links for earlier failed registrations.
- Explicit link, unlink and replace, branch watches, GitLab and rendered UI.
- Publication is deferred to the assigned PR step.

## Technical approach

In `apps/backend/internal/backendapp/task_change_link_coordinator.go`:

- `resolveObservationRepository` returns the first match in `task.Repositories`
  order. Without an attached match it returns the oldest match by creation time.
  A repository added later therefore does not change the choice on replay.
- `verifyObservationTarget` checks that the selected ID is still among the live
  matches. It no longer counts them.

`github_task_prs` is unique by task, repository ID and PR number, and branch
discovery stores the attached repository ID. Preferring attachment keeps one row
per PR. No new outcome, schema, service or provider change is needed.

| Live matches | Result |
| --- | --- |
| 0 | `unavailable` |
| 1 | Selected |
| 2 or more, any attached | First attached match |
| 2 or more, none attached | Oldest match |

## Tests

All in `apps/backend/internal/backendapp/task_change_observation_test.go`, for
AC-INTEGRATIONS-CHAT-PR-002.2:

- New `TestTaskChangeCoordinatorObservationSelectsAmongDuplicates` covers one
  attached match and no attached match through the resolver and verifier, with
  replay. It fails before the correction with `unavailable`.
- Remove the superseded `ambiguous repository` case from
  `TestTaskChangeCoordinatorObservationURLFailsClosed`. Its unknown, suppressed,
  unavailable and verifier cases remain and cover
  AC-INTEGRATIONS-TASK-CHANGE-LINK-MCP-001.1.

## E2E tests

No rendered behavior changes. The existing `task-pr-observations.spec.ts` and
its mobile counterpart cover registration through the PR menu in CI.

## Work orders

- [x] [Task 01: Select one matching repository](task-01-select-matching-repository.md)

## Verification results

- The two `SelectsAmongDuplicates` cases failed with `unavailable` before the
  correction and pass after it.
- `go test ./internal/backendapp -run TestTaskChangeCoordinator`: passed.
- `go test ./internal/mcp/handlers ./internal/mcp/server`: passed.
- Public docs, specification catalog, specification lint and `git diff --check`: passed.
- Browser journeys were not run locally because rendered behavior is unchanged.

## Risks

- Attaching a different matching entry after registration changes the choice, so
  a replay can add a second row for the same PR. This needs two entries for one
  GitHub repository and an attachment change, and the extra row can be unlinked.
