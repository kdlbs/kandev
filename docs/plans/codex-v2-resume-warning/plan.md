---
created: 2026-12-20
status: implemented
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Codex resume warnings on ACP v2

## Overview

On December 20 the host applied Astra at 18:00:33.159 UTC. Delivery inbox
sequence 826 at .362 contained the Codex warning without startup_model or
operation_id. Without model evidence the lifecycle delivers it unconditionally.
The saved selector state remained Astra. The raw protocol version and frame
were unavailable, so the trace establishes the missing evidence but cannot
identify the original wire fields.

ACP v2 has a concrete gap that reproduces this payload. Its notice projection
only reads structured metadata and never binds the staged notice to the
attachment. The existing wire test supplies metadata. The earlier delayed
delivery fix covered the v1 adapter.

## Scope

Restore [provider notice behavior](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices)
for future resumes. Leave existing history, model selection, schema, prompt
timing and chat rendering unchanged.

## Technical approach

Apply the [startup warning design](../../specs/agents/system-design/acp-session-events.md#startup-model-warnings)
at v2 projection. Share the strict Codex matcher and preserve the host operation
on staged notices. Keep settlement and visibility in the lifecycle.

## ASCII UI preview

UI-01 applies to desktop and phone after resume and reload (003.9–003.11).
The existing warning wraps on narrow screens. No placeholder or flash.

```text
Confirmed Astra          Unresolved mismatch
Resumed agent Codex      Resumed agent Codex
                         [!] Original warning
[Continue working...]    [Continue working...]
```

## Tests

Force metadata-free v2 input and delayed projection in Go. Check replay,
replacement, later advice and missing confirmation independently.

## E2E tests

Use the existing desktop and mobile chat suites for live and reload behavior.
Their mock metadata cannot establish Codex wire compatibility.

## Work orders

- [x] [Restore evidence on ACP v2](task-01-restore-evidence.md) covers the adapter and verification.

## Verification results

Local implementation checks passed for the work order, including the focused
race suite and desktop and phone notice journeys. Results and hashed evidence
are recorded in the work order. Hosted CI remains for Draft PR.

## Risks

A broad title filter or lingering attempt ID could hide an intentional model
switch. Deliver uncertain cases and exercise identical text after commit.
