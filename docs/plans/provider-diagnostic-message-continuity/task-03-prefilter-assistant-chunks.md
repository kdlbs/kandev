---
id: "03-prefilter-assistant-chunks"
title: "Skip provable non-matches in ACP assistant chunks"
status: done
wave: 3
depends_on:
  - "01-separate-evidence-and-transcript"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001
acceptance_criteria:
  - AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.20
  - AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.21
system_design:
  - ../../specs/platform/system-design/provider-error-recovery-03.md
---

# Task 03: Skip Provable Non-Matches in ACP Assistant Chunks

Keep the marker boundary and downstream evidence behavior. Skip the full classifier
when an assistant text chunk lacks any required rule evidence. Retain full
classification for uncertain text and keep structured and terminal paths unchanged.

## Verification

At base `c1dfc97ff4dc`, the candidate passed the routingerr stream predicate,
ACP assistant diagnostic marker, and lifecycle message identity regressions.
An isolated overlay with #5671 also passed ACP split, quota, and marker checks
and the routingerr OpenCode credit fixtures.

Four candidate microbenchmark repetitions yielded median component times of
92.5 to 24.8 us per English chunk, 56.7 us to 0.149 us per Korean chunk, and
56.0 to 17.1 us per mixed chunk. The Korean predicate allocated zero times.
These are component measurements. The preceding three-mode experiment and
its method are recorded in the [#5314 benchmark comment](https://github.com/kdlbs/kandev/pull/5314#issuecomment-7403485995).

The follow-up compares the gated result with the full stream classification
policy for every text-bearing frame in the shared ACP replay corpus across
catalogued providers. Relative quota notices remain turn-level evidence.
Optional, repeated, and uncovered regexp branches have dedicated cases.
