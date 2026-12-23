---
status: draft
system: platform
created: 2026-12-21
owners:
  - kandev
---

# Playwright source coverage requirements

## Overview

Platform owns the evidence maintainers use to assess repository verification.
A journey is one native Playwright case in one project. Its observations describe
what ran in the browser for a particular web build. Absence of an observation
never establishes independence from a source change.

## Requirements

### REQ-PLATFORM-PLAYWRIGHT-COVERAGE-001: Web execution evidence

Maintainers need to distinguish code exercised by a journey from code shipped
to all browsers before evaluating [change impact](ci-performance.md).

#### Acceptance criteria

- **AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.1:** Given opted-in Chromium execution
  and build evidence, maintainers shall see normalized original repository
  TS and TSX paths for executed ranges. Loaded-only code, startup and broadly
  shared execution shall remain distinguishable from journey-specific execution.
- **AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.2:** Enabled observations shall begin before
  application navigation, retain execution across reloads and participating
  pages, and isolate projects, cases and retries. Missed lifecycles, unsupported
  browsers, missing or mismatched maps and collection errors shall produce
  explicit unknowns. A subsequent healthy attempt shall collect independently.
- **AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.3:** Only a profiled, trusted, successful full
  main run with verified source, build, catalog, shard and attempt lineage
  shall supply a versioned source-to-journey index. Missing, stale, duplicate,
  conflicting or partial evidence shall remain unknown at the affected scope.
  Consumers shall distinguish retries and skips from first-pass observations.
- **AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.4:** Exported observations shall be
  bounded and exclude source text, raw maps, sensitive data and runtime URLs.
  Collection or reporting failure shall preserve existing test outcomes, required
  gates and execution budgets for all events including drafts and full main.
- **AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.5:** Maintainers shall be able to
  reproduce a comparison with collection disabled and enabled, inspect overhead,
  artifact bytes, mapping completeness and feature overlap, and distinguish
  local measurements, unknowns and hosted results.
- **AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.6:** Ordinary CI shall leave runtime
  profiling off in normal and container shards, including full main pushes.
  Unprofiled runs shall skip coverage compaction, index computation and upload,
  even with valid build maps or stale output. Full main builds shall retain
  private lookup generation and verification. Explicit local collection shall
  remain available on the same build without changing mandatory results.

## Out of scope

No prediction, selection, suppression, policy activation, backend instrumentation,
new infrastructure, runner changes, external bursts, Nx migration or UI changes.

## Implementation plans

- [A1 observational collection](../../../plans/playwright-source-coverage/plan.md)
