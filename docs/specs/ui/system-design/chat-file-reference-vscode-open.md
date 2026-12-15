---
status: current
system: ui
requirements:
  - REQ-UI-CHAT-FILE-VSCODE-001
---

# Chat file reference opening in embedded VS Code design

## Boundary and mapping

Frontend-only. Detection and the affordance live in the shared Markdown
renderer; the opener is supplied by the task chat's existing
`TaskMarkdownFileLinkProvider`. The editor handoff reuses
`useOpenSessionInEditor` unchanged, as specified by
[embedded editor file targets](embedded-editor-file-targets.md). No backend,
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
  whitespace, `(`, `[`, `"` or `'`, has at least two non-empty `/`-separated
  segments, and stops at whitespace or a backtick. An absolute candidate
  starts with `/`; a relative candidate must end in a file extension (after
  any location suffix), which keeps prose such as `and/or` out. Trailing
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
no whitespace that contains `/` and resolves as above. Markdown links reuse the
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
  `{filePath, worktreeId}` with the existing `resolveFileTreeEditorTarget`
  (`components/task/file-tree-editor-target.ts`), using
  `useSessionWorktrees(sessionId)` and the workspace root's basename as tree
  root name, exactly as the Files panel does. A `null` mapping is ineligible.
- `open` calls `useOpenSessionInEditor(sessionId).open({editorId, filePath,
  worktreeId, line, column})` through a ref, keeping the opener stable. That
  hook reveals the VS Code panel and dispatches `vscode.openFile`; its existing
  error toast applies.

- `exists` asks `workspaceFileExists` in
  `apps/web/lib/ws/workspace-file-existence.ts`, which lists the parent folder
  once through `workspace.tree.get` (depth 1) and caches its file names per
  session and folder for 30 seconds, so many references in one folder cost one
  request. A failed request or a missing connection counts as missing.

`ChatFileVscodeButton` renders only after `exists` confirms the resolved
path, because agents often mention files that do not exist yet; relative
plain-text paths would otherwise open empty editors.

Inherited context passes the opener through `MemoizedMarkdown` like the other
fields.

## Availability

The hook returns `undefined` unless all hold: a session ID, the
`internal_vscode` editor is enabled, `embeddedVscodeSupport.bySessionId[sessionId]`
is `true` (fails closed when unknown), and `useResponsiveBreakpoint().isMobile`
is false. With no opener, every new code path renders exactly the old output.

## Rendering

A new component `ChatFileVscodeButton` (`components/shared/chat-file-vscode-button.tsx`)
reads the context, resolves the reference and renders nothing when ineligible.
Otherwise it renders a ghost icon button (`IconBrandVscode`, ~14px, inline,
`align-middle`, `ml-0.5`), `aria-label` and tooltip `t("editors:openInVscode")`
with the file name, and `onClick` that stops propagation and calls `open`.

- `kandev-file-path` component: renders children, then the button.
- `MarkdownCode` inline branch: renders `InlineCode` unchanged, then the button.
- `MarkdownLink`: renders the anchor unchanged, then the button for a file
  target.

The button is a sibling, never nested inside `<code>` or `<a>`, so copy and
link clicks are unaffected. The static render cache in `memoized-markdown.tsx`
stays valid: the button is a component that reads context when mounted.

New copy uses i18next in all supported locales; no em dashes.

## Responsive behavior

Desktop-only by product decision. The phone layout has no VS Code view, and
adding one is deferred, so the affordance is not rendered there (001.4).
Desktop composition only gains an inline icon; no layout, scroll or
breakpoint changes.

## Verification

- Vitest for `file-path-references.ts`: boundaries, trailing punctuation, URLs,
  location suffixes, plugin skipping links and code.
- Vitest component test: render `MemoizedMarkdown` inside a context with a fake
  opener; assert buttons for plain/inline/link workspace references, none for
  outside/missing/directory/no-opener, click forwards
  `(path, line, column)`, and inline code still copies.
- Vitest for `useChatVscodeFileOpener`: availability gating and worktree
  mapping to the `open` options.
- Playwright (desktop): seed a session whose agent message names an absolute
  workspace file path; with embedded VS Code support, click the icon and
  assert the VS Code panel opens and the open-editor POST carries the expected
  `file_path` and `worktree_id`. Phone project: assert no icon.
