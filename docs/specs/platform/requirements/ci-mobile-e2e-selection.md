---
status: draft
system: platform
created: 2027-01-01
owners:
  - kandev
---

# CI mobile E2E selection requirements

## Overview

Maintainers need shorter full review runs when a pull request cannot change what
a phone renders. This is a reviewed exclusion under criterion 013.5 of the
[CI performance requirements](ci-performance.md).

## Requirements

### REQ-PLATFORM-CI-MOBILE-E2E-SELECTION-001: Backend-only pull requests skip mobile E2E

**Intent:** Stop repeating the browser suite on a phone profile for backend-only changes.

#### Acceptance criteria

- **AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.1:** A pull request shall skip the mobile browser projects only when it changes backend Go source and every changed path is backend, plugin SDK, documentation or release-note content.
- **AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.2:** Pushes to `main`, merge groups, manual runs, the repository full-coverage override and unverifiable candidates shall keep mobile coverage.
- **AC-PLATFORM-CI-MOBILE-E2E-SELECTION-001.3:** Desktop and container coverage shall be unchanged, and completeness checks shall expect exactly the scheduled cases.

## Out of scope

- Changes to mobile specs, devices, shard counts or retries.

## Implementation plans

- [Mobile E2E selection](../../../plans/mobile-e2e-selection/plan.md)
