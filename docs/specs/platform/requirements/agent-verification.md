---
status: active
system: platform
created: 2026-12-14
owners:
  - kandev
---

# Agent verification requirements

## Overview

Platform owns shared repository validation. Contributors need to reproduce a result, judge the experience and resume unfinished verification. Feature owners define the expected behavior.

## Terminology

A journey is a user goal exercised through its actual entry point. Evidence records what happened on the revision under review.

## Requirements

### REQ-PLATFORM-AGENT-VERIFICATION-001: Review usability and visual quality

**Intent:** Catch friction and visual regressions even when assertions pass.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-VERIFICATION-001.1:** Both /verify and /qa shall inspect the rendered journey for UI changes and report separate simplicity and visual verdicts with concrete observations for each affected layout.
- **AC-PLATFORM-AGENT-VERIFICATION-001.2:** A confusing primary action, unnecessary step, unreadable content or broken layout shall trigger a finding with reproduction and impact. Missing required views shall block a pass. Purely cosmetic preferences may remain suggestions.

### REQ-PLATFORM-AGENT-VERIFICATION-002: Resume and verify work orders

**Intent:** Make completion auditable across sessions.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-VERIFICATION-002.1:** Each required scenario shall identify a criterion, setup, action, observable effect and check. Only current passing evidence for every required scenario permits completion.
- **AC-PLATFORM-AGENT-VERIFICATION-002.2:** An interrupted work order shall preserve completed work, evidence, remaining work, blockers and next action so a new session can resume without chat history.

### REQ-PLATFORM-AGENT-VERIFICATION-003: Resolve execution order

**Intent:** Make the next safe action discoverable.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-VERIFICATION-003.1:** A read-only query shall distinguish ready, active, resumable, paused and blocked work and explain unmet start or finish constraints.
- **AC-PLATFORM-AGENT-VERIFICATION-003.2:** Validation shall identify ambiguous references, cycles, inconsistent checklists, invalid traceability and missing results without modifying historical packages.

### REQ-PLATFORM-AGENT-VERIFICATION-004: Exercise isolated journeys

**Intent:** Give reviewers repeatable access to realistic states.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-VERIFICATION-004.1:** An operator shall be able to launch a disposable instance, establish usable readiness, seed a known state, inspect failures and clean up owned resources without affecting live data.
- **AC-PLATFORM-AGENT-VERIFICATION-004.2:** An operator following the feature map shall be able to exercise task creation, conversation and interrupted session recovery from a clean start and verify their effects.

### REQ-PLATFORM-AGENT-VERIFICATION-005: Preserve trustworthy evidence

**Intent:** Keep conclusions reproducible as the application changes.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-VERIFICATION-005.1:** Each run shall retain sanitized observations, failures, retries and available artifacts after teardown. A successful retry alone shall not resolve unexplained instability.
- **AC-PLATFORM-AGENT-VERIFICATION-005.2:** Risk-based QA shall exercise applicable failure modes and report product, harness, environment and guidance failures separately. Maintenance shall check journeys live and flag regressions without redefining expected behavior.

## Out of scope

Hosted review policy, production data, automatic delegation and product UI redesign.
