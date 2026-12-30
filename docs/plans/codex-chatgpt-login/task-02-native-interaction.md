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
(cd apps/web && pnpm exec vitest run components/settings/codex-login-dialog.test.tsx components/settings/installed-agent-card.test.tsx components/settings/pty-terminal-dialog.test.tsx components/onboarding/agent-setup-fields.test.tsx components/onboarding-dialog.test.tsx components/task-create-dialog-form-body.test.tsx components/task-create-dialog-create-mode-selectors.test.tsx components/task/chat/session-recovery-card-authentication.test.tsx app/settings/agents/page.agent-list-snapshot.test.tsx hooks/domains/settings/use-agent-setup.test.tsx lib/task-host-setup-context.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project agent-setup-readiness)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-agent-setup-readiness)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/settings/agent-login-pty.spec.ts)
(cd apps/web && pnpm exec oxlint --deny-warnings $(git -C ../.. diff --name-only origin/main...HEAD -- apps/web | sed 's#^apps/web/##' | rg '\.(ts|tsx)$' | rg -v '^lib/api/domains/settings-api\.ts$' | sort -u))
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

Connected Settings, onboarding and Start Task to host readiness and native Codex sign-in. Web and phone clients use device authorization; the desktop app defaults to browser authorization. The task draft remains intact, ready drafts stay quiet, and the terminal fallback remains available. All copy is localized.

After rebasing onto current `main`, the focused frontend suite passed 126 tests across 11 files. Desktop readiness passed 6 Playwright cases, phone readiness passed 4, and existing terminal fallback passed 4. Typecheck, i18n and frontend lint on 55 changed TypeScript files passed. The managed E2E runner rebuilt the web assets. Eight fresh screenshots cover the first-run install action, Settings sign-in and ready states, native desktop and phone authorization, and the preserved desktop task draft.

A later full CI run failed E2E shards 7 and 11 because the install-catalog fixture expected Claude to disappear immediately after a successful install. The current page keeps that host-setup row visible until reload, so the fixture now includes the completed install timestamps and a later sign-in-required readiness snapshot. The affected desktop and phone journeys pass with retries disabled:

```bash
pnpm e2e:run --host --reuse-build --shards 1 --project chromium e2e/tests/settings/antigravity-runtime-setup.spec.ts -- --grep 'installs the CLI and recovers after retry' --retries=0
pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome e2e/tests/settings/mobile-antigravity-runtime-setup.spec.ts -- --grep 'installs the CLI and recovers after retry' --retries=0
```

Each command passed one test. This fix changes only the E2E fixture and its expected catalog rows; product behavior and the acceptance criteria are unchanged.

Provider responses were synthetic. No live OAuth or remote executor credential transfer was tested; remote credential provisioning remains unchanged.
