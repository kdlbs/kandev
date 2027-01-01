---
status: draft
system: system-page
created: 2026-12-17
owners:
  - kandev
---

# Retaining reusable Go build data

## Overview

System page owns installation storage maintenance. This proposal extends
[Go cache reclamation](go-cache-reclamation.md) for continuously busy hosts.
It preserves the opt-in boundary and direct deletion policy. A hot entry is
one whose last reported use falls within the preceding hour. Go's timestamps
are approximate. Exact per-file LRU remains excluded. The draft
[storage cleanup reliability](storage-cleanup-reliability.md) defines how an
unmet target is reported.

## Requirements

### REQ-SYSTEM-PAGE-GO-RETENTION-001: Selective reclamation

#### Acceptance criteria

- **AC-SYSTEM-PAGE-GO-RETENTION-001.1:** When eligible bytes exceed the configured trigger, cleanup shall reclaim older use periods first and stop after the first whole entry that brings eligible bytes to or below 75 percent of the trigger. At or below the trigger it shall leave entries intact.
- **AC-SYSTEM-PAGE-GO-RETENTION-001.2:** At 10 percent or more available capacity on the cache volume, cleanup shall preserve hot entries and report any unmet target. Below 10 percent it may use hot entries last if the trigger is exceeded. Unknown capacity shall preserve hot entries. A new or refreshed entry, protected corpus, foreign mount or replaced directory shall survive stale cleanup decisions.
- **AC-SYSTEM-PAGE-GO-RETENTION-001.3:** A scheduled pass that exhausts only its entry budget shall receive a bounded opportunity to continue within one minute while still authorized. Cancellation, changed policy, real errors or repeated lack of progress shall stop early continuation. Another resource shall never run early as a side effect.

### REQ-SYSTEM-PAGE-GO-RETENTION-002: Repeatable local builds

#### Acceptance criteria

- **AC-SYSTEM-PAGE-GO-RETENTION-002.1:** Repository lint and cache probes shall preserve effective tool wrappers, package limits and explicit path preferences. Matching trimmed builds and test packages in two worktrees shall reuse artifacts. Changed inputs shall invalidate them.
- **AC-SYSTEM-PAGE-GO-RETENTION-002.2:** Maintainers shall be able to identify which package variants consume the most shared space and distinguish path differences from changed build inputs without cleaning the shared cache or exposing workspace paths.

## Exclusions

No new control, permission, default schedule, host configuration, exact disk
quota or automatic build retry. Shared temporary directories remain outside
Go-cache cleanup. See [design](../system-design/go-cache-retention.md) and
[work orders](../../../plans/go-build-capacity/plan.md).
