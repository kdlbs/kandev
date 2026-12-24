---
id: "01-detect-file-references"
title: "Detect file references in chat Markdown"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-CHAT-FILE-VSCODE-001
acceptance_criteria:
  - AC-UI-CHAT-FILE-VSCODE-001.1
  - AC-UI-CHAT-FILE-VSCODE-001.3
  - AC-UI-CHAT-FILE-VSCODE-001.5
system_design:
  - ../../specs/ui/system-design/chat-file-reference-vscode-open.md
---

# Task 01: Detect file references

## Summary

Add the pure detection helpers and the remark plugin that wraps plain-text
absolute and relative path candidates in a `kandev-file-path` node, per the
[Detection](../../specs/ui/system-design/chat-file-reference-vscode-open.md#detection)
section.

## Scope

- New `apps/web/lib/markdown/file-path-references.ts`:
  `splitPathTokens`, `parseLocationSuffix`, `remarkFilePathReferences`.
- Register the plugin in `remarkPlugins` in
  `apps/web/components/shared/markdown-components.tsx`, and render the
  `kandev-file-path` element as its plain children for now (no visual change).
- New `apps/web/lib/markdown/file-path-references.test.ts`.

## Exclusions

No icon, opener, context change or copy. No change to `file-link-target.ts`
resolution rules.

## Acceptance conditions

1. The ADR example sentence yields exactly one candidate ending in `.md`, with
   `, status Proposed` left as text.
2. URLs, `and/or`, relative paths without a file extension, text inside links and
   code are not wrapped.
3. Existing Markdown rendering tests still pass unchanged.

## Verification

From `apps/`:

```bash
pnpm --filter @kandev/web exec vitest run lib/markdown/file-path-references.test.ts components/shared/markdown-components.test.tsx components/shared/memoized-markdown.test.tsx
```

## Likely files and risks

`lib/markdown/file-path-references.ts`, `components/shared/markdown-components.tsx`.
Risk: the `markdownComponents` type needs a cast for the custom element key.

## Results

Review follow-up: bare filenames such as `README.md` are detected, while `e.g.`,
`1.2.3` and dotted URL schemes are not. The new detector cases failed before the
change and pass after it (counts in [Task 02](task-02-vscode-affordance.md#results)).
