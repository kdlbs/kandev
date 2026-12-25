---
id: "02-unavailable-values"
specification_version: 1
title: Continue without unavailable values
status: done
wave: 2
depends_on: ["01-versioned-record"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-002
acceptance_criteria:
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.1
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.2
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.3
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.4
  - AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.5
system_design:
  - ../../specs/platform/system-design/saved-launch-settings.md
---

# Task 02: Continue without unavailable values

## Summary

Skip a saved option value that the connected agent does not offer. Remove it from
the session, show one muted line and continue.

## In scope

- The availability function, with the agent ID, in both startup layers and
  `restoreSessionRuntimeConfigWithClient`. Restore gains Codex speed equivalence.
- A dedicated report from startup and restore, using the untyped event data map
  like `workflow_session_config_failures`. The report carries the model and
  settings generation from the snapshot used for the availability check. The
  stream types do not change.
- The compare-and-delete update, including the original saved value, a durable
  pending notice marker, idempotent transcript creation and the session metadata
  refresh.
- Copy in all supported locales, and a note in `docs/public/sessions-and-review.md`.

## Out of scope

- Buttons, error cards, refused offered values and workspace rebind.

## Acceptance

1. Start, resume and reset succeed with an unavailable explicit value. The agent
   receives no request for it, and the prompt is sent.
2. The exact saved value is gone from session settings, and one line is shown
   once. A report from an older model or settings generation cannot remove a
   newer selection, even if its value is the same.
3. If transcript creation fails after cleanup, retry persists one line and
   clears the pending marker without duplicating it.
4. Every "as today" and "kept" case in the plan matrix is unchanged.

## ASCII UI preview

UI-01, also in the [plan](plan.md#ascii-ui-preview) (AC 002.3), desktop and phone:

```text
(i) Effort changed from max to High. max is no longer available.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/session_models.go",
    "apps/backend/internal/agent/runtime/session_models_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_settings_availability.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_settings_availability_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_recovery_settings_epoch_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_profile.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_runtime_layers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/orchestrator/event_handlers_launch_settings.go",
    "apps/backend/internal/orchestrator/event_handlers_launch_settings_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_same_profile_policy_test.go",
    "apps/backend/internal/task/models/launch_settings.go",
    "apps/backend/internal/task/models/launch_settings_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/testdata/launch_settings/v0.expected.json",
    "apps/backend/internal/task/models/testdata/launch_settings/v0.json",
    "apps/backend/internal/task/models/testdata/launch_settings/v1.expected.json",
    "apps/backend/internal/task/models/testdata/launch_settings/v1.json",
    "apps/backend/internal/task/repository/sqlite/launch_settings_store_test.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/service/service_turns_test.go",
    "apps/web/components/task/chat/messages/launch-settings-notice.test.tsx",
    "apps/web/components/task/chat/messages/launch-settings-notice.tsx",
    "apps/web/components/task/chat/messages/safe-provider-label.ts",
    "apps/web/components/task/chat/messages/status-message.tsx",
    "apps/web/e2e/tests/session/mobile-unavailable-launch-setting.spec.ts",
    "apps/web/e2e/tests/session/unavailable-launch-setting-helpers.ts",
    "apps/web/e2e/tests/session/unavailable-launch-setting.spec.ts",
    ".changelog/pr-6199.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/decisions/2026-08-18-context-reset-preserves-runtime-configuration.md",
    "docs/decisions/2026-12-25-versioned-launch-settings.md",
    "docs/public/sessions-and-review.md",
    "docs/specs/platform/README.md",
    "docs/specs/platform/requirements/session-config-cross-agent-reconcile.md",
    "docs/specs/platform/system-design/session-config-cross-agent-reconcile.md"
  ],
  "scenarios": [
    {
      "id": "session-continues",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.1"
      ],
      "owner": "02-unavailable-values",
      "risk": "high",
      "cadence": "early",
      "setup": "Offer effort low and medium. Save ultra once as an inherited seed and once as a session choice.",
      "action": "Start, resume, reset the context, and use the reset's restart fallback.",
      "expected": "Every path succeeds with no request for ultra, and the next prompt is sent. Each path publishes one report, also when option settlement is deferred. A refused offered value still fails the reset.",
      "check": "TestUnavailableLaunchSettingContinues, TestRestoreUnavailableLaunchSettingSkipsRequestAndReportsOnce, and the existing reset FailsClosed tests assert exact agent requests",
      "surfaces": []
    },
    {
      "id": "choice-kept",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.4",
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.5"
      ],
      "owner": "02-unavailable-values",
      "setup": "Equivalent booleans, Codex speed in both directions, absent and duplicate options, missing choices, a configured fallback, an automatic fallback to the provider default, provider-restored recovery, a seed superseded by a valid override, a profile-only value, and a new agent version with the same choices.",
      "action": "Start the session for each case. Repeat the Codex and fallback cases through a context reset.",
      "expected": "No report is published. Available and equivalent values are sent, including Codex speed on reset, which previously sent the raw value.",
      "check": "TestLaunchSettingAvailability and the existing layer and reset replay tests",
      "surfaces": []
    },
    {
      "id": "choice-removed-once",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.2",
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.3"
      ],
      "owner": "02-unavailable-values",
      "setup": "Stored overrides, preferences and seed with a whitespace-padded ultra value. Controls have a newer user choice, a same-value choice from a newer model generation, a stale event, a changed route and a failing write.",
      "action": "Deliver the event twice, once after startup and once after a reset, including while the session is still starting.",
      "expected": "The exact matching values are deleted and other options, acp_model_state and runtime_config remain. One message exists and the session state event carries the updated metadata. A newer or same-value newer-generation choice is kept, and the other controls create no message. A failed transcript write leaves a pending notice that a duplicate report retries once.",
      "check": "TestUnavailableLaunchSettingsAreRemovedOnce, TestUnavailableLaunchSettingsPreservesNewerChoiceAndSkipsStaleOrFailedWrites, TestUnavailableLaunchSettingsRechecksModelGenerationInsideRouteUpdate and TestUnavailableLaunchSettingsNoticeSurvivesMessageWriteFailure",
      "surfaces": []
    },
    {
      "id": "notice-copy",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.3"
      ],
      "owner": "02-unavailable-values",
      "setup": "One option, several options, a missing option name, a missing current value and unsafe provider text.",
      "action": "Render the status message.",
      "expected": "One muted message contains a sentence per option with the documented fallbacks. Unsafe text is not rendered, and there is no button or alert.",
      "check": "launch-settings-notice.test.tsx",
      "surfaces": []
    },
    {
      "id": "unavailable-setting-journey",
      "ac": [
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.1",
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.2",
        "AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.3"
      ],
      "owner": "02-unavailable-values",
      "cadence": "integrated",
      "setup": "A stopped mock-fast session with earlier messages and effort saved as max, which only mock-smart offers. A second session is running when max is saved into its stored settings.",
      "action": "In the first session, send a message, reload, reset the agent context and send another. In the second, reset the context without a reload, then open the model selector.",
      "expected": "Every message is answered. Each session shows exactly one muted line naming Effort and max, also after the reload. The selector in the second session shows the current effort. No error or recovery card appears.",
      "check": "Managed Playwright: unavailable-launch-setting.spec.ts and its mobile counterpart, with a visual review of both captures",
      "surfaces": [
        "desktop/notice",
        "phone/notice"
      ]
    }
  ]
}
```

## Verification

The highest risk is removing a valid choice, so assert the exact stored metadata.
Observe `session-continues` fail before the change. `subtask.spec.ts` saves `max`
on `mock-smart` and must keep passing.

```bash
(cd apps/backend && env TMPDIR=/root/.cache/kdev-control/tmp-saved-launch-settings GOTMPDIR=/root/.cache/kdev-control/tmp-saved-launch-settings /usr/bin/go test -trimpath -tags fts5 ./internal/task/models ./internal/task/repository/... ./internal/task/service -count=1 -run 'LaunchSettings|RuntimeConfig|PublicMetadata')
(cd apps/backend && env TMPDIR=/root/.cache/kdev-control/tmp-saved-launch-settings GOTMPDIR=/root/.cache/kdev-control/tmp-saved-launch-settings /usr/bin/go test -trimpath -tags fts5 ./internal/agent/runtime ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/task/service -count=1 -run 'LaunchSetting|RuntimeConfig|StartupOption|OnOffSelect|GetWorkspaceInfoForSession_RuntimeConfigOptionsSetOnlyWhenOptionsPresent|LoadSessionModelsSnapshotFromRehydratedMetadata')
(cd apps/backend && env TMPDIR=/root/.cache/kdev-control/tmp-saved-launch-settings GOTMPDIR=/root/.cache/kdev-control/tmp-saved-launch-settings /usr/bin/go test -trimpath -tags fts5 -race ./internal/agent/runtime ./internal/agent/runtime/lifecycle ./internal/orchestrator -count=1 -run 'LaunchSetting|LoadSessionModelsSnapshotFromRehydratedMetadata')
(cd apps/web && pnpm exec vitest run components/task/chat/messages/launch-settings-notice.test.tsx components/task/chat/messages/status-message.test.tsx)
(cd apps/web && pnpm e2e:run --host --no-build --retries=0 tests/session/unavailable-launch-setting.spec.ts tests/task/subtask.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --retries=0 --project mobile-chrome tests/session/mobile-unavailable-launch-setting.spec.ts)
git diff --check
```

## Files likely touched

The files in the scenario inputs, and the matching page under `docs/public/`.

## Dependencies

Task 01.

## Risks

Several source files are near their size limits. Keep the existing reset lock
and fence order. MCP
reconfiguration and Cursor recovery share the restore function, so rerun their tests.

## Parallelism

`sequential`

## Inputs

Design sections "Availability check", "Reporting an unavailable choice", "Removing a
saved choice" and "Chat line".
Use the `model_selection_warning` status kind as the example.

## Results

```json
[
  {
    "id": "session-continues",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e203957ee7194ced2ac99cb1d68f38b652be1a010a4d881d66273837f67dc0c7",
    "observed": "Unavailable explicit values are skipped during startup and restore; exact-request regressions confirm the value is not sent and the prompt continues. Race-tested lifecycle and orchestrator regressions pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass"
  },
  {
    "id": "choice-kept",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e203957ee7194ced2ac99cb1d68f38b652be1a010a4d881d66273837f67dc0c7",
    "observed": "Availability and compatibility regressions pass for equivalent booleans, Codex speed conversion, incomplete or duplicate choices, fallbacks, provider-restored recovery, valid overrides, profile-only values, and unchanged choices across agent versions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass"
  },
  {
    "id": "choice-removed-once",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e203957ee7194ced2ac99cb1d68f38b652be1a010a4d881d66273837f67dc0c7",
    "observed": "The event regression confirms compare-and-delete preserves newer choices and unrelated metadata, refreshes session state, and publishes one line despite duplicate, stale, changed-route, or failed-write events. Race checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass"
  },
  {
    "id": "notice-copy",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e203957ee7194ced2ac99cb1d68f38b652be1a010a4d881d66273837f67dc0c7",
    "observed": "All 33 launch-settings and status-message UI tests pass. Locale checks pass across supported locales, targeted oxlint exits 0, and public-doc validation passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log": "5ebe5c7e4d7666e58330f902ac8fe43918bfde2da566fa96dc51b7725093e59e",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log": "1a4e58f9c50566ce2d5c2bb3ac5fe02ab5870e89d67a619c7387067fa17c3dc6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log": "35e14818c86b85d1d316ae1b2a1a77ff6f2a29bd59e25865fea8c7f646f35b71",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
    },
    "verdict": "pass"
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 1,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e203957ee7194ced2ac99cb1d68f38b652be1a010a4d881d66273837f67dc0c7",
    "observed": "Managed desktop Chromium E2E passes 18 tests including the unavailable-value journey and existing subtask controls; mobile Chromium passes the phone journey. Reviewed captures show the muted notice, wrapping on phone, and the selector reset to Medium.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-mobile.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-reset-unavailable-effort.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log": "5279b2197880a58d35fd48e9bb54a8b737ae4e9f278e73bd424be78be03e96b6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-mobile.log": "85ea11052b2a36a8def6e03e9baa267dec3d6c667c23ed1350744b6d39f88311",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-reset-unavailable-effort.png": "77f18a5e7e37eb258b247faad81a864bbd358b624b1826400f9a035062978de6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-unavailable-effort.png": "00127c14695715f915e9f89a3f785c77dd5c19142b04c93f67385162c6a40c50",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-phone-unavailable-effort.png": "f84607e26a384675af5fd41a2101588eda3cdd218d6b4307962e10dc20bd69ac"
    },
    "review": {
      "desktop/notice": {
        "capture": "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice is readable on the captured viewport."
      },
      "phone/notice": {
        "capture": "/root/.cache/kdev-control/runs/saved-launch-settings/02-phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice is readable on the captured viewport."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "session-continues",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e5a465a5f5bc689d6bba873ebcdaae8628fa22d0ef392663b12923f2f09d1aa9",
    "observed": "Unavailable explicit values are skipped during startup and restore; exact-request regressions confirm the value is not sent and the prompt continues. Race-tested lifecycle and orchestrator regressions pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring supporting decision and cross-agent contract documents as task inputs; implementation and regression results were unchanged."
  },
  {
    "id": "choice-kept",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e5a465a5f5bc689d6bba873ebcdaae8628fa22d0ef392663b12923f2f09d1aa9",
    "observed": "Availability and compatibility regressions pass for equivalent booleans, Codex speed conversion, incomplete or duplicate choices, fallbacks, provider-restored recovery, valid overrides, profile-only values, and unchanged choices across agent versions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring supporting decision and cross-agent contract documents as task inputs; implementation and regression results were unchanged."
  },
  {
    "id": "choice-removed-once",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e5a465a5f5bc689d6bba873ebcdaae8628fa22d0ef392663b12923f2f09d1aa9",
    "observed": "The event regression confirms compare-and-delete preserves newer choices and unrelated metadata, refreshes session state, and publishes one line despite duplicate, stale, changed-route, or failed-write events. Race checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring supporting decision and cross-agent contract documents as task inputs; implementation and regression results were unchanged."
  },
  {
    "id": "notice-copy",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e5a465a5f5bc689d6bba873ebcdaae8628fa22d0ef392663b12923f2f09d1aa9",
    "observed": "All 33 launch-settings and status-message UI tests pass. Locale checks pass across supported locales, targeted oxlint exits 0, and public-doc validation passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log": "5ebe5c7e4d7666e58330f902ac8fe43918bfde2da566fa96dc51b7725093e59e",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log": "1a4e58f9c50566ce2d5c2bb3ac5fe02ab5870e89d67a619c7387067fa17c3dc6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log": "35e14818c86b85d1d316ae1b2a1a77ff6f2a29bd59e25865fea8c7f646f35b71",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-pr-capture-lint.log": "a4246e61e9a4adaaf3c23e64019370847463ab19301aa3456dc0343b5274f65b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring supporting decision and cross-agent contract documents as task inputs; implementation and regression results were unchanged."
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 2,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "e5a465a5f5bc689d6bba873ebcdaae8628fa22d0ef392663b12923f2f09d1aa9",
    "observed": "Managed desktop Chromium E2E passes 18 tests including the unavailable-value journey and existing subtask controls; mobile Chromium passes the phone journey. Reviewed captures show the muted notice, wrapping on phone, and the selector reset to Medium.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-mobile.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-reset-unavailable-effort.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log": "5279b2197880a58d35fd48e9bb54a8b737ae4e9f278e73bd424be78be03e96b6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-mobile.log": "85ea11052b2a36a8def6e03e9baa267dec3d6c667c23ed1350744b6d39f88311",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-reset-unavailable-effort.png": "77f18a5e7e37eb258b247faad81a864bbd358b624b1826400f9a035062978de6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-unavailable-effort.png": "00127c14695715f915e9f89a3f785c77dd5c19142b04c93f67385162c6a40c50",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-phone-unavailable-effort.png": "f84607e26a384675af5fd41a2101588eda3cdd218d6b4307962e10dc20bd69ac"
    },
    "review": {
      "desktop/notice": {
        "capture": "/root/.cache/kdev-control/runs/saved-launch-settings/02-desktop-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice is readable on the captured viewport."
      },
      "phone/notice": {
        "capture": "/root/.cache/kdev-control/runs/saved-launch-settings/02-phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice is readable on the captured viewport."
      }
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after declaring supporting decision and cross-agent contract documents as task inputs; implementation and regression results were unchanged."
  },
  {
    "id": "session-continues",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "91ce6a360102a78fa833576f4e5bde46778f79d8acad5d25dbbbf93d842cfbc5",
    "observed": "Unavailable explicit values are skipped during startup and restore; exact-request regressions confirm the value is not sent and the prompt continues. Race-tested lifecycle and orchestrator regressions pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after the E2E cases adopted manifest-backed PR captures; the final affected journeys and checks passed."
  },
  {
    "id": "choice-kept",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "91ce6a360102a78fa833576f4e5bde46778f79d8acad5d25dbbbf93d842cfbc5",
    "observed": "Availability and compatibility regressions pass for equivalent booleans, Codex speed conversion, incomplete or duplicate choices, fallbacks, provider-restored recovery, valid overrides, profile-only values, and unchanged choices across agent versions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after the E2E cases adopted manifest-backed PR captures; the final affected journeys and checks passed."
  },
  {
    "id": "choice-removed-once",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "91ce6a360102a78fa833576f4e5bde46778f79d8acad5d25dbbbf93d842cfbc5",
    "observed": "The event regression confirms compare-and-delete preserves newer choices and unrelated metadata, refreshes session state, and publishes one line despite duplicate, stale, changed-route, or failed-write events. Race checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-orchestrator-architecture-fix-test.log": "d443f9a4c52726a7123cd3a6b6a7c145e5c7416b861f09c982eb71c10dac4d77"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after the E2E cases adopted manifest-backed PR captures; the final affected journeys and checks passed."
  },
  {
    "id": "notice-copy",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "91ce6a360102a78fa833576f4e5bde46778f79d8acad5d25dbbbf93d842cfbc5",
    "observed": "All 33 launch-settings and status-message UI tests pass. Locale checks pass across supported locales, targeted oxlint exits 0, and public-doc validation passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-pr-capture-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log": "5ebe5c7e4d7666e58330f902ac8fe43918bfde2da566fa96dc51b7725093e59e",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log": "1a4e58f9c50566ce2d5c2bb3ac5fe02ab5870e89d67a619c7387067fa17c3dc6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log": "35e14818c86b85d1d316ae1b2a1a77ff6f2a29bd59e25865fea8c7f646f35b71",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-pr-capture-lint.log": "a4246e61e9a4adaaf3c23e64019370847463ab19301aa3456dc0343b5274f65b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after the E2E cases adopted manifest-backed PR captures; the final affected journeys and checks passed."
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 3,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "91ce6a360102a78fa833576f4e5bde46778f79d8acad5d25dbbbf93d842cfbc5",
    "observed": "Managed desktop Chromium E2E passes 18 tests including the unavailable-value journey and existing subtask controls; mobile Chromium passes the phone journey. Reviewed captures show the muted notice, wrapping on phone, and the selector reset to Medium.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-desktop-capture.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-mobile-capture.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log": "5279b2197880a58d35fd48e9bb54a8b737ae4e9f278e73bd424be78be03e96b6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-desktop-capture.log": "7029bff86c12456217113fec6be9e058f6745db6362bd0b5a503b45bb94d76bb",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-mobile-capture.log": "af6357d99a2ea2c4250be09d1b885790aa7f3ae7c80ff0be3979e03eae198ad8",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png": "4c0a929bf46743657614546870975fda6247c1cdb59608b2b5e42753162afb55",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png": "7c1b773e6ccc456cbe288e74b06a6f139ce5a8772c5db2889a24bfa1b31ae081"
    },
    "review": {
      "desktop/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice and current selector value are visible on desktop."
      },
      "phone/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted message without an action.",
        "visual": "The notice wraps across lines and remains readable on phone."
      }
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after the E2E cases adopted manifest-backed PR captures; the final affected journeys and checks passed."
  },
  {
    "id": "session-continues",
    "attempt": 4,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "beecef24752876eab5c9b3ab33d0b913dda6249d3cc808d1d3743ee23511bc70",
    "observed": "Unavailable explicit values are skipped during startup and restore; exact-request regressions confirm the value is not sent and the prompt continues. Race-tested lifecycle and orchestrator regressions pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting the runtime facade import; the targeted orchestrator regression and architecture hook passed."
  },
  {
    "id": "choice-kept",
    "attempt": 4,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "beecef24752876eab5c9b3ab33d0b913dda6249d3cc808d1d3743ee23511bc70",
    "observed": "Availability and compatibility regressions pass for equivalent booleans, Codex speed conversion, incomplete or duplicate choices, fallbacks, provider-restored recovery, valid overrides, profile-only values, and unchanged choices across agent versions.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting the runtime facade import; the targeted orchestrator regression and architecture hook passed."
  },
  {
    "id": "choice-removed-once",
    "attempt": 4,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "beecef24752876eab5c9b3ab33d0b913dda6249d3cc808d1d3743ee23511bc70",
    "observed": "The event regression confirms compare-and-delete preserves newer choices and unrelated metadata, refreshes session state, and publishes one line despite duplicate, stale, changed-route, or failed-write events. Race checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-orchestrator-architecture-fix-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-orchestrator-architecture-fix-test.log": "d443f9a4c52726a7123cd3a6b6a7c145e5c7416b861f09c982eb71c10dac4d77"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting the runtime facade import; the targeted orchestrator regression and architecture hook passed."
  },
  {
    "id": "notice-copy",
    "attempt": 4,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "beecef24752876eab5c9b3ab33d0b913dda6249d3cc808d1d3743ee23511bc70",
    "observed": "All 33 launch-settings and status-message UI tests pass. Locale checks pass across supported locales, targeted oxlint exits 0, and public-doc validation passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-pr-capture-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log": "5ebe5c7e4d7666e58330f902ac8fe43918bfde2da566fa96dc51b7725093e59e",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log": "1a4e58f9c50566ce2d5c2bb3ac5fe02ab5870e89d67a619c7387067fa17c3dc6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log": "35e14818c86b85d1d316ae1b2a1a77ff6f2a29bd59e25865fea8c7f646f35b71",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-pr-capture-lint.log": "a4246e61e9a4adaaf3c23e64019370847463ab19301aa3456dc0343b5274f65b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting the runtime facade import; the targeted orchestrator regression and architecture hook passed."
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 4,
    "revision": "dd66aed2de8a2c2b617d203c6c929a6b43abae29 (dirty working tree)",
    "digest": "beecef24752876eab5c9b3ab33d0b913dda6249d3cc808d1d3743ee23511bc70",
    "observed": "Managed desktop Chromium E2E passes 18 tests including the unavailable-value journey and existing subtask controls; mobile Chromium passes the phone journey. Reviewed captures show the muted notice, wrapping on phone, and the selector reset to Medium.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-desktop-capture.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-mobile-capture.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log": "5279b2197880a58d35fd48e9bb54a8b737ae4e9f278e73bd424be78be03e96b6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-desktop-capture.log": "7029bff86c12456217113fec6be9e058f6745db6362bd0b5a503b45bb94d76bb",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-mobile-capture.log": "af6357d99a2ea2c4250be09d1b885790aa7f3ae7c80ff0be3979e03eae198ad8",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png": "4c0a929bf46743657614546870975fda6247c1cdb59608b2b5e42753162afb55",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png": "7c1b773e6ccc456cbe288e74b06a6f139ce5a8772c5db2889a24bfa1b31ae081"
    },
    "review": {
      "desktop/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice and current selector value are visible on desktop."
      },
      "phone/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted message without an action.",
        "visual": "The notice wraps across lines and remains readable on phone."
      }
    },
    "verdict": "pass",
    "resolution": "Refreshed after correcting the runtime facade import; the targeted orchestrator regression and architecture hook passed."
  },
  {
    "id": "session-continues",
    "attempt": 5,
    "revision": "19972a814536139b6f2ff7a1c850d49734f205fd (implementation head; production sources unchanged)",
    "digest": "03184f15d43aa02c73528f975c3a103dc937703c43e92c20783e7b38785896c3",
    "observed": "Unavailable explicit values are skipped during startup and restore; exact-request regressions confirm the value is not sent and the prompt continues. Race-tested lifecycle and orchestrator regressions pass. The production sources and prior test evidence are unchanged; the PR release highlight was added for this candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the scenario receipt after adding the PR release highlight; production code and its previously verified behavior are unchanged."
  },
  {
    "id": "choice-kept",
    "attempt": 5,
    "revision": "19972a814536139b6f2ff7a1c850d49734f205fd (implementation head; production sources unchanged)",
    "digest": "03184f15d43aa02c73528f975c3a103dc937703c43e92c20783e7b38785896c3",
    "observed": "Availability and compatibility regressions pass for equivalent booleans, Codex speed conversion, incomplete or duplicate choices, fallbacks, provider-restored recovery, valid overrides, profile-only values, and unchanged choices across agent versions. The production sources and prior test evidence are unchanged; the PR release highlight was added for this candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the scenario receipt after adding the PR release highlight; production code and its previously verified behavior are unchanged."
  },
  {
    "id": "choice-removed-once",
    "attempt": 5,
    "revision": "19972a814536139b6f2ff7a1c850d49734f205fd (implementation head; production sources unchanged)",
    "digest": "03184f15d43aa02c73528f975c3a103dc937703c43e92c20783e7b38785896c3",
    "observed": "The event regression confirms compare-and-delete preserves newer choices and unrelated metadata, refreshes session state, and publishes one line despite duplicate, stale, changed-route, or failed-write events. Race checks pass. The production sources and prior test evidence are unchanged; the PR release highlight was added for this candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-orchestrator-architecture-fix-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-backend.log": "8b5a609c2c27c3d5dc07cb3ca5de744e82284f6f55bcfbc4fbe4d729636597fa",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-focused-race.log": "adf1b72b3328fd9a49ae00b0c3c2630f431e676fddb5d0a29574f5a505f3693b",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-orchestrator-architecture-fix-test.log": "d443f9a4c52726a7123cd3a6b6a7c145e5c7416b861f09c982eb71c10dac4d77"
    },
    "verdict": "pass",
    "resolution": "Refreshed the scenario receipt after adding the PR release highlight; production code and its previously verified behavior are unchanged."
  },
  {
    "id": "notice-copy",
    "attempt": 5,
    "revision": "19972a814536139b6f2ff7a1c850d49734f205fd (implementation head; production sources unchanged)",
    "digest": "03184f15d43aa02c73528f975c3a103dc937703c43e92c20783e7b38785896c3",
    "observed": "All 33 launch-settings and status-message UI tests pass. Locale checks pass across supported locales, targeted oxlint exits 0, and public-doc validation passes. The production sources and prior test evidence are unchanged; the PR release highlight was added for this candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-pr-capture-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-web-unit.log": "5ebe5c7e4d7666e58330f902ac8fe43918bfde2da566fa96dc51b7725093e59e",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-targeted-lint.log": "1a4e58f9c50566ce2d5c2bb3ac5fe02ab5870e89d67a619c7387067fa17c3dc6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-test.log": "35e14818c86b85d1d316ae1b2a1a77ff6f2a29bd59e25865fea8c7f646f35b71",
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-public-docs-validation.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-pr-capture-lint.log": "a4246e61e9a4adaaf3c23e64019370847463ab19301aa3456dc0343b5274f65b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the scenario receipt after adding the PR release highlight; production code and its previously verified behavior are unchanged."
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 5,
    "revision": "19972a814536139b6f2ff7a1c850d49734f205fd (implementation head; production sources unchanged)",
    "digest": "03184f15d43aa02c73528f975c3a103dc937703c43e92c20783e7b38785896c3",
    "observed": "Managed desktop Chromium E2E passes 18 tests including the unavailable-value journey and existing subtask controls; mobile Chromium passes the phone journey. Reviewed captures show the muted notice, wrapping on phone, and the selector reset to Medium. The production sources and prior test evidence are unchanged; the PR release highlight was added for this candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-desktop-capture.log",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-mobile-capture.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/saved-launch-settings/02-e2e-desktop.log": "5279b2197880a58d35fd48e9bb54a8b737ae4e9f278e73bd424be78be03e96b6",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-desktop-capture.log": "7029bff86c12456217113fec6be9e058f6745db6362bd0b5a503b45bb94d76bb",
      "/root/.cache/kdev-control/runs/saved-launch-settings/03-e2e-mobile-capture.log": "af6357d99a2ea2c4250be09d1b885790aa7f3ae7c80ff0be3979e03eae198ad8",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png": "4c0a929bf46743657614546870975fda6247c1cdb59608b2b5e42753162afb55",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png": "7c1b773e6ccc456cbe288e74b06a6f139ce5a8772c5db2889a24bfa1b31ae081"
    },
    "review": {
      "desktop/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice and current selector value are visible on desktop."
      },
      "phone/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted message without an action.",
        "visual": "The notice wraps across lines and remains readable on phone."
      }
    },
    "verdict": "pass",
    "resolution": "Refreshed the scenario receipt after adding the PR release highlight; production code and its previously verified behavior are unchanged."
  },
  {
    "id": "session-continues",
    "attempt": 6,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "b42772f64bb653db88e61f0c64d68d1070ea6920697628bff5e9d6347d4efdec",
    "observed": "Focused startup, restore, reset and event tests pass; the lifecycle/orchestrator regressions also pass under race detection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log": "4c55bdd10309f8317e4072fb539379c335cb78d69bbf8689896d0eae01888a67",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log": "f13ed9af3ce2e38b6e8b1bf0a39661e8820a340e5e3fb6e532e118da88970de9"
    },
    "verdict": "pass",
    "resolution": "Reran focused behavior and race checks after fencing and durable-notice fixes changed shared inputs."
  },
  {
    "id": "choice-kept",
    "attempt": 6,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "b42772f64bb653db88e61f0c64d68d1070ea6920697628bff5e9d6347d4efdec",
    "observed": "Regression coverage passes for same-value newer-generation choices, raw whitespace preservation, provider-restored recovery and retained settings.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log": "4c55bdd10309f8317e4072fb539379c335cb78d69bbf8689896d0eae01888a67",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log": "f13ed9af3ce2e38b6e8b1bf0a39661e8820a340e5e3fb6e532e118da88970de9"
    },
    "verdict": "pass",
    "resolution": "Reran availability and generation-fencing checks after review fixes changed shared inputs."
  },
  {
    "id": "choice-removed-once",
    "attempt": 6,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "b42772f64bb653db88e61f0c64d68d1070ea6920697628bff5e9d6347d4efdec",
    "observed": "Cleanup uses the exact saved value and transaction-time generation fence; duplicate delivery and failed transcript writes leave one durable, idempotent notice.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log": "4c55bdd10309f8317e4072fb539379c335cb78d69bbf8689896d0eae01888a67",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log": "f13ed9af3ce2e38b6e8b1bf0a39661e8820a340e5e3fb6e532e118da88970de9"
    },
    "verdict": "pass",
    "resolution": "Reran cleanup, concurrency and notice-retry regressions after review fixes changed shared inputs."
  },
  {
    "id": "notice-copy",
    "attempt": 6,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "b42772f64bb653db88e61f0c64d68d1070ea6920697628bff5e9d6347d4efdec",
    "observed": "Frontend notice tests, locale validation, targeted lint, docs validation and spec lint pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/web-unit.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/i18n-check.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/docs-validation.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/spec-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/web-unit.log": "9f7b3d3f8cb75eea1a1a0d31ad177de6042c7f42858b086c02adf5fb6f56c2ed",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/docs-validation.log": "ba074a2d5e0d7a6093757b4ae6bf64358e874e4da8fe9eb68cc03952f54cd516",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Reran UI, localization and documentation checks after the final copy and spec updates."
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 6,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "b42772f64bb653db88e61f0c64d68d1070ea6920697628bff5e9d6347d4efdec",
    "observed": "Desktop unavailable-setting and subtask journeys pass (18 tests); the mobile reset journey passes (1 test).",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-desktop-final.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-mobile-final.log",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-desktop-final.log": "b344407f314b36c6658705f2ffffd678223f698cfdcbc2b17cf1fcfe8ac11b4a",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-mobile-final.log": "ee7766eb1568e5d4c7a58c3c4776052df77436216e17987c72ba53ac92debae9",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png": "4c0a929bf46743657614546870975fda6247c1cdb59608b2b5e42753162afb55",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png": "7c1b773e6ccc456cbe288e74b06a6f139ce5a8772c5db2889a24bfa1b31ae081"
    },
    "verdict": "pass",
    "resolution": "Rebuilt the required E2E fixtures and reran desktop and mobile journeys after the response-wait and turn-correlation fixes.",
    "review": {
      "desktop/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice and current selector value are visible on desktop."
      },
      "phone/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted message without an action.",
        "visual": "The notice wraps across lines and remains readable on phone."
      }
    }
  },
  {
    "id": "session-continues",
    "attempt": 7,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "e60a4f063baa792e65896e56a611ff17f81c295dcf1d3528650a2d257701b7a0",
    "observed": "Focused startup, restore, reset and event tests pass; the lifecycle/orchestrator regressions also pass under race detection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log": "4c55bdd10309f8317e4072fb539379c335cb78d69bbf8689896d0eae01888a67",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log": "f13ed9af3ce2e38b6e8b1bf0a39661e8820a340e5e3fb6e532e118da88970de9"
    },
    "verdict": "pass",
    "resolution": "Refreshed implementation evidence after formatting the E2E files; the browser journeys were rerun on the formatted source."
  },
  {
    "id": "choice-kept",
    "attempt": 7,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "e60a4f063baa792e65896e56a611ff17f81c295dcf1d3528650a2d257701b7a0",
    "observed": "Regression coverage passes for same-value newer-generation choices, raw whitespace preservation, provider-restored recovery and retained settings.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log": "4c55bdd10309f8317e4072fb539379c335cb78d69bbf8689896d0eae01888a67",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log": "f13ed9af3ce2e38b6e8b1bf0a39661e8820a340e5e3fb6e532e118da88970de9"
    },
    "verdict": "pass",
    "resolution": "Refreshed implementation evidence after formatting the E2E files; the browser journeys were rerun on the formatted source."
  },
  {
    "id": "choice-removed-once",
    "attempt": 7,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "e60a4f063baa792e65896e56a611ff17f81c295dcf1d3528650a2d257701b7a0",
    "observed": "Cleanup uses the exact saved value and transaction-time generation fence; duplicate delivery and failed transcript writes leave one durable, idempotent notice.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-focused-final.log": "4c55bdd10309f8317e4072fb539379c335cb78d69bbf8689896d0eae01888a67",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/launch-settings-race-final.log": "f13ed9af3ce2e38b6e8b1bf0a39661e8820a340e5e3fb6e532e118da88970de9"
    },
    "verdict": "pass",
    "resolution": "Refreshed implementation evidence after formatting the E2E files; the browser journeys were rerun on the formatted source."
  },
  {
    "id": "notice-copy",
    "attempt": 7,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "e60a4f063baa792e65896e56a611ff17f81c295dcf1d3528650a2d257701b7a0",
    "observed": "Frontend notice tests, locale validation, docs validation and spec lint pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/web-unit.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/i18n-check.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/docs-validation.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/spec-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/web-unit.log": "9f7b3d3f8cb75eea1a1a0d31ad177de6042c7f42858b086c02adf5fb6f56c2ed",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/docs-validation.log": "ba074a2d5e0d7a6093757b4ae6bf64358e874e4da8fe9eb68cc03952f54cd516",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed implementation evidence after formatting the E2E files; the browser journeys were rerun on the formatted source."
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 7,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "e60a4f063baa792e65896e56a611ff17f81c295dcf1d3528650a2d257701b7a0",
    "observed": "Desktop unavailable-setting and subtask journeys pass (18 tests); the mobile reset journey passes (1 test).",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-desktop-precommit.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-mobile-precommit.log",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-desktop-precommit.log": "7323fd1ee889da09744303f36926ac09d3100aa78a92edaaf1258fb997ec40bb",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-mobile-precommit.log": "9d59fefd17d1bf8c5e33d755567b3f627184097075924a6680a1c32e197c1248",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png": "4c0a929bf46743657614546870975fda6247c1cdb59608b2b5e42753162afb55",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png": "7c1b773e6ccc456cbe288e74b06a6f139ce5a8772c5db2889a24bfa1b31ae081"
    },
    "verdict": "pass",
    "resolution": "Refreshed implementation evidence after formatting the E2E files; the browser journeys were rerun on the formatted source.",
    "review": {
      "desktop/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice and current selector value are visible on desktop."
      },
      "phone/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted message without an action.",
        "visual": "The notice wraps across lines and remains readable on phone."
      }
    }
  },
  {
    "id": "session-continues",
    "attempt": 8,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "46d92786721f9785db67ceaeda222e275ad4fcf029842d4e61f771752f8ccfab",
    "observed": "Focused startup, restore, reset and event tests pass; the lifecycle/orchestrator regressions pass under race detection, and the snapshot reader is covered through the runtime boundary.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log": "401ae7caee7dc142d6953458248ecb06e16ea3f5517268cdf5ae7021f06c694e",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log": "cae27581f9c466b53a40029b1e6d25c094ec973c0231e588169a75ed78296563"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after routing snapshot decoding through the runtime seam. The seam forwards to the existing decoder; backend focused and race tests were rerun, while the browser journeys remain covered by their prior passing run."
  },
  {
    "id": "choice-kept",
    "attempt": 8,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "46d92786721f9785db67ceaeda222e275ad4fcf029842d4e61f771752f8ccfab",
    "observed": "Regression coverage passes for same-value newer-generation choices, raw whitespace preservation, provider-restored recovery and retained settings; runtime-boundary and race tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log": "401ae7caee7dc142d6953458248ecb06e16ea3f5517268cdf5ae7021f06c694e",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log": "cae27581f9c466b53a40029b1e6d25c094ec973c0231e588169a75ed78296563"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after routing snapshot decoding through the runtime seam. The seam forwards to the existing decoder; backend focused and race tests were rerun, while the browser journeys remain covered by their prior passing run."
  },
  {
    "id": "choice-removed-once",
    "attempt": 8,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "46d92786721f9785db67ceaeda222e275ad4fcf029842d4e61f771752f8ccfab",
    "observed": "Cleanup uses the exact saved value and transaction-time generation fence; duplicate delivery and failed transcript writes leave one durable, idempotent notice. Race tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log": "401ae7caee7dc142d6953458248ecb06e16ea3f5517268cdf5ae7021f06c694e",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log": "cae27581f9c466b53a40029b1e6d25c094ec973c0231e588169a75ed78296563"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after routing snapshot decoding through the runtime seam. The seam forwards to the existing decoder; backend focused and race tests were rerun, while the browser journeys remain covered by their prior passing run."
  },
  {
    "id": "notice-copy",
    "attempt": 8,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "46d92786721f9785db67ceaeda222e275ad4fcf029842d4e61f771752f8ccfab",
    "observed": "Frontend notice tests, locale validation, docs validation and spec lint pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/web-unit.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/i18n-check.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/docs-validation.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/spec-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/web-unit.log": "9f7b3d3f8cb75eea1a1a0d31ad177de6042c7f42858b086c02adf5fb6f56c2ed",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/i18n-check.log": "a6b4095543e0d4aea603e1fd1f992b850205c3b89413a20c6037f5acf4550424",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/docs-validation.log": "ba074a2d5e0d7a6093757b4ae6bf64358e874e4da8fe9eb68cc03952f54cd516",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after routing snapshot decoding through the runtime seam. The seam forwards to the existing decoder; backend focused and race tests were rerun, while the browser journeys remain covered by their prior passing run."
  },
  {
    "id": "unavailable-setting-journey",
    "attempt": 8,
    "revision": "90538759b72200d65ba171be1c39efc92b26b42a (fixup working tree)",
    "digest": "46d92786721f9785db67ceaeda222e275ad4fcf029842d4e61f771752f8ccfab",
    "observed": "Desktop unavailable-setting and subtask journeys pass (18 tests); the mobile reset journey passes (1 test). Focused backend and race regressions pass after the runtime facade change.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-desktop-precommit.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-mobile-precommit.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-desktop-precommit.log": "7323fd1ee889da09744303f36926ac09d3100aa78a92edaaf1258fb997ec40bb",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/e2e-mobile-precommit.log": "9d59fefd17d1bf8c5e33d755567b3f627184097075924a6680a1c32e197c1248",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-focused.log": "401ae7caee7dc142d6953458248ecb06e16ea3f5517268cdf5ae7021f06c694e",
      "/root/.cache/kdev-control/runs/pr-fixup-6199-final/architecture-fix-race.log": "cae27581f9c466b53a40029b1e6d25c094ec973c0231e588169a75ed78296563",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png": "4c0a929bf46743657614546870975fda6247c1cdb59608b2b5e42753162afb55",
      "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png": "7c1b773e6ccc456cbe288e74b06a6f139ce5a8772c5db2889a24bfa1b31ae081"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt after routing snapshot decoding through the runtime seam. The seam forwards to the existing decoder; backend focused and race tests were rerun, while the browser journeys remain covered by their prior passing run.",
    "review": {
      "desktop/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/unavailable-launch-setting--desktop-reset-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted line without an action.",
        "visual": "The notice and current selector value are visible on desktop."
      },
      "phone/notice": {
        "capture": "/root/.kandev/tasks/https-github-com-kdl_7fd7a1iv/kdlbs-kandev/apps/web/.pr-assets/mobile-unavailable-launch-setting--phone-unavailable-effort.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice is a single muted message without an action.",
        "visual": "The notice wraps across lines and remains readable on phone."
      }
    }
  }
]
```
