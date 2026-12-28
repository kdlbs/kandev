---
id: "02-remove-recommended-label"
specification_version: 1
title: "Remove the recommended agent label"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-GROK-001
acceptance_criteria:
  - AC-AGENTS-GROK-001.1
system_design:
  - ../../specs/agents/system-design/unified-grok.md
---

# Task 02: Remove the recommended agent label

## Summary

No agent card shows a recommended label, in Settings or onboarding. The Cursor
Legacy label stays.

## In scope

- Badge component, locale keys, E2E assertion and public docs.

## Out of scope

- Agent display order, the Cursor Legacy label and vendor-supplied model names.

## Acceptance

- The Grok card shows no recommended badge on desktop or phone.
- No locale file retains `grokRecommended`.
- Public docs do not call any agent recommended.

## ASCII UI preview

UI-01 from the [plan](plan.md#ascii-ui-preview), AC-AGENTS-GROK-001.1:

```text
Before: [logo] Grok [Recommended] [MCP] [Configured]
After:  [logo] Grok [MCP] [Configured]
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/settings/agent-lifecycle-badge.tsx","apps/web/src/locales/en/agents.json","apps/web/src/locales/fr/agents.json","apps/web/src/locales/ja/agents.json","apps/web/src/locales/ko/agents.json","apps/web/src/locales/pseudo/agents.json","apps/web/src/locales/pt-pt/agents.json","apps/web/src/locales/zh-cn/agents.json","apps/web/src/locales/zh-hk/agents.json","apps/web/src/locales/zh-tw/agents.json","apps/web/e2e/tests/settings/unified-grok-helpers.ts","apps/web/e2e/tests/settings/unified-grok.spec.ts","apps/web/e2e/tests/settings/mobile-unified-grok.spec.ts","docs/public/agents-and-profiles.md"],"scenarios":[{"id":"no-recommended-label","ac":["AC-AGENTS-GROK-001.1"],"owner":"02-remove-recommended-label","setup":"host with unified Grok","action":"open Settings > Agents","expected":"Grok card has no recommended badge; Cursor keeps Legacy","check":"managed Playwright","surfaces":["desktop","phone"]}]}
```

## Verification

Change the E2E assertion to expect no badge and see it fail first.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run -- tests/settings/unified-grok.spec.ts tests/settings/mobile-unified-grok.spec.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
git diff --check
```

## Files likely touched

- The files listed in Scenarios.

## Dependencies

None.

## Risks

- Locale parity checks fail if a key remains in only some locales.

## Parallelism

`sequential`

## Inputs

- `AgentLifecycleBadge` and the unified Grok E2E journey.

## Results

```json
[
 {
  "id": "no-recommended-label",
  "attempt": 1,
  "revision": "4fad267631+dirty",
  "digest": "27b7eb3eeac4a8389fff4f49a851dd8238808d74f52bcade20471a439b889d80",
  "observed": "Grok card has no recommended badge and Cursor keeps Legacy on desktop and phone",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/e2e-phone.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/e2e-phone.log": "328a7085b61c69b7a71a0fe2e814bdfea0bff4db950b003a6d925259c0a78249",
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/e2e.log": "568055cc3c5c4bdfbef8dfa0ca05546e085ddd20dbd293a11ad32c6d72bbadca",
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/desktop.png": "e424eb1231963335e187f677e94b1a9f36ab2e1dce924eaa79c6b909b7533651",
   "/home/worker/.cache/kdev-control/runs/login-status-refresh/phone.png": "ac01c889f2274598b594406b6f6cb85b5880d2729fa172f222e7075d85271221"
  },
  "verdict": "pass",
  "review": {
   "desktop": {
    "capture": "/home/worker/.cache/kdev-control/runs/login-status-refresh/desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "One badge fewer and no new control",
    "visual_verdict": "pass",
    "visual": "Header badges stay aligned"
   },
   "phone": {
    "capture": "/home/worker/.cache/kdev-control/runs/login-status-refresh/phone.png",
    "simplicity_verdict": "pass",
    "simplicity": "One badge fewer and no new control",
    "visual_verdict": "pass",
    "visual": "Header wraps without overflow"
   }
  }
 }
]
```
