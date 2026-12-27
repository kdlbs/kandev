---
created: 2026-12-18
status: complete
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-012
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Verification and delivery recovery

Prevent formatter changes after review, group related findings and route stale
approvals back to the assigned reviewer. Preserve independent QA and validate
the full private approval at delivery. This work covers repository tooling
and agent guidance only. It leaves product behavior and accounting unchanged.

Use an authorized draft PR to start expensive checks while the original
session reviews local evidence. Require live proof for this PR's harness
test step. Keep contributor permissions separate from maintainer actions.
The host Go lock and product workflow engine remain unchanged.

## Work orders

- [x] [Validate review and delivery handoffs](task-01-handoffs.md)
