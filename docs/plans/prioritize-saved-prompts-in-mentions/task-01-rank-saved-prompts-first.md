---
id: "01-rank-saved-prompts-first"
title: "Rank saved prompts first"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPOSER-MENTION-RECENCY-001
acceptance_criteria:
  - AC-UI-COMPOSER-MENTION-RECENCY-001.1
  - AC-UI-COMPOSER-MENTION-RECENCY-001.2
  - AC-UI-COMPOSER-MENTION-RECENCY-001.3
  - AC-UI-COMPOSER-MENTION-RECENCY-001.5
  - AC-UI-COMPOSER-MENTION-RECENCY-001.6
  - AC-UI-COMPOSER-MENTION-RECENCY-001.8
  - AC-UI-COMPOSER-MENTION-RECENCY-001.9
  - AC-UI-COMPOSER-MENTION-RECENCY-001.10
system_design:
  - ../../specs/ui/system-design/composer-mention-recency.md
---

# Task 01 · Rank saved prompts first

## Summary

Move matching saved prompts to the front of the shared chat mention result
list. Prove the order in the rank helper and in the desktop and phone popup.

## In scope

- Apply the final ordering in `rankMentionItems` and extend its existing tests.
- Extend the desktop and phone recency scenarios with mixed results.
- Update the chat instructions in the saved-prompt guide.

## Out of scope

Candidate sources and limits, other editor pickers, popup presentation,
selection history storage, and saved prompt expansion.

## Acceptance

- Matching prompts lead for bare `@` and typed queries, including when a task,
  file, or Plan ranks higher before prompt priority applies.
- The previous ranking determines order within each set of results. An
  unmatched prompt never enters the result list.
- The existing popup shows the planned order on desktop and phone. Touch
  selection still inserts the saved prompt into the draft.

## ASCII UI preview

### UI-01 · Mixed chat mention results

```text
@release results
+-------------------------+
| Draft release notes     |
| Release task            |
| draft-release.md        |
+-------------------------+
```

See the [full preview](plan.md#ascii-ui-preview). The desktop and phone list order
covers `AC-UI-COMPOSER-MENTION-RECENCY-001.8` and `.9`.

## Verification

Run from the repository root. Start the two browser runs in sequence. Reuse the
workspace install if it is already current. On this NixOS host, the browser
runs used the host Playwright libraries and a loopback test backend.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test -- \
  lib/chat-mention-recency.test.ts components/task/chat/tiptap-suggestion.test.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/mention-recency.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome \
  tests/chat/mobile-mention-recency.spec.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings \
  lib/chat-mention-recency.ts lib/chat-mention-recency.test.ts \
  e2e/tests/chat/mention-recency.spec.ts e2e/tests/chat/mobile-mention-recency.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/lib/chat-mention-recency.ts`
- `apps/web/lib/chat-mention-recency.test.ts`
- `apps/web/e2e/tests/chat/mention-recency.spec.ts`
- `apps/web/e2e/tests/chat/mobile-mention-recency.spec.ts`
- `docs/public/developer-tools.md`

## Dependencies

None.

## Risks

- The no-history path currently returns early. The test for bare `@` must
  exercise that path.
- A browser check can pass with an incomplete candidate list. Assert the
  competing task rows are present before checking the prompt position.
- Prompt fixtures need unique names and cleanup through the existing API
  fixture pattern.

## Parallelism

Sequential.

## Inputs

- [Requirements](../../specs/ui/requirements/composer-mention-recency.md)
- [System design](../../specs/ui/system-design/composer-mention-recency.md)
- Existing `TipTapInput` rank call and desktop and phone mention recency tests.

## Results

The three changed unit assertions and both browser scenarios failed at the
expected ordering checks before the ranking change.

| Verification command | Result |
| --- | --- |
| `pnpm install --frozen-lockfile` | Passed |
| `pnpm test` with the two files above | 30 tests passed |
| `pnpm e2e:run --host --project chromium tests/chat/mention-recency.spec.ts` | 1 test passed on a fresh build |
| `pnpm e2e:run --host --no-build --project mobile-chrome tests/chat/mobile-mention-recency.spec.ts` | 1 test passed with the same build |
| `pnpm run typecheck` | Passed |
| `pnpm exec oxlint` with the four files above | Passed |
| `node --test scripts/validate-public-docs.test.mjs` | 63 tests passed |
| `node scripts/validate-public-docs.mjs` | 59 pages validated |
| `python3 scripts/list-docs.py validate` | Passed |
| `python3 scripts/lint-spec-files.py --all` | Passed |
| `git diff --check` | Passed |
