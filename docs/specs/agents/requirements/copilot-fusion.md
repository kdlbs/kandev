---
status: active
system: agents
created: 2026-12-23
owners:
  - kandev
---

# Copilot Fusion profile requirements

## Overview

Agents owns the launch preferences of a concrete Copilot profile. Fusion
requests a routing tier for new sessions, not a specific model. Copilot
controls access, routing and effective effort.

### REQ-AGENTS-COPILOT-FUSION-001: Request a Fusion tier at startup

**Intent:** Users can choose a routing preference without configuring CLI
arguments or confusing the request with a verified runtime result.

#### Acceptance criteria

- **AC-AGENTS-COPILOT-FUSION-001.1:** The full Copilot ACP profile editor
  shall offer Fusion inside Start model with localized, keyboard and touch
  accessible tier segments matching the field height on desktop and phone.
  Ordinary models shall add no Fusion override. Tier choices shall
  come from the selected runtime, not a maintained list, estimated costs or
  tier descriptions. The editor shall link to GitHub's Fusion documentation.
- **AC-AGENTS-COPILOT-FUSION-001.2:** Selecting a tier shall show Fusion and
  the tier in Start model and prevent conflicting model effort settings.
  Dismissing without a tier shall leave the draft unchanged. Saving and
  reopening shall preserve the request. Selecting another model shall remove only
  the managed override and make model selection available again.
- **AC-AGENTS-COPILOT-FUSION-001.3:** Preview, profile refresh and new
  Copilot launches shall request the same tier with no conflicting reasoning
  effort. They shall not edit user settings. No Fusion model or tier shall be
  added to shared catalogs, workflows, fallback pickers or live chat controls.
- **AC-AGENTS-COPILOT-FUSION-001.4:** Unavailable discovery shall preserve
  ordinary model use and any saved request, offer retry and allow removal.
  Unsupported or conflicting selections shall not silently substitute a tier
  or erase custom arguments. Report provider rejection without claiming
  success. An Auto response alone shall not confirm Fusion routing.

## Out of scope

CLI passthrough, changing running sessions, plan entitlement discovery,
global Copilot configuration, connector warnings and non-Copilot agents.
