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
chat provider with availability gating, and render the icon after eligible
plain-text, inline code and Markdown link references.

## UI preview

`UI-01: Agent message with file references`, see the [plan](plan.md#ascii-ui-preview).

```text
ADR draft: /var/lib/kandev/tasks/.../docs/adr/0067-...md [</>], status Proposed
Updated `src/search/suggest.ts:42` [</>] and [ADR README](docs/adr/README.md) [</>]
```

## Scope

- `apps/web/components/shared/markdown-components.tsx`: context field; render
  the button after `kandev-file-path`, inline code and file links.
- New `apps/web/components/shared/chat-file-vscode-button.tsx`.
- `apps/web/components/shared/memoized-markdown.tsx`: pass the field through.
- `apps/web/components/shared/task-markdown-file-link-provider.tsx`: supply it.
- New `apps/web/hooks/use-chat-vscode-file-opener.ts` (+ `.test.ts`).
- `openInVscode` key in `apps/web/src/locales/*/editors.json` for every locale.
- New component test `apps/web/components/shared/chat-file-vscode-button.test.tsx`.
- New Playwright specs `apps/web/e2e/tests/chat/chat-file-vscode-open.spec.ts`
  (desktop) and a phone assertion in the mobile project.

## Exclusions

No change to `useOpenSessionInEditor`, backend, tool cards, or non-chat
surfaces' behavior. No external-editor affordance.

## Acceptance conditions

1. With an opener, the icon appears after each eligible reference and a click
   calls `open` with the Files-root-relative path and positive coordinates;
   without one, output is unchanged.
2. The hook returns no opener when VS Code support is false/unknown, the
   `internal_vscode` editor is disabled, or the layout is mobile; otherwise
   `open` calls the editor hook with the mapped `worktreeId` and `filePath`.
3. Desktop E2E: clicking the icon opens the VS Code panel and posts the
   sends `vscode.openFile` with the worktree-relative path and line; phone E2E
   shows no icon.

## Verification

From `apps/`:

```bash
pnpm --filter @kandev/web exec vitest run components/shared hooks/use-chat-vscode-file-opener.test.ts lib/markdown
pnpm --filter @kandev/web typecheck
pnpm --filter @kandev/web lint
pnpm --dir web e2e:run --docker --shards 1 --project chromium tests/chat/chat-file-vscode-open.spec.ts
pnpm --dir web e2e:run --docker --shards 1 --project mobile-chrome tests/chat/mobile-chat-file-vscode-open.spec.ts
```

## Likely files and risks

Listed in scope. Risks: per-instance hook subscriptions (avoided by building
the opener once in the provider); the static Markdown render cache (button is
a component, so it reads live context); seeding embedded VS Code support in
E2E without code-server (stub the session support flag or intercept the
open-editor POST, following `e2e/tests/settings/vscode-open-panel.spec.ts`).
