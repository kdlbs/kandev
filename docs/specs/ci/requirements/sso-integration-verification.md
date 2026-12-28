---
status: active
system: ci
created: 2026-12-26
owners:
  - kandev
---

# Team SSO integration verification requirements

## Overview

Contributors need routine review feedback without starting the SSO integration matrix. Maintainers need admitted SSO verification to finish faster and use fewer runner minutes while producing the same compatibility and rollback evidence. CI owns the verification and admission contract. Auth owns Team SSO and binary rollback behavior. See [review-first verification](review-first-verification.md), [Team SSO](../../auth/requirements/team-sso.md), and [binary rollback](../../auth/requirements/sso-binary-rollback.md).

## Requirements

### REQ-CI-SSO-001: Scoped and measurable verification

- **AC-CI-SSO-001.1:** Every direct PR shall consume zero SSO matrix, browser, focused-selector, or build-preparation runner minutes, independent of `KANDEV_REVIEW_FIRST_CI`. When the three direct SSO jobs are all skipped, the SSO verdict job shall also be skipped without runner allocation. A fresh authorized Full CI request shall require SSO when impact matches or cannot be determined. Applicable automatic non-PR and manual runs shall retain full coverage. A failed, cancelled, incomplete, or stale applicable SSO result shall confer no Full CI success.
- **AC-CI-SSO-001.2:** A matched comparison shall show lower full SSO elapsed time and aggregate runner minutes, with runner-queue and workflow-concurrency delays reported independently. Report the time from the direct PR event to the six quick results separately from time after Full CI admission. The goals are under 10 minutes for routine review checks and under 25 minutes for admitted full SSO including its verdict. These are performance goals. All required checks still apply above either goal.

### REQ-CI-SSO-002: Complete and attributable evidence

- **AC-CI-SSO-002.1:** A full result shall prove upgrades from three baselines: before Team SSO (order 01), the current Stable storage shape (order 04) and the expanded storage that `main` builds created (order 05). Each baseline shall retain five populated SQLite mode cells and five PostgreSQL 19 mode cells, with matched historical, control, and candidate boot and comparison checkpoints. CI shall run no historical upgrade matrix for orders 02 and 03. Their recovery, grant and negative-control tests stay in every full result. Every automatic upgrade job shall keep its ten populated cells until the consumers of that contract accept a migration and equivalence is proven. SSO CI shall run one PostgreSQL major, the latest stable (19), and shall retain the engine-dependent auth, recovery, and guard evidence on it. Full results shall retain exact grant, refresh, persistence, browser, focused prerequisite, negative-control, and rollback coverage. The release-to-candidate-to-release distribution regression retains its own pinned-binary proof.
- **AC-CI-SSO-002.2:** Every reused build shall bind its bytes to the exact source, effective build inputs, producer and execution scope. Failed verification of provenance, missing or extra results, unexpected skips, and wrong checkpoint or revision data shall block success. An eligible fresh rebuild may supply new proof when cached material is unavailable. PR builds and reports shall stay within read-only candidate execution and shall confer no executable inputs on trusted workflows.

## Out of scope

- SSO activation, provider behavior, separate release-upgrade summary tests, and Order 06 integration implementation.
- Review-first check removal, gate-publisher redesign, and runner fleet configuration.
