---
status: active
system: agents
created: 2026-10-15
owners:
  - kandev
---

# Ordered dynamic profile tiers

## Overview

Dynamic agent routing groups a profile's candidates into ordered tiers and
chooses inside each tier by saved order, round-robin or pace. It extends
[Dynamic Agent Routing](dynamic-agent-routing.md). Tiers execute only while
dynamic routing is enabled and the profile carries active tier metadata; saved
tier rules from before convergence stay flat until explicitly activated.

### REQ-AGENTS-ORDERED-TIERS-001: Adjacent tier selection

#### Acceptance criteria

- **AC-AGENTS-ORDERED-TIERS-001.1:** With dynamic routing enabled, users shall be able to join adjacent candidate rows with `=`, split them and move/delete rows while retaining candidate identities, model metadata and originating tier policies. Tier numbers shall follow current adjacency rather than become saved identities. Disabled routing shall prevent tier editing, runtime selection and usage refresh.
- **AC-AGENTS-ORDERED-TIERS-001.2:** Ordered selection shall traverse tiers and their members in saved order after the existing failure retry/wait/stop policy permits a transition. An automatic transition shall not revisit a tried candidate or an earlier tier within its durable chain, including after restart. When the last selected candidate no longer locates the chain's tier, the route shall wait for an explicit Retry. A person's Retry of a route waiting with no current candidate starts a fresh chain.
- **AC-AGENTS-ORDERED-TIERS-001.3:** Counter resets, classified failures, startup readiness and workflow rejection shall not reset a selection chain. Verified current output/effects or an explicit new-chain boundary may end it. Existing generation and workflow fences remain authoritative.
- **AC-AGENTS-ORDERED-TIERS-001.4:** Omitted and partially supplied selection data shall preserve stored model/window/unknown metadata. Unrelated edits shall preserve original route/session history and saved settings. Profiles without tier metadata shall keep legacy flat traversal. On upgrade, installations whose last effective tiers toggle was off shall mark saved tier rules dormant, keep the flat path and require an explicit per-profile activation persisted independently of later restarts; unknown prior state shall also stay flat and surface a review prompt. Never rewrite active chains. Dormant saves that change tier-owned fields before activation shall be rejected. Saving a tier mode or failure direction the engine cannot run shall be rejected.
- **AC-AGENTS-ORDERED-TIERS-001.5:** Each tier head shall offer saved order, round-robin and pace, plus same-tier-next or next-tier failure direction. Round-robin shall choose the eligible candidate after the last committed current tier member in saved order, wrapping within that tier. Positive selection ordinals, not wall clocks or usage counts, identify the last choice; legacy unknown order initializes at the first eligible saved row. Failed transactions and stale generation claims shall not advance selection.
- **AC-AGENTS-ORDERED-TIERS-001.6:** Utility calls and taskless Office runs shall advance the same round-robin history through their actual call or run-session owner, never a synthetic task session. A missing or unrecognized native owner fails closed; review runs do not advance this history.
- **AC-AGENTS-ORDERED-TIERS-001.7:** Pace shall rank a tier by the last subscription usage reading for each concrete candidate. If any eligible candidate with measured remaining capacity lacks a comparable pace rate, all eligible candidates with measured remaining capacity shall rank by percentage. Selection shall not fetch usage. A background refresher reads only candidates of pace tiers through the existing subscription usage cache. An absent, expired, stale or failed reading stays unknown and keeps saved order. A measured exhausted reading is unavailable. Unknown ranks below measured remaining capacity and above exhausted. A rate requires two comparable readings with an unchanged proved reset. Each pace decision logs per-candidate facts without account references, provider text or credentials.

## System design

- [Ordered profile tiers](../system-design/ordered-profile-tiers.md)

## Implementation plans

- [Ordered tiers](../../../plans/ordered-profile-tiers/plan.md)
