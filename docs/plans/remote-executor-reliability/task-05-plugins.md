---
id: "05-plugins"
specification_version: 1
title: "Negotiate plugin journal retention"
status: done
wave: 3
depends_on: ["01-replay", "02-sprites"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-003
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-003.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 05: Negotiate plugin journal retention

## Summary

Extend the existing resource descriptor additively. Regenerate SDK bindings and use the in-tree fixture for compatible and legacy peers.

## In scope

Fixture plugin with a retained resource and an older descriptor without the capability. Extend executor_plugin_launch_test.go with TestRemoteContinuityPlugin and the scenarios below. Capture the failure before changing behavior.

Serialize shared agentctlInstanceRequest changes after Sprites. Follow the remote journal ownership ADR. Document descriptor version, resource ownership, root validation, lifetime, absence and mismatch in the plugin contracts and authoring guide. Regenerate both Go bindings with make proto and review the diff. No service changes are expected.

## Out of scope

Third-party plugin releases or mandatory SDK upgrades.

## Acceptance

- Only the opted-in matching resource reopens its scoped journal. Old peers continue with limited recovery.
- Reject unsafe paths and foreign identities. Treat unrecognized optional support as unavailable before launch.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agent/runtime/lifecycle/executor_plugin.go", "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go", "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_cleanup_recovery_test.go", "pluginsdk/proto/kandev/plugin/v1/plugin.proto", "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go", "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go", "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go", "docs/public/plugins-authoring.md", "docs/plans/plugins/PLUGIN-API.md", "docs/specs/executors/requirements/remote-executor-plugins.md", "docs/specs/executors/system-design/remote-executor-plugins.md", "docs/plans/plugins/GRPC-CONTRACT.md", "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go", "apps/backend/cmd/plugin-fixture/executor_provider.go", "pluginsdk/executor_provider.go", "pluginsdk/protocol_test.go", "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_recovery.go", "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_retained.go"], "scenarios": [{"id": "plugins-recovery", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-003.2"], "owner": "05-plugins", "setup": "Fixture plugin with a retained resource and an older descriptor without the capability", "action": "Reconnect each resource after helper replacement", "expected": "Only the opted-in matching resource reopens its scoped journal. Old peers continue with limited recovery", "check": "executor_plugin_launch_test.go / TestRemoteContinuityPlugin", "surfaces": []}, {"id": "plugins-failure", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-003.2"], "owner": "05-plugins", "setup": "Fixture plugin with a retained resource and an older descriptor without the capability", "action": "Return a traversal path, unknown version or conflicting resource identity", "expected": "Reject unsafe paths and foreign identities. Treat unrecognized optional support as unavailable before launch", "check": "executor_plugin_launch_test.go / TestRemoteContinuityPlugin", "surfaces": []}]}
```

## Verification

Run from the repository root. Use all scenario IDs as subcases. Confirm the named test actually ran and report any provider simulation separately from live evidence.

```bash
make -C apps/backend proto
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run 'TestRemoteContinuityPlugin|PluginRemote')
make -C pluginsdk test
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_plugin.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_plugin_cleanup_recovery_test.go`
- `pluginsdk/proto/kandev/plugin/v1/plugin.proto`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `pluginsdk/proto/kandev/plugin/v1/plugin.pb.go`
- `pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go`
- `docs/public/plugins-authoring.md`
- `docs/plans/plugins/PLUGIN-API.md`
- `docs/specs/executors/requirements/remote-executor-plugins.md`
- `docs/specs/executors/system-design/remote-executor-plugins.md`

## Dependencies

01-replay, 02-sprites.

## Risks

An optional field can overstate trust. Capture negotiated versions and an exact resource lookup without secrets.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding.

- Rechecked the focused lifecycle, journal, instance, process and plugin fixture suites after the UI scope correction. The plugin SDK race tests and vet passed. Live host shutdown evidence is specific to Sprites.

- Rechecked the focused recovery tests after merging the updated journal and plugin schema from main. The plugin SDK race tests and vet passed with regenerated bindings. Provider fixtures do not establish unattended reliability.


- Added the additive `ExecutorJournalStorage` capability (`version`, `root`, `resource_identity`, `lifetime`) to the plugin proto, generated Go bindings, `pluginsdk.ExecutorProvider`, and the in-tree plugin fixture. Implemented strict validation, legacy limited behavior, version recognition, resource binding checks and recovery rejection in `executor_plugin_journal.go`, `executor_plugin.go`, `executor_plugin_recovery.go`, and `executor_plugin_retained.go`.
- Scenario verification: `TestRemoteContinuityPlugin` passed `plugins-recovery` and `plugins-failure`, covering opted-in resource reattach, legacy descriptors, traversal/relative/workspace roots, unknown versions, conflicting resource identity and missing required bindings.
- Verification: `make -C pluginsdk test` passed (race-enabled SDK and compatibility tests); `go test -trimpath -tags fts5 ./cmd/plugin-fixture/...` passed; specification/docs validation passed.
- Documentation updates: `docs/public/plugins-authoring.md`, `docs/plans/plugins/PLUGIN-API.md`, `docs/plans/plugins/GRPC-CONTRACT.md`, and the remote executor plugin requirement/design documents.
- Evidence boundary: real packaged-plugin host-restart evidence is blocked in Task 08; the live fixture prerequisite is missing in this environment.

```json
[{"id":"plugins-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"e3d6192a9cf36dd388d3523b11e9fa7dd115a8604dc8290ca1523ba04632337c","observed":"Fixture passed plugins-recovery: fresh plugin owner initialization is explicit and reconnect reopens the recorded retained journal once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go":"22470718c5a2adb85b87f992354a5cb6bea7530d6f9fd38733838adbbf66e5f8"},"verdict":"pass"},{"id":"plugins-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"e3d6192a9cf36dd388d3523b11e9fa7dd115a8604dc8290ca1523ba04632337c","observed":"Plugin fixture passed plugins-failure: traversal, unknown version, conflicting identity and missing binding rejected before launch/recovery.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go":"b61e1da35d49ea419730b64dfd5e2d1741e64b30142c476371cf3074ed7c2953"},"verdict":"pass"},{"id":"plugins-recovery","attempt":2,"revision":"bdcff2793096-dirty","digest":"a1ee7e5db8093cdbd7c213eb0dc2a366ea55d9e4a50b51a8e8b35355088940d4","observed":"Fixture passed plugins-recovery: fresh plugin owner initialization is explicit and reconnect reopens the recorded retained journal once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go":"22470718c5a2adb85b87f992354a5cb6bea7530d6f9fd38733838adbbf66e5f8"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"plugins-failure","attempt":2,"revision":"bdcff2793096-dirty","digest":"a1ee7e5db8093cdbd7c213eb0dc2a366ea55d9e4a50b51a8e8b35355088940d4","observed":"Plugin fixture passed plugins-failure: traversal, unknown version, conflicting identity and missing binding rejected before launch/recovery.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go":"b61e1da35d49ea419730b64dfd5e2d1741e64b30142c476371cf3074ed7c2953"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"plugins-recovery","attempt":3,"revision":"1ae6de9da03b-dirty","digest":"b67261affb761cd5d60e6663cbd22ffcf93417591b73ab247203b74fa18a1920","observed":"Fixture passed plugins-recovery: fresh plugin owner initialization is explicit and reconnect reopens the recorded retained journal once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go":"22470718c5a2adb85b87f992354a5cb6bea7530d6f9fd38733838adbbf66e5f8"},"verdict":"pass","resolution":"Repeated the focused lifecycle, journal, process and plugin checks after the scope and recovery changes."},{"id":"plugins-failure","attempt":3,"revision":"1ae6de9da03b-dirty","digest":"b67261affb761cd5d60e6663cbd22ffcf93417591b73ab247203b74fa18a1920","observed":"Plugin fixture passed plugins-failure: traversal, unknown version, conflicting identity and missing binding rejected before launch/recovery.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go":"b61e1da35d49ea419730b64dfd5e2d1741e64b30142c476371cf3074ed7c2953"},"verdict":"pass","resolution":"Repeated the focused lifecycle, journal, process and plugin checks after the scope and recovery changes."},{"id":"plugins-recovery","attempt":4,"revision":"182f31731366-dirty","digest":"f89d206f666c2e44f768214c87d5d6e2ddf20675d0dce726a8680cf04225c761","observed":"Fixture passed plugins-recovery: fresh plugin owner initialization is explicit and reconnect reopens the recorded retained journal once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go":"22470718c5a2adb85b87f992354a5cb6bea7530d6f9fd38733838adbbf66e5f8"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."},{"id":"plugins-failure","attempt":4,"revision":"182f31731366-dirty","digest":"f89d206f666c2e44f768214c87d5d6e2ddf20675d0dce726a8680cf04225c761","observed":"Plugin fixture passed plugins-failure: traversal, unknown version, conflicting identity and missing binding rejected before launch/recovery.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go":"b61e1da35d49ea419730b64dfd5e2d1741e64b30142c476371cf3074ed7c2953"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."},{"id":"plugins-recovery","attempt":5,"revision":"182f31731366-dirty","digest":"a771b16b9cb381e02683268e288dc6c4777d80429b7bc461eeb865e4ecd66c16","observed":"Fixture passed plugins-recovery: fresh plugin owner initialization is explicit and reconnect reopens the recorded retained journal once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go":"22470718c5a2adb85b87f992354a5cb6bea7530d6f9fd38733838adbbf66e5f8"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."},{"id":"plugins-failure","attempt":5,"revision":"182f31731366-dirty","digest":"a771b16b9cb381e02683268e288dc6c4777d80429b7bc461eeb865e4ecd66c16","observed":"Plugin fixture passed plugins-failure: traversal, unknown version, conflicting identity and missing binding rejected before launch/recovery.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go":"b61e1da35d49ea419730b64dfd5e2d1741e64b30142c476371cf3074ed7c2953"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."},{"id":"plugins-recovery","attempt":6,"revision":"182f31731366-dirty","digest":"2d37017e97296465cde999264a1bcea8b8690dee1ee62d4ee3e199ddeef4e568","observed":"Fixture passed plugins-recovery: fresh plugin owner initialization is explicit and reconnect reopens the recorded retained journal once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go":"22470718c5a2adb85b87f992354a5cb6bea7530d6f9fd38733838adbbf66e5f8"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."},{"id":"plugins-failure","attempt":6,"revision":"182f31731366-dirty","digest":"2d37017e97296465cde999264a1bcea8b8690dee1ee62d4ee3e199ddeef4e568","observed":"Plugin fixture passed plugins-failure: traversal, unknown version, conflicting identity and missing binding rejected before launch/recovery.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go":"b61e1da35d49ea419730b64dfd5e2d1741e64b30142c476371cf3074ed7c2953"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."},{"id":"plugins-recovery","attempt":7,"revision":"182f31731366-dirty","digest":"a9d40d692d0b55dbde98a44dac3774b39dc7071c598abdb2b2e159e3a72c8efe","observed":"Fixture passed plugins-recovery: fresh plugin owner initialization is explicit and reconnect reopens the recorded retained journal once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_plugin_test.go":"22470718c5a2adb85b87f992354a5cb6bea7530d6f9fd38733838adbbf66e5f8"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."},{"id":"plugins-failure","attempt":7,"revision":"182f31731366-dirty","digest":"a9d40d692d0b55dbde98a44dac3774b39dc7071c598abdb2b2e159e3a72c8efe","observed":"Plugin fixture passed plugins-failure: traversal, unknown version, conflicting identity and missing binding rejected before launch/recovery.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_plugin_launch_test.go":"6ef98d42d8ad1cc6dde78c2a25f1ca302f9fba43500e6edf9e8bc0d5d3b21a81","apps/backend/internal/agent/runtime/lifecycle/executor_plugin_journal.go":"b61e1da35d49ea419730b64dfd5e2d1741e64b30142c476371cf3074ed7c2953"},"verdict":"pass","resolution":"The remote plugin continuity fixtures passed after retained attachment started rechecking the descriptor's journal binding."}]
```
