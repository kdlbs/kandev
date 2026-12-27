---
id: "02-vscode-affordance"
title: "Render the VS Code affordance and wire the opener"
status: done
wave: 2
depends_on:
  - "01-detect-file-references"
plan: "plan.md"
requirements:
  - REQ-UI-CHAT-FILE-VSCODE-001
acceptance_criteria:
  - AC-UI-CHAT-FILE-VSCODE-001.1
  - AC-UI-CHAT-FILE-VSCODE-001.2
  - AC-UI-CHAT-FILE-VSCODE-001.3
  - AC-UI-CHAT-FILE-VSCODE-001.4
  - AC-UI-CHAT-FILE-VSCODE-001.5
  - AC-UI-CHAT-FILE-VSCODE-001.6
system_design:
  - ../../specs/ui/system-design/chat-file-reference-vscode-open.md
---

# Task 02: VS Code affordance and opener

## Summary

Add `vscodeFileOpener` to the Markdown file-link context, build it in the task
chat provider with availability gating, and add a right-click menu to eligible
plain-text, inline code and Markdown link references.

## UI preview

`UI-01: Agent message with file references`, see the [plan](plan.md#ascii-ui-preview).

```text
ADR draft: /var/lib/kandev/tasks/.../docs/adr/0067-...md, status Proposed
                          (right-click) +----------------------------------+
                                        | [</>] Open 0067-...md in VS Code |
                                        +----------------------------------+
```

## Scope

- `apps/web/components/shared/markdown-components.tsx`: context field; render
  the menu around `kandev-file-path`, inline code and file links; one menu per
  link.
- New `apps/web/components/shared/chat-file-context-menu.tsx`.
- `apps/web/components/shared/memoized-markdown.tsx`: pass the field through.
- `apps/web/components/shared/task-markdown-file-link-provider.tsx`: supply it.
- New `apps/web/hooks/use-chat-vscode-file-opener.ts` (+ `.test.ts`).
- `apps/web/components/task/file-tree-editor-target.ts`,
  `apps/web/components/task/file-tree-editor-menu.tsx` and
  `apps/web/hooks/use-open-session-in-editor.ts`: carry the worktree directory
  when the Files root sits above the worktrees.
- `apps/web/lib/ws/workspace-file-existence.ts`: uncached file check.
- `openFileInVscode` key in `apps/web/src/locales/*/editors.json` for every locale.
- New component test `apps/web/components/shared/chat-file-context-menu.test.tsx`.
- New Playwright specs `apps/web/e2e/tests/chat/chat-file-vscode-open.spec.ts`
  (desktop) and a phone assertion in the mobile project.

## Exclusions

No change to backend, tool cards, or non-chat
surfaces' behavior. No external-editor or other menu
actions.

## Acceptance conditions

1. With an opener, each eligible reference has one menu whose action
   calls `open` with the Files-root-relative path and positive coordinates;
   without one, output is unchanged.
2. The hook returns no opener when VS Code support is false/unknown, the
   `internal_vscode` editor is disabled, or the layout has no desktop
   workbench; otherwise `open` calls the editor hook with the mapped `worktreeId`,
   `worktreeDir` and `filePath`.
3. Desktop E2E: selecting the menu action opens the VS Code panel and
   sends `vscode.openFile` with the worktree-relative path and line; phone E2E
   shows no menu trigger.

## Verification

From `apps/`:

```bash
pnpm --filter @kandev/web exec vitest run components/shared hooks/use-chat-vscode-file-opener.test.ts hooks/use-open-session-in-editor.test.ts components/task/file-tree-editor lib/markdown lib/ws/workspace-file
pnpm --filter @kandev/web typecheck
pnpm --filter @kandev/web lint
pnpm --dir web e2e:run --docker --shards 1 --project chromium tests/chat/chat-file-vscode-open.spec.ts
pnpm --dir web e2e:run --docker --shards 1 --project mobile-chrome tests/chat/mobile-chat-file-vscode-open.spec.ts
```

## Likely files and risks

Listed in scope. Risks: per-instance hook subscriptions (avoided by building
the opener once in the provider); the static Markdown render cache (the menu is
a component, so it reads live context); seeding embedded VS Code support in
E2E without code-server (stub the session support flag or intercept the
open-editor POST, following `e2e/tests/settings/vscode-open-panel.spec.ts`).

## Results

Review follow-up: the inline icon became a right-click menu, and the review
findings on worktree mapping, tablet layout, stale file checks and duplicate link
actions were fixed.

- RED, focused run before the production change (`vitest run` on
  `components/shared/chat-file-context-menu`, `lib/ws/workspace-file-existence`,
  `lib/markdown/file-path-references`, `hooks/use-chat-vscode`,
  `hooks/use-open-session`, `components/task/file-tree-editor`): 23 failed, 101
  passed. The failures were the new menu, existence, gating, worktree directory
  and bare filename expectations.
- GREEN, same run after the change: 124 passed.
- Affected suites (`vitest run lib/markdown/ components/shared/
  components/task/chat/ lib/ws/workspace-file hooks/use-chat-vscode
  hooks/use-open-session components/task/file-tree-editor`): 298 files, 3,846
  tests passed.
- `pnpm run typecheck`, `make lint-web` and Prettier on the changed files passed.
- Playwright on the host, not the managed Docker runner: the desktop spec
  (`chromium`) and the phone spec (`mobile-chrome`) passed on a fresh production
  build. The 44px coarse-pointer height is set by class and was not measured in a
  browser.
