---
created: 2026-12-17
status: implemented
requirements:
  - REQ-AGENTS-ZCODE-001
  - REQ-AGENTS-ZCODE-002
system_design:
  - ../../specs/agents/system-design/zcode-acp-agent.md
legacy_specs: []
---

# ZCode provider readiness

## Overview

Repair the [existing ZCode contract](../../specs/agents/requirements/zcode-acp-agent.md).
The bridge advertised a fallback GLM-5.3 with zero providers. The shell
launcher hid the catalog, and Kandev skipped the bridge's credential check.
Even with a visible catalog, missing account setup prevented model selection.

## Scope and technical approach

Follow the [model selection design](../../specs/agents/system-design/zcode-acp-agent.md#model-selection).
Resolve the launcher on the executor, then check advertised
credentials before accepting a provisional catalog in the adapter and utility executor.
Keep provider IDs opaque. No saved data, UI, native restore or login changes.

| Peer | Expected behavior | Proof |
| --- | --- | --- |
| ZCode ACP with the credential method and a single BigModel choice | Check readiness before using model options | Wire tests and isolated bridge run |
| Local or mixed catalogs, other agents or missing method | Keep existing handshake | Negative wire cases |

## Decisions

On 2026-12-17, under the user’s advance design approval, the readiness
scenario for AC-AGENTS-ZCODE-001.2 and AC-AGENTS-ZCODE-002.4 moved from
a universal pre-session check to checking the provisional catalog before
binding. A keyless local provider reproduced the same credential rejection.
Recheck local, mixed and fallback catalogs through probe and inference.

The review exposed a risk of passing backend Node paths to remote tasks.
Agentctl now resolves both paths from the executor environment.

## Tests

The catalog and readiness scenarios in the order cover discovery, exact
selection and recovery at the process and protocol boundaries.

## Work orders

- [x] [Task 01. Restore ZCode provider discovery and check readiness](task-01-startup.md)

## Verification results

The [order](task-01-startup.md#results) passed the race, lint, documentation and isolated bridge checks. No paid inference or account change was performed.

## Risks

A refreshed provider ID can require explicit reselection. Local account
presence cannot confirm a subscription or successful inference.
