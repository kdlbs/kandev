---
status: draft
system: platform
created: 2027-01-01
owners:
  - kandev
---

# CI PostgreSQL test selection requirements

## Overview

Maintainers need the PostgreSQL 16 jobs to prove PostgreSQL behavior without
repeating the tests that never open a database server. Platform owns this shared
CI contract. The reviewed package list and the
[CI performance requirements](ci-performance.md) still apply.

## Requirements

### REQ-PLATFORM-CI-POSTGRES-TEST-SELECTION-001: PostgreSQL jobs run PostgreSQL tests

**Intent:** Shorten the PostgreSQL 16 jobs without losing PostgreSQL coverage.

#### Acceptance criteria

- **AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.1:** The listed PostgreSQL 16 packages shall run every test that source analysis identifies as able to reach the test database, without a maintained test list. Database access the analysis cannot follow is a documented limitation. Tests that cannot reach it remain required in the ordinary and repository jobs.
- **AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.2:** When an ordinary or repository test in a listed package skips for lack of PostgreSQL and was not selected, the required backend check shall fail and name the test.
- **AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.3:** An empty selection, missing evidence or a selection that does not match the repository inventory shall block success.

## Out of scope

- The package list, the PostgreSQL 18 job and test code.

## Implementation plans

- [PostgreSQL test selection](../../../plans/postgres-test-selection/plan.md)
