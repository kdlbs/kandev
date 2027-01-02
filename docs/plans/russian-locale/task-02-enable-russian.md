---
id: "02-enable-russian"
specification_version: 1
title: "Enable Russian across the interface"
status: done
wave: 2
depends_on: ["01-catalogs"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-I18N-001
acceptance_criteria:
  - AC-PLATFORM-I18N-001.1
  - AC-PLATFORM-I18N-001.2
  - AC-PLATFORM-I18N-001.3
  - AC-PLATFORM-I18N-001.4
  - AC-PLATFORM-I18N-001.5
  - AC-PLATFORM-I18N-001.6
  - AC-PLATFORM-I18N-001.7
  - AC-PLATFORM-I18N-001.9
  - AC-PLATFORM-I18N-001.10
  - AC-PLATFORM-I18N-001.11
  - AC-PLATFORM-I18N-001.12
  - AC-PLATFORM-I18N-001.13
  - AC-PLATFORM-I18N-001.14
  - AC-PLATFORM-I18N-001.15
  - AC-PLATFORM-I18N-001.16
system_design:
  - ../../specs/platform/system-design/i18n.md
---

# Enable Russian across the interface

## Scope

Translate all web namespaces and server messages, then connect the picker,
request handling, formatting, sidebar queries, startup updates and shares.
Keep the existing settings UI, lazy loader and preference storage.
Native shell chrome, CLI output, third-party catalogs and user data are
outside this change.

## Acceptance

- A Russian preference selects Русский on first render and explicit choices
  survive reload. English remains available when a catalog fails to load.
- Counts and labels agree across server-rendered, live and browser surfaces.
- The board, sidebar, task data and share contents remain intact.

## UI mocks

The [before and after views](mocks.html) use the existing controls and
source strings. UI-01 (desktop) and UI-02 (phone) illustrate selection
and persistence under AC-PLATFORM-I18N-001.4 and .12. Keep the heading,
description, label, selector and help in the same scroll region. Preserve
keyboard focus and a 44 px phone target. UI-03 illustrates AC-PLATFORM-I18N-001.13
and .15 on the startup page. Live progress stays above the timing history.
Text can wrap without adding horizontal scrolling or another action.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6606.json",
    "Makefile",
    "apps/backend/Makefile",
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/backendapp/boot_state_task_detail.go",
    "apps/backend/internal/backendapp/e2e_startup_page.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/startup_page.go",
    "apps/backend/internal/backendapp/startup_page_test.go",
    "apps/backend/internal/i18n/accept_language_test.go",
    "apps/backend/internal/i18n/i18n.go",
    "apps/backend/internal/i18n/i18n_test.go",
    "apps/backend/internal/i18n/locales/en.json",
    "apps/backend/internal/i18n/locales/ru.json",
    "apps/backend/internal/launcher/options.go",
    "apps/backend/internal/notifications/providers/system_provider.go",
    "apps/backend/internal/notifications/providers/system_provider_test.go",
    "apps/backend/internal/task/models/sidebar_task_view.go",
    "apps/backend/internal/task/models/sidebar_task_view_test.go",
    "apps/backend/internal/task/share/gist_backend.go",
    "apps/backend/internal/task/share/gist_backend_test.go",
    "apps/backend/internal/task/share/gist_html.go",
    "apps/backend/internal/task/share/gist_html_test.go",
    "apps/backend/internal/task/share/gist_markdown.go",
    "apps/backend/internal/task/share/gist_markdown_test.go",
    "apps/backend/internal/task/share/http.go",
    "apps/backend/internal/webapp/dev_handler.go",
    "apps/backend/internal/webapp/dev_handler_test.go",
    "apps/backend/internal/webapp/handler.go",
    "apps/backend/internal/webapp/handler_test.go",
    "apps/backend/internal/webapp/payload.go",
    "apps/backend/internal/webapp/shell.go",
    "apps/backend/internal/webapp/shell_test.go",
    "apps/package.json",
    "apps/packages/ui/src/control-sizing.tsx",
    "apps/packages/ui/src/select.tsx",
    "apps/pnpm-lock.yaml",
    "apps/web/LOCALIZATION.md",
    "apps/web/app/globals.css",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-sections.ts",
    "apps/web/components/automations/prompt-section.tsx",
    "apps/web/components/office/settings/office-config-sync-status-card.tsx",
    "apps/web/components/settings/general-settings.tsx",
    "apps/web/components/settings/language-settings.tsx",
    "apps/web/components/settings/settings-card.tsx",
    "apps/web/components/settings/settings-group.tsx",
    "apps/web/components/settings/settings-section.tsx",
    "apps/web/components/task/chat/background-work/command-wait-summary.ts",
    "apps/web/components/task/mobile/mobile-task-move-options.tsx",
    "apps/web/components/task/subscriptions/subscription-row-details.tsx",
    "apps/web/components/task/subscriptions/subscription-row-summary.tsx",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/agent-runtime-availability.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/layout-assertions.ts",
    "apps/web/e2e/helpers/phone-task-navigation.ts",
    "apps/web/e2e/helpers/pr-asset-capture.ts",
    "apps/web/e2e/helpers/pr-capture.ts",
    "apps/web/e2e/helpers/russian-locale.ts",
    "apps/web/e2e/helpers/startup-timing-fixture.ts",
    "apps/web/e2e/pages/kanban-page.ts",
    "apps/web/e2e/pages/mobile-kanban-page.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/scripts/run-e2e.sh",
    "apps/web/e2e/tests/i18n/language-switch.spec.ts",
    "apps/web/e2e/tests/i18n/lazy-catalogs.spec.ts",
    "apps/web/e2e/tests/i18n/mobile-language-switch.spec.ts",
    "apps/web/e2e/tests/layout/mobile-startup-progress.spec.ts",
    "apps/web/e2e/tests/layout/startup-page.spec.ts",
    "apps/web/eslint.i18n.options.mjs",
    "apps/web/hooks/use-task-workflow-move.ts",
    "apps/web/lib/agent-runtime-update.test.ts",
    "apps/web/lib/agent-runtime-update.ts",
    "apps/web/lib/i18n/boot.test.ts",
    "apps/web/lib/i18n/boot.ts",
    "apps/web/lib/i18n/bundling.test.ts",
    "apps/web/lib/i18n/bundling.ts",
    "apps/web/lib/i18n/cookie.test.ts",
    "apps/web/lib/i18n/cookie.ts",
    "apps/web/lib/i18n/date-locale.test.ts",
    "apps/web/lib/i18n/date-locale.ts",
    "apps/web/lib/i18n/formats.test.ts",
    "apps/web/lib/i18n/formats.ts",
    "apps/web/lib/i18n/index.test.ts",
    "apps/web/lib/i18n/index.ts",
    "apps/web/lib/i18n/lazy-catalogs.test.ts",
    "apps/web/lib/i18n/message-time.test.ts",
    "apps/web/lib/i18n/message-time.ts",
    "apps/web/lib/i18n/provider.tsx",
    "apps/web/lib/plugins/plugin-translations.test.ts",
    "apps/web/lib/plugins/plugin-translations.ts",
    "apps/web/lib/startup-progress/format.test.ts",
    "apps/web/lib/startup-progress/format.ts",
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
    "apps/web/src/boot-payload.ts",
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
    "apps/web/src/main.tsx",
    "apps/web/src/vite-preload-recovery.test.ts",
    "apps/web/src/vite-preload-recovery.ts",
    "apps/web/vite.config.ts",
    "apps/web/vitest.config.ts",
    "docs/i18n.md",
    "docs/plans/russian-locale/mocks.html",
    "docs/public/appearance.md",
    "docs/public/feature-status.md",
    "docs/public/sessions-and-review.md",
    "docs/public/web-development.md",
    "mise.toml",
    "scripts/lint-spec-files.py",
    "scripts/list-docs.py",
    "scripts/run-quiet",
    "scripts/task_artifacts.py",
    "scripts/test-go-darwin.sh",
    "scripts/validate-public-docs.mjs"
  ],
  "scenarios": [
    {
      "id": "register-ru",
      "owner": "02-enable-russian",
      "ac": [
        "AC-PLATFORM-I18N-001.2",
        "AC-PLATFORM-I18N-001.3",
        "AC-PLATFORM-I18N-001.5",
        "AC-PLATFORM-I18N-001.6",
        "AC-PLATFORM-I18N-001.7",
        "AC-PLATFORM-I18N-001.12",
        "AC-PLATFORM-I18N-001.14"
      ],
      "setup": "Complete catalogs, English default, a ru-RU header and an optional explicit cookie. Include an unsupported locale and a plugin with only English copy.",
      "action": "Resolve the request and boot payload before mount. Activate Russian and format a date, relative time and number, then request English while a Russian load is delayed.",
      "expected": "Supported cookies win, ru-RU selects ru, unknown input falls back to English. Date, time, number and the latest chosen language agree. Pseudo visibility and isolated plugin fallback persist.",
      "check": "Vitest registration, boot, lazy catalogs, plugin and format suites, plus Go normalization, request language and shell tests.",
      "surfaces": []
    },
    {
      "id": "count-matrix",
      "owner": "02-enable-russian",
      "ac": [
        "AC-PLATFORM-I18N-001.3",
        "AC-PLATFORM-I18N-001.11",
        "AC-PLATFORM-I18N-001.13"
      ],
      "setup": "Task counts, runtime updates, live startup units and share labels use the real catalogs.",
      "action": "Exercise 0, 1, 2, 3, 4, 5, 11–14, 21, 22, 25, 101, 111, negatives and fractions. Remove a required Go form in a temporary test map.",
      "expected": "Visible quantities and inflection agree. Missing forms fail validation. Other languages, unit labels and unsuffixed messages still work.",
      "check": "TestTf, TestCatalogsHaveMatchingKeys, TestRussian* and Vitest active catalog and formatStepProgress.",
      "surfaces": []
    },
    {
      "id": "server-copy",
      "owner": "02-enable-russian",
      "ac": [
        "AC-PLATFORM-I18N-001.12",
        "AC-PLATFORM-I18N-001.15",
        "AC-PLATFORM-I18N-001.16"
      ],
      "setup": "A Russian request, an empty embedded filesystem, synthetic task shares, an English browser and OS locale ru_RU.UTF-8.",
      "action": "Render the failed request, HTML share, Markdown, title and grouped system notification in memory. Repeat with an unsupported locale.",
      "expected": "The 503 and new share labels use Russian. Preserve user strings, links and escaping. Only grouped runtime notices follow the OS language. English fallback still works.",
      "check": "TestRussian* handler and share cases, TestBuildShareHTML_LocalizesCopy, TestBuildGistREADME_LocalizesCopy, TestGistDescription_LocalizedInBothForms and TestLocalizedSystemRuntimeSummaryUsesSystemLocale.",
      "surfaces": []
    },
    {
      "id": "switch-and-restore",
      "owner": "02-enable-russian",
      "ac": [
        "AC-PLATFORM-I18N-001.1",
        "AC-PLATFORM-I18N-001.3",
        "AC-PLATFORM-I18N-001.4",
        "AC-PLATFORM-I18N-001.5",
        "AC-PLATFORM-I18N-001.7",
        "AC-PLATFORM-I18N-001.12",
        "AC-PLATFORM-I18N-001.16"
      ],
      "setup": "Seed an isolated work area, a custom step and a task with a mixed-language title. Save the task ID before switching.",
      "action": "Choose Русский with the keyboard or touch. Check the label and cookie, reload, revisit the board and sidebar, read back the task by ID and restore English.",
      "expected": "No automatic navigation. Язык интерфейса and lang=ru persist. One unchanged card is still reachable and the original title and step survive readback. English is reachable on both surfaces.",
      "check": "Managed language-switch and mobile-language-switch cases, TestSidebarTaskViewQueryValidation and UI-01 / UI-02 comparison.",
      "surfaces": [
        "desktop/selected",
        "desktop/board",
        "phone/selected",
        "phone/board"
      ],
      "cadence": "integrated"
    },
    {
      "id": "boot-and-recovery",
      "owner": "02-enable-russian",
      "ac": [
        "AC-PLATFORM-I18N-001.4",
        "AC-PLATFORM-I18N-001.7",
        "AC-PLATFORM-I18N-001.12",
        "AC-PLATFORM-I18N-001.14"
      ],
      "setup": "Use a fresh English profile and a cold Russian profile. Intercept only the Russian catalog chunk.",
      "action": "Observe English boot and Russian activation. Check the initial shell with a regional preference, block the Russian chunk through fallback and reload after restoring it.",
      "expected": "English loads no Russian chunk. First successful Russian view matches the shell. Failure gives usable English without raw keys or a reload loop. A fresh load restores Russian.",
      "check": "Managed lazy-catalogs and mobile-language-switch cases using the Vite chunk matcher, response HTML and first visible label.",
      "surfaces": [
        "desktop/fallback",
        "phone/recovered"
      ],
      "cadence": "integrated"
    },
    {
      "id": "live-startup",
      "owner": "02-enable-russian",
      "ac": [
        "AC-PLATFORM-I18N-001.7",
        "AC-PLATFORM-I18N-001.13",
        "AC-PLATFORM-I18N-001.15"
      ],
      "setup": "Request real startup HTML in Russian and hold the first readiness response. Use the same snapshot for the phone restart dialog.",
      "action": "Inspect the initial 21 messages. Advance the step to 22 then a counted total of 25. Inspect the next ready state, elapsed time and timing history.",
      "expected": "Server and live text agree at 21 сообщение, 22 сообщения and 22 / 25 сообщений. Progress stays readable, the timing history stays contained and ready resumes the app.",
      "check": "Managed startup-page and mobile-startup-progress cases plus TestBuildStartupPageView and TestWriteStartupPage regressions. Compare UI-03.",
      "surfaces": [
        "desktop/poll",
        "phone/dialog"
      ],
      "cadence": "integrated"
    },
    {
      "id": "complete-catalogs",
      "owner": "02-enable-russian",
      "ac": [
        "AC-PLATFORM-I18N-001.1",
        "AC-PLATFORM-I18N-001.3",
        "AC-PLATFORM-I18N-001.9",
        "AC-PLATFORM-I18N-001.10",
        "AC-PLATFORM-I18N-001.11"
      ],
      "setup": "All batches present, current English source and the contributor guide.",
      "action": "Run both catalog commands and the documentation checks. Review English and Russian side by side, including launch and removal actions, identifiers and status labels.",
      "expected": "No structural, transcription or untranslated-prose gate failures. No valid Russian forms appear as unexpected extras. The public and contributor lists and commands agree.",
      "check": "Catalog validation, parity, public docs, spec checks and review of copy in context.",
      "surfaces": []
    }
  ]
}
```

## Verification

Start at the repository root with the project toolchain, workspace
dependencies and the Playwright browser installed. Use the Go test wrapper
on macOS. Check catalog completeness, parity, runtime results and docs.

```sh
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run i18n:parity
pnpm --dir apps/web exec vitest run --maxWorkers=2 lib/i18n lib/startup-progress/format.test.ts lib/agent-runtime-update.test.ts lib/plugins/plugin-translations.test.ts src/vite-preload-recovery.test.ts scripts/i18n-parity.test.ts scripts/check-i18n-keys.test.ts lib/tasks/unarchive-feedback.test.ts components/task-create-dialog-options.test.tsx
(
  cd apps/backend
  bash ../../scripts/test-go-darwin.sh go test -v -trimpath -tags fts5 -count=1 -p=1 -timeout=5m \
 -run '^(TestNormalize|TestFromRequest.*|TestTf.*|TestTranslatesAndFallsBack|TestCatalogsHaveMatchingKeys|TestNormalizeLocale|TestRenderShellSetsHTMLLangFromLocale|TestSidebarTaskViewQueryValidation|TestLocalizedSystemRuntimeSummaryUsesSystemLocale|TestBuildStartupPageView.*|TestWriteStartupPage.*|TestStartupPageRendersCompletedAndInterruptedTiming|TestBuildShareHTML_LocalizesCopy|TestBuildGistREADME_LocalizesCopy|TestGistDescription_LocalizedInBothForms|TestRussian.*)$' \
 ./internal/i18n ./internal/webapp ./internal/task/models ./internal/notifications/providers ./internal/backendapp ./internal/task/share
)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

Run the managed browser checks sequentially. For captures, export
`CAPTURE_PR_ASSETS=1` and retain the desktop manifest before the phone run.
Compare the selector, the board and startup progress with the mocks.
Check the switch, reload, recovery and return to English on each device.

```sh
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/i18n/language-switch.spec.ts tests/i18n/lazy-catalogs.spec.ts tests/layout/startup-page.spec.ts --grep Russian
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/i18n/mobile-language-switch.spec.ts tests/layout/mobile-startup-progress.spec.ts --grep Russian
```

## Files and dependencies

Inputs above cover the locale directories, web i18n modules, Go handlers,
tests and documentation. The standalone plural checks landed in #6590.
The final selector and server changes depend on a complete translation.

## Results

```json
[
  {
    "id": "register-ru",
    "attempt": 1,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163"
    },
    "verdict": "pass",
    "observed": "Russian browser and cookie negotiation, lazy dates, latest selection, plugin fallback and unsupported languages passed."
  },
  {
    "id": "count-matrix",
    "attempt": 1,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163"
    },
    "verdict": "pass",
    "observed": "Russian web and Go cardinals, application notices and the invalid map tests passed. Update labels agree at 2, 11 and 21."
  },
  {
    "id": "server-copy",
    "attempt": 1,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163"
    },
    "verdict": "pass",
    "observed": "The 503, shares, sidebar and OS-locale notice tests passed. User-supplied strings and individual notifications were preserved."
  },
  {
    "id": "switch-and-restore",
    "attempt": 1,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163"
    },
    "verdict": "blocked",
    "observed": "The runner rejected a stale plugin fixture before starting Chromium."
  },
  {
    "id": "switch-and-restore",
    "attempt": 2,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163",
      "apps/web/.pr-assets/pr-6606/verified/desktop-selected.png": "51f5ac4f89e00c0ba8a92fc1fb9dfed8d398932bcdb8599cf6ee8b56bbb48795",
      "apps/web/.pr-assets/pr-6606/verified/desktop-board.png": "aaf1fe9a3581506efd51066e3bc054639e57c5485c6712872faad40f8850418d",
      "apps/web/.pr-assets/pr-6606/verified/phone-selected.png": "3f3704dce994e541e26dfe19ff417e8437cc0dc5ff3124189c814830b3fd0a05",
      "apps/web/.pr-assets/pr-6606/verified/phone-board.png": "2558e885a194afdee41e0cf09fbf679fe60bf06e1e9fa1a55525cc79e4496543"
    },
    "resolution": "Rebuilt the plugin fixture and ran the two managed projects sequentially.",
    "verdict": "pass",
    "observed": "Both viewports switched, reloaded and returned to English. UI and API retained the same task and step.",
    "review": {
      "desktop/selected": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/desktop-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selection takes effect with the keyboard without a save step.",
        "visual_verdict": "pass",
        "visual": "The focused selector and its Russian label and help fit the column."
      },
      "desktop/board": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task is still reachable from the board and sidebar.",
        "visual_verdict": "pass",
        "visual": "Both surfaces show the original mixed-language title. The custom step remains visible."
      },
      "phone/selected": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/phone-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single tap selects the language and the 44 px hit target remains active.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb uses its existing ellipsis. The language label, value and wrapped help fit the panel."
      },
      "phone/board": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "One task remains reachable in the selected step.",
        "visual_verdict": "pass",
        "visual": "The compact header truncates long names as designed. The task title and action menu fit the card."
      }
    }
  },
  {
    "id": "boot-and-recovery",
    "attempt": 1,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163"
    },
    "verdict": "blocked",
    "observed": "The runner rejected a stale plugin fixture before starting Chromium."
  },
  {
    "id": "boot-and-recovery",
    "attempt": 2,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163",
      "apps/web/.pr-assets/pr-6606/verified/desktop-fallback.png": "b45fd2d81a2f8dede434a29f00e88e09f5e920b7a640bd4db19d4c11ddb57189",
      "apps/web/.pr-assets/pr-6606/verified/phone-recovered.png": "3f3704dce994e541e26dfe19ff417e8437cc0dc5ff3124189c814830b3fd0a05"
    },
    "resolution": "Rebuilt the plugin fixture and ran the two managed projects sequentially.",
    "verdict": "pass",
    "observed": "The shell and first label agreed. A failed Russian import fell back to English without losing the preference. Reload recovered Russian.",
    "review": {
      "desktop/fallback": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/desktop-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can still choose a language after the download fails.",
        "visual_verdict": "pass",
        "visual": "The English field and help render with Русский selected. No raw keys appear."
      },
      "phone/recovered": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload restores Russian without requiring another choice.",
        "visual_verdict": "pass",
        "visual": "The dark panel shows the complete label, value and help without horizontal overflow."
      }
    }
  },
  {
    "id": "live-startup",
    "attempt": 1,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163"
    },
    "verdict": "blocked",
    "observed": "The runner rejected a stale plugin fixture before starting Chromium."
  },
  {
    "id": "live-startup",
    "attempt": 2,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163",
      "apps/web/.pr-assets/pr-6606/verified/desktop-poll.png": "c71e4cfcd296de482f0692d74e918c5370023af13ae5d90d51c958249d4f1a2c",
      "apps/web/.pr-assets/pr-6606/verified/phone-dialog.png": "5b0f7f159650ca7747a8b30af5f5bf514f070cee6a3cc0214cf3ba86436be8c1"
    },
    "resolution": "Rebuilt the plugin fixture and ran the two managed projects sequentially.",
    "verdict": "pass",
    "observed": "Both viewports showed the correct live units. The phone dialog reached 22 / 25 сообщений and scrolled through the timing history.",
    "review": {
      "desktop/poll": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/desktop-poll.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress stays above a separate scrolling timing history.",
        "visual_verdict": "pass",
        "visual": "The current count and elapsed durations agree with their units. The timing columns remain separate."
      },
      "phone/dialog": {
        "capture": "apps/web/.pr-assets/pr-6606/verified/phone-dialog.png",
        "simplicity_verdict": "pass",
        "simplicity": "The last timing row is reachable without closing the dialog.",
        "visual_verdict": "pass",
        "visual": "The close button, progress and 22 / 25 сообщений fit. Long timing labels wrap."
      }
    }
  },
  {
    "id": "complete-catalogs",
    "attempt": 1,
    "revision": "ed5d28357f81c1f742cf3db3b96945ece1dde806 with activation inputs",
    "digest": "d659c5d38428c4efc32c34a605d0d4f4b3bcb2f10c8d22a92064a4f57dd135ee",
    "evidence": [
      "docs/plans/russian-locale/evidence/activation.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/activation.md": "2ef46dfe06ba2b4bfc2eaea59d7429c3c8277690337c769bda9123cc685da163"
    },
    "verdict": "pass",
    "observed": "Both catalog commands passed. Public pages and developer instructions reflect the same languages and checks."
  },
  {
    "id": "register-ru",
    "attempt": 2,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "495fc1872920a23ff366695bbc173704eb0905940d2699cb9434e5816ff7843c",
    "evidence": [
      "docs/plans/russian-locale/evidence/recheck.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/recheck.md": "08472617d03f5e57ab5ef833d0cf27c00aee96d254495f3112ec4ef0aba70db6"
    },
    "verdict": "pass",
    "observed": "Russian browser and cookie negotiation, lazy dates, latest selection, plugin fallback and unsupported languages passed.",
    "resolution": "Reran preference and locale selection tests with the updated common and workflow catalogs."
  },
  {
    "id": "count-matrix",
    "attempt": 2,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "495fc1872920a23ff366695bbc173704eb0905940d2699cb9434e5816ff7843c",
    "evidence": [
      "docs/plans/russian-locale/evidence/recheck.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/recheck.md": "08472617d03f5e57ab5ef833d0cf27c00aee96d254495f3112ec4ef0aba70db6"
    },
    "verdict": "pass",
    "observed": "The active verb agrees at 1, 2, 5, 11, 21 and 101. All 14,150 web plural lookups used Russian. Go counts and invalid map tests passed.",
    "resolution": "Corrected the active subagent verb in the many form and checked the plural families again."
  },
  {
    "id": "server-copy",
    "attempt": 2,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "495fc1872920a23ff366695bbc173704eb0905940d2699cb9434e5816ff7843c",
    "evidence": [
      "docs/plans/russian-locale/evidence/recheck.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/recheck.md": "08472617d03f5e57ab5ef833d0cf27c00aee96d254495f3112ec4ef0aba70db6"
    },
    "verdict": "pass",
    "observed": "The 503, shares, sidebar and OS-locale notice tests passed. User-supplied strings and individual notifications were preserved.",
    "resolution": "Reran the six Go packages to check the server and browser surfaces together."
  },
  {
    "id": "switch-and-restore",
    "attempt": 3,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "495fc1872920a23ff366695bbc173704eb0905940d2699cb9434e5816ff7843c",
    "evidence": [
      "docs/plans/russian-locale/evidence/recheck.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/recheck.md": "08472617d03f5e57ab5ef833d0cf27c00aee96d254495f3112ec4ef0aba70db6",
      "apps/web/.pr-assets/pr-6606/recheck/desktop-selected.png": "56e15ecafd7832f0ecd1982bc5f54e7ee848922bb3a3366e5ba263a97196a5b1",
      "apps/web/.pr-assets/pr-6606/recheck/desktop-board.png": "aaf1fe9a3581506efd51066e3bc054639e57c5485c6712872faad40f8850418d",
      "apps/web/.pr-assets/pr-6606/recheck/phone-selected.png": "3f3704dce994e541e26dfe19ff417e8437cc0dc5ff3124189c814830b3fd0a05",
      "apps/web/.pr-assets/pr-6606/recheck/phone-board.png": "e9af1d4b1694cc490d8e24da5e4b6277e2f5804a87dd4cd2ba55f9addf8ddc43"
    },
    "verdict": "pass",
    "observed": "The selector, reload, board, sidebar and task data checks passed. Both workflow controls remained usable on desktop and phone at limits 1, 2, 5 and 20.",
    "review": {
      "desktop/selected": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/desktop-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selection takes effect with the keyboard without a save step.",
        "visual_verdict": "pass",
        "visual": "The focused selector and its Russian label and help fit the column."
      },
      "desktop/board": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task is still reachable from the board and sidebar.",
        "visual_verdict": "pass",
        "visual": "Both surfaces show the original mixed-language title. The custom step remains visible."
      },
      "phone/selected": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/phone-selected.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single tap selects the language and the 44 px hit target remains active.",
        "visual_verdict": "pass",
        "visual": "The breadcrumb uses its existing ellipsis. The language label, value and wrapped help fit the panel."
      },
      "phone/board": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "One task remains reachable in the selected step.",
        "visual_verdict": "pass",
        "visual": "The compact header truncates long names as designed. The task title and action menu fit the card."
      }
    },
    "resolution": "Put the repeat unit before the limit and checked both recipients while exercising the new catalogs."
  },
  {
    "id": "boot-and-recovery",
    "attempt": 3,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "495fc1872920a23ff366695bbc173704eb0905940d2699cb9434e5816ff7843c",
    "evidence": [
      "docs/plans/russian-locale/evidence/recheck.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/recheck.md": "08472617d03f5e57ab5ef833d0cf27c00aee96d254495f3112ec4ef0aba70db6",
      "apps/web/.pr-assets/pr-6606/recheck/desktop-fallback.png": "b45fd2d81a2f8dede434a29f00e88e09f5e920b7a640bd4db19d4c11ddb57189",
      "apps/web/.pr-assets/pr-6606/recheck/phone-recovered.png": "3f3704dce994e541e26dfe19ff417e8437cc0dc5ff3124189c814830b3fd0a05"
    },
    "verdict": "pass",
    "observed": "The shell and first label agreed. A failed Russian import fell back to English without losing the preference. Reload recovered Russian.",
    "review": {
      "desktop/fallback": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/desktop-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can still choose a language after the download fails.",
        "visual_verdict": "pass",
        "visual": "The English field and help render with Русский selected. No raw keys appear."
      },
      "phone/recovered": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload restores Russian without requiring another choice.",
        "visual_verdict": "pass",
        "visual": "The dark panel shows the complete label, value and help without horizontal overflow."
      }
    },
    "resolution": "Repeated cold load and failed import checks on both screen sizes with the latest bundle."
  },
  {
    "id": "live-startup",
    "attempt": 3,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "495fc1872920a23ff366695bbc173704eb0905940d2699cb9434e5816ff7843c",
    "evidence": [
      "docs/plans/russian-locale/evidence/recheck.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/recheck.md": "08472617d03f5e57ab5ef833d0cf27c00aee96d254495f3112ec4ef0aba70db6",
      "apps/web/.pr-assets/pr-6606/recheck/desktop-poll.png": "c71e4cfcd296de482f0692d74e918c5370023af13ae5d90d51c958249d4f1a2c",
      "apps/web/.pr-assets/pr-6606/recheck/phone-dialog.png": "43f734928398134d9da2e608f61f3e1838ca33943df1d768f8c63d48bbd49e79"
    },
    "verdict": "pass",
    "observed": "Both viewports showed the correct live units. The phone dialog reached 22 / 25 сообщений and scrolled through the timing history.",
    "review": {
      "desktop/poll": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/desktop-poll.png",
        "simplicity_verdict": "pass",
        "simplicity": "Progress stays above a separate scrolling timing history.",
        "visual_verdict": "pass",
        "visual": "The current count and elapsed durations agree with their units. The timing columns remain separate."
      },
      "phone/dialog": {
        "capture": "apps/web/.pr-assets/pr-6606/recheck/phone-dialog.png",
        "simplicity_verdict": "pass",
        "simplicity": "The last timing row is reachable without closing the dialog.",
        "visual_verdict": "pass",
        "visual": "The close button, progress and 22 / 25 сообщений fit. Long timing labels wrap."
      }
    },
    "resolution": "Checked the refreshed startup captures and the phone restart dialog after the catalog edits."
  },
  {
    "id": "complete-catalogs",
    "attempt": 2,
    "revision": "467d3dcf187b4bc632ecc1d8efa5d3a192f61342 with count and limit copy changes",
    "digest": "495fc1872920a23ff366695bbc173704eb0905940d2699cb9434e5816ff7843c",
    "evidence": [
      "docs/plans/russian-locale/evidence/recheck.md"
    ],
    "sha256": {
      "docs/plans/russian-locale/evidence/recheck.md": "08472617d03f5e57ab5ef833d0cf27c00aee96d254495f3112ec4ef0aba70db6"
    },
    "verdict": "pass",
    "observed": "Both catalog commands passed. Public pages and developer instructions reflect the same languages and checks.",
    "resolution": "Rechecked catalog structure, parity and documentation after the label changes."
  }
]
```
