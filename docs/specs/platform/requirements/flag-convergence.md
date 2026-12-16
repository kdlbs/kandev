---
status: active
system: platform
created: 2026-12-15
owners:
  - kandev
---

# Runtime control convergence requirements

## Overview

Platform owns the operator controls shared by coordinator, routing and Office.
Reduce eight switches to three decisions while keeping domain permissions intact.

## Terminology

A level is the highest coordinator capability allowed on an installation.
It never grants a coordinator permission to exercise that capability.

## Requirements

### REQ-PLATFORM-CONVERGENCE-001: Coordinator level

**Intent:** Prevent contradictory phase selections.

**User story:** As an administrator I want to select a capability ceiling so that unattended work requires a deliberate choice.

#### Acceptance criteria

- **AC-PLATFORM-CONVERGENCE-001.1:** Upgrades shall preserve the effective level for all sixteen old combinations, including mixed environment and saved values. A missing prerequisite disables every higher level.
- **AC-PLATFORM-CONVERGENCE-001.2:** On desktop and phone, an administrator shall see one localized selector with five levels, the applied and pending state, restart guidance and reset. Locked or unauthorized writes and interrupted saves shall leave the prior state intact. After restart the UI, routes, tools and workers shall respect the same level.

### REQ-PLATFORM-CONVERGENCE-002: Parent capabilities

**Intent:** Remove separate switches for tier editing and Office failure handling.

**User story:** As an operator I want predictable upgrades so that enabling a parent preserves existing work.

#### Acceptance criteria

- **AC-PLATFORM-CONVERGENCE-002.1:** Dynamic routing shall include tier editing and selection. Existing flat profiles shall keep their order and fallback behavior. Dormant saved policies shall require explicit activation before changing selection. Disabled routing shall prevent tier execution.
- **AC-PLATFORM-CONVERGENCE-002.2:** Office shall await a session verdict before replacing failed work. A successor retains the claim, a confirmed failure triggers at most one replacement under the configured policy, and a missed event or restart shall converge through reconciliation. Disabled Office shall leave global scheduling unchanged.
- **AC-PLATFORM-CONVERGENCE-002.3:** Settings shall omit both child switches. Retired overrides shall be inert. Background work, canvases and SSH shall retain their existing defaults, independent disable paths and access checks.

## Out of scope

Graduating the three default-on candidates, granting new permissions, changing provider protocols and reorganizing other settings.
