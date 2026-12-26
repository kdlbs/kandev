---
created: 2026-12-14
status: implemented
requirements:
  - REQ-UI-CHAT-FILE-VSCODE-001
system_design:
  - ../../specs/ui/system-design/chat-file-reference-vscode-open.md
legacy_specs: []
---

# Plan: Chat file reference opening in embedded VS Code

## Outcome

File paths named in task chat (plain-text absolute and relative paths, whole
inline code paths, Markdown file links) get a right-click menu when the session
has embedded VS Code. Its "Open in VS Code" action opens the file in the embedded VS Code panel
through the existing open-editor flow. Frontend only.

## Work orders

| Wave | Work order | Depends on | Result |
| --- | --- | --- | --- |
| 1 | [01 Detect chat file references](task-01-detect-file-references.md) | none | Pure detection module and remark plugin, unit tested |
| 2 | [02 VS Code affordance and opener](task-02-vscode-affordance.md) | 01 | Context menu, opener, i18n, component/hook tests, E2E |

Wave 2 depends on 01's node type and helpers; they are not parallel-safe.

## ASCII UI preview

`UI-01: Agent message with file references` (task chat, desktop, embedded VS
Code available), after a right-click on the first path. Structure is required,
spacing illustrative.

```text
+--------------------------------------------------------------------+
| Agent                                                              |
|                                                                    |
| ADR draft: /var/lib/kandev/tasks/.../catalog/docs/adr/0067-...md,  |
| status Proposed, plus a row    +----------------------------------+|
| in the ADR README.             | [</>] Open 0067-...md in VS Code ||
|                                +----------------------------------+|
| Updated `src/search/suggest.ts:42` and the                         |
| [ADR README](docs/adr/README.md).                                  |
+--------------------------------------------------------------------+
```

- The chat text itself gains no icon; the trailing comma stays outside the path.
- The browser's own menu stays when VS Code is unavailable, and for paths outside
  the workspace or missing files.
- Phone and tablet layouts: identical text, no menu (desktop workbench only; a phone VS Code view is deferred).

Maps to AC 001.1, 001.3, 001.4, 001.6; checked by the Task 02 component test
and Playwright run.

## Verification strategy

Each work order lists exact commands. Final checks from `apps/`:
`pnpm --filter @kandev/web typecheck`, `pnpm --filter @kandev/web lint`, and
the focused Vitest and Playwright specs.

## Risks

- Over-detection in plain text: relative candidates need a file extension and
  the action waits until the workspace confirms the file, so prose like `and/or`
  never gets one.
- Shared `remarkPlugins` are used by other Markdown surfaces: without an opener
  the new node renders only its text, so output is unchanged there.
- Chat motion rehype plugin wraps text nodes; the wrapper keeps its text child,
  so motion still applies. Covered by the component test.
- Path to worktree mapping reuses the Files panel's basename rule and inherits
  its limits for same-named repositories.
