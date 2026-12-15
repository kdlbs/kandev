---
status: active
system: ci
created: 2026-12-15
owners: [kandev]
---

# Walkthrough generation recovery

## Overview

CI owns retry authorization and model access during PR automation. The
[walkthrough contract](../../ui/requirements/pr-walkthrough.md) owns verified
output, publication and reviewer experience. This proposal clarifies free
model eligibility under AC-UI-PR-WALKTHROUGH-001.16 and .17.

## Requirements

### REQ-CI-WALKTHROUGH-RECOVERY-001: Recover interrupted generation

**Intent:** As a maintainer I want a current PR to recover from an interrupted
runner without restarting work I cancelled or exposing outdated PR context.

#### Acceptance criteria

- **AC-CI-WALKTHROUGH-RECOVERY-001.1:** After a failed first run with interrupted generation and no outcome report, CI shall request one fresh generation attempt for the same open, ready, authorized PR head. Verified recovery shall allow normal publication and linking.
- **AC-CI-WALKTHROUGH-RECOVERY-001.2:** CI shall skip automatic recovery for cancelled runs, superseded or ambiguous heads, revoked access, disabled automation, duplicate deliveries after retry, later attempts, handled model errors and unrelated failures. Failed recovery shall remain visible without publishing incomplete output or starting a retry loop.

### REQ-CI-WALKTHROUGH-RECOVERY-002: Skip exhausted free capacity

**Intent:** As a contributor I want generation time spent on models that can
still serve the request.

#### Acceptance criteria

- **AC-CI-WALKTHROUGH-RECOVERY-002.1:** When the selected free provider explicitly reports exhaustion across its free tier, all remaining models sharing that allowance shall become ineligible for this generation. CI shall proceed directly to the existing Go fallback within the remaining budget and record the reason without credentials.
- **AC-CI-WALKTHROUGH-RECOVERY-002.2:** Model-specific or ambiguous quota, rate limits and availability failures shall preserve normal free rotation. Unrelated messages shall never authorize paid use. Cancellation, failed cleanup, missing credentials or an expired deadline shall prevent a new paid attempt.

## Out of scope

Other workflows, general provider retries, cross-run quota caches, new models,
artifact reuse, timeout increases and rendered UI changes.
