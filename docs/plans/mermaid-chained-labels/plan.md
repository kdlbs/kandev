---
created: 2026-12-15
status: done
requirements:
  - REQ-UI-MERMAID-RENDERING-001
system_design:
  - ../../specs/ui/system-design/mermaid-edge-labels.md
legacy_specs: []
---

# Preserve chained Mermaid edge labels

## Overview

In [#5920](https://github.com/kdlbs/kandev/issues/5920), the unquoted edge
matcher skips the opening pipe of `|"calls"|` and starts again on its closing
pipe. It captures ` B -->` up to the next opening pipe. The greater-than sign
triggers quoting and turns the node and arrow into a string.

## Scope and technical approach

Follow the [shared edge design](../../specs/ui/system-design/mermaid-edge-labels.md).
Consume complete quoted labels unchanged in the existing replacement and keep
the unquoted capture for labels needing quotes. Leave both callers, Markdown
recovery, storage, other normalization passes and error reporting alone.

## ASCII UI preview

### UI-01. Rendered chat message or task plan

```text
Before   Failed to render diagram
After    [A] --calls--> [B] --runs--> [C]
```

For AC-UI-MERMAID-RENDERING-001.2 and AC-UI-MERMAID-RENDERING-001.5,
verify both labels and the three connected nodes in the existing diagram frame.
Spacing is illustrative. Phone chat keeps its existing fit and internal scrolling.
No toolbar or navigation changes.

## Tests

For AC-UI-MERMAID-RENDERING-001.5, add `preserves chained edge labels after a quoted label`
to `apps/web/components/shared/mermaid-utils.test.ts`. Check exact output and real parser acceptance.

## E2E tests

For both UI-01 criteria, exercise chat and task plan in
`apps/web/e2e/tests/chat/mermaid-fit.spec.ts` (chromium) and chat in
`apps/web/e2e/tests/chat/mobile-mermaid-fit.spec.ts` (mobile-chrome).

## Work orders

- [x] [Task 01. Preserve chained labels and verify both callers](task-01-chained-labels.md)

## Verification results

Mermaid 11.16.1 in Happy DOM accepted the original quoted and mixed chains
and rejected both after current normalization. An in-memory candidate preserved
the expected output, parsed and stayed stable on a second pass for both first
labels (`"calls"`, `"calls|more"`) paired with `"runs"`, `runs` or `a/b`.

Implemented on 2026-12-15:

- The edge-label pass consumes complete quoted labels unchanged, including
  labels with pipes and literal trailing backslashes, before applying the
  unquoted special-character rule. Quote-range discovery uses the same literal
  quote delimiter rule.
- Focused Vitest suites passed (5 files, 79 tests), including exact output,
  parser acceptance, second-pass stability, trailing-backslash and later-slash
  regression cases.
- `pnpm run lint`, `pnpm run typecheck`, Prettier check, specification
  validation, specification lint and `git diff --check` passed.
- Chromium E2E for chat and task plans passed (3 tests). Mobile Chromium E2E
  for phone chat passed (3 tests).
- Desktop chat, desktop plan and phone chat captures verified three connected
  nodes and both edge labels inside the existing frame.

### PR review follow-up

Two parser-backed cases exposed unwanted label quoting inside YAML frontmatter
and JSON directives. Excluding metadata from label quoting restored both cases.
The five focused suites passed 81 tests. Lint, typecheck and formatting passed.
The separate chromium and mobile-chrome commands in the work order passed
three cases each and now require one diagram and one Mermaid SVG per surface.
The chain fixture and visible layout are unchanged.

## Risks

A broad skip could suppress quoting for a later slash label. A match across
lines could alter unrelated statements. Retain the existing newline and ER tests.
