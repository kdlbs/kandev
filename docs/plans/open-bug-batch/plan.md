---
created: 2027-01-01
status: implemented
requirements:
  - REQ-AUTH-ROLES-AND-SCOPES-003
  - REQ-EXECUTORS-OWNERSHIP-004
  - REQ-TASKS-TURN-CHANGES-003
  - REQ-EXECUTORS-REMOTE-DOCKER-001
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-002
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
  - REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001
  - REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002
  - REQ-PLATFORM-AGENTCTL-INSTANCE-STOP-001
  - REQ-UI-SETTINGS-COMPOSITION-003
system_design:
  - ../../specs/auth/system-design/workspace-maintainer.md
  - ../../specs/executors/system-design/per-user-ownership.md
  - ../../specs/tasks/system-design/turn-change-preservation.md
  - ../../specs/executors/system-design/remote-docker-executor.md
  - ../../specs/workspaces/system-design/worktree-first-start-refresh.md
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
  - ../../specs/tasks/system-design/clarification-response-reliability.md
  - ../../specs/platform/system-design/agentctl-instance-stop.md
  - ../../specs/ui/system-design/settings-composition.md
legacy_specs: []
---

# Implementation Plan: Open bug batch

## Overview

Fix nine bugs and one unreliable test in one pull request. Each order has an owning specification.
The causes of orders 01 to 07 were found by reading the code. Each starts with a failing regression test that proves the cause.
Orders 09 and 10 fix one bug that was reproduced on an isolated instance. They come from the archived child task for that bug.
Order 11 restores a browser check that failed in CI.
Order 08 corrects a test helper, so it adds no new test.

## Scope

### In scope

- [#5828](https://github.com/kdlbs/kandev/issues/5828): viewers can change automations and workflow sync.
- [#5181](https://github.com/kdlbs/kandev/issues/5181): a prepared session can start without a launch actor.
- [#5568](https://github.com/kdlbs/kandev/issues/5568): a remote turn loses its changed files after a restart.
- [#3778](https://github.com/kdlbs/kandev/issues/3778): a local-only repository is accepted for an executor that must clone.
- [#4582](https://github.com/kdlbs/kandev/issues/4582): the first agent can start from an old base.
- [#5210](https://github.com/kdlbs/kandev/issues/5210): a stale SSH workspace record blocks a new review session.
- [#5965](https://github.com/kdlbs/kandev/issues/5965): a message from another task discards a started answer.
- [#6601](https://github.com/kdlbs/kandev/issues/6601): a stop test reads a dead process as alive.
- No issue number: answering a question shortly after a backend restart returns HTTP 500.
- No issue number, follows [#6264](https://github.com/kdlbs/kandev/pull/6264): **Turn on** can leave the collection switch off screen.

### Out of scope

- Recovering a session whose agent cannot reload its conversation, and ordinary chat messages sent during a restore.
- New error mapping for MCP and plugin callers of the answer path.
- Hiding controls that a role cannot use. They stay visible and return an error.
- Issues that need a product decision, a reporter reply, or an unknown cause.
- Publication is deferred to the assigned PR step.

## Technical approach

1. Add scope checks inside the automation and workflow sync services. Keep the read authorizer for reads.
2. Carry the existing actor requirement into the deferred start of a prepared session.
3. Restore checkout identities during remote recovery before delivery resumes.
4. Reuse the runner switch clone lookup during task creation, and clarify the launch error.
5. Fast-forward an unused host worktree at the first agent start. Any doubt leaves it unchanged.
6. Verify the remote SSH checkout, then correct its recorded branch with a compare-and-set update.
7. Keep a started answer in the question panel and send it through late-answer delivery.
8. Treat Linux state `X` as ended in the agentctl test helper.
9. Wait up to 20 seconds for the running restart restore before an answer is claimed. Return a typed 503 if the session is still not ready.
10. Explain the two remaining cases in the question banner and the Inbox row, and raise the client deadline to 60 seconds.
11. Scroll to the marked control when its settings group is taller than the scroll area.

Checked against `main` at `5020d752b6`. Orders 05, 06, and 07 still apply after the recent worktree and Inbox changes.

### Answer after a restart

A restart interrupts the turn that asked the question. The silent restore opens an `agent_delivery` recovery block and reloads the conversation in the background.
HTTP is ready first, so an early answer reaches `promptTask`, where `checkSessionRecoveryBlock` rejects it. The resolver reopens the claim and returns a generic 500.
Every captured failure had the same error: `session recovery required: unresolved_durable_work`.

| Case, on `1b8bf77381` with the mock agent | Result |
| --- | --- |
| Answer right after restart | 500 in 20 ms. The same answer 8 s later: 200. |
| Agent takes 8 s to resume, repeated answers | 24 times 500, then 200. One prompt reached the agent. |
| Agent cannot reload its conversation | 500 on all six attempts over 107 s. The question stayed pending. |

The wait must come before the claim. In a throwaway build, waiting after the claim lost an answer when the restore failed.
See the [decision record](../../decisions/2027-01-01-clarification-restore-wait.md). The user approved the 60-second deadline.

No schema, configuration, or dependency changes are needed.

## UI mocks

The local mock source is workspace-only and is not included in this PR. Fresh screenshots of the delivered behavior are attached below.

- `UI-01: Started answer, desktop` covers AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.8 and 002.9.
- `UI-02: Started answer with a waiting question, phone` covers 002.8 and 002.10.
- `UI-03: Inbox answer after a restart, desktop` covers AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6 and 001.8.
- `UI-04: Inbox answer after a restart, phone` covers the same criteria.

In `UI-01` and `UI-02`, the notice is above the question. **Close** comes before the primary action, **Send as new message**. The question area scrolls and the composer stays usable below it.

In `UI-03` and `UI-04`, the error stays on the row's existing error line, above the answer buttons. Retry follows the text, which wraps. Its phone target is at least 44 px.

| Code | Proposed English message |
| --- | --- |
| `session_resuming` | The session is still resuming. Your answer is kept. Try again in a moment. |
| `session_recovery_required` | The agent session needs recovery. Your answer is kept. Open the task to recover it, then try again. |

## Tests

Extend the existing authorization, cold resume, remote recovery, and runner compatibility tests.
Run each new regression against the unfixed code first. Run package tests one at a time because the task service build needs about 7 GB.

## E2E tests

Task 07 adds one desktop and one phone browser test. They send a message from a second task while an answer is unfinished.
Task 10 adds one desktop and one phone browser test. They restart the backend and answer from the Inbox during an 8-second resume, and with an agent that cannot reload.
Task 11 tightens the existing desktop and phone browser tests for **Turn on**.

## Work orders

- [x] [01: Role authority](task-01-role-authority.md)
- [x] [02: Prepared start actor](task-02-prepared-start-actor.md)
- [x] [03: Restart turn changes](task-03-restart-turn-changes.md)
- [x] [04: Clone source check](task-04-clone-source-check.md)
- [x] [05: First-start refresh](task-05-first-start-refresh.md)
- [x] [06: SSH branch identity](task-06-ssh-branch-identity.md)
- [x] [07: Retained question](task-07-retained-question.md)
- [x] [08: Dead process check](task-08-dead-process-check.md)
- [x] [09: Wait for the restart restore](task-09-restore-wait.md)
- [x] [10: Explain answers that cannot be sent yet](task-10-restore-messages.md)
- [x] [11: Collection switch visible](task-11-metrics-switch-visible.md)

## Verification results

All eleven work orders passed their current implementation scenarios. Focused Go, Vitest, desktop Playwright, and phone Playwright results are recorded in each work order. Changed-file formatting and Go lint pass.

## Risks

- Collaborators lose workflow sync changes that they can make today. This follows the owner and maintainer decision.
- The automation scope is `task.write`, which keeps collaborator access. Requiring `workspace.configure` would also remove it from collaborators.
- The first-start refresh moves files in a user worktree. Its conditions must fail toward no change.
- Setup scripts do not run again after the refresh, so installed dependencies can be older than the new base.
- Real agents were not tested for orders 09 and 10. The code path does not depend on the provider, and stored sessions show the same block for Claude and OpenCode.
- Sessions that resume together share two restore slots. A queued session can exceed 20 seconds and then shows the resuming message.
- A reverse proxy with a timeout under 55 seconds can still cut a slow response. Retry stays safe.
- Eleven orders share one pull request, and the UI work can delay the others. Keep one commit per order so that a fix can be reverted alone.
