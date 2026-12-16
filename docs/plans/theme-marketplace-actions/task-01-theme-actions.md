---
id: "01-theme-actions"
specification_version: 1
title: "Install and remove packages from Browse-style theme cards"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-THEMES-003
acceptance_criteria:
  - AC-PLUGINS-THEMES-003.1
  - AC-PLUGINS-THEMES-003.3
  - AC-PLUGINS-THEMES-003.4
  - AC-PLUGINS-THEMES-003.5
  - AC-PLUGINS-THEMES-003.6
  - AC-PLUGINS-THEMES-003.7
  - AC-PLUGINS-THEMES-003.8
system_design:
  - ../../specs/plugins/system-design/theme-packages.md
---

# Task 01. Install and remove from the Themes tab

## Summary

Reuse the plugin browser's layout and give each manageable theme one direct
action. Verify both transitions against the installed package and the choices
available in Appearance on desktop and phone.

## In scope

- Start with a failing wrong-kind removal test. Implement the guarded delete
  operation, then test the client and the direct prepare/commit path.
- Reuse the Browse presentation and route the action through plugin hooks.
  Keep manual file review, read-only access and Installed updates working.
- Translate new copy, update the how-to in `docs/public/appearance.md`, and
  exercise the complete flow with local package fixtures.

## Out of scope

No new theme, registry change, preference migration, automatic selection,
change to plugin uninstall behavior, or change to the manual file report.

## Acceptance

1. The Themes results match Browse on desktop and phone. A manageable card
   offers one command. Non-admins can browse without modifying the instance.
2. Install and Remove work on the selected data-only package without an
   intermediate screen. The installed record, card and Appearance agree.
   The saved browser choice survives removal and returns when eligible.
3. Wrong kind, stale version, duplicate activation, digest failure and
   interrupted refresh leave a recoverable state. Existing plugin cards,
   local imports and theme updates retain their own behaviors.

## ASCII UI preview

[Full preview and sizing](plan.md#ascii-ui-preview). UI-01 and UI-02 cover
AC-PLUGINS-THEMES-003.1 and .5. UI-03 covers .3, .4 and .6 through .8.

```text
UI-01  Desktop Themes, after install
[Search themes] [Sort v]              [Refresh] [Import theme]
[P] Pitch black v1.1.2 [Remove]    [S] Slate v1.0.0 [Install]
    Warm gray on black.                Cool gray backgrounds.
    by kdlbs  MIT          Repo        by Studio  MIT    Repo

UI-02  Phone Themes, before install
[Search themes                  ]
[Sort v] [Refresh] [Import theme]
[P] Pitch black        [Install]
    v1.1.2
    Warm gray on black.
    by kdlbs  MIT          Repo

UI-03  Same card through a cycle
[Install] -> [Installing] -> [Remove] -> [Removing] -> [Install]
Install failed.                                      [Install]
Member view                                           Installed
```

Only controls initiate writes. Keep the action reachable as the metadata
wraps, use the page scroller and preserve the active query. The names and
spacing are examples. No extra dialog or automatic navigation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_keepalive_test.go",
    "apps/backend/internal/office/service/agent_error_session_verdict_test.go",
    "apps/backend/internal/plugins/themes_handlers.go",
    "apps/backend/internal/plugins/themes_handlers_test.go",
    "apps/backend/internal/plugins/service_themes.go",
    "apps/backend/internal/plugins/service_themes_test.go",
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/theme_reviews.go",
    "apps/backend/internal/plugins/service_theme_updates_test.go",
    "apps/backend/internal/plugins/themes/testdata/sample/manifest.yaml",
    "apps/backend/internal/plugins/themes/testdata/sample/themes/night.json",
    "apps/backend/internal/plugins/themes/testdata/sample/themes/paper.json",
    "apps/web/lib/api/domains/themes-api.ts",
    "apps/web/lib/api/domains/themes-api.test.ts",
    "apps/web/components/settings/plugins/plugins-settings.tsx",
    "apps/web/components/settings/plugins/marketplace-browser.tsx",
    "apps/web/components/settings/plugins/marketplace-entry-row.tsx",
    "apps/web/components/settings/plugins/marketplace-entry-row.test.tsx",
    "apps/web/components/settings/plugins/theme-marketplace.tsx",
    "apps/web/components/settings/plugins/theme-marketplace.test.tsx",
    "apps/web/components/settings/plugins/theme-import-dialog.tsx",
    "apps/web/components/settings/plugins/use-plugin-actions.ts",
    "apps/web/components/settings/plugins/use-plugin-actions.test.tsx",
    "apps/web/components/settings/theme-settings-card.tsx",
    "apps/web/hooks/domains/plugins/use-marketplace.ts",
    "apps/web/hooks/domains/plugins/use-marketplace.test.ts",
    "apps/web/hooks/domains/plugins/use-plugins.ts",
    "apps/web/hooks/domains/plugins/use-plugins.test.ts",
    "apps/web/hooks/domains/plugins/use-theme-inventory.ts",
    "apps/web/hooks/domains/plugins/use-theme-inventory.test.ts",
    "apps/web/hooks/domains/plugins/use-theme-import.ts",
    "apps/web/hooks/domains/plugins/use-theme-import.test.ts",
    "apps/web/src/locales/en/plugins.json",
    "apps/web/src/locales/fr/plugins.json",
    "apps/web/src/locales/ja/plugins.json",
    "apps/web/src/locales/ko/plugins.json",
    "apps/web/src/locales/pseudo/plugins.json",
    "apps/web/src/locales/pt-pt/plugins.json",
    "apps/web/src/locales/zh-cn/plugins.json",
    "apps/web/src/locales/zh-hk/plugins.json",
    "apps/web/src/locales/zh-tw/plugins.json",
    "apps/web/e2e/tests/plugins/theme-marketplace.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-theme-marketplace.spec.ts",
    "apps/web/e2e/tests/plugins/theme-marketplace-flow.ts",
    "apps/web/e2e/tests/plugins/theme-marketplace-update-flow.ts",
    "apps/web/e2e/tests/plugins/mobile-theme-marketplace-update.spec.ts",
    "apps/web/e2e/tests/plugins/theme-package-fixture.ts",
    "apps/web/e2e/tests/settings/theme-flow.ts",
    "apps/web/e2e/tests/settings/application-themes.spec.ts",
    "apps/web/e2e/tests/settings/mobile-application-themes.spec.ts",
    "apps/web/hooks/domains/plugins/theme-loader.ts",
    "apps/web/lib/types/plugins.ts",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/slices/plugins/plugins-slice.ts",
    "apps/web/lib/state/slices/plugins/plugins-slice.test.ts",
    "apps/web/lib/state/slices/plugins/types.ts",
    "docs/public/plugins.md",
    "docs/public/appearance.md"
  ],
  "scenarios": [
    {
      "id": "guarded-removal",
      "owner": "01-theme-actions",
      "ac": ["AC-PLUGINS-THEMES-003.3", "AC-PLUGINS-THEMES-003.4", "AC-PLUGINS-THEMES-003.7"],
      "setup": "Use a member, an admin, an installed theme and a different distribution sharing a stale listing ID.",
      "action": "Try removal as a member, against a non-theme and against a changed version. Then remove the matching theme as admin.",
      "expected": "Rejected operations leave records and files intact. Only the matching theme disappears from the registry and inventory, including after reload. A repeated delete cannot remove a new installation of the same version.",
      "check": "Go TestThemeRemovalGuards and TestThemeLifecycleNeverStartsRuntime with record, disk and inventory readback.",
      "surfaces": []
    },
    {
      "id": "browse",
      "owner": "01-theme-actions",
      "ac": ["AC-PLUGINS-THEMES-003.1", "AC-PLUGINS-THEMES-003.4", "AC-PLUGINS-THEMES-003.5"],
      "setup": "Provide a local source with a long title, custom attribution and description. Render member and admin states.",
      "action": "Search, clear, resize and tab through the controls. Open Browse for comparison.",
      "expected": "Shared cards and result states, readable source and license, one column on phones, no member mutations, reachable actions and no sideways scroll.",
      "check": "ThemeMarketplace and MarketplaceEntryRow Vitest cases plus Playwright layout assertions and UI-01 and UI-02 capture review.",
      "surfaces": ["desktop/available", "phone/available", "desktop/read-only", "phone/read-only"]
    },
    {
      "id": "direct-install",
      "owner": "01-theme-actions",
      "ac": ["AC-PLUGINS-THEMES-003.3", "AC-PLUGINS-THEMES-003.5", "AC-PLUGINS-THEMES-003.6", "AC-PLUGINS-THEMES-003.8"],
      "setup": "A verified Night and Paper fixture is available and the browser has a built-in selection.",
      "action": "Activate Install twice while the first request is pending. Open Appearance, select Night, save and reload.",
      "expected": "One prepare and one commit with the expected release, no review surface, no redirect, Remove on success, both variants available and the choice unchanged until saved.",
      "check": "Vitest request assertions and Playwright network, inventory, picker and saved-choice checks with UI-03 captures.",
      "surfaces": ["desktop/installing", "phone/installing", "desktop/installed", "phone/installed", "desktop/appearance", "phone/appearance"]
    },
    {
      "id": "remove-and-recover",
      "owner": "01-theme-actions",
      "ac": ["AC-PLUGINS-THEMES-003.3", "AC-PLUGINS-THEMES-003.4", "AC-PLUGINS-THEMES-003.7"],
      "setup": "Save Night and advertise a newer version. Keep another theme available.",
      "action": "Use Remove on the matching listing, reload Appearance, then reinstall the same variant.",
      "expected": "Only the installed version is targeted. The card returns to Install, both variants disappear and the saved reference survives fallback. Reinstall restores the eligible saved variant.",
      "check": "Playwright checks the delete target, package list, inventory, saved reference and effective colors before and after reload. Inspect UI-03.",
      "surfaces": ["desktop/update-available", "phone/update-available", "desktop/removing", "phone/removing", "desktop/fallback", "phone/fallback", "desktop/restored", "phone/restored"]
    },
    {
      "id": "retry",
      "owner": "01-theme-actions",
      "ac": ["AC-PLUGINS-THEMES-003.1", "AC-PLUGINS-THEMES-003.8"],
      "setup": "Use a wrong digest, then a valid one. Simulate a lost response after a mutation and a failed refresh.",
      "action": "Install, change the filter during the request, retry the read and correct the digest before reinstalling.",
      "expected": "Bad bytes never commit. No stale card overwrites the query or repeats a write. The error is announced and focus remains usable. Read failure preserves the last known inventory.",
      "check": "Vitest deferred response and rejected request cases plus Playwright bad digest and retry with visible state inspection.",
      "surfaces": ["desktop/error", "phone/error", "desktop/retry", "phone/retry"]
    },
    {
      "id": "other-paths",
      "owner": "01-theme-actions",
      "ac": ["AC-PLUGINS-THEMES-003.3", "AC-PLUGINS-THEMES-003.5"],
      "setup": "Use the existing local upload and Installed update fixtures.",
      "action": "Review a local file, cancel, reopen and confirm. Update a theme through Installed.",
      "expected": "Manual imports retain compatibility review and safe cancellation. Installed updates retain their identity checks. Plugin actions retain their original states.",
      "check": "Run existing application-themes and update flows, add cancellation coverage and compare the manual file report on both viewports. Run plugin row tests.",
      "surfaces": ["desktop/file-review", "phone/file-review", "desktop/update", "phone/update"]
    }
  ]
}
```

## Verification

The highest-risk mistake is removing a different package from stale catalog
data. Exercise the wrong-kind case under the server lock, then independently
read the original record and verify its files remain. Cover an older installed
version with a newer listing. Also exercise disabled themes and a failed cleanup
after disablement. A disabled record can remain removable without being selectable.

Use the existing `buildThemeRelease` fixture and local HTTP source. Arm causal
HTTP waits before input. Assert prepare fields, the commit ID and create-only flag, removal identity,
absence of the marketplace review surface and the actual theme inventory.
Use `watchWs` before navigation for event assertions. Run the journey in
`chromium` and `mobile-chrome`. Check the
[UI review](../../../.agents/skills/qa/references/ui-review.md) against UI-01
through UI-03 for each rendered state. Include keyboard focus, translated
long labels, safe areas, near-edge taps and no document overflow at 390px.
Save evidence for every declared surface and record any discrepancy.

Run from the repository root after implementation.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run Theme)
(cd apps/backend && go test -trimpath -race -count=1 -timeout=90s ./internal/agent/runtime/lifecycle -run '^TestSSHKeepalive')
(cd apps/backend && go test -trimpath -race -count=1 ./internal/office/service -run '^TestAgentErrorSessionVerdict_')
(cd apps/web && pnpm test components/settings/plugins/{theme-marketplace,marketplace-entry-row,use-plugin-actions}.test.tsx hooks/domains/plugins/{use-plugins,use-theme-import,use-theme-inventory,use-marketplace}.test.ts lib/api/domains/themes-api.test.ts lib/state/slices/plugins/plugins-slice.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check && pnpm run typecheck)
make -C apps/backend build-dev build-e2e-delivery-fixture build-e2e-send-now-fixture e2e-plugin-package
(cd apps/web && pnpm run build:e2e && CAPTURE_PR_ASSETS=1 pnpm e2e:raw theme-marketplace application-themes --project=chromium --project=mobile-chrome --reporter=list --retries=0)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/plugins/{themes_handlers,service_themes}.go` and sibling tests.
- `apps/web/lib/api/domains/themes-api.ts`, theme and marketplace hooks and tests.
- `apps/web/components/settings/plugins/` shared Browse presentation, settings
  wiring, actions and theme-specific tests.
- `apps/web/src/locales/*/plugins.json`, `docs/public/appearance.md`.
- `apps/web/e2e/tests/plugins/` desktop and phone theme journeys and
  `apps/web/e2e/tests/settings/theme-flow.ts` for file review regression.

## Dependencies

None. The current theme installer, inventory events, Appearance fallback
and plugin marketplace components are available.

## Risks

Catalog and installed versions can differ. The action must use the installed
version for removal and the selected catalog digest for installation. A
disconnected client can miss inventory events, so verify direct refresh too.

## Parallelism

Sequential.

## Inputs

Use the [plan](plan.md), linked package contracts, the existing
[theme decision](../../decisions/2026-10-22-data-only-theme-packages.md)
and the source and fixture paths above.

## Results

The first frontend and backend tests reproduced the missing actions. A
deferred read also exposed a stale registry refresh. Explicit refresh now
supersedes a pending read. After rebuilding stale browser test fixtures,
all six journeys passed without retries. The phone runs use emulation.
The second attempt covers review fixes, including an interrupted request,
a same-version reinstallation and concurrent first installs. The separate
CI timeout came from a teardown test opening an SSH session on a closing
client. The test now waits for client shutdown. Production SSH code is
unchanged. In the third attempt, the Office test reproduced a CI race
with a temporary delay in the fake dispatcher. It now completes the retry
before counting replacements. No Office runtime behavior changed.
Evidence is local to the verification workspace.

```json
[
  {
    "id": "guarded-removal",
    "attempt": 1,
    "revision": "5ae8ba25ee plus working changes identified by the input digest",
    "digest": "a1d20c725bd597ee0c9913ccd8762924b4c9b258cf521d03d6c92bb5ad48f0fb",
    "observed": "Member, missing version, wrong kind, stale version and missing ID returned 403, 400, 409, 409 and 404 respectively. The matching delete removed the record and files. A cleanup error left a disabled record that could be removed on retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/go"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/go": "a5f9a18a6eb8e77724a17658e3fcd3ba95697dd58d6fcf633aaa799590a11acf"
    },
    "verdict": "pass"
  },
  {
    "id": "browse",
    "attempt": 1,
    "revision": "5ae8ba25ee plus working changes identified by the input digest",
    "digest": "a1d20c725bd597ee0c9913ccd8762924b4c9b258cf521d03d6c92bb5ad48f0fb",
    "observed": "Search, no results, clear and keyboard focus passed. Both lists use the same Browse components. The member view retained attribution without mutation controls. A long title truncated inside the card.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui": "aec7e280931191701b9df69be19369346c3fc70221342c1d240f8d4902407cb6",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e": "0e2057f4a5eb26dc21f8b542482b42ece0c58c92aff89a7ad4817a7f4243c1f8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/available.png": "b49a2d1084e9ac21b2ee1fb1586dbdc08acb56f131cd6a29084b49ae3018fd4d",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/available.png": "274e20e0490cc0f1a4ddbe52fa8c1909ff2cf5f11066ecad006ce2a2ce2f11a9",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/read-only.png": "e8aff0765382d610006cc3ccbbd407b4396dec1fc3a6dd1a047fb547f1a1e850",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/read-only.png": "d759972d6e5dabd251e444c1c8c2bd6d76b2438542f73abefe63fd6ac8bd9e1f"
    },
    "verdict": "pass",
    "review": {
      "desktop/available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each listing offers Install directly.",
        "visual_verdict": "pass",
        "visual": "Two equally tall cards align the metadata."
      },
      "phone/available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each listing offers Install directly.",
        "visual_verdict": "pass",
        "visual": "Stacked cards keep the long title inside the viewport."
      },
      "desktop/read-only": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/read-only.png",
        "simplicity_verdict": "pass",
        "simplicity": "Members can search without inactive controls.",
        "visual_verdict": "pass",
        "visual": "Installed appears beside the title without a button."
      },
      "phone/read-only": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/read-only.png",
        "simplicity_verdict": "pass",
        "simplicity": "Members can search without inactive controls.",
        "visual_verdict": "pass",
        "visual": "Both listings fit with a plain installed status."
      }
    }
  },
  {
    "id": "direct-install",
    "attempt": 1,
    "revision": "5ae8ba25ee plus working changes identified by the input digest",
    "digest": "a1d20c725bd597ee0c9913ccd8762924b4c9b258cf521d03d6c92bb5ad48f0fb",
    "observed": "Repeated activation produced a single prepare and commit for the selected digest. Both variants appeared. The saved choice changed only when Night was selected and saved in Appearance.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui": "aec7e280931191701b9df69be19369346c3fc70221342c1d240f8d4902407cb6",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e": "0e2057f4a5eb26dc21f8b542482b42ece0c58c92aff89a7ad4817a7f4243c1f8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/installing.png": "25a3a4f910e9ae9f66fa67aa91f4a64f1cf7e37fe145bc0f187e9118626c257f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/installing.png": "ff07111cf8027b475c5f170040abad5ca1730cfe3ea4622adb9c1db25caf767e",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/installed.png": "ebfc8d7deb7e7087503ccfe7d88a2ea895032c6bed9237b33b93c830cd304ffb",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/installed.png": "7570d63c0d1b477535cf03fc5b7969ff33d3ee0302c6b6047c4bda22cee5d476",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/appearance.png": "047f90d270f4faf4c204b9af2aaf3e5e661add4f8fd86c2651e3e6d6b37b1509",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/appearance.png": "4268d78f3f50d09d41e05d87d53de3b230be010425136e383c3616b2dd7e0100"
    },
    "verdict": "pass",
    "review": {
      "desktop/installing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/installing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused control shows progress in place.",
        "visual_verdict": "pass",
        "visual": "Installing stays in the filtered card."
      },
      "phone/installing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/installing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused control shows progress in place.",
        "visual_verdict": "pass",
        "visual": "The source badge wraps clear of the pending action."
      },
      "desktop/installed": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove replaces Install in the same position.",
        "visual_verdict": "pass",
        "visual": "The search value and selected listing remain visible."
      },
      "phone/installed": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove replaces Install in the same position.",
        "visual_verdict": "pass",
        "visual": "The action stays beside the name without hiding the license."
      },
      "desktop/appearance": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/appearance.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved Night variant is selected on reload.",
        "visual_verdict": "pass",
        "visual": "The picker and dark background agree."
      },
      "phone/appearance": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/appearance.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved Night variant is selected on reload.",
        "visual_verdict": "pass",
        "visual": "The picker fits the settings column above the browse link."
      }
    }
  },
  {
    "id": "remove-and-recover",
    "attempt": 1,
    "revision": "5ae8ba25ee plus working changes identified by the input digest",
    "digest": "a1d20c725bd597ee0c9913ccd8762924b4c9b258cf521d03d6c92bb5ad48f0fb",
    "observed": "The listing advertised 2.0.0 but the delete targeted 1.0.0. Both variants disappeared. The saved reference survived reload and recovered its colors after installation.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui": "aec7e280931191701b9df69be19369346c3fc70221342c1d240f8d4902407cb6",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e": "0e2057f4a5eb26dc21f8b542482b42ece0c58c92aff89a7ad4817a7f4243c1f8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/update-available.png": "f9ef501886e38c183c87daf4fa250a05906ca03beb4f4d65e624f0cc8094efe2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/update-available.png": "7211bd3384d231e2d12bfcd4ddf6caf4607987380c682b589ae4e2a0436bff99",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/removing.png": "293d1bf1bc62fb50ae3035a3542d8185b72dd87730d4ac47c7d64b6d6930ca96",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/removing.png": "2cebbeefad8f7fec329a68e4783abfe296b4e247ed50faa221daad0fd7117f56",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/fallback.png": "3f2c1c6580523a13096dea0d0f956a3fa4a89b6de744fb3ba15299493a9d30f5",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/fallback.png": "4b67ce35a2cefe5138c2eafdb249ec44c2c3890328ed01354f70a5ddaada1190",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/restored.png": "d627c9eba14e7cc2d867e129a760c32710c04b59d0eef133ed0dd5e0761255b0",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/restored.png": "d1b5cee1661c6c41b2425aeb1ba9264a09b61360f8eefb9864c746ce7e77cfdd"
    },
    "verdict": "pass",
    "review": {
      "desktop/update-available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/update-available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove still targets the installed version.",
        "visual_verdict": "pass",
        "visual": "Both versions fit beside the title."
      },
      "phone/update-available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/update-available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove still targets the installed version.",
        "visual_verdict": "pass",
        "visual": "The newer version wraps without obscuring Remove."
      },
      "desktop/removing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/removing.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the active package shows removal progress.",
        "visual_verdict": "pass",
        "visual": "The focus outline stays on the pending button."
      },
      "phone/removing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/removing.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the active package shows removal progress.",
        "visual_verdict": "pass",
        "visual": "The pending label and update text have separate space."
      },
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "Appearance identifies the missing selection.",
        "visual_verdict": "pass",
        "visual": "The status and retry action appear below the picker."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "Appearance identifies the missing selection.",
        "visual_verdict": "pass",
        "visual": "The status wraps below the shortened picker text."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery restores the saved palette without another selection.",
        "visual_verdict": "pass",
        "visual": "The dark palette returns with Remove on the first card."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery restores the saved palette without another selection.",
        "visual_verdict": "pass",
        "visual": "Both cards are visible in the restored colors."
      }
    }
  },
  {
    "id": "retry",
    "attempt": 1,
    "revision": "5ae8ba25ee plus working changes identified by the input digest",
    "digest": "a1d20c725bd597ee0c9913ccd8762924b4c9b258cf521d03d6c92bb5ad48f0fb",
    "observed": "A digest mismatch kept the query and displayed an error. Dropping a successful commit response and failing the catalog read produced a read-only retry. One commit restored both variants. An older plugin read could not overwrite a new one.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui": "aec7e280931191701b9df69be19369346c3fc70221342c1d240f8d4902407cb6",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e": "0e2057f4a5eb26dc21f8b542482b42ece0c58c92aff89a7ad4817a7f4243c1f8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/error.png": "0d901201e02258b2d9ecb08914798ff749db1c87ac2b886f58afb58eea40ed7f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/error.png": "9ec5f199a07d6f95519c03ce1a4ad27f7ad28b2ea4e41252748d082540e4a5b2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/retry.png": "010e92b984853caca4c2cab21ae51de64ba8378aa0ff8800b2f409da20ee64fe",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/retry.png": "2d1d4433cd20b65971f8343d3786146060926507f65fb8dd350d0a0eae8d508c"
    },
    "verdict": "pass",
    "review": {
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed digest keeps Install available.",
        "visual_verdict": "pass",
        "visual": "The error is inside the affected card."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed digest keeps Install available.",
        "visual_verdict": "pass",
        "visual": "The error fits below the metadata."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Try again refreshes the failed read.",
        "visual_verdict": "pass",
        "visual": "The inline message preserves the toolbar."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Try again refreshes the failed read.",
        "visual_verdict": "pass",
        "visual": "The alert and retry action fit on one row."
      }
    }
  },
  {
    "id": "other-paths",
    "attempt": 1,
    "revision": "5ae8ba25ee plus working changes identified by the input digest",
    "digest": "a1d20c725bd597ee0c9913ccd8762924b4c9b258cf521d03d6c92bb5ad48f0fb",
    "observed": "Closing a file review left inventory unchanged. Reopening and confirming the file enabled selection. The separate Installed update verified release identity and installed 2.0.0. Plugin row tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/ui": "aec7e280931191701b9df69be19369346c3fc70221342c1d240f8d4902407cb6",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/e2e": "0e2057f4a5eb26dc21f8b542482b42ece0c58c92aff89a7ad4817a7f4243c1f8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/file-review.png": "c15f359109485bb95bcd457d6bf8c24e84a8f76fe44d040c599400c7f34bbb2c",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/file-review.png": "88058a3f1b1b055ee19111b318dce753d2445dc9860921c1c97dc15838d44ee8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/update.png": "8a95ee001e0165106eae91bf53e6e02e26626d4598e9e516495eb450e57b1699",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/update.png": "ccaefe5f482881f302808c691246d409cddfac14d11d762d26f68e442e055592"
    },
    "verdict": "pass",
    "review": {
      "desktop/file-review": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/file-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "File compatibility is visible before confirmation.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps preview and footer visible."
      },
      "phone/file-review": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/file-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "File compatibility is visible before confirmation.",
        "visual_verdict": "pass",
        "visual": "The sheet keeps the footer clear of the scrollable report."
      },
      "desktop/update": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/desktop/update.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed keeps its existing update action.",
        "visual_verdict": "pass",
        "visual": "The update button shows the target version."
      },
      "phone/update": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/phone/update.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed keeps its existing update action.",
        "visual_verdict": "pass",
        "visual": "Actions wrap under the package description."
      }
    }
  },
  {
    "id": "guarded-removal",
    "attempt": 2,
    "resolution": "Guard the installation ID in addition to the version and reject replacement at direct commit.",
    "revision": "0f70781122 plus working changes identified by the input digest",
    "digest": "b36b76cdd5257e6b88aa4b468095458badc1289a16f922f07e2fcd5411d3229a",
    "observed": "A repeated delete returned 409 and left the same-version replacement intact. Direct commits refused to replace installations created before or after preparation. Failed cleanup was recoverable. The CI teardown regression passed with a bounded wait.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/go2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/keepalive",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/repeated"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/go2": "59f71606dbd85497daf0e0f7bf5b40bdea81ff8dc9ef615969c18bcb1e6b34bc",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/keepalive": "647e739f10ec3bae379dc91a989d9a35dbff7573352f5dcf430430bd35c56bc3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/repeated": "d7875d275bd06fc12c6fb4893ad0581fed911a49e41a35f87eeb6c1287d77216"
    },
    "verdict": "pass"
  },
  {
    "id": "browse",
    "attempt": 2,
    "resolution": "Retest the list and member view with the new read-state gates.",
    "revision": "0f70781122 plus working changes identified by the input digest",
    "digest": "b36b76cdd5257e6b88aa4b468095458badc1289a16f922f07e2fcd5411d3229a",
    "observed": "Search, no results, clear and keyboard focus passed. Both lists use the same Browse components. The member view retained attribution without mutation controls. A long title truncated inside the card.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2": "c9273c2e85ea06ada9059be4645f82e586dfb7e0e38f7fb18f2d127e2a294b3c",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2": "19c944ee5081bf55ec66a8d4327ad85fdc1475885c717d3df1d0cafdb16d7d63",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/available.png": "b49a2d1084e9ac21b2ee1fb1586dbdc08acb56f131cd6a29084b49ae3018fd4d",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/available.png": "274e20e0490cc0f1a4ddbe52fa8c1909ff2cf5f11066ecad006ce2a2ce2f11a9",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/read-only.png": "d5081b729ae8da19a75bbdb1204b15f1739983b8b3f041ddb530843d73e1c221",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/read-only.png": "d759972d6e5dabd251e444c1c8c2bd6d76b2438542f73abefe63fd6ac8bd9e1f"
    },
    "verdict": "pass",
    "review": {
      "desktop/available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each listing offers Install directly.",
        "visual_verdict": "pass",
        "visual": "Two equally tall cards align the metadata."
      },
      "phone/available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each listing offers Install directly.",
        "visual_verdict": "pass",
        "visual": "Stacked cards keep the long title inside the viewport."
      },
      "desktop/read-only": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/read-only.png",
        "simplicity_verdict": "pass",
        "simplicity": "Members can search without inactive controls.",
        "visual_verdict": "pass",
        "visual": "Installed appears beside the title without a button."
      },
      "phone/read-only": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/read-only.png",
        "simplicity_verdict": "pass",
        "simplicity": "Members can search without inactive controls.",
        "visual_verdict": "pass",
        "visual": "Both listings fit with a plain installed status."
      }
    }
  },
  {
    "id": "direct-install",
    "attempt": 2,
    "resolution": "Require the create-only flag for cards while retaining the update and import contracts.",
    "revision": "0f70781122 plus working changes identified by the input digest",
    "digest": "b36b76cdd5257e6b88aa4b468095458badc1289a16f922f07e2fcd5411d3229a",
    "observed": "Repeated activation produced a single prepare and commit for the selected digest. Both variants appeared. The saved choice changed only when Night was selected and saved in Appearance.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2": "c9273c2e85ea06ada9059be4645f82e586dfb7e0e38f7fb18f2d127e2a294b3c",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2": "19c944ee5081bf55ec66a8d4327ad85fdc1475885c717d3df1d0cafdb16d7d63",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/installing.png": "25a3a4f910e9ae9f66fa67aa91f4a64f1cf7e37fe145bc0f187e9118626c257f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/installing.png": "ff07111cf8027b475c5f170040abad5ca1730cfe3ea4622adb9c1db25caf767e",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/installed.png": "ebfc8d7deb7e7087503ccfe7d88a2ea895032c6bed9237b33b93c830cd304ffb",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/installed.png": "7570d63c0d1b477535cf03fc5b7969ff33d3ee0302c6b6047c4bda22cee5d476",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/appearance.png": "047f90d270f4faf4c204b9af2aaf3e5e661add4f8fd86c2651e3e6d6b37b1509",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/appearance.png": "4268d78f3f50d09d41e05d87d53de3b230be010425136e383c3616b2dd7e0100"
    },
    "verdict": "pass",
    "review": {
      "desktop/installing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/installing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused control shows progress in place.",
        "visual_verdict": "pass",
        "visual": "Installing stays in the filtered card."
      },
      "phone/installing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/installing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused control shows progress in place.",
        "visual_verdict": "pass",
        "visual": "The source badge wraps clear of the pending action."
      },
      "desktop/installed": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove replaces Install in the same position.",
        "visual_verdict": "pass",
        "visual": "The search value and selected listing remain visible."
      },
      "phone/installed": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove replaces Install in the same position.",
        "visual_verdict": "pass",
        "visual": "The action stays beside the name without hiding the license."
      },
      "desktop/appearance": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/appearance.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved Night variant is selected on reload.",
        "visual_verdict": "pass",
        "visual": "The picker and dark background agree."
      },
      "phone/appearance": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/appearance.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved Night variant is selected on reload.",
        "visual_verdict": "pass",
        "visual": "The picker fits the settings column above the browse link."
      }
    }
  },
  {
    "id": "remove-and-recover",
    "attempt": 2,
    "resolution": "Verify the installation ID as well as the version in the DELETE request.",
    "revision": "0f70781122 plus working changes identified by the input digest",
    "digest": "b36b76cdd5257e6b88aa4b468095458badc1289a16f922f07e2fcd5411d3229a",
    "observed": "The listing advertised 2.0.0 but deletion used the saved installation ID and 1.0.0. Both variants disappeared. The saved reference survived reload and recovered its colors after installation.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2": "c9273c2e85ea06ada9059be4645f82e586dfb7e0e38f7fb18f2d127e2a294b3c",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2": "19c944ee5081bf55ec66a8d4327ad85fdc1475885c717d3df1d0cafdb16d7d63",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/update-available.png": "8d5a0254228c99d885c84936a607bebe55784bdcc25a000aeaae3707fcdc7f25",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/update-available.png": "7211bd3384d231e2d12bfcd4ddf6caf4607987380c682b589ae4e2a0436bff99",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/removing.png": "3b80e5086769230ae2fe90f859ca2a663235df5c5c8e7db5af2d31a074f36e55",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/removing.png": "2cebbeefad8f7fec329a68e4783abfe296b4e247ed50faa221daad0fd7117f56",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/fallback.png": "3f2c1c6580523a13096dea0d0f956a3fa4a89b6de744fb3ba15299493a9d30f5",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/fallback.png": "4b67ce35a2cefe5138c2eafdb249ec44c2c3890328ed01354f70a5ddaada1190",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/restored.png": "1fa6685f41a510c0ce94685a16e78337a9051d6c53ecfd135a25e2a3cfe053a4",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/restored.png": "1852e39e3972561a79d6f60454139b2e2090cb61285cb7c3ea6fc6352375d7e0"
    },
    "verdict": "pass",
    "review": {
      "desktop/update-available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/update-available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove still targets the installed version.",
        "visual_verdict": "pass",
        "visual": "Both versions fit beside the title."
      },
      "phone/update-available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/update-available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove still targets the installed version.",
        "visual_verdict": "pass",
        "visual": "The newer version wraps without obscuring Remove."
      },
      "desktop/removing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/removing.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the active package shows removal progress.",
        "visual_verdict": "pass",
        "visual": "The focus outline stays on the pending button."
      },
      "phone/removing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/removing.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the active package shows removal progress.",
        "visual_verdict": "pass",
        "visual": "The pending label and update text have separate space."
      },
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "Appearance identifies the missing selection.",
        "visual_verdict": "pass",
        "visual": "The status and retry action appear below the picker."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "Appearance identifies the missing selection.",
        "visual_verdict": "pass",
        "visual": "The status wraps below the shortened picker text."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery restores the saved palette without another selection.",
        "visual_verdict": "pass",
        "visual": "The dark palette returns with Remove on the first card."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery restores the saved palette without another selection.",
        "visual_verdict": "pass",
        "visual": "Both cards are visible in the restored colors."
      }
    }
  },
  {
    "id": "retry",
    "attempt": 2,
    "resolution": "Hold the catalog read, repeat Enter and verify focus stays on the same button through failure and recovery.",
    "revision": "0f70781122 plus working changes identified by the input digest",
    "digest": "b36b76cdd5257e6b88aa4b468095458badc1289a16f922f07e2fcd5411d3229a",
    "observed": "A digest mismatch kept the query and displayed an error. Enter during a pending read did not issue another write. The retry kept focus after the catalog failed and after it recovered. One commit restored both variants. An older plugin read could not overwrite a new one.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2": "c9273c2e85ea06ada9059be4645f82e586dfb7e0e38f7fb18f2d127e2a294b3c",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2": "19c944ee5081bf55ec66a8d4327ad85fdc1475885c717d3df1d0cafdb16d7d63",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/error.png": "12f8907c1b9b3619b617bcf9f9a038aa06b9c5569c8b30d495d3b194f4476e78",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/error.png": "9ec5f199a07d6f95519c03ce1a4ad27f7ad28b2ea4e41252748d082540e4a5b2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/retry.png": "2360f26c49ee9cd10ee472ec72b67663a8384459683570daef05e63f3189de3f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/retry.png": "1f90631ddbd6f1db64e6a4f19d85bf0dd6b3d214ff7fbee8436572f148515b04"
    },
    "verdict": "pass",
    "review": {
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed digest keeps Install available.",
        "visual_verdict": "pass",
        "visual": "The error is inside the affected card."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed digest keeps Install available.",
        "visual_verdict": "pass",
        "visual": "The error fits below the metadata."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Try again refreshes the failed read.",
        "visual_verdict": "pass",
        "visual": "The alert leaves both cards visible with the focus outline on the first action."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Try again refreshes the failed read.",
        "visual_verdict": "pass",
        "visual": "The alert sits above the cards. The first card retains a clear focus ring."
      }
    }
  },
  {
    "id": "other-paths",
    "attempt": 2,
    "resolution": "Verify the separate update and manual import paths after changing the commit request.",
    "revision": "0f70781122 plus working changes identified by the input digest",
    "digest": "b36b76cdd5257e6b88aa4b468095458badc1289a16f922f07e2fcd5411d3229a",
    "observed": "Closing a file review left inventory unchanged. Reopening and confirming the file enabled selection. The separate Installed update verified release identity and installed 2.0.0. Plugin row tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/ui2": "c9273c2e85ea06ada9059be4645f82e586dfb7e0e38f7fb18f2d127e2a294b3c",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/e2e2": "19c944ee5081bf55ec66a8d4327ad85fdc1475885c717d3df1d0cafdb16d7d63",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/file-review.png": "7fc61c04dd78f8ed4032108ced5e8fd1c9b3f5a4f97f492c4db759b4fb1c25bd",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/file-review.png": "88058a3f1b1b055ee19111b318dce753d2445dc9860921c1c97dc15838d44ee8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/update.png": "2ed4d33e7e664d57a059e68c1f7378484586a8fe96f0d59ee5eb0af6e3df666e",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/update.png": "ac95c0ebd08fc5b158f4d58261f48542dff789ab1e4ae7f036c0c3ea5be61c3f"
    },
    "verdict": "pass",
    "review": {
      "desktop/file-review": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/file-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "File compatibility is visible before confirmation.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps preview and footer visible."
      },
      "phone/file-review": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/file-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "File compatibility is visible before confirmation.",
        "visual_verdict": "pass",
        "visual": "The sheet keeps the footer clear of the scrollable report."
      },
      "desktop/update": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/desktop/update.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed keeps its existing update action.",
        "visual_verdict": "pass",
        "visual": "The update button shows the target version."
      },
      "phone/update": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof2/phone/update.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed keeps its existing update action.",
        "visual_verdict": "pass",
        "visual": "Actions wrap under the package description."
      }
    }
  },
  {
    "id": "guarded-removal",
    "attempt": 3,
    "resolution": "Run the retry to completion before asserting the dispatch count, then rerun the Go suites.",
    "revision": "1d73d1dc04 plus working changes identified by the input digest",
    "digest": "034dd9f17018b66991e7023e4c29e97d6e67d51964de08d81a67db80889ddc2f",
    "observed": "A repeated delete returned 409 and left the same-version replacement intact. Direct commits refused to replace installations created before or after preparation. Failed cleanup was recoverable. The keepalive suite passed. The Office test passed 500 times with the race detector and 20 times with a delayed dispatcher.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/go3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/keepalive3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/office-green.log",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/office-all.log",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/office-delaygreen.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/go3": "9e84878a85b0b083eac9ea0b9b63da8bd2f1a61d4afead958bfd5f0c16ee0bfb",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/keepalive3": "9f5b0c653153646357321a888c68bf2467a7b12b7c30929e9fe4e98734840995",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/office-green.log": "91418d73f93af1cfa3f05cb03f2628485d7287c13a2c719c4a4d4e08a2974e6d",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/office-all.log": "c431e09ca34af637af7a3927ddaf13f08a6faad702f2d6c59a660b10e4833ba1",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/office-delaygreen.log": "7f60f0bf10131a071cfdf719098325db8ef937829c2d6104fdfea5e2e40f30c2"
    },
    "verdict": "pass"
  },
  {
    "id": "browse",
    "attempt": 3,
    "resolution": "Recheck Browse parity and member access.",
    "revision": "1d73d1dc04 plus working changes identified by the input digest",
    "digest": "034dd9f17018b66991e7023e4c29e97d6e67d51964de08d81a67db80889ddc2f",
    "observed": "Search, no results, clear and keyboard focus passed. Both lists use the same Browse components. The member view retained attribution without mutation controls. A long title truncated inside the card.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3": "e8cd004599360a2f408eedd287d436216db284982244831e1bd0d541075f6c04",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3": "2679529e58f00283678efe8b33029e1163b663cc97379187407da0221fc75b5f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/available.png": "b49a2d1084e9ac21b2ee1fb1586dbdc08acb56f131cd6a29084b49ae3018fd4d",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/available.png": "274e20e0490cc0f1a4ddbe52fa8c1909ff2cf5f11066ecad006ce2a2ce2f11a9",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/read-only.png": "234038c8e99a6ebd5a00e572593ede4d011869e1b4f8f9fbe01842cd54c12d5f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/read-only.png": "d759972d6e5dabd251e444c1c8c2bd6d76b2438542f73abefe63fd6ac8bd9e1f"
    },
    "verdict": "pass",
    "review": {
      "desktop/available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each listing offers Install directly.",
        "visual_verdict": "pass",
        "visual": "Two equally tall cards align the metadata."
      },
      "phone/available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each listing offers Install directly.",
        "visual_verdict": "pass",
        "visual": "Stacked cards keep the long title inside the viewport."
      },
      "desktop/read-only": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/read-only.png",
        "simplicity_verdict": "pass",
        "simplicity": "Members can search without inactive controls.",
        "visual_verdict": "pass",
        "visual": "Installed appears beside the title without a button."
      },
      "phone/read-only": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/read-only.png",
        "simplicity_verdict": "pass",
        "simplicity": "Members can search without inactive controls.",
        "visual_verdict": "pass",
        "visual": "Both listings fit with a plain installed status."
      }
    }
  },
  {
    "id": "direct-install",
    "attempt": 3,
    "resolution": "Verify a direct install and subsequent selection.",
    "revision": "1d73d1dc04 plus working changes identified by the input digest",
    "digest": "034dd9f17018b66991e7023e4c29e97d6e67d51964de08d81a67db80889ddc2f",
    "observed": "Repeated activation produced a single prepare and commit for the selected digest. Both variants appeared. The saved choice changed only when Night was selected and saved in Appearance.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3": "e8cd004599360a2f408eedd287d436216db284982244831e1bd0d541075f6c04",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3": "2679529e58f00283678efe8b33029e1163b663cc97379187407da0221fc75b5f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/installing.png": "25a3a4f910e9ae9f66fa67aa91f4a64f1cf7e37fe145bc0f187e9118626c257f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/installing.png": "ff07111cf8027b475c5f170040abad5ca1730cfe3ea4622adb9c1db25caf767e",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/installed.png": "ebfc8d7deb7e7087503ccfe7d88a2ea895032c6bed9237b33b93c830cd304ffb",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/installed.png": "7570d63c0d1b477535cf03fc5b7969ff33d3ee0302c6b6047c4bda22cee5d476",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/appearance.png": "613eafcd1d0d377c273b8e2cf0d80e4170c512d202f97611bdb813ca0ad756f4",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/appearance.png": "4268d78f3f50d09d41e05d87d53de3b230be010425136e383c3616b2dd7e0100"
    },
    "verdict": "pass",
    "review": {
      "desktop/installing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/installing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused control shows progress in place.",
        "visual_verdict": "pass",
        "visual": "Installing stays in the filtered card."
      },
      "phone/installing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/installing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused control shows progress in place.",
        "visual_verdict": "pass",
        "visual": "The source badge wraps clear of the pending action."
      },
      "desktop/installed": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove replaces Install in the same position.",
        "visual_verdict": "pass",
        "visual": "The search value and selected listing remain visible."
      },
      "phone/installed": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/installed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove replaces Install in the same position.",
        "visual_verdict": "pass",
        "visual": "The action stays beside the name without hiding the license."
      },
      "desktop/appearance": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/appearance.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved Night variant is selected on reload.",
        "visual_verdict": "pass",
        "visual": "The picker and dark background agree."
      },
      "phone/appearance": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/appearance.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved Night variant is selected on reload.",
        "visual_verdict": "pass",
        "visual": "The picker fits the settings column above the browse link."
      }
    }
  },
  {
    "id": "remove-and-recover",
    "attempt": 3,
    "resolution": "Verify removal and recovery of a selected theme.",
    "revision": "1d73d1dc04 plus working changes identified by the input digest",
    "digest": "034dd9f17018b66991e7023e4c29e97d6e67d51964de08d81a67db80889ddc2f",
    "observed": "The listing advertised 2.0.0 but deletion used the saved installation ID and 1.0.0. Both variants disappeared. The saved reference survived reload and recovered its colors after installation.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3": "e8cd004599360a2f408eedd287d436216db284982244831e1bd0d541075f6c04",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3": "2679529e58f00283678efe8b33029e1163b663cc97379187407da0221fc75b5f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/update-available.png": "8d5a0254228c99d885c84936a607bebe55784bdcc25a000aeaae3707fcdc7f25",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/update-available.png": "7211bd3384d231e2d12bfcd4ddf6caf4607987380c682b589ae4e2a0436bff99",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/removing.png": "3b80e5086769230ae2fe90f859ca2a663235df5c5c8e7db5af2d31a074f36e55",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/removing.png": "2cebbeefad8f7fec329a68e4783abfe296b4e247ed50faa221daad0fd7117f56",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/fallback.png": "3f2c1c6580523a13096dea0d0f956a3fa4a89b6de744fb3ba15299493a9d30f5",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/fallback.png": "4b67ce35a2cefe5138c2eafdb249ec44c2c3890328ed01354f70a5ddaada1190",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/restored.png": "07271880a28ee25c878d5dd607658bc1de89b91c64493546a9ce712b5a803d93",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/restored.png": "1852e39e3972561a79d6f60454139b2e2090cb61285cb7c3ea6fc6352375d7e0"
    },
    "verdict": "pass",
    "review": {
      "desktop/update-available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/update-available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove still targets the installed version.",
        "visual_verdict": "pass",
        "visual": "Both versions fit beside the title."
      },
      "phone/update-available": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/update-available.png",
        "simplicity_verdict": "pass",
        "simplicity": "Remove still targets the installed version.",
        "visual_verdict": "pass",
        "visual": "The newer version wraps without obscuring Remove."
      },
      "desktop/removing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/removing.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the active package shows removal progress.",
        "visual_verdict": "pass",
        "visual": "The focus outline stays on the pending button."
      },
      "phone/removing": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/removing.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the active package shows removal progress.",
        "visual_verdict": "pass",
        "visual": "The pending label and update text have separate space."
      },
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "Appearance identifies the missing selection.",
        "visual_verdict": "pass",
        "visual": "The status and retry action appear below the picker."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "Appearance identifies the missing selection.",
        "visual_verdict": "pass",
        "visual": "The status wraps below the shortened picker text."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery restores the saved palette without another selection.",
        "visual_verdict": "pass",
        "visual": "The dark palette returns with Remove on the first card."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery restores the saved palette without another selection.",
        "visual_verdict": "pass",
        "visual": "Both cards are visible in the restored colors."
      }
    }
  },
  {
    "id": "retry",
    "attempt": 3,
    "resolution": "Recheck focus and request counts during recovery.",
    "revision": "1d73d1dc04 plus working changes identified by the input digest",
    "digest": "034dd9f17018b66991e7023e4c29e97d6e67d51964de08d81a67db80889ddc2f",
    "observed": "A digest mismatch kept the query and displayed an error. Enter during a pending read did not issue another write. The retry kept focus after the catalog failed and after it recovered. One commit restored both variants. An older plugin read could not overwrite a new one.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3": "e8cd004599360a2f408eedd287d436216db284982244831e1bd0d541075f6c04",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3": "2679529e58f00283678efe8b33029e1163b663cc97379187407da0221fc75b5f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/error.png": "f11b1789e0fcf0b9ca355de9eb16734defd55c7ef8a8302abd38349e1ed7b5d2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/error.png": "9ec5f199a07d6f95519c03ce1a4ad27f7ad28b2ea4e41252748d082540e4a5b2",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/retry.png": "2462980789ad128924cd37726af700501e05d66d1d409fb81490831b685159b4",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/retry.png": "1f90631ddbd6f1db64e6a4f19d85bf0dd6b3d214ff7fbee8436572f148515b04"
    },
    "verdict": "pass",
    "review": {
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed digest keeps Install available.",
        "visual_verdict": "pass",
        "visual": "The error is inside the affected card."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed digest keeps Install available.",
        "visual_verdict": "pass",
        "visual": "The error fits below the metadata."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Try again refreshes the failed read.",
        "visual_verdict": "pass",
        "visual": "The alert leaves both cards visible with the focus outline on the first action."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Try again refreshes the failed read.",
        "visual_verdict": "pass",
        "visual": "The alert sits above the cards. The first card retains a clear focus ring."
      }
    }
  },
  {
    "id": "other-paths",
    "attempt": 3,
    "resolution": "Verify both existing update and import paths.",
    "revision": "1d73d1dc04 plus working changes identified by the input digest",
    "digest": "034dd9f17018b66991e7023e4c29e97d6e67d51964de08d81a67db80889ddc2f",
    "observed": "Closing a file review left inventory unchanged. Reopening and confirming the file enabled selection. The separate Installed update verified release identity and installed 2.0.0. Plugin row tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/ui3": "e8cd004599360a2f408eedd287d436216db284982244831e1bd0d541075f6c04",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/e2e3": "2679529e58f00283678efe8b33029e1163b663cc97379187407da0221fc75b5f",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/file-review.png": "c15f359109485bb95bcd457d6bf8c24e84a8f76fe44d040c599400c7f34bbb2c",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/file-review.png": "88058a3f1b1b055ee19111b318dce753d2445dc9860921c1c97dc15838d44ee8",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/update.png": "05cb09c1d2401662800a82600dc1a088eaf30f00700086cdd867d39f5457accd",
      "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/update.png": "3f3990b838120d2811bad2c9ffe53d667bc555fa8fe993051bf5312e92dfe932"
    },
    "verdict": "pass",
    "review": {
      "desktop/file-review": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/file-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "File compatibility is visible before confirmation.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps preview and footer visible."
      },
      "phone/file-review": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/file-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "File compatibility is visible before confirmation.",
        "visual_verdict": "pass",
        "visual": "The sheet keeps the footer clear of the scrollable report."
      },
      "desktop/update": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/desktop/update.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed keeps its existing update action.",
        "visual_verdict": "pass",
        "visual": "The update button shows the target version."
      },
      "phone/update": {
        "capture": "~/.cache/kdev-control/runs/theme-actions-CjmO1TPH/proof3/phone/update.png",
        "simplicity_verdict": "pass",
        "simplicity": "Installed keeps its existing update action.",
        "visual_verdict": "pass",
        "visual": "Actions wrap under the package description."
      }
    }
  }
]
```
