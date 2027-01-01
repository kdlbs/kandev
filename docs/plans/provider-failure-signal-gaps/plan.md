---
created: 2026-12-03
status: complete
requirements:
  - REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-001
  - REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-002
  - REQ-AGENTS-DYNAMIC-LAUNCH-FAILURE-001
system_design:
  - ../../specs/agents/system-design/provider-failure-signal-gaps.md
  - ../../specs/agents/system-design/dynamic-launch-failure-classification.md
legacy_specs: []
---

# Implementation Plan: Provider Failure Signal Gaps

## Overview

Three provider failures were visible to Kandev but did not reach routing:

- An ACP prompt that returned normally after a quota notice completed as a
  success. The adapter now recognizes a quota-only reply after the prompt
  returns and sends the diagnostic and failure on the ordered agent stream.
- A startup failure was classified for the execution profile id, which has no
  provider rules. It is now classified for the agent type the startup failure
  carries.
- The OpenCode stderr adapter dropped seconds-only resets and cut resets whose
  units were joined by "and".

No API, schema, setting, or frontend change is required.

## Tasks

- [task-01-provider-failure-signal-gaps.md](task-01-provider-failure-signal-gaps.md)
