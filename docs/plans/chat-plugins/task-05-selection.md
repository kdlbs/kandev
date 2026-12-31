---
id: "05-selection"
specification_version: 1
title: "Private trial and recovery"
status: done
wave: 3
depends_on: ["03-compiler"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CHAT-003
acceptance_criteria:
  - AC-PLUGINS-CHAT-003.1
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
---

# Task 05 · Private trial and recovery

## Summary

After #6281, extend its journal and scoped entry resolution for managed packages. Stage the exact checked starter produced by 03 in a test install. Keep general admission closed.

## In scope

Race two browser claims, fail import and initialization, expire, restart, retry a stale promotion and request elevated code.

## Out of scope

Chat bindings and public promotion.

## Acceptance

Only a confirmed exact digest advances, A survives failure, peers cannot fetch private bytes and backend or permission changes stop before import.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/plugins/compiler.go","apps/backend/internal/plugins/service_ui_only.go","apps/backend/internal/plugins/handlers_ui_only.go","apps/backend/internal/plugins/ui_only_transition.go","apps/backend/internal/plugins/ui_only_recovery.go","apps/backend/internal/plugins/private_trial_test.go","apps/web/lib/plugins/host.ts","apps/web/lib/plugins/host-lifecycle.test.ts"],"scenarios":[{"id":"selection","ac":["AC-PLUGINS-CHAT-003.1"],"owner":"05-selection","setup":"Use a supported floor, two accounts, A current and B pending","action":"Race two browser claims, fail import and initialization, expire, restart, retry a stale promotion and request elevated code","expected":"Only a confirmed exact digest advances, A survives failure, peers cannot fetch private bytes and backend or permission changes stop before import","check":"Inspect TestPrivateTrial journal and direct asset denials and host-lifecycle.test.ts \u201cprivate trial\u201d registration order","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

AC-PLUGINS-CHAT-003.1 · Use a supported floor, two accounts, A current and B pending. Inspect TestPrivateTrial journal and direct asset denials and host-lifecycle.test.ts “private trial” registration order. Keep the focused test output as nonvisual evidence.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run 'TestPrivateTrial')
pnpm --dir apps/web test lib/plugins/host-lifecycle.test.ts
```

## Files likely touched

- `apps/backend/internal/plugins/compiler.go`
- `apps/backend/internal/plugins/service_ui_only.go`
- `apps/backend/internal/plugins/handlers_ui_only.go`
- `apps/backend/internal/plugins/ui_only_transition.go`
- `apps/backend/internal/plugins/ui_only_recovery.go`
- `apps/backend/internal/plugins/private_trial_test.go`
- `apps/web/lib/plugins/host.ts`
- `apps/web/lib/plugins/host-lifecycle.test.ts`

## Dependencies

03-compiler. Requires merged #6281 and a supported floor.

## Risks

Generic active and cached entry URLs may bypass the audience.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-plugins.md) · REQ-PLUGINS-CHAT-003. See scenario inputs for the verification boundary.

## Results

Done. `CardStore` journals apply, rollback, claim, confirm, fail and undo with one pending change, a sticky second-human marker, restart and expiry handling, scoped viewer/workspace/synthetic lookup and digest-checked module bytes. Refused claims and confirmations drop the pending change with `last.status = "failed"`, reason `"refused"`, and keep Current. Covered by `TestPrivateTrial*` (claim race, single entry, confirm before entry, wrong session/handle, failure/expiry/restart, stale selection and replay, second-human refusal, undo, scoping, tamper and real DraftStore digests), `TestCardHandlers*`, `TestCardDataViews*`, and web tests `lib/plugins/chat-card.test.ts` and `lib/plugins/host-reviewed-preview.test.ts`. Task-06 browser specs in `apps/web/e2e/tests/auth/chat-plugin-solo.spec.ts` and `mobile-chat-plugin-solo.spec.ts` cover the desktop and phone flows.
