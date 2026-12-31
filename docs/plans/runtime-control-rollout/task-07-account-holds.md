---
id: "07-account-holds"
title: "Account hold recovery"
specification_version: 1
status: in_progress
wave: 7
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-HOLD-RELEASE-001
acceptance_criteria:
  - AC-AGENTS-HOLD-RELEASE-001.1
  - AC-AGENTS-HOLD-RELEASE-001.2
  - AC-AGENTS-HOLD-RELEASE-001.3
system_design:
  - ../../specs/agents/system-design/account-hold-release.md
---

# Account hold recovery

## Summary

Provide desktop and phone recovery for a confirmed account restriction through existing settings authority. Keep timed waits independent.

## Scope

Expose held concrete global profiles through authorized Settings reads. Add a link from chat, confirmation, localized feedback and safe retry. Preserve API semantics and update docs/public/agents-and-profiles.md, configuration and release notes. No automatic release, credential changes or routing promotion.

## Public guide replacement at delivery

In docs/public/agents-and-profiles.md under “Release a provider account hold”, replace the log lookup, browser-console script and response interpretation with the following instructions. Preserve diagnostic distinctions and persistence cautions. Check the existing anchor, settings link and both layouts against the shipping UI.

> Resolve the account restriction with your provider first. In the chat notice, choose **View held profiles**, or open **Settings > Agents**. Find the affected profile and choose **Release hold**, then **Confirm release**. This clears the hold for that profile only. Return to your session to continue. Kandev does not resend a message automatically.
>
> If you cannot configure settings, ask someone with settings configuration access to release the hold. If the hold is already clear, refresh the session. If release fails, check the profile status and retry if it is still held. **Try now** is available only for timed waits.

Require this guide update with the UI, including when both ship in the promotion release. Run `node scripts/validate-public-docs.mjs` from the repository root. Retain the existing authenticated POST endpoint and settings interlock. No new release endpoint.

## Acceptance

- AC-AGENTS-HOLD-RELEASE-001.1 Clear only the selected hold after confirmation.
- AC-AGENTS-HOLD-RELEASE-001.2 Enforce settings configuration access on the server and handle stale and failed writes.
- AC-AGENTS-HOLD-RELEASE-001.3 Preserve timed recovery and hold isolation.

## ASCII UI preview

### UI-07 — Provider account recovery

AC-AGENTS-HOLD-RELEASE-001.1 through .3. Chat links to Settings > Agents. Desktop and phone use one scrolling column. Stack actions below the profile name on phone. Labels are illustrative.

```text
Timed wait        [Try now]
Account hold      [View held profiles]
Other viewers     Contact a settings administrator

Settings > Agents
Profile A         Account hold
Restore provider access first.
[Release hold] > [Cancel] [Confirm release]
Result            Released / Already clear / Failed [Retry]
```

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/settings/handlers/account_block_handlers.go",
    "apps/backend/internal/agent/settings/handlers/account_block_release_test.go",
    "apps/backend/internal/agent/settings/controller/account_block.go",
    "apps/backend/internal/agent/runtime/dynamic_resolver.go",
    "apps/backend/internal/agent/runtime/dynamic_resolver_account_block_test.go",
    "apps/web/lib/provider-wait.ts",
    "apps/web/components/task/chat/provider-wait-notice.tsx",
    "apps/web/components/task/chat/provider-wait-notice.test.tsx",
    "apps/web/app/settings/agents/[agentId]/profiles/[profileId]/page.tsx",
    "apps/web/e2e/helpers/provider-wait.ts",
    "apps/web/e2e/tests/session/provider-wait.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-wait.spec.ts",
    "apps/web/e2e/tests/auth/account-hold-release.spec.ts",
    "apps/web/e2e/tests/auth/mobile-account-hold-release.spec.ts",
    "apps/web/e2e/tests/auth/account-hold-helpers.ts",
    "apps/web/components/settings/agents/held-profiles-card.tsx",
    "apps/web/components/settings/agents/held-profiles-card.test.tsx",
    "apps/web/app/settings/agents/page.tsx",
    "apps/backend/internal/agent/settings/controller/account_block_discovery_test.go",
    "apps/backend/internal/agent/settings/handlers/account_block_discovery_test.go"
  ],
  "scenarios": [
    {
      "id": "release",
      "ac": [
        "AC-AGENTS-HOLD-RELEASE-001.1"
      ],
      "owner": "07-account-holds",
      "setup": "Two held global profiles and a third sharing credentials. Settings configurator, saved holds and backend restart",
      "action": "Open Settings from the hold notice, cancel once, confirm one release, reload and restart",
      "expected": "Only selected hold clears durably. No prompt, credential change or automatic resume",
      "check": "TestResolveExistingAccountBlockedProfileRequiresRelease and authenticated desktop and phone journeys. Capture request target and no-dispatch trace",
      "surfaces": [
        "desktop/list",
        "desktop/confirm",
        "desktop/released",
        "phone/list",
        "phone/confirm",
        "phone/released"
      ]
    },
    {
      "id": "authority",
      "ac": [
        "AC-AGENTS-HOLD-RELEASE-001.2"
      ],
      "owner": "07-account-holds",
      "setup": "Ordinary viewer, revoked permissions, two configurator clients and simulated failed persistence",
      "action": "Inspect guidance, issue direct unauthorized request, race two releases, inject save failure and retry",
      "expected": "Unauthorized requests denied. Second client sees already clear. Failure retains hold and offers retry after refresh",
      "check": "TestReleaseAccountBlockEndpoint and authenticated desktop and phone journeys. Inspect interlock, denial, durable state and messages",
      "surfaces": [
        "desktop/denied",
        "desktop/stale",
        "desktop/error",
        "phone/denied",
        "phone/stale",
        "phone/error"
      ]
    },
    {
      "id": "wait",
      "ac": [
        "AC-AGENTS-HOLD-RELEASE-001.3"
      ],
      "owner": "07-account-holds",
      "setup": "Two waiting sessions on one resource and a separately held profile",
      "action": "Try now, Resume and Start fresh session in separate timed runs. Restart and try recovery on held profile",
      "expected": "One turn on timed wait only. No hold bypass, probe or release of sibling profiles",
      "check": "Extend both provider-wait suites and resolver tests. Compare dispatch counts and wait state",
      "surfaces": [
        "desktop/timed",
        "desktop/held",
        "phone/timed",
        "phone/held"
      ]
    }
  ]
}
```

## Verification

The highest risk is releasing a different profile sharing the same provider. Seed matching display names under distinct agents and verify the submitted ID and persisted state across restart. Use controlled provider fixtures. Require redacted captures for each surface, server assertions and transport counts. Add the named auth specs before executing. Run from root after manifest setup.

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/agent/settings/handlers ./internal/agent/settings/controller ./internal/agent/runtime ./internal/agent/runtime/dynamic -run 'AccountBlock|FixedProfileCircuit')
(cd apps && pnpm --filter @kandev/web test -- components/task/chat/provider-wait-notice.test.tsx lib/provider-wait.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium tests/session/provider-wait.spec.ts)
(cd apps/web && pnpm e2e:run --host --project auth tests/auth/account-hold-release.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/session/mobile-provider-wait.spec.ts tests/auth/mobile-account-hold-release.spec.ts)
git diff --check
```

## Files likely touched

See scenario inputs. Include settings profile projection and API client, all supported locales and public guide in the evidence inventory before implementation.

## Dependencies

None upstream. Required before or in the same release as [routing graduation 04](../selected-feature-graduation/task-04-dynamic-routing-default-on.md) only.

## Risks

A stale or denied response could mislead the user. Refresh state, preserve failed holds and never infer identity from provider labels.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/agents/requirements/account-hold-release.md) and [design](../../specs/agents/system-design/account-hold-release.md).

## Resume

```json
{
  "progress": "Completed the settings-authorized hold projection, Settings held-profile release flow, chat guidance, public release guide, focused tests and new auth desktop/mobile account-hold specs. Linked browser specs now pass locally; release evidence is still open.",
  "files": "Settings-authorized account-block projection and release guard, held-profile Settings UI and chat notice, public recovery guide, focused tests, and new auth desktop/mobile account-hold helpers/specs recorded in Scenarios inputs.",
  "evidence": "Focused Go and web checks passed. Rebased onto origin/main 4efa800ddc; local browser runs on 2026-12-30, repeated after the rebase: account-hold-release passed in the auth project and mobile-chrome, and provider-wait passed in chromium and mobile-chrome. No surface captures, production-profile pilot or version 1 receipt is recorded, and these runs do not prove every scenario variant.",
  "remaining": "Mid-session permission revocation and the phone denied, stale and error surfaces; production-profile pilot; a reviewed capture for every surface; version 1 receipts.",
  "next": "Run the disposable production-profile pilot, map each scenario surface to a reviewed capture, retain proof files in an allowed location, then write version 1 Results receipts.",
  "code_complete": true
}
```

## Results

Added read-only `account_block_held` to settings-authorized concrete global profile projections from the live account-block circuit key, preserving unknown/unavailable versus clear. Added Settings > Agents held-profile list with confirmation, single-target release, already-clear, denied and failure feedback, plus chat notice routing to the held list or contact guidance for other viewers. Replaced public console instructions with the approved Settings recovery guide. Focused controller/handler/runtime tests and web tests/typecheck/lint/i18n passed.
