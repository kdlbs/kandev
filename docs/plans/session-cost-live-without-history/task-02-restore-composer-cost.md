---
id: "02-restore-composer-cost"
title: "Restore live composer cost and refresh"
status: done
wave: 2
depends_on:
  - "01-verify-live-source"
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-IMPORT-005
acceptance_criteria:
  - AC-COSTS-USAGE-IMPORT-005.5
  - AC-COSTS-USAGE-IMPORT-005.7
  - AC-COSTS-USAGE-IMPORT-005.8
  - AC-COSTS-USAGE-IMPORT-005.9
  - AC-COSTS-USAGE-IMPORT-005.10
system_design:
  - ../../specs/costs/system-design/usage-history-import.md
---

# Task 02. Restore live composer cost and refresh

## Summary

Opt the Session Cost task action into the verified live source. With that context, calculate the current session's estimate through the existing toolbar coordinator. Use the existing retained path when the context is absent.

## Scope

- Keep the live path read-only with Collect statistics enabled or disabled. Reuse cost parsing, refresh and report state. Check model-group membership without updating retained checkpoints.
- Reuse the safe-attribution state when a transcript is ineligible. Update its English and Portuguese text to describe source eligibility without implying saved amounts are accessible.
- Keep independent background and import gates. Cover a queued import and existing collector checkpoint without allowing an import or collector report while the flag is off.
- Document which Host builds support live cost in the plugin README and [Usage History](../../public/usage-history.md).

## Out of scope

New UI surfaces, a Tokscale performance redesign, and release publication.

## Acceptance

- Opening cost details and refreshing returns live costs for the correct session with the flag off. The live action makes no retained read or write and exposes neither a denied transcript nor stale results after a scope change.
- Old Hosts still show the compatibility state if their retained path is unavailable. The supported flag-on path still displays saved costs and runs import as before.
- The packaged plugin shows the desktop and phone UI in both flag states. With the flag off, only the composer runs a source report.

## ASCII UI preview

UI-01 from the [plan](plan.md#ascii-ui-preview), with the same detail order and refresh on desktop and phone.

```text
Session cost                                        [Refresh]
Estimated cost                                          $0.24
Input  4,800   Output  620
```

An ineligible session uses the existing status area in place of amounts. Copy and amounts are illustrative. See AC-005.5 and AC-005.7 to .10.

## Verification

Start with `TestSessionUsageActionLiveWithoutHistory` in the plugin's action tests, including no Tokscale call or cached output on ineligible input. The existing unsupported and retained-action tests cover absence of the new context.

Set `PLUGIN_ROOT` to the #10 checkout. The draft's Go module and packer pins refer to the same core commit. The installed cases restart the fixture with `KANDEV_FEATURES_USAGE_HISTORY=false` for the flag-off scenarios because the regular E2E profile enables the flag. Keep the same packaged build for both flag states.

```bash
export KANDEV_HOST_ROOT="$(pwd)"
(cd "$PLUGIN_ROOT" && GOWORK=off make test vet check-format draft-sdk-check verify-package-host \
  SDK_BUILD_PREREQUISITE=draft-sdk-check KANDEV_PACK_ROOT="$KANDEV_HOST_ROOT")
export SESSION_COST_PACKAGE_PATH="$PLUGIN_ROOT/kandev-session-cost-0.8.0.tar.gz"
(cd apps && pnpm install --frozen-lockfile)
make build-web-e2e
make -C apps/backend build-kandev build-agentctl build-mock-agent e2e-plugin-package build-e2e-delivery-fixture build-e2e-send-now-fixture
(cd apps/web && NODE_OPTIONS="--import=\"$PWD/node_modules/tsx/dist/loader.mjs\"" TSX_TSCONFIG_PATH="$PWD/tsconfig.json" \
  KANDEV_SERVER_HOST=127.0.0.1 SESSION_COST_EXPECT_ACTION=1 SESSION_COST_EXPECT_LIVE_SOURCE=1 pnpm exec playwright test \
  --config "$PLUGIN_ROOT/test/host-action-smoke.playwright.config.mjs" \
  'host-action-smoke.spec.mjs|mobile-session-cost-action-smoke.spec.mjs|historical-import-smoke.spec.mjs' \
  --workers=1 --retries=0)
```

## Files and risks

- Plugin `manifest.yaml`, `server/plugin.go`, `server/responsive.go`, `server/tokscale_groups.go`, and `server/usage_action_scope_test.go`.
- Plugin `ui/bundle.js`, `test/bundle.test.mjs`, and the existing desktop and mobile session-cost action smoke specs.
- Cached report snapshots can outlive a session change. Verify the authenticated source on every action, including cache hits. Keep worker authorization independent of the live report coordinator.

## Results

- The package verifier initially accepted an archive whose old packer dropped the live source declaration. The draft now pins the SDK and packer to `ff924a26ffae`, and the verifier rejects archives that lose the declaration.
- Using the pinned SDK with `GOWORK=off`, the Go and UI tests, vet, format check, draft SDK check, and Linux amd64 packaging passed.
- `make verify-package SDK_BUILD_PREREQUISITE=draft-sdk-check` also verified the package for all five declared platform and architecture combinations using the pinned packer.
- The installed package passed both flag-off composer and refresh cases. With the flag on, the initial run passed five of six cases. The phone retention case returned a 503 after a Host restart and passed by itself on rerun.
- The installed tests used the rebuilt Host and mock agent. The run used `KANDEV_E2E_SKIP_FRESHNESS=1` for prebuilt ancillary fixtures that the Session Cost scenarios do not invoke. The test servers bound to loopback.
