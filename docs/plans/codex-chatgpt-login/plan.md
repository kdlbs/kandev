---
created: 2026-12-27
status: done
requirements:
  - REQ-AGENTS-CODEX-LOGIN-001
system_design:
  - ../../specs/agents/system-design/codex-chatgpt-login.md
legacy_specs: []
---

# Native ChatGPT sign-in for Codex

[Requirements](../../specs/agents/requirements/codex-chatgpt-login.md) · [System design](../../specs/agents/system-design/codex-chatgpt-login.md) · [Research](../../audits/codex-chatgpt-sign-in-2026-12-27.md)

## Overview

Extend the [completed setup flow](../agent-setup-readiness/plan.md) in the same task. First establish verified login attempts, then connect the existing setup surfaces. Retain the compact install action and quiet ready drafts from the workspace QA pass.

## Scope

Support Codex-managed browser redirects and device authorization with automatic return. Exclude managed account import, remote credential movement, provider switching and changes to task admission.

## Technical approach

Reuse hostutility.Manager, hostcli process supervision, capability routes, AgentHostSetupActions and the existing draft context matcher. No database changes.

| Runtime                             | Identity and transport             | Evidence and fallback                                                     |
| ----------------------------------- | ---------------------------------- | ------------------------------------------------------------------------- |
| Codex ACP                           | Same-home Codex CLI app server     | Mock CLI and browser tests. Retain CLI fallback for unsupported versions. |
| Native Codex                        | Enabled selected app server        | Verify matching account and revision. Preserve disabled state.            |
| Other agents and isolated executors | Existing provider or executor flow | Regression tests confirm no host login offer for isolated tasks.          |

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

## Work orders

- [x] [Task 01. Verify Codex login attempts](task-01-login-attempts.md)
- [x] [Task 02. Connect desktop and phone setup](task-02-native-interaction.md)

## Risks and verification strategy

A forwarded loopback URL can select the wrong callback. Default to device authorization when uncertain. Document the service restriction and test CLI compatibility and terminal fallback. Use synthetic provider responses, including early completion, expiry, user cancellation and malformed data. Verify UI behavior on desktop and phone without recording live credentials.

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/agents ./internal/agent/hostcli ./internal/agent/hostutility ./internal/agent/settings/controller ./internal/agent/capabilities/handlers ./internal/agentctl/server/utility ./pkg/codexappserver ./internal/agent/loginpty)
(cd apps/web && pnpm exec vitest run components/settings/codex-login-dialog.test.tsx components/settings/installed-agent-card.test.tsx components/settings/pty-terminal-dialog.test.tsx components/onboarding/agent-setup-fields.test.tsx components/onboarding-dialog.test.tsx components/task-create-dialog-form-body.test.tsx components/task-create-dialog-create-mode-selectors.test.tsx components/task/chat/session-recovery-card-authentication.test.tsx app/settings/agents/page.agent-list-snapshot.test.tsx hooks/domains/settings/use-agent-setup.test.tsx lib/task-host-setup-context.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project agent-setup-readiness)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-agent-setup-readiness)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/settings/agent-login-pty.spec.ts)
bash scripts/lint-go-changed $(git diff --name-only origin/main...HEAD -- apps/backend | rg '\.go$' | sort -u)
(cd apps/web && pnpm exec oxlint --deny-warnings $(git -C ../.. diff --name-only origin/main...HEAD -- apps/web | sed 's#^apps/web/##' | rg '\.(ts|tsx)$' | rg -v '^lib/api/domains/settings-api\.ts$' | sort -u))
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

Implemented native Codex browser and device-code sign-in, host readiness checks and automatic return to Settings or the unchanged task draft. The compact install action and quiet ready draft remain in place. Web and phone clients use device authorization because forwarded localhost callbacks cannot establish browser reachability.

Open-source Kandev enables this flow by default. Operators of commercial or hosted deployments are responsible for checking service eligibility. Remote executor credential transfer is outside this package and remains unchanged. All provider interactions in tests use synthetic responses; live OAuth was not run.

After rebasing onto current `main`, the 8 affected Go packages passed, and the focused frontend suite passed 126 tests across 11 files. Desktop readiness passed 6 cases, phone readiness passed 4, and existing terminal fallback passed 4. Typecheck, i18n, Go lint on 32 changed files, frontend lint on 55 changed TypeScript files, documentation validation and specification lint passed. The managed E2E run rebuilt the web assets. Eight fresh desktop and phone screenshots were captured and validated for the PR. Follow-up PR CI found a Go repeated-string lint issue and a Prettier issue in the onboarding test. The follow-up fixes passed changed-file Go lint, the hostutility package test, Prettier, and the onboarding test file's 15 Vitest cases locally. A later full CI run found stale install-catalog fixture expectations in two E2E shards; the test-only fix and focused desktop and phone results are recorded in Task 02.
