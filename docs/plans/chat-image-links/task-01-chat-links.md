---
id: "01-chat-links"
title: "Prevent duplicate tabs and guide generated links"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-CHAT-ARTIFACT-LINKS-001
acceptance_criteria:
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-001.1
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-001.2
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-001.3
  - AC-AGENTS-CHAT-ARTIFACT-LINKS-001.4
system_design:
  - ../../specs/agents/system-design/chat-artifact-links.md
---

# Task 01: Prevent duplicate tabs and guide generated links

## Summary

Reproduce the empty anchor from a sandbox link through the real renderer.
Keep valid generated image links on the session file path and prevent new
agent guidance from directing users to inaccessible exports.

## In scope

Follow the [test matrix](plan.md#tests) first. Guard shared link dispatch,
tighten task instructions and exercise both viewer layouts on replay.

## Out of scope

Sandbox URL translation, new filesystem access, transcript migration and viewer redesign.

## Acceptance

1. Task guidance pairs FilePreview with a usable relative link example within existing limits.
2. Rejected links preserve content without an anchor, file lookup or popup in either render path.
3. Supported links keep their destinations and a workspace PNG opens in the correct viewer before and after reload.

## ASCII UI preview

UI-01: Chat, 001.2 through 001.4. [Full preview](plan.md#ascii-ui-preview).

```text
Rejected   View icons
Desktop    [View icons] | preview.png [Close]
Phone      [View icons] -> [Back] preview.png
```

## Verification

Run from the repository root. Install once in a fresh worktree.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/shared/markdown-components.test.tsx components/shared/markdown-link-safety.test.tsx components/shared/memoized-markdown.test.tsx lib/markdown/file-link-target.test.ts components/task/mobile/session-mobile-layout.test.tsx)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/sysprompt ./internal/mcp/server -run 'Test(BuiltinGuidance|KandevContext|RichOutputDocs)')
(cd apps/web && pnpm e2e:run --host --project chromium tests/chat/local-markdown-links.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/chat/mobile-local-markdown-links.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/shared/markdown-components.tsx`, `markdown-components.test.tsx`, `markdown-link-safety.test.tsx` and `memoized-markdown.test.tsx` in that directory
- `apps/web/components/task/mobile/session-mobile-layout.tsx` and its test for returning chat-opened viewers to Chat
- `apps/backend/internal/sysprompt/sysprompt.go` and adjacent `builtin_packages_test.go`
- `apps/web/e2e/helpers/local-markdown-links.ts` shared by both chat specs

## Dependencies

None.

## Risks

Preserve hook order, cache isolation, prompt size and linked image actions.
Do not weaken the URL transform to recover sanitized values.

## Parallelism

sequential

## Inputs

[Acceptance criteria](../../specs/agents/requirements/chat-artifact-links.md),
[design](../../specs/agents/system-design/chat-artifact-links.md) and existing
local Markdown tests.

## Results

Implemented workspace-relative artifact guidance and blank-destination
suppression in shared Markdown links, with replay and live renderer coverage.
Chat-opened mobile viewers now close back to the conversation while Files
viewers retain their file-tree return.

- `go test -trimpath -tags fts5 ./internal/sysprompt ./internal/mcp/server -run 'Test(BuiltinGuidance|KandevContext|RichOutputDocs)'`: passed.
- Focused Vitest suites (`markdown-components`, `markdown-link-safety`, `memoized-markdown`, `file-link-target`, `session-mobile-layout`): 5 files, 119 tests passed. Replay coverage now mounts links through React under each session context and checks per-session valid PNG callbacks.
- Managed Chromium E2E (`tests/chat/local-markdown-links.spec.ts`): 1 passed, including pointer activation live and focused Enter activation after reload.
- Managed Mobile Chrome E2E (`tests/chat/mobile-local-markdown-links.spec.ts`): 1 passed with touch activation.
- `pnpm run typecheck`, changed-file Oxlint, Go changed-file lint, docs validation, spec lint, Prettier check, and `git diff --check`: passed.

Review reconciliation: the verification command includes all five focused
suites, the plan points at `markdown-link-safety.test.tsx`, and AC 001.4
preserves the existing error presentation for missing or denied valid file
requests rather than requiring a viewer state for failed image reads.
