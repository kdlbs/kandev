---
id: "07-isolate-e2e-pnpm"
specification_version: 1
title: "Isolate E2E pnpm installation"
status: done
wave: 5
depends_on: ["06-gates"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-013
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-013.6
system_design:
  - ../../specs/platform/system-design/change-aware-ci.md
---

# Isolate E2E pnpm installation

The E2E build and its retry both stopped at pnpm setup because the installer could not remove a directory under the shared runner home.

Put each E2E pnpm installation under the runner job's temporary directory. Keep the existing package version, dependency cache, and required E2E gates. Verify every pnpm setup step with the workflow contract test.
