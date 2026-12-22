---
id: "01-resolve-references"
title: "Resolve published sandbox references in task chat"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-CHAT-ARTIFACT-LINKS-002
acceptance_criteria:
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-002.1
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-002.2
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-002.3
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-002.4
system_design:
  - ../../specs/agents/system-design/chat-artifact-links.md
---

# Resolve published references

## Summary

Connect native workspace publication to safe image and link rendering.
Use the [requirements](../../specs/agents/requirements/chat-artifact-links.md)
and [design](../../specs/agents/system-design/chat-artifact-links.md).

## Scope

Start with the stripped image regression. Extend publication validation,
derive scoped mappings, then wire assistant rendering and replay. Update
the rich output design property table with the catalog change.

## Exclusions

No host export reads, shell parsing, archive storage or historical rewrites.

## Acceptance

1. Only successful scoped publications authorize exact aliases.
2. Live and restored images and links share the authorized workspace viewers.
3. Rejected references remain readable without broken images or navigation.

## ASCII UI preview

UI-01 covers 002.2 and 002.3 in scrolling task Chat. Brackets indicate
actions. Reuse localized status text and existing viewer controls.
Spacing and labels are illustrative. Unavailable content has no focus stop.

```text
Desktop Chat                       | File viewer after activation
  Loading...                       |
  [Picker thumbnail] [Open picker] | repos-v2.png   [Close]
  Picker (unavailable)             | [image]
  Related files                    |

Phone Chat                         Phone file viewer
  [Picker thumbnail]               [Back] repos-v2.png
  [Open picker]          ->        [image]
  Picker (unavailable)
  Related files
```

Open picker uses the file viewer. The thumbnail keeps its image dialog.
Close or Back returns to the same conversation. Long labels wrap on phone.

[Combined preview](plan.md#ascii-ui-preview)

## Files and dependencies

No predecessor. Use existing session window and file APIs. Likely files include

- apps/web/lib/rich-output/catalog.ts, validate.ts and conformance.test.ts
- apps/backend/internal/mcp/server/rich_output.go and generated catalog assets
- apps/web/components/task/chat/messages/chat-message.tsx
- apps/web/components/shared/memoized-markdown.tsx, markdown-components.tsx,
  markdown-image.tsx and adjacent renderer tests
- apps/web/e2e/helpers/local-markdown-links.ts

## Risks

Guard cached trees against session reuse. Verify card root semantics for
multi-repository tasks. Avoid new history requests on ordinary Markdown.
Preserve existing catalog size limits and older cards.

## Verification

- S1 (002.1) Submit default and explicitly named previews through real tool
  validation. Read back persisted input after reload. Confirm malformed names
  fail and legacy cards still work. Check generated schema parity.
- S2 (002.3, 002.4) Render the original unmatched example, stripped schemes,
  traversal, conflicting repos, failed calls and cross-session or later-turn
  duplicates. Spy on file reads and browser destinations. Require zero for
  rejected cases, alt status and inert links. Recheck ordinary links and images.
- S3 (002.2) Publish a workspace PNG with the reported short alias. Exercise
  both image and link by pointer, keyboard and phone touch, live and after
  reload with the card outside the initial window. Verify the correct pixels,
  stable tab count, Back and Close. Remove the file and verify ordinary errors.
  Compare UI-01 using the [UI review](../../../.agents/skills/qa/references/ui-review.md).

Run from repository root after installing dependencies.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run rich-output:generate && pnpm run rich-output:check)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/server -run RichOutput)
(cd apps/web && pnpm exec vitest run lib/rich-output components/shared lib/markdown components/task/chat/messages/chat-message.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --project chromium tests/chat/local-markdown-links.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/chat/mobile-local-markdown-links.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Resume

Design complete. Start S2 with the saved Markdown shape.

## Results

Implemented canonical optional `FilePreview.sandboxUri` validation in the
shared catalog, generator, backend schema assets and both runtimes; automatic
full-path aliases for cards without a declared name; turn-local map building
from successful native tool inputs; older-page hydration for incomplete turn
windows with request coalescing and stale/discard guards; and Markdown
link/image candidate capture and resolution. Publication proof requires
positive persisted built-in identity and acknowledged success, contiguous turn
boundaries fail closed on gaps and mid-turn steering, and hydration reattaches
subscribers across StrictMode and raw-mode toggles. Ordinary and raw replies
skip store analysis with a stable empty context. Rejected destinations render
formatted text or localized unavailable image status without reads or
navigation. Added Go, Vitest, catalog conformance and desktop/mobile E2E
coverage, including a restored window where the publication card precedes the
initial 100-message window.

- Shared conformance corpus (105 cases): Go RichOutput contract and Vitest
  `lib/rich-output/conformance.test.ts` passed.
- Backend: `go test -trimpath -tags fts5 ./internal/mcp/server -run RichOutput`
  and `go test -trimpath -tags fts5 ./internal/sysprompt` passed.
- Web: focused rich-output, Markdown, chat-message and sandbox-reference
  suites passed; `pnpm run typecheck`, `pnpm run rich-output:check`,
  changed-file Oxlint, i18n checks and Prettier passed.
- E2E: `chromium tests/chat/local-markdown-links.spec.ts` and
  `mobile-chrome tests/chat/mobile-local-markdown-links.spec.ts` passed.
- Docs: `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all` and `git diff --check` passed.
