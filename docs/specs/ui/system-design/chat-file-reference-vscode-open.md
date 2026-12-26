---
status: current
system: ui
requirements:
  - REQ-UI-CHAT-FILE-VSCODE-001
---

# Chat file reference opening in embedded VS Code design

## Boundary and mapping

Frontend-only. Detection and the context menu live in the shared Markdown
renderer; the opener is supplied by the task chat's existing
`TaskMarkdownFileLinkProvider`. The editor handoff reuses
`useOpenSessionInEditor`, as specified by
[embedded editor file targets](embedded-editor-file-targets.md), and adds the
worktree directory mapping described below. No backend,
API, WebSocket or persistence change. See the
[requirement](../requirements/chat-file-reference-vscode-open.md) and the
[plan](../../../plans/chat-file-reference-vscode-open/plan.md).

| Criteria | Design sections |
| --- | --- |
| 001.1, 001.3 | Detection |
| 001.2 | Opener and target mapping |
| 001.4 | Availability |
| 001.5, 001.6 | Rendering |

Suffixes refer to `AC-UI-CHAT-FILE-VSCODE-001`.

## Detection

A new pure module `apps/web/lib/markdown/file-path-references.ts` provides:

- `splitPathTokens(text)`: splits a plain-text string into text and
  candidate segments. A candidate starts at the string start or after
  whitespace, `(`, `[`, `"` or `'`, has non-empty `/`-separated segments, and
  stops at whitespace or a backtick. An absolute candidate
  starts with `/`; a relative candidate must end in a file extension (after
  any location suffix), which keeps prose such as `and/or` out. A name without
  `/` also needs a stem of two or more characters and an extension that starts
  with a letter, which keeps `e.g.` and `1.2.3` out. A match directly followed
  by `/` is a directory or a URL scheme and is skipped. Trailing
  `,.;:!?)]'"` are returned as text. URLs never match because `//` makes an
  empty segment.
- `parseLocationSuffix(path)`: splits `path:line[:column]` into the path and
  positive coordinates; anything else yields zero coordinates.

A remark plugin `remarkFilePathReferences` (same module, added to the shared
`remarkPlugins` list) visits `text` nodes whose ancestors are not `link`,
`linkReference`, `inlineCode` or `code`, and replaces each candidate with an
mdast node whose `data.hName` is `kandev-file-path` and whose single child is
the original text. The rendered text is identical; only an inline wrapper is
added.

Eligibility is decided at render time, not in the plugin, because it depends
on session context. A reference is a workspace file reference only when
`resolveWorkspaceFileTarget` (with the context's workspace root, relative
base, source prefixes and aliases) returns `{kind: "file"}` with a
**relative** path. It wraps `resolveMarkdownFileTarget`, except that an
absolute path resolves only inside the workspace root or a repository alias:
the link convention that reads an unknown `/dir/file.md` as root-relative
would open a nonexistent workspace file. Anything else is ineligible. `looksLikeFilePath` already rejects directories, extensionless
names and web TLD extensions.

Inline code is eligible when its whole trimmed content is a single token with
no whitespace that resolves as above. Markdown links reuse the
target `MarkdownFileAnchor` already resolves.

## Opener and target mapping

`MarkdownFileLinkContextValue` gains an optional field:

```ts
vscodeFileOpener?: {
  canOpen: (filesRootPath: string) => boolean;
  exists: (filesRootPath: string) => Promise<boolean>;
  open: (filesRootPath: string, line: number, column: number) => void;
};
```

`TaskMarkdownFileLinkProvider` builds it through a new hook
`useChatVscodeFileOpener(sessionId, workspacePath)` in
`apps/web/hooks/use-chat-vscode-file-opener.ts`:

- `useEditors()` finds the enabled `internal_vscode` editor option.
- `canOpen` and `open` map a Files-root-relative path to
  `{filePath, worktreeId, worktreeDir}` with the existing `resolveFileTreeEditorTarget`
  (`components/task/file-tree-editor-target.ts`), using
  `useSessionWorktrees(sessionId)` and the workspace root's basename as tree
  root name, exactly as the Files panel does. A `null` mapping is ineligible.
- `open` calls `useOpenSessionInEditor(sessionId).open({editorId, filePath,
  worktreeId, worktreeDir, line, column})` through a ref, keeping the opener stable. That
  hook reveals the VS Code panel and dispatches `vscode.openFile`; its existing
  error toast applies.

- `worktreeDir` is set only when the Files root sits above the worktrees. The
  open-editor response is relative to the selected worktree, while embedded VS
  Code opens paths from the Files root, so `useOpenSessionInEditor` joins the
  directory before it sends `vscode.openFile`. The Files panel passes the same
  field. It is not sent to the HTTP API.
- `exists` asks `workspaceFileExists` in
  `apps/web/lib/ws/workspace-file-existence.ts`, which lists the parent folder
  through `workspace.tree.get` (depth 1). The answer is not cached, so created
  and deleted files are seen on the next check. A failed request or a missing
  connection counts as missing.

Inherited context passes the opener through `MemoizedMarkdown` like the other
fields.

## Availability

The hook returns `undefined` unless all hold: a session ID, the
`internal_vscode` editor is enabled, `embeddedVscodeSupport.bySessionId[sessionId]`
is `true` (fails closed when unknown), and
`useResponsiveBreakpoint().usesDesktopWorkbench` is true, because only that
workbench can show the VS Code panel. With no opener, every new code path renders exactly the old output.

## Rendering

`ChatFileContextMenu` (`components/shared/chat-file-context-menu.tsx`) wraps a
reference. When there is no eligible target it renders its children unchanged.
Otherwise it renders the shared Radix `ContextMenu` with a `<span>` trigger
around the reference and one item, `t("editors:openFileInVscode")` with the
file name.

- Pointer entry and focus start an existence check. Opening the menu starts one
  only when no check exists for the current opener and path. The latest request
  wins, and a result applies only to the opener and path it was made for.
- While a check is pending the item is disabled. A file confirmed as missing
  disables the trigger, which leaves the browser's own menu.
- `kandev-file-path`, the inline branch of `MarkdownCode` and `MarkdownLink`
  each wrap their existing output. `MarkdownLink` also sets a context flag that
  suppresses the menu of inline code in its label, so the link target wins.

The trigger wraps the original element, so copy and link clicks are
unaffected. It keeps text selectable. The static render cache in
`memoized-markdown.tsx` stays valid: the menu is a component that reads context
when mounted.

New copy uses i18next in all supported locales; no em dashes.

## Responsive behavior

Desktop workbench only by product decision. Phone and tablet layouts have no VS
Code panel, so no menu is rendered there (001.4). The rendered text does not
change in any layout. On coarse pointers with the desktop workbench the item is
at least 44px high.

## Verification

- Vitest for `file-path-references.ts`: boundaries, trailing punctuation, URLs,
  location suffixes, plugin skipping links and code.
- Vitest component test: render `MemoizedMarkdown` inside a context with a fake
  opener; assert menus for plain/inline/link workspace references, none for
  outside/missing/directory/no-opener, the action forwards
  `(path, line, column)`, and inline code still copies.
- Vitest for `useChatVscodeFileOpener`: availability gating and worktree
  mapping to the `open` options; for `useOpenSessionInEditor`: the worktree
  directory prefix.
- Playwright (desktop): seed a session whose agent message names workspace
  files; right-click a reference, select the action, and assert that the VS Code
  panel opens and `vscode.openFile` carries the path and line. Phone project:
  assert no menu trigger.
