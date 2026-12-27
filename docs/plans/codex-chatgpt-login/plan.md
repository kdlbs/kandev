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

| Runtime | Identity and transport | Evidence and fallback |
| --- | --- | --- |
| Codex ACP | Same-home Codex CLI app server | Mock CLI and browser tests. Retain CLI fallback for unsupported versions. |
| Native Codex | Enabled selected app server | Verify matching account and revision. Preserve disabled state. |
| Other agents and isolated executors | Existing provider or executor flow | Regression tests confirm no host login offer for isolated tasks. |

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

1. [Attempt lifecycle](task-01-login-attempts.md) establishes the server boundary.
2. [Native interaction](task-02-native-interaction.md) consumes that contract and delivers the usable flow.

## Risks and verification strategy

A forwarded loopback URL can select the wrong callback. Default to device authorization when uncertain. Document the service restriction and test CLI compatibility and terminal fallback. Use synthetic provider responses, including early completion, expiry, user cancellation and malformed data. Verify UI behavior on desktop and phone without recording live credentials.

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/hostcli ./internal/agent/hostutility ./internal/agent/capabilities/handlers ./internal/agentctl/server/utility ./pkg/codexappserver)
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

Implemented the native Codex login flow and retained the compact install action and quiet ready draft. The desktop app defaults to the browser. Web and phone clients default to a device code because a forwarded localhost address cannot prove callback reachability.

Checked the protocol fields against Codex CLI 0.179.0. Tests use synthetic responses. Remote credential provisioning remains unchanged. Deployment eligibility is an operator responsibility for this open-source distribution.

Initial verification passed for the five Go packages, targeted lint, web build, type checking, translations, 308 unit test files, 14 Playwright checks, specifications and public docs. Live OAuth, hosted distribution eligibility and remote login were outside this verification.

The review follow-up addresses attempt replacement, stable runtime identity, fallback behavior, credential scope and lifecycle coverage. Open-source Kandev enables native sign-in by default. The operator guide explains the service restriction and private-network setup.

Post-review verification passed for all five Go packages, 34 focused frontend tests, 14 Playwright checks, Go and frontend lint, type checking and the web build. The provider interactions used synthetic data.
