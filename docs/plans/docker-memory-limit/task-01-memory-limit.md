---
id: "01-memory-limit"
specification_version: 1
title: "Add the Docker memory limit"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-STORAGE-001
acceptance_criteria:
  - AC-EXECUTORS-STORAGE-001.3
  - AC-EXECUTORS-STORAGE-001.4
  - AC-EXECUTORS-STORAGE-001.8
  - AC-EXECUTORS-STORAGE-001.9
  - AC-EXECUTORS-STORAGE-001.10
system_design:
  - ../../specs/executors/system-design/docker-storage-bounds.md
---


# Task 01: Add the Docker memory limit

## Summary

Let a Docker profile replace the agent definition's memory limit for new
containers. Carry the setting from the profile editor to the container request.

## In scope

- Backend key, parsing, authority and container request.
- Form state, serializer, card, copy in all locales, and the public reference.
- Field validation that blocks saving, and default and example hints.
- The test gaps listed in the [plan](plan.md#technical-approach).

## Out of scope

- CPU, swap, running containers, other executors and internal renames.

## Acceptance

- `10g` gives new Local Docker and Remote Docker containers 10 GiB; blank keeps the
  agent limit; an invalid value fails the launch and names `docker_memory_limit`.
- A task cannot supply or override the value.
- Both profile editors save, reload, reset and clear the field on desktop and phone.

## ASCII UI preview

UI-01 and UI-02 from the [plan](plan.md#ascii-ui-preview)
(AC-EXECUTORS-STORAGE-001.8, 001.10):

```text
Memory limit   [ lots          ]
               Enter a size such as 10g.
               Fix the container limits to save.  [Reset] [Save: disabled]
```

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/container.go","apps/backend/internal/agent/runtime/lifecycle/docker_launch.go","apps/backend/internal/agent/runtime/lifecycle/executor_backend.go","apps/backend/internal/agent/runtime/lifecycle/container_storage_bounds_test.go","apps/backend/internal/orchestrator/executor/executor_state.go","apps/backend/internal/orchestrator/executor/executor_state_docker_storage_test.go","apps/web/components/settings/plugin-executor-credentials.ts","apps/web/components/settings/profile-edit/docker-storage-limits-card.tsx","apps/web/components/settings/profile-edit/docker-storage-validation.ts","apps/web/components/settings/profile-edit/docker-storage-validation.test.ts","apps/web/components/settings/profile-edit/profile-edit-form-helpers.ts","apps/web/components/settings/profile-edit/profile-edit-form-helpers.test.ts","apps/web/components/settings/profile-edit/profile-runtime-sections.tsx","apps/web/components/settings/profile-edit/serialize-executor-config.ts","apps/web/components/settings/profile-edit/serialize-executor-config.test.ts","apps/web/components/settings/profile-edit/use-docker-storage-form-state.ts","apps/web/components/settings/profile-edit/use-llm-proxy-bindings-state.test.tsx","apps/web/components/settings/profile-edit/executor-profile-reset.test.tsx","apps/web/e2e/tests/settings/docker-storage-limits.spec.ts","apps/web/e2e/tests/settings/mobile-docker-storage-limits.spec.ts","apps/web/e2e/tests/settings/docker-storage-limits-helpers.ts","apps/web/src/locales/en/executors.json","apps/web/src/locales/fr/executors.json","apps/web/src/locales/ja/executors.json","apps/web/src/locales/ko/executors.json","apps/web/src/locales/pseudo/executors.json","apps/web/src/locales/pt-pt/executors.json","apps/web/src/locales/zh-cn/executors.json","apps/web/src/locales/zh-hk/executors.json","apps/web/src/locales/zh-tw/executors.json","docs/public/executors.md"],"scenarios":[{"id":"launch-limit","ac":["AC-EXECUTORS-STORAGE-001.4","AC-EXECUTORS-STORAGE-001.9"],"owner":"01-memory-limit","setup":"Local Docker and Remote Docker launch metadata","action":"build container requests with 10g, blank, invalid, zero and negative values, and with a task-supplied value","expected":"10 GiB, the agent limit, errors naming the setting, and no task override","check":"Go tests in lifecycle and orchestrator/executor","surfaces":[]},{"id":"reconnect-limit","ac":["AC-EXECUTORS-STORAGE-001.3"],"owner":"01-memory-limit","setup":"retained container","action":"run the existing Docker reconnect tests","expected":"the container is reused without a new create request","check":"existing lifecycle reconnect tests","surfaces":[]},{"id":"profile-editor","ac":["AC-EXECUTORS-STORAGE-001.8","AC-EXECUTORS-STORAGE-001.10"],"owner":"01-memory-limit","setup":"both Docker profile types with an unrelated config key","action":"enter an invalid value, then set, reset, save, reload and clear the memory limit","expected":"an invalid value blocks saving with a message; stored config matches each action and the unrelated key survives","check":"managed Playwright, chromium and mobile-chrome","surfaces":["desktop/card","phone/card"]}]}
```

## Verification

The most likely failure is a value that saves but never reaches the container,
because one of the two metadata key lists is missing it. The authority test and
the container request test cover both lists.

Run from the repository root. The Go, Vitest and i18n commands are independent.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'DockerContainerConfig|BuildContainerConfig|Docker.*Reconnect' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator/executor -run 'DockerStorage' -count=1)
(cd apps/web && pnpm exec vitest run components/settings/profile-edit)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check && pnpm run i18n:ratchet)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/docker-storage-limits.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/settings/mobile-docker-storage-limits.spec.ts -- --retries=0)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The Traditional Chinese script can rewrite unrelated strings. Discard those changes.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/container.go`
- `apps/backend/internal/agent/runtime/lifecycle/docker_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_backend.go`
- `apps/backend/internal/agent/runtime/lifecycle/container_storage_bounds_test.go`
- `apps/backend/internal/orchestrator/executor/executor_state.go`
- `apps/backend/internal/orchestrator/executor/executor_state_docker_storage_test.go`
- `apps/web/components/settings/plugin-executor-credentials.ts`
- `apps/web/components/settings/profile-edit/docker-storage-limits-card.tsx`
- `apps/web/components/settings/profile-edit/profile-runtime-sections.tsx`
- `apps/web/components/settings/profile-edit/serialize-executor-config.ts`
- `apps/web/components/settings/profile-edit/serialize-executor-config.test.ts`
- `apps/web/components/settings/profile-edit/use-docker-storage-form-state.ts`
- `apps/web/components/settings/profile-edit/use-llm-proxy-bindings-state.test.tsx`
- `apps/web/components/settings/profile-edit/executor-profile-reset.test.tsx`
- `apps/web/e2e/tests/settings/docker-storage-limits.spec.ts`
- `apps/web/e2e/tests/settings/mobile-docker-storage-limits.spec.ts`
- `apps/web/e2e/tests/settings/docker-storage-limits-helpers.ts`
- `docs/public/executors.md`
- `apps/web/src/locales/*/executors.json`

## Dependencies

None.

## Risks

- The form type is built by hand in several tests, so typecheck must cover them.

## Parallelism

`sequential`

## Inputs

- [Container limits design](../../specs/executors/system-design/docker-storage-bounds.md)
- [Storage limits delivery](../docker-executor-storage-opt-in/plan.md)
- The patch in issue 6440.

## Results

All three scenarios passed on the tested working tree; desktop and phone captures are kept in `~/.cache/kdev-control/runs/issue-6439-6441`.

```json
[{"id":"launch-limit","attempt":1,"digest":"dfeeb587481d678da51275bbd2b827f1bbd3fa8f9ce43bc2732c6d1f4b2a375a","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/docker-lifecycle.log","~/.cache/kdev-control/runs/issue-6439-6441/docker-orchestrator.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/docker-lifecycle.log":"a77adeef74c45ebf56f4549a754f8a8b257c3f6ce6d33c89f89e0b26d7940b9b","~/.cache/kdev-control/runs/issue-6439-6441/docker-orchestrator.log":"fc042ef80fd4bee716ad5ab00c40db33b88953b2852f90188b398b80054d2cc6"},"observed":"Lifecycle tests passed for 10g memory replacement, blank agent default, invalid zero/negative values naming docker_memory_limit, and orchestrator authority rejecting a task-supplied value.","verdict":"pass"},{"id":"reconnect-limit","attempt":1,"digest":"dfeeb587481d678da51275bbd2b827f1bbd3fa8f9ce43bc2732c6d1f4b2a375a","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/docker-lifecycle.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/docker-lifecycle.log":"a77adeef74c45ebf56f4549a754f8a8b257c3f6ce6d33c89f89e0b26d7940b9b"},"observed":"Existing Docker reconnect tests passed with the retained container reusing its original configuration.","verdict":"pass"},{"id":"profile-editor","attempt":1,"digest":"dfeeb587481d678da51275bbd2b827f1bbd3fa8f9ce43bc2732c6d1f4b2a375a","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/vitest-profile.log","~/.cache/kdev-control/runs/issue-6439-6441/e2e-docker-desktop.log","~/.cache/kdev-control/runs/issue-6439-6441/e2e-docker-mobile.log","~/.cache/kdev-control/runs/issue-6439-6441/issue-6440-desktop.png","~/.cache/kdev-control/runs/issue-6439-6441/issue-6440-mobile.png"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/vitest-profile.log":"22d0747a3698f5421802603bc05e46639243d929e3bbe005b320dd2135978c47","~/.cache/kdev-control/runs/issue-6439-6441/e2e-docker-desktop.log":"13991635ff819d98c612dacd0144afcdcd87c75cf7a04339502d5e468933ee2d","~/.cache/kdev-control/runs/issue-6439-6441/e2e-docker-mobile.log":"6f38c6bade02c9b2b33d2eba1a9ad819708574b65570bbb49185bb776293d7f9","~/.cache/kdev-control/runs/issue-6439-6441/issue-6440-desktop.png":"67d59757300ce914fccf07d3b53755ea761de30980ef3a2c0ddeb9f032df743e","~/.cache/kdev-control/runs/issue-6439-6441/issue-6440-mobile.png":"0410e494fb068da6867a113d9f174acfcac258535b9e15cea8dfa707314f118b"},"observed":"Profile-edit component tests passed; desktop and mobile Chromium cases saved, reloaded, reset and cleared memory limits on both Docker profile types while preserving an unrelated config key and avoiding horizontal overflow.","verdict":"pass","review":{"desktop/card":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/issue-6440-desktop.png","simplicity_verdict":"pass","simplicity":"The Container limits card adds one Memory limit input beside the existing storage and log fields.","visual_verdict":"pass","visual":"The desktop card shows the four fields and examples in the settings flow with no clipping."},"phone/card":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/issue-6440-mobile.png","simplicity_verdict":"pass","simplicity":"The phone card keeps one Memory limit field with the existing floating save and reset actions.","visual_verdict":"pass","visual":"The phone capture shows the Container limits fields stacked legibly without horizontal overflow."}}},{"id":"launch-limit","attempt":2,"digest":"d27e224402c2e41a9726354081ce2ea2dfc8c1ba5bc7168ad64cec0e53df71fd","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/lifecycle.log","~/.cache/kdev-control/runs/issue-6439-6441/rebased/orchestrator.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/lifecycle.log":"5ba4d3e368291a60e5916671c102fe18b3cfb27a95b3049da7924cfa9f423283","~/.cache/kdev-control/runs/issue-6439-6441/rebased/orchestrator.log":"566cb5982d1562ea1fbf386f43c711b64abeca93bc3f0b682edf895c7b2f1af7"},"observed":"Lifecycle and orchestrator Docker tests passed on the rebased commit.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main."},{"id":"reconnect-limit","attempt":2,"digest":"d27e224402c2e41a9726354081ce2ea2dfc8c1ba5bc7168ad64cec0e53df71fd","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/lifecycle.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/lifecycle.log":"5ba4d3e368291a60e5916671c102fe18b3cfb27a95b3049da7924cfa9f423283"},"observed":"Docker reconnect tests passed on the rebased commit.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main."},{"id":"profile-editor","attempt":2,"digest":"d27e224402c2e41a9726354081ce2ea2dfc8c1ba5bc7168ad64cec0e53df71fd","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/vitest-profile.log","~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-docker-desktop.log","~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-docker-mobile.log","~/.cache/kdev-control/runs/issue-6439-6441/rebased/docker-storage-limits--docker-container-limits.png","~/.cache/kdev-control/runs/issue-6439-6441/rebased/mobile-docker-storage-limits--mobile-docker-container-limits.png"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/vitest-profile.log":"54d45987ed3ccdf99ba0bf0a30260bb907bff03bd9fde49d780f0e5c7776823f","~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-docker-desktop.log":"5143a7792713558ba9c8c2beba7aad7c5be62492f08ddcc95e81e7e64a7874ee","~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-docker-mobile.log":"c62f451fb14b630ca41017065a6b50605f92641c1a368ab3aa8bcf2b2cdf8ee8","~/.cache/kdev-control/runs/issue-6439-6441/rebased/docker-storage-limits--docker-container-limits.png":"67d59757300ce914fccf07d3b53755ea761de30980ef3a2c0ddeb9f032df743e","~/.cache/kdev-control/runs/issue-6439-6441/rebased/mobile-docker-storage-limits--mobile-docker-container-limits.png":"0410e494fb068da6867a113d9f174acfcac258535b9e15cea8dfa707314f118b"},"observed":"Profile-edit tests and the desktop and mobile Chromium cases passed.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main.","review":{"desktop/card":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/rebased/docker-storage-limits--docker-container-limits.png","simplicity_verdict":"pass","simplicity":"The Container limits card adds one Memory limit input beside the existing storage and log fields.","visual_verdict":"pass","visual":"The desktop card shows the four fields and examples in the settings flow with no clipping."},"phone/card":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/rebased/mobile-docker-storage-limits--mobile-docker-container-limits.png","simplicity_verdict":"pass","simplicity":"The phone card keeps one Memory limit field with the existing floating save and reset actions.","visual_verdict":"pass","visual":"The phone capture shows the Container limits fields stacked legibly without horizontal overflow."}}},{"id":"launch-limit","attempt":3,"digest":"ba3ac8b1dce5bac11a795ee3ebd5d1340f127011ce68e17455013f4c43cf19c1","revision":"79c86e19ae","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/ui/lifecycle.log","~/.cache/kdev-control/runs/issue-6439-6441/ui/orchestrator.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/ui/lifecycle.log":"e2ddfcf7611be771445a3b53ed8609d074b77fb6cafd5d6e97af45753c022675","~/.cache/kdev-control/runs/issue-6439-6441/ui/orchestrator.log":"f6091764c141beb8dcfd73b409b86052743bacae5abbecc960ae058d100c709a"},"observed":"Lifecycle and orchestrator Docker tests passed.","verdict":"pass","resolution":"Reran after adding field validation and default hints."},{"id":"reconnect-limit","attempt":3,"digest":"ba3ac8b1dce5bac11a795ee3ebd5d1340f127011ce68e17455013f4c43cf19c1","revision":"79c86e19ae","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/ui/lifecycle.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/ui/lifecycle.log":"e2ddfcf7611be771445a3b53ed8609d074b77fb6cafd5d6e97af45753c022675"},"observed":"Docker reconnect tests passed.","verdict":"pass","resolution":"Reran after adding field validation and default hints."},{"id":"profile-editor","attempt":3,"digest":"ba3ac8b1dce5bac11a795ee3ebd5d1340f127011ce68e17455013f4c43cf19c1","revision":"79c86e19ae","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/ui/vitest-profile.log","~/.cache/kdev-control/runs/issue-6439-6441/ui/e2e-docker-desktop.log","~/.cache/kdev-control/runs/issue-6439-6441/ui/e2e-docker-mobile.log","~/.cache/kdev-control/runs/issue-6439-6441/ui/docker-storage-limits--docker-container-limits-local-docker.png","~/.cache/kdev-control/runs/issue-6439-6441/ui/mobile-docker-storage-limits--mobile-docker-container-limits-local-docker.png"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/ui/vitest-profile.log":"8bb9ebcf18333f0b4399ed4b6816c33c672e6980535b79c31c077685ba80f5cb","~/.cache/kdev-control/runs/issue-6439-6441/ui/e2e-docker-desktop.log":"7932e34428f1ae1ddc98d1449141959b0b5a93a790bd0e948320474724b16f69","~/.cache/kdev-control/runs/issue-6439-6441/ui/e2e-docker-mobile.log":"7227469ef25a2a4ca2a1502b16d38649de593ba50380a235cb9a93e6f4039785","~/.cache/kdev-control/runs/issue-6439-6441/ui/docker-storage-limits--docker-container-limits-local-docker.png":"73d6444b3a35300787600175eff30cca773291dca19199afc23a4ca284693b22","~/.cache/kdev-control/runs/issue-6439-6441/ui/mobile-docker-storage-limits--mobile-docker-container-limits-local-docker.png":"02a527da1623de559b23e914163002cebed8a0453718aa772d0c69ce69c9bcee"},"observed":"Profile-edit tests and desktop and mobile Chromium cases passed, including an invalid value that blocks saving.","verdict":"pass","resolution":"Reran after adding field validation and default hints.","review":{"desktop/card":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/ui/docker-storage-limits--docker-container-limits-local-docker.png","simplicity_verdict":"pass","simplicity":"Each field names its default and shows one example; errors appear only when invalid.","visual_verdict":"pass","visual":"Fields, hints and errors are readable with no clipping or horizontal overflow."},"phone/card":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/ui/mobile-docker-storage-limits--mobile-docker-container-limits-local-docker.png","simplicity_verdict":"pass","simplicity":"Each field names its default and shows one example; errors appear only when invalid.","visual_verdict":"pass","visual":"Fields, hints and errors are readable with no clipping or horizontal overflow."}}}]
```

