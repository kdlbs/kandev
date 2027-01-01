---
status: active
system: executors
created: 2026-12-26
owners:
  - kandev
---

# Sprite resources

## Overview

A Sprites profile states which Sprites version its organization uses. With
Sprites 2 it can also choose the size and idle behavior of new Sprites.

## Requirements

### REQ-EXECUTORS-SPRITE-RESOURCES-001: Choose Sprite resources

**Intent:** Users can match a sandbox to their build and control what an idle
sandbox costs.

#### Acceptance criteria

- **AC-EXECUTORS-SPRITE-RESOURCES-001.1:** Authorized users shall be able to
  choose Sprites 1 or Sprites 2 when creating or editing a Sprites profile, on
  desktop and phone. A profile without a choice shall use Sprites 1. Sprites 2
  shall show CPU, memory, disk, idle action and idle delay; Sprites 1 shall
  hide them. Each setting shall offer the provider default. Discard shall
  restore saved values and a save shall survive reload.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.2:** A Sprites 2 profile shall create new
  Sprites with its chosen settings. A Sprites 1 profile shall send none.
  Settings left on the provider default shall not be sent. Task-supplied values
  shall not override the profile.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.3:** Reconnecting to an existing Sprite
  shall keep its original settings.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.4:** When a chosen setting is
  invalid or rejected by the provider, the launch shall fail with the reason
  and leave no new Sprite behind. When the provider creates a Sprites 1 Sprite
  for a Sprites 2 profile, the launch shall continue and warn that the chosen
  resources were not applied and where to change the version.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.5:** The editor shall state that always
  running is billed the whole time, and warn when the chosen memory prevents
  suspending.

## Exclusions

Detecting or changing the version an organization uses, changing an existing
Sprite, custom images, temporary disks, system init, public URLs, spending
limits and regions.

## References

[System design](../system-design/sprite-resources.md) · [Sprite runtime](sprite-runtime.md) · [Public reference](../../../public/executors.md#spritesdev)
