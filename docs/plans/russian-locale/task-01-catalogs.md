---
id: "01-catalogs"
specification_version: 1
title: "Translate the web namespaces"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-I18N-001
acceptance_criteria:
  - AC-PLATFORM-I18N-001.1
  - AC-PLATFORM-I18N-001.3
  - AC-PLATFORM-I18N-001.11
  - AC-PLATFORM-I18N-001.13
  - AC-PLATFORM-I18N-001.16
system_design:
  - ../../specs/platform/system-design/i18n.md
---

# Translate the web namespaces

## Scope and acceptance

Populate `apps/web/src/locales/ru/` against the English reference. Keep
language registration and rendered UI verification in the next order.
Use the plural validation from #6590. Require complete keys, Russian
cardinals and unchanged identifiers. Document exact copies of product
names and examples in `_verbatim.json`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/package.json",
    "apps/pnpm-lock.yaml",
    "apps/web/eslint.i18n.options.mjs",
    "apps/web/package.json",
    "apps/web/scripts/check-i18n-keys.mjs",
    "apps/web/scripts/check-i18n-keys.test.ts",
    "apps/web/scripts/check-inline-plurals.mjs",
    "apps/web/scripts/check-module-scope-t.mjs",
    "apps/web/scripts/check-no-em-dash-ui.mjs",
    "apps/web/scripts/check-nonjsx-copy.mjs",
    "apps/web/scripts/check-trans-indices.mjs",
    "apps/web/scripts/i18n-parity.mjs",
    "apps/web/scripts/i18n-parity.test.ts",
    "apps/web/scripts/lib/i18n-catalogs.mjs",
    "apps/web/scripts/lib/i18n-catalogs.test.ts",
    "apps/web/scripts/lib/looks-like-copy.mjs",
    "apps/web/src/locales/_verbatim.json",
    "apps/web/src/locales/en/account.json",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/en/auth.json",
    "apps/web/src/locales/en/automations.json",
    "apps/web/src/locales/en/canvases.json",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/en/configChat.json",
    "apps/web/src/locales/en/coordinator.json",
    "apps/web/src/locales/en/diff.json",
    "apps/web/src/locales/en/editors.json",
    "apps/web/src/locales/en/executors.json",
    "apps/web/src/locales/en/failedInbox.json",
    "apps/web/src/locales/en/github.json",
    "apps/web/src/locales/en/gitlab.json",
    "apps/web/src/locales/en/inboxHistory.json",
    "apps/web/src/locales/en/integrations.json",
    "apps/web/src/locales/en/jira.json",
    "apps/web/src/locales/en/kanban.json",
    "apps/web/src/locales/en/linear.json",
    "apps/web/src/locales/en/lsp.json",
    "apps/web/src/locales/en/needsYouInbox.json",
    "apps/web/src/locales/en/office.json",
    "apps/web/src/locales/en/orgs.json",
    "apps/web/src/locales/en/plugins.json",
    "apps/web/src/locales/en/projects.json",
    "apps/web/src/locales/en/review.json",
    "apps/web/src/locales/en/sentry.json",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/en/sidebar.json",
    "apps/web/src/locales/en/startup.json",
    "apps/web/src/locales/en/stats.json",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/tasks.json",
    "apps/web/src/locales/en/threads.json",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/en/workspaces.json",
    "apps/web/src/locales/ru/_verbatim.json",
    "apps/web/src/locales/ru/account.json",
    "apps/web/src/locales/ru/agents.json",
    "apps/web/src/locales/ru/auth.json",
    "apps/web/src/locales/ru/automations.json",
    "apps/web/src/locales/ru/canvases.json",
    "apps/web/src/locales/ru/chat.json",
    "apps/web/src/locales/ru/common.json",
    "apps/web/src/locales/ru/configChat.json",
    "apps/web/src/locales/ru/coordinator.json",
    "apps/web/src/locales/ru/diff.json",
    "apps/web/src/locales/ru/editors.json",
    "apps/web/src/locales/ru/executors.json",
    "apps/web/src/locales/ru/failedInbox.json",
    "apps/web/src/locales/ru/github.json",
    "apps/web/src/locales/ru/gitlab.json",
    "apps/web/src/locales/ru/inboxHistory.json",
    "apps/web/src/locales/ru/integrations.json",
    "apps/web/src/locales/ru/jira.json",
    "apps/web/src/locales/ru/kanban.json",
    "apps/web/src/locales/ru/linear.json",
    "apps/web/src/locales/ru/lsp.json",
    "apps/web/src/locales/ru/needsYouInbox.json",
    "apps/web/src/locales/ru/office.json",
    "apps/web/src/locales/ru/orgs.json",
    "apps/web/src/locales/ru/plugins.json",
    "apps/web/src/locales/ru/projects.json",
    "apps/web/src/locales/ru/review.json",
    "apps/web/src/locales/ru/sentry.json",
    "apps/web/src/locales/ru/settings.json",
    "apps/web/src/locales/ru/sidebar.json",
    "apps/web/src/locales/ru/startup.json",
    "apps/web/src/locales/ru/stats.json",
    "apps/web/src/locales/ru/system.json",
    "apps/web/src/locales/ru/task.json",
    "apps/web/src/locales/ru/tasks.json",
    "apps/web/src/locales/ru/threads.json",
    "apps/web/src/locales/ru/workflows.json",
    "apps/web/src/locales/ru/workspaces.json",
    "apps/web/vitest.config.ts",
    "mise.toml"
  ],
  "scenarios": [
    {
      "id": "translation-batches",
      "owner": "01-catalogs",
      "ac": [
        "AC-PLATFORM-I18N-001.1",
        "AC-PLATFORM-I18N-001.3",
        "AC-PLATFORM-I18N-001.11",
        "AC-PLATFORM-I18N-001.13",
        "AC-PLATFORM-I18N-001.16"
      ],
      "setup": "Load all English and Russian namespaces, including the allowlists and the three translation batches.",
      "action": "Check key parity, count selection at 1, 2, 5, 11, 21 and 101, translated product actions, interpolation, tags and literal examples.",
      "expected": "All required forms resolve, list messages read correctly and confirmation text, examples and identifiers stay usable.",
      "check": "i18n:check, i18n:parity, catalog fixtures and direct inspection of rendered Russian values.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root after installing workspace dependencies.

```sh
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run i18n:parity
pnpm --dir apps/web exec vitest run scripts/lib/i18n-catalogs.test.ts scripts/check-i18n-keys.test.ts scripts/i18n-parity.test.ts
```

Compare actions with their callers. Check both Run now buttons, the
secret deletion warning, Docker images, Kubernetes retention and issue
limits. Inspect `task:executorHintLocal` and `tasks:unarchivedBranchesMissing`
at 1 and 21 with a list of that length.
Read the early-stop row with limits of 1, 2, 5 and 20 and both recipients.
Check the active subagent label at 1, 2, 5, 11, 21 and 101.

## Results

```json
[
  {
    "id": "translation-batches",
    "attempt": 1,
    "observed": "Complete catalogs passed parity, 40 fixture tests and 14,150 lookups. Action, counter and literal checks passed.",
    "verdict": "pass",
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806",
    "digest": "2089381a439e6b8ecc7dda18cb33df9f50996acdfc7363d5b4e70408dbb19e8a",
    "evidence": [
      "docs/plans/russian-locale/evidence/catalogs.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/catalogs.md": "dbcde917da98b6abfc5e4b768bd7de4b814cd675c8c295ec2f2ea6f40eb16d33"
    }
  },
  {
    "id": "translation-batches",
    "attempt": 2,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "a042c3b06dc5bd2b5723a0cbe435cd8d17f0bb0f25668ce3c5e7a736de6639a7",
    "verdict": "pass",
    "observed": "The early-stop row identifies the unit at every permitted limit. Active subagents agree at singular, few and many endings. The catalogs remain complete.",
    "resolution": "Checked the control as a whole and adjusted the active verb after review.",
    "evidence": [
      "docs/plans/russian-locale/evidence/control-copy.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/control-copy.md": "0569cf41ddb6f2bacc6b6dd7c52d29c3b13ed5909f225ed1633144d85ad8ba4b"
    }
  }
]
```
