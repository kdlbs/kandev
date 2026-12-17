---
created: 2026-12-10
status: in_progress
requirements:
  - REQ-PLATFORM-GIT-REFRESH-CONTINUITY-001
  - REQ-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001
system_design:
  - ../../specs/platform/system-design/git-refresh-continuity.md
  - ../../specs/platform/system-design/bounded-task-status-delivery.md
legacy_specs: []
---

# Fix Plan: Reconcile Missed WebSocket Updates (Commits and Silent Drops)

## Overview

This plan fixes [issue #5811](https://github.com/kdlbs/kandev/issues/5811) for the confirmed case. An agent commit made while its task is not open in the browser never appears in Changes.
Git status already recovers when the user returns, so the fix uses its HEAD to detect that the cached commit history is stale and reread it.

## Root cause

1. The backend sends `session.git.event` `commit_created` only to session subscribers. The issue's log shows `recipient_count=0` while another task was open.
2. `sessionCommits.byEnvironmentId[env]` (here `[]`) and the `SessionRead` for commits stay cached across the task switch. They are purged only when the environment's last session is removed.
3. On return, `useSessionCommits` calls `read.ensure(refetchTrigger, commits === undefined)`. The trigger is unchanged, the cache is defined, and the read is already initialized, so `SessionRead.ensure` makes no request (`apps/web/lib/state/session-read-coordinator.ts`).
4. Session subscription sends a fresh Git status with the new `head_commit` (`appendLiveGitStatusMessage`). The `status_update` handler updates status only and never invalidates commits. The design states that, after success, only WebSocket invalidations update commits.

This explains why Git status refreshed but Changes and its count (`useSessionChangesCount` = files + `commits.length`) did not.
The same gap applies to foreground Git refresh and to a commit notification missed on a healthy socket that is followed by any later status.
On reconnect, a new `SessionReadScope` already rereads the history. The HEAD rule makes that recovery independent of the scope lifecycle.

### Silent loss on a healthy socket

The issue also asks for recovery when an event is missed while the socket stays healthy. `enqueueSemanticLocked` and `enqueueSemanticBarrierLocked` in `apps/backend/internal/gateway/websocket/notification_scheduler.go` drop semantic notifications when the 256-frame client queue is full. They count and log the drop but keep the connection open. The browser cannot detect this, so reconnect recovery never runs and any surface can stay stale. Control-lane overflow already closes the connection; the semantic lane does not.
## Requirements and design

- `AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.5` (new, added by this package) in [Git refresh continuity](../../specs/platform/requirements/git-refresh-continuity.md). Classification: intended behavior missing from requirements; `.4` covers only retry of failed reads.
- Design: [Commit history HEAD reconciliation](../../specs/platform/system-design/git-refresh-continuity.md#commit-history-head-reconciliation).
- `AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.17` (new) in [Bounded task status delivery](../../specs/platform/requirements/bounded-task-status-delivery.md). Classification: intended behavior missing from requirements; `.6` protects only correlated responses.
- Design: the [failure modes](../../specs/platform/system-design/bounded-task-status-delivery.md#failure-modes) of bounded task status delivery. Decision: [ADR-2026-12-10](../../decisions/2026-12-10-close-websocket-on-semantic-notification-loss.md) (proposed).

## Technical approach

Frontend changes in `apps/web/lib/ws/handlers/git-status.ts` and `apps/web/hooks/domains/session/use-session-commits.ts`, with no backend or wire change:

- In `applyGitStatusUpdate` / `applyAcceptedGitStatus`, capture the previous `gitStatus.byEnvironmentRepo[env][repo]?.head_commit` before `setGitStatus`.
- After an accepted complete snapshot, call a small pure helper `shouldReconcileCommits(previousHead, nextHead, repositoryName, cachedCommits)`. It returns true only when the previous HEAD is nonempty, the next HEAD is nonempty and different, the cache is defined, and no cached `commit_sha` equals the next HEAD in that repository scope.
- When true, bump the environment's `sessionCommits.refetchTrigger`. Add `bumpEnvironmentCommitsRefetch(environmentId)` beside `bumpSessionCommitsRefetch` in the session-runtime slice, because the status event routes by `task_environment_id`, not by session mapping. `bumpSessionCommitsRefetch` delegates to it after resolving the environment.
- In `commit_created`, compare the incoming commit's parent with the cached repository head. A parent that neither continues nor amends the head means an intermediate commit was missed, so bump the same trigger. This covers a lost commit when a later live commit is already cached.
- Capture the environment's cached commits array before an authoritative read. If a live commit replaces it before the response arrives, discard the snapshot and let `SessionRead` schedule the existing shared follow-up read, preserving the newer list.

The existing refetch path already keeps old rows visible, accepts an authoritative empty result (`allowEmpty`), dedups concurrent consumers, and retries temporary failures.

For the gateway, both semantic drop branches call the existing `closeSendLocked` while still holding `c.mu`. The browser's existing reconnect then resubscribes, receives snapshots, and runs every surface's reconnect reload. No new protocol action or client handler is needed.

## Scope and exclusions

In scope:
- the Changes commit list and change count on desktop and phone, in single-repo and multi-repo environments;
- detectable recovery from semantic notification loss on an open socket, for all surfaces, through reconnect.

Out of scope, each with existing reconnect or foreground recovery and no confirmed failure in the issue evidence:
- Sidebar membership and badges use `sidebar-task-page-recovery` and `useForegroundRefresh` in `use-task-list-workflow-steps`.
- Top-bar workflow and session status use `useForegroundRefresh` and reconnect reload in `use-task-sessions` and `use-workflows`, plus the session subscription state snapshot.
- Messages and turns use `useVisibilityBackfill` and turn foreground hydration.
- A generic periodic poll for all surfaces conflicts with the design's no-polling rule and needs its own reproduction and requirement. File a follow-up if a clean-state reproduction shows another surface stuck.

Backend publication, commit delivery to absent subscribers, and wire formats are unchanged.

## ASCII UI preview

UI-01: Changes after returning to a task whose agent committed while the user was on another task (desktop panel; phone Changes tab is identical in structure).

```text
BEFORE (cached empty history reused)     AFTER (HEAD change triggers reread)
| Changes                        0 |     | Changes                        1 |
| Your changed files will appear   |     | Commits                          |
| here                             |     |  a1b2c3d  feat: add parser       |
```

No new copy, controls, or layout. The existing list stays visible during the reread. Structure maps to `AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.5`; text is illustrative.

## Work orders

| Order | Work order | Depends on |
| --- | --- | --- |
| 1 | [task-01-reconcile-commits-from-head.md](task-01-reconcile-commits-from-head.md) | none |
| 2 | [task-02-close-on-semantic-drop.md](task-02-close-on-semantic-drop.md) | none (independent) |

## Tests

| Criteria | Regression evidence |
| --- | --- |
| `.5` stale cached empty history | `git-status-commits.test.ts`: cached `[]`, previous HEAD `A`, accepted status HEAD `B`. The refetch trigger increments. This test must fail before the fix. |
| `.5` no extra reads | `git-status-commits.test.ts`: first status, unchanged HEAD, HEAD already cached after `commit_created`, transient or incomplete status, rejected older timestamp, and undefined cache do not bump. |
| `.5` multi-repo scope | `git-status-commits.test.ts`: repo `b` HEAD change bumps the shared environment trigger; repo `a` duplicate status does not; a cached HEAD in repo `a` does not suppress repo `b`'s reread. |
| `.5` live commit gap | `git-status-commits.test.ts`: a live commit whose parent skips the cached repository head bumps the trigger; direct continuation and amend do not. |
| `.5` snapshot overlap | `use-session-commits.test.ts`: a snapshot that resolves after a live commit keeps the live row and schedules one follow-up read. |
| `.5` remount convergence | `use-session-commits.test.ts`: mount and load `[]`, unmount, bump the environment trigger, remount. One `session.git.commits` request returns the commit; `useSessionChangesCount` reports 1. |

| Bounded delivery `.17` | `client_send_queue_test.go`: `TestClient_SemanticDropsAreCounted` asserts the close and must fail first. New `TestClient_SemanticBarrierOverflowClosesConnection`. The replaceable-pressure test asserts the client stays open. |

## Risks

- Under sustained semantic overload, a client reconnects about once per second and the reconnecting indicator can flash. This is intended: a visible reconnect beats silent drift. Reconnect starts with an empty queue.
- Reconnect recovery is only as complete as each surface's reconnect reload. This package relies on the existing reloads and does not audit every surface.

- A live commit whose status arrives before `commit_created` causes one redundant read. It is bounded, deduped by `SessionRead`, and harmless.
- Rebase or amend moves HEAD to an uncached SHA and triggers a reread. This is the correct authoritative result.
