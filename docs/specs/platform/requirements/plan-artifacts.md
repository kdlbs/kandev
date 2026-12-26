---
status: active
system: platform
created: 2026-12-23
owners:
  - kandev
---

# Plan artifact requirements

## Overview

Platform owns the shared local and CI checks that keep delivery records
reviewable without storing generated media in repository history.

## Terminology

- **Plan file:** A path anywhere under `docs/plans/`, including evidence folders.
- **Candidate:** The proposed contents of an added or changed file, including
  the destination of a rename or copy.

## Requirements

### REQ-PLATFORM-PLAN-ARTIFACTS-001: Keep plan packages text-only and bounded

**Intent:** Contributors can record results without committing captures or dumps.

#### Acceptance criteria

- **AC-PLATFORM-PLAN-ARTIFACTS-001.1:** Local commits and required PR and merge
  queue checks reject candidate plan images (including SVG), audio, video,
  archives, other binaries and files over 1,048,576 bytes. Text including
  Markdown, Mermaid and JSON at or below the limit passes.
- **AC-PLATFORM-PLAN-ARTIFACTS-001.2:** Check staged or proposed merge contents,
  not unstaged changes. Permit deletions, untouched legacy files and paths
  outside the plan tree. Report offending paths, reasons and remediation;
  missing comparison data must not produce a pass.
- **AC-PLATFORM-PLAN-ARTIFACTS-001.3:** Ordinary staging ignores common plan
  media and archive formats. Planning, implementation and QA instructions
  direct contributors to keep summaries in Git and captures outside it.

## Out of scope

History rewriting, removing existing files, changing public documentation
assets and policing intermediate commits on remote development branches.
