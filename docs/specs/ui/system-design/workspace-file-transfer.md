---
status: current
system: ui
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-001
  - REQ-UI-WORKSPACE-FILE-TRANSFER-002
  - REQ-UI-WORKSPACE-FILE-TRANSFER-003
  - REQ-UI-WORKSPACE-FILE-TRANSFER-004
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
  - REQ-UI-WORKSPACE-FILE-TRANSFER-006
---

# Workspace File Transfer System Design

## Purpose and boundaries

This system owns which Files-panel surfaces offer transfer, what the person sees while a transfer
runs, and how collisions and failures are presented. It also owns the shape of the new upload
contract, because no workspace contract accepts raw bytes today.

Adjacent contracts this design consumes but does not own:

- **Workspace path containment.** `WorkspaceTracker.resolveMutationPath` and the `os.Root` rules in
  `apps/backend/internal/agentctl/server/process/workspace_files.go` decide what a workspace-relative
  path may resolve to. Upload routes through them rather than joining paths itself.
- **Attachment streaming.** The browser to backend to agentctl multipart pattern in
  `attachment_handlers.go`, `client_attachments.go`, and `server/api/attachments.go` is reused
  verbatim in structure. Its size constant is reused as the per-file limit.
- **Session to execution resolution.** Reaching an agentctl client from a session id belongs to the
  lifecycle manager, as used by `RegisterProcessRoutes`.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-WORKSPACE-FILE-TRANSFER-001` | [Components and responsibilities](#components-and-responsibilities), [Control flow](#control-flow) |
| `REQ-UI-WORKSPACE-FILE-TRANSFER-002` | [Components and responsibilities](#components-and-responsibilities), [Control flow](#control-flow) |
| `REQ-UI-WORKSPACE-FILE-TRANSFER-003` | [Upload owner lifetime](#upload-owner-lifetime), [Security](#security), [Failure and recovery](#failure-and-recovery), [Persistence](#persistence) |
| `REQ-UI-WORKSPACE-FILE-TRANSFER-004` | [Data and contracts](#data-and-contracts), [Control flow](#control-flow), [Replacement permissions](#replacement-permissions) |
| `REQ-UI-WORKSPACE-FILE-TRANSFER-005` | [Streaming download](#streaming-download) |
| `REQ-UI-WORKSPACE-FILE-TRANSFER-006` | [Files above the editor read limit](#files-above-the-editor-read-limit) |

## Components and responsibilities

### Backend

- **`WorkspaceTracker.WriteFileStream`** (in `server/process/workspace_upload.go`) is the single
  write-bytes primitive. It resolves the destination through the existing `resolveMutationPath`,
  takes the existing `runWorkspaceMutationBarrier`, applies the caller's resolution, creates missing
  intermediate directories under the same rooted handle, writes to a temporary file in the
  destination directory, fsyncs, renames into place, and emits the standard change notification
  through `mutationNotificationPath`. It returns the final path and byte count.
- **`WorkspaceTracker.CheckUploadConflicts`** (same upload file) resolves a list of candidate
  destination paths and reports which already exist. It performs the same containment resolution as
  the write, so an unwritable path is rejected at preflight rather than after the person has chosen a
  resolution.
- **agentctl upload handlers** (new, `server/api/workspace_upload.go`) registered beside the existing
  workspace routes in `server.go`: `POST /api/v1/workspace/file/upload-preflight` taking a JSON path
  list and returning conflicts, and `POST /api/v1/workspace/file/upload` taking the multipart body.
  The upload handler bounds the request with `http.MaxBytesReader`, reads metadata with
  `multipart.Reader`, and streams the file part into `WriteFileStream`. It uses a bounded temporary
  file only when a caller sends the file part before its metadata. It owns the HTTP status mapping for
  oversize, containment, missing-resolution, and IO failures.
- **`Client.UploadWorkspaceFile`** (new, `internal/agent/runtime/agentctl/client_workspace_upload.go`)
  mirrors `MaterializeAttachment`: an `io.Pipe`, a goroutine writing the multipart body, the
  long-running HTTP client, and a bounded error-body read.
- **Workspace file HTTP handlers** (new, `internal/task/handlers/workspace_file_http_handlers.go`)
  expose `POST /api/v1/task-sessions/:id/workspace/files`. They authenticate through `authn.FromGin`,
  resolve the session to an agentctl client through the lifecycle manager, stage one bounded file part
  so its declared size is checked before forwarding, and stream the staged file into
  `UploadWorkspaceFile`. Registered next to `RegisterProcessRoutes`.

### Frontend

- **`lib/api/domains/workspace-file-api.ts`** (new) posts the `FormData`, sets
  `credentials: "include"` and the interim settings interlock header, and raises `ApiError` on
  failure. It models one API call per file so a per-file result is available.
- **`hooks/use-file-upload.ts`** (new) owns the two-phase flow and per-file state, keyed by a
  client-side id, using the `pending | uploading | ready | failed` vocabulary already used by chat
  attachments, plus a `blocked` state for a conflict awaiting resolution.
- **`components/task/file-upload-conflict-dialog.tsx`** (new) presents the conflict set and collects
  a resolution per file, with an apply-to-all control.
- **`lib/utils/upload-selection.ts`** (new) flattens a browser selection into destination-relative
  paths. A picker folder selection carries `webkitRelativePath`; a flat multi-file pick yields bare
  names. Both normalize to the same `{ file, relativePath }` list so the hook and the dialog see one
  shape.
- **`components/task/use-file-upload-entry-points.tsx`** owns upload state and mounts the same flow for
  both Files-panel entry points. File operations keep the existing CRUD and download responsibilities.
- **`components/task/file-browser-toolbar.tsx`** turns the create control into a menu.
- **`components/task/file-context-menu.tsx`** adds the folder upload item.
- **`components/editors/monaco/monaco-editor-toolbar.tsx`** and
  **`components/editors/codemirror/codemirror-code-editor.tsx`** each gain a download control.
- **`components/task/file-editor-panel.tsx`** extends the `headerActions` fragment it already passes
  to the binary and image viewers, which lights up both screens and the mobile viewer at once.

## Data and contracts

### Preflight routes

The backend route is `POST /api/v1/task-sessions/:id/workspace/files/preflight`. It forwards JSON to
the agentctl route `POST /api/v1/workspace/file/upload-preflight`.

```json
{ "dir": "fixtures", "repo": "", "paths": ["a.json", "nested/b.json"] }
```

Response `200`:

```json
{ "conflicts": [{ "path": "fixtures/a.json", "is_dir": false }] }
```

`paths` are destination-relative, so a folder upload sends its structure here and learns about every
collision in one call. A path that fails containment is reported as an error rather than a conflict,
so it never reaches the resolution dialog.

The preflight and multipart upload use the same `scopedUploadPath` interpretation. Preserve
whitespace in valid `dir` and `relative_path` components; only an exactly empty `dir` denotes the
root. The existing upload API rejects an empty or entirely whitespace relative path, including at
preflight. Whitespace-only folder components inside an otherwise valid path remain names. Do not
change separator normalization, traversal and absolute-path rejection, repository scoping, or
`resolveMutationPath` containment. Filesystem naming restrictions still apply. The checked target
and the ordinary or replacement write target agree; keep-both derives its existing next available
variant from that exact target. The preflight remains advisory, and publication rechecks conflicts.

Browser upload metadata travels as multipart text while preflight travels as JSON. Line-ending
normalization in multipart serialization can change a name between those requests. At the agentctl
upload boundary reject carriage return and line feed anywhere in `dir`, `relative_path` or `repo`
in both preflight and upload, before conflict lookup, repository resolution or workspace mutation.
Validate `dir` and `repo` even for an empty preflight path list. This is an upload-specific supported-
name limit, not a change to the shared repository resolver or other workspace APIs. Preserve spaces,
tabs, other existing normalization, and all containment and collision policies. Return a request error
rather than silently replacing line endings; no workspace destination or existing file is modified.

### Upload routes

The backend route is `POST /api/v1/task-sessions/:id/workspace/files`. It forwards a multipart form to
the agentctl route `POST /api/v1/workspace/file/upload`.

| Field | Type | Meaning |
| --- | --- | --- |
| `dir` | text | Workspace-relative destination directory. Empty means the workspace root. |
| `relative_path` | text | Path of this file beneath `dir`, for a folder upload. A bare name for a flat upload. |
| `repo` | text | Optional repository subpath for a multi-repository task. |
| `size_bytes` | text | Declared size, validated against the received byte count. |
| `resolution` | text | `replace`, `keep_both`, or absent when the preflight found no conflict. |
| `file` | file | The content. Streamed, never buffered whole. |

Response `201`:

```json
{ "path": "fixtures/a-1.json", "size_bytes": 20481, "resolution_applied": "keep_both" }
```

A file resolved as **Skip** is never sent. If the destination exists and no `resolution` was
supplied, the request is refused with `409` rather than overwriting, which is what makes
`AC-UI-WORKSPACE-FILE-TRANSFER-004.6` hold even when the workspace changes between the two phases.

One request carries one file; a selection issues one request per file so that one rejection does not
fail the rest, satisfying `AC-UI-WORKSPACE-FILE-TRANSFER-003.2`.

### Limits

The per-file cap is `models.MaxMessageAttachmentBytes`, the same constant chat attachments use. The
agentctl request bound follows the existing precedent of that constant plus a multipart overhead
allowance, as `maxMaterializedAttachmentRequestBytes` already does.

## Control flow

Upload is two-phase, so that no byte is written before the person has decided what happens to every
conflict:

1. A Files-panel surface collects a selection and a destination folder. `upload-selection`
   normalizes it to `{ file, relativePath }`, flattening a picked folder through
   `webkitRelativePath`.
2. `useFileUpload` posts the destination-relative path list to the preflight route.
3. No conflicts: proceed straight to step 5.
4. Conflicts: the dialog collects a resolution per file. Cancelling ends the flow having written
   nothing. **Skip** removes that file from the batch.
5. Each remaining file is marked `uploading`, gets an optimistic tree node, and is posted as one
   multipart request carrying its `relative_path` and its `resolution`.
6. The backend authenticates, resolves the session to an agentctl client, and streams the part into
   `UploadWorkspaceFile`, which pipes a fresh multipart body to agentctl.
7. The agentctl handler streams into `WriteFileStream`, which resolves, barriers, creates missing
   intermediate directories, applies the resolution, writes to a temporary file, fsyncs, renames,
   and notifies.
8. The response path replaces the optimistic node; a failure removes it and raises a toast.

The preflight is advisory, not a lock. It exists to let one person make an informed decision, and the
`409` on an unresolved existing destination is what keeps the write itself safe if the workspace
changed underneath it.

Downloading from an editor or built-in viewer needs no transport. The viewer already holds the content that
`workspace.file.get` returned, so the button hands that content to the existing
`triggerFileDownload`, which base64-decodes binary content and clicks an anchor. This is why
`REQ-UI-WORKSPACE-FILE-TRANSFER-002` carries no backend work: `useFileLoader` fetches before either
viewer renders and `resolveFileCategory` only chooses a viewer after that fetch resolves, so any
file that can display a download button is already loaded and already under the read cap.

## Streaming download

Tree and preview-toolbar downloads use HTTP instead of `workspace.file.get`:

`browser -> GET|HEAD /api/v1/task-sessions/:id/workspace/files/content?path=&repo= -> agentctl GET|HEAD /api/v1/workspace/file/download?path=&repo= -> open file`

**agentctl.** Extract path resolution from `GetFileContent` so both readers share the literal-path,
read-selector, home-shorthand, registered-source, and external absolute-path rules of ADR 0016.
A new tracker method returns an open regular file and its `FileInfo`, checked on the open handle, with no size limit.
Open without blocking on special files, so a path swapped for a FIFO cannot hang the request.
The handler uses `http.ServeContent`, which supplies `Content-Length`, `HEAD`, ranges, and `If-Range`.
A request for several ranges gets the whole file, because a multipart response cannot pass through the backend.
Set a strong `ETag` derived from size and nanosecond modification time. The open handle keeps serving the original
file if its path is replaced. Only a matching `ETag` in `If-Range` resumes; a date is too coarse. If the file shrinks, the short body fails against `Content-Length`.
An in-place edit during transfer can mix old and new bytes; this is outside the contract.

**agentctl client.** `OpenWorkspaceFileDownload` returns status, selected headers, and the body. It
copies the long-running client with `Timeout` set to zero, because that timeout includes body
reads. The request context still ends the transfer when the browser disconnects. Opening is bounded
separately to 60 seconds until response headers arrive; that bound must not cancel the body afterwards. Request
`Accept-Encoding: identity` so ranges and lengths describe the original bytes.

**Backend route.** Register beside the upload routes and authorize with `denySessionAccess`. Resolve
execution with the same read-only rules as `workspace.file.get`; move that resolver to a shared
location if the handler package cannot import it. Forward only `Range`, `If-Range`, and conditional
headers, and relay only `Content-Length`, `Content-Range`, `Accept-Ranges`, `ETag`, `Last-Modified`,
and statuses 200, 206, 304, 412, and 416. Map other results to a bounded JSON error. Set
`application/octet-stream`, an RFC 6266 attachment name, `nosniff`, and `private, no-store`.
Clear this response's write deadline with `http.ResponseController`; the server default is 30
seconds. Other routes keep it. Copy with a fixed-size buffer. After headers are sent, a copy failure
aborts the connection, so the client cannot see a complete response.

**Session lifetime.** `AcquireAgentCtlClient` holds a read lock. A replacement waiting for the write
lock also blocks new readers, so holding it for a long transfer would freeze the session. Hold it
only until upstream headers arrive, then release it and copy. A replaced runtime may end the
transfer, which the browser can resume. Count active downloads on the execution, starting before the
lease is released, and reject idle suspension while the count is nonzero, beside the existing
`hasTrackedExecutionActivity` check. Always decrement on completion, failure, and cancellation.
Admitting a download and starting a suspension share one mutex, so a suspension either counts the
download or refuses it. A refused download waits up to 30 seconds for the suspension to finish, then
resolves the workspace once more. If that also fails, the route returns 503. Terminal stop and client
replacement never wait for a download.

**Web.** `workspace-file-api.ts` builds the URL. `useFileOperations.downloadFile` first sends a
credentialed `HEAD`, so a missing file or unavailable session produces the existing error toast. It
then calls `triggerUrlDownload` with the checked representation and an opaque attempt ID. Both
desktop requests use the same URL. Translate its validator into an upstream precondition on a full
GET, returning 412 without attachment bytes if the version changed. Keep Range and If-Range
semantics independent so unchanged transfers can resume. Retain desktop completion and failure feedback.

On a confirmed legacy helper, use the authorized existing bounded file-read path and its Blob
download. Identify unsupported routing separately from a missing file on a streaming helper. If
the bounded read refuses the size, show localized guidance to reconnect with an updated helper.

Correlate explicit server-side start or stream failures to the same authenticated session and
attempt using existing session delivery. Publish bounded reason codes, deduplicate native and
server feedback, and retire attempts when changing sessions. The browser remains the source of
truth for client-only failure or cancellation. Do not buffer the body or infer failure from silence.

Keep genuine missing files, legacy routes and upstream transport errors distinguishable. Verify
the write deadline override through the production response wrapper and keep an actionable
warning when the transport cannot clear it.

Transfers use fixed buffers and have no total or idle timeout. TCP keepalive detects dead peers.
Logs record failures without file content.

Alternatives rejected: raising the shared constant moves the limit and loads large files into every
reader; chunking over WebSocket still builds the file in page memory; reusing plugin preview ranges
brings a 1 GB limit and per-range tokens.

## Files above the editor read limit

agentctl returns `413` with the file size when `readFileContent` rejects a file. The Go client exposes
a typed error, and `workspace.file.get` returns `VALIDATION_ERROR` with details
`{ "reason": "file_too_large", "size": <bytes> }`. The web app checks `reason`, never message text.

Every open path (`file-editor-state.ts`, `use-task-center-file-open.ts`, `file-browser-actions.ts`,
the panel loader, and layout restoration) converts that error to one shared file state,
`tooLarge: { size }`, with no content. Plugin previews keep precedence. The state is read-only: save,
sync, and content-based download must ignore it. Refresh may replace it when the file becomes
small enough. Other load failures keep their current behavior.

`FileTooLargeViewer` reuses the binary viewer's layout and header. Desktop, tablet, and phone render
the same content, with a labelled Download button at least 44 px high on touch devices.
Copy is added to every supported locale and size uses the existing byte formatter.

## Replacement permissions

`AC-UI-WORKSPACE-FILE-TRANSFER-004.7` through `004.9` extend the existing upload contract.
The correction belongs in `server/process/workspace_upload.go`; it changes neither the public
`WriteFileStream` signature nor multipart fields, response shape, conflict choices, or UI.
`createUploadTemp` currently requests `0644`, subject to umask, and rename publishes that new
inode over the destination. Destination permissions therefore need explicit preservation for
regular-file replacement. New files must not receive an unconditional chmod to that default.

Keep the existing rooted staging handle open after `io.Copy`. Source reads remain outside
`mutationMu`. Inside the final publication lock, `resolveUploadTarget` rechecks existence and
resolution as it does today; carry its existing `FileInfo` into permission selection without a
second destination stat. Only an existing regular file selected by `UploadResolutionReplace`
supplies `info.Mode().Perm()`. Represent absence separately from a valid zero permission mode.
Missing targets and all `UploadResolutionKeepBoth` results supply no inherited mode, retaining
the creation-time umask result. Directories keep their existing rejection; other entry types
retain existing resolution behavior without becoming metadata donors.

Apply the selected ordinary bits with `tmp.Chmod` on the already-open staging descriptor,
then sync and close successfully before `path.root.Rename`. Never chmod the destination or
reopen an unrooted path for metadata. Holding the descriptor avoids introducing the documented
path-based `os.Root.Chmod` symlink race. Keep the final check, metadata preparation, sync/close,
and rename serialized against other uploads through this tracker; no network/source read enters
that lock. A small private upload publication helper is sufficient if needed for code limits
and filesystem failure tests. Any failure before rename follows the existing close/remove path,
returns no success, and emits no notification. A published write survives later response loss.

Path authority stays with `resolveMutationPath` in `workspace_files.go`, including registered
durable-source roots. Stable in-root symlinks are canonicalized by that resolver before staging;
the canonical destination supplies the mode, while request-shaped reporting keeps existing
behavior. Out-of-root links and subsequent escape attempts remain subject to rooted operations.
Do not copy a link's own mode or mutate its referent's metadata. The tracker lock does not
serialize arbitrary external processes: metadata is a snapshot at final target resolution,
not an inode/version transaction through rename. Preserve current symlink and conflict semantics
without introducing a general no-clobber primitive or modifying the shared resolver.

The only direct production caller is `Server.writeWorkspaceUploadPart` in
`server/api/workspace_upload.go`, reached through the registered authenticated
`POST /api/v1/workspace/file/upload` route. `boundedWorkspaceUploadReader` validates declared
size before publication. The session route in `internal/task/handlers/workspace_file_http_handlers.go`
and `Client.UploadWorkspaceFile` in `internal/agent/runtime/agentctl/client_workspace_upload.go`
forward bytes and resolution; neither provides mode metadata. Other direct callers are process
tests. None of these transports or producers needs modification for this correction.

| Native environment | Applicable evidence and limits |
| --- | --- |
| POSIX mode-supporting filesystem | Real destination modes, direct script launch before/after Replace, restricted and zero-mode controls, new/Keep-Both under `0022` and `0077`, cleanup and rooted containment |
| Windows | Common content/path/status tests remain enabled. Go chmod supports only owner-write/read-only; native replace may fail for read-only or open destinations. Verify supported attribute outcomes or preserved failure and cleanup on a native runner; no ACL, owner, executable-bit, or atomic-rename equivalence claim |

Never copy ownership, ACLs, xattrs, setuid, setgid, or sticky flags. Use only `Perm()`;
Go/native filesystem behavior bounds what can be preserved. No rollback, destination deletion,
or clearing a destination's read-only attribute is added to force Windows replacement success.
The existing same-directory rename path remains the publication boundary; Go does not promise
Unix atomic-rename semantics on every OS.

Permanent tests are independently authored later, using real filesystem bytes, modes, native
launches and the registered route with the actual tracker. Test a mode changed during streaming
and a destination removed during streaming, so preflight/start-time metadata cannot substitute
for the final check. Preserve existing stream-error, conflict, naming, containment and notification
controls. Umask tests run in isolated test subprocesses rather than changing the test runner's
process-wide mask. Native permission-denial assertions require an enforcement probe.

Desktop and phone both send the same resolution to this backend path. This is a data/filesystem
correction with no rendered, touch, navigation, scrolling or breakpoint change; the mobile-parity
data-only exception needs no new browser geometry test. The filesystem and registered-route tests
are the causal evidence. Delivery is recorded in the
[replacement permissions plan](../../../plans/upload-replacement-permissions/plan.md).
This local regular-file rule fits the existing pair; no new architecture boundary or ADR is needed.

## Upload owner lifetime

`useFileUpload` owns at most one unfinished batch per hook instance and active session. The
owning surface is the component mounting `useFileUploadEntryPoints`, currently `FileBrowser`.
Layout-effect cleanup invalidates ownership during the retirement commit, before a transport
continuation can resume ahead of passive effects. Setup also runs at commit time.
Unmount and a committed session change retire that lifetime across preflight, parked conflict
choices, direct uploads, and uploads started by `resolveConflicts`. A new setup creates a live
lifetime; React StrictMode setup/cleanup/setup must not permanently disable the mounted hook.

Keep lifecycle identity and batch identity in stable instance-local refs. A continuation is current
only when its captured lifetime is live, its session still belongs to that lifetime, and its batch
is the active batch. Retirement invalidates identity before any settlement callback runs. Reuse
one local retirement path for session cleanup and disposal; reset visible state for the new session
without writing state from unmount cleanup. Do not share lifecycle refs between hook instances.
Do not reset the instance's monotonic batch identity during cleanup.

Settlement depends on what is outstanding:

| Phase at retirement | Caller settlement | Late transport handling |
| --- | --- | --- |
| Preflight awaiting transport | Cancelled when preflight resolves or rejects | No conflict publication, failure-state publication, or upload dispatch |
| Parked for conflict choices | Cancelled during cleanup | Release the parked resolver exactly once; stale dialog callbacks have no work to resume |
| Upload awaiting transport, including conflict resolution | Cancelled after that request settles | Retain its confirmed write or failure in the accumulated result, suppress state patches, and send no next file |
| Result complete, caller reporting still pending | Existing result remains evidence | Entry-point reporting must not publish into a retired surface/session |

Clear active/pending ownership on retirement, but let an already dispatched request finish. Local
accumulators retain completed `UploadedWorkspaceFile` records, failure counts, and skipped paths;
`cancelled: true` describes the batch lifetime, not the absence of workspace writes. There is no
abort, rollback, backend change, new public hook API, retry policy, or transport coordinator.

Guard both success and failure continuations before state publication, conflict parking, or
clearing ownership. In particular, a rejected old preflight is cancellation rather than a new
live failure, and an old finalizer cannot clear a replacement batch. Retained upload callbacks
from a retired lifetime start no request. Per-file choices, skip behavior, request order, and
manual parked cancellation continue to use the existing two-phase flow.

`useFileUploadEntryPoints` suppresses reports for cancelled results and captures a local reporting
scope before awaiting `uploadFiles`. Its layout effect invalidates that scope during the disposal/session-change commit
and creates a fresh scope on setup. The caller checks the captured scope before reporting, because
an upload can complete before retirement while its caller continuation is still pending. Real
input/dialog rendering with mocked transport covers both retirement during the request and this
completion-to-report boundary. Successful-write evidence remains intact; no generic reporting API
is introduced.

Desktop and phone consume the same state owner. This change affects only lifetime and result
delivery: picker controls, conflict dialog composition, touch sizing, navigation, scrolling, and
localization remain governed by their existing surfaces. Targeted hook and rendered entry-point
tests satisfy the mobile-parity state/data exception; no browser geometry test is required.

The lifecycle correction is local to this hook and its immediate caller; its rationale fits this
design and does not require a separate ADR. Verify real request counts, cancelled settlement,
retained write evidence, conflict removal, replacement-session state, toast routing, independent
owners, and live uploads after StrictMode replay. Do not test only an internal guard predicate.
Delivery is recorded in the [upload owner lifetime plan](../../../plans/upload-owner-lifetime/plan.md).

## Failure and recovery

- **Oversize.** Rejected at the backend edge with a size-specific status before the workspace is
  touched. Reported against the individual file.
- **Containment rejection.** `resolveMutationPath` refuses; nothing is written; the response
  distinguishes this from an IO error.
- **Failure before publication.** Stream, target-check, permission, sync, close, or rename failure
  cleans up the staged upload without changing the old destination's bytes or permissions. A
  transport failure after successful publication does not roll that write back.
- **Conflict.** Not a failure, and not resolved by the server on its own. Preflight reports it, the
  person decides, and the write refuses with `409` if it arrives without a decision.
- **Conflict appearing after preflight.** The `409` catches it. The UI re-runs the preflight for the
  remaining files rather than guessing.
- **No active session.** The surfaces are not rendered, so there is no request to fail.
- **Partial multi-file selection.** Each file reports independently; successful files stay.
- **Unreadable entry in a picked folder.** That entry is reported and skipped; the rest of the
  selection still uploads. One bad entry never aborts the whole batch.

## Persistence

Uploaded content lands in the task workspace on disk and has no database representation. There is no
migration, no retention policy, and no restart behavior: a file that finished writing is an ordinary
workspace file from that moment on, indistinguishable from one the agent wrote. Collision handling is
explicit: **Replace** can overwrite an existing file, while **Keep both** and **Skip** preserve it. The
workspace has no undo record, so the UI keeps **Keep both** as the safe default.

## Security

Upload is the first path that writes caller-supplied bytes into a workspace, so containment is the
load-bearing control:

- Every destination resolves through `resolveMutationPath` and its `os.Root` handle. The handler
  never joins paths itself, so traversal, absolute paths, and symlinked directories are refused by
  the same code that already guards create, rename, and delete.
- Folder upload widens the attack surface, because the client supplies interior path segments rather
  than a single file name. Every segment of a `relative_path` is resolved through the same
  rooted handle, and intermediate directory creation happens through that handle too, so a crafted
  `relative_path` cannot escape by traversal or by landing on an existing symlink.
- The backend route requires an authenticated identity through `authn.FromGin`, matching the
  attachment upload guard.
- Request bodies are bounded by `http.MaxBytesReader` before parsing, so an oversize body cannot be
  used to exhaust memory.
- Content is streamed through `io.Pipe` and `io.Copy` at every network hop. Metadata and error bodies
  use bounded reads, and no layer base64-encodes file content. This keeps memory bounded for large
  files.

This capability does not widen the workspace trust boundary. The task workspace is already fully
writable by the agent running in it, so upload adds a new route to a capability that exists, under
authentication the agent path does not require. The marginal risk is therefore containment
correctness rather than a new class of access, which is why the write is expressed as a thin
addition to the existing mutation primitives rather than a new subsystem behind a rollout toggle.

## Observability

Failed uploads log at the agentctl and backend boundaries with the workspace-relative path and the
failure class, following the existing workspace mutation handlers. Successful uploads are not
logged individually, matching the surrounding file mutations. No new metric is introduced; the
existing workspace change notification is the signal that a write landed.

## Download delivery

Delivered by the [unlimited file downloads plan](../../../plans/unlimited-file-downloads/plan.md).

## Related decisions

No new architecture decision record is required. The transport reuses the attachment streaming
pattern, and the write reuses the workspace mutation primitives; neither establishes a new boundary.
