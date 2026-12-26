---
status: active
system: executors
created: 2026-12-26
owners:
  - kandev
---

# Sprite resources

## Overview

A Sprites profile can choose the size and idle behavior of the Sprites it
creates. Without a choice, the provider decides.

## Requirements

### REQ-EXECUTORS-SPRITE-RESOURCES-001: Choose Sprite resources

**Intent:** Users can match a sandbox to their build and control what an idle
sandbox costs.

#### Acceptance criteria

- **AC-EXECUTORS-SPRITE-RESOURCES-001.1:** Authorized users shall be able to
  set CPU, memory, disk, idle action and idle delay when creating or editing a
  Sprites profile, on desktop and phone. Each setting shall offer the provider
  default. Discard shall restore saved values and a save shall survive reload.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.2:** A new Sprite 2 shall be created with
  the settings chosen in the profile. Settings left on the provider default
  shall not be sent. Task-supplied values shall not override the profile.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.3:** Reconnecting to an existing Sprite
  shall keep its original settings.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.4:** When a chosen setting is invalid,
  rejected by the provider or unsupported because the organization creates
  Sprites 1, the launch shall fail with the reason and leave no new Sprite
  behind. It shall not continue with different resources.
- **AC-EXECUTORS-SPRITE-RESOURCES-001.5:** The editor shall state that always
  running is billed the whole time, and warn when the chosen memory prevents
  suspending.

## Exclusions

Changing an existing Sprite, custom images, temporary disks, system init,
public URLs, spending limits and regions.

## References

[System design](../system-design/sprite-resources.md) · [Sprite runtime](sprite-runtime.md) · [Public reference](../../../public/executors.md#spritesdev)
