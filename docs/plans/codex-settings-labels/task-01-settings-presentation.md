---
id: "01-settings-presentation"
title: "Clarify Codex runtime identity and update actions"
status: complete
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-CODEX-SETTINGS-001
acceptance_criteria:
  - AC-AGENTS-CODEX-SETTINGS-001.1
  - AC-AGENTS-CODEX-SETTINGS-001.2
  - AC-AGENTS-CODEX-SETTINGS-001.3
system_design:
  - ../../specs/agents/system-design/codex-settings-labels.md
---

# Clarify Codex runtime identity and update actions

1. Show the effective managed bridge version on the Codex card and its package in Diagnostics. Identify managed native app-server ownership. Verify unknown versions and external runtimes.
2. Update the CLI source label inside the selector across shipped locales. Keep the profile layout and existing refresh flow.
3. Consolidate a single preview failure into one warning with retry and authorized management actions. Verify multiple failures, transitions on retry, other actionable rows and keyboard and touch access.

    Codex                                     Configured
    ACP bridge · v2.14.0               Managed by Kandev
    ▸ Diagnostics

    Model picker option:  GPT-6.2-Astra   Host CLI

    Codex app server                   0.172.0 → 0.177.1
    Managed by Kandev
    ⚠ Bulk update check failed.   Retry check   Manage versions

    Phone
    Codex app server
    0.172.0 → 0.177.1 · Managed by Kandev
    ⚠ Bulk update check failed.
    Retry check    Manage versions

Edit agent-runtime-summary.tsx, agent-runtime-update-overview.tsx, agent-runtime-update-rows.tsx and their bulk-warning child under apps/web/components/settings, plus apps/web/src/locales. Inspect model-config-selector-rows.tsx for source mapping. Extend existing runtime manager and host CLI settings cases. Update affected public Settings terminology. No runtime, probe, eligibility or installation changes.

Run from repository root:

```bash
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec vitest run components/settings/agent-runtime-summary.test.tsx components/settings/agent-runtime-update-preview-failure.test.tsx components/settings/agent-runtime-update-manager.test.tsx components/settings/agent-runtime-update-manager-review.test.tsx components/settings/profile-model-fields.test.tsx)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/agent-runtime-update.spec.ts tests/settings/agent-runtime-bulk-update.spec.ts tests/settings/agent-host-cli.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-agent-runtime-update.spec.ts tests/settings/mobile-agent-runtime-bulk-update.spec.ts tests/settings/mobile-agent-host-cli.spec.ts)
git diff --check
```

### Verification results

Completed on 2026-12-11:

- Typecheck: passed.
- Focused Vitest suites: 48 tests passed.
- Desktop Playwright runtime-update and bulk-update suites: 22 tests passed.
- Phone Playwright runtime-update and bulk-update suites: 12 tests passed.
- Desktop and phone host-CLI settings suites: 2 tests each passed.
- i18n catalog check and pseudo-locale sync: passed.
- Documentation catalog validation and specification lint: passed.
- `git diff --check`: passed.

PR CI checks remain pending in GitHub and are tracked by the pull request workflow.
