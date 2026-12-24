---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-ACP-V2-002
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---

# Preserve ACP v2 provider errors

## Overview

[Issue #6115](https://github.com/kdlbs/kandev/issues/6115) violates
[AC-AGENTS-ACP-V2-002.3](../../specs/agents/requirements/acp-v2-preview.md).
Agents owns the conversion from wire outcomes into turn events.
Both settlement paths substitute a constant for the idle error. Routing
therefore loses the diagnostic before it can apply the existing
[Claude rules](../../specs/agents/requirements/claude-session-limit-classification.md)
and [mid-turn policy](../../specs/agents/requirements/dynamic-profile-route-recovery.md).

## Scope

Repair accepted prompts and eligible agent-started notifications together.
Keep the stable generic ACP v2 foreground text for retained Codex policy
warning pairing while carrying the typed provider diagnostic for routing.
No policy, classifier, protocol, retry, or session.failed notification changes
(#6117). Publication is deferred to the assigned PR step.

## Technical approach

In agentctl's adapter/transport/acpv2/updates.go, convert the winning idle
error once with the existing ACP converter. In prompt.go keep that result
on promptTurn through acknowledgement and use it only in settleTurn's
provider failure branch. Keep `Error` as the stable foreground failure text
for retained Codex warning pairing; preserve the sanitized diagnostic in
`ProviderError` for routing. Follow the [terminal error design](../../specs/agents/system-design/acp-v2-preview.md#terminal-provider-errors).

| Provider and transport | Outcome | Evidence | Missing evidence |
| --- | --- | --- | --- |
| claude-acp v2, RPC -32003 with five-hour notice | Hard quota with reset hint | Wire and route tests | Generic failure if error absent |
| Any v2 agent, live notification or prompt | Stable foreground failure text plus sanitized diagnostic scoped to adapter identity | Notification, retention, and ordering tests | Invalid projection keeps fallback |
| v1 and rejected RPCs | Existing conversion unchanged | Shared converter inspection | Existing handling |

## Tests

For AC-AGENTS-ACP-V2-002.3, start with TestClaudeLimitInAcceptedTurnReachesRouting
in state_provider_error_test.go. Extend notification_recovery_test.go for both
live and resumed cycles. Verify retained ACP foreground failures keep the
stable Codex warning pairing text while ProviderError retains its diagnostic.
Check the downstream action in
dynamic_midturn_failover_test.go using TestMidTurnFailover_EnabledHandsOffOnceWithContinuation.
The work order lists the controls and commands. These backend fixtures cover
the wire and routing boundaries separately. No rendered surface changes.

## Work orders

- [x] [Task 01: Preserve terminal provider diagnostics](task-01-provider-errors.md)

## Verification results

The original planning reproduction on 5292bb9219 returned the generic
foreground error and nil ProviderError. The PR fixup separately reproduced the
retained Codex warning mismatch: the generic text was expected but
`provider policy failure` was returned. After correction, focused wire,
notification, routing, retained-text and race checks passed. Changed-file Go
lint, the agentctl build, formatting, diff and specification checks passed.
The backend CI failure on a process restart test passed in a local focused
reproduction; the preview deploy failed on HTTP 502 bundle uploads. Fresh
current-head CI remains pending after publication. See the work order for
commands and evidence.

## Risks

A late acknowledgement could misattribute a duplicate idle or attach quota
evidence to a local error. A real subscription rollover remains unobserved.
