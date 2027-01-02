---
title: "Sessions and Review"
description: "Run named parallel agent sessions, inspect changes, review diffs, create walkthroughs, and follow pull or merge requests."
---

# Sessions and Review

A session is one agent conversation on a task. Use it to direct work, inspect changes, and give precise feedback before you merge or ship. Concurrent sessions share the same task environment, so give each writer explicit file ownership.

## Quick path

1. Start a session with a scoped prompt.
2. Watch chat and tool activity; answer clarification or permission requests.
3. Inspect the diff, run required checks, and send focused feedback until the change is ready.

In Task Chat and Quick Chat, select an activity row to see the tools the agent used.
While a group is closed, you can follow the latest tool or command in its header.
After a successful turn, select **Worked for** or **View activity** above the
answer to review the steps behind it. Select a command to inspect its output. Background commands
have separate rows that you can expand. Each subagent has one row that
[opens its messages](tasks-and-workflows.md#follow-subagents). Permission
requests stay visible even when the rows are closed.

When you reopen a task, its previous conversation may appear while Kandev checks
for new messages. **Updating conversation…** stays visible during a slow refresh.
If the refresh fails, select **Retry** in the conversation pane.

## Use Inbox

Inbox is off by default in production and enabled by default in development and
E2E. An explicit saved or environment opt-in enables Inbox and its routes after
history stays intact; see [runtime feature toggles](configuration.md#runtime-feature-toggles).

Open **Inbox > Needs you** for one workspace list of active questions, permission requests, held recoveries, failed tasks, unanswered questions from older turns, and actionable GitHub pull requests. The list groups items under **Blocking an agent** and **Waiting on you**. A task with several actionable PRs contributes one PR row. The count matches the rows; a trailing **+** means that more items exist. If a source cannot be read, **Needs you** names it.

Answer a question or unanswered prompt, review a permission, and select **Ask agent to fix** when that action appears on a pull request row. Select **Open task** to continue in the task conversation. Use a row menu to snooze an item; snoozed items return when their timer ends. Questions and failed tasks can also be dismissed.

**Updates** lists finished unread tasks. Open a row to read it, or use **Mark read** and **Mark all read**. Updates have their own badge and do not change the Needs you count. **Snoozed** lets you restore hidden items. **History** lists requests that were left without a direct answer, including questions you later closed or answered late. Questions you answer while the agent is waiting stay in the task chat.

An open, non-draft linked PR can appear when no agent session on its task is starting or running. Reasons include requested or required review, requested changes, unresolved threads, failed checks, merge conflicts, workflow approval, merge-queue recovery, and awaiting manual merge. A PR that is only waiting for CI, a merge queue, or automatic merge does not add attention. Reading its task does not clear outstanding work. Closing, merging, or unlinking the PR clears its contribution; other actionable PRs on the task remain.

If a new commit cannot yet be checked, earlier actionable context stays visible as stale with its commit ID and a current-status-unknown label. It does not mean the new commit is ready.

If GitHub is disconnected or status cannot be retrieved, **Status incomplete** distinguishes unavailable information from an empty list. Previously observed applicable reasons are labeled **(last known)**. Open **Details** to read the status, follow **Settings** when available, or select **Retry**. Rate limits can delay retry. A successful retry request alone does not establish recovery.

Select **Hide** to hide the explanation for this browser-tab session. The compact status marker remains; select **Details** to reopen it. Questions remain usable while PR status is unavailable.

## Answer clarification questions

After Copilot resumes a session with an interrupted tool call, Kandev adds a
status row to the transcript. Select **Details** to read Copilot's warning.
If the call was the pending Kandev question, skip it and send a prompt. For
another or uncertain call, check its effects before retrying.

A custom answer uses the same submit key as the chat: **Message Submit Key** in
**Settings > Preferences > Keyboard Shortcuts**. The key saves the answer and opens
the next question. With Cmd/Ctrl+Enter, Enter adds a line, and the key sends the form
once every question has an answer. With Enter, press Cmd/Ctrl+Enter or select
**Submit** to send several answers. Shift+Enter always adds a line.

Questions support links, bold, italic, strikethrough, inline code, paragraphs, and simple lists.
Select an HTTP or HTTPS reference in question text to open it in another tab.
Links inside answer choices select the choice.

To read an older question, open **Inbox > History** and expand its row.
The expanded question supports the same formatting and reference links.
Selecting a reference label in the collapsed summary expands the row.
Opening a reference does not answer the question or change its status.

Select **Open task** on an Inbox row for an available Quick Chat to open that
conversation. Close Quick Chat to return to the same Inbox tab.

Pending shared context supports paragraphs, line breaks, links, bold, italic,
strikethrough, inline code, simple lists, and tables. Table overflow stays
inside the table area. HTTP and HTTPS references open in another tab. Resolved
context in History, permission requests, and custom answers remain literal text.
Clarification questions do not display embedded HTML, images, headings,
blockquotes, or code panels. Tables are supported only in pending shared context.
File references remain labels rather than opening workspace files.

Long context starts at its content height, up to an initial limit. Select
**Expand** to fill the available space. Select **Restore** to return to the
previous height, including a height you set by dragging the panel's top edge.
Drag the panel's top edge to resize it, or double-click the drag handle to
return to content sizing. The panel keeps space for the chat input and, in
Threads, a minimum transcript area.

### Attach files to an answer

Use the paperclip beside the custom answer, or in the question header when
custom text is disabled, to add screenshots or other evidence. You can also
paste an image directly into the custom answer. A bundle accepts up to 10 files
and 100 MiB in total. Each file is limited to 100 MiB.

Selecting an option records a draft. For one question, select **Send** to submit
the answer. For several questions, select **Submit answers** after answering
each question. An image-only paste keeps the selected option, typed text, and
focus. Ordinary text paste behaves as before.

The paperclip badge shows the file count, upload progress, or failure. Open the
paperclip to view, retry, or remove files without losing the answer. A submission
waits while a file is uploading or has failed. If delivery fails, Kandev keeps
the answer and its files for a retry.

Kandev delivers each file as a readable path in the agent's execution. It does
not add a native image block to the tool result, so the agent inspects images
with its file-reading tools. If an upload or the runtime cannot deliver a file,
the answer fails visibly instead of reaching the agent with a missing file.

## Start a parallel session

You need a task with an environment and at least one agent profile compatible with that environment's executor.

On desktop:

1. Open the task.
2. Select **+** in a non-sidebar panel group.
3. Select **Agents > New Agent**.
4. Choose a compatible profile and enter the initial prompt.
5. Choose its starting context.
6. Select **Start Agent**. Kandev opens the new agent tab and prepares the environment there.

For profiles that start in the background, you can keep working while the agent
prepares. CLI passthrough profiles use a synchronous launch, so the dialog stays
open until that launch finishes. If Kandev rejects a request, the dialog stays
open with your draft. If startup fails after acceptance, the new tab shows the
error, your prompt, and recovery actions.

The New Session dialog does not accept a session name. Rename the session from its tab menu after it is created.

The empty-panel watermark has the same **New Agent** action. On mobile, open the **Sessions** picker and select **New session**.

To add MCP servers before launch, expand **Advanced settings** below the prompt.
Select the count beside **MCP servers** to open the picker. On phones and touch
tablets, the picker opens as a bottom sheet. The count includes only your session
additions. Servers inherited from the profile, repositories, and task remain
included. Closing the picker or collapsing Advanced settings preserves the draft.
Handoff uses the same controls.

If simultaneous starts are still preparing the shared workspace, the later
start waits for that preparation and tries to attach once. Failed or unfinished
preparation leaves the start retryable without creating another workspace.
Later sessions preserve a healthy primary session and its settings. If the primary
has stopped or needs recovery, a newer session can become primary when it starts
running or can accept input. Opening the task then takes you to the live
conversation. A link to a specific session still opens that session.

The profile picker shows only profiles compatible with the task executor. If none are available, use the link in the dialog to configure an executor or agent profile. See [Agents and profiles](agents-and-profiles.md).

### Choose starting context

| Option                  | What the new session receives                                                                  | When to use it                                                                                                        |
| ----------------------- | ---------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| **Blank**               | Only the prompt you enter                                                                      | Independent work that needs no earlier discussion                                                                     |
| **Copy initial prompt** | Copies the first user message from the currently active session into the editable prompt field | A parallel approach; it is not guaranteed to be the task's original description, so inspect and edit it before launch |
| **Summarize a session** | Inserts a utility-agent summary of the selected conversation into the editable prompt field    | Continue or branch from work already discussed                                                                        |

**Handoff** from an existing session opens the same dialog with Blank context and an empty prompt. Select a session summary when you need earlier discussion. Summarization requires a working `summarize-session` utility agent. Review generated summaries: they can omit constraints or decisions.

Prompts support pasted, dropped, or selected attachments. A prompt can contain at most 10 files, with a limit of 10 MiB per file and 20 MiB in total. The prompt itself is required.

When you start a prepared session with an explicit brief, Kandev keeps that brief in the first stored message and in the agent input. A destination step prompt without `{{task_prompt}}` runs before the brief instead of replacing it; a step that uses the placeholder inserts the brief where the placeholder sits. The brief is instruction text, not a permission mode. Use the profile, executor, and workflow controls to restrict what the agent can change.

## Manage session state

Right-click an agent tab on desktop to manage it. On phones, open **Sessions**, then select the session row's **Session actions** button. Available actions depend on the session's current state.

| Action              | Effect                                                                                                                                                                     |
| ------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Rename**          | Desktop: changes the session's display name, up to 120 Unicode code points                                                                                                 |
| **Set as Primary**  | Makes a stoppable session the task's primary target                                                                                                                        |
| **Stop**            | Cancels the active agent turn for this session                                                                                                                             |
| **Restart session** | Stops and resumes the same active session. Keeps its history and workspace without sending a prompt.                                                                       |
| **Resume**          | Attempts to continue a completed, failed, or cancelled session                                                                                                             |
| **Delete**          | Permanently removes the conversation; if it was primary, another session is promoted when possible. The task workspace and its files are kept; a later session reuses them |
| **Share**           | Opens the publishing preview for an eligible session                                                                                                                       |
| **Handoff**         | Opens the launch dialog with Blank context. Select a summary when you want to include this conversation                                                                    |
| **Close Others**    | Closes other visible agent panels without deleting their sessions                                                                                                          |

Delete works in any session state. If the agent is running, starting, or resuming, Kandev first attempts a graceful stop. If that attempt fails, it can force the agent's runtime to stop. Then it removes the conversation, so deletion can take several seconds.

Deleting a conversation preserves its accepted token and cost accounting.
Workspace or organization deletion has separate [accounting erasure rules](usage-history.md#retained-accounting).

Restart is available while a session is starting, running, or waiting for input. Stopping the primary session can make another active session primary, as with a normal Stop. If Stop fails, Kandev does not attempt Resume. If Resume fails, the conversation remains available for recovery. A lost connection between the two actions can leave the session stopped.

Supported agents can show session notices in the chat transcript. Examples
include Copilot warnings, Claude model fallback notices, and Codex session
warnings. Each saved notice stays in the same place after a reconnect or page
reload. Turns and unread markers follow the conversation.

Copilot shows one row when it cannot refresh plugins that your organization
requires. The row says that Copilot continues with its current plugin setup.
When Copilot reports that skills exceeded its skill prompt budget, the row
shows the reported counts. Later skill budget reports update that row at its
original position. Independent warnings have their own rows.

If Restart's Resume returns a history-continuation action, the selected
session's recovery card keeps that action available after the menu closes.
Select **Continue from saved history** to start a new native conversation
from Kandev history. The interrupted prompt's outcome remains unknown, and
Restart never starts this continuation automatically. If recovery stops
after creating the replacement, select the same action to check its saved
attempt. Kandev sends the saved history only when it can confirm that the
replacement never received it. If Kandev confirms delivery, it finishes
recovery without sending it again. If the evidence is incomplete, the
session remains blocked.

Restart keeps the selected conversation open throughout the attempt. If you select another conversation
while restart is pending, Kandev keeps your later selection.

When an agent no longer offers a saved session setting for the active model,
Kandev keeps the agent's current value, removes that unavailable choice from the
session, and shows one muted note in chat. Starting, resuming, or resetting the
context can trigger this check. Kandev keeps a saved choice when the agent's
available options are not clear, and it does not change the agent profile.

While a session restarts, you can edit its draft, but you cannot send it.
**Restarting session...** appears above the composer until the restart requests
finish. Other sessions remain usable. Sending becomes available under the normal
readiness rules. If restart requires recovery, use the recovery actions first.

Stopping a session is not deletion. Resume needs the executor's session record. A removed worktree, expired remote environment, restarted executor, removed profile, or missing runtime record can require a fresh session.

If the runtime is already gone, stopping a session that is waiting for input or
has finished closes its stale open turn and preserves its session state. A
session that is still launching can return a stop error; retry after the launch
has settled.

When a turn, startup, or resume fails:

- When an ACP agent returns a prompt error in an interactive task session with a concrete agent profile, Kandev records a failed turn and keeps the same process, connection, and native conversation available when it can confirm that runtime is still usable. This covers generic internal, database, authentication, quota, and invalid-model errors, not only classified capacity, overload, or rate-limit failures. Kandev does not replay the failed prompt. Automatic retries still apply only to existing supported classifications. For model capacity, confirmed tool results do not stop automatic continuation, but a pending permission, a pending or uncertain tool outcome, or a non-command tool failure does. A confirmed nonzero terminal command exit on a supported Codex conversation stays failed in history and does not stop continuation by itself. Other failures require your next message. You can send another message or choose a supported model in the same session, and retry feedback reports only attempts that started. Office and automation tasks, dynamic routes, utility sessions, and passthrough sessions keep their existing failure handling.
- If a supported interactive or workflow turn stops because disk space, a filesystem, or a disk quota is full, Kandev waits until that session's runtime reports healthy storage continuously for 60 seconds. It then adds one message to the same conversation asking you to check any command that was running and continue. Kandev does not resend the interrupted prompt or repeat a tool call, and the stop does not complete the workflow step. A new message, Stop, a pending question or permission, or a step change takes precedence. Kandev allows up to three automatic continuations in a row; after that, continue manually. Office, automation-owned, dynamic-route, passthrough, and older runtimes without storage cause evidence keep their existing failure handling.
- When startup or resume fails, or Kandev detects an unusable runtime, it adds one recovery entry to the selected session's chat. Select **Resume** to restore the saved conversation, or expand **Technical details** to inspect the failure.
- After a backend restart, Kandev restores eligible interrupted sessions in the background when it can verify the saved workspace owner, native conversation, and delivery journal. The transcript gets one informational message and the normal composer returns. The interrupted prompt keeps its unknown outcome and is never sent again. If identity or delivery proof is missing, or another recovery block remains open, use the recovery controls shown for that session.
- When a resume fails for a temporary reason, such as a slow startup, Kandev retries it automatically for a few minutes. A bar in the message composer shows the retry and offers **Cancel**, so you can keep your draft while you wait. If the retries end without success, use **Resume** to try again.
- If the delivery record of a session is damaged, the recovery card says so. **Resume** restores the same conversation and keeps the damaged file. One notice says that some agent output may be missing, an unconfirmed message shows **Interrupted. Delivery outcome unknown.**, and queued messages wait until you turn queue Auto-run on again.
- A task with unresolved work interrupted by a backend restart shows a warning triangle in the task list and Kanban card. Select **Dismiss warning** from the task menu on desktop or from the phone task action sheet to acknowledge the current warning. This does not resume a session, send a prompt, or mark work complete. A later interruption shows a new warning.
- When the agent process exits before initialization completes, the recovery card reports the observed exit status. If mise refused the workspace configuration, the card says **Agent startup blocked by mise** and asks you to review the configuration on the execution host. Kandev never trusts a repository or runs `mise trust` for you. If you trust the configuration, run `mise trust` on that host before retrying. In Sprites, `npx` agents start without reading your repository's toolchain files, so this card does not appear for that reason. Other ordinary exits show the status without guessing a toolchain cause.
- If the first task launch fails before the provider accepts the submitted prompt, select **Start fresh session** to retry that prompt in the same task session. Kandev restores the original text and available file-backed attachments after the provider is ready, and records one user message. The retry also receives the task's current workflow and step instructions. It does not replay an accepted prompt or earlier conversation. If an original attachment is unavailable, Kandev leaves the failed session and warning in place; reattach the file in Chat before you continue.
- When **Start fresh session** replaces an existing conversation, it opens a new native conversation and delivery stream. Unresolved work from the previous conversation stays in history and is not sent to the provider again.
- **Restore read-only workspace** does not send the pending prompt or dismiss its startup warning. The warning is resolved only after the provider confirms readiness for the matching recovery attempt.
- For failures that require manual startup or runtime recovery, the current unresolved failure replaces the blocked message composer with one recovery card. Automatic resume and workspace-restore failures appear in that card, with separate causes in Technical details, rather than a second session banner. Every error entry keeps its summary and expandable technical details in the chat history, even while the recovery card is visible. Recovery buttons appear only on the current card.
- In Kanban preview, selecting Plan keeps the recovery card below the Plan content, in the composer area.
- Repeated delivery of the same failure does not add another entry.
- A failed interactive turn also adds a durable error badge to the task row. Chat shows one quiet row saying **The agent couldn't finish this turn.**, with the original failure behind **Show details** and no red text or warning surface. Focusing, reading, or opening the task does not clear the badge. For the current retained-turn error, when ordinary manual input is available, select **Continue** in that row to send one visible `continue` message to that same conversation and acknowledge the observed failure after acceptance. The action keeps your composer draft and attachments and is unavailable while another turn or automatic recovery owns the session. Select **Dismiss** to clear the error without sending, use the task menu **Dismiss turn error** action, or send a new prompt after the error appears. Older failed turns show only the sentence and **Show details**. A newer failure restores the badge. A runtime recovery error shown at the same time keeps its own separate control.
- History loading and new messages keep the normal chat scroll behavior.

For eligible failed Auggie ACP task sessions, the recovery card explains that
**Resume** keeps the same conversation and skips saved mode and model overrides
for that attempt. A success notice reports the provider-confirmed model name or
ID when available. If the provider does not confirm a model, the notice makes no
model claim. The notice confirms that the previous conversation was preserved,
that saved selections remain unchanged for future launches, and that the
restored permission mode may differ. A recovered failure remains in chat history
with a **Resolved** label. A manually dismissed failure is labeled **Dismissed**
and does not report a successful recovery. The matching failure remains
**Resolved** even when a separate success notice is missing from the loaded chat.
A later failure keeps its own recovery controls.

<a id="experimental-interruption-continuation"></a>

### Background workload cleanup

Kandev marks open background workloads as **Ended** once it confirms that their
owning agent process is gone. This also cleans up stale entries after a backend
restart. Ended means that the process stopped without a reported outcome; it does
not mean the work succeeded.

A live process, failed liveness probe, or unresolved retained-agent recovery keeps
work open. A terminal session state alone does not prove that teardown finished.
If a delayed provider completion arrives, Kandev retains its actual outcome.

### Interruption continuation

Interrupted conversation continuation is supported by default for eligible
transient Cursor ACP failures. It can continue the unfinished request in the
same saved conversation after output or completed foreground tools. Kandev sends
a hidden internal continue instruction, preserves the transcript, and keeps
previous results. It does not resend the original request or create a replacement
conversation automatically.

Recovery shares the existing five-attempt budget and paced backoff. One notice
shows waiting, reconnecting, or continuing, with a **Cancel** action. Once actual
output or attributable foreground tool activity confirms that the agent resumed,
the notice and its Cancel action are dismissed. The normal running indicator and
the composer's **Cancel agent** control then cover the continued turn. Desktop and
phone Chat apply the same rule after reload and in another viewer. Dismissal does
not extend or reset the attempt budget. Cancelling the continued turn returns
control to Chat without advancing the workflow when the ACP runtime is still
usable; normal recovery actions remain available if it is not. If a later
interruption enters recovery, its own warning appears. An exhaustion message reports attempts that actually started; a
refused recovery does not claim retries ran.
Pending, unknown, failed, cancelled, malformed, or conflicting tool outcomes
prevent automatic continuation. So do subagents, background work, unresolved,
denied or cancelled permissions, and overlapping work after a turn handoff. If the
runtime remains usable, send a follow-up in the same conversation. If it is
unavailable, use the manual recovery actions. Missing saved identity and
unsupported agents also require manual recovery. New human work takes priority.
Backend restart retires the old automatic notice without launching a
continuation or interrupting adopted live work.

No exactly-once execution guarantee is implied.

**Restore read-only workspace** makes the existing files available for inspection without claiming that the agent resumed. The session entry remains visible until the session resumes successfully. Kandev uses touch-sized actions on phones; **Restore read-only workspace** appears in the **More actions** menu. A failure in another session remains in that session's history.

If automatic resume restores the workspace in read-only mode, select **Resume** in the notice to continue the saved conversation. The action stays visible while **Technical details** is collapsed. Resume does not resend an interrupted instruction; send your next instruction after recovery succeeds. If a recovery card is already shown in Chat, use its Resume action.

The recovery notice uses one neutral row: a state icon, a short title and reason, the main action, at most one second action, and a **More actions** menu. The menu holds every other eligible action and **Technical details**, and it is omitted when empty. Authentication failures are titled **Sign in to _provider_** and show each usable login command with **Copy**, then offer one **Restart session** or **Resume** action. Local storage failures such as a full disk offer **Open storage settings** with **Resume** second; a managed runtime failure offers **Retry runtime**; a clone relocation is titled **Move your files to resume** and offers **Move files and resume** with its confirmation. Other blocked states keep their title, explanation, and recommended action in the same notice. **Restore read-only workspace** and **Start fresh session** appear in the **More actions** menu when they are not the main action, with consequence text on the visible action or its menu item. Buttons wrap on desktop and stack at touch size on phones. Provider quota failures show reset guidance, while Archive and Delete remain in the task menu. Restoring the workspace does not restart the agent. Expand **Technical details** for wrapped, bounded diagnostics; **Copy details** copies the same redacted text you see. While the recovery card is visible and owns the same failure, Files, Changes and terminal panes show one muted sentence saying their content appears when the session resumes. Independent workspace failures retain their own cause, details and retry.

Failures during task or workspace preparation appear as one task error strip below the task header and above the session and Plan tabs. The strip remains visible when you switch sessions or tabs and disappears only after task recovery succeeds. Select **Show details** to open the available guarded actions in a desktop dialog or phone drawer.

If Kandev cannot prove that the native conversation is available, it keeps the
session blocked and shows **Continue from saved context** when that action is
safe. This action starts a new native conversation from bounded Kandev history.
It does not restore private harness state, running tools, or old provider paths.
This option applies to other recovery paths. Automatic restart recovery does
not replace missing or unverified native state with a new conversation.
Kandev does not resend a prompt when its outcome is uncertain. Resolve the
recovery notice before sending new work.

When a compatible agentctl process survives a backend restart, Kandev first
checks its delivery identity and durable cursor, then replays committed events
before it accepts new work. This delivery recovery is automatic and separate
from the executor setting that controls whether the agent process survives.
If the delivery evidence is missing or inconsistent, Kandev keeps the session
blocked and preserves Stop and the available recovery action.

After a restart, confirmed evidence that the exact Remote Docker or Sprites
instance is absent ends attachment so the existing recovery actions can check
the saved state. An unreachable host or control endpoint does not prove that
the instance stopped, so Kandev keeps that owner protected. Missing native
conversation or delivery evidence can still block Resume. Kandev does not resend
an instruction whose outcome is uncertain.

If Kandev can prove that a request failed before it was sent, it records a failed
submission without creating an uncertain-delivery block. A lost reply does not
prove non-delivery. Resolve any unknown-outcome recovery notice before sending
new work; blocked messages do not create another delivery submission.

If delivery is interrupted and the prompt outcome is uncertain, the recovery
card shows **Retry connection** and **Stop**. Retry connection reconnects the
original stream and replays committed output from its durable cursor. It does
not resend the prompt or start a replacement conversation. Legacy streams use
bounded intake and can show the same uncertain state when their missing output
cannot be replayed.

Kandev prepares large tool output before it enters the delivery stream. A tool
result that is too large for direct display keeps its category, status, and
identity, together with a bounded preview and an explicit truncation notice. A
failed delivery write causes Kandev to request cancellation of the current turn.
Kandev keeps reading, commits the real terminal when storage permits, and
otherwise preserves the uncertain outcome. Delivery health is checked in the background,
so the recovery card can appear promptly even when the agent is quiet or the
browser is closed. A live agent process does not prove that output delivery
still works.

### Reconnect a remote session

When one session on a shared workspace is reconnecting, only its tab or phone session picker entry shows a recovery indicator. Other sessions on the same workspace remain usable. The task cloud reports workspace readiness separately from the selected session facts.

While Kandev checks saved messages, wakes a cold Sprite, reattaches, or restores output, the task status control shows progress. Open it for session details. You can read history and edit your draft, including retained attachments, but submit, shortcuts, queue dispatch, and continuation controls remain blocked until attachment is verified. A successful check clears progress without sending your draft. Draft text and staged attachment references persist across tab switches and reload under the normal draft rules.

After 15 seconds without progress, the status control explains the wait. By 60 seconds, or immediately for a definitive blocker such as changed ownership, missing credentials, a missing submission, or a replay gap, Kandev shows the cause and next step instead of indefinite progress. Select **Details** for read-only facts about connection, last confirmed save, history integrity, turn outcome, and the current step. **Check again** appears only when the server reports a repeatable check is safe. **Resume** appears only for an eligible stopped session. **Stop** remains available in the normal session controls. If you try to send while blocked or stalled recovery is the only thing preventing it, Kandev says the message was not sent, gives the same cause, and keeps your draft. While a session is unavailable, automatic commit and comparison refresh pauses for that session only; saved changes stay visible and refresh once after recovery.

An unknown owner, storage failure, quota error, or incomplete history keeps its own cause and permitted action. Kandev never retries an uncertain prompt or claims files survived before verification.

An older session can already have its conversation loaded while a delivery block
still prevents new messages. For an empty historical delivery block, the card
also offers **Resume**. Resume checks and reconciles the saved delivery against
the same native conversation without resending the old prompt. **Retry connection**
and **Stop** remain available. A successful load alone cannot replace missing
proof about the original process, so automatic recovery may leave this action
to you. If Resume cannot verify the saved evidence, it keeps the session blocked
and reports the cause. If the saved delivery already has a fully recorded
terminal result, Kandev reconciles the matching stale block when the idle native
conversation is restored. This also applies when shutdown interrupted final
bookkeeping after the result was saved. The old result remains unchanged, and
no previous prompt is sent again.

Some older sessions saved a completion label before the matching terminal event
was retained. Kandev can still recover the saved conversation when it verifies
that the original process stopped and every delivery record stays consistent.
Resume keeps the historical label and payload, clears only the matching recovery
notice, and does not resend the instruction. A live owner, a later terminal, or
an unverified record keeps the session blocked with the cause. Do not edit the
database to bypass this check.

A resumed runtime checks delivery recovery before enabling new work. If the saved
evidence needs explicit recovery, the Resume controls appear before you send a
new instruction. An existing draft is retained while recovery runs; send it once
after the conversation is ready.

After a backend restart, Kandev uses durable evidence to verify the saved owner
and native conversation. If they match, Kandev restores the same task session
when its agentctl process has terminated. It does not send another prompt, add
a user message, or create a new turn. Send your next message when the composer
is ready. If queued messages remain, restoration turns **Auto-run** off and
keeps those messages. You can turn **Auto-run** on when you want them to run.

If the saved prompt record is missing, **Retry connection** checks the retained
delivery record. Kandev restores it only when one saved user message matches one
retained record. The original message stays in the conversation with a blocked
delivery label. Retry does not send that message again, and the prompt outcome
stays unknown. If the original agent process cannot be verified, Kandev keeps
the session blocked and shows the reason. Record repair alone does not allow
continuation.

Automatic restoration stays blocked when Kandev cannot verify the saved owner,
native conversation, generation, or journal. A missing native conversation,
unknown or changed owner, or locked or corrupt journal does not start a
replacement conversation. The session keeps its safe recovery controls, such
as **Stop**, while other eligible sessions can recover independently.

**Stop** remains available while Retry is pending. The card reports a failed
Stop request or an unconfirmed cancellation. Retry reconnects and reconciles
the saved delivery state; it does not create a new instruction.

Agentctl saves output in a journal on the executor's disk until the backend
confirms that it saved the output. The journal also operates while the backend
is connected. During a disconnect, the journal grows as the agent produces
output. After reconnection, Kandev replays the output and acknowledges saved
records, including when the agent has no new output.

The journal has no default 256 MiB stream limit or 2 GiB total limit.
Unacknowledged output does not expire after a week or another fixed interval.
The agent can continue independent work while usable disk space remains.
Requests that need the Kandev backend, such as backend tools, can wait or fail
during the outage.

Memory buffers and replay batches remain bounded. Agentctl reserves disk space
for control and recovery records. If usable space approaches that reserve,
agentctl blocks new prompts and requests cancellation of the affected turn.
Committed output remains available for replay. A failed cancellation does not
prove that the agent stopped. The journal never discards unacknowledged output
to make room.

Backend delivery cleanup preserves saved conversation output on desktop and phones.
It removes redundant transport payloads after safe projection and settlement.
If an ACK was lost after cleanup, **Retry connection** uses the persisted cursor without resending the prompt.
Uncertain work remains protected. **Stop** and the existing recovery actions remain available.
See [delivery retention operations](operations.md#backend-delivery-retention) for expiry, deletion, and rollback limits.

Kandev can replace the local agent runtime while the backend and browser
connection stay active. This restores runtime service only. A session with an
uncertain prompt outcome remains blocked until a safe recovery action or the
next backend restart restores it. Runtime replacement does not resend that
prompt or resolve its external effects.

If the session limit delays your message, chat shows a yellow warning above the queue count. The warning includes the current session limit when available. Your message is saved. With **Auto-run** on, it can run when capacity becomes available. With **Auto-run** off, open the queue and turn it on to resume automatic delivery.

Stopping a turn does not itself run the next queued message. If pending rows remain, Kandev sets their session's **Auto-run** switch to OFF. When you send your next accepted message to that session, Kandev turns **Auto-run** back ON. A message sent directly runs before the parked rows; a queued message keeps FIFO order behind them. If you turned **Auto-run** OFF with the switch, it stays OFF until you turn it back ON. Messages from agents, workflows, and automations do not end a Stop pause.

The expanded queue also lets you pause or discard stale work. Its compact header places **Auto-run** and **Auto-merge** pills beside the queue count. **Remove** is available for every visible pending row, including messages from users, peer agents, workflows, and server actions; **Clear all** removes all visible pending rows in that session. Only user-origin rows remain editable. A message already reserved for delivery is hidden from the queue and cannot be cancelled with these controls.

Use **Auto-run** for queue processing:

| Setting | Queue behavior                                         |
| ------- | ------------------------------------------------------ |
| **On**  | Runs one eligible row per turn in FIFO order.          |
| **Off** | Lets the current response finish and holds later rows. |

- The setting belongs to the session and survives an empty queue, reload, and backend restart.
- A pending clarification or another lifecycle guard can hold the queue while Auto-run is on.

**Auto-merge** combines compatible adjacent messages and folds agent sub-task messages into the latest queued entry from the same sender session, even across other ordinary messages. User messages never move. It follows the install-wide setting, ON by default, until you change the session's pill; that change creates an override for the session's lifetime.

Turning a session's Auto-merge from OFF to ON immediately compacts pending rows using both rules. OFF disables automatic folds without splitting prior content. Auto-run is unchanged, and global changes affect later messages only, never compacting the backlog. See [queue grouping rules](coordination.md#coordinate-with-targeted-messages).

### Recover from low disk space

Kandev reads capacity from the executor that runs the agent. A warning row
appears above the chat composer at 90% disk usage and clears below 85%. Work
continues while the warning is shown. Open **Details** for measurements, or
**Storage** for a local session. A remote warning names the executor and does
not link to local cleanup.

Select **Dismiss** (the × button) to hide the Storage row for this task until
the browser tab session ends. The dismissal survives reloads and task switching.
Later storage observations do not show the row again in that tab session.
Dismissal does not stop monitoring, clear a storage problem, or remove session
recovery controls.

Capacity and delivery pressure keep separate observation times. A fresh disk
measurement does not make an old delivery failure current. If no delivery
status arrives for 90 seconds, the headline changes to **Last reported** and
**Details** shows the pressure and capacity observation times separately. A
healthy delivery status clears the blocked-output headline without another
prompt. A disk warning can remain after that headline clears. An older backend
that does not report pressure freshness continues to show **Last reported**
instead of treating capacity time as pressure time.

Delivery pressure shows the cause when the runtime reports one. **Details**
gives guidance for that cause. If the cause is unknown, the row says **Delivery
is blocked**. Open **Details** for guidance to inspect runtime logs or use
session recovery. The pressure headline shows disk usage only for a low-space
guard. When the delivery cause is not a low-space guard, storage health is in
the warning state, and a usage value is available, **Details** labels that
usage as a separate high-usage sample. It can appear below 90%, such as at 88%,
while the warning remains active. Its free and total values come from the
capacity sample, not the failed write.

A session that stops because storage is full shows **Session interrupted by low
disk space**. Free space on the executor filesystem, then use **Resume
session**. Do not delete delivery data or start a fresh conversation to fix
physical capacity. A journal limit, delivery limit, or oversized output uses its
own cause and guidance, and technical details stay collapsed.

After a cancelled turn settles, Kandev can also correct a stale running
indication from the saved terminal record. The conversation, the interruption
history, and the saved terminal identity remain unchanged. The correction does
not resend the cancelled instruction or start a replacement turn. An
independent recovery block, a live successor prompt, or a foreground tool keeps
the session state unchanged until that work settles.

These controls do not clean up storage automatically. Cleanup policy remains in
**Settings > System > Storage**.

### Add a message to the queue or send it now

While the agent works, the send button and the submit key put your message in the queue. To stop the agent and start again with your message instead, use **Send now**:

- With a mouse, move the pointer to the send button and choose **Send now** in the menu. On a phone or tablet, hold the send button. A normal click or tap still queues.
- With the keyboard, press **Ctrl+Shift+Enter** (**Cmd+Shift+Enter** on macOS) in the composer. This works with both **Message Submit Key** settings. To change the shortcut, open **Settings > Preferences > Keyboard Shortcuts** and record a new one for **Send Message Now**. You can also move the focus to the send button and press the up or down arrow key to open the menu.

Kandev saves the message in the queue before it stops the running turn. If the turn cannot be stopped, the message stays in the queue and a notice tells you why. Messages that were already waiting run afterwards. With **Auto-merge** on, a compatible message that waits directly before yours is combined with it, so both are sent.

There is no menu while the agent is idle, starting, or waiting for your answer to a question. The shortcut then sends your message like the submit key. A normal send always queues the message while the agent works. **Send now** replaces the turn that was active when you submitted; if a different turn becomes active first, the message stays queued and a notice explains why.

### Send while a session resumes

You can write and send the next prompt while an existing session is starting or resuming when its queue identity is ready. Kandev stores the prompt in the session queue, clears the composer after admission, and shows the normal queued-message indicator. The prompt runs when the session becomes ready and Auto-run is ON.

If Auto-run is OFF, the prompt remains pending until you turn Auto-run ON in the queue controls. If resume fails, the accepted prompt stays in the queue with the session and is available after a later successful recovery. Environment preparation without a usable session queue does not enable Send.

When you queue a prompt, Kandev records a submission identity before it reports success. The browser waits up to 10 seconds for a prompt without attachments and 30 seconds when attachments are included. If the connection result is uncertain, it checks the queue and recent conversation, then retries the same submission once. The server uses the identity to prevent duplicate entries.

A full queue, invalid content or attachment, identity conflict, or unavailable session shows a **Message not sent** error and keeps the draft and attachments. If delivery remains uncertain, Kandev shows **Message send status unknown** and keeps them for inspection. A confirmed admission clears only the submitted draft; a failed queue refresh does not turn an accepted admission into a failure.

Every row has **Send Now** for priority delivery:

- It sends the row immediately when the session can accept a prompt.
- For an active turn, it waits for backend cancellation acknowledgement. A handoff already in progress cannot be replaced; a conflict leaves the rows pending for retry.
- After a successful send, Auto-run turns on. Kandev sends that row first, then drains the remaining rows as separate FIFO turns.
- The toolbar's **Cancel** stops the active turn and sends no queued prompt. It turns Auto-run off for the backlog and can complete the workflow step or move the task to review.

A CLI-passthrough profile displays the agent's native terminal interface in a PTY. It still belongs to the task, but it does not provide Kandev's structured chat messages and tool-call presentation.

## View active conversations in Threads

Use **Threads** to read active task conversations side by side without opening each task. Open it from the workspace view control or navigation, or go to **`/threads`**.

Threads shows one conversation tile for each task with an active primary agent session. The tile header shows the task status, workflow context, and any explicit permission or question that needs your attention. A normal waiting state does not mean that the agent asked a question.

On desktop, use the session tabs in a tile to switch between any existing session for that task. On a phone, tap the session control and choose a session from the bottom sheet. You can reply in the selected conversation without leaving Threads.

### Choose a layout and composer visibility

1. Open **View settings** beside the saved view name. On a phone or touch
   tablet, tap the view name first, then **View settings**.
2. Under **Display**, choose **Columns** for full-height chats or **Grid** for
   two rows. Layout choices are kept inside View settings.
3. Optionally enable **Auto-hide composer** and adjust **Maximum chats**.
4. Changes preview immediately. Use **Save** to update the view, **Save as**
   to create another view, or **Discard** to restore its saved settings.

Save or discard changes in **View settings** before switching saved views.
The view picker keeps your draft intact until you choose one of those actions.

Defaults are Columns, auto-hide off, and five total chats. Grid uses that same
chat limit across both rows; increase Maximum chats if you want more chats.
Each conversation scrolls independently, and the deck scrolls sideways when
needed. Short windows temporarily show Columns with an explanation in Display; Grid
returns when there is enough height, without changing the saved choice.

### Keep chosen tasks in a fixed order

1. In **View settings**, set **Task scope** to **Selected tasks**.
2. Under **Sort**, choose **Selection order**.
3. Open **Choose tasks** and select the tasks in the order you want the
   columns. Each selected task shows its position.
4. Select **Save**.

The deck keeps that order after a reload and while the agents work. A selected
task that only becomes active while the page is open joins at the end; reload or
select **Reapply sort** to move it into its selected position. To move a task to
the end, clear it and select it again. **Select all** adds the visible
tasks in list order. Use the direction button to reverse the order. Selection
order is available only for selected tasks; switching the scope to **All
eligible tasks** changes the sort to **Attention**.

With auto-hide enabled on a mouse or trackpad, the whole composer and its
controls hide when idle. Only the existing CI popover remains, when available.
Hover over a chat or focus its tile with the keyboard to reveal the composer.
The composer slides and fades in or out; reduced-motion settings make the
change immediate. CI stays available throughout.
The normal **Cancel** control remains available in the composer while an agent runs.

Typing, attachments, focused menus, and pending send/upload/cancellation
operations keep the composer open. Questions, permissions, and recovery
actions remain visible without hovering. **Hide composer** preserves an
unsent draft and returns focus to the tile; press **Enter** or move the pointer
out and back in to reopen it. Hiding does not cancel plugin operations.

### Navigate on a phone

Phones show one conversation at a time, even when Grid is saved. On phones
and touch tablets, the composer stays visible; the saved auto-hide preference
still applies when you return to a mouse or trackpad layout.

On a phone, each conversation fills the screen width. The topbar shows your
position beside the view name; small decks also show page dots. Position follows
your swipe, even while the next conversation is loading. Swipe sideways,
or tap the task title to choose a thread
from a bottom sheet. The picker also shows task status, workflow, and step.
Tap the view name below **Threads** at the top to change views. Use the separate
topbar menu button for Quick Chat, Quick Terminal, and system status.

If a warning appears beside the view name on a phone, open the view picker to
retry the failed saved-view update or dismiss the warning.

### Open or manage a task

Select **Open task** in a tile when you need the complete task workbench. To link directly to a task and session, use a Threads URL with `taskId` and `sessionId` query parameters.

To manage the task without leaving Threads, select **Task actions** (the three
dots beside **Open task**). On desktop, you can also right-click the task
header; conversation text and editors keep their normal context menus.
The menu offers **Priority**, **Move to**, supported **Link** choices,
**Archive**, and **Delete**, according to availability. **Move to** contains
**Workflow step**, **Different workflow...**, and
[**Different workspace...**](tasks-and-workflows.md#move-a-task-to-another-workspace).

Choose **Move to** > **Different workflow...** to select a workflow and destination step, review
the entry preview, and optionally map fixed workflow profiles for this task.
On a phone, the form uses a full-height sheet with a scrollable body. Actions
apply to the task whose menu you opened, even if its selected session changes.
Canceling a form or confirmation leaves the task unchanged. See
[archive and deletion behavior](tasks-and-workflows.md#archive-unarchive-and-delete)
for confirmation preferences and cleanup consequences.

Once you confirm **Archive**, its conversation disappears immediately while
cleanup continues. With archive confirmation disabled, choosing **Archive** is
enough. If the request fails, the task returns when your current filters and
chat limit allow, without taking focus from the thread you are using.

If an action or view filter removes your current thread, Threads selects the
next remaining thread, otherwise the previous one. If neither survives from
the previous view, it selects the first thread in the new view. The empty view
appears only when no threads remain. Your workspace and view settings stay in place.

<details>
<summary>Let agents coordinate sessions</summary>

## Let agents coordinate sessions

Task MCP gives an agent three session-coordination operations:

- `spawn_session_kandev` starts another session on the current task by default. It can select a profile and name, and can target another task in the same workspace. The new session shares the target task's environment; its supplied prompt is its initial context.
- `message_task_kandev` sends work to a task's primary session or to an explicit session ID. A same-task sibling must be addressed by session ID, and a session cannot message itself.
- `stop_task_kandev` asks the current task to halt all live sessions on one same-workspace direct child. It sends no prompt and has no session-specific option. A stopped session is `CANCELLED` and cannot be resumed, so `spawn_session_kandev` is how the task is put back to work.

Delivery follows the target state:

- a running or starting session receives the message after its current turn;
- a waiting, idle, or completed session starts a new turn immediately;
- a created session starts with the message as its first prompt;
- a failed or cancelled session rejects the message.

Without an explicit session ID the message goes to the primary session, and falls back to the newest session that can still take a message when the primary is cancelled or failed. A session named explicitly is never redirected. When every session is terminal the call fails and names `spawn_session_kandev`.

The default pending-message limit is 10 per session. An admin can change it live under **Settings > Preferences > Task Behavior > Runtime**; `0` removes the cap. A valid `KANDEV_QUEUE_MAX_PER_SESSION` value takes precedence and makes only the capacity field read-only; changing the environment still requires a restart. Malformed environment values are logged and ignored, so the saved setting or default applies instead. Lowering the saved limit does not delete entries already waiting. An eligible direct automatic fold may still succeed at or above capacity because it does not add a row; other admissions are rejected, and staged attachments are rejected before any fold or claim.

The same card enables **Automatically merge queued messages** by default. Untouched sessions inherit this value and later changes to it. Changing a session's **Auto-merge** pill creates an override for that session's lifetime. Compatible adjacent messages from the same strict source fold into the earlier pending entry; agent messages also try the latest queued entry from the same sender session across ordinary intervening rows. Incompatible messages remain separate when capacity permits. Turning session Auto-merge from OFF to ON immediately compacts pending rows, while global changes affect later messages only. The target's ID survives. Automatic folding remains independent from manual **Enable queued message merging**. Interrupt delivery is restricted to a direct parent task messaging its child. Other senders always queue, and only user-origin rows may be edited or manually merged.

For urgent replacement work, the parent should use `message_task_kandev` with `delivery_mode: "interrupt"`; this cancels the current approach and immediately tries to dispatch the new prompt, with a safe queued fallback. Use `stop_task_kandev` only for halt-only intent. A successful stop marks every accepted live child session `CANCELLED` and schedules graceful teardown asynchronously. Kandev then attempts to move an eligible unarchived, non-Office task from `IN_PROGRESS` or `SCHEDULING` to `REVIEW`; other task states remain unchanged. A child with no live execution returns idempotent `not_running`, and its worktrees, environment, commits, task record, descendants, and queued messages are preserved. See [Coordination](coordination.md) for the complete authority and lifecycle contract.

Messages show peer attribution, and Kandev gives the receiving agent hidden reply instructions. The receiver can still decline the request. A full task UUID is sufficient for cross-workspace messaging, so treat task IDs as sensitive routing identifiers when untrusted agents share one deployment. See [Coordination](coordination.md) and [Automation and MCP](automation-and-mcp.md).

</details>

## Use the workbench

Desktop panel groups can host agent chat, files, terminals, Changes, the task plan, previews, and GitHub pull-request detail. Use **+** to add a panel. Mobile exposes sessions, files, terminal, and changes through task navigation and sheets. On a phone, the hamburger opens the same app menu from Home, listings, and the workbench. Tap the task title and chevron to switch tasks; the picker opens as an inset bottom card. Tap the **Kanban**, **Threads**, or **List** title dropdown for view options, search, filters, and display settings. The app menu uses **Home** for all listing modes, with **Quick Chat** and **Quick terminal** directly below it. Its collapsible **Tasks** section contains saved views, filters, and task actions; the adjacent **+** creates a task even when the section is collapsed. **Automations** and **Integrations** start collapsed; expand their headings to browse automations or connected providers. Integrations includes settings even before a provider is connected. **Utilities** follows these sections, with Settings before Stats. The current-session control shows the active agent's icon and name.

In the main **Plan** panel, select **Download** to save the current draft as
`plan.md`, including edits that have not yet been saved. Download is disabled
when the draft is empty.

In **Files**, right-click a file or folder and select **Copy path**. On a phone, use the row's visible actions menu. Filename search results offer the same action. The copied path is the node's workspace-relative path, including its repository prefix in a multi-repository task. Copy path is unavailable for a multiple selection.

In multi-select view filters, selected options appear first when search is empty. Workflow-step options keep their workflow headings. Typing a search filters and ranks the matching options as usual.

The phone menu groups plugin controls in one **Plugins** section. When both workspace and task controls are available, **Workspace** and **Task** labels distinguish them. Optional **System metrics** appear after navigation, before Utilities, when the app status bar is disabled.

Press **Cmd+Shift+F** on macOS or **Ctrl+Shift+F** elsewhere to search the
contents of every file in the active task workspace. Results are grouped by
repository and show the repository-relative path, line number, and matching
line; selecting one opens that repository's file at the match. Content search
includes tracked files and untracked files that are not ignored. Use
**Cmd/Ctrl+Shift+K** when you want to search only file names and paths across
all repositories in the active task. The palette keeps **Commands**, **Files**,
and **Contents** visible as compact tabs beside the search field while an active
task workbench is open; elsewhere the palette remains command-only and leaves
the workspace-search shortcuts untouched. Click a mode or press **Tab** /
**Shift+Tab** to switch without clearing your query or moving focus from the
search field. File matches are grouped by repository. Hover a mode to see its
direct shortcut.

Content search retries briefly while repositories become available. If polling
finishes successfully with no collected matches, it shows **No content matches found.**
If the final attempt fails and no matches were collected, it shows a retryable
failure instead. Matches already found remain available during retries.

Open **Settings > Preferences > Keyboard Shortcuts** to customize these bindings.
In **Chat Input**, enable **Escape pauses the agent** to pause a running agent
by pressing Escape while the chat input has focus. This option is off by default.
Use **Search shortcuts** to filter core and integration actions by name. Clear
the search to restore the full list; unsaved shortcut changes remain in the draft.

In the **Integrations** group, click **Unbound** beside an integration, press a
key combination, then select **Save changes**. The shortcut opens its Kandev
dashboard from any app page; Sentry opens its connection settings. Active
plugin links in the Integrations navigation group also appear here. These
personal shortcuts start unassigned and follow your user settings across devices.
Use the row's **Reset** action and save to remove a binding. Conflict indicators
identify combinations shared with other actions; existing Kandev shortcuts take
precedence. On a phone, recording a combination requires an attached keyboard.
Tab and Shift+Tab remain available for moving keyboard focus, including while
recording an integration shortcut. Ctrl/Cmd+Shift+P remains reserved for the
command panel.

Canvases use your saved Kandev shortcuts for actions available in the current
view. The default **Cmd+K** or **Ctrl+K** opens the Command Panel while you
type in a canvas. Printable and editing keys require Ctrl, Cmd, or Alt to
trigger a shortcut while a canvas field has focus. You can also use
workbench shortcuts such as file search from a canvas in a task panel. Editor
and terminal shortcuts apply when those controls have focus. A phone with a
hardware keyboard supports the shortcuts available in the phone UI.

![Settings > Preferences > Keyboard Shortcuts showing chat input and command panel bindings.](../screenshots/settings-keyboard-shortcuts.png)

Open **Settings > Preferences > Layouts** to configure reusable desktop workbench profiles. Select a tab in a built-in layout to reveal its nearby edit controls, arrange or remove tabs and splits, then use the floating **Save changes** control. Kandev keeps the built-in row visible, marks it **Customized**, and stores your override without requiring a duplicate. Choose **Reset** beside a customized built-in to restore its original definition.

When you save a custom default, Kandev reapplies its split proportions to new
and reset desktop tasks and scales them to the available workbench.

![Settings > Preferences > Layouts showing built-in desktop workbench profiles and the Default layout editor.](../screenshots/settings-layouts.png)

**PR Details** is a reusable Layouts panel whose visibility follows the active task's review association. Without a linked GitHub pull request or GitLab merge request, the tab stays hidden, even when the selected layout includes it. Once a review is linked, Kandev adds PR Details as an inactive tab: beside **Agent** for the built-in Default, or in the group and tab position you configured in the Layouts editor. Closing that tab prevents it from reappearing automatically in the same session. Changing the default applies to task environments without a saved task-specific layout and **Reset Layout**, not a layout already saved for a task. Removing Terminal from the Default layout also prevents Kandev from creating its initial user shell.

Each desktop split's **+** menu lists a linked review only while that exact review panel is missing from the live layout. Select a missing review there to open it in the split whose **+** you used. To move an open review to another split, drag its Dockview tab. Use **Layouts** only to change the default placement for new or reset task layouts.

**Plugin panels in a layout.** **Add panel** in the Layouts editor also lists every task panel from your installed and enabled [plugins](plugins.md), such as Prompt History, by its plugin-provided name. Select a split first to add the panel there; otherwise Kandev uses the active split. A panel that is already in the layout is not listed again, and **Add panel** stays available when plugin panels are the only ones left to add.

- **Preview:** the editor shows a labelled placeholder for a plugin panel and never runs the plugin, so you can arrange it without opening a task.
- **Save and apply:** a built-in override or custom profile saves the panel's placement, tab order, selected tab, nested splits, and proportions. Fresh tasks and **Reset Layout** open the real plugin panel in that place when the plugin is available.
- **Availability:** if the plugin is disabled, uninstalled, or still loading, the profile stays editable and keeps the saved placement with its saved title. Its row is absent from **Add panel** while unregistered. Already-open task panels are retained while registration is loading or has failed; definitive removal closes them without automatically reopening them later. Re-enable the plugin and reselect the profile or **Reset Layout** to restore the placement.

Existing task-specific layouts keep their saved panels until you reselect a profile or use **Reset Layout**. Phone settings edit the same desktop profiles; choose a row with a separate tap after opening **Add panel**.

All panels for a task point at the same task environment. In a multi-repository task, check the repository label before editing, committing, or reviewing. A preview also requires the application to listen on a reachable interface and expose a forwarded port.

When an agent creates a linked Git worktree inside the task workspace, Kandev attaches it as a repository root within about 30 seconds, or immediately when the agent reports it with `add_branch_to_task_kandev` and `worktree_path`. Each root gets its own Changes group and Files folder with the existing stage, commit, push, and pull-request actions. Right-click a root group or folder, or long-press it on touch layouts, to open the root menu: open in the editor, open a terminal at that root, jump between Files and Changes, copy the full path, relative path, or branch, push, create or open a pull request, and remove the root from the task. Remove from task is available for every non-primary root. It keeps the folder, branch, and pull requests, and passive detection does not add the same path again until the agent reports it.

When the repository defines a dev script, the desktop header shows a dev server control. Starting it runs the script in the task workspace, opens the browser preview, and opens a read-only **Dev Server** panel with the script's output. While the script runs, the same control becomes **Stop dev server preview** and terminates the process and its children. Kandev also stops a running dev script when its task is archived or deleted, so a preview cannot outlive the task that started it. A script that detaches itself from Kandev, for example by daemonizing or calling `setsid`, escapes that cleanup and must be stopped by hand.

Structured shell-command activity keeps the command, working directory, status, and output size in the chat row. Expand **Output** to fetch the transcript; Kandev continues refreshing an open, running command and stops when it reaches a terminal state. The disclosure separates standard output and errors, reports truncation and the exit code when known, and offers **Retry** when the transcript request fails. Historical command transcripts are loaded only when opened, which keeps long conversations responsive without discarding the stored output.

Large generic tool arguments or results can be shortened in Kandev history.
Their JSON includes `truncated: true` and a bounded `preview`; the agent still
receives its original tool result and continues running. Kandev does not retain
the omitted data for download.

For foreground ACP commands, consecutive output-only updates are grouped into
periodic snapshots, normally no more frequently than once every 250 ms while
delivery is available. Ordered boundaries can flush sooner.
The first output and final result remain immediate. With delivery protocol v2,
Kandev saves incremental changes and bounded checkpoints instead of repeatedly
saving the accumulated tail. This also bounds repeated output writes for slow,
hours-long commands after the retained tail fills. Each supported output field
keeps up to 256 KiB of UTF-8 text; truncation and authoritative final results keep
their existing meaning. Command state changes, conversation text and committed
replay records keep their normal ordering.

An already-running v1 runtime remains supported and continues saving full
snapshots until it is safely replaced through normal session handling. Its
storage cost does not gain the v2 bound merely because the backend was upgraded.
See [incremental shell delivery](operations.md#incremental-shell-delivery) for
upgrade and recovery limits.

The ring in the chat-input toolbar shows the active session's context-window use
when the agent reports a trustworthy window size. Open it to see used and total
tokens. On narrow phones, the ring can surround the **More actions** button.
Open **More actions** and tap the context percentage to see the details.
On desktop, the hover also shows
a session compaction count inferred from drops in used tokens. Copilot ACP
sessions, which can mix parent and subagent usage, are excluded from that
inference. On a supported Copilot runtime, new increments instead use successful
parent compaction events with an explicit applied outcome. Child and subagent
events do not add to the parent total. Older runtimes and retained agentctl
processes without this collection show **Unavailable** and keep their previous
totals. A zero count on an unavailable runtime does not prove that no compaction
occurred. If evidence was omitted or lost, the row shows **Partial** for the rest
of the session. Later events do not repair the missing history. Historical
estimated increments remain in the total, and Kandev does not relabel them as
confirmed native events or backfill old compactions. Missing samples or provider
resets can make eligible inferred counts approximate. Existing sessions keep
their previously inferred totals because Kandev cannot attribute old increments.
For account-wide
provider usage, install the [Provider Usage
plugin](https://github.com/kdlbs/kandev-plugin-provider-usage), which adds a
provider pill to the session top bar and can add a compact display to the global
status surface. That surface is off by default and follows the portable **Show
status bar** preference under **Settings > Preferences > Appearance > Status Bar**;
saving applies without a restart. The session top-bar pill remains available on
its own when the preference is off. When it is on, the plugin can also appear in
the desktop/tablet bottom bar or phone Status drawer. Configure the plugin under **Settings > Plugins >
Provider Usage**. Kandev hides the context ring rather than presenting
impossible data when reported use exceeds the reported window.

In phone task chat, open the menu in the task header and select **Usage**
under **Task actions** to see recorded tokens and costs for the active session.
The menu keeps **Usage** available when the session has a recorded coverage gap,
even if it has no recorded usage row.
If an ended turn or a counter gap left usage unrecorded, the session total says
some usage may be missing. The note remains after reload on desktop and phone.

For workspace token and cost totals, open **Stats > Token usage**.
Its [retained accounting](usage-history.md) combines accepted native usage and external collector observations.
Task archive, task or session deletion, and transcript or payload cleanup preserve that accounting.

Usage details distinguish model provider, agent client, token and cost sources, and captured user attribution.
Unknown and mixed users remain explicit after a conversation disappears.
The guide explains source coverage, reported or estimated costs, calendar limits, and saved values during a rebuild.

## Render math in Markdown

Shared Markdown reading surfaces render common LaTeX formulas with KaTeX. Use
single dollar signs for inline math and double dollar signs for a display
formula:

```markdown
Energy: $E = mc^2$

$$
\frac{a}{b}
$$
```

A standalone display can also use one line, such as `$$a^2 + b^2 = c^2$$`.
Currency amounts keep their Markdown formatting, including when a formula
follows in the same paragraph:

```markdown
That leaves **$123.45**, or about **$67/day**. Formula: $E = mc^2$.
```

Escape a dollar sign with a backslash when you need to force it to stay literal,
such as `\$100`. Text such as `$100 and $200` also remains plain text.

Formulas use the existing chat or file-preview reading area. Wide display
formulas scroll inside their own region on a phone, so the page keeps its
normal width. This rendering applies to agent chat, Markdown file previews,
task documents and plans, comments, pull-request and work-item descriptions,
release notes, changelog entries, walkthroughs, findings, and queued messages.

## Control chat animations

Open **Settings > Preferences > Appearance** and change **Chat animations**.
The setting is on by default and controls incoming text, new chat items, and
smooth scrolling on this device. Choose **Save changes** to keep the choice
across reloads, or **Reset** to discard the preview.

Your device's reduced-motion preference disables these effects even when the
switch is on. Turning chat animations off keeps content visible immediately
and leaves the session's auto-scroll preference unchanged. Scroll up to read
history without being pulled back by incoming content. Rich-output chart
animations have their own Appearance setting.

The device preference also makes Kandev's grid, rotating, and pulsing status
indicators static. Their labels and status updates remain visible. Changes to
the preference apply while the page is open; no reload is needed.

Select **Jump to latest** above the composer to return to the newest message,
including agent replies. The action appears only when newer content is below
the transcript. It does not change the session's auto-scroll preference.

## Inspect changes

Open **+ > Changes** on desktop. A repository-less task has no Git state, so Kandev closes this panel automatically.

Symbolic links have a link icon beside their filename in workspace **Staged**
and **Unstaged** rows, including untracked links. Opening a readable link shows
**Symlink** beside its path in the file editor. These indicators are also visible
on phones. In **Files**, symbolic links use a link icon in place of the usual
file or folder icon. Each Changes row identifies the entry in that change layer; a deleted
link keeps its marker. Opening and saving files follows the existing behavior.

For tasks with multiple repositories, select a repository name to collapse
or expand its files and history. Linked pull requests stay visible in the
heading. Select a PR number to open it on the provider.

- **Staged** shows changes selected for the next commit. On phones, use
  **Show more actions** to choose **Unstage file** for a single entry or
  **Unstage all** beside **Commit** when several files are staged.
- **Unstaged** shows working-tree edits. If you edit a staged file again,
  select it in either group to see that part of the diff.
- **PR Changes** shows the linked pull-request comparison.
- **Commits** shows branch history. It starts collapsed for repositories
  with local edits.

Focus a Changes row control. Press Arrow Up or Arrow Down to move between rows.
Press Home to move to the first row. Press End to move to the last row.
On an inline commit file row, press Enter or Space to open its diff.

Select the search icon in the Changes header to filter Unstaged, Staged, PR
Changes, and loaded commit files by path. Section counts keep their complete
totals, and closing the search restores the full tree. Section-level actions
still use the complete collection: **Stage all** stages hidden files too, and
committing with stage-all enabled includes them.

From this panel you can stage or unstage files, discard working-tree changes, commit, amend, reset or revert commits, pull, rebase, merge, push, force-push, rename the task branch, choose a base branch, and create or open a pull request or merge request. Operations apply to the selected repository. Discarding a file is permanent, and history-changing operations can lose work or invalidate review; read [Git operations](git-operations.md) before using them.

Kandev lists changed files before it finishes loading their diffs. Select a listed file to open its diff while it loads; the panel fills in the details automatically, without another file edit. If the diff cannot be loaded, Kandev shows **Diff is unavailable**.

While the first status check runs, the panel shows **Checking changed files...** and waits before showing an empty state. If status cannot be refreshed, select **Retry**; when earlier status exists, Kandev keeps those rows and shows **Refresh failed. Showing last observed changes.** The clean empty state appears only after a complete status check finds no changed files; pull-request changes and commits remain available when workspace status fails.

On phones and touch devices, working-tree rows give filenames the main space.
In the phone tree, a section with one file shows its folder below the section
label and its filename alongside. Tap the label to collapse or expand the
section. Tap a filename to open its diff, or tap **Show more actions** to
stage or unstage, edit, or discard that file. The menu shows the full path, and
discarding still requires confirmation. In list view, the folder appears below
the filename; long filenames wrap.

In **Commits**, each row starts collapsed. Select a row to inspect its files
inline; the saved flat or tree Changes layout applies to this list. Select
the icon labeled **Open commit** to open the historical commit detail. Its flat file index can
be collapsed independently of the file sections, and selecting an index entry
opens that file's diff. Use **Copy identifier** beside the short identifier in the commit detail to copy the full identifier. These controls also work on phones.

Changes-panel Git operations use Kandev's control path, not the agent's shell. They can work when a restricted agent mode blocks shell writes to Git metadata. If the error says that `.git/index.lock` already exists or is held, stop other Git operations and inspect the lock before retrying. Remove a stale lock only after you confirm that no Git process owns it. The Changes panel uses the same worktree, so it does not bypass an active lock. If the agent cannot create `.git/index.lock` because of its permission mode, use the Changes panel. Read [Git operations](git-operations.md#prerequisites-and-trust-boundary) before you change the agent mode.

For a linked fork pull request, the Changes header shows the exact comparison target, such as
`upstream/widget:main`. Kandev keeps this target separate from `origin`, the checked-out branch,
and the push remote. Desktop hover details and the mobile touch drawer show the same target.

If Kandev cannot materialize that exact target, the Changes panel shows a comparison warning and
hides numeric diff, commit, and ahead/behind totals. It does not use a same-named `origin` branch as
a substitute. Check the executor's Git access and refresh the session after the target becomes
available.

### Open a file in its external repository

When Kandev has unambiguous repository context, file toolbars in Changes, Review, built-in viewers and editors, and their mobile layouts show **Open file in GitHub** or **Open file in GitLab**. The action opens the provider page in a new browser tab. GitLab links support both `gitlab.com` and configured self-managed hosts.

The link uses the published source branch from a linked pull or merge request for that repository when available. For a merged GitHub pull request, Kandev uses its saved head commit so the link survives source-branch deletion and opens the reviewed task snapshot. Without a saved revision, the link falls back to the task repository's base branch. Added or untracked files require a published branch or saved head commit. Deleted files open their base-branch version, while renamed files open the new path at the published revision or the previous path on the base branch.

Kandev hides the action instead of guessing when a repository is local-only, unsupported, incompletely configured, or ambiguous. If a colleague cannot open the resulting page, check their permissions on the external repository; opening a link does not change provider access.

## Review a diff

Select **Review** in the Changes header. Kandev builds a repository-aware file list by merging available uncommitted, cumulative committed, and linked-PR files. Initialized direct and nested Git submodules appear under their task-workspace scopes, so a submodule's `README.md` remains distinct from the parent repository's `README.md`. When a path occurs in more than one source within the same repository, the uncommitted version wins deduplication.

Review compares each submodule with the gitlink commit recorded by its parent and marks the submodule boundaries in the file hierarchy and diff headers. If a declared submodule is unavailable or uninitialized, Kandev keeps the parent's gitlink change visible instead of hiding the only available evidence. Pull requests for submodule repositories remain separate repository workflows; Review does not create or coordinate them.

When a task has multiple linked pull requests, use the PR selector in the Changes diff header or Review toolbar to inspect one PR revision at a time. The selection is scoped to that task for the current app session. Switching PRs replaces only the remote PR contribution; uncommitted and committed sources keep their normal precedence. Selecting a file from a specific PR row opens that exact PR revision, even when a sibling PR changes the same path.

When several pull requests are linked to a task, hover the PR control in the desktop top bar or tap the PR status chip on mobile to open the tabbed CI surface. Right-click the top-bar PR control on desktop to open **Edit** and remove a selected association. Each PR tab also has a **Remove from task** button. Removing a tab only detaches that Kandev task association; it does not close or modify the GitHub pull request, its branch or commits, the task repositories, or sibling PR associations. Explicitly linking that PR again restores the association.

For GitHub pull requests, select **Open PR** in the status header to open the selected pull request on GitHub. The header stays visible while check results load or refresh. Scroll the details below it to reach reviews, automation, and merge controls. The phone status drawer keeps the same action visible above its scrolling details.

Task rows and Kanban cards also let you remove an association. Open the menu, select **Edit**, then select `Remove owner/repo #number from task`. On a phone, open row actions or the card dots, then make the same selections. This action removes only that association. It does not change the GitHub pull request, its branch, or commits.

An automatic-merge error shows **Retry** in the selected PR tab on desktop and mobile. This action requests one new evaluation for that pull request. Kandev applies all current readiness rules before it sends another merge request. Other automation and state-loading errors show **Refresh**. Refresh loads the current state and does not authorize a merge.

<DocsVideo
  webm="./media/feature-guides/diff-line-feedback.webm"
  mp4="./media/feature-guides/diff-line-feedback.mp4"
  poster="./media/feature-guides/diff-line-feedback.webp"
  title="Send line-level change feedback"
  caption="A changed line is selected, reviewed, and sent back to the agent as precise feedback."
/>

During review you can:

- filter files and switch between unified and split diffs;
- enable word wrap, copy a diff, expand unchanged lines, or preview Markdown;
- open a file in the workbench editor or an external editor;
- mark files reviewed;
- discard a file or revert a supported diff block after confirmation;
- attach a pending comment to a changed line.

Reviewed state is stored per session. Kandev also stores the diff hash: if the file changes after you review it, the file becomes stale and unreviewed. By default, manually scrolling past a file marks it reviewed; file-selection jumps in Review do not. Clear a reviewed checkbox to leave that file unreviewed at your current reading position. Scrolling back to the file and then past it again marks it reviewed again. Use the review toolbar to disable **Auto-mark reviewed on scroll**. Review does not embed walkthrough steps in its diff list; follow a saved walkthrough from its launcher and file editor.

**Whole-file feedback:** Select **Comment on file** in a file header, or in its file actions menu on a phone. Add feedback without selecting lines, including for deleted, renamed, or non-text files. Saved comments appear above the diff, where you can edit or delete them. File comments join line comments in **Fix comments** and the chat composer.

Pending line and file comments are scoped to the current review session but persist only in that browser's `sessionStorage`; they are not synced to the backend or another browser. Select **Fix comments** to send the accumulated file, line, source, and comment context to the agent. If the agent is busy, normal session queuing applies.

While delivery is pending, **Fix comments** is disabled and your notes remain available. After acknowledgement, Kandev removes only unchanged submitted notes and closes Review if no pending review notes remain. Notes you edit or add while waiting stay available for your next send.

If sending fails or the connection is unavailable, Kandev shows an error and preserves your notes so you can retry. A connection error or timeout can leave delivery uncertain; Kandev does not resend automatically. Inspect the conversation before resending to see whether your feedback already arrived.

You can still close Review while waiting. Reopen the current diff before sending old feedback: a valid line number can still refer to different code after a rewrite.

## Generate a walkthrough

Select **Walkthrough** from Changes or Review. Kandev sends the built-in `changes-walkthrough` prompt to the active session. If the agent is actively generating, the request queues in submission order; if it is settled, it starts a new turn immediately even when detached background jobs remain. The agent must have task MCP and must call `show_walkthrough_kandev` with an ordered list of file and line anchors.

<DocsVideo
  webm="./media/feature-guides/code-walkthrough.webm"
  mp4="./media/feature-guides/code-walkthrough.mp4"
  poster="./media/feature-guides/code-walkthrough.webp"
  title="Follow a code walkthrough"
  caption="A guided walkthrough moves from an explanation to the exact file and lines it describes."
/>

The walkthrough shows when the agent last published it, using your selected language and local time. Hover over the timestamp to see its timezone. Publishing a replacement updates this timestamp.

When the agent publishes the walkthrough:

1. Open the fixed walkthrough launcher.
2. Use **Previous** and **Next**, or choose a step from the step picker. Each option shows its comment count.
3. Kandev opens and highlights the referenced file range. On mobile, the explanation appears in a bottom sheet.
4. Select **Comment** to open the composer. **Add** saves pending feedback. **Run** sends the explanation, anchor, and feedback to the active agent.
5. Close the walkthrough to keep it, or select **Discard** and confirm to delete it.

Pending and submitted comments appear beneath their step. **Submitted** means
Kandev accepted the comment for delivery or queueing, not that the agent finished
processing it. Submitted comments stay visible and do not enter pending context again.

Drafts stay with their step when you navigate, select **Cancel**, or close and
reopen the walkthrough. Reloading can clear unsaved drafts.

Saved comments have these limits:

- They survive reloads in the same browser tab and active session.
- They are not shared across sessions or devices.
- A replacement walkthrough does not inherit comments from an older revision.

The walkthrough window fits its content. Long steps scroll within the window,
while comment actions and navigation stay visible. The step picker uses the
shared styled dropdown on desktop and a bottom sheet on mobile.

A task stores one walkthrough. Publishing another replaces the current one. Kandev validates that each step has text, a file, and a positive line range, but it does not verify that the file exists or that the explanation matches current code. Anchors can drift as files change, and a PR-only file may be available only in the review diff. A walkthrough is an explanation, not test or review evidence.

## Commit and open a change request

The commit dialog commits staged changes by default. Enter a title and optional body. **Stage all changes before committing** is off by default; enable it only after checking every unstaged file. Utility agents can propose commit text, but you remain responsible for the result.

If a commit fails, the dialog keeps your title, body, repository and Stage all choice for correction and retry. You can dismiss and reopen it for the same repository without losing that draft. A successful commit clears the submitted draft; edits made while it was pending remain available. Drafts are local to the current session and environment and do not survive reloads. In a multi-repository commit, completed Git writes remain completed even if another repository fails.

The creation dialog requires a title, defaults it from the task title, accepts an optional body, and creates a draft by default. Kandev first runs `git push --set-upstream origin HEAD`, then selects the provider from the repository's `origin`:

- GitHub uses `gh pr create` and requires an installed, authenticated GitHub CLI.
- GitLab uses `glab mr create` when available or the matching workspace connection's token through GitLab REST. It supports `gitlab.com` and configured self-managed HTTPS or SSH remotes, resolves an omitted target from the project default, and attempts to link the resulting MR back to the task repository.
- Plugin-owned providers, such as Bitbucket and Azure DevOps, create pull requests through their plugin after Kandev pushes the branch.
- Other Git hosts do not have a built-in creation path. Use that host's tooling from the terminal.

GitHub has the complete in-app PR review path. A linked PR detail panel shows checks, reviews, comments, conflicts, and merge readiness. It can add PR feedback to agent context, submit an approval when allowed, ask an agent to address conflicts, and merge using a method allowed by the repository. On an open PR, use the reviews list to re-request a reviewer whose review was dismissed. On a phone, choose **Views > Review** from the task header to reach the same PR detail. GitHub permissions and repository policy remain authoritative; merge is enabled only when required checks, review state, and mergeability are ready.

### Add an optional changelog entry

Open **Changelog** in the selected GitHub PR. On a phone, open **Review** first.
Write one line of up to 280 characters. For a new feature, tell readers what
they can now do and where to do it. For example, “You can now use Kandev in
French by choosing Français in Settings > Preferences > Appearance.”

Use **Warning** to explain a risk, such as a possible slowdown. Use
**Breaking change** to explain what stops working and what users must do.
Include any security risks, data loss, or limits on who can use the feature.

You can add a public GitHub-hosted screenshot or GIF with alternative text.
Use a commit-pinned raw image URL or a GitHub attachment URL. **Save to PR**
commits the entry to the PR branch with your personal GitHub connection.
If the branch changes or GitHub cannot confirm the save, refresh and check
your draft before you try again.

You can also commit a file named `.changelog/pr-<number>.json` with Git.
Use the PR number in the base repository, including when you work in a fork.

```json
{
  "schemaVersion": 2,
  "summary": "Large previews may take longer to open.",
  "category": "warning"
}
```

Omit `category` for an ordinary entry. Omit the file when the PR has no
user-facing entry. Repository maintainers can enable the pane by committing
`.github/pr-changelog` with the value `1` to the default branch. In Kandev's
repository, the trusted PR check validates entries when the marker is present
in the PR's base commit. Other repositories must configure their own PR check.

### GitHub PR automation

<details>
<summary>GitHub PR automation controls</summary>

The PR panel has two action controls:

- **Auto-fix CI and address comments** waits for a check run to finish, then sends newly failed checks or review comments to the agent. It refreshes about once a minute, coalesces queued updates, and stops after 10 repair rounds for that PR. Disable and re-enable it after manual review to reset the limit.
- **Auto-merge when ready** merges only after CI, required reviews, and mergeability are all ready.

Auto-fix also sends one repair round for an ordinary merge conflict or an actionable merge-queue removal after the PR checks settle. It snapshots each feedback state, so the same conflict, check, comment, or removal does not create duplicate rounds. A resolved conflict clears its checkpoint without using a round, while an unknown mergeability state keeps the prior checkpoint. A retained queue removal starts repair only when durable evidence from an attempted or adopted queue entry matches the current pull-request head. If that provenance is unavailable, Kandev fails closed without using a round. Updating an already queued message does not use another round, and the 10-round limit still applies.

Kandev keeps a queued or running auto-fix attempt separate from its feedback checkpoint. If a turn ends without a recorded outcome, Kandev can send the same settled snapshot again, and that retry uses another round. After an `action_taken` outcome, Kandev waits for provider progress before retrying. A `non_actionable` or `blocked` outcome acknowledges unchanged feedback and does not retry it.

Open **PR events** for three notification controls:

- **Your review is requested** wakes the agent for any new request, including re-review after changes.
- **PR merged** and **PR closed without merging** independently wake the agent when review work ends.

Lifecycle messages only report the observed event and canonical PR URL; the task workflow and agent context decide what to do next. The repair prompt comes from the built-in `ci-auto-fix` saved prompt and can be overridden for the task. These controls currently operate on GitHub-linked PRs, require the GitHub integration and repository permissions, and do not bypass provider policy. Azure PR creation returns a URL but does not supply the same linked checks, review, or automation panel. See [Integrations](integrations.md).

When a task has more than one linked PR, each PR's tab in the automation popover controls that PR only. Enabling auto-fix or a review notification for one linked PR does not turn it on for the task's other linked PRs. The saved auto-fix prompt override is the one exception: it applies to every linked PR.

</details>

### GitLab MR automation

The GitLab MR topbar control has an **Automation** group with the same two action controls as GitHub's:

- **Auto-fix CI and address comments** sends the agent a new or changed failing pipeline job or unresolved discussion note once the pipeline settles, and stops after 10 repair rounds for that MR. Disable and re-enable it to reset the limit.
- **Auto-merge when ready** merges only after the pipeline passes, unresolved discussions are cleared, and GitLab's own merge-readiness check agrees.

Below that, open **Review follow-up** for the same three notification switches GitHub uses. Every switch above belongs to one merge request: a task with several linked MRs shows an **Automation** group per MR, each labelled with its MR number, and turning a switch on for one leaves the others alone.

- **Your review is requested** wakes the agent when the workspace's connected GitLab account is newly added as a reviewer on the MR. Staying assigned across MR updates does not re-fire it; being removed and re-added (for example, for a re-review after changes) does.
- **MR merged** and **MR closed without merging** independently wake the agent when review work ends.

Lifecycle messages only report the observed event and canonical MR URL, and Kandev delivers them through the same task-session queue as GitHub's. The repair prompt comes from the built-in `mr-auto-fix` saved prompt and can be overridden for the task. Hovering the MR control in the desktop top bar (a single linked MR only) opens a preview with the pipeline pass rate, approval status, and unresolved-discussion count without opening the dropdown; touch surfaces skip the preview and tap straight to the dropdown. A linked MR also shows a status badge on the task's Kanban card, next to any linked pull-request badge. See [Integrations](integrations.md#gitlab).

> **Confidentiality:** redaction is heuristic, a secret Gist is accessible to anyone with its URL, and the snapshot is rendered through a third-party service. Inspect the preview and do not share material that must remain private.

<details>
<summary>Share a session externally</summary>

## Share a session

On a phone, open the menu in the task header and select **Share** under
**Task actions**. On desktop, right-click the session tab and select **Share**.
Review the preview before you publish.

Sharing is disabled only while the session is `CREATED` or `STARTING`; `RUNNING`, `IDLE`, `WAITING_FOR_INPUT`, `COMPLETED`, `FAILED`, and `CANCELLED` sessions can be shared. A running snapshot can become stale immediately.

Kandev creates a preview, applies heuristic redaction, and publishes the snapshot as a secret GitHub Gist after you confirm. GitHub authentication with Gist permission is required. The maximum snapshot size is 10 MiB. The returned viewing URL uses `gist.githack.com` to render the Gist through a third-party, Cloudflare-backed CDN and shows an anti-phishing interstitial on first visit. Publishing therefore exposes the snapshot not only to anyone with the unlisted URL but also to that rendering service.

Inspect the full preview before publishing. Redaction covers common API-key patterns, environment-style secrets, command arguments, and absolute workspace paths, including matching values in the task title and session agent, model, and executor metadata. It cannot recognize every credential or proprietary value. Published snapshots remain frozen; later redaction changes apply only to new previews and publications. A secret Gist is unlisted, not access-controlled: anyone with the URL can view it. Do not share material that must remain confidential.

Use the same dialog to revoke a share. Revocation deletes the Gist and records it as revoked in Kandev.

</details>

## Completion checklist

Before moving a task to done:

1. Inspect unstaged, staged, committed, and PR changes for every repository.
2. Check untracked files and confirm the branch and comparison base.
3. Run the repository's required tests, lint, build, or validation commands in the task environment.
4. Resolve or explicitly defer review comments and stale files.
5. Review generated commit, PR, summary, and walkthrough text.
6. Check linked CI and provider review requirements.
7. Keep required human approval outside the agent loop.

## Troubleshooting

- **New Agent has no profiles:** create a profile compatible with the task executor. A profile for another executor is intentionally hidden.
- **Summary or generated text fails:** configure the corresponding utility agent with an enabled ACP profile in **Settings > Utility Agents**. Repair any stale or disabled profile binding before retrying.
- **Resume fails:** start fresh when the executor no longer has resumable session state, then supply a summary or copy the relevant context.
- **Delivery outcome is uncertain:** use **Retry connection** on the session card. It reconnects to the accepted work and does not send the prompt again. A Stop request can remain unconfirmed while the original process is unreachable, so wait for Kandev to receive terminal evidence before sending the same work again.
- **A peer message never arrives:** check the target session state and ID. Running sessions queue messages; failed or cancelled sessions reject them. Expand the queue chip and check Auto-run: turn it ON for normal FIFO processing, use a row's Send Now for targeted priority, or remove stale work. For a full queue, remove or clear pending rows before retrying; an admin can also review the install-wide limit under **Settings > Preferences > Task Behavior > Runtime**.
- **Changes is empty:** select the correct repository and comparison, then confirm the agent wrote inside the materialized task path.
- **Review marks became stale:** the underlying diff changed. Re-review the new hash before marking the file complete.
- **Walkthrough does not appear:** confirm an active task-MCP session exists and that the saved `changes-walkthrough` prompt was not removed or made invalid.
- **PR creation fails before opening a PR:** fix push authentication, install or authenticate the provider CLI, and verify the remote host is supported.
- **GitHub automation does nothing:** confirm the PR is linked, automation is enabled, a session is available, checks have finished, and the 10-round cap has not been reached.
- **Share is unavailable:** wait until the session leaves `CREATED`/`STARTING` and configure GitHub Gist access. CLI-passthrough conversations do not have the structured snapshot used by this feature.

Related: [Use Kandev](use-kandev.md), [Tasks and workflows](tasks-and-workflows.md), [Coordination](coordination.md), and [Developer tools](developer-tools.md).

## Agent tab close behavior

On desktop, the X on a deletable Agent tab deletes the session after confirmation by default. In **Settings > Preferences > Task Behavior > Conversation**, choose **Hide panel** when the X should only remove that panel. The conversation remains available from **+ > Agents**, where selecting it reopens the panel.

Hidden panels remain hidden when you reload the same browser tab. They are local to that browser tab and task environment. Mobile Sessions controls continue to use the existing Delete action.

### Resume cannot stop the previous runtime

If Resume says the previous runtime could not be stopped, check the task executor's connectivity, then retry **Resume** in the same session. Kandev keeps the runtime registration until it can confirm cleanup, so this error does not mean another session started or that the previous runtime is definitely stopped.

The recovery card shows the cause and keeps technical details collapsed. The explanation remains after reloading. **Start fresh** is not a connectivity repair and can encounter the same unavailable executor.
