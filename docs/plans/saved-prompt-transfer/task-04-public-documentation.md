---
id: "04-public-documentation"
title: "Public documentation"
status: done
wave: 3
depends_on: ["02-prompt-transfer-mcp-tools", "03-prompt-transfer-settings-ui"]
plan: "plan.md"
requirements:
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-001
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-002
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-004
acceptance_criteria:
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.2
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.6
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.2
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.3
  - AC-TASKS-SAVED-PROMPT-TRANSFER-004.5
system_design:
  - ../../specs/tasks/system-design/saved-prompt-transfer.md
---

# Task 04: Public documentation

## Summary

Document prompt Export All, row Export, Import, and the two MCP tools for
users, including the document format and the skip-existing rule.

## In scope

- An "Import and export" section in the public prompts documentation that shows
  the `kandev_prompts` document and explains that existing names are skipped.
- `export_shared_prompts_kandev` and `import_shared_prompts_kandev` in the
  shared prompt section of the MCP documentation and in the docs coverage list.
- A cross-link from the workflow import and export page.

## Out of scope

- Screenshots and video.

## Acceptance

1. The public docs describe Export All, row Export, Import, the document
   format, the skip rule, and the rejection cases.
2. The MCP documentation describes both tools, their arguments, results, and
   permission. Documentation checks pass.

## Verification

```bash
python3 scripts/list-docs.py validate
```

## Likely files

- `docs/public/prompt-sync.md`
- `docs/public/workflow-import-export.md`
- `docs/public/automation-and-mcp.md`
- `docs/public/coverage.json`

## Dependencies and risks

Depends on Tasks 02 and 03 for final tool descriptions and UI labels.

## Results

Done. `docs/public/prompt-sync.md` gained an "Import and export" section:
the `kandev_prompts` document format (version 1, empty list valid), Export
all and row Export with Copy/Download (`prompts.yaml`), Import with file
upload or pasted YAML, the skip-existing rule, and the rejection cases
(invalid document, duplicate names, 2,000-prompt limit, 8 MiB body limit).
`docs/public/automation-and-mcp.md` gained a "Transfer saved prompts"
subsection documenting both tools: arguments, read-only export, `org.config.manage`
import, and the shared create/skip/rejection rules. `docs/public/workflow-import-export.md`
cross-links to the prompt document. `docs/public/coverage.json` lists both
tools under `automations-and-external-mcp`. Verification passed:
`python3 scripts/list-docs.py validate`, `node scripts/validate-public-docs.mjs`
(59 pages), and `node --test scripts/validate-public-docs.test.mjs` (63 tests).
