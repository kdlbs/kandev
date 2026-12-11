---
id: "02-restore-composer-cost"
title: "Restore live composer cost and refresh"
status: in_progress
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

Set `PLUGIN_ROOT` to the #10 checkout. Before SDK publication, link the core SDK with a temporary Go workspace. The installed-Host cases restart the fixture with `KANDEV_FEATURES_USAGE_HISTORY=false` for the flag-off scenarios because the regular E2E profile enables the flag. Keep the same packaged build for both flag states.

```bash
export KANDEV_HOST_ROOT="$(pwd)"
session_cost_workspace="$(mktemp -d)"
trap 'rm -rf -- "$session_cost_workspace"' EXIT
export GOWORK="$session_cost_workspace/go.work"
go work init "$PLUGIN_ROOT" "$KANDEV_HOST_ROOT/pluginsdk"
go work edit -go=1.26.0
(cd "$PLUGIN_ROOT" && make test vet check-format sdk-check)
mkdir -p "$session_cost_workspace/stage/server"
cp "$PLUGIN_ROOT/manifest.yaml" "$session_cost_workspace/stage/"
cp -r "$PLUGIN_ROOT/ui" "$session_cost_workspace/stage/"
(cd "$PLUGIN_ROOT" && go build -trimpath -o "$session_cost_workspace/stage/server/plugin-$(go env GOOS)-$(go env GOARCH)$(go env GOEXE)" ./server)
unset GOWORK
export SESSION_COST_PACKAGE_PATH="$session_cost_workspace/kandev-session-cost-0.8.0.tar.gz"
(cd apps/backend && go run ./cmd/plugin-pack -dir "$session_cost_workspace/stage" -out "$SESSION_COST_PACKAGE_PATH" -platform-only)
(cd apps && pnpm install --frozen-lockfile)
make build-web-e2e
make -C apps/backend build-kandev build-agentctl build-mock-agent e2e-plugin-package build-e2e-delivery-fixture build-e2e-send-now-fixture
(cd apps/web && NODE_OPTIONS="--import=\"$PWD/node_modules/tsx/dist/loader.mjs\"" TSX_TSCONFIG_PATH="$PWD/tsconfig.json" \
  SESSION_COST_EXPECT_ACTION=1 SESSION_COST_EXPECT_LIVE_SOURCE=1 pnpm exec playwright test \
  --config "$PLUGIN_ROOT/test/host-action-smoke.playwright.config.mjs" \
  'host-action-smoke.spec.mjs|mobile-session-cost-action-smoke.spec.mjs|historical-import-smoke.spec.mjs' \
  --workers=1 --retries=0)
```

## Files and risks

- Plugin `manifest.yaml`, `server/plugin.go`, `server/responsive.go`, `server/tokscale_groups.go`, and `server/usage_action_scope_test.go`.
- Plugin `ui/bundle.js`, `test/bundle.test.mjs`, and the existing desktop and mobile session-cost action smoke specs.
- Cached report snapshots can outlive a session change. Verify the authenticated source on every action, including cache hits. Keep worker authorization independent of the live report coordinator.

## Results

Pending.
