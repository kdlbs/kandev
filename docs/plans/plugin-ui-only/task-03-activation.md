---
id: "03-activation"
specification_version: 1
title: "Connect trusted trials and per-tab recovery"
status: done
wave: 3
depends_on:
  - 01-format
  - 02-lifecycle
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-UI-ONLY-001
  - REQ-PLUGINS-UI-ONLY-002
  - REQ-PLUGINS-UI-ONLY-003
acceptance_criteria:
  - AC-PLUGINS-UI-ONLY-001.2
  - AC-PLUGINS-UI-ONLY-002.1
  - AC-PLUGINS-UI-ONLY-002.2
  - AC-PLUGINS-UI-ONLY-002.3
  - AC-PLUGINS-UI-ONLY-003.1
  - AC-PLUGINS-UI-ONLY-003.2
system_design:
  - ../../specs/plugins/system-design/ui-only.md
---

# Task 03: Connect trusted trials and per-tab recovery

## Summary

Connect the compatible browser, Settings and guarded routes. Prove real installed behavior on stable inputs before making the entry point available.

## In scope

Enable the prepared route hook, wire admin routes, active inventory, invalidation and identity retirement. Extend loader staging through promotion and add localized Settings controls. Use the existing managed E2E harness with a real registering contribution, a broken replacement and a previously packed managed plugin. Document the profile, operator recovery and trust limits in public authoring guidance.

## Out of scope

Files mounting, writes, SDK release, marketplace publication, provider defaults and C’s broader cross-surface or historical database matrix.

## Acceptance

- A reviewed contribution activates once and fails safely across tabs. Native recovery, old clients and unchanged binary lifecycle work with separate users.

## ASCII UI preview

UI-01 Settings > Plugins > Installed, AC-PLUGINS-UI-ONLY-003.1 and .2.

```text
Desktop
Agenda  [Active]                    [Review update] (on) [...]
1.0.0 · UI only
One update, progress, or recovery message

Phone
Agenda  [Active]
1.0.0 · UI only
One update, progress, or recovery message
[Review update]                              (on) [...]

Review
Update Agenda to 2.0.0?
Trust disclosure
Source                Uploaded file
Fingerprint (SHA-256)  Full digest, wrapped
[Cancel] [Trust and run]
```

The Installed list shares the managed row spacing, badge, switch and
uninstall confirmation. The phone groups actions below the identity and
message. Rollback and discard are menu actions. The switch reflects the
confirmed revision. The initial trigger or list heading retains focus after
dismissal or removal. Local loading and failure leave native controls usable.
Recovery pauses browser plugins and leaves Uninstall in their row menu.
The Settings navigation badge counts distinct installed entries that the
current operator can see.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/plugins/ui_only_stage.go",
    "apps/backend/internal/plugins/ui_only_recovery_test.go",
    "scripts/release/runtime-bundle.test.sh",
    "e2e.Dockerfile",
    "apps/web/components/app-sidebar/sections/settings/settings-tree.tsx",
    "apps/web/components/app-sidebar/sections/settings/settings-tree-render.test.tsx",
    "apps/web/components/settings/plugins/plugin-status-badge.tsx",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/plugin-sdk-ci-contract_test.py",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "scripts/verification-tools.test.py",
    "pluginsdk/sdk-release.json",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/sdk-release.json",
    "apps/backend/cmd/plugin-pack/pack_umask_test.go",
    "apps/backend/internal/plugins/ui_only_cleanup.go",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/fixtures/containerized-backend.ts",
    "apps/web/e2e/fixtures/kubernetes-tools.ts",
    "apps/web/e2e/fixtures/upgrade-backend.ts",
    "apps/web/e2e/upgrade-global-setup.ts",
    "apps/web/lib/plugins/ui-only.test.ts",
    "apps/backend/internal/plugins/ui_only_host_e2e.go",
    "apps/backend/internal/plugins/ui_only_host_release.go",
    "apps/backend/Makefile",
    "Makefile",
    ".github/workflows/e2e-tests.yml",
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    "apps/web/components/settings/plugins/uninstall-plugin-dialog.tsx",
    "apps/web/e2e/README.md",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/scripts/run-e2e.sh",
    "apps/web/e2e/scripts/host-build.py",
    "apps/web/e2e/scripts/run-e2e.test.ts",
    "apps/web/e2e/global-setup.ts",
    "apps/web/e2e/global-setup.test.ts",
    "apps/backend/cmd/plugin-pack/pack.go",
    "apps/backend/cmd/plugin-pack/pack_test.go",
    "apps/backend/cmd/plugin-package-verify/main.go",
    "apps/backend/cmd/plugin-package-verify/main_test.go",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/manifest/validate.go",
    "apps/backend/internal/plugins/manifest/runtime.go",
    "apps/backend/internal/plugins/manifest/min_version_policy.go",
    "apps/backend/internal/plugins/manifest/manifest_test.go",
    "apps/backend/internal/plugins/manifest/themes_test.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar_test.go",
    "apps/backend/cmd/plugin-pack/links_unix.go",
    "apps/backend/cmd/plugin-pack/links_windows.go",
    "apps/backend/cmd/plugin-pack/links_other.go",
    "apps/backend/internal/plugins/manifest/ui_only.go",
    "apps/backend/internal/plugins/manifest/ui_only_test.go",
    "apps/backend/internal/plugins/pkgtar/ui_only.go",
    "apps/backend/internal/plugins/pkgtar/ui_only_test.go",
    "apps/backend/internal/plugins/pkgtar/themes.go",
    "apps/backend/internal/plugins/pkgtar/theme_test.go",
    "apps/backend/internal/plugins/pkgtar/pkgtartest/pkgtartest.go",
    "apps/backend/internal/plugins/manifest/semver.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/service_lifecycle.go",
    "apps/backend/internal/plugins/service_sync.go",
    "apps/backend/internal/plugins/service_prune.go",
    "apps/backend/internal/plugins/autoupdate_poller.go",
    "apps/backend/internal/plugins/handlers.go",
    "apps/backend/internal/plugins/store/fs_store.go",
    "apps/backend/internal/plugins/service_ui_only.go",
    "apps/backend/internal/plugins/service_ui_only_test.go",
    "apps/backend/internal/plugins/handlers_ui_only.go",
    "apps/backend/internal/plugins/handlers_ui_only_test.go",
    "apps/backend/internal/plugins/service_sync_test.go",
    "apps/backend/internal/plugins/service_install_test.go",
    "apps/backend/internal/plugins/service_prune_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/plugins_test.go",
    "docs/public/plugins-authoring.md",
    "apps/pnpm-lock.yaml",
    "apps/backend/internal/plugins/ui_only_routes.go",
    "apps/web/lib/plugins/boot.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/host-runtime-resources.ts",
    "apps/web/lib/plugins/host-lifecycle.test.ts",
    "apps/web/lib/plugins/host-reenable.test.ts",
    "apps/web/components/settings/plugins/use-plugin-actions.ts",
    "apps/web/components/settings/plugins/use-plugin-actions.test.tsx",
    "apps/web/components/settings/plugins/plugin-detail.tsx",
    "apps/web/components/settings/plugins/install-plugin-dialog.tsx",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/plugins/ui-only.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-ui-only.spec.ts",
    "apps/web/e2e/tests/plugins/ui-only-flow.ts",
    "apps/web/src/locales/en/plugins.json",
    "apps/web/src/locales/fr/plugins.json",
    "apps/web/src/locales/ja/plugins.json",
    "apps/web/src/locales/ko/plugins.json",
    "apps/web/src/locales/pseudo/plugins.json",
    "apps/web/src/locales/pt-pt/plugins.json",
    "apps/web/src/locales/zh-cn/plugins.json",
    "apps/web/src/locales/zh-hk/plugins.json",
    "apps/web/src/locales/zh-tw/plugins.json",
    "apps/backend/internal/plugins/registry.go",
    "apps/backend/internal/plugins/service_theme_updates.go",
    "apps/backend/internal/plugins/ui_only_recovery.go",
    "apps/backend/internal/plugins/ui_only_transition.go",
    "apps/backend/internal/plugins/pkgtar/inspect_profile.go",
    "apps/backend/internal/plugins/autoupdate.go",
    "apps/backend/internal/gateway/websocket/task_notifications.go",
    "apps/backend/internal/gateway/websocket/task_notifications_test.go",
    "apps/backend/internal/gateway/websocket/theme_notifications_test.go",
    "apps/web/components/settings/plugins/plugins-settings.tsx",
    "apps/web/components/settings/plugins/ui-only-row.tsx",
    "apps/web/e2e/scripts/fixture-selection.cjs",
    "apps/web/lib/plugins/plugin-boot-bridge.tsx",
    "apps/web/lib/plugins/ui-only.ts",
    "apps/web/lib/types/plugins.ts"
  ],
  "scenarios": [
    {
      "id": "installed",
      "owner": "03-activation",
      "ac": [
        "AC-PLUGINS-UI-ONLY-001.2",
        "AC-PLUGINS-UI-ONLY-002.1",
        "AC-PLUGINS-UI-ONLY-002.2",
        "AC-PLUGINS-UI-ONLY-002.3",
        "AC-PLUGINS-UI-ONLY-003.1"
      ],
      "setup": "Use real UI-only archives, operator, two tabs, active task and the two deterministic managed fixture versions. Use desktop, tablet and phone.",
      "action": "Install both, cancel review then trust. Break initialization, retry valid update, restart, roll back, disable, re-enable and uninstall each. Repeat startup with marker and old client.",
      "expected": "Pending never imports, failed update keeps v1, rollback restores exact version, disabled or old client stays native for UI-only. Binary updates and respawns normally. No agent restart.",
      "check": "Run installed in both Playwright files. Compare network imports, process log by ID, retained hashes, task and session IDs after reload. Capture review, loading, failure, restored and disabled states. Check focus, keyboard, touch and overflow.",
      "surfaces": [
        "desktop/review",
        "desktop/loading",
        "desktop/failure",
        "desktop/restored",
        "desktop/disabled",
        "phone/review",
        "phone/loading",
        "phone/failure",
        "phone/restored",
        "phone/disabled",
        "tablet/review",
        "tablet/loading",
        "tablet/failure",
        "tablet/restored",
        "tablet/disabled",
        "tablet-wide/review",
        "tablet-wide/loading",
        "tablet-wide/failure",
        "tablet-wide/restored",
        "tablet-wide/disabled",
        "phone-wide/review",
        "phone-wide/loading",
        "phone-wide/failure",
        "phone-wide/restored",
        "phone-wide/disabled"
      ],
      "risk": "standard",
      "cadence": "integrated"
    },
    {
      "id": "identities",
      "owner": "03-activation",
      "ac": [
        "AC-PLUGINS-UI-ONLY-003.2"
      ],
      "setup": "Use operator plus Alice with two tabs, Bob with narrower access and denied Eve in separate authenticated contexts. Seed two workspaces.",
      "action": "Set distinct choices. Make one authorized native edit. Drop a socket during promotion, fail one local import, revoke Alice mid-read, reconnect and switch accounts on the same device. Reverse desktop and phone roles.",
      "expected": "Authorized clients converge on one edit. Failed tab uses native. No private choice leak, stale delivery, denied resource detail or cross-account cache. Bob continues uninterrupted.",
      "check": "Run identities in both Playwright files. Compare direct HTTP denials, scoped event recipients, disposed handle counts, persisted edit and visible state per role after reload. Capture fallback and revocation without private data.",
      "surfaces": [
        "desktop/fallback",
        "desktop/revoked",
        "phone/fallback",
        "phone/revoked",
        "tablet/fallback",
        "tablet/revoked",
        "tablet-wide/fallback",
        "tablet-wide/revoked",
        "phone-wide/fallback",
        "phone-wide/revoked"
      ],
      "risk": "standard",
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run from the root with the [plan prerequisites](plan.md#tests).
A successful operator tab could mask stale code in another tab. Disconnect the second client during replacement and fail its next import. Verify native recovery and denial of the old URL.
Use 1440x900, 1024x768 and 768x1024 in Chromium and 360x800 and 390x844 in mobile Chrome. Capture light and dark. Use the built-in pseudo catalog at 390x844. Compare captures with UI-01 and record separate simplicity and visual quality findings. Test trial timeout, late registration and stale publish in host-lifecycle.test.ts and cancellation in use-plugin-actions.test.tsx.
Keep private evidence per attempt with fixture hashes, revision and verdict.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/plugins/host-lifecycle.test.ts lib/plugins/host-reenable.test.ts components/settings/plugins/use-plugin-actions.test.tsx && pnpm run i18n:check)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/plugins ./internal/backendapp -run 'TestUIOnly')
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/plugins/ui-only.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-ui-only.spec.ts
```

## Files likely touched

- `docs/public/plugins-authoring.md`
- `apps/pnpm-lock.yaml`
- `apps/backend/internal/plugins/ui_only_routes.go`
- `apps/web/lib/plugins/boot.ts`
- `apps/web/lib/plugins/host.ts`
- `apps/web/lib/plugins/registry.ts`
- `apps/web/lib/plugins/host-runtime-resources.ts`
- `apps/web/lib/plugins/host-lifecycle.test.ts`
- `apps/web/lib/plugins/host-reenable.test.ts`
- `apps/web/components/settings/plugins/use-plugin-actions.ts`
- `apps/web/components/settings/plugins/use-plugin-actions.test.tsx`
- `apps/web/components/settings/plugins/plugin-detail.tsx`
- `apps/web/components/settings/plugins/install-plugin-dialog.tsx`
- `apps/web/e2e/playwright.config.ts`
- `apps/web/e2e/tests/plugins/ui-only.spec.ts`
- `apps/web/e2e/tests/plugins/mobile-ui-only.spec.ts`
- `apps/web/e2e/tests/plugins/ui-only-flow.ts`
- `apps/web/src/locales/en/plugins.json`
- `apps/web/src/locales/fr/plugins.json`
- `apps/web/src/locales/ja/plugins.json`
- `apps/web/src/locales/ko/plugins.json`
- `apps/web/src/locales/pseudo/plugins.json`
- `apps/web/src/locales/pt-pt/plugins.json`
- `apps/web/src/locales/zh-cn/plugins.json`
- `apps/web/src/locales/zh-hk/plugins.json`
- `apps/web/src/locales/zh-tw/plugins.json`

## Dependencies

01-format, 02-lifecycle

## Risks

A successful operator tab could mask stale code in another tab. Disconnect the second client during replacement and fail its next import. Verify native recovery and denial of the old URL.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/ui-only.md) and
[design](../../specs/plugins/system-design/ui-only.md) for the IDs above.
Include any additional wiring and fixtures in scenario inputs before proof.

## Results

Full superseded review receipts are retained in the hashed archive below.

The full superseded receipts from the prior candidate are retained in the hashed archive linked below.

The full superseded receipts from the prior candidate are retained in the hashed archive linked below.

The full superseded receipts from the pre-bump candidate are retained in the hashed archive linked below.

Earlier receipts retain their original verdicts and observations. Their full evidence lists and review records are archived in the hashed historical receipt file.

Earlier receipts retain their original verdicts and observations. Their full evidence lists and review records are archived in the hashed historical receipt file.

Ran the managed host projects with the private injected test host and the
unchanged archived fixtures. Used the freshly built web distribution and
`--no-build` with `KANDEV_E2E_BIN` and `KANDEV_UI_ONLY_FIXTURES` set.
The installed row opens the review dialog directly. The old reader used
its own compatible database with the same plugin root. No production
minimum was selected.

```json
[
{"id":"installed","attempt":1,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"4a5da74724ba2a600565058473c691501f613f1429addea1b326b66e29148b93","observed":"At all three sizes, cancel left the upload inert. A gated trial loaded v1. A broken v2 retained v1. Another tab received v3. Restart, reviewed rollback, disable, enable, blocked startup and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"identities","attempt":1,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"4a5da74724ba2a600565058473c691501f613f1429addea1b326b66e29148b93","observed":"Each width passed with separate operator and member contexts. One blocked entry fell back locally. Bob observed the upgrade while Alice was offline. Alice reloaded v2, lost access during a held request and received 404. Bob retained the edit. Switching accounts selected Bob’s preference. Disable retired the visible marker.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"installed","attempt":2,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"cf18f89082070df31857559f59c8792b39b2eb5b3ada1cee0ff3bb3d86d002de","observed":"At all three sizes, cancel left the upload inert. A gated trial loaded v1. A broken v2 retained v1. Another tab received v3. Restart, reviewed rollback, disable, enable, blocked startup and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"identities","attempt":2,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"cf18f89082070df31857559f59c8792b39b2eb5b3ada1cee0ff3bb3d86d002de","observed":"Each width passed with separate operator and member contexts. One blocked entry fell back locally. Bob observed the upgrade while Alice was offline. Alice reloaded v2, lost access during a held request and received 404. Bob retained the edit. Switching accounts selected Bob’s preference. Disable retired the visible marker.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"installed","attempt":3,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"2827b672f718ca6d462c2051ee43cf1d94624dff8789c382b653aa07ed208650","observed":"At 1440px, 768px and 360px against final10/kandev, Escape cancel left the upload inert with restored focus. A suspended import canceled cleanly, rejected late registration after retry, loaded an independent concurrent UI-only plugin (aside), and recovered to publish the retried trial. A broken v2 retained v1 and discarded cleanly. Competing promotion from another tab published v3 while admin inventory was held, and the late suspended attempt stayed superseded. Restart, reviewed rollback, disable, enable, blocked startup marker and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed against frozen A09 and final10/kandev with fresh fixtures10 and A08-identical frontend10. Desktop (4/4, chromium13) and mobile (2/2, mobile13-results) passed all 21 privately inspected captures.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"identities","attempt":3,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"2827b672f718ca6d462c2051ee43cf1d94624dff8789c382b653aa07ed208650","observed":"At 1440px, 768px and 360px against final10/kandev with separate operator, Alice, Bob and Eve contexts, one blocked entry fell back locally. Bob observed v2 while Alice was disconnected. Alice reconnected in the same document (reconnectMark preserved) and received v2, then lost workspace access during a held request and received 404 without leaking the name while Bob retained it. Switching accounts selected Bob preference. Disable retired the visible marker cleanly.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed against frozen A09 and final10/kandev with fresh fixtures10 and A08-identical frontend10. Desktop (4/4, chromium13) and mobile (2/2, mobile13-results) passed all 21 privately inspected captures.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"installed","attempt":4,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"7b2a3908172ed7ebee862cf620e74a31f725e647125791b07d9d18915c56c341","observed":"At 1440px, 768px and 360px against final11/kandev, Escape cancel left the upload inert with restored focus. A suspended import canceled cleanly, rejected late registration after retry, loaded an independent concurrent UI-only plugin (aside), and recovered to publish the retried trial. A broken v2 retained v1 and discarded cleanly. Competing promotion from another tab published v3 while admin inventory was held, and the late suspended attempt stayed superseded. Restart, reviewed rollback, disable, enable, blocked startup marker and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"},"verdict":"pass","resolution":"Refreshed against frozen A10 and final11/kandev with fresh fixtures11 and A08-identical frontend10. Desktop (4/4, chromium14) and mobile (2/2, mobile14-results) passed all 21 privately inspected captures. Full superseded attempts 1-3 sha256/review maps archived verbatim in task-03-results-pre-a10.json (sha256=0b5f71b25315c2eaf027bd8f72da87c7b7cbaee90b28abdc3588a09f62f7a45d)."},
{"id":"identities","attempt":4,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"7b2a3908172ed7ebee862cf620e74a31f725e647125791b07d9d18915c56c341","observed":"At 1440px, 768px and 360px against final11/kandev with separate operator, Alice, Bob and Eve contexts, one blocked entry fell back locally. Bob observed v2 while Alice was disconnected. Alice reconnected in the same document (reconnectMark preserved) and received v2, then lost workspace access during a held request and received 404 without leaking the name while Bob retained it. Switching accounts selected Bob preference. Disable retired the visible marker cleanly.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"},"verdict":"pass","resolution":"Refreshed against frozen A10 and final11/kandev with fresh fixtures11 and A08-identical frontend10. Desktop (4/4, chromium14) and mobile (2/2, mobile14-results) passed all 21 privately inspected captures. Full superseded attempts 1-3 sha256/review maps archived verbatim in task-03-results-pre-a10.json (sha256=0b5f71b25315c2eaf027bd8f72da87c7b7cbaee90b28abdc3588a09f62f7a45d)."},
{"id":"installed","attempt":5,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"bd42b6c8167af136d55e6b6747fe04f97eb066647495739538534a48e95b59eb","observed":"At 1440px, 768px and 360px against final12/kandev (lint-clean A11/A12 logic; A12 only replaces action string literals with identical constants), Escape cancel left upload inert, suspended import canceled/retried cleanly while rejecting late registration and running aside concurrently, competing promotion published v3 with held admin inventory, restart/rollback/disable/enable/marker/remove worked, and managed update preserved ID and waiting session.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"},"verdict":"pass","resolution":"Refreshed against frozen A12 (final12/kandev built from A11; A12 only converts four repeated action string literals to identical constants, verified by lint-go-changed13.log and plugins13-const). Desktop (4/4, chromium15) and mobile (2/2, mobile15-results) passed all 21 privately inspected captures."},
{"id":"identities","attempt":5,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"bd42b6c8167af136d55e6b6747fe04f97eb066647495739538534a48e95b59eb","observed":"At 1440px, 768px and 360px against final12/kandev with separate operator, Alice, Bob and Eve contexts, blocked entry fell back locally, Bob received v2 while Alice disconnected, Alice reconnected in the same document (reconnectMark preserved), access revocation returned 404 without leaking the name, account switch selected Bob preference, and disable retired the visible marker.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"},"verdict":"pass","resolution":"Refreshed against frozen A12 (final12/kandev built from A11; A12 only converts four repeated action string literals to identical constants, verified by lint-go-changed13.log and plugins13-const). Desktop (4/4, chromium15) and mobile (2/2, mobile15-results) passed all 21 privately inspected captures."},
{"id":"installed","attempt":6,"revision":"88ec23e560248051db2f33c2754e68ea8caf1e94","digest":"a1dc95e6bfc19f7ae2deff11986ff68ab8b9702ab8ca4c6e7b24fb2d8a60bc17","observed":"The three canonical installed cases stopped at the missing pinned managed archives. The supplemental installed journeys passed at 1,440, 768 and 360 pixels in both palettes. They covered staging, review, cancel and retry, competing promotion, rollback, disable, recovery, removal and unchanged task and session IDs. The upload filename now wraps and the full Install control remains in view. The supplemental run omits only the pinned managed-package operations.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"blocked","resolution":"Fresh evidence on 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053 with only the UI-only feature delta.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"identities","attempt":6,"revision":"88ec23e560248051db2f33c2754e68ea8caf1e94","digest":"a1dc95e6bfc19f7ae2deff11986ff68ab8b9702ab8ca4c6e7b24fb2d8a60bc17","observed":"The checked-in identity cases passed at all three widths using a long upload filename. Separate operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, same-document reconnection, authorized delivery, revocation and account switching. The supplemental light and dark reruns passed with captured fallback and revocation states.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Fresh evidence on 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053 with only the UI-only feature delta.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"installed","attempt":7,"revision":"bdaf8df51adc5b3df9a48404dbdeaac99705dc05","digest":"ce74f1bb43a146844daad76ff2ba8dcaf41e8b1fee16e6e854a394d5e538aa1e","observed":"The checked-in installed journey passed at all five viewports in light and dark. It installed and upgraded the managed fixture, checked the stable ID after restart, disabled, enabled and removed both profiles, and retained task and session identity. Review, update, rollback, failure, cancel, startup recovery, long text and pseudo rendering were captured. The phone review control measured 28px on the preceding build and reaches the required 44px on this candidate.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Revalidated the coordinator-approved fixture and layout correction against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"identities","attempt":7,"revision":"bdaf8df51adc5b3df9a48404dbdeaac99705dc05","digest":"ce74f1bb43a146844daad76ff2ba8dcaf41e8b1fee16e6e854a394d5e538aa1e","observed":"The checked-in identity journey passed at all five viewports in light and dark. Separate operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, same-document reconnection, authorized delivery, revocation and account switching.","evidence":["/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Revalidated the coordinator-approved fixture and layout correction against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/03-activation-historical-receipts.json":"315889e3ea98dba3c5605da043afeb7676cc7b7ec1368ce7fb1348c7db4ae5f0"}},
{"id":"installed","attempt":8,"revision":"39436c0abdb41240df2d002e1746c572b13492bb","digest":"78b0d8bb7ebdad775554446f358870ee06cc12bf9d0cee8568c4913c735b866b","observed":"The Installed journey passed at all five viewports in light and dark. Captures include the row, first trust dialog, update available, uninstall confirmation and long manifest name. Managed URL registration and stale reviewed blob rejection passed in the focused host test. The browser cases retained the same installation, task and session IDs.","evidence":["/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Revalidated the corrected plugin package against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/03-activation-superseded-receipts.json":"cc4e6169af74ba1aa9301112585c4f31a709f3c05a498c3e74966dc260ea0609"}},
{"id":"identities","attempt":8,"revision":"39436c0abdb41240df2d002e1746c572b13492bb","digest":"78b0d8bb7ebdad775554446f358870ee06cc12bf9d0cee8568c4913c735b866b","observed":"The identity journey passed at all five viewports in light and dark. Operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, authorized delivery, revocation and account switching.","evidence":["/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Revalidated the corrected plugin package against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","sha256":{"/root/.cache/kdev-control/runs/6215-a-sdk.6suxIg/03-activation-superseded-receipts.json":"cc4e6169af74ba1aa9301112585c4f31a709f3c05a498c3e74966dc260ea0609"}},
{"id":"installed","attempt":9,"revision":"ffaa1fc6f2dd21498a3f4d25410c335bc7b8385f","digest":"b86928d618c7518084ad6a717d6e5b6ec69abb10df2fbd400d8ddf3f07c04216","observed":"The Installed journey passed at all five viewports in light and dark. Captures include the row, first trust dialog, update available, uninstall confirmation and long manifest name. Managed URL registration and stale reviewed blob rejection passed in the focused host test. The browser cases retained the same installation, task and session IDs. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate.","evidence":["/root/.cache/kdev-control/runs/6215-a-quick.SBm9OB/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Rebound the prior host proof after verifying the metadata-only SDK delta and checking the packed 0.13.0 candidate.","sha256":{"/root/.cache/kdev-control/runs/6215-a-quick.SBm9OB/03-activation-superseded-receipts.json":"6ca4d225312d0d7c9c2ffaad4943eab317ffed791c0498917515d0bc4899238e"}},
{"id":"identities","attempt":9,"revision":"ffaa1fc6f2dd21498a3f4d25410c335bc7b8385f","digest":"b86928d618c7518084ad6a717d6e5b6ec69abb10df2fbd400d8ddf3f07c04216","observed":"The identity journey passed at all five viewports in light and dark. Operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, authorized delivery, revocation and account switching. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate.","evidence":["/root/.cache/kdev-control/runs/6215-a-quick.SBm9OB/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Rebound the prior host proof after verifying the metadata-only SDK delta and checking the packed 0.13.0 candidate.","sha256":{"/root/.cache/kdev-control/runs/6215-a-quick.SBm9OB/03-activation-superseded-receipts.json":"6ca4d225312d0d7c9c2ffaad4943eab317ffed791c0498917515d0bc4899238e"}},
{"id":"installed","attempt":10,"revision":"e0b416c800c2691a9b2fc3bd1b183a654276c4cc","digest":"820ff6deab95b467243c1c87aba0cf98be29652ba3bc3ed47f92299d910beec7","observed":"The Installed journey passed at all five viewports in light and dark. Captures include the row, first trust dialog, update available, uninstall confirmation and long manifest name. Managed URL registration and stale reviewed blob rejection passed in the focused host test. The browser cases retained the same installation, task and session IDs. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate. The CI corrections preserve the browser runtime. Host cache contracts, the SDK selection contract, the exact workflow blob pin, and the SSO browser build target passed verification.","evidence":["/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Reused the tested browser and SDK artifacts and verified the corrected CI entry points and workflow pin.","sha256":{"/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/03-activation-superseded-receipts.json":"5dfe3769a08e4ef51952a467681a5ef9b35b38d62ff67f442179e8b5f2687f90"}},
{"id":"identities","attempt":10,"revision":"e0b416c800c2691a9b2fc3bd1b183a654276c4cc","digest":"820ff6deab95b467243c1c87aba0cf98be29652ba3bc3ed47f92299d910beec7","observed":"The identity journey passed at all five viewports in light and dark. Operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, authorized delivery, revocation and account switching. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate. The CI corrections preserve the browser runtime. Host cache contracts, the SDK selection contract, the exact workflow blob pin, and the SSO browser build target passed verification.","evidence":["/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Reused the tested browser and SDK artifacts and verified the corrected CI entry points and workflow pin.","sha256":{"/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/03-activation-superseded-receipts.json":"5dfe3769a08e4ef51952a467681a5ef9b35b38d62ff67f442179e8b5f2687f90"}},
{"id":"installed","attempt":11,"revision":"fc6f6a88a009e305fbc975b979433209789665a5","digest":"ecbb3563c6e8cc492514774c2f2115f48c1a4bb63ae53978e99eb3dd0400c0bb","observed":"The Installed journey passed at all five viewports in light and dark. Captures include the row, first trust dialog, update available, uninstall confirmation and long manifest name. Managed URL registration and stale reviewed blob rejection passed in the focused host test. The browser cases retained the same installation, task and session IDs. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate. The CI corrections preserve the browser runtime. Host cache contracts, the SDK selection contract, the exact workflow blob pin, and the SSO browser build target passed verification. The approved copy, paused menu and Settings count passed focused browser checks at 1440px and 390px in both palettes. The pseudo locale kept the trust dialog in view. The count test covered duplicate IDs, permission loss and installation removal.","evidence":["/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Reused the prior lifecycle and identity proof. Rechecked the affected states only on desktop and phone.","sha256":{"/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json":"3f725a0ccbb1f5bca7c9787ae4e65785a66a693b494377551de2edd1838c7ddb"}},
{"id":"identities","attempt":11,"revision":"fc6f6a88a009e305fbc975b979433209789665a5","digest":"ecbb3563c6e8cc492514774c2f2115f48c1a4bb63ae53978e99eb3dd0400c0bb","observed":"The identity journey passed at all five viewports in light and dark. Operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, authorized delivery, revocation and account switching. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate. The CI corrections preserve the browser runtime. Host cache contracts, the SDK selection contract, the exact workflow blob pin, and the SSO browser build target passed verification. The approved copy, paused menu and Settings count passed focused browser checks at 1440px and 390px in both palettes. The pseudo locale kept the trust dialog in view. The count test covered duplicate IDs, permission loss and installation removal.","evidence":["/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json"],"verdict":"pass","resolution":"Reused the prior lifecycle and identity proof. Rechecked the affected states only on desktop and phone.","sha256":{"/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json":"3f725a0ccbb1f5bca7c9787ae4e65785a66a693b494377551de2edd1838c7ddb"}},
{"id":"installed","attempt":12,"revision":"e78e5263d576db1d2c88d0d6fdc2ae6ac8081472","digest":"98e2eb6b2dd9d58fcac12dbdbfdee12a17776bfc10ec33ac43b63f54f42a1ed7","observed":"The Installed journey passed at all five viewports in light and dark. Captures include the row, first trust dialog, update available, uninstall confirmation and long manifest name. Managed URL registration and stale reviewed blob rejection passed in the focused host test. The browser cases retained the same installation, task and session IDs. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate. The CI corrections preserve the browser runtime. Host cache contracts, the SDK selection contract, the exact workflow blob pin, and the SSO browser build target passed verification. The approved copy, paused menu and Settings count passed focused browser checks at 1440px and 390px in both palettes. The pseudo locale kept the trust dialog in view. The count test covered duplicate IDs, permission loss and installation removal. The same browser journeys and captures are reused. Focused Go cases rechecked the affected promotion, uninstall, reinstall and restart paths. Runtime and Docker build contracts passed locally. No new browser or Docker build ran for this correction.","evidence":["/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-dark.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-dark.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-desktop.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-phone.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-desktop.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-phone.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/runtime-bundle.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/sdk-ci-contract.log","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/commands","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/results","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/red","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/green","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/negative","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-red","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-green","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/sso","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/main.txt","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/release.txt","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/prev.txt","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/current.txt"],"verdict":"pass","resolution":"Reused prior browser and viewport proof. Rechecked the affected backend and build contracts.","review":{"desktop/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/pr-screenshots/ui-only-1440-light-desktop-uploaded-source.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The source value is readable in the first-install trust dialog.","visual":"The source value is readable in the first-install trust dialog."},"desktop/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"desktop/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"desktop/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"desktop/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/pr-screenshots/ui-only-390-light-phone-uploaded-source.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The localized source and fingerprint fit the phone dialog.","visual":"The localized source and fingerprint fit the phone dialog."},"phone-wide/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."}},"sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light.log":"60596e7758f286623c4121abae3698e5bf2db2388c89abf1f846f67352a77833","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light.log":"8b12fe2603cee10c6e1090f214dc4f6c5c8bbf853f1afbdc181412a473554ea3","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-dark.log":"567d6b9a17143858e54280140e9eed34b7563b425ea323978dd27e56de9932b3","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-dark.log":"003cf47c99d9b731fecfdf9180975abcb0b72692c2c2297709ac384b8cfb1104","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/loading.png":"552ec2c791b05d28041bf7d69c296a5e1eefdd7f0457a70f03313eab873e64d4","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/failure.png":"f64b018bc7c2b6860db91cc210cafd0a4729437dd6fd9a7c1fcd89f110d37ad3","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/restored.png":"e165c6a9353f7d417354bd1340cf9f937b391bfb0fbc1503555daf5346b02580","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/disabled.png":"566dad52d4583681b70f59466c6c2272a5041c9982fc22f9ecee180bd5e35d39","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/review.png":"46338b31cc9970175279c6295d0e0f3b553132e7147bf16b2b0610cac9984527","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/loading.png":"2e538f0673003cc3d8dace1a9b8e5e8ba55aea49d0f907faa6e602b34c2421e7","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/failure.png":"6aeb9ac57e2655a55ec258bcf703301f7d3ebdaa70a27b82db76e8e18787682f","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/restored.png":"2521331a9f269027d1621700a6eb1b952fe9e1488ee727539edd40bde5803031","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/disabled.png":"c575cab69176ae17687140786d2c1fdb3f4cdf47b56674496808550a6df00891","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/review.png":"2785a903ded6531eb7ffa356af076d6f724287bc82ef677cb62f3ea7a01e8861","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/loading.png":"31d4bfb38fd1d74f2378fd7d93fa62e9f385c8de2d35676c3cd3ac62a9206197","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/failure.png":"9c91901b205c100b113ea43967a7a5d70c508acf2bb9b35d969595cb00533027","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/restored.png":"fc726b61aa13004d8484cbddebe08441b0c7698dd4376f211606fab738053063","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/disabled.png":"7df8f4dafb00eb6df830ed1f19190bbbf1b75c492fcd29045c5ac3bde022f4ed","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/review.png":"4389137b45c6b737e2ff969c54861d0260d6caa8dadde7e981ab8f33f65d0a07","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/loading.png":"e45f9c76af830a31558739cbee5d2302f564985f8604451416e5a91a85d922ac","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/failure.png":"b1d1322d5f71e0843c6610b54d6f54181d29051083215c3e96f9f20fa821620f","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/restored.png":"7e4060dfbc8d0ecea8de43d54bd672c0b637f18f101ce44591c3dc7dc1ed46ee","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/disabled.png":"84fa7705fc99f222c743efb3a83d76304b4e6d60eb5941eff1f13d2334a5ce3f","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/loading.png":"944f3991933b2a7526f462bdc788406e3f0007165287bfaf0611144b0e35e410","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/failure.png":"ac8022902e761d725e6bb8eba1eb7a95f159ed8aab90628f4712f7d7e42be8d4","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/restored.png":"f2b1cb9c425b71322a31e8a0742e2f826f4c8a121efb6aba88c3b80846556344","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/disabled.png":"384a15a0b14b21fed7724ab8b35dd46b2907eadc2c60ba0570e7c90f12462e62","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/pr-screenshots/ui-only-1440-light-desktop-uploaded-source.png":"8f1a17618ff76f7e7b277ae8bf5b5bf472a784ee0fe65be9d412ffce501c2afb","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/pr-screenshots/ui-only-390-light-phone-uploaded-source.png":"2939ed00b2719fc83aa4a520b1d8e8698d101dd52eaf6a751ecd4521d340ed71","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-desktop.log":"1effd194ffabf8caba9f1bb0d7094840eb7907a0bd7cb75a8e0e10a0ed3658ea","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-phone.log":"fbb1f177e84edce9007aa5f45675948a37acc5496716bbec5994131b6a8a617c","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-desktop.log":"0a583604da78a51f3c292e6f0361d09059bcc885a0dd76400e50b66427aeca51","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-phone.log":"6ff3d4163ea0d2ae7af536958b7056c3bbf90d9cedd477cbe57fbd341c2e5543","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json":"3f725a0ccbb1f5bca7c9787ae4e65785a66a693b494377551de2edd1838c7ddb","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log":"408ef6817f80d7d204b96dfa25af5c0b136c3cb9015f08c5b0a47e2841bc67c9","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log":"3c8ab143080b8bd78921e144871abd7cfcecf5e2ccd4e9c368c258567d79c1b3","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh":"924fdad8690f3f815a1e1b9380c2680fe3c554e58c54b6dc05166d33d766c556","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log":"35e8189e27c628310d89720ae4c1bcb8db1f7be58d4be7a2eb1c89394149cb4a","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/runtime-bundle.log":"3bf5cac17753685e7a01f3995eaf85ec1f94b2146e13073155184f3347e31abc","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/sdk-ci-contract.log":"1a902fd4c537c33c9c15041b84a9ad5661cfe31a3f4d21f81c9f7ae7a631eec6","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/commands":"8ceb79ce27d54aec46b742602600c6b5f3b05c331522aa6dd792449f753a59ee","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/results":"714661aa1e3be9fef5351675df57efef12dd99237fa5498703b38769ff475bbe","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/red":"f263aa6d769963c50b0fb9e31e64afdad4434e87c958d59324e45f16efa105ed","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/green":"44a29023098f3d2f422377b6cbcbe40aabd9708ec3d95c1c03df79b8770e5169","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/negative":"51dfde0d00748698e011f201590aa968f85ea66fd78042e6937370ff6ffd4487","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-red":"0c6549d72fde52102f5ad400dbfc702057f22024cbce2c8e2315fac44956391c","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-green":"1a902fd4c537c33c9c15041b84a9ad5661cfe31a3f4d21f81c9f7ae7a631eec6","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/sso":"a0b44268aa4564f55dad42a728d277a51f65c2b43ebe747493d99fde30430d56","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/main.txt":"315b97df17d439e33ad1fbe33233d2cf0a5d23e1f5f039901bf028e6f884c580","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/release.txt":"315b97df17d439e33ad1fbe33233d2cf0a5d23e1f5f039901bf028e6f884c580","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/prev.txt":"bf4130622e5ff66acd09c9e7b8e2521e585717ab28c9e5224e7275a283856dc0","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/current.txt":"90e9e06564d15d512f7d7946083d97b145125a896b9473c43506760cf91e00c4"}},
{"id":"identities","attempt":12,"revision":"e78e5263d576db1d2c88d0d6fdc2ae6ac8081472","digest":"98e2eb6b2dd9d58fcac12dbdbfdee12a17776bfc10ec33ac43b63f54f42a1ed7","observed":"The identity journey passed at all five viewports in light and dark. Operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, authorized delivery, revocation and account switching. The SDK bump changed package metadata only. The runtime proof from 39436c0abdb4 is reused and the 0.13.0 SDK checks ran against this candidate. The CI corrections preserve the browser runtime. Host cache contracts, the SDK selection contract, the exact workflow blob pin, and the SSO browser build target passed verification. The approved copy, paused menu and Settings count passed focused browser checks at 1440px and 390px in both palettes. The pseudo locale kept the trust dialog in view. The count test covered duplicate IDs, permission loss and installation removal. The same browser identity journeys and captures are reused. Focused admission, boot and lifecycle checks passed under both Go tag sets. The standalone SSO build target and Docker E2E build command were checked locally.","evidence":["/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-dark.log","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-dark.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-desktop.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-phone.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-desktop.log","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-phone.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/runtime-bundle.log","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/sdk-ci-contract.log","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/commands","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/results","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/red","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/green","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/negative","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-red","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-green","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/sso","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/main.txt","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/release.txt","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/prev.txt","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/current.txt"],"verdict":"pass","resolution":"Reused prior browser and viewport proof. Rechecked the affected backend and build contracts.","review":{"desktop/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"desktop/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet-wide/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet-wide/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone-wide/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone-wide/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."}},"sha256":{"/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light.log":"60596e7758f286623c4121abae3698e5bf2db2388c89abf1f846f67352a77833","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light.log":"8b12fe2603cee10c6e1090f214dc4f6c5c8bbf853f1afbdc181412a473554ea3","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-dark.log":"567d6b9a17143858e54280140e9eed34b7563b425ea323978dd27e56de9932b3","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-dark.log":"003cf47c99d9b731fecfdf9180975abcb0b72692c2c2297709ac384b8cfb1104","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/fallback.png":"d3b6aeb3110d95299aa0dfa2b11ea5f0e019d43604bbe8324c8e60f0e0f51f11","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/revoked.png":"57f2795e7f87112a79dc506d356048f315758ff270fd1c579ab2eb559ba1af5d","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/fallback.png":"6428ff03c1b14a13261b4ec431d020baa66278bb304998d2e3d39e93df60cb01","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/revoked.png":"6428ff03c1b14a13261b4ec431d020baa66278bb304998d2e3d39e93df60cb01","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/fallback.png":"0fad1ca690f78b9902faa891252427ceaadffc334e9fb7fcef64c56912c464ab","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/revoked.png":"7aeac4913f0e8188a214845d623ed06ad027fd278790af35a04aed7c77d59444","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/fallback.png":"e294a79d114a7c7d80dd3d32586ca9b9f921e8026a3536b6ae7aa79e283aac3c","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/revoked.png":"024fadc3d5bcdad6c5a0c524bf0cd3841584f505b260b526fbd44925666ab150","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/fallback.png":"72b8f4e4ab4c83fdff6e1327c9272983aee5bf19dceb882e33fd9168d2706ed7","/root/.cache/kdev-control/runs/6215-a-review.gM77tC/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/revoked.png":"e29ee2b9943403186fff7f1fce7a1410a0cb868be0bbd12b78fda1c3fd59835d","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-desktop.log":"1effd194ffabf8caba9f1bb0d7094840eb7907a0bd7cb75a8e0e10a0ed3658ea","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/light-phone.log":"fbb1f177e84edce9007aa5f45675948a37acc5496716bbec5994131b6a8a617c","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-desktop.log":"0a583604da78a51f3c292e6f0361d09059bcc885a0dd76400e50b66427aeca51","/root/.cache/kdev-control/runs/6215-a-polish.j5kTOu/dark-phone.log":"6ff3d4163ea0d2ae7af536958b7056c3bbf90d9cedd477cbe57fbd341c2e5543","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/03-activation-superseded-receipts.json":"3f725a0ccbb1f5bca7c9787ae4e65785a66a693b494377551de2edd1838c7ddb","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5.log":"408ef6817f80d7d204b96dfa25af5c0b136c3cb9015f08c5b0a47e2841bc67c9","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/go-fts5,e2e_ui_only.log":"3c8ab143080b8bd78921e144871abd7cfcecf5e2ccd4e9c368c258567d79c1b3","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/focused-go.sh":"924fdad8690f3f815a1e1b9380c2680fe3c554e58c54b6dc05166d33d766c556","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/source-commit.log":"35e8189e27c628310d89720ae4c1bcb8db1f7be58d4be7a2eb1c89394149cb4a","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/changed-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/runtime-bundle.log":"3bf5cac17753685e7a01f3995eaf85ec1f94b2146e13073155184f3347e31abc","/root/.cache/kdev-control/runs/6215-recovery.z72o8j/sdk-ci-contract.log":"1a902fd4c537c33c9c15041b84a9ad5661cfe31a3f4d21f81c9f7ae7a631eec6","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/commands":"8ceb79ce27d54aec46b742602600c6b5f3b05c331522aa6dd792449f753a59ee","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/results":"714661aa1e3be9fef5351675df57efef12dd99237fa5498703b38769ff475bbe","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/red":"f263aa6d769963c50b0fb9e31e64afdad4434e87c958d59324e45f16efa105ed","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/green":"44a29023098f3d2f422377b6cbcbe40aabd9708ec3d95c1c03df79b8770e5169","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/negative":"51dfde0d00748698e011f201590aa968f85ea66fd78042e6937370ff6ffd4487","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-red":"0c6549d72fde52102f5ad400dbfc702057f22024cbce2c8e2315fac44956391c","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/docker-green":"1a902fd4c537c33c9c15041b84a9ad5661cfe31a3f4d21f81c9f7ae7a631eec6","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/sso":"a0b44268aa4564f55dad42a728d277a51f65c2b43ebe747493d99fde30430d56","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/main.txt":"315b97df17d439e33ad1fbe33233d2cf0a5d23e1f5f039901bf028e6f884c580","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/release.txt":"315b97df17d439e33ad1fbe33233d2cf0a5d23e1f5f039901bf028e6f884c580","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/prev.txt":"bf4130622e5ff66acd09c9e7b8e2521e585717ab28c9e5224e7275a283856dc0","/root/.cache/kdev-control/runs/6215-runtime.mOELc6/current.txt":"90e9e06564d15d512f7d7946083d97b145125a896b9473c43506760cf91e00c4"}}
]
```
