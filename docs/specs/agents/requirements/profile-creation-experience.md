---
status: active
system: agents
created: 2026-12-27
owners:
  - kandev
---

# Agent profile creation experience

## Overview

Agents owns this journey because it owns profile identity and capability discovery.
This extends [profile discovery](profile-capability-discovery.md), without changing
its authority, explicit refresh after launch edits, or selection preservation rules.
The [profile list layout](settings-profile-layout.md) remains unchanged.

## Requirements

### REQ-AGENTS-PROFILE-EXPERIENCE-001: Ready-to-configure profiles

- **AC-AGENTS-PROFILE-EXPERIENCE-001.1:** Opening a new concrete profile with supported dynamic discovery shall automatically discover its complete initial launch context once, without saving a profile or requiring Refresh. Later launch-setting edits shall continue to require explicit Refresh.
- **AC-AGENTS-PROFILE-EXPERIENCE-001.2:** Saving and duplicating an unchanged profile within 30 seconds of successful discovery shall reuse eligible capability data without another provider process. Different authorization, effective launch, secret, or runtime contexts shall never reuse that data. Manual Refresh shall bypass completed cached discovery.
- **AC-AGENTS-PROFILE-EXPERIENCE-001.3:** Initial loading, ready, stale, and failed states shall preserve the draft and actual selected model; no unrelated agent default shall appear as a verified choice. Failure shall expose Retry and applicable authentication recovery. Late results shall not overwrite a newer context.
- **AC-AGENTS-PROFILE-EXPERIENCE-001.4:** Creation and editing shall have one page identity and one framed primary form, without redundant nested creation headings. The distance from the header's last visible content to the first form shall be at most 32 CSS pixels when no alert is present.
- **AC-AGENTS-PROFILE-EXPERIENCE-001.5:** Name, model, optional mode, and permissions shall precede collapsed advanced settings. Save and discard behavior shall remain available through existing settings actions. Creation shall present one initial draft; adding another draft shall remain a secondary explicit action.
- **AC-AGENTS-PROFILE-EXPERIENCE-001.6:** At desktop and phone widths, actions shall remain keyboard and touch accessible, localized, and free of horizontal document overflow. Phone selectors shall stack with Refresh beside model, retain at least 44px touch targets, and share the existing page scroll owner.

## Exclusions

No provider installation, remote executor probing, permission changes, model auto-selection,
new persistence, list-page redesign, or replacement of global settings save behavior.

## Implementation plans

- [Agent profile experience](../../../plans/agent-profile-experience/plan.md)
