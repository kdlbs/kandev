---
status: active
system: executors
created: 2026-12-23
owners:
  - kandev
---

# GitHub CLI access in Sprites

## Overview

An operator wants a trusted Sprite agent to attach screenshots to pull requests
using a named github.com login already available on the Kandev host. Executors
own profile consent, process environments and remote tooling. GitHub controls
repository permissions and attachment eligibility.

## Requirements

### REQ-EXECUTORS-SPRITES-GH-001: Host account selection and attachment support

#### Acceptance criteria

- **AC-EXECUTORS-SPRITES-GH-001.1:** On desktop and phone, a verified single-user operator shall be able to select a named host login on a Sprites profile, see that remote code can use its full token permissions, save, reload and disable it. The default shall be off. A retired selection shall show a warning and remain inert. Unavailable accounts shall offer retry or removal without losing other changes.
- **AC-EXECUTORS-SPRITES-GH-001.2:** Only authorized launches with explicit current consent shall use that account. Shared deployments, conflicting credentials and unauthorized requests shall be denied before token access. Unselected profiles, existing secret bindings, managed Git and other executors shall keep existing behavior.
- **AC-EXECUTORS-SPRITES-GH-001.3:** Each newly started agent, including after resume, shall authenticate as the chosen login even if another login is active. Removed, revoked or mismatched accounts shall stop launch with actionable recovery and no fallback. After host reauthentication, retry shall use the replacement credential. Kandev shall keep credentials out of persisted configuration, checkout URLs, diagnostics, command arguments and browser responses.
- **AC-EXECUTORS-SPRITES-GH-001.4:** Opted-in agents shall find a GitHub CLI supporting PR comment attachments, including on an older image. A capable CLI shall remain usable without download. If verified installation fails, launch shall explain how to retry. Operators shall be able to check identity and attachment support without publishing a comment.

## Out of scope

Other hosts, automatic uploads, changes to workspace automation, rotation inside
a live process and revocation of permissions already granted to running code.
