---
status: active
system: platform
created: 2026-12-14
owners:
  - kandev
---

# Backend Go module identity requirements

## Overview

Platform owns the shared source and build identity used by contributors,
release builders and tooling. Plugin authors consume the separate
[plugin SDK](../../plugins/requirements/sdk-distribution.md). A checkout means
a complete Kandev source tree including its sibling SDK.

## Requirements

### REQ-PLATFORM-GOMOD-001: Checkout identity

Contributors need to know which source supplies the binaries they build.

#### Acceptance criteria

- **AC-PLATFORM-GOMOD-001.1:** When the backend package graph is loaded, every
  current backend package shall belong to the local main module
  `github.com/kdlbs/kandev/apps/backend`.
- **AC-PLATFORM-GOMOD-001.2:** When building release commands from a checkout,
  the build shall require no remote resolution of either backend identity and
  the resulting binaries shall report the canonical module path.

### REQ-PLATFORM-GOMOD-002: Tooling continuity

Maintainers need equivalent coverage and dependency reporting after the rename.

#### Acceptance criteria

- **AC-PLATFORM-GOMOD-002.1:** When given the same source packages, CI and
  platform-specific test runners shall preserve package selection, exclusions
  and explicit shard assignments. Each ordinary package shall run on exactly one shard.
- **AC-PLATFORM-GOMOD-002.2:** When checking imports and licenses, tooling
  shall preserve architecture violations and exemptions and distinguish backend
  packages from unrelated dependencies with similar names.

### REQ-PLATFORM-GOMOD-003: Plugin and source compatibility

Plugin authors need a packaging command with a known source and a clear path
for upgrading older imports.

#### Acceptance criteria

- **AC-PLATFORM-GOMOD-003.1:** When following the public custom packaging
  example outside the checkout, an author shall produce a verifiable host
  archive using the pinned checkout without adding a backend dependency.
- **AC-PLATFORM-GOMOD-003.2:** When using the published SDK identity, a clean
  consumer shall build without either backend module. A supported historical
  plugin binary shall still exchange events and state with the host.
- **AC-PLATFORM-GOMOD-003.3:** When upgrading a local source consumer, authors
  shall have instructions for migrating legacy SDK imports and for updating
  remaining backend imports and local replacements together.

## Out of scope

Backend publication, compatibility aliases, SDK version changes, wire changes,
third-party repository edits and claims about private namespace ownership.
