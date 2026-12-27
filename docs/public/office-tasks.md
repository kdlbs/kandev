---
title: "Manage Office tasks"
description: "Connect projects to repositories, assign Office tasks, coordinate subtasks and blockers, and complete reviews and approvals."
status: experimental
---

# Manage Office tasks

Use this guide to take work from a project brief through assignment, review, approval, and completion in an Office workspace.

You need an [Office workspace](office-getting-started.md) and configured [agents](office-agents.md). Begin with a task small enough that you can inspect its output and verify its acceptance criteria.

In the Office task list, **Live** means an agent is currently working on that task. **In review** shows its workflow status while no agent is running on it.

## Create a project and connect repositories

Open **Projects** or the sidebar's project add action, create a project, and open its detail page. Find the project's work under **Tasks**. Set its repository sources and executor settings below that list before creating code tasks.

A project can list local repository paths and supported Git URLs. Root tasks created with that project and no explicit repository selection attach the project's sources before their first launch. An explicit repository selection takes precedence, and a child inherits its parent's repository context. Invalid or unreadable project sources can prevent task creation.

Bare remote URLs resolve from the selected workspace. Public GitHub and GitLab URLs use the built-in provider rules. A self-managed GitLab URL resolves when the workspace has a GitLab connection whose host matches the URL origin exactly, including its scheme, host, and port. An installed repository plugin can resolve its own URL when the plugin is active, declares the repository inspection capability, and has a connection configured for that workspace. Kandev does not hold hostname lists for other providers, so install the plugin for the provider you use.

An unknown URL, a URL that no connection or plugin recognizes, and a URL that two providers both recognize are rejected before any repository or task is created. Saved repository IDs and explicit provider selections keep their existing resolution rules and never fall back to another provider.

Changing the project's sources later does not change existing task attachments. Check the task's actual repository context if it was created before a project edit. See [Executors](executors.md) for environment setup and [Git operations](git-operations.md) for worktrees and repository behavior.

## Create and assign a task

1. Select **New Task**.
2. Enter a title and a description with the expected result and acceptance checks.
3. Choose a **Project**. The Office task dialog requires a project and a non-empty title before enabling Create.
4. Choose an **Assignee**, status, and priority. Choose an Office team member as the assignee; its runtime execution profile is configured separately.
5. Add files with the paperclip, by pasting an image, or by dropping files on the description box. The composer shows a thumbnail for images and a file chip for other files.
6. Inspect an attachment before you create the task. Select an image chip to open the larger viewer. Select a file chip to see its name and size.
7. Create the task and open its detail page to inspect the saved properties and activity. The agent receives the attachments when Office starts the task.

![Office New Task dialog with attachment chips, a Customer portal project selected, and the Create Task action](../screenshots/office-new-task.png)

Attachment limits:

- Up to 10 files.
- At most 100 MiB per file and 100 MiB in total.

Previews: supported image types use the same preview behavior as the Kanban task composer. Other files show their metadata and are delivered as files, not rendered in the browser.

Upload states:

- Each file shows its upload state. If an upload fails, retry it or remove it.
- Create stays disabled while a file is uploading, failed, or expired.
- Removing the problem file enables Create again. Ready files stay attached.

Closing the dialog keeps a draft with its ready attachments. Discard removes the draft and its staged files.

For example, “Add account recovery” should explain expired-link behavior, successful reset behavior, and the tests you expect. “Improve the portal” leaves the result and stopping point unclear.

Assignments and workflow events can wake an agent. Do not assign runnable work while assuming the agent will wait for another manual launch. Use Backlog for planned work and the workspace pause when you need to prevent all Office launches while configuring a team.

An assignment wake requires a workflow step that permits automatic agent start and no known pending blocker. Changing the assignee does not override those conditions. When a prerequisite completes, Office can wake an eligible dependent even if that dependent has never had an agent session.

## Find and follow work

Open **Tasks** and choose **Board** or **List** with the toolbar icons. Use **Filter** to narrow results by project, status, or priority. Kandev saves your filters for each workspace and applies them to both views as you load more tasks.

Use **Display** to set grouping, sorting, and nesting. The browser remembers these choices and your view for each workspace. **Show system tasks** includes internal work such as channel tasks. On a phone, tap **View settings** to find these controls.

In **List**, each shaded group heading shows a count of loaded tasks. Select the heading to hide or show its tasks. Subtasks nest under a parent in the same group. Wide grouped lists align priority, project, and label chips in columns. When the task preview is open or you are on a phone, use the row's **Properties** icon to edit priority or project. Use the plus button in a group heading to carry its priority or project into the creation dialog.

![Office task board grouping customer portal tasks into Todo, In Progress, and In Review status columns](../screenshots/office-task-board.png)

The Office board groups tasks by status, with columns such as Todo, In Progress, In Review, and Blocked. Those status columns are distinct from the default workflow's Work, Review, and Approval steps. A task's status, workflow position, and live execution indicator describe different things; a quiet agent does not prove delivery is complete. Open the task to inspect its conversation, documents, and current gate.

On a phone, use the board's status picker to choose a column. Open a card's action menu to move it to another status.

## Use the task detail and conversation

The task detail starts with the title and description. Use **Properties** for status, assignee, project, priority, labels, parent, and blocker relationships. Documents, subtasks, and activity follow the brief.

On a wide screen, select an Office task from the list or board to open a preview beside your results. Choose **Open full page** to go to the task. On a phone, the task opens on its own page. Tap **Properties** to see and edit its fields.

To remove a label, select its remove control in the **Labels** row. Names such
as `area/backend` work the same as simple names. Removal persists when you
reload the task and affects only this task's association; the workspace catalog
entry and labels on other tasks remain available.

<details>
<summary>Task-label removal API reference</summary>

Use `DELETE /api/v1/office/workspaces/:wsId/tasks/:taskId/labels?name=<encoded-name>`
with one query-encoded name. For example, `area/backend` becomes
`name=area%2Fbackend`; a literal `area%2Fbackend` becomes
`name=area%252Fbackend`. Encode a literal plus as `%2B` and a space as `+` or
`%20`. The name is decoded once and matched exactly, including stored spaces.

Success returns HTTP 200 with `{"ok":true}`, including when the valid name is
already absent from the task. Missing, empty, repeated, or malformed name
parameters return HTTP 400 without removing labels. Existing authorization
rules require access to the workspace and task, which must belong together.

The existing `DELETE .../labels/:labelName` route remains compatible with
single-segment names. Use the query endpoint for slash-containing names.
Removing a task association does not delete the workspace label.

</details>

![Office task detail with its brief, properties, documents, and activity area](../screenshots/office-task-detail.png)

Comments are durable task discussion and can wake the relevant agent. In Work they target the primary agent; in Review or Approval the default workflow targets participants who have not yet decided. State what you want the recipient to do, such as “Address the two accessibility findings and request another review.”

In **Simple** view, your latest comment with an active run shows the state of that run. **Waiting for agent activity** means Office has claimed the run and is waiting for recorded activity. Once activity is recorded, the row shows when it last occurred. Expand it to see recent run events or open **View run**. Use **Advanced** mode to inspect tool output and requests for input.

To give feedback on an exact passage in an agent comment, select the passage, enter a remark, and choose **Add**. The quote and remark stay in the composer until you send the task comment. On a phone, use **Add** in the selection drawer. Mentions in your remark can route the comment to agents. Mentions copied from the source passage stay quoted and do not start another agent run.

Use **Advanced** mode when you need the task's execution workbench and session conversation. **Simple** mode returns to the Office task view. See [Sessions and review](sessions-and-review.md) and [Developer tools](developer-tools.md) for chat, terminal, editor, changes, and diff behavior.

Sending a follow-up in **Advanced** delivers the same durable task comment as **Simple**, under the same pause, budget, and permission rules. The recipient line names the current assignee. If the task was reassigned or the selected session belongs to another participant, the draft is kept and the mismatch is reported instead of redirecting the message. Opening the workbench or switching panels does not wake the agent.

## Keep deliverables in documents

Use the task's documents to keep named plans, specifications, notes, and other Markdown deliverables alongside the work. Open a document to read or edit its content and inspect revision history when checking how a proposal changed.

Prefer a short task description with acceptance criteria and separate documents for a long plan or design. Task documents are an Office capability; their presence does not imply that regular Kanban has the same document panel.

## Break down work and record dependencies

Add subtasks when parts of a goal need separate ownership or review. Office supports deeper task trees, unlike regular Kanban's one-level subtask boundary. Use the parent picker to attach work to a parent or select **No parent** to detach it.

Use **Blocked by** for prerequisites that must finish before a task can proceed. **Blocking** shows the reverse relationship. Dependencies must remain in the same workspace and cannot reference the task itself or introduce a cycle.

Blocker checks treat Completed, Failed, and Cancelled tasks as terminal. Inspect a prerequisite's result before allowing follow-up work when the dependent requires successful delivery.

Parent structure groups work; a blocker expresses a prerequisite. Do not use a parent relationship as a substitute for a blocker when sequencing matters. Agents can receive a wake when blockers resolve or children complete, so tell the parent agent what to do with those results.

Children inheriting a parent's materialized workspace share files. Concurrent edits can conflict even when they have separate task conversations. Use separate execution environments when the work needs isolation, and review the [coordination guide](coordination.md) for shared-workspace trade-offs.

## Work through review and approval

The default workflow moves Work → Review → Approval → Done. Work requires an explicit completion signal for automatic advancement. Review and Approval wait for decisions from their participant roles.

1. Open the task and inspect its current workflow step and waiting-decision indicator.
2. Check the participant list for the required reviewer or approver. An automatic seat can exist before a concrete agent claims it; select or register the intended agent when necessary.
3. Read the output and guide the assigned reviewer or approver agent through the task conversation. Give concrete instructions, such as “Check the acceptance tests and record your review decision; request changes if the expired-link case is missing.” The agent records the workflow approval or request for changes.
4. Inspect the recorded decision and resulting transition. All required approvals allow advancement; a rejection returns the task to Work for revision.
5. After revision, review again. Entering a new review or approval round clears previous decisions so stale approvals cannot finish a changed task.

Workflow participants are Office agents; human users have no workflow approval or request-changes buttons. A human comment saying “looks good” provides guidance but does not satisfy the workflow gate. Confirm that the intended agent recorded a decision rather than treating its conversational reply as an approval.

The primary assignee, reviewer, and approver are distinct capacities. A team member can hold more than one capacity on a task; removing one does not necessarily end its session while it still holds another.

To finish a task, drop its card on **Done** in the Office board or choose **Done** in its status picker. If the task is before the final workflow step, this moves it to that step. The task completes only if that step is configured to complete tasks; if the step is full, the move waits in its queue.

Pending approvers or unmet completion criteria can refuse the move, leaving the task in its original status and step. Resolve the named gate before trying again. Tasks already on the final step keep their existing approval check, which can redirect a Done request to review.

## Handle human requests

Open **Inbox** to review pending approval requests and items needing attention. Inspect the linked task or agent before approving or rejecting an action. Workspace governance requests, such as hiring an agent or changing skills, have their own human approval controls. Workflow review requests link back to the task, where you guide the reviewer or approver agent as described above.

Answer a task question in the place it was asked. When granting partial approval, state the allowed scope explicitly. After a decision, revisit the task to confirm that the requested action or next workflow step occurred.

If a task remains waiting or a run fails, use the [operations checklist](office-operations.md#troubleshoot-waiting-or-failed-work).
