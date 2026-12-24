---
status: active
system: platform
created: 2026-12-22
owners:
  - kandev
---

# Go package impact evidence

## Overview

Maintainers evaluating [change-aware CI](ci-performance.md#req-platform-ci-performance-013-change-aware-pr-verification)
need to know which backend failures a proposed package set would miss.
A proposal is a projection. An observation records what actually ran.

### REQ-PLATFORM-GO-IMPACT-001: Compare against full backend verification

- **AC-PLATFORM-GO-IMPACT-001.1:** For historical draft and ready PRs with verified base and tested merge revisions, show affected packages and reasons across both revisions, including indirect consumers, internal and external tests, embedded inputs and platform or build variants. Shared, structural, ambiguous or unavailable inputs retain full coverage with an explanation.
- **AC-PLATFORM-GO-IMPACT-001.2:** Account for every ordinary partition, the dedicated SQLite cohorts and applicable specialized and platform checks separately. Distinguish observed success, failure, skip, missing proof and justified inapplicability. Reject incomplete, duplicate, inconsistent or unrelated evidence. Identify unavailable inputs before comparison. Re-evaluate only with verified replacement evidence.
- **AC-PLATFORM-GO-IMPACT-001.3:** Expose any failure outside the proposal, including one followed by a successful retry. Preserve known misses even in a partial comparison. Neither incomplete evidence nor a miss can support narrowing.
- **AC-PLATFORM-GO-IMPACT-001.4:** Evaluate offline using existing run evidence and share graph discovery across partitions. Report measured analysis time, CPU, peak memory and input volume before considering any live integration. Preserve current tests, required outcomes, full overrides, integration coverage and runner allocation even when observation fails. Never present proposed omissions as measured savings.

## Exclusions

No live CI changes, new instrumentation, activation, changes to package boundaries, lint, test selection, cache policy,
capacity or profiling. General CI benchmarks and cache diagnostics belong to B1.

## Implementation plans

[Go package impact](../../../plans/go-package-impact/plan.md)
