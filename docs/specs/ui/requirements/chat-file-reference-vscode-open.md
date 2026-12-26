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
from the reference itself, without copying the path or browsing the file tree.

UI owns detection of file references in rendered task-chat Markdown and the
context menu on them. The existing [embedded editor file targets](embedded-editor-file-targets.md)
contract owns the editor handoff after activation;
[executor availability](embedded-vscode-executor-availability.md) owns whether
embedded VS Code exists for a session. Markdown link activation behavior
remains as implemented; this contract only adds a context menu to it.

## Terms

- **File reference:** A path in rendered task-chat Markdown that is (a) an
  absolute or relative file path in plain text, (b) the entire content of an inline code span,
  or (c) the target of a Markdown link.
- **Workspace file reference:** A file reference that resolves, through the
  existing Markdown file-link resolution, to a file inside one of the rendering
  session's workspace roots.
- **File reference menu:** A context menu that opens on right-click of a
  workspace file reference. It currently holds one action, which opens the file in
  VS Code and names it.

## Requirements

### REQ-UI-CHAT-FILE-VSCODE-001: Open chat file references in embedded VS Code

**Intent:** Let a person jump from a file named in chat to that file in the
session's embedded VS Code.

#### Acceptance criteria

- **AC-UI-CHAT-FILE-VSCODE-001.1:** When embedded VS Code is available for the
  rendering session, right-clicking a workspace file reference in task chat
  shall open the file reference menu. Plain-text absolute and relative file
  paths, bare filenames at the workspace root, whole-content inline code paths
  and Markdown file links are eligible. The action is enabled only while the
  latest check confirms that the file exists in the session's workspace. The
  file is checked again each time the pointer enters the reference.
- **AC-UI-CHAT-FILE-VSCODE-001.2:** Selecting the action shall reveal the
  embedded VS Code panel and open that file through the existing open-editor
  flow, with the reference's worktree and worktree-relative path. When the
  session's workspace root contains the worktrees, the file opened shall be the
  one in the referenced worktree. A positive `:line` or `:line:column` suffix on
  the reference shall be forwarded as the cursor target.
- **AC-UI-CHAT-FILE-VSCODE-001.3:** Trailing sentence punctuation (such as `,`
  `.` `;` `:` `)`) shall not become part of a detected plain-text path. Paths
  outside the session's workspace roots, files confirmed as missing, URLs,
  directories, prose such as `and/or` or `e.g.`, and paths the resolver blocks
  shall keep the browser's own context menu.
- **AC-UI-CHAT-FILE-VSCODE-001.4:** When embedded VS Code is unavailable for
  the session, or the task is shown in a layout without the desktop workbench
  (phones and tablets), no file reference menu shall be offered.
- **AC-UI-CHAT-FILE-VSCODE-001.5:** Existing behavior shall be preserved:
  clicking inline code still copies it, clicking a Markdown file link still
  opens the built-in file editor, text stays selectable, and the rendered
  reference shows no added icon or text.
- **AC-UI-CHAT-FILE-VSCODE-001.6:** The menu shall be operable by keyboard once
  open, with a localized action name in every supported locale and a touch
  target of at least 44px on coarse pointers. A Markdown link shall own exactly
  one menu, also when its label contains inline code.

## Known limitation

Plain-text references are not keyboard-focusable, so their menu opens by
pointer only.

## Exclusions

Opening references in external editors, other menu actions
(download, diff), any phone or tablet menu (including a phone VS Code view,
deferred), tool-card file references,
non-task-chat Markdown surfaces (plans, comments, PR views), changes to the
embedded-editor handoff, backend or API changes, and new settings are outside
this contract.
