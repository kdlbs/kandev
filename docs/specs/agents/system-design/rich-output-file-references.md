---
status: current
system: agents
requirements:
  - REQ-AGENTS-RICH-OUTPUT-FILES-001
  - REQ-AGENTS-RICH-OUTPUT-FILES-002
  - REQ-AGENTS-RICH-OUTPUT-FILES-003
---

# Rich output file references design

## Boundary

This design extends the `FilePreview` element of the
[catalog](agent-rich-output.md) and the tool handler in
[publication](rich-output-publication.md). It adds no transport, storage, or
schema property. `FilePreview` already has an optional `repo`.

| Criteria | Section |
| --- | --- |
| 001.3, 002.1 to 002.4 | Existence check |
| 001.5, 003.6 | Guidance |
| 001.6 | File card |
| 003.1 to 003.5 | Task artifacts |

## Existence check

`showRichOutputHandler` in `internal/mcp/server/rich_output.go` runs in agentctl,
beside the workspace. After validation and the binding check, and
before it reads CSV sources or publishes, it collects the
`FilePreview` elements in tree order. There are at most four. It asks the process
`Manager` whether each file exists, through a small optional interface, as it
already does for `richOutputPublisher`.

The `Manager` method uses the same path resolution as `handleFileContent`:
`JoinRepoPath`, then the workspace tracker's readable-path lookup. It checks the
file without reading its content. It returns one of three results: found, missing,
or unknown. `ErrFileNotFound` means missing. A `repo` that does not resolve also
means missing, unless `RepoSubpaths` lists it. The resolver decides first, so each
spelling that the file read accepts is found. Any other error means unknown and
does not block the call.

When a file is missing, the handler returns a tool error in both publication and
legacy echo mode. No journal entry, message, or CSV snapshot is created, so the
existing failed-call disclosure is the only trace. The text names the element IDs,
says that nothing was published, and says that paths start in the session working
directory. If `RepoSubpaths` is not empty, it lists those names and asks for `repo`.
Otherwise, it asks the agent to omit `repo` if it was set.

Earlier, a missing file was a warning after publication, because an agent could
create the file later. In practice the agent corrected the path and called again,
which left a broken card above the good one. An agent can create the file first. A
file that disappears after the check still publishes, and the card shows the cause.

Kandev does not search other locations for the file: the same path can exist in
several, and a guess can show the wrong file.

## Task artifacts

Paths use the reserved prefix `.kandev-artifacts/`. With several repositories, the
session works in the task root, so the prefix already resolves. With one, the
session works in the checkout and the folder is its sibling. The prefix makes both
layouts equal, and needs no schema property or transport change. An absolute path is
not accepted, because it would put a host path into the conversation.

`workspaces.TaskArtifactsDir(workspacePath)` finds the folder from the ownership
marker of the workspace or its parent. It is the rule that lifecycle uses for
`KANDEV_TASK_ARTIFACTS_DIR`, moved to the package that owns the marker, so both have
one source. The agentctl process does not use the variable, because a workspace can
be read when no agent runs. An executor without a marker gets no folder.

In `WorkspaceTracker`, `withReadablePath` tries the workspace path first, then the
artifacts folder when the path has the prefix. This one function serves file
content, CSV sources, download, and the existence check. The folder must be a real
directory. The canonical target must stay inside it, or the original error is
returned. `PrepareFilePreviewMode` applies the same rule and uses the folder as the
selection root, so the selection is internal and needs no external approval.

Writes do not use the fallback. `ApplyFileDiff` reads the current file through
`GetFileContent`, and its fallback write would create the file in the checkout.
It therefore rejects a path that resolves only in the artifacts folder. Create,
rename, delete, tree, and search do not change.

This does not widen what a session can read:
[ADR 0016](../../../decisions/0016-observed-external-file-reads.md) already permits
absolute reads.

## Guidance

`lib/rich-output/catalog.ts` describes `path` and `repo`. The `FilePreview` sentence
in `guidance.ts` names the starting directory, the prefix, and `repo`, within the
limit of 650 characters. The existing script generates the backend schema and
guidance. The two rich output lines in `internal/sysprompt` say "working directory"
instead of "workspace", and name the prefix for use when
`KANDEV_TASK_ARTIFACTS_DIR` is set. `docs/public/automation-and-mcp.md` and the
artifacts paragraph in `docs/public/operations.md` say the same.

## File card

The backend answers a missing file with `ws.ErrorCodeNotFound`, and the client
exposes that code on `WebSocketRequestError`. The same code also means that the
session has no running agent. Add `details.reason = "file_not_found"` to the
missing-file response, as the size error does with `file_too_large`.

`useWorkspaceFilePreview` keeps this reason in its error state.
`FilePreviewContent` shows the new message for it and
`task:richOutputPreviewFailed` for each other failure. Without the detail, for
example from an older backend, the general message appears. Disclosure, retry, and
request-generation rules do not change.

## Verification

Go tests cover the three existence results, several repositories, an unknown
repository, both delivery modes, and each reader of an artifact, with escaping links
and the rejected save. Web tests cover both card messages and the guidance. Browser
tests cover a file deleted after publication, a rejected call followed by a
corrected one, and an artifact image, on desktop and phone.

## Implementation plans

- [Agent image thumbnails](../../../plans/agent-image-thumbnails/plan.md)
- [Rich output missing files](../../../plans/rich-output-missing-files/plan.md)
