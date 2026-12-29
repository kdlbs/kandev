---
status: active
system: costs
created: 2026-12-21
owners:
  - kandev
---

# Usage history at restart

## Overview

Costs owns the lifetime of retained measurements and what readers can report during recovery.
This lifecycle extends [retained history](usage-history.md) and
[live estimates](usage-history-import.md) across installation restarts.

## Requirements

### REQ-COSTS-USAGE-STARTUP-001: One effective choice

**Intent** — An operator can rely on the same privacy setting across writers and readers.

#### Acceptance criteria

- **AC-COSTS-USAGE-STARTUP-001.1:** After restart, explicit environment settings shall lock and outrank saved Settings, which shall outrank configured defaults. Until restart a Settings change shall leave running behavior unchanged. E2E defaults on; production and development default off. Explicit saved or environment opt-outs remain effective. The production default on is a future requirement, drafted in [workflow usage consistency](workflow-usage-consistency.md).
- **AC-COSTS-USAGE-STARTUP-001.2:** With history off, retained admission, collection, import, projection, Stats token usage and retained plugin access shall stop even on a previously enabled installation. Native conversation accounting and authorized live estimates shall remain available. Existing retention, deletion completion and explicit scope erasure rules shall still apply.
- **AC-COSTS-USAGE-STARTUP-001.3:** If settings cannot be resolved or activation fails, startup shall fail safely. Shutdown, restore and cancellation shall stop background writes before closing storage.

### REQ-COSTS-USAGE-STARTUP-002: Automatic recovery

**Intent** — Users can recover eligible usage simply by restarting the upgraded application.

#### Acceptance criteria

- **AC-COSTS-USAGE-STARTUP-002.1:** An enabled restart shall resume interrupted adoption and publish surviving eligible events exactly once across repeated boots and concurrent new usage. Users shall need no additional toggle, data repair, import or plugin. Missing history shall remain a gap and erased usage shall stay erased.
- **AC-COSTS-USAGE-STARTUP-002.2:** Desktop and phone users shall see the accepted contribution in conversation usage and Stats with or without Session Cost. Where installed, the toolbar shall converge on the corresponding authorized saved amount, preserving cost basis and source ownership.

### REQ-COSTS-USAGE-STARTUP-003: Honest cost during preparation

**Intent** — Users can tell which amount is available and when to retry.

#### Acceptance criteria

- **AC-COSTS-USAGE-STARTUP-003.1:** During preparation the toolbar shall prefer a still-authorized last complete result marked as updating. Without one it shall show an explicitly labelled live estimate for an eligible locally measurable session. Missing or unsafe evidence shall yield a reason without invented zero, disclosure or broad history collection. Estimates shall never become saved charges.
- **AC-COSTS-USAGE-STARTUP-003.2:** On desktop and phone, preparation shall end in fresh data or a finite wait with actionable feedback and accessible retry. Failures shall remain distinct from preparation. Changing sessions or losing access shall remove obsolete results.

## Out of scope

Workflow analytics, billing policy changes, recovery of destroyed data and new collection rights.
