---
id: "01-bound-native-retry-wait"
title: "Bound the wait for an agent-owned retry"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001
acceptance_criteria:
  - AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.26
  - AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.32
system_design:
  - ../../specs/platform/system-design/provider-response-attempt-recovery.md
---

# Bound native retry wait

Preserve the existing adapter, prompt generation and structured evidence
boundaries. Use one configurable deadline per observed retry episode, and keep
routing policy separate from the transport wait.

## Verification

An in-process ACP peer covers natural completion, 429 and 503 timeout with
one cancellation, and rejection of local errors as remote acknowledgements.
Focused tests also cover repeated notices, provider cooldown evidence and
configuration parsing.
