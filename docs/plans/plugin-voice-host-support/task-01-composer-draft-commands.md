---
id: "01-composer-draft-commands"
title: "Composer draft commands"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-COMPOSER-DRAFT-COMMANDS-001
acceptance_criteria:
  - AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.1
  - AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.2
  - AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.3
  - AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.5
system_design:
  - "../../specs/plugins/system-design/composer-draft-commands.md"
---

# Task 01: Composer draft commands

Part of [plan.md](plan.md).

## Acceptance

- Plugin composers can insert a newline at the caret, clear the draft text and
  undo the plugin's own changes on every composer surface (AC ...001.1).
- Undo reverts the latest change made through the same capability, and
  repeated calls revert earlier ones (AC ...001.2).
- Clear keeps attachments, and undo after a clear restores the text and its
  chips (AC ...001.3).
- A submission or a host replacement of the draft discards the undo history, and
  an expired capability cannot change a replacement composer (AC ...001.5).

AC ...001.4 (several operations in one callback act in call order) has no test
that names it in this change, so it is not claimed.

## Verification

```bash
cd apps/web && pnpm exec vitest run lib/plugins/composer-capability.test.ts components/task/chat/tiptap-draft-operations.test.ts lib/plugins/sdk-contract.test.ts
```

## Results

- Result pending the run recorded in the change log.

## Files likely touched

- `apps/web/lib/plugins/composer-capability.ts`
- `apps/web/components/task/chat/tiptap-draft-operations.ts`
- `apps/web/components/creation-composer-draft.ts`
- `apps/web/lib/plugins/types.ts`
