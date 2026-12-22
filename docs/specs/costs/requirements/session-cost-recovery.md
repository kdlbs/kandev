---
status: draft
system: costs
created: 2026-12-22
owners:
  - kandev
---

# Session Cost recovery and visibility

## Overview

A developer should be able to leave a large local import running, understand what reached Stats and still see useful session prices during recovery. Costs owns these semantics across the host and Session Cost. Extend [usage import](usage-history-import.md) and [startup recovery](usage-history-startup.md). A partial price is the sum of supported amounts with some usage still unpriced. A checkpoint records confirmed progress that survives a restart.

## Requirements

### REQ-COSTS-SESSION-RECOVERY-001: Recoverable usage and truthful costs

**Intent** — Make completed work, remaining work and pricing gaps visible without exposing private session data.

#### Acceptance criteria

- **AC-COSTS-SESSION-RECOVERY-001.1:** An import exceeding five minutes overall shall keep advancing through durable batches. After an interruption or backend restart, authorized pending work shall resume without recharging any shared or previously committed usage. Exhausted retries shall identify the failed stage and offer Resume.
- **AC-COSTS-SESSION-RECOVERY-001.2:** Claude, OpenCode and Codex sessions shall show authorized saved or native measurements where available and support bounded local estimates for verified sources. Unknown or inaccessible sources shall give accurate guidance without naming another provider or suggesting an enabled setting.
- **AC-COSTS-SESSION-RECOVERY-001.3:** Accepted usage after a gap shall reach the original session across resume and late delivery. Users shall see when saved totals are stale. A verified historical price may fill a gap exactly once. An unknown price shall stay unknown when no applicable evidence exists.
- **AC-COSTS-SESSION-RECOVERY-001.4:** The header shall show the known subtotal and its price quality, including partial models. Estimated, reported, partial, fully unavailable and genuine zero shall be distinct. The composer shall hide optional zero rows and retain accessible cost details.
- **AC-COSTS-SESSION-RECOVERY-001.5:** During import the user shall see the current operation, elapsed time, latest activity, progress in measured units, retries and a defensible ETA or an explanation. Diagnostics shall omit paths, identifiers, arguments and transcript contents.
- **AC-COSTS-SESSION-RECOVERY-001.6:** The settings page shall explain that tracking saves new usage and optional import adds prior eligible usage to the Kandev database for Stats. After saving collection changes users shall immediately see correct import availability without reloading. The selected workspace and permission scope shall be respected.

## Exclusions

Workflow analytics (#6029), provider billing reconciliation, reading arbitrary transcript directories, changing retention preferences and automatic historical imports are outside this capability. Preserve existing workspace authorization, deletion, provenance and privacy rules.
