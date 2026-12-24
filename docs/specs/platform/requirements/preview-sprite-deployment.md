---
status: draft
system: platform
created: 2026-12-17
owners:
  - kandev
---

# Preview deployment on Sprites

## Overview

Platform owns preview startup before [browser readiness](pr-preview-browser-readiness.md).
Maintainers can change the default generation for new Sprites while existing
PRs continue to use their original generation.

## Requirements

### REQ-PLATFORM-PREVIEW-SPRITES-001: Cross-generation deployment

- **AC-PLATFORM-PREVIEW-SPRITES-001.1:** On Sprites 1 and 2, an authorized
  first deployment and a subsequent deployment to the same Sprite shall
  start the requested revision and pass public readiness without manual
  permission repairs, recreation or generation selection.
- **AC-PLATFORM-PREVIEW-SPRITES-001.2:** When a transfer is incomplete or
  access fails, deployment shall report the failed stage, leave the prior
  complete archive intact, and allow a fresh attempt without exposing private
  upload parts to other users or publishing a failed revision.

## Exclusions

Account settings, token migration, workflow authorization and unrelated
Sprite workloads remain outside this contract.
