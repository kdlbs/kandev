---
status: draft
system: platform
created: 2026-12-17
owners:
  - kandev
---

# Repository Go build scratch

## Overview

Platform owns local validation tooling. Contributors on busy Linux hosts
need to bound abandoned build scratch without changing the environment of
unrelated commands or claiming ownership of shared temporary files.

## Requirements

### REQ-PLATFORM-GO-SCRATCH-001: Owned temporary build data

#### Acceptance criteria

- **AC-PLATFORM-GO-SCRATCH-001.1:** A contributor opting into isolated scratch for a repository build shall receive the child exit status and keep the shared build cache. Successful completion shall release its private scratch once every owner exits.
- **AC-PLATFORM-GO-SCRATCH-001.2:** A subsequent invocation shall reclaim abandoned private scratch after 24 hours only with proven ownership and no live owner. Unknown ownership, inaccessible state, active descendants, replaced directories, unrelated temporary files and a caller's existing scratch location shall remain untouched.

## Exclusions

No service cleanup authority, automatic enrollment of old directories,
global temporary root change or cross-host recovery. See the
[design](../system-design/go-build-scratch.md).
