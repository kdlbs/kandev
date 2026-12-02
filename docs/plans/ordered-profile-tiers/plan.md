---
status: done
created: 2026-10-15
requirements:
  - REQ-AGENTS-ORDERED-TIERS-001
system_design:
  - ../../specs/agents/system-design/ordered-profile-tiers.md
---

# Ordered profile tiers

## Overview

A dynamic profile tries its candidates strictly one after another. Users who
mix several accounts of the same class want to group them, spread work inside a
group, and prefer the account with the most allowance left before its reset.
Add opt-in ordered tiers with saved-order, round-robin and pace selection on the
existing dynamic routing engine, off by default.

## Technical approach

Reuse dynamic profiles, `RulesJSON`, generation claims, circuits and failure
policy. Tier data lives in the candidate's opaque `selection` subdocument. The
engine traverses tiers lazily with a durable no-revisit chain, round-robin reads
committed selection ordinals, and pace reads the existing subscription usage
cache through a background refresher. No new engine, queue or policy table.

## Work orders

- [x] [01: Ordered tier slice](task-01-ordered-tiers.md)
- [x] [02: Committed round-robin and native route owners](task-02-round-robin.md)
- [x] [03: Pace ranking from subscription usage](task-03-pace.md)

## ASCII UI preview

UI-01: existing dynamic profile editor with the feature enabled; same wrapping
composition on desktop and phone.

```text
Tier 1  Candidate A    [up] [= off/disabled] [down] [delete]
        Tier selection: [Saved order / Round-robin / Pace]
        After candidate failure: [Next eligible in this tier / Next tier]
Tier 1  Candidate B    [up] [= on]           [down] [delete]
Tier 2  Candidate C    [up] [= off]          [down] [delete]
        existing enabled control and failure policies on every row
```

Off keeps flat row numbers and hides the join and tier controls.

## Verification

Targeted Go tests in the dynamic engine, runtime resolver, settings controller,
SQLite repository, utility handlers and backendapp packages, plus the web tier
control test and typecheck.
