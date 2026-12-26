---
id: "03-auth-advisory"
specification_version: 1
title: "Ignore advisory ACP v2 auth notifications"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
acceptance_criteria:
  - AC-AGENTS-SESSION-AUTHENTICATION-001.5
system_design:
  - ../../specs/agents/system-design/session-authentication-recovery.md
---

# Ignore advisory ACP v2 auth notifications

## Summary

[#6203](https://github.com/kdlbs/kandev/issues/6203) · [AC-AGENTS-SESSION-AUTHENTICATION-001.5](../../specs/agents/requirements/session-authentication-recovery.md)

The v2 dispatcher at SDK revision 6e5770a2bfe2 falls through to NewMethodNotFound for auth/status_update. Strict logging hides the method. The v1 extension allowlist has no effect in this dispatcher.

## In scope

In update_order.go let gateLine return a consume decision alongside its error. Reuse its bounded decode. Consume only a JSON-RPC 2.0 auth/status_update notification with no request ID and no result or error. Continue the Read loop preserving pending EOF or other errors. Adapt direct gateLine tests. Keep strict SDK handling for all other frames.

## Out of scope

Other transports, UI changes, historical repair and changes to session admission.

## Acceptance

- No advisory error, reply or session mutation. The next update arrives once in order. Requests still get method-not-found, other frames pass byte-for-byte, genuine errors remain visible and EOF terminates reads.
- Demonstrate the original failure with `TestWireAuthStatusAdvisory` before the correction and retain passing control cases.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go",
    "apps/backend/go.mod",
    "apps/backend/go.sum"
  ],
  "scenarios": [
    {
      "id": "auth-advisory",
      "ac": [
        "AC-AGENTS-SESSION-AUTHENTICATION-001.5"
      ],
      "owner": "03-auth-advisory",
      "setup": "Connect the ordered reader to the pinned v2 client with a captured logger and a session update callback.",
      "action": "Send _auth/status_update then auth/status_update and a valid session update. Drain the queue before inspecting logs. Separately send the same method with a request ID, a near match, malformed input, a real auth rejection and a final advisory without newline.",
      "expected": "No advisory error, reply or session mutation. The next update arrives once in order. Requests still get method-not-found, other frames pass byte-for-byte, genuine errors remain visible and EOF terminates reads.",
      "check": "(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestWireAuthStatusAdvisory|TestWireAuthStatusRequest|TestAuthStatusPreservesOtherFrames|TestUpdateOrderingGateCountsOnlyDispatchableNotifications|TestWireUpdateOrderingCompletesBeforeRequestCallback|TestUpdateOrderingReaderRejectsOversizedLine)$' ./internal/agentctl/server/adapter/transport/acpv2)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the repository root. Save the failing and passing verbose test output
and verify the named cases actually ran. Record the scenario assertions in Results.
This check covers the backend boundary without layout changes.

```bash
(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestWireAuthStatusAdvisory|TestWireAuthStatusRequest|TestAuthStatusPreservesOtherFrames|TestUpdateOrderingGateCountsOnlyDispatchableNotifications|TestWireUpdateOrderingCompletesBeforeRequestCallback|TestUpdateOrderingReaderRejectsOversizedLine)$' ./internal/agentctl/server/adapter/transport/acpv2)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order_test.go`

## Dependencies

None. Use local Go fixtures without provider credentials.

## Risks

A broad filter could hide real authentication failures or stall later permission requests.

## Results

```json
[
  {
    "id": "auth-advisory",
    "attempt": 1,
    "revision": "7a331d2f9594 + local changes",
    "digest": "a2c0c645ff0f6cb7125a53573c3cb57868f98a1cabeb22834a576687b3485f5c",
    "observed": "Two plain advisories initially logged dispatch errors. The same stream now delivers one session update and drains without notification errors or replies. A request still returns -32601. Near matches, malformed frames and genuine error responses are preserved. Verification command above and git diff --check passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/eab79eba/red",
      "~/.cache/kdev-control/runs/eab79eba/03"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/eab79eba/red": "ea7b5dae588f87e5b16005c93f993bf95f00100410e4a73ae236d8d1b340fed1",
      "~/.cache/kdev-control/runs/eab79eba/03": "4ed674625351dd4d3ba1d614e731c391e6d50519e4b891d675368d7323ca0d26"
    },
    "verdict": "pass"
  },
  {
    "id": "auth-advisory",
    "attempt": 2,
    "revision": "581a3e177add + fixup changes",
    "digest": "bdde1ca8f35b00649903db8583c1a5b5750c4be78749fd7682eee844c95a91e7",
    "observed": "The advisory filtering, request dispatch and ordering checks passed on the updated base.",
    "evidence": [
      "~/.cache/kdev-control/runs/eab79eba/fixup-03"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/eab79eba/fixup-03": "84776ceb81965af34facff5a40b7f3aed8a1c8be28d02ad41d457c1c41220e25"
    },
    "verdict": "pass",
    "resolution": "Rechecked against current main with the idle settlement retry."
  }
]
```
