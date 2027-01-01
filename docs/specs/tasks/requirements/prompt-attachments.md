---
status: active
system: tasks
created: 2026-08-04
updated: 2026-12-23
owners:
  - Kandev team
---

# Prompt attachments Requirements

## Overview

This document is the migrated task-system source for the capability. The source detail below remains authoritative while the system is migrated into separate requirement and design records.

## Requirements

### REQ-TASKS-PROMPT-ATTACHMENTS-001: Prompt attachments

**Intent:** Preserve the observable task or workflow behavior recorded by the legacy specification.

#### Acceptance criteria

- **AC-TASKS-PROMPT-ATTACHMENTS-001.1:** When a consumer uses this capability, the system shall provide the observable behavior and exclusions documented below.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.2:** When a session launch references
  valid staged attachments, the system shall claim them for the authorized task
  before it starts the agent or creates the prompt turn.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.3:** When a session launch references an
  expired, unauthorized, missing, or conflicting attachment, the system shall
  reject the launch without starting the agent or creating a prompt turn.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.4:** When a task-scoped attachment claim
  reaches a later launch for the same task, the system shall accept that claim
  without weakening cross-task or cross-session isolation.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.5:** When attachment materialization fails
  before the initial prompt reaches the agent, the system shall show a durable
  launch error and shall not present the session as active work.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.6:** When a message carrying claimed
  attachments is delivered into a turn that is already generating, the system
  shall materialize those attachments into the active session before the agent
  receives the message, on the same terms as a message that starts a new turn.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.7:** When materialization fails for a
  message delivered into a generating turn, the system shall surface a durable
  error for that message and shall not deliver an attachment reference whose
  bytes are absent from the session.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.8:** While a newly created task session
  prepares its workspace, its initial message preview shall show the submitted
  text, image previews, and file labels before the agent starts. An attachment-only
  submission shall show its attachments without an empty text bubble.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.9:** Reloading that session during
  preparation, or after preparation fails, shall preserve its initial preview.
  The preview shall not imply successful agent delivery or hide preparation errors.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.10:** When a stored user message becomes
  visible, the transcript shall replace the initial preview without duplicate
  messages or attachments. A different session shall not inherit that preview.
  Unloaded older history shall not cause the preview to reappear.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.11:** Desktop and phone users shall be
  able to open preparation image previews and inspect file labels through the
  existing attachment controls. Preview failures shall not hide prompt text
  or other attachments, and the phone transcript shall remain within the viewport.

- **AC-TASKS-PROMPT-ATTACHMENTS-001.12:** Every editable task-session composer shall upload readable pasted images in its task workspace, including Office, Quick Chat, runs, and passthrough surfaces. The outcome shall not depend on a loaded Kanban board.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.13:** If the workspace is unresolved, the composer shall retain selected files and show a localized explanation. It shall block message and plan-implementation actions until every attachment has a ready upload descriptor. Plain text submission shall remain available without attachments.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.14:** When task or session identity changes, attachments from the previous identity shall not enter the replacement draft. Late results shall not enter it, and completed unclaimed uploads shall be deleted on a best-effort basis. Another selected workspace shall never supply the upload scope.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.15:** Desktop and phone users shall have reachable file selection, preview, retry, and removal controls. Unreadable image clipboard content shall show feedback without changing ordinary text paste. Read-only transcript views shall remain read-only.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.16:** A restored draft attachment without an upload descriptor shall not be sent as inline data. If its bytes can be recovered, the composer shall upload it before use. If they cannot be recovered, the attachment shall remain blocked until the user removes it.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.17:** While any composer attachment lacks a ready upload descriptor, the plan implementation controls shall be disabled and their handlers shall not dispatch an implementation message or advance the workflow. They shall become available when all attachments are ready or removed.

- **AC-TASKS-PROMPT-ATTACHMENTS-001.18:** When a direct or queued message changes
  the model, the selected agent shall receive that message once, including its
  text and all attachments in order with their delivery modes. This applies to
  in-place changes and restarts on every supported executor, including reuse of
  a Kubernetes workload. Text alone and attachments alone remain valid.
  A later ordinary resume shall not replay the message.
- **AC-TASKS-PROMPT-ATTACHMENTS-001.19:** If a model change prevents delivery
  or a required attachment cannot be prepared, the user shall see a delivery
  error and be able to resubmit. The agent shall never receive a partial
  message. A cancelled or superseded attempt shall not send to its successor.

### REQ-TASKS-PROMPT-ATTACHMENTS-002: Initial submission recovery

**Intent:** Preserve the original submission when failed startup requires a fresh agent conversation.

Amendment, 2026-10-06. Delivery: [Fresh-start recovery](../../../plans/fresh-start-recovery/plan.md).
Existing criteria under requirement 001 remain active.

#### Acceptance criteria

- **AC-TASKS-PROMPT-ATTACHMENTS-002.1:** When initial startup fails before submission acceptance, explicit fresh recovery shall deliver the submitted text and every original attachment.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.2:** Recovery shall preserve attachment order, name, kind, and delivery mode without another upload. Attachment-only submissions shall remain valid.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.3:** Reload and backend restart shall preserve recoverable submission data. Recovery shall use the same task, session, and workspace with fresh provider context.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.4:** A missing, invalid, unavailable, or unauthorized original attachment shall block submission delivery. Recovery shall show a safe actionable error and preserve valid siblings.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.5:** Concurrent recovery requests shall deliver one submission per owned attempt. Cancelled or superseded attempts shall not deliver into a successor conversation.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.6:** The recovered transcript shall retain one original submission with its attachments and the original failure history. A preview shall not imply successful delivery.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.7:** Ordinary resume and workspace-only restoration shall not replay the original submission. Recovery shall not collect attachments from later messages or sibling sessions.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.8:** Desktop and phone shall provide the same recovery outcome through their existing controls. Phone users shall retain reachable attachment controls without horizontal overflow.

#### Workflow context clarification (2026-11-08)

Requirement 002 owns the initial submission during recovery, including submissions without attachments.
The [workflow recovery package](../../../plans/fresh-start-workflow-context/plan.md) defines this repair.

- **AC-TASKS-PROMPT-ATTACHMENTS-002.9:** When explicit fresh recovery retries an initial submission, agent input shall include the applicable workflow and step instructions.
  Recovery shall retain normal first-launch ordering, placeholder substitution, replacement rules, and plan mode.
  The same rule shall apply to eligible text-only recovery without a submission receipt.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.10:** Recovery shall compose those instructions once from current trusted configuration.
  Stored hidden conversation content shall not authorize instructions for the replacement agent.
  Recovery shall preserve the original submission and stored conversation without an additional user message.
- **AC-TASKS-PROMPT-ATTACHMENTS-002.11:** When required workflow context cannot be read, recovery shall stop before prompt delivery.
  It shall preserve the pending submission and expose a recoverable error instead of delivering an incomplete prompt.

These criteria retain existing recovery eligibility and acceptance safeguards.
They do not authorize another submission or replay of an accepted conversation.

## Migrated source detail

Decision: [ADR-2026-08-04-file-backed-prompt-attachments](../../../decisions/2026-08-04-file-backed-prompt-attachments.md)

## Why

Users need to give an agent diagnostic bundles, archives, media, and other
working files that are larger than the current 10 MiB picker limit. A 22.8 MiB
diagnostic ZIP is a normal support artifact, and rejecting it forces users to
move files into a workspace manually or strip useful evidence.

## What

- Task creation, subtask creation, new-session prompts, direct chat messages,
  and queued messages accept up to ten attachments.
- One attachment may contain at most 100 MiB (104,857,600 raw bytes), and all
  attachments in one submission may contain at most 100 MiB in aggregate. An
  attachment exactly at either boundary is accepted; one byte above is
  rejected.
- Limits are measured from raw uploaded bytes, not base64 or JSON length. All
  browser and server feedback presents the same limit.
- The browser uploads files before submitting the task or message. It shows
  each attachment's pending, uploading, ready, or failed state and does not
  submit while any attachment is incomplete.
- A failed upload can be retried or removed without losing the prompt text or
  other ready attachments. Removing an unsubmitted attachment releases its
  staged upload on a best-effort basis.
- Ready attachment descriptors survive a same-browser reload while their
  staging records remain valid. The browser does not persist attachment bytes
  in web storage.
- Submitted user messages and queue entries retain attachment name, MIME type,
  raw size, kind, and delivery mode for transcript display and later authorized
  download. They do not retain base64 data or expose host filesystem paths.
- Queued image previews resolve file-backed attachment IDs through the
  authorized content endpoint and retain the legacy inline-data fallback. The
  queue UI does not construct an image data URL when an attachment has no
  inline bytes.
- Path-delivered files are materialized in the active execution beneath the
  session's `.kandev/attachments/<session-id>/` directory before the agent is
  prompted. Existing native-prompt and path delivery choices remain available.
  This holds for every delivery route, including a message folded into a turn
  that is already generating.
- Desktop and mobile expose the same upload, retry, removal, submission, and
  size-error outcomes through their existing prompt composers.

## Data model

`task_message_attachments`

| Field            | Type        | Constraint                                          |
| ---------------- | ----------- | --------------------------------------------------- |
| `id`             | string      | Primary key; opaque client reference                |
| `owner_id`       | string      | Authenticated user that uploaded the file           |
| `workspace_id`   | string      | Required staging/authorization scope                |
| `task_id`        | string      | Nullable until claimed; task FK after claim         |
| `session_id`     | string      | Nullable until claimed; session FK after claim      |
| `message_id`     | string      | Nullable until claimed; message FK after claim      |
| `queue_entry_id` | string      | Nullable; queued-message owner while queued         |
| `name`           | string      | Original display name, never used as a storage path |
| `mime_type`      | string      | Client-reported media type                          |
| `kind`           | enum string | `image`, `audio`, or `resource`                     |
| `delivery_mode`  | enum string | `prompt` or `path`                                  |
| `size_bytes`     | integer     | Raw bytes, `1..104857600`                           |
| `storage_key`    | string      | Backend-generated relative storage key              |
| `state`          | enum string | `staged`, `claimed`, `expired`, or `deleted`        |
| `expires_at`     | timestamp   | Required for staged uploads; cleared on claim       |
| `created_at`     | timestamp   | Upload creation time                                |
| `updated_at`     | timestamp   | Last lifecycle change                               |

Files live under the resolved Kandev home attachment root with private
directory/file permissions. Database ownership is authoritative; filenames and
request paths never determine ownership.

## API surface

- `POST /api/v1/attachments` accepts `multipart/form-data` with `file`,
  `workspace_id`, `kind`, and `delivery_mode`, plus optional `task_id` and
  `session_id`. It returns `201` with `{id, name, mime_type, kind,
delivery_mode, size_bytes, state, expires_at}`.
- `GET /api/v1/attachments/:id/content` streams the bytes only to a caller
  authorized for the staged upload or claimed task.
- `DELETE /api/v1/attachments/:id` deletes an owned staged upload. A claimed
  attachment cannot be removed through this route.
- Task-create HTTP requests and the `session.message.add`, `message.queue`, and
  `message.update` WebSocket actions carry attachment descriptors with
  `attachment_id`, `name`, `mime_type`, `kind`, `delivery_mode`, and
  `size_bytes`; they do not carry file bytes.
- Existing inline `data` descriptors remain accepted only within the legacy
  bounded compatibility limit. The 100 MiB contract applies to file-backed
  attachment IDs.
- Oversized multipart uploads return `413`. Invalid, expired, mismatched, or
  unauthorized attachment references return a validation, not-found, or
  authorization response before a task/message/queue mutation is committed.

## State machine

- `staged` -> `claimed`: a task, message, or queue mutation atomically adopts
  the upload after owner, workspace, task/session, count, and aggregate-size
  validation.
- `staged` -> `deleted`: the owner removes the attachment before submission.
- `staged` -> `expired`: the 24-hour staging deadline passes.
- `claimed` -> `deleted`: the owning task/message lifecycle deletes the durable
  attachment.
- A queued attachment remains claimed while queued. Editing or deleting the
  queue entry releases no file still referenced by the replacement entry, and
  draining the queue transfers the same attachment ownership to the persisted
  user message without re-uploading it.

## Permissions

- Upload requires access to the declared workspace. Supplying a task or session
  additionally requires access to that resource and a matching task/session
  pair.
- Only the staging owner may read or delete an unclaimed upload.
- After claim, any caller allowed to read the owning task transcript may read
  the attachment. Cross-workspace, cross-task, and guessed-ID access is denied
  without revealing a host path.
- Agent materialization uses the server-resolved task/session execution. The
  client cannot select an executor destination path.

## Failure modes

- If the request crosses 100 MiB, the server stops reading, removes the private
  temporary file, records no usable staging row, and returns `413`.
- If storage is unavailable or the streamed write/rename fails, the upload is
  failed and no task or message is submitted with a dangling descriptor.
- If a staged upload expires before submission, the composer marks it failed
  and asks the user to reattach it; prompt text and other attachments remain.
- If claim validation fails, the enclosing task/message/queue mutation has no
  partial attachment claims.
- If executor materialization fails, the prompt is not sent as though the file
  were present. The user sees an attachment-delivery error and may retry.
- If an unsubmitted attachment cleanup request fails, expiry and storage
  maintenance remain the recovery path.

## Persistence guarantees

- Staged uploads and their descriptors survive backend and browser reloads for
  24 hours unless the owner removes them.
- Claimed uploads survive backend restarts and remain readable with their
  message/task until the owning data is deleted.
- Browser storage contains descriptors only. File bytes are held by the
  backend, and executor materializations remain session-scoped working copies.
- Storage maintenance inventories owned attachment files and fails closed when
  database ownership cannot be established.

## Scenarios

- **GIVEN** a 22.8 MiB diagnostic ZIP, **WHEN** the user attaches it to a new
  task and submits, **THEN** the upload becomes ready, the task is created, and
  the agent receives a workspace path to the ZIP.
- **GIVEN** one file exactly 100 MiB, **WHEN** its upload completes and the user
  submits, **THEN** the submission is accepted.
- **GIVEN** one file of 100 MiB plus one byte, **WHEN** upload begins, **THEN**
  the server returns an oversized error and no ready attachment is created.
- **GIVEN** multiple ready files totaling exactly 100 MiB, **WHEN** the user
  submits them, **THEN** the submission is accepted; a one-byte aggregate
  excess is rejected without a partial message.
- **GIVEN** a ready staged attachment and unsent prompt text, **WHEN** the page
  reloads within 24 hours, **THEN** both return without storing the file bytes
  in browser storage.
- **GIVEN** a staged attachment older than 24 hours, **WHEN** the composer is
  restored or submitted, **THEN** it is shown as expired and must be reattached.
- **GIVEN** an attachment owned by another user or workspace, **WHEN** a caller
  guesses its ID for download or submission, **THEN** access is denied and no
  task/message mutation occurs.
- **GIVEN** a message with a ready attachment is queued while an agent is busy,
  **WHEN** the queue entry drains, **THEN** the same file is attached to the
  persisted message and delivered once without re-upload.
- **GIVEN** a queued image has an `attachment_id` and no inline `data`, **WHEN**
  the queue panel renders it, **THEN** the thumbnail and full-size preview load
  from the authorized attachment content endpoint; a legacy inline image still
  loads from its MIME-qualified data URL.
- **GIVEN** a phone viewport, **WHEN** an upload fails or exceeds the limit,
  **THEN** the existing composer shows reachable retry/remove actions and a
  contained localized error with the 100 MiB limit.

## Out of scope

- Files larger than 100 MiB or aggregate submissions larger than 100 MiB.
- Resumable, chunked, or cross-device draft uploads.
- Per-user or per-workspace configurable attachment limits.
- External object storage or direct browser-to-executor uploads.
- Changing the separate 10 MiB task-document attachment contract.
- Changing the queue's existing compact thumbnail dimensions or crop policy.
