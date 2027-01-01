---
id: "05-evidence"
title: "Preserve trustworthy evidence"
status: done
wave: 5
depends_on: ["04-control"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-VERIFICATION-005
acceptance_criteria:
  - AC-PLATFORM-AGENT-VERIFICATION-005.1
  - AC-PLATFORM-AGENT-VERIFICATION-005.2
system_design:
  - ../../specs/platform/system-design/agent-verification.md
---

# Task 05 Preserve trustworthy evidence

## Summary

Add per-run evidence and risk-based triage to control-kandev and QA. Present readiness, findings and proof through existing Kandev rich output. Add on-demand maintain-verification for map and control drift.

## In scope

Preserve trustworthy evidence under the mapped design section, including the checks below.

## Out of scope

Product UI changes, external publication and unrelated suite expansion.

## Acceptance

- Exercise test_redaction, test_retry_history and test_teardown with synthetic secrets, broken links and a pass after failure. Run maintenance against the three pilots. Inject a stale map link and an unavailable prerequisite in disposable fixtures. Check classification and inspect retained artifacts after cleanup.
- Record observations and unresolved gaps alongside the command outcomes.

## Verification

```bash
node --test scripts/kdev-control.test.mjs
node scripts/kdev-control.mjs smoke --journeys all --json
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
```

## Files likely touched

.agents/skills/{control-kandev,qa,maintain-verification}/, scripts/kdev-control{,.test}.mjs

## Dependencies

04-control

## Risks

Evidence can contain private task data. Use synthetic fixtures, local private output and explicit redaction.

## Parallelism

Sequential.

## Inputs

[Design](../../specs/platform/system-design/agent-verification.md) and [implementation plan](plan.md).

## Results

Five control tests passed including broken links, missing journeys, failure then pass and private payload exclusion. Managed smoke passed three desktop cases and one phone case on the dirty tree based on 0e1d832901d5. Confirmed summary.json and report.md survived teardown without the raw report in run-cmAj7W. Harness checks passed. No provider credentials or real services were required.

Review verification ran the seven Node cases above. The maintenance check
rejected a stale map link as guidance drift. The missing-pnpm fixture
returned ENOENT in JSON and Markdown, identifying an unavailable environment
prerequisite rather than an application failure. The failed-attempt fixture
preserved the assertion category and a relative PNG link after deleting the
project output, excluded unrelated files and raw secrets, and kept the
later passing attempt separate. See task 04 for the missing-browser check.
The managed maintenance pass validated the map, ran three desktop journeys and one phone case, and retained both reports after teardown.
