---
status: draft
system: costs
created: 2026-12-20
owners:
  - kandev
---

# Mistral Vibe Usage Requirements

## Overview

Users need live and retained Mistral Vibe session costs and a clear view of the
monthly Vibe Code allowance. The costs system owns token accounting, cost
estimates, retained usage, and subscription budgets. Agent identity and login
storage remain in [Managed Mistral Vibe](../../agents/requirements/mistral-vibe-managed.md).

## Terminology

- **Unified session:** A Vibe session stored as
  `logs/session/unified/<uuid>/` with `meta.json`, generation state, and
  hash-chained journal records.
- **Estimated cost:** A token-based projection, not a provider-reported charge.
- **Coverage:** The portion of a session's usage records available to the
  collector. Rotated or unreadable records reduce coverage.

## Requirements

### REQ-COSTS-MISTRAL-VIBE-001: Live Vibe session cost estimates

**Intent:** A user can see an estimated cost for the active Vibe session while
other agent clients keep their existing cost behavior.

#### Acceptance criteria

- **AC-COSTS-MISTRAL-VIBE-001.1:** When an authorized ACP session maps to a
  readable Vibe unified session, the live cost view shall show its token usage
  and an estimated cost clearly labeled as an estimate.
- **AC-COSTS-MISTRAL-VIBE-001.2:** When multiple journal records represent the
  same completion `action_id`, the collector shall count that completion once.
  Records without a stable action identity shall remain incomplete rather than
  being deduplicated by token values alone.
- **AC-COSTS-MISTRAL-VIBE-001.3:** Cached input, cache-write, and reasoning
  tokens shall remain subsets of Vibe's input and output totals and shall not
  be counted twice. Invalid or negative subset relationships shall mark the
  affected coverage incomplete.
- **AC-COSTS-MISTRAL-VIBE-001.4:** The collector shall resolve the model for
  each journal generation from that generation's runtime state, with session
  metadata only as a fallback. Missing or conflicting model evidence shall
  produce unknown model attribution and unknown cost for the affected records.
- **AC-COSTS-MISTRAL-VIBE-001.5:** When pricing is unavailable, cost shall be
  unknown rather than a measured zero. An unsupported store format shall be
  explicitly unavailable, and non-Vibe clients shall retain their existing
  tokscale fallback behavior.

### REQ-COSTS-MISTRAL-VIBE-002: Retained Vibe usage history

**Intent:** Available Vibe measurements can join retained history without
duplicates, false completeness, or cross-tenant attribution.

#### Acceptance criteria

- **AC-COSTS-MISTRAL-VIBE-002.1:** When an authorized collection pass reads a
  Vibe unified session, retained history shall import its available measurements
  with the existing ownership, actor, scope, and source-semantics checks.
- **AC-COSTS-MISTRAL-VIBE-002.2:** Replaying the same source shall be
  idempotent. Corrections shall preserve the estimated cost basis and currency
  and shall not create a second contribution for the same completion.
- **AC-COSTS-MISTRAL-VIBE-002.3:** When journal rotation or read failure leaves
  part of a session unavailable, retained history shall mark the coverage
  incomplete and expose the gap. It shall not invent totals for missing records.
- **AC-COSTS-MISTRAL-VIBE-002.4:** Unauthorized collection or reads shall not
  reveal another workspace's or organization's Vibe usage or existence.

### REQ-COSTS-MISTRAL-VIBE-003: Vibe Code subscription budget visibility

**Intent:** A user can distinguish the monthly Vibe Code allowance from the
separate Mistral API allowance using the existing Vibe login.

#### Acceptance criteria

- **AC-COSTS-MISTRAL-VIBE-003.1:** When the Mistral billing API is reachable,
  the provider usage view shall show the Vibe Code monthly used amount, total
  allowance, utilization percentage, reset time, currency, and pay-as-you-go
  state.
- **AC-COSTS-MISTRAL-VIBE-003.2:** When the response contains an API budget,
  the view shall show it as a separate scoped window and shall never merge it
  with the Vibe Code window or its peak utilization.
- **AC-COSTS-MISTRAL-VIBE-003.3:** When authentication is missing, expired, or
  forbidden, the view shall show an explicit setup, re-login, or unavailable
  state without exposing the credential. A preserved successful reading shall
  be marked stale according to the existing freshness policy.
- **AC-COSTS-MISTRAL-VIBE-003.4:** HTTP 401, 403, 404, 429, transport failures,
  and malformed responses shall never produce a measured zero. Rate-limited
  reads shall follow the existing backoff and bounded-stale behavior.
- **AC-COSTS-MISTRAL-VIBE-003.5:** Desktop and phone layouts shall expose the
  same amounts, reset information, and failure states through accessible
  controls.

## Out of scope

- Provider-reported per-session charges, which Vibe does not record.
- Reconstructing usage from journal files that Vibe has already rotated away.
- Invoice reconciliation or currency conversion.
- Automatic OIDC refresh by a usage collector.
- An upstream tokscale change or a new remote credential transport.
