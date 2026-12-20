---
id: "01-host-ranges"
specification_version: 1
title: "Serve approved file ranges"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-FILE-VIEWERS-002
acceptance_criteria:
  - AC-PLUGINS-FILE-VIEWERS-002.6
  - AC-PLUGINS-FILE-VIEWERS-002.7
  - AC-PLUGINS-FILE-VIEWERS-002.8
system_design:
  - ../../specs/plugins/system-design/file-viewers.md
---

# Serve approved file ranges

## Summary

Extend the existing host PR with the generic reader in the
[range contract](../../specs/plugins/system-design/file-viewers.md#on-demand-ranges).
Prove bounded I/O and revocation before the plugin depends on it.

## In scope

1. Bind the mode to the selected execution, opened descriptor and owner.
   Extend agentctl, its client, backend adapter, grants and routes together.
   Implement activation, range reads and cleanup. Keep legacy redemption single-use.
2. Carry manifest mode through boot and live registration. Extend the public
   SDK and consumer tests. Mount after consent, before any range transfer.
   Preserve policy monitoring and join caller and preview cancellation.
   Add a range viewer to `additionalConsumers` in `pack-candidate.test.mjs`.
   Keep the existing consumer to check backward compatibility.
3. Localize range failures in every supported locale. Update the authoring
   guide, manifest reference, user docs and PLUGIN-API with the implemented
   reader, limits, compatibility and cleanup.

## Out of scope

CSV parsing, STL changes, publishing an SDK, changing the editor limit or
granting general file access.

## Acceptance

- Prove two nonadjacent reads of one revision return only the selected bytes.
- Prove consent applies once per generation and revocation stops a live read.
- Preserve whole-file compatibility. A missing range acknowledgement must
  never cause a whole-file request.

## ASCII UI preview

[UI-02](plan.md#ui-02-progress-totals-and-recovery) for .7 and .8.
Use the same existing host recovery region on desktop and phone.

```text
Preview unavailable. [Retry preview]
This file exceeds the 1 GiB preview limit.
```

Retry starts fresh admission. Keep external consent in the host dialog.
Task 02 verifies both layouts.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/use-file-rename-promotion.test.tsx",
    "apps/backend/internal/system/database/stats_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/shell_snapshot_storage_test.go",
    "apps/web/components/task/tablet-file-admission.test.tsx",
    "apps/web/lib/plugins/host.ts",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/manifest/file_viewers.go",
    "apps/backend/internal/plugins/manifest/file_viewers_test.go",
    "apps/backend/internal/plugins/handlers.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/file_preview_handlers.go",
    "apps/backend/internal/plugins/file_preview_handlers_test.go",
    "apps/backend/internal/plugins/file_preview_grants.go",
    "apps/backend/internal/plugins/file_preview_grants_test.go",
    "apps/backend/internal/plugins/file_preview_source.go",
    "apps/backend/internal/plugins/file_preview_policy.go",
    "apps/backend/internal/plugins/file_preview_security_test.go",
    "apps/backend/internal/backendapp/plugin_file_preview.go",
    "apps/backend/internal/backendapp/plugin_file_preview_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/webapp/payload.go",
    "apps/backend/internal/webapp/payload_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_file_preview.go",
    "apps/backend/internal/agent/runtime/agentctl/client_file_preview_test.go",
    "apps/backend/internal/agentctl/types/file_preview.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/api/file_preview.go",
    "apps/backend/internal/agentctl/server/api/file_preview_test.go",
    "apps/backend/internal/agentctl/server/process/file_preview.go",
    "apps/backend/internal/agentctl/server/process/file_preview_test.go",
    "apps/backend/internal/agentctl/server/process/file_preview_pool.go",
    "apps/backend/internal/agentctl/server/process/file_preview_pool_test.go",
    "apps/backend/internal/agentctl/server/process/manager_file_preview.go",
    "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go",
    "apps/web/lib/plugins/file-preview-client.ts",
    "apps/web/lib/plugins/file-preview-client.test.ts",
    "apps/web/lib/types/plugins.ts",
    "apps/web/lib/plugins/types.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/registry-file-viewers.test.ts",
    "apps/web/lib/plugins/active-plugin.ts",
    "apps/web/lib/plugins/active-plugin.test.ts",
    "apps/web/lib/plugins/file-viewer-selection.ts",
    "apps/web/lib/plugins/file-viewer-selection.test.ts",
    "apps/web/hooks/use-plugin-file-preview.ts",
    "apps/web/hooks/use-plugin-file-preview.test.tsx",
    "apps/web/components/task/plugin-file-preview.tsx",
    "apps/web/components/task/plugin-file-preview.test.tsx",
    "apps/web/components/task/file-browser-actions.test.ts",
    "apps/web/components/task/task-center-panel-restoration.test.ts",
    "apps/web/hooks/use-file-editors.open-action.test.tsx",
    "apps/web/src/boot-payload.ts",
    "apps/web/src/boot-payload.test.ts",
    "apps/web/src/locales/en/plugins.json",
    "apps/web/src/locales/fr/plugins.json",
    "apps/web/src/locales/ja/plugins.json",
    "apps/web/src/locales/ko/plugins.json",
    "apps/web/src/locales/pseudo/plugins.json",
    "apps/web/src/locales/pt-pt/plugins.json",
    "apps/web/src/locales/zh-cn/plugins.json",
    "apps/web/src/locales/zh-hk/plugins.json",
    "apps/web/src/locales/zh-tw/plugins.json",
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/packages/plugin-sdk/test/packed-consumer.node.mjs",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "docs/decisions/2026-12-20-file-viewer-range-reads.md",
    ".changelog/pr-6002.json",
    "docs/public/plugins-authoring.md",
    "docs/public/plugins-manifest.md",
    "docs/public/plugins.md",
    "docs/plans/plugins/PLUGIN-API.md"
  ],
  "scenarios": [
    {
      "owner": "01-host-ranges",
      "surfaces": [],
      "id": "access",
      "risk": "high",
      "cadence": "early",
      "ac": [
        "AC-PLUGINS-FILE-VIEWERS-002.6",
        "AC-PLUGINS-FILE-VIEWERS-002.7"
      ],
      "setup": "Prepare an external sparse file and a whole-file viewer under Ask.",
      "action": "Attempt reads before and after consent. Replay approval, change user, replace the target, revoke policy during a read and advance time.",
      "expected": "Only the authorized generation reads bounded slices. No success marker after mutation. No leaked slot, descriptor or replay.",
      "check": "Go preview handler, grant, execution and pool tests including the race run. Inspect counting reader output."
    },
    {
      "owner": "01-host-ranges",
      "surfaces": [],
      "id": "framing",
      "ac": [
        "AC-PLUGINS-FILE-VIEWERS-002.6",
        "AC-PLUGINS-FILE-VIEWERS-002.8"
      ],
      "setup": "Use an older executor, a short stream and a range-capable executor.",
      "action": "Request nonadjacent sections and invalid bounds. Remove the trailer or marker and change execution.",
      "expected": "Only exact sections with valid framing resolve. No full transfer on range failure. Legacy reads remain single-use.",
      "check": "Run agentctl HTTP and client tests plus file-preview-client.test.ts."
    },
    {
      "owner": "01-host-ranges",
      "surfaces": [],
      "id": "mount",
      "ac": [
        "AC-PLUGINS-FILE-VIEWERS-002.6",
        "AC-PLUGINS-FILE-VIEWERS-002.7",
        "AC-PLUGINS-FILE-VIEWERS-002.8"
      ],
      "setup": "Load boot and live manifests for range and whole-file viewers.",
      "action": "Register each mode, mismatch a declaration, dismiss or accept a prompt, switch selections and unmount.",
      "expected": "Only matching viewers mount. Range admission allocates no full buffer. Cancellation stops reads and releases the owner.",
      "check": "Run SDK packed consumer, boot, registry, hook and component suites. Check types and author docs."
    }
  ]
}
```

## Verification

Run the access checks first from the host root. Use a sparse file at the
limit. Count actual bytes from a high offset using a counting ReaderAt.
Exercise negative, missing, fractional, overflowing and past-end values.
Reject a 256 KiB plus one request and a source over 1 GiB. Keep old 64 MiB
and single-use cases. Test a stalled read during policy revocation and
replacement between reads. No consumer may accept an incomplete response.
Use the Node version from `scripts/pluginsdk/pack-config.json`. The packed
consumer command selects the required npm version for that check only.

```bash
set -eu
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'FilePreview|FileViewer' ./internal/agentctl/server/process ./internal/agentctl/server/api ./internal/agent/runtime/agentctl ./internal/backendapp ./internal/plugins ./internal/plugins/manifest ./internal/webapp)
(cd apps/backend && go test -trimpath -race -tags fts5 -count=1 -run FilePreview ./internal/agentctl/server/process ./internal/plugins)
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kdlbs/plugin-sdk typecheck && pnpm --filter @kdlbs/plugin-sdk test)
npm exec --yes --package="npm@$(node -p "require('./scripts/pluginsdk/pack-config.json').npm")" -- node --test scripts/pluginsdk/pack-candidate.test.mjs
(cd apps && pnpm --filter @kandev/web test hooks/use-file-rename-promotion.test.tsx lib/plugins/host.test.ts components/task/tablet-file-admission.test.tsx src/boot-payload.test.ts lib/plugins/active-plugin.test.ts lib/plugins/registry-file-viewers.test.ts lib/plugins/file-preview-client.test.ts hooks/use-plugin-file-preview.test.tsx components/task/plugin-file-preview.test.tsx lib/plugins/file-viewer-selection.test.ts components/task/file-browser-actions.test.ts components/task/task-center-panel-restoration.test.ts hooks/use-file-editors.open-action.test.tsx)
(cd apps && pnpm --filter @kandev/web typecheck)
node --test scripts/validate-public-docs.test.mjs scripts/generic-plugin-host-boundary.test.mjs
node scripts/validate-public-docs.mjs
git grep -nE '64 MiB|readBytes|readRange' -- docs/public/plugins*.md docs/plans/plugins/PLUGIN-API.md
git diff --check
```

Inspect the search results for any blanket 64 MiB claim. Record the first
failure and passing checks. Include new test files in the manifest and
commands. The host fixture and real package run together in Task 02.

### CI regression checks

The upstream database test installs its health probe before the scan. The
shell storage test counts completed batches separately from expired batches.
Run both checks after updating the host branch.

```sh
(cd apps/backend && go test -trimpath -tags fts5 -race -count=50 -run '^TestStatsDoesNotTagOldMetadataWithNewGeneration$' ./internal/system/database)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/system/database)
(cd apps/backend && go test -trimpath -tags fts5 -race -covermode=atomic -count=3 -run '^TestShellSnapshotDurableStorage$' ./internal/agentctl/server/adapter/transport/acp)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/file_preview.go`, pool and manager
- `apps/backend/internal/agentctl/server/api/file_preview.go`, client and routes
- `apps/backend/internal/backendapp/plugin_file_preview.go`, payload and helpers
- `apps/backend/internal/plugins/file_preview_grants.go`, handlers and manifest
- `apps/packages/plugin-sdk/src/index.ts`, web registry, preview client, hook and component

## Dependencies

None. Use the existing PR branch. Confirm the remote head before pushing.

## Risks

A legacy executor can ignore unknown request fields. Require explicit range
support. Test failure and cancellation during the last chunk before marking
a read complete. Check that expiry does not leak descriptors or transfer slots.

## Parallelism

Sequential.

## Inputs

Use the links above, existing file preview tests and the whole-file fixture.

## Results

```json
[
  {
    "id": "access",
    "attempt": 1,
    "revision": "0904f3926e44691f883127288c0fc8df915e0ee2",
    "digest": "0efda423758f5562b158d46a3b97502920edb8c1c2ca7ea151665e69dd5ed360",
    "observed": "The approval endpoint rejected replay. Revocation canceled an active read. The renewed handle survived the initial deadline and expired after five idle minutes. Focused race tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rgo3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rexpire.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rgo3.txt": "86af6050a978c19f51ad2125240ce27b1d3014317bf8ece3ecf985228b68d564",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rexpire.txt": "ff4203bf807a68fcb7474904ff536e2c76e1f1453cf59daeb2b0da4aebc91f85"
    },
    "verdict": "pass"
  },
  {
    "id": "framing",
    "attempt": 1,
    "revision": "0904f3926e44691f883127288c0fc8df915e0ee2",
    "digest": "0efda423758f5562b158d46a3b97502920edb8c1c2ca7ea151665e69dd5ed360",
    "observed": "The initial 1 GiB admission failed with 413. The range route returned yz and bc from opposite ends of the sparse fixture. It rejected invalid offsets and a changed file. A legacy executor caused cancellation.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rred.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rgo3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rred.txt": "5e777e1f37e7eeaec1389d6970f2908182adad0aec69f1bb364bf779be913031",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rgo3.txt": "86af6050a978c19f51ad2125240ce27b1d3014317bf8ece3ecf985228b68d564"
    },
    "verdict": "pass"
  },
  {
    "id": "mount",
    "attempt": 1,
    "revision": "0904f3926e44691f883127288c0fc8df915e0ee2",
    "digest": "0efda423758f5562b158d46a3b97502920edb8c1c2ca7ea151665e69dd5ed360",
    "observed": "The registry initially accepted a mismatch. All 77 web tests now pass, including no eager read and failure cleanup. The packed consumer compiled in NodeNext and Bundler modes. Public documentation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/wred.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rweb.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rweb3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rdocs.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ri18n.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/wred.txt": "37499b24d2b9e408ffcca08bb7dea8f50bf90d9db6490d80dd39508ea27ccc4a",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rweb.txt": "c88859cf3b24ab199e79a2000344b1fa8c6e4e0f628dbc8a8efcdaf809a8efdb",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rweb3.txt": "ad6aeb54d5d3e4483584ff1d21bd75ea8305b93f0357463389a42d2acb172ce9",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rdocs.txt": "287e0bca9af281dc2df85680905bc3fab76a23fdbd49a8ad0df3a99b917bb799",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ri18n.txt": "401bc9059ba6c0423d31986ffd903c62f44c1adcf9d5bf5dcad4b6a356a5b05c"
    },
    "verdict": "pass"
  },
  {
    "id": "access",
    "attempt": 2,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "9e806f041881eb7d208c23f841514d7298a7923e628b11e89c966ef634ed4322",
    "observed": "The backend tests and race checks passed after the base update. Approval, revocation, replay and expiry checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/backend.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/backend.txt": "f83bff66ff2f3544b7406406c298c7522af5b13d64c2c0cdd30a82e1dddbf789"
    },
    "verdict": "pass",
    "resolution": "Updated main and repeated verification with delayed viewer startup and stale restoration guards."
  },
  {
    "id": "framing",
    "attempt": 2,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "9e806f041881eb7d208c23f841514d7298a7923e628b11e89c966ef634ed4322",
    "observed": "The range tests passed for nonadjacent reads, invalid offsets, incomplete responses and executor replacement. The browser client tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/backend.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/web2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/backend.txt": "f83bff66ff2f3544b7406406c298c7522af5b13d64c2c0cdd30a82e1dddbf789",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/web2.txt": "a248ec1fbed516d37220704d0c4c9ee0284fe8f9ca241df3cc33734675390c49"
    },
    "verdict": "pass",
    "resolution": "Updated main and repeated verification with delayed viewer startup and stale restoration guards."
  },
  {
    "id": "mount",
    "attempt": 2,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "9e806f041881eb7d208c23f841514d7298a7923e628b11e89c966ef634ed4322",
    "observed": "All 113 web tests passed. Matching viewers can finish startup before tab restoration. Old reads cannot overwrite a later visit or a replacement buffer. The SDK package tests, type checks, lint and documentation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/red.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/web2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/sdk.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/lint2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/docs.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/red.txt": "e51415dfb138eb71101f49be99f92a9e1a10eabb840b3bcda0a975fafdf9e9db",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/web2.txt": "a248ec1fbed516d37220704d0c4c9ee0284fe8f9ca241df3cc33734675390c49",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/sdk.txt": "6e0f35245d49c89dd3ca7bc4c3b15ba2f9c1907b043a65acec674c562dba48eb",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/lint2.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/docs.txt": "4a51a570c5af548da1718480f230f5eb034b0e80b1eaacf90fae754477a745e8"
    },
    "verdict": "pass",
    "resolution": "Updated main and repeated verification with delayed viewer startup and stale restoration guards."
  },
  {
    "id": "access",
    "attempt": 3,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "49ba13066b2e712f8c28a9f6d5b8c224f7b739ca072209eeee26fbccd40a1c05",
    "observed": "The backend tests and race checks passed after the base update. Approval, revocation, replay and expiry checks passed. The database test race reproduced before the change. Fifty runs and the full database package passed after it. The unchanged shell snapshot test passed three times with race detection and coverage.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/backend.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/stats-pre.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/regressions.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/golint.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/backend.txt": "f83bff66ff2f3544b7406406c298c7522af5b13d64c2c0cdd30a82e1dddbf789",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/stats-pre.txt": "f5e94a5ac04c5f1d134d652ced57cb70ac552042368d95a97c856c8c34f542fc",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/regressions.txt": "34879c8b53c729d4f4767289e11f93fb5f62f8489dd0adde6a679173ca643482",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/golint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests."
  },
  {
    "id": "framing",
    "attempt": 3,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "49ba13066b2e712f8c28a9f6d5b8c224f7b739ca072209eeee26fbccd40a1c05",
    "observed": "The range tests passed for nonadjacent reads, invalid offsets, incomplete responses and executor replacement. The browser client tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/backend.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/web3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/backend.txt": "f83bff66ff2f3544b7406406c298c7522af5b13d64c2c0cdd30a82e1dddbf789",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/web3.txt": "70ad71a9190dad897bb5adf4925a5b715be76f1ca04da63668a47dd5f4d36cb8"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests."
  },
  {
    "id": "mount",
    "attempt": 3,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "49ba13066b2e712f8c28a9f6d5b8c224f7b739ca072209eeee26fbccd40a1c05",
    "observed": "All 121 web tests passed. Matching viewers can finish startup before tab restoration. Old reads cannot overwrite a later visit or a replacement buffer. The SDK package tests, type checks, lint and documentation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/web3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/sdk.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/lint3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/docs.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red.txt": "729b9145ddaf23b1f26405b2b788fc73dc99df8145149f1150b8fc42634c7b96",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/rename-red2.txt": "3afcc821ef185de66766e07be6fa746f1eaa778a17249fa040998bdc7cebacf9",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/web3.txt": "70ad71a9190dad897bb5adf4925a5b715be76f1ca04da63668a47dd5f4d36cb8",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/sdk.txt": "6e0f35245d49c89dd3ca7bc4c3b15ba2f9c1907b043a65acec674c562dba48eb",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/lint3.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/docs.txt": "4a51a570c5af548da1718480f230f5eb034b0e80b1eaacf90fae754477a745e8"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests."
  },
  {
    "id": "access",
    "attempt": 4,
    "revision": "b14081d03d5ba96e04794db162adc681e0e63060",
    "digest": "d1939ed410ec583df374e3a9cd83aa1c327c2afcf8c78e98bf7c3684f899338e",
    "observed": "The backend tests and race checks passed after the base update. Approval, revocation, replay and expiry checks passed. The upstream database test passed 50 runs and the full package passed with race detection. The upstream shell snapshot test passed three times with race detection and coverage.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/backend4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/regressions4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/backend4.txt": "e4c389241bb3600be7f2c4cab904edfc90544e98f0c2aa10c6a09770ce45b98c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/regressions4.txt": "c738cb1ae47676ed3a2e37504c78695d8982f2f1940ae15a231c4dbe70a02ce9"
    },
    "verdict": "pass",
    "resolution": "Retained the upstream database and shell snapshot test fixes. Rechecked the merged host and installed viewer."
  },
  {
    "id": "framing",
    "attempt": 4,
    "revision": "b14081d03d5ba96e04794db162adc681e0e63060",
    "digest": "d1939ed410ec583df374e3a9cd83aa1c327c2afcf8c78e98bf7c3684f899338e",
    "observed": "The range tests passed for nonadjacent reads, invalid offsets, incomplete responses and executor replacement. The browser client tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/backend4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/web4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/backend4.txt": "e4c389241bb3600be7f2c4cab904edfc90544e98f0c2aa10c6a09770ce45b98c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/web4.txt": "bfdaaef7ddc4c59ac6f4659c3dcc42aa249b670c52a4080962076ab62479ada0"
    },
    "verdict": "pass",
    "resolution": "Retained the upstream database and shell snapshot test fixes. Rechecked the merged host and installed viewer."
  },
  {
    "id": "mount",
    "attempt": 4,
    "revision": "b14081d03d5ba96e04794db162adc681e0e63060",
    "digest": "d1939ed410ec583df374e3a9cd83aa1c327c2afcf8c78e98bf7c3684f899338e",
    "observed": "All 121 web tests passed. Matching viewers can finish startup before tab restoration. Old reads cannot overwrite a later visit or a replacement buffer. The SDK package tests, type checks, lint and documentation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/web4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/sdk4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/lint4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/docs4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/web4.txt": "bfdaaef7ddc4c59ac6f4659c3dcc42aa249b670c52a4080962076ab62479ada0",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/sdk4.txt": "a3580bb8168881c8f42c3280410f4bb5a4fe4fde3b68552bb47751b68eff1f9f",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/lint4.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/docs4.txt": "3ee86c1930efac12e428014f34ca972134216d5cb9f93fdadbeb5de6c88c8782"
    },
    "verdict": "pass",
    "resolution": "Retained the upstream database and shell snapshot test fixes. Rechecked the merged host and installed viewer."
  }
]
```
