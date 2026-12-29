---
id: "01-preview-width"
specification_version: 1
title: "Persist and apply preview width"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MARKDOWN-PREVIEW-WIDTH-001
system_design:
  - ../../specs/ui/system-design/markdown-preview-width.md
acceptance_criteria:
  - AC-UI-MARKDOWN-PREVIEW-WIDTH-001.1
  - AC-UI-MARKDOWN-PREVIEW-WIDTH-001.2
  - AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3
  - AC-UI-MARKDOWN-PREVIEW-WIDTH-001.4
---

# Task 01: Persist and apply preview width

## Summary

Replace the fixed caps with one account setting. Follow the [plan](plan.md) from storage through both consumers.

## In scope

Start with TestMarkdownPreviewWidth in the existing store test. Assert a fresh marshaled
payload contains compact, currently absent. Extend TestUpdateUserSettingsMapsMarkdownPreview
and TestMarkdownPreviewBootProjection. Add TestMarkdownPreviewWidthEvent to verify service event parity and omitted PATCH fields.
Register and regenerate discovery, implement the localized row and reactive class hook,
then extend the existing browser journeys and public developer tools guide.

## Out of scope

Keep the optional toolbar shortcut, raw source, opening policy, global Markdown styles
and diff extraction outside this change. Publication is deferred to the assigned PR step.

## Acceptance

- JSON, DTO, events, boot and both generated catalogs agree on the new field.
- Editors can save, reset and recover without changing the opening preference or clearing newer drafts.
- File and Review bodies respond to the same accepted value while mounted and after reload.

## ASCII UI preview

UI-01. Terminal & Editors, desktop draft and phone draft (.1, .4, settings journey).

```text
Desktop                                  Phone
Editors                                  Editors
Open Markdown files in Preview [Off]     Open Markdown files in Preview
Markdown preview width      [Wide v]     [Off]
  Compact / Wide / Full                  Markdown preview width
                                         [Wide             v]
          [Reset] [Save changes]         [Reset] [Save changes]
```

The row scrolls with Editors. Keep actions fixed while dirty. On failure retain Wide,
show the route error and keep Save available. Choices appear when expanded.
Order and phone stacking matter. Spacing and copy are illustrative.

UI-02. Files > Preview and Review > Preview markdown, same roomy panel (.2, .3, live journey).

```text
Before / Compact |[body 48rem      ]            |
Saved Wide       |[body 64rem             ]     |
Saved Full       |[body fills inner space      ]|
Phone, any mode  |[body fits]|
```

Only the body cap changes. Keep existing insets and scrolling. Narrow panels can look
identical across choices, so check the computed maximum too.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6431.json",
    "apps/web/components/settings/markdown-preview-width.test.tsx",
    "apps/web/e2e/helpers/seed-repository-checkout.ts",
    "apps/web/components/review/review-markdown-diff-preview.test.ts",
    "apps/web/lib/settings-discovery/delivery-coverage.test.ts",
    "apps/web/components/review/review-diff-list-grouping.test.tsx",
    "apps/web/components/task/markdown-preview-content.touch-dock.test.tsx",
    "apps/web/components/task/markdown-preview-content.external-link.test.tsx",
    "apps/web/components/task/markdown-preview-content.math.test.tsx",
    "apps/web/e2e/helpers/markdown-preview-width.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/ws/handlers/users.ts",
    "apps/web/e2e/helpers/mobile-task-views.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/components/settings/editors-settings-state.test.tsx",
    "docs/public/developer-tools.md",
    "apps/backend/cmd/settings-catalog/main.go",
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/backendapp/boot_state_user_settings_test.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/user/controller/controller_test.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/service/markdown_preview_test.go",
    "apps/backend/internal/user/store/markdown_preview_test.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/web/app/globals.css",
    "apps/web/components/review/review-markdown-diff-preview-content.tsx",
    "apps/web/components/settings/editors-settings-admin-gating.test.tsx",
    "apps/web/components/settings/editors-settings-state.tsx",
    "apps/web/components/settings/editors-settings.tsx",
    "apps/web/components/settings/settings-dirty.test.ts",
    "apps/web/components/settings/settings-dirty.ts",
    "apps/web/components/task/markdown-preview-content.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/markdown-default-preview.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/review/mobile-review-markdown-preview.spec.ts",
    "apps/web/e2e/tests/review/review-markdown-preview.spec.ts",
    "apps/web/e2e/tests/settings/markdown-default-preview.spec.ts",
    "apps/web/e2e/tests/settings/mobile-markdown-default-preview.spec.ts",
    "apps/web/hooks/use-ensure-user-settings.test.ts",
    "apps/web/hooks/use-markdown-preview-width-class.ts",
    "apps/web/lib/settings-discovery/catalog/preferences.ts",
    "apps/web/lib/settings-discovery/contract.generated.json",
    "apps/web/lib/settings-discovery/coverage-inventory.test.ts",
    "apps/web/lib/settings-discovery/profile-contract.generated.json",
    "apps/web/lib/ssr/user-settings.test.ts",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/types/http-user-settings.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "contract",
      "ac": [
        "AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3"
      ],
      "owner": "01-preview-width",
      "setup": "Fresh and legacy settings, null, empty, unknown and each valid string",
      "action": "Round trip stored JSON, PATCH width then unrelated, omitted and null fields. Map responses, events and boot.",
      "expected": "Compact fallback, valid values survive unrelated writes and fresh boot. Partial updates preserve width.",
      "check": "Run Go, catalog and Vitest checks below. Retain output including effective values on failure.",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "settings",
      "ac": [
        "AC-UI-MARKDOWN-PREVIEW-WIDTH-001.1",
        "AC-UI-MARKDOWN-PREVIEW-WIDTH-001.4"
      ],
      "owner": "01-preview-width",
      "setup": "Compact saved, automatic opening off, Terminal & Editors open with another tab showing a file preview",
      "action": "Find the row through discovery. Select Wide by keyboard or touch, Reset, reselect, reject PATCH once, then retry.",
      "expected": "Reset restores Compact. Failure retains Wide draft and error with Compact still rendered. Retry accepts Wide.",
      "check": "Verify clean and dirty store updates, omission of unchanged width and a delayed save with a newer draft in hook tests, including a newer choice equal to the prior baseline. Run settings specs. Capture dirty, error and retry states. Inspect accessible label, focus, phone target >=44px, wrapping, fixed actions and no page overflow.",
      "surfaces": [
        "desktop/draft",
        "desktop/failure",
        "desktop/retry",
        "phone/draft",
        "phone/failure",
        "phone/retry"
      ],
      "cadence": "focused"
    },
    {
      "id": "live",
      "ac": [
        "AC-UI-MARKDOWN-PREVIEW-WIDTH-001.2",
        "AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3"
      ],
      "owner": "01-preview-width",
      "setup": "Same account in connected pages with a long file and multi-hunk Review preview. Provide over 64rem inner width on desktop and a narrow phone.",
      "action": "Save Wide, Full and Compact in Settings. Inspect both open pages on each event, GET settings, reload and reopen. Restore fixture values in finally.",
      "expected": "Both bodies reflow without reopening. Saved width survives reload. Fragments, edits and selected modes persist during reflow.",
      "check": "Run both browser groups. Record GET and computed max-width (48rem, 64rem resolved to px, none). Measure body against min(cap, parent content box), including a narrower desktop resize in Full. Capture each state and inspect clipping and comment alignment.",
      "surfaces": [
        "desktop/file-compact",
        "desktop/file-wide",
        "desktop/file-full",
        "desktop/file-reloaded",
        "desktop/review-compact",
        "desktop/review-wide",
        "desktop/review-full",
        "desktop/review-reloaded",
        "phone/file-compact",
        "phone/file-wide",
        "phone/file-full",
        "phone/file-reloaded",
        "phone/review-compact",
        "phone/review-wide",
        "phone/review-full",
        "phone/review-reloaded"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run the store case first for the failing baseline. After implementation regenerate snapshots
and locales before checking them. Use the shared [UI review](../../../.agents/skills/qa/references/ui-review.md)
for UI-01 and UI-02. Retain logs, measurements and captures privately with scenario results.

```bash
(cd apps/backend && go test -trimpath ./internal/user/store -run '^TestMarkdownPreviewWidth$')
(cd apps/backend && go run ./cmd/settings-catalog && go run ./cmd/settings-catalog -check)
(cd apps/backend && go test -trimpath ./internal/user/store ./internal/user/controller ./internal/user/service ./internal/backendapp -run MarkdownPreview)
(cd apps/web && pnpm i18n:zh-hant && pnpm i18n:pseudo && pnpm i18n:check)
(cd apps/web && pnpm exec vitest run lib/ssr/user-settings.test.ts components/settings/settings-dirty.test.ts components/settings/editors-settings-admin-gating.test.tsx lib/settings-discovery/coverage-inventory.test.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/settings/markdown-default-preview.spec.ts tests/review/review-markdown-preview.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/settings/mobile-markdown-default-preview.spec.ts tests/review/mobile-review-markdown-preview.spec.ts)
```

For the review follow-up, run the focused Go group above and these checks.
The managed runner supplies one worker and verifies build inputs before reuse.

```bash
(cd apps/web && pnpm exec vitest run components/settings/{markdown-preview-width.test.tsx,editors-settings-state.test.tsx,editors-settings-admin-gating.test.tsx,settings-dirty.test.ts} && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/review/review-markdown-preview.spec.ts -- --repeat-each=2)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/settings/markdown-default-preview.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-markdown-default-preview.spec.ts tests/review/mobile-review-markdown-preview.spec.ts)
```

## Files likely touched

Use the exact Scenarios input paths above. Add the user-facing explanation to
docs/public/developer-tools.md. Include any additional test helpers in inputs before verification.

## Dependencies

None. Use existing settings broadcasts and the managed browser fixtures.

## Risks

A successful save can mask a stale mounted Review body or missing boot field.
Check both before reload and after independent readback. A narrow viewport alone hides this failure.

## Parallelism

Sequential.

## Inputs

[Requirements](../../specs/ui/requirements/markdown-preview-width.md) and
[design](../../specs/ui/system-design/markdown-preview-width.md). Follow markdown_preview_by_default
for transport and lsp_status_location for the select.

## Results

The store command above first returned nil for all seven inputs. The same test now passes.
Early preview tests lacked a provider, so standalone previews use the Compact fallback.
The service test now starts each case at Wide so every write changes the value and emits an event.
The managed runner rejected an edit during the first build. After rebuilding, the desktop reload
check waited for chat behind a restored editor. It now waits for the file controls.
The initial logs and failure capture remain in the private run directory.

The verification commands above used the managed host runner with checked build reuse.
Desktop Settings used 1280x720, desktop previews used 2400x1000 and the phone used Pixel 5 emulation.
The desktop Review fixture covers two hunks and the phone fixture covers a newly added file.

The follow-up reproduced the stale clean selector in a real settings store. The deferred save
case already passed before the change. The new selector reads its baseline directly from the
store. The two Playwright repetitions used separate checkout paths. A disposable same-checkout probe ran the seed and reset twice and confirmed a clean baseline after each cycle. The desktop Review fixture restores the seed checkout before setup and in cleanup.
Both desktop consumers now measure Full after narrowing, restore the original viewport
before returning, and attach dimensions through Playwright. The first desktop Settings setup collided with a busy backend port. The rerun and phone suite used E2E_PORT_OFFSET=27. The original log is retained in review/desktop/port-conflict.log. Attempt 2 records the focused reruns.

PR #6431 review reproduced a newer Compact choice disappearing while a Wide save was pending.
The new hook regression failed before the fix with Wide selected after acknowledgement, then passed
after the selector retained drafts until the request settled. The four targeted settings test files passed 20 tests; web typecheck and changed-file Oxlint passed.
Desktop and phone Settings E2E each passed two cases. Documentation validation, spec lint and the PR release highlight validation passed.
After Prettier formatting, the 20-test settings suite, typecheck and changed-file Oxlint passed again. The full implementation handoff passed with formatting checks. The fix extends the existing save-draft contract to preserve a newer choice equal to the prior baseline.

```json
[
  {
    "id": "contract",
    "attempt": 1,
    "revision": "ff0fa7db67 + working tree",
    "digest": "4ecdd7d24abc58eb27810f0526ba04c026140817647742026cb0e88714fd2f65",
    "observed": "Focused Go tests and catalog check passed. Omitted and null patches kept Wide, unknown strings became Compact, and boot and events carried the saved choice. Vitest passed 127 tests in 12 files. Typecheck, changed-file lint, locale and public docs checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/go46406",
      "~/.cache/kdev-control/runs/width6406/vit46406",
      "~/.cache/kdev-control/runs/width6406/vit36406",
      "~/.cache/kdev-control/runs/width6406/docs6406",
      "~/.cache/kdev-control/runs/width6406/red6406"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/go46406": "c836d2e9abcdc0c65bdcab27df75d21f122b6923d0022f2391481cd85e7ad4c1",
      "~/.cache/kdev-control/runs/width6406/vit46406": "299b2567c2387463aecab256ee3033d794ced6392d7d377793fcbcdbb30280e3",
      "~/.cache/kdev-control/runs/width6406/vit36406": "325bc4b82aff9e5e49f17371ade4eadf04c5ed0a0217030ccab63196736b2e86",
      "~/.cache/kdev-control/runs/width6406/docs6406": "8ffae74694efc6511d258968d6e28752d101a981f1cf6c36d90c3f450fb757d5",
      "~/.cache/kdev-control/runs/width6406/red6406": "1df001346ff07eb06b9d35e4c7c591dd197ab49221458aa4c41d1cdeb8a784fd"
    }
  },
  {
    "id": "settings",
    "attempt": 1,
    "revision": "ff0fa7db67 + working tree",
    "digest": "4ecdd7d24abc58eb27810f0526ba04c026140817647742026cb0e88714fd2f65",
    "observed": "Search focused the selector with automatic Preview off. Reset discarded Wide. A rejected request kept the old body width and draft, then Retry saved Wide.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/desktop/run.log",
      "~/.cache/kdev-control/runs/width6406/phone/run.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "review": {
      "desktop/draft": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search leads directly to the selector and Reset is available.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry uses the retained Wide draft.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls. Error and retry action remain readable in the footer."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wide remains selected and the save actions clear.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls."
      },
      "phone/draft": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search leads directly to the selector and Reset is available.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry uses the retained Wide draft.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector. Error and retry action remain readable in the footer."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wide remains selected and the save actions clear.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/desktop/run.log": "7db73c6922895bf8325b11a37915a1fc104ade4ed066f925d44ff2bf2c6a944e",
      "~/.cache/kdev-control/runs/width6406/phone/run.log": "34923295e259ef89a8e5e44340b1ef063856b427f2a11330057181cc4aa244c6",
      "~/.cache/kdev-control/runs/width6406/desktop/draft.png": "76feb44680ac3582e0ae332b7b638c7f7b36a27bb0bb1b9b55be32de39f79e19",
      "~/.cache/kdev-control/runs/width6406/desktop/failure.png": "5265293d8f61473d679555af36ff97577a3ae30da7fa12326e7c2132266ac3ba",
      "~/.cache/kdev-control/runs/width6406/desktop/retry.png": "9d1815435fb39704b0776aefc2c499753b5fd1941e9e1b26fdf046917b967a78",
      "~/.cache/kdev-control/runs/width6406/phone/draft.png": "f3f98f4303f7d92ef25a563919b0c896768aa205c7e4baca7bc11db241aa51a4",
      "~/.cache/kdev-control/runs/width6406/phone/failure.png": "db65cea0ec691dca3c8e36ebf28c668c3a0343a6234be7f22d4cb45a59e60431",
      "~/.cache/kdev-control/runs/width6406/phone/retry.png": "1520c4ce7943462c6b22f4ce05c4b6437d9914a0f5a87d28360ff5c4406bd0e5"
    }
  },
  {
    "id": "live",
    "attempt": 1,
    "revision": "ff0fa7db67 + working tree",
    "digest": "4ecdd7d24abc58eb27810f0526ba04c026140817647742026cb0e88714fd2f65",
    "observed": "Each Save updated the open body and independent GET. Desktop file and Review capped at 768 and 1024 CSS pixels, then filled the inner area in Full. Full survived reload. The mobile layouts fit their panels in every mode.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/desktop/run.log",
      "~/.cache/kdev-control/runs/width6406/phone/run.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "review": {
      "desktop/file-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/file-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/file-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/file-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/file-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/review-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/review-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/review-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/review-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/desktop/review-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "phone/file-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/file-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/file-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/file-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/file-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/review-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/review-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/review-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/review-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/phone/review-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/desktop/run.log": "7db73c6922895bf8325b11a37915a1fc104ade4ed066f925d44ff2bf2c6a944e",
      "~/.cache/kdev-control/runs/width6406/phone/run.log": "34923295e259ef89a8e5e44340b1ef063856b427f2a11330057181cc4aa244c6",
      "~/.cache/kdev-control/runs/width6406/desktop/file-compact.png": "1498ca3c568f5db9075ed451dabe0e1391af6d8e265ad579dcef47a556d815b9",
      "~/.cache/kdev-control/runs/width6406/desktop/file-wide.png": "79289661a037c5201ffb89bc751f4267afdf43a752ed2ab144d93519b61af6b1",
      "~/.cache/kdev-control/runs/width6406/desktop/file-full.png": "0e44a43a3a6a02995d3a2c0f72ae166da0b9d1a951ae24a428facdef5d05f03a",
      "~/.cache/kdev-control/runs/width6406/desktop/file-reloaded.png": "c5477876f0dcc94e9b78badb3183f44f0dd841c3b6deb808ee3ea44723d58c02",
      "~/.cache/kdev-control/runs/width6406/desktop/review-compact.png": "05d9fe07441846bca88f7d86698d8bbf7894fe213010f0e19e1ccbc8e91ba8d9",
      "~/.cache/kdev-control/runs/width6406/desktop/review-wide.png": "373cd63caad35f0bff5ca8768fe3e3f732942c3c765acb12fd5c042f32342d21",
      "~/.cache/kdev-control/runs/width6406/desktop/review-full.png": "c4f7217cdc779fd8f716e252f4f8886be32800643b088c0c91ef75f0a2aff22e",
      "~/.cache/kdev-control/runs/width6406/desktop/review-reloaded.png": "521e4d8d83fcd00351b61912eeb10688cefa27b9773e462abfccbcadda166558",
      "~/.cache/kdev-control/runs/width6406/phone/file-compact.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/phone/file-wide.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/phone/file-full.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/phone/file-reloaded.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/phone/review-compact.png": "adbdc100c7f540e4bd466ee7cac96d3c9fc1af1d715ee3e77b560d93303c9a61",
      "~/.cache/kdev-control/runs/width6406/phone/review-wide.png": "adbdc100c7f540e4bd466ee7cac96d3c9fc1af1d715ee3e77b560d93303c9a61",
      "~/.cache/kdev-control/runs/width6406/phone/review-full.png": "adbdc100c7f540e4bd466ee7cac96d3c9fc1af1d715ee3e77b560d93303c9a61",
      "~/.cache/kdev-control/runs/width6406/phone/review-reloaded.png": "af6e1f1d9db3323e210a0722c08906fc12a746c74f1136055b60f22a2be02115"
    }
  },
  {
    "id": "contract",
    "attempt": 2,
    "revision": "ff0fa7db67 + working tree",
    "digest": "bf121bd4a0d7aa240e8e88f41c013d36b0bb21701c439d283d0075bdaabfed15",
    "observed": "The four focused MarkdownPreview Go packages passed with the named width constants. The hook test reproduced Compact instead of Wide before the fix. All 19 targeted tests and typechecking now pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/review/revgo6406",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406",
      "~/.cache/kdev-control/runs/width6406/review/red6406review"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/review/revgo6406": "476fef74dde0dcdd22eb551b8be816bb22a50bc61f34479977278d8e033cbf7c",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406": "b7b507659840188df409aa603a685c7ca993833cfb9326295e8f2c15496bfb99",
      "~/.cache/kdev-control/runs/width6406/review/red6406review": "fc101e39a47ab127f0574b191ad318d116e6e974448ce8811c705523a0cce3ae",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt": "72884ccf921ffab87a350ca0d6bdb28969c05eee7c9564e7942814eafc1cf644"
    },
    "resolution": "Refreshed the affected checks after the settings synchronization and fixture corrections."
  },
  {
    "id": "settings",
    "attempt": 2,
    "revision": "ff0fa7db67 + working tree",
    "digest": "bf121bd4a0d7aa240e8e88f41c013d36b0bb21701c439d283d0075bdaabfed15",
    "observed": "A clean selector followed Wide, a Full draft survived a remote change to Compact, and an unchanged width was absent from PATCH. A delayed Wide save left a newer Full choice dirty. Reset, failure and retry passed in both browsers.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "review": {
      "desktop/draft": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search leads directly to the selector and Reset is available.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry uses the retained Wide draft.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls. Error and retry action remain readable in the footer."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wide remains selected and the save actions clear.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls."
      },
      "phone/draft": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search leads directly to the selector and Reset is available.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry uses the retained Wide draft.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector. Error and retry action remain readable in the footer."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wide remains selected and the save actions clear.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log": "9f27f5eddc07e9ef640fd279a00317f0cfd95371b799b630ee8e16aca8ce919e",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log": "3067f29141d14f843a9f18aa1a819c343b513068f7e604fb48e1244544a80808",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406": "b7b507659840188df409aa603a685c7ca993833cfb9326295e8f2c15496bfb99",
      "~/.cache/kdev-control/runs/width6406/review/desktop/draft.png": "1e4f4fb30b40d77dd621c57fd38b3f7a9c4b8e9a118c5f7a1365eb05213d42c0",
      "~/.cache/kdev-control/runs/width6406/review/desktop/failure.png": "5f11ae88c642fc3a269399eea30c954b38a327f24b5ef29329c8bd23e1c96d0e",
      "~/.cache/kdev-control/runs/width6406/review/desktop/retry.png": "e4db9a5efc6354ca3042dd3a4fb4442c88854f5d41cd8d2f87df0e7513f9eaa2",
      "~/.cache/kdev-control/runs/width6406/review/phone/draft.png": "f3f98f4303f7d92ef25a563919b0c896768aa205c7e4baca7bc11db241aa51a4",
      "~/.cache/kdev-control/runs/width6406/review/phone/failure.png": "7c305c2bb6f35fabd0a35735a0599783fcb53d02809997de3003119af2bac4b2",
      "~/.cache/kdev-control/runs/width6406/review/phone/retry.png": "1520c4ce7943462c6b22f4ce05c4b6437d9914a0f5a87d28360ff5c4406bd0e5",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt": "72884ccf921ffab87a350ca0d6bdb28969c05eee7c9564e7942814eafc1cf644",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/desktop-settings.log": "15b659ce4fe8bd83b222749224776fd5a7ec9e4d02ad76e8ec2cc41ea8939ab8",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/mobile-settings.log": "0379eedd8e0c208499a1672bf6e819322c45f7addd5bc94c9534e054558b4c96"
    },
    "resolution": "Refreshed the affected checks after the settings synchronization and fixture corrections."
  },
  {
    "id": "live",
    "attempt": 2,
    "revision": "ff0fa7db67 + working tree",
    "digest": "bf121bd4a0d7aa240e8e88f41c013d36b0bb21701c439d283d0075bdaabfed15",
    "observed": "Both desktop Review repetitions passed with the managed one-worker configuration. File and Review widths followed the content box after narrowing the desktop from 2400 to 1280 in Full and returned to their original size on expansion. Mobile checks passed for all three caps and reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406",
      "~/.cache/kdev-control/runs/width6406/review/desktop/repeat.log",
      "~/.cache/kdev-control/runs/width6406/review/desktop/reuse.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "review": {
      "desktop/file-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/review-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "phone/file-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/review-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log": "9f27f5eddc07e9ef640fd279a00317f0cfd95371b799b630ee8e16aca8ce919e",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log": "3067f29141d14f843a9f18aa1a819c343b513068f7e604fb48e1244544a80808",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406": "b7b507659840188df409aa603a685c7ca993833cfb9326295e8f2c15496bfb99",
      "~/.cache/kdev-control/runs/width6406/review/desktop/repeat.log": "434c31b6e792c8c7f0ba6b7deec641bcea42d4358b574c83e89588353659713c",
      "~/.cache/kdev-control/runs/width6406/review/desktop/reuse.log": "c65229c1b146c73382464ae032e39d7718bf583c394c19454b4c5708fbff79a4",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-compact.png": "a243ba4396a7af74cea79e3899e5eb82c4083c0c4a753decff6bc718da1fc29c",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-wide.png": "e52f876e2a1a449d9a8eff2f0cd0e4fc062c30fa4c18c87473c1832fb219d954",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-full.png": "df94f49a8d142221c596f5f315582e434552914539c39a28b6d787541d5b44b6",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-reloaded.png": "321828b085e1b884e9321a81907dcf71872badda3424094c0b5908920bc63feb",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-compact.png": "903e02849cfe624221c74ed0aea8acb989bef567f077450904a63791f2ae793a",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-wide.png": "373cd63caad35f0bff5ca8768fe3e3f732942c3c765acb12fd5c042f32342d21",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-full.png": "c4f7217cdc779fd8f716e252f4f8886be32800643b088c0c91ef75f0a2aff22e",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-reloaded.png": "521e4d8d83fcd00351b61912eeb10688cefa27b9773e462abfccbcadda166558",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-compact.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-wide.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-full.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-reloaded.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-compact.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-wide.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-full.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-reloaded.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt": "72884ccf921ffab87a350ca0d6bdb28969c05eee7c9564e7942814eafc1cf644"
    },
    "resolution": "Refreshed the affected checks after the settings synchronization and fixture corrections."
  },
  {
    "id": "contract",
    "attempt": 3,
    "revision": "be8fb314 + save-race fixup working tree",
    "digest": "a75f69121637b336f47dc34d49e99558d2bc39e7bda16b0baf692c26b7c78958",
    "observed": "The current settings regression suite passed 20 tests, including the deferred Wide save followed by Compact selection. Existing Go storage, API and boot coverage remains applicable because the fix changed only frontend draft reconciliation. The PR release highlight validated against the fetched base and current branch head.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/review/revgo6406",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406",
      "~/.cache/kdev-control/runs/width6406/review/red6406review",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/review/revgo6406": "476fef74dde0dcdd22eb551b8be816bb22a50bc61f34479977278d8e033cbf7c",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406": "b7b507659840188df409aa603a685c7ca993833cfb9326295e8f2c15496bfb99",
      "~/.cache/kdev-control/runs/width6406/review/red6406review": "fc101e39a47ab127f0574b191ad318d116e6e974448ce8811c705523a0cce3ae",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt": "f71b9ee9416402c4b47ae6c3d54edd072af6ed09432d16470891e92888d1f606"
    },
    "resolution": "Declared and validated the unchanged PR release highlight in the work-order inputs; refreshed evidence remains valid for the same implementation files."
  },
  {
    "id": "settings",
    "attempt": 3,
    "revision": "be8fb314 + save-race fixup working tree",
    "digest": "a75f69121637b336f47dc34d49e99558d2bc39e7bda16b0baf692c26b7c78958",
    "observed": "The deferred save kept the newer Compact choice selected and dirty against the saved Wide baseline. The unchanged width stayed out of PATCH. Desktop and phone Settings E2E each passed both cases; existing visual captures remain applicable because rendered layout did not change.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/desktop-settings.log",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/mobile-settings.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "review": {
      "desktop/draft": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search leads directly to the selector and Reset is available.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry uses the retained Wide draft.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls. Error and retry action remain readable in the footer."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wide remains selected and the save actions clear.",
        "visual_verdict": "pass",
        "visual": "Width sits directly below the opening switch with right-aligned controls."
      },
      "phone/draft": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/draft.png",
        "simplicity_verdict": "pass",
        "simplicity": "Search leads directly to the selector and Reset is available.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry uses the retained Wide draft.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector. Error and retry action remain readable in the footer."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Wide remains selected and the save actions clear.",
        "visual_verdict": "pass",
        "visual": "Label and help stack above the touch selector."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log": "9f27f5eddc07e9ef640fd279a00317f0cfd95371b799b630ee8e16aca8ce919e",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log": "3067f29141d14f843a9f18aa1a819c343b513068f7e604fb48e1244544a80808",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406": "b7b507659840188df409aa603a685c7ca993833cfb9326295e8f2c15496bfb99",
      "~/.cache/kdev-control/runs/width6406/review/desktop/draft.png": "1e4f4fb30b40d77dd621c57fd38b3f7a9c4b8e9a118c5f7a1365eb05213d42c0",
      "~/.cache/kdev-control/runs/width6406/review/desktop/failure.png": "5f11ae88c642fc3a269399eea30c954b38a327f24b5ef29329c8bd23e1c96d0e",
      "~/.cache/kdev-control/runs/width6406/review/desktop/retry.png": "e4db9a5efc6354ca3042dd3a4fb4442c88854f5d41cd8d2f87df0e7513f9eaa2",
      "~/.cache/kdev-control/runs/width6406/review/phone/draft.png": "f3f98f4303f7d92ef25a563919b0c896768aa205c7e4baca7bc11db241aa51a4",
      "~/.cache/kdev-control/runs/width6406/review/phone/failure.png": "7c305c2bb6f35fabd0a35735a0599783fcb53d02809997de3003119af2bac4b2",
      "~/.cache/kdev-control/runs/width6406/review/phone/retry.png": "1520c4ce7943462c6b22f4ce05c4b6437d9914a0f5a87d28360ff5c4406bd0e5",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt": "f71b9ee9416402c4b47ae6c3d54edd072af6ed09432d16470891e92888d1f606",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/desktop-settings.log": "15b659ce4fe8bd83b222749224776fd5a7ec9e4d02ad76e8ec2cc41ea8939ab8",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/mobile-settings.log": "0379eedd8e0c208499a1672bf6e819322c45f7addd5bc94c9534e054558b4c96"
    },
    "resolution": "Declared and validated the unchanged PR release highlight in the work-order inputs; refreshed evidence remains valid for the same implementation files."
  },
  {
    "id": "live",
    "attempt": 3,
    "revision": "be8fb314 + save-race fixup working tree",
    "digest": "a75f69121637b336f47dc34d49e99558d2bc39e7bda16b0baf692c26b7c78958",
    "observed": "The fixup changed only Settings draft reconciliation; the File and Review preview width classes and rendering code did not change. Existing desktop and phone live preview checks and measurements remain applicable. Desktop and phone Settings E2E each passed both cases.",
    "evidence": [
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406",
      "~/.cache/kdev-control/runs/width6406/review/desktop/repeat.log",
      "~/.cache/kdev-control/runs/width6406/review/desktop/reuse.log",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt"
    ],
    "verdict": "pass",
    "proof_environment": "Local Go and Chromium with Pixel 5 emulation",
    "simulated_provider": "E2E mock agent",
    "review": {
      "desktop/file-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/file-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/file-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "desktop/review-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "desktop/review-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/desktop/review-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets. The two sections remain separated."
      },
      "phone/file-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/file-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/file-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "Long text wraps inside the panel with clear side padding."
      },
      "phone/review-compact": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-wide": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-wide.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-full": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-full.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open preview reflows on Save without a second width control.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      },
      "phone/review-reloaded": {
        "capture": "~/.cache/kdev-control/runs/width6406/review/phone/review-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same selection applies when the preview reopens.",
        "visual_verdict": "pass",
        "visual": "The rendered heading stays below the Review toolbar with visible insets."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/width6406/review/desktop/settings.log": "9f27f5eddc07e9ef640fd279a00317f0cfd95371b799b630ee8e16aca8ce919e",
      "~/.cache/kdev-control/runs/width6406/review/phone/run.log": "3067f29141d14f843a9f18aa1a819c343b513068f7e604fb48e1244544a80808",
      "~/.cache/kdev-control/runs/width6406/review/revweb6406": "b7b507659840188df409aa603a685c7ca993833cfb9326295e8f2c15496bfb99",
      "~/.cache/kdev-control/runs/width6406/review/desktop/repeat.log": "434c31b6e792c8c7f0ba6b7deec641bcea42d4358b574c83e89588353659713c",
      "~/.cache/kdev-control/runs/width6406/review/desktop/reuse.log": "c65229c1b146c73382464ae032e39d7718bf583c394c19454b4c5708fbff79a4",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-compact.png": "a243ba4396a7af74cea79e3899e5eb82c4083c0c4a753decff6bc718da1fc29c",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-wide.png": "e52f876e2a1a449d9a8eff2f0cd0e4fc062c30fa4c18c87473c1832fb219d954",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-full.png": "df94f49a8d142221c596f5f315582e434552914539c39a28b6d787541d5b44b6",
      "~/.cache/kdev-control/runs/width6406/review/desktop/file-reloaded.png": "321828b085e1b884e9321a81907dcf71872badda3424094c0b5908920bc63feb",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-compact.png": "903e02849cfe624221c74ed0aea8acb989bef567f077450904a63791f2ae793a",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-wide.png": "373cd63caad35f0bff5ca8768fe3e3f732942c3c765acb12fd5c042f32342d21",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-full.png": "c4f7217cdc779fd8f716e252f4f8886be32800643b088c0c91ef75f0a2aff22e",
      "~/.cache/kdev-control/runs/width6406/review/desktop/review-reloaded.png": "521e4d8d83fcd00351b61912eeb10688cefa27b9773e462abfccbcadda166558",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-compact.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-wide.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-full.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/file-reloaded.png": "0664d04cb62cb32ecdcc90954aa34606382a136bf2638b2a4d79f57e70a8e752",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-compact.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-wide.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-full.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/width6406/review/phone/review-reloaded.png": "cfec115173c0f29a367fd6431a078723fdb61ffe451cb0ecd1c2e139b9b9c940",
      "~/.cache/kdev-control/runs/pr6431-fixup-final/verification.txt": "f71b9ee9416402c4b47ae6c3d54edd072af6ed09432d16470891e92888d1f606"
    },
    "resolution": "Declared and validated the unchanged PR release highlight in the work-order inputs; refreshed evidence remains valid for the same implementation files."
  }
]
```
