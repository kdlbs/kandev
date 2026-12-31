---
status: draft
system: agents
requirements:
  - REQ-AGENTS-RICH-OUTPUT-FILES-001
---

# Rich output file references design

## Boundary

This design extends the `FilePreview` element of the
[catalog](agent-rich-output.md) and the tool handler in
[publication](rich-output-publication.md). It adds no transport, storage, or
schema property. `FilePreview` already has an optional `repo`.

| Criteria | Section |
| --- | --- |
| .1 to .4 | Agent warning |
| .5 | Guidance |
| .6 | File card |

## Agent warning

`showRichOutputHandler` in `internal/mcp/server/rich_output.go` runs in agentctl,
beside the workspace. After validation and the binding check, it collects the
`FilePreview` elements in tree order. There are at most four. It asks the process
`Manager` whether each file exists, through a small optional interface, as it
already does for `richOutputPublisher`.

The `Manager` method uses the same path resolution as `handleFileContent`:
`JoinRepoPath`, then the workspace tracker's readable-path lookup. It checks the
file without reading its content. It returns one of three results: found, missing,
or unknown. `ErrFileNotFound` means missing. A `repo` that does not resolve also
means missing, unless `RepoSubpaths` lists it. The resolver decides first, so each
spelling that the file read accepts is found. Any other error means unknown and
produces no warning.

When a file is missing, the handler adds a separate text item to the tool result.
The item names the element IDs. If `RepoSubpaths` is not empty, it lists those
names and asks for `repo`. Otherwise it asks the agent to check the path, and to omit `repo` if it was set. The
existing success text and CSV snapshot do not change.

Build the published `streams.RichOutput` from the result without the warning, so
that the stored card is unaffected. In legacy echo mode the web client parses the
returned result. There, omit the warning when the result contains a CSV snapshot.

A missing file is a warning and not an error because an agent can create the file
later, and other elements of the presentation remain useful. Kandev does not
search other repositories: the same path can exist in several, and a guess can
show the wrong file.

## Guidance

Add a description to `repo` in `lib/rich-output/catalog.ts`. In `guidance.ts`,
replace the `FilePreview` sentence with one that names `repo` for workspaces with
several repositories. Shorten other wording to stay within the limit of 650
characters. Regenerate the backend schema and guidance with the existing script.
Update the `FilePreview` row in `docs/public/automation-and-mcp.md`. The system
prompt already points to discovery and does not change.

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
repository, publication mode, and legacy mode. Web tests cover both messages.
Browser tests cover a missing file that is created later, on desktop and phone.

## Implementation plan

- [Agent image thumbnails](../../../plans/agent-image-thumbnails/plan.md)
