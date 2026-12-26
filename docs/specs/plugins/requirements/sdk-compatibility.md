---
status: active
system: plugins
created: 2026-12-26
owners:
  - kandev
---

# SDK contract compatibility requirements

## Overview

Plugin maintainers need to detect a breaking edit before publishing a candidate.
Plugins owns this comparison of public contracts. [SDK distribution](sdk-distribution.md)
owns installation, version rules and release acceptance.

## Terminology

The baseline is an explicitly selected released SDK revision. A candidate is
the proposed successor, including changes accumulated before its release.

## Requirements

### REQ-PLUGINS-SDK-COMPATIBILITY-001: Candidate assessment

**Intent** Give authors a reproducible upgrade decision against a known baseline.

#### Acceptance criteria

- **AC-PLUGINS-SDK-COMPATIBILITY-001.1:** Repeated comparisons shall identify
  both revisions and report unchanged contracts, additions such as an optional
  UI control or a fresh protocol field, and breaks such as a removed optional
  method, a newly required prop or a renumbered field. A break shall remain
  visible alongside additions. Unavailable or inconclusive evidence shall
  prevent a successful compatibility verdict.
- **AC-PLUGINS-SDK-COMPATIBILITY-001.2:** Maintainers shall see the affected
  contract and any inadequate change declaration or version increase.
  Upgrade guidance shall identify dependency owners, the replacement,
  support window, removal approval and recovery path before retiring an API.
- **AC-PLUGINS-SDK-COMPATIBILITY-001.3:** An independent plugin shall compile
  against packaged public Go and frontend SDKs, retain the older host path
  when optional UI features are absent and reject an insufficient host
  minimum. A missing dependency shall leave verification incomplete until
  the author restores it and reruns the check.

## Out of scope

Runtime behavior, exhaustive Go source compatibility, release automation,
distribution changes, new provider APIs and rendered UI.

## Implementation plan

[SDK compatibility](../../../plans/plugin-sdk-compatibility/plan.md)
