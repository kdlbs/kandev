---
id: 04-voice-mode
title: Simplify Voice Mode preferences
status: done
wave: 4
depends_on:
  - 01-plugin-detail
  - 02-plugin-discovery
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-001
  - REQ-PLUGINS-SETTINGS-002
  - REQ-PLUGINS-SETTINGS-005
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-001.3
  - AC-PLUGINS-SETTINGS-002.1
  - AC-PLUGINS-SETTINGS-002.2
  - AC-PLUGINS-SETTINGS-005.1
  - AC-PLUGINS-SETTINGS-005.2
  - AC-PLUGINS-SETTINGS-005.3
  - AC-PLUGINS-SETTINGS-005.4
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Simplify Voice Mode preferences

## Scope

Use the attached `../kdlbs-kandev-plugin-voice-main` worktree. Own `ui/src/index.tsx`, `ui/src/settings-page.tsx`, `ui/src/strings.ts`, the Voice manifest description, relevant UI tests, bundle smoke, and README. Use the supported personal slot and `SettingsRow` when available. Register once on older hosts through the legacy slot and verify the fallback against the exact pinned SDK. Keep existing preference values, keybindings, voice behavior, and server settings.

Move provider and engine details next to the advanced controls. Show the real microphone or relay availability when the plugin has that information. Give a clear setup destination to users who need an administrator's help. The host app owns the opt-in packaged browser tests. Use the package upload path that other packaged plugin tests use. This work order builds and tests the package locally.

## ASCII UI preview

UI-01 excerpt from the [combined preview](plan.md#ui-01--voice-mode-and-shared-plugin-detail).

```text
Desktop                              Phone
Dictation                            Dictation
  Language [Browser language v]        Language [Browser language v]
  Recording [Press to start/stop v]    Tap to start or stop recording.
  Send after dictation [Off]           Send after dictation [Off]
  Edit dictation shortcut              Edit dictation shortcut
Voice conversations                  Voice conversations
  Voice [Marin v]                      Voice [Marin v]
> Advanced                           > Advanced
```

Both views start with the personal enable switch. On the phone, fields stack in the Settings scroll pane. Preserve the desktop recording preference when viewing on touch. Keep feedback beside the affected group.

## Implementation acceptance

1. A packaged Voice build shows the new hierarchy on desktop and phone, with and without `ui/plugin.css`. The primary switch has a 44px phone hit area. Native sections and the fallback remain keyboard usable.
2. A signed-in member saves a Voice preference without changing another user's value or opening admin configuration. Search finds Voice Mode, microphone, and dictation. The shortcut link reveals the correct row.
3. Advanced choices apply to their existing engines. Touch leaves the stored desktop mode intact. The bundle smoke verifies both slot choices and re-enable with the legacy and current host UI shapes.

## Verification

Record the attached repo commit and package path. Add opt-in real-package coverage under `tests/auth/voice-mode-settings-packaged.spec.ts` and `tests/plugins/mobile-voice-mode-settings-packaged.spec.ts`. Use `KANDEV_E2E_VOICE_PACKAGE` for the supplied archive path. Run from the Kandev repo root with Node 24, Go 1.26, and the Voice repo's pinned pnpm.

```bash
settings_repo="$PWD"
voice_repo="$(cd ../kdlbs-kandev-plugin-voice-main && pwd)"
make -C "$voice_repo" 'PNPM=npx --yes pnpm@10.34.5' ui-install
make -C "$voice_repo" 'PNPM=npx --yes pnpm@10.34.5' typecheck test-ui smoke-bundle
make -C "$voice_repo" 'PNPM=npx --yes pnpm@10.34.5' verify-package-host KANDEV_TOOLING="$settings_repo/apps/backend"
voice_package="$voice_repo/$(make --no-print-directory -s -C "$voice_repo" package-file)"
KANDEV_E2E_VOICE_PACKAGE="$voice_package" pnpm --dir apps/web e2e:run --host --shards 1 --project auth tests/auth/voice-mode-settings-packaged.spec.ts
KANDEV_E2E_VOICE_PACKAGE="$voice_package" pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-voice-mode-settings-packaged.spec.ts
```

## Results

- `ui-install` passed with the Voice repo's pinned pnpm.
- Voice `typecheck`, 160 unit tests, bundle build, and `smoke-built-bundle.mjs` passed. The smoke checks both legacy and current settings-slot registration.
- `verify-package-host` passed (`manifest.yaml`, server binary, UI bundle, stylesheet, and Whisper worker).
- Packaged host build: `kandev-plugin-voice-0.3.0.tar.gz` at `cdad2cf`.
- `tests/auth/voice-mode-settings-packaged.spec.ts` passed with member preference persistence and shortcut search.
- `tests/plugins/mobile-voice-mode-settings-packaged.spec.ts` passed with the Dictation/Voice conversations order, touch help, 44px switch target, and Advanced disclosure.
