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
Source                Upload
Fingerprint (SHA-256)  Full digest, wrapped
[Cancel] [Trust and run]
```

The Installed list shares the managed row spacing, badge, switch and
uninstall confirmation. The phone groups actions below the identity and
message. Rollback and discard are menu actions. The switch reflects the
confirmed revision. The initial trigger or list heading retains focus after
dismissal or removal. Local loading and failure leave native controls usable.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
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

Earlier receipts retain their original verdicts and observations. Their full evidence lists and review records are archived in the hashed historical receipt file.

Ran the managed host projects with the private injected test host and the
unchanged archived fixtures. Used the freshly built web distribution and
`--no-build` with `KANDEV_E2E_BIN` and `KANDEV_UI_ONLY_FIXTURES` set.
The installed row opens the review dialog directly. The old reader used
its own compatible database with the same plugin root. No production
minimum was selected.

```json
[
{"id":"installed","attempt":1,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"4a5da74724ba2a600565058473c691501f613f1429addea1b326b66e29148b93","observed":"At all three sizes, cancel left the upload inert. A gated trial loaded v1. A broken v2 retained v1. Another tab received v3. Restart, reviewed rollback, disable, enable, blocked startup and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"pass","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"identities","attempt":1,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"4a5da74724ba2a600565058473c691501f613f1429addea1b326b66e29148b93","observed":"Each width passed with separate operator and member contexts. One blocked entry fell back locally. Bob observed the upgrade while Alice was offline. Alice reloaded v2, lost access during a held request and received 404. Bob retained the edit. Switching accounts selected Bob’s preference. Disable retired the visible marker.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"pass","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"installed","attempt":2,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"cf18f89082070df31857559f59c8792b39b2eb5b3ada1cee0ff3bb3d86d002de","observed":"At all three sizes, cancel left the upload inert. A gated trial loaded v1. A broken v2 retained v1. Another tab received v3. Restart, reviewed rollback, disable, enable, blocked startup and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"identities","attempt":2,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"cf18f89082070df31857559f59c8792b39b2eb5b3ada1cee0ff3bb3d86d002de","observed":"Each width passed with separate operator and member contexts. One blocked entry fell back locally. Bob observed the upgrade while Alice was offline. Alice reloaded v2, lost access during a held request and received 404. Bob retained the edit. Switching accounts selected Bob’s preference. Disable retired the visible marker.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed after rejecting orphan tar metadata and correcting in-tree repacking and output permissions. Fresh installed trials use the host built after the tar correction.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"installed","attempt":3,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"2827b672f718ca6d462c2051ee43cf1d94624dff8789c382b653aa07ed208650","observed":"At 1440px, 768px and 360px against final10/kandev, Escape cancel left the upload inert with restored focus. A suspended import canceled cleanly, rejected late registration after retry, loaded an independent concurrent UI-only plugin (aside), and recovered to publish the retried trial. A broken v2 retained v1 and discarded cleanly. Competing promotion from another tab published v3 while admin inventory was held, and the late suspended attempt stayed superseded. Restart, reviewed rollback, disable, enable, blocked startup marker and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed against frozen A09 and final10/kandev with fresh fixtures10 and A08-identical frontend10. Desktop (4/4, chromium13) and mobile (2/2, mobile13-results) passed all 21 privately inspected captures.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"identities","attempt":3,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"2827b672f718ca6d462c2051ee43cf1d94624dff8789c382b653aa07ed208650","observed":"At 1440px, 768px and 360px against final10/kandev with separate operator, Alice, Bob and Eve contexts, one blocked entry fell back locally. Bob observed v2 while Alice was disconnected. Alice reconnected in the same document (reconnectMark preserved) and received v2, then lost workspace access during a held request and received 404 without leaking the name while Bob retained it. Switching accounts selected Bob preference. Disable retired the visible marker cleanly.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Refreshed against frozen A09 and final10/kandev with fresh fixtures10 and A08-identical frontend10. Desktop (4/4, chromium13) and mobile (2/2, mobile13-results) passed all 21 privately inspected captures.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"installed","attempt":4,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"7b2a3908172ed7ebee862cf620e74a31f725e647125791b07d9d18915c56c341","observed":"At 1440px, 768px and 360px against final11/kandev, Escape cancel left the upload inert with restored focus. A suspended import canceled cleanly, rejected late registration after retry, loaded an independent concurrent UI-only plugin (aside), and recovered to publish the retried trial. A broken v2 retained v1 and discarded cleanly. Competing promotion from another tab published v3 while admin inventory was held, and the late suspended attempt stayed superseded. Restart, reviewed rollback, disable, enable, blocked startup marker and removal worked. The archived managed update kept its installation ID and the task and waiting session survived.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"},"verdict":"pass","resolution":"Refreshed against frozen A10 and final11/kandev with fresh fixtures11 and A08-identical frontend10. Desktop (4/4, chromium14) and mobile (2/2, mobile14-results) passed all 21 privately inspected captures. Full superseded attempts 1-3 sha256/review maps archived verbatim in task-03-results-pre-a10.json (sha256=0b5f71b25315c2eaf027bd8f72da87c7b7cbaee90b28abdc3588a09f62f7a45d)."},
{"id":"identities","attempt":4,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"7b2a3908172ed7ebee862cf620e74a31f725e647125791b07d9d18915c56c341","observed":"At 1440px, 768px and 360px against final11/kandev with separate operator, Alice, Bob and Eve contexts, one blocked entry fell back locally. Bob observed v2 while Alice was disconnected. Alice reconnected in the same document (reconnectMark preserved) and received v2, then lost workspace access during a held request and received 404 without leaking the name while Bob retained it. Switching accounts selected Bob preference. Disable retired the visible marker cleanly.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"},"verdict":"pass","resolution":"Refreshed against frozen A10 and final11/kandev with fresh fixtures11 and A08-identical frontend10. Desktop (4/4, chromium14) and mobile (2/2, mobile14-results) passed all 21 privately inspected captures. Full superseded attempts 1-3 sha256/review maps archived verbatim in task-03-results-pre-a10.json (sha256=0b5f71b25315c2eaf027bd8f72da87c7b7cbaee90b28abdc3588a09f62f7a45d)."},
{"id":"installed","attempt":5,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"bd42b6c8167af136d55e6b6747fe04f97eb066647495739538534a48e95b59eb","observed":"At 1440px, 768px and 360px against final12/kandev (lint-clean A11/A12 logic; A12 only replaces action string literals with identical constants), Escape cancel left upload inert, suspended import canceled/retried cleanly while rejecting late registration and running aside concurrently, competing promotion published v3 with held admin inventory, restart/rollback/disable/enable/marker/remove worked, and managed update preserved ID and waiting session.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"},"verdict":"pass","resolution":"Refreshed against frozen A12 (final12/kandev built from A11; A12 only converts four repeated action string literals to identical constants, verified by lint-go-changed13.log and plugins13-const). Desktop (4/4, chromium15) and mobile (2/2, mobile15-results) passed all 21 privately inspected captures."},
{"id":"identities","attempt":5,"revision":"541bf02107880d4de5260bfc8061e718392d781d","digest":"bd42b6c8167af136d55e6b6747fe04f97eb066647495739538534a48e95b59eb","observed":"At 1440px, 768px and 360px against final12/kandev with separate operator, Alice, Bob and Eve contexts, blocked entry fell back locally, Bob received v2 while Alice disconnected, Alice reconnected in the same document (reconnectMark preserved), access revocation returned 404 without leaking the name, account switch selected Bob preference, and disable retired the visible marker.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"},"verdict":"pass","resolution":"Refreshed against frozen A12 (final12/kandev built from A11; A12 only converts four repeated action string literals to identical constants, verified by lint-go-changed13.log and plugins13-const). Desktop (4/4, chromium15) and mobile (2/2, mobile15-results) passed all 21 privately inspected captures."},
{"id":"installed","attempt":6,"revision":"88ec23e560248051db2f33c2754e68ea8caf1e94","digest":"a1dc95e6bfc19f7ae2deff11986ff68ab8b9702ab8ca4c6e7b24fb2d8a60bc17","observed":"The three canonical installed cases stopped at the missing pinned managed archives. The supplemental installed journeys passed at 1,440, 768 and 360 pixels in both palettes. They covered staging, review, cancel and retry, competing promotion, rollback, disable, recovery, removal and unchanged task and session IDs. The upload filename now wraps and the full Install control remains in view. The supplemental run omits only the pinned managed-package operations.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"blocked","resolution":"Fresh evidence on 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053 with only the UI-only feature delta.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"identities","attempt":6,"revision":"88ec23e560248051db2f33c2754e68ea8caf1e94","digest":"a1dc95e6bfc19f7ae2deff11986ff68ab8b9702ab8ca4c6e7b24fb2d8a60bc17","observed":"The checked-in identity cases passed at all three widths using a long upload filename. Separate operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, same-document reconnection, authorized delivery, revocation and account switching. The supplemental light and dark reruns passed with captured fallback and revocation states.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json"],"verdict":"pass","resolution":"Fresh evidence on 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053 with only the UI-only feature delta.","sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/03-activation-historical-receipts.json":"e0946b1fec816983cce92a7d90c37ac12966f4e40691f6db63048a44a123aecb"}},
{"id":"installed","attempt":7,"revision":"bdaf8df51adc5b3df9a48404dbdeaac99705dc05","digest":"ce74f1bb43a146844daad76ff2ba8dcaf41e8b1fee16e6e854a394d5e538aa1e","observed":"The checked-in installed journey passed at all five viewports in light and dark. It installed and upgraded the managed fixture, checked the stable ID after restart, disabled, enabled and removed both profiles, and retained task and session identity. Review, update, rollback, failure, cancel, startup recovery, long text and pseudo rendering were captured. The phone review control measured 28px on the preceding build and reaches the required 44px on this candidate.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-dark.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-dark.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/screenshots.sha256.json","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/tested-artifacts.sha256","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/e2e-build-identity.json","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/ci-plan.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-touch-first.log"],"verdict":"pass","resolution":"Revalidated the coordinator-approved fixture and layout correction against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","review":{"desktop/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"desktop/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"desktop/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"desktop/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"desktop/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"tablet-wide/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/review":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/review.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/loading":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/loading.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/failure":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/failure.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/restored":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/restored.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."},"phone-wide/disabled":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/disabled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The row presents one version action and groups secondary choices.","visual":"Content and controls fit this viewport."}},"sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light.log":"5be6f0fc2ad5576d1b745a0b5e920a33d823190a2491120e8c073f01eba12168","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light.log":"bb5137ef2584e49e563323a564dc37b2f9f060b43c31694e5966840f299e0d09","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-dark.log":"90a96d954924d0c6ad6ac397b386662f6beb57b8c5be271e74c6d58bfb62e0af","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-dark.log":"68ff7dd5e55f03f0e9657ea4eca2b7acbec033c1efc94ae0c6d80e996ceadd17","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/screenshots.sha256.json":"6a904f29186fd565874a2763c71a12a171d9fae3c42ba5beb6a22f58cda3ab68","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/tested-artifacts.sha256":"769cf06b161a6b1355795b3b720f7500dd9f640987f19f6ac2223f39d439674a","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/e2e-build-identity.json":"3cb53f3c401f3a67e40af86fca5bf45bef75cd6d4695255cfccb7b41e793c8d9","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/ci-plan.log":"2249edb7c32b25a7fd133919b7777d834b418a79402057bd2ba2555ce1db778c","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-touch-first.log":"a72b5db3a33389c849296eff2f49e0014b0492a89d25d836296634d1e29b1d47","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/review.png":"671426028169b66787b5325ec19f9266759f0dbb406226131e77ad873ba9dd96","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/loading.png":"9f26b54e3ecfccf4b5a64f58d8ce47e571557636fb4b753edba2f1ecbad8c95c","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/failure.png":"4375e264e65b9d2cd8451046f806bf1f74cdd609529c0b84459d8daead6c51bc","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/restored.png":"24ce20f02e6ef77a4ea22953ad85469bc1299f2cc7c1c73487b3e8a01c6d636b","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-installed-chromium/disabled.png":"0154fb8f5881da43f2c1671cf0a336bef30dccbc8111a252ee6db04fdf579b4c","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/review.png":"46338b31cc9970175279c6295d0e0f3b553132e7147bf16b2b0610cac9984527","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/loading.png":"8983754ffa67a07669b40e007b8184f2354daa1554f2502986eae5b2492d449d","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/failure.png":"deea6add436ca1f83190c1ae02c84c4481d8774e489eedf0ec526d09724975dd","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/restored.png":"956f7e063a781d451074351db4bf0590cb58002aa9532d72f3281a10e5c2f398","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-installed-mobile-chrome/disabled.png":"40c84cf48170c4f08fb8bf105e28f2c64022d31e53afc75929c7639626a5da62","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/review.png":"2785a903ded6531eb7ffa356af076d6f724287bc82ef677cb62f3ea7a01e8861","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/loading.png":"abb06e848fe5188d2a1649eda7c8d9e258e8ae606eb1aed8507293255a601d45","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/failure.png":"135c63b932dc5f2cef9a6c299ac3f9a8ef5d22629b124b9fd2d7654dc9a65722","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/restored.png":"90fb7d58bc4b34f3c163bf183b6fe9061600bdfded0f0cf6e8de18a93ae3fc68","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-installed-chromium/disabled.png":"4fb5a2d3dd169e0b2beaa934207b95464b4f0186a693468e96ef9ad8f497022f","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/review.png":"4389137b45c6b737e2ff969c54861d0260d6caa8dadde7e981ab8f33f65d0a07","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/loading.png":"2354f6e44913215125209af433f241a6db21c6e90ffba89b82ba98910e0255a7","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/failure.png":"9e62ab307da1930777bcf4a06c6a63e37230ac40efe2ce6573476b64a3f49eb4","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/restored.png":"1abb96f5bf6bfa7cdcbef52ca294e5447e9b0a94e6727d12f28cbf7d1dd071bf","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-installed-chromium/disabled.png":"eecb1d9f18865ffc9e55ad0370a695bb640eb3a04a11d87b424bed01ad83b447","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/review.png":"c274f028c31bfa2ec3ab133068460fe3a6d7dfbde04663dce776f82c7215c608","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/loading.png":"4d54e0d59f57ec801e8d45a210d6e7cbe45b88e6e2253056cd40c57505b74dd5","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/failure.png":"7f8ef6b675c5488ced34b225efd5f3235d93d907f437a442022fd1f41631ee5a","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/restored.png":"44a443e698a109319d850de7ae0923b57850764820d903bc4ba9ff0050ae69cd","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-installed-mobile-chrome/disabled.png":"d0c4dc9e91548f142da31de9141137c4aec36b8adbeb48497629e1acebcd7364"}},
{"id":"identities","attempt":7,"revision":"bdaf8df51adc5b3df9a48404dbdeaac99705dc05","digest":"ce74f1bb43a146844daad76ff2ba8dcaf41e8b1fee16e6e854a394d5e538aa1e","observed":"The checked-in identity journey passed at all five viewports in light and dark. Separate operator, Alice, Bob and Eve contexts verified scope, blocked import fallback, same-document reconnection, authorized delivery, revocation and account switching.","evidence":["/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-dark.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-dark.log","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/screenshots.sha256.json","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/tested-artifacts.sha256","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/e2e-build-identity.json","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/ci-plan.log"],"verdict":"pass","resolution":"Revalidated the coordinator-approved fixture and layout correction against 8c3c89b04dd7aae4e7831ffc15796bc2a8ff2053.","review":{"desktop/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"desktop/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet-wide/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"tablet-wide/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone-wide/fallback":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/fallback.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."},"phone-wide/revoked":{"capture":"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/revoked.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Native settings remain usable for the member.","visual":"Content and controls fit this viewport."}},"sha256":{"/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light.log":"5be6f0fc2ad5576d1b745a0b5e920a33d823190a2491120e8c073f01eba12168","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light.log":"bb5137ef2584e49e563323a564dc37b2f9f060b43c31694e5966840f299e0d09","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-dark.log":"90a96d954924d0c6ad6ac397b386662f6beb57b8c5be271e74c6d58bfb62e0af","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-dark.log":"68ff7dd5e55f03f0e9657ea4eca2b7acbec033c1efc94ae0c6d80e996ceadd17","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/screenshots.sha256.json":"6a904f29186fd565874a2763c71a12a171d9fae3c42ba5beb6a22f58cda3ab68","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/tested-artifacts.sha256":"769cf06b161a6b1355795b3b720f7500dd9f640987f19f6ac2223f39d439674a","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/e2e-build-identity.json":"3cb53f3c401f3a67e40af86fca5bf45bef75cd6d4695255cfccb7b41e793c8d9","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/ci-plan.log":"2249edb7c32b25a7fd133919b7777d834b418a79402057bd2ba2555ce1db778c","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/fallback.png":"ab8d536d2d543c4d4c736073c8ff9023c78a379a10526ad65cc9303ed378b2c2","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1440-identities-chromium/revoked.png":"9d33c9edefba43dfdcde914f49d14af65453ded9489a9cd2ff58051ebee5ba7d","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/fallback.png":"66a538e31bcdc513804504f7d721dea5fff3ac14f022bac3ff025df60ab1fb1d","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-360-identities-mobile-chrome/revoked.png":"b53ea5157bc314906e484794b5d1aa59eb97a0c67e92909cef909d973ce07ac1","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/fallback.png":"0fad1ca690f78b9902faa891252427ceaadffc334e9fb7fcef64c56912c464ab","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-768-identities-chromium/revoked.png":"6fb98896147d5fd97dc6e6100d0e3f5cfcf3293bdc2da7a608fd79b79b4f6872","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/fallback.png":"e69117982ad69c056253a7552ec598c2a1d9c32b9697f36e87fca83cea795ce4","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-desktop-light/plugins-ui-only-UI-only-1024-identities-chromium/revoked.png":"32ef86f17ba17c8169f597ee1f6ad4f9ecfc4d92f4e8d91e426647f45125b1dc","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/fallback.png":"506ecfbbc0639e8f6f6610d6a0215765b43f64051a8829a63ffce11c3fecd23a","/root/.cache/kdev-control/runs/6215-a-s5.sNjuWF/final-touch/r3-phone-light/plugins-mobile-ui-only-UI-only-390-identities-mobile-chrome/revoked.png":"506ecfbbc0639e8f6f6610d6a0215765b43f64051a8829a63ffce11c3fecd23a"}}
]
```
