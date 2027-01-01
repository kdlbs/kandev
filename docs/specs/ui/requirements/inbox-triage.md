---
status: active
system: ui
created: 2026-12-31
owners:
  - kandev
---

# Inbox Triage Requirements

## Overview

The Inbox lists some of the work that waits for a person, in separate sections
and tabs. Permission requests, held recoveries, and questions an agent moved
past are missing, and failed tasks are outside the count. This capability makes
Needs you one short list of everything that waits for the operator, lets the
operator act from the row, and adds a separate list of finished work.

UI owns this contract because the outcome is one destination, one count, and one
set of row actions. The owning systems keep the meaning of a question,
permission, recovery, failure, and pull request reason. The rollout default
belongs to [platform](../../platform/requirements/runtime-control-rollout.md).

## Terminology

- **Item:** One entry in the Inbox: a question bundle, permission request, held
  recovery, unanswered question, failed task, or pull request task.
- **Blocking item:** An item that holds an agent: a question bundle, permission
  request, or held recovery.
- **Waiting item:** An unanswered question, failed task, or pull request task.
- **Simple question:** A bundle with exactly one question, one to four text
  options, and no images.
- **Revision:** The evidence that made an item appear. A new failure, a new
  commit, or a different set of pull request reasons is a new revision.
- **Update:** A task whose agent finished and whose result the operator has not
  opened.

## Requirements

### REQ-UI-INBOX-TRIAGE-001: One compact list

**Intent:** Let the operator see what to do first without reading empty sections.

#### Acceptance criteria

- **AC-UI-INBOX-TRIAGE-001.1:** Needs you shall show items as compact rows in one
  centred column, in two groups: Blocking an agent, then Waiting on you. A group
  without items shall not appear.
- **AC-UI-INBOX-TRIAGE-001.2:** Blocking items shall be ordered oldest first
  across all their types. Waiting items shall be ordered pull requests, failed
  tasks, then unanswered questions, and shall keep the order each type already
  defines. Equal instants shall have a stable order.
- **AC-UI-INBOX-TRIAGE-001.3:** Each row shall show what is needed, the task it
  belongs to, its type, and its age where the source has a stable start time. A
  pull request row shall show its reasons and shall show no age.
- **AC-UI-INBOX-TRIAGE-001.4:** A simple question shall show its options as
  buttons in the collapsed row, with equal emphasis. Selecting one shall resolve
  the question once, as the full question panel does. Where custom text is
  allowed, the row shall also offer to write an answer. Every other question
  shall open the full panel in the row.
- **AC-UI-INBOX-TRIAGE-001.5:** The Inbox tabs shall be Needs you, Updates,
  Snoozed, and History, in that order. There shall be no Failed tab. A saved link
  to the Failed tab, or an unknown tab, shall open Needs you.
- **AC-UI-INBOX-TRIAGE-001.6:** A phone shall offer the same items and actions
  without horizontal scrolling. The main action shall be visible in the row, and
  every other action shall be in the row menu.
- **AC-UI-INBOX-TRIAGE-001.7:** When there is nothing in Needs you and every
  source was read, the Inbox shall say so in one line and shall say when snoozed
  items exist. It shall not say so while a source is unavailable or while pull
  request status is unknown.

### REQ-UI-INBOX-TRIAGE-002: Every kind of waiting work

**Intent:** Make the count and the list complete enough to trust.

#### Acceptance criteria

- **AC-UI-INBOX-TRIAGE-002.1:** Needs you shall list the active workspace's
  answerable question bundles, open permission requests, held recoveries,
  unanswered questions, failed tasks, and tasks with actionable pull requests.
  Each item shall appear while its owning system considers it open.
- **AC-UI-INBOX-TRIAGE-002.2:** Archived tasks shall contribute no items. A task
  with a visible blocking item shall not also appear as a failed task.
- **AC-UI-INBOX-TRIAGE-002.3:** The Inbox count shall equal the number of rows in
  Needs you, before and after the Inbox is opened. Updates, snoozed items, and
  history shall not be counted. A bounded result shall show a plus sign after its
  count. The sidebar and tab counts shall carry no warning marker, and a count of
  zero shall not be shown.
- **AC-UI-INBOX-TRIAGE-002.4:** If one source cannot be read, then the Inbox shall
  name that source in its list and keep the other items usable. Recovery of the
  source shall clear only its own notice. Pull request status that is unknown, or
  older only because of the normal refresh interval, shall show no notice.
- **AC-UI-INBOX-TRIAGE-002.5:** The operator shall be able to answer a permission
  request in its row with the choices the agent offered. If the request was
  already answered or ended, the row shall disappear without an error. If the
  answer cannot be delivered, the row shall stay and offer a retry.
- **AC-UI-INBOX-TRIAGE-002.6:** The operator shall be able to answer or close an
  unanswered question from its row under the
  [unanswered question contract](../../tasks/requirements/clarification-unanswered-inbox.md),
  including its choice of session.
- **AC-UI-INBOX-TRIAGE-002.7:** A held recovery row shall state why the agent is
  held and open its task. The recovery decision shall stay in the task.
- **AC-UI-INBOX-TRIAGE-002.8:** An item that is resolved anywhere shall leave the
  list and the count without a reload. An operator shall see and act on items only
  within the access the owning system already requires.

### REQ-UI-INBOX-TRIAGE-003: Snooze and dismiss

**Intent:** Let the operator postpone any item without losing it.

#### Acceptance criteria

- **AC-UI-INBOX-TRIAGE-003.1:** Every Needs you item with a stable revision
  shall offer snooze for 1 hour, 4 hours, or 24 hours. Snoozing shall remove the
  item from the operator's list and count, and shall not change the item for
  anyone else. A pull request item without a stable revision shall not offer
  snooze and shall disclose that its source result is incomplete.
- **AC-UI-INBOX-TRIAGE-003.2:** A snoozed item shall return when the time ends, or
  earlier when its revision changes, if it is still open. It shall return without
  a reload, also when the Inbox was never opened.
- **AC-UI-INBOX-TRIAGE-003.3:** Questions and failed tasks shall also offer
  dismiss. A dismissed failed task shall return only when it fails again.
- **AC-UI-INBOX-TRIAGE-003.4:** The Snoozed tab shall list every open item the
  operator snoozed or dismissed, with the time a snooze ends, and shall offer
  restore for each. Its count shall equal its complete list.
- **AC-UI-INBOX-TRIAGE-003.5:** If snooze, dismiss, or restore fails, then the item
  shall return to its previous place with an error. Repeating an action shall
  change nothing further.
- **AC-UI-INBOX-TRIAGE-003.6:** Existing snoozed and dismissed questions shall
  keep their state after an upgrade.

### REQ-UI-INBOX-TRIAGE-004: Act from the list

**Intent:** Clear routine work without opening each task.

#### Acceptance criteria

- **AC-UI-INBOX-TRIAGE-004.1:** A pull request task shall offer Ask agent to fix
  when a current reason is a merge conflict, failed checks, unresolved threads, or
  requested changes, and the task has a session that accepts messages. Other
  reasons alone shall not offer it.
- **AC-UI-INBOX-TRIAGE-004.2:** Selecting Ask agent to fix shall send one visible
  message to the task's primary session. The message shall name each affected pull
  request and its fixable reasons. Repeated selection while it is being sent, or a
  retry after an uncertain result, shall not send a second message.
- **AC-UI-INBOX-TRIAGE-004.3:** If the message is not accepted, then the row shall
  stay, show the failure, and offer a retry. After acceptance, the row shall say
  the agent was asked until the reasons or the task's activity change.
- **AC-UI-INBOX-TRIAGE-004.4:** With a keyboard, the operator shall be able to
  move between rows, run the main action, open the task, and snooze. These keys
  shall have no effect while the operator types or a dialog or menu is open.
- **AC-UI-INBOX-TRIAGE-004.5:** When the focused row leaves the list, focus shall
  move to the next row, or to the previous row at the end of the list.

### REQ-UI-INBOX-TRIAGE-005: Updates

**Intent:** Show finished work once, apart from work that needs a decision.

#### Acceptance criteria

- **AC-UI-INBOX-TRIAGE-005.1:** Updates shall list tasks in the active workspace
  whose agent finished within the last 14 days and whose latest result is unread,
  newest first. Archived tasks, Quick Chats, tasks with a starting or running
  agent, and tasks with an item in Needs you shall be excluded.
- **AC-UI-INBOX-TRIAGE-005.2:** Opening the task's conversation shall mark its
  update read, also when the unread divider and the unread dot are both off. Those
  settings shall keep controlling only what the task shows.
- **AC-UI-INBOX-TRIAGE-005.3:** The operator shall be able to mark one update or
  all listed updates read. A result that arrives after the list was read shall
  stay unread.
- **AC-UI-INBOX-TRIAGE-005.4:** Updates shall show its own count on its tab. If the
  list cannot be read, the tab shall show an error with a retry and no count, and
  Needs you shall be unaffected.

## Relation to earlier Inbox contracts

This contract owns the list layout, tabs, count, item types, snooze, and row
actions. [Needs-you Inbox](needs-you-inbox.md) keeps question eligibility and
answering. [Failed tasks](inbox-failed.md) keeps failure eligibility, reason, and
time. [History](inbox-history.md) keeps its list.
[Pull request attention](../../integrations/requirements/inbox-pr-attention.md)
keeps reasons, provider health, and retry.

## Out of scope

- A tool that lets an agent post its own Inbox item.
- Items from several workspaces in one list, and GitLab merge requests.
- Merge, review, or approval of a pull request from the Inbox.
- Per-user read state. Reading a task marks its update read for every operator,
  as the task's unread state already does.
- Push, email, or system notifications.
