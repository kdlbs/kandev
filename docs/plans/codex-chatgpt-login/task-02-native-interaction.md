---
id: "02-native-interaction"
title: "Connect desktop and phone setup"
status: done
wave: 2
depends_on: ["01-login-attempts"]
plan: "plan.md"
acceptance_criteria:
  - AC-AGENTS-CODEX-LOGIN-001.1
  - AC-AGENTS-CODEX-LOGIN-001.2
  - AC-AGENTS-CODEX-LOGIN-001.3
  - AC-AGENTS-CODEX-LOGIN-001.4
  - AC-AGENTS-CODEX-LOGIN-001.5
  - AC-AGENTS-CODEX-LOGIN-001.6
requirements:
  - REQ-AGENTS-CODEX-LOGIN-001
system_design:
  - ../../specs/agents/system-design/codex-chatgpt-login.md
legacy_specs: []
---

# Task 02. Connect desktop and phone setup

[Requirements](../../specs/agents/requirements/codex-chatgpt-login.md) · [System design](../../specs/agents/system-design/codex-chatgpt-login.md) · [Research](../../audits/codex-chatgpt-sign-in-2026-12-27.md)

## Summary

After task 01, replace the default terminal interaction for eligible Codex sign-in and return to the initiating surface.

## In scope

- Add typed calls under apps/web/lib/api and a settings hook following use-antigravity-login.ts. Use AgentHostSetupActions, AgentLoginDialog and task-create-dialog-agent-host-setup.tsx. Keep sensitive data transient. Localize every state in all supported catalogs and update docs/public/agents-and-profiles.md.
- Extend existing readiness Playwright projects for both Codex adapters. Cover desktop tour, catalog, Settings, matching draft and phone sheet. Include browser denial, device copy failure, retry, cancellation, delayed success after switching executor, focus restoration, no extra task submission and unsupported CLI fallback.
- Exercise 320px and 390px layouts, long translations and keyboard-only interaction. Capture synthetic examples only.

## Out of scope

New phone onboarding, account management, new remote provisioning and changes to Claude or other provider terminals.

## Acceptance

1. One sign-in action opens the right method. The terminal stays available for unsupported CLI versions where allowed.
2. Verified success returns automatically to Settings or the unchanged draft, with no ready banner in Start Task. Failed checks remain actionable.
3. Controls remain reachable at phone widths with 44px targets. Unauthorized and isolated contexts expose no host action.

[Combined preview](plan.md#ascii-ui-preview)

## ASCII UI preview

UI-01. Settings, desktop tour and eligible Start Task rows, AC-AGENTS-CODEX-LOGIN-001.1 through .3 and .6. Check in both readiness browser projects.

```text
Before   Codex   [Sign in] -> terminal
After    Codex   [Sign in with ChatGPT]

Local desktop                  Phone or remote browser
+--------------------------+   +---------------------------+
| Codex on Kandev server   |   | Codex on Kandev server    |
| Waiting for approval...  |   | Enter this code in ChatGPT|
| [Open ChatGPT]           |   | XXXX-XXXX          [Copy] |
| Use a device code        |   | [Open ChatGPT]            |
|                  Cancel  |   | Waiting for approval...   |
+--------------------------+   |                   Cancel  |
                               +---------------------------+

Verifying    Checking sign-in...
Expired      Code expired.       [Try again] [Cancel]
Unsupported  [Use terminal]                  [Cancel]
Ready draft  [Codex v]   [Worktree v]      [Start task]
```

UI-02. Recovery and return, AC-AGENTS-CODEX-LOGIN-001.3 through .6. Keep the waiting action disabled during verification. A device policy refusal offers an explanation and a reachable local alternative. The phone sheet pins Cancel outside the scrolling content. Preserve the target, one primary action and automatic return. Spacing and strings are illustrative.

## Verification

Run from the repository root.

```bash
(cd apps/web && pnpm exec vitest run components/settings hooks/domains/settings/use-agent-setup.test.tsx lib/task-host-setup-context.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project agent-setup-readiness)
(cd apps/web && pnpm e2e:run --project mobile-agent-setup-readiness)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/settings/agent-login-pty.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

Connected the shared setup action to the dialog and phone sheet, with device authorization in web browsers and browser authorization in the desktop app. Localized all new copy and documented the host boundary. Component tests exercise both adapter names, delayed cancellation, blocked browser recovery, expiry and the explicit terminal fallback.

Playwright uses simulated provider responses for Settings, the phone sheet and an intact Start Task draft. No live provider account or remote executor credentials were used.

The initial settings and setup unit suite passed across 308 files. All 14 Playwright checks passed with the rebuilt backend and fixtures. These include keyboard return in Settings, 320px and 390px mobile widths, touch targets, draft preservation, and existing terminal behavior. Browser tests simulate Codex ACP. Native app-server selection is exercised by component and backend tests.

Review follow-up keeps the dialog open while the revision is missing, refreshes the catalog on mismatched evidence, offers terminal recovery after failures and excludes Foundry and custom Codex paths from host setup. All 34 focused tests passed, including reload and transient probe regressions.

After review, all 14 Playwright checks passed with the rebuilt backend and web client. Type checking, frontend lint and the web build passed.
