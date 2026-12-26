---
status: active
system: platform
created: 2026-12-23
owners:
  - kandev
---

# Managed tool tarball installation

## Overview

Platform owns shared tool installation and cache reuse across execution
environments. Embedded VS Code depends on this service when code-server is
absent from the user's command path. Installation needs access to the release
and a writable filesystem that supports the links in the archive.

## Requirements

### REQ-PLATFORM-TOOL-TARBALL-001: Complete runtime dependencies

#### Acceptance criteria

- **AC-PLATFORM-TOOL-TARBALL-001.1:** When a managed release contains hard
  links to earlier regular files, the installer shall provide every such name
  as a hard link to its archived source. On Linux ARM64 this includes the
  native binding that embedded VS Code loads at startup.
- **AC-PLATFORM-TOOL-TARBALL-001.2:** When a link cannot be created safely
  within the installation tree or its source is unavailable, installation
  shall report failure, leave outside files untouched and remain retryable.
- **AC-PLATFORM-TOOL-TARBALL-001.3:** When a previous installation could
  have silently omitted links, the next managed launch shall refresh it
  automatically. A failed refresh shall report failure and permit another
  attempt. A successful refresh shall allow subsequent reuse without network
  access while the entrypoint and completion record remain present.

## Out of scope

System-installed tools, forward references, general corruption detection,
editor presentation and executor eligibility are outside this contract.
