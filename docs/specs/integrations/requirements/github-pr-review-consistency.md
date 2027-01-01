---
status: draft
system: integrations
created: 2026-12-20
owners:
  - kandev
---

# GitHub PR review consistency

## Overview

Task selection should never be necessary to learn that a linked PR needs review.
Integrations owns how different GitHub responses describe the same review facts.
[Background polling](github-pr-discovery-health.md) owns scheduling and delivery.

## Terminology

A requested review is an outstanding GitHub request for a user or team.
A submitted comment, an unresolved thread and a missing required approval are
separate facts. Unknown request counts and observed zero have different meanings.

## Requirements

### REQ-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001: Stable review status across refreshes

**Intent:** Users can trust an inactive task's icon when deciding what to open.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.1:** Equivalent background,
  task-open and feedback observations shall agree on review state, approvals
  and requests regardless of order. Comments alone shall add no requests.
  Changes requested, required approvals, unresolved threads and automation
  safeguards shall retain their independent effects.
- **AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2:** Missing, failed or
  deferred reads shall preserve the last supported review facts for the same
  PR and head. The next complete observation shall apply genuine changes,
  including removal of the final request, without selection or manual refresh.
- **AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3:** On desktop and phone,
  an inactive open, non-draft PR with passing checks, two requests and no
  higher-priority state shall show blue on receipt of the background update.
  Opening the task, viewing the popover, returning and reloading shall preserve
  that status and show two requested. With no requests or approval shortfall,
  comments alone shall leave a protection-blocked PR gray.

## Out of scope

Polling frequency, repository discovery failures, new colors, merge policy
changes and other providers are excluded.
