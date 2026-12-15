---
status: active
system: ui
created: 2026-12-14
owners:
  - kandev
---

# Chat file reference opening in embedded VS Code

## Overview and ownership

Agents often name workspace files in chat as plain text or inline code, for
example `ADR draft: /var/lib/kandev/tasks/<task>/<session>/catalog/docs/adr/0067-x.md`.
A person should be able to open such a file in the session's embedded VS Code
with one click, without copying the path or browsing the file tree.

UI owns detection of file references in rendered task-chat Markdown and the
inline affordance. The existing [embedded editor file targets](embedded-editor-file-targets.md)
contract owns the editor handoff after activation;
[executor availability](embedded-vscode-executor-availability.md) owns whether
embedded VS Code exists for a session. Markdown link activation behavior
remains as implemented; this contract only adds an affordance beside it.

## Terms

- **File reference:** A path in rendered task-chat Markdown that is (a) an
  absolute or relative file path in plain text, (b) the entire content of an inline code span,
  or (c) the target of a Markdown link.
- **Workspace file reference:** A file reference that resolves, through the
  existing Markdown file-link resolution, to a file inside one of the rendering
  session's workspace roots.
- **VS Code affordance:** A small icon button rendered immediately after a
  workspace file reference.

## Requirements

### REQ-UI-CHAT-FILE-VSCODE-001: Open chat file references in embedded VS Code

**Intent:** Let a person jump from a file named in chat to that file in the
session's embedded VS Code.

#### Acceptance criteria

- **AC-UI-CHAT-FILE-VSCODE-001.1:** When embedded VS Code is available for the
  rendering session, each workspace file reference in task chat shall show a VS
  Code affordance after the reference. Plain-text absolute and relative file
  paths, whole-content inline code paths and Markdown file links are eligible.
  The affordance appears only once the file is confirmed to exist in the
  session's workspace.
- **AC-UI-CHAT-FILE-VSCODE-001.2:** Activating the affordance shall reveal the
  embedded VS Code panel and request that file through the existing open-editor
  flow, with the reference's worktree and worktree-relative path. A positive
  `:line` or `:line:column` suffix on the reference shall be forwarded as the
  cursor target.
- **AC-UI-CHAT-FILE-VSCODE-001.3:** Trailing sentence punctuation (such as `,`
  `.` `;` `:` `)`) shall not become part of a detected plain-text path. Paths
  outside the session's workspace roots, files that do not exist, URLs,
  directories, prose such as `and/or` or `km/h`, and paths the resolver blocks
  shall show no affordance.
- **AC-UI-CHAT-FILE-VSCODE-001.4:** When embedded VS Code is unavailable for
  the session, or the task is shown in the phone layout, no affordance shall be
  rendered, and the chat text shall render exactly as before.
- **AC-UI-CHAT-FILE-VSCODE-001.5:** Existing behavior shall be preserved:
  clicking inline code still copies it, clicking a Markdown file link still
  opens the built-in file editor, and the rendered reference text is unchanged.
- **AC-UI-CHAT-FILE-VSCODE-001.6:** The affordance shall be a keyboard-focusable
  button with a localized accessible name and tooltip, in every supported
  locale.

## Exclusions

Opening references in external editors, any phone affordance (including a
phone VS Code view, deferred), tool-card file references,
non-task-chat Markdown surfaces (plans, comments, PR views), changes to the
embedded-editor handoff, backend or API changes, and new settings are outside
this contract.
