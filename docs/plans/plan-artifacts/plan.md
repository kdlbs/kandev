---
created: 2026-12-23
status: implemented
requirements:
  - REQ-PLATFORM-PLAN-ARTIFACTS-001
system_design:
  - ../../specs/platform/system-design/plan-artifacts.md
---

# Keep media and dumps out of plan packages

## Overview

Implement the [plan file policy](../../specs/platform/requirements/plan-artifacts.md)
and [shared validator design](../../specs/platform/system-design/plan-artifacts.md)
as one change. Prove the Git snapshot comparison first, wire it into both
entry points, then align ignore patterns and contributor guidance.

## Work orders

- [x] [Enforce plan artifact limits](task-01-guard.md)

## Risks and verification

The local index may differ from disk and a queue batch may span several
commits. Exercise both in disposable repositories, including failures and
recovery, then check the hook, workflow and guidance together. No UI changes,
new dependencies, branch protection edits, history cleanup or publication.
