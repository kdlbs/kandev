---
id: "02-work-orders"
title: "Resume and verify work orders"
status: done
wave: 2
depends_on: ["01-visual-review"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-VERIFICATION-002
acceptance_criteria:
  - AC-PLATFORM-AGENT-VERIFICATION-002.1
  - AC-PLATFORM-AGENT-VERIFICATION-002.2
system_design:
  - ../../specs/platform/system-design/agent-verification.md
---

# Task 02 Resume and verify work orders

## Summary

Update planning, SDD and orchestration together. Add scenario ownership, status transitions, replaceable resume notes and evidence records. Route visual journeys through the shared review guide without invoking a second broad suite.

## In scope

Resume and verify work orders under the mapped design section, including the checks below.

## Out of scope

Product UI changes, external publication and unrelated suite expansion.

## Acceptance

- Dry-run the template on a task creation flow. Interrupt after a passing create assertion and before reload. Resume from files alone and confirm missing reload evidence prevents completion. Check that later edits invalidate only affected evidence and that cancelled scope needs explicit reconciliation.
- Record observations and unresolved gaps alongside the command outcomes.

## Verification

```bash
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
```

## Files likely touched

.agents/skills/{plan,spec-driven-development,planner-orchestration}/SKILL.md, docs/specs/guide/plans-and-work-orders.md

## Dependencies

01-visual-review

## Risks

Duplicating the lifecycle checklist creates drift. Link the existing reference.

## Parallelism

Sequential.

## Inputs

[Design](../../specs/platform/system-design/agent-verification.md) and [implementation plan](plan.md).

## Results

23 harness tests, 207 files and catalog validation passed. Dry-ran a create-only checkpoint. Reload stays outstanding on resume, edited creation evidence requires a fresh check and removing scope requires reconciliation.
