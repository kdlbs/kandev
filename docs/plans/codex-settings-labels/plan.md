---
created: 2026-12-11
status: complete
requirements:
  - REQ-AGENTS-CODEX-SETTINGS-001
system_design:
  - ../../specs/agents/system-design/codex-settings-labels.md
---

# Clarify Codex versions in Settings

[One independent work order](task-01-settings-presentation.md) covers the card, existing picker label and runtime update panel. No backend prerequisite. Version values below illustrate placement.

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

The main regression risks are mislabelling external runtimes and suppressing an unrelated refresh error. Verify managed, unknown, single-failure, multiple-failure and recovery states on desktop and phone using the work order. Runtime selection, model probing, version upgrades and a new profile metadata row are outside scope.

## Verification

Local verification is recorded in the work order: typecheck passed, focused Vitest suites passed, desktop and phone Playwright suites passed, i18n and documentation validation passed, and the diff is whitespace-clean. PR CI checks remain pending in GitHub and are tracked by the pull request workflow.
