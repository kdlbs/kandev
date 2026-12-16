---
id: 02-graduation
title: Retire the shared background work flag
status: done
wave: 2
depends_on: [01-readiness]
plan: plan.md
requirements:
  - REQ-PLATFORM-BG-GRADUATION-001
acceptance_criteria:
  - AC-PLATFORM-BG-GRADUATION-001.1
  - AC-PLATFORM-BG-GRADUATION-001.2
  - AC-PLATFORM-BG-GRADUATION-001.3
  - AC-PLATFORM-BG-GRADUATION-001.4
system_design:
  - ../../specs/platform/system-design/background-work-graduation.md
---

# Retire the shared background work flag

## Summary and scope

Deliver one atomic change after 01. Update profiles.yaml, backend internal
runtimeflags/registry.go, common/config/{config,agentctl}.go, backendapp/helpers.go
and task/handlers/{task_handlers,background_work_handlers}.go. Preserve the
managed wire contract and independent provider checks. Remove the web key in
lib/state/slices/features/types.ts and gates in use-background-work.ts,
dockview-add-panel-items.tsx, session-mobile-layout.tsx,
mobile-task-view-switcher.tsx and background-work-chip.tsx. Adapt
candidate-flags.spec.ts and existing feature contract tests. Keep SSH and canvas
opt-outs. No schema, provider or admission policy changes.

## Acceptance and risks

1. AC-PLATFORM-BG-GRADUATION-001.1 and .4. Test all profiles, fresh and
   upgraded. Seed both retired values, including explicit false over stored
   true, then restart. Verify absence in both APIs and Settings, rejected
   PATCH, unchanged rows, usable viewer and no invented historical liveness.
   Restore the previous binary on a copy and verify its false override.
   Update docs/public/{configuration,tasks-and-workflows}.md, Agents
   background-work requirements and design, background-work-opencode,
   opencode-kandev-plugin and Platform explicit-turn-steering references.
2. AC-PLATFORM-BG-GRADUATION-001.2. Exercise UI-01 with no jobs and with a
   running job. Inspect an older empty snapshot, reconnect, replace the
   process, then verify the chip clears and one history entry remains. Check
   desktop and phone captures, keyboard focus, touch targets and narrow text.
3. AC-PLATFORM-BG-GRADUATION-001.3. Test managed true and omitted/false
   legacy payloads. Exercise HTTP and WebSocket reads/actions with unauthorized
   and cross-session identities, unsupported actions and a stale job. Assert
   zero dispatch on rejection and one on a valid action. Repeat 01 live checks.

## ASCII UI preview

UI-01 covers AC-PLATFORM-BG-GRADUATION-001.1 and .2. Settings > System >
Feature Toggles loses the Agent background work row on both layouts.
Existing order, scroll behavior and all other controls stay intact.
Inspect these existing task entries after upgrade.

```text
Desktop task > Add panel > Background Work
[Active] [History]    No active background work.

Phone task > Panels
[Background Work]
[Active] [History]
No active background work.
```

The navigation and empty-state behavior are required. Wording and spacing
are illustrative. Preserve localized labels, keyboard and touch access, and
existing compact layouts. No new UI or replacement preference.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

```sh
(cd apps/backend && go test -trimpath -count=1 ./internal/runtimeflags ./internal/common/config ./internal/profiles ./internal/agentctl/server/config ./internal/task/handlers)
(cd apps/backend && go test -trimpath -count=1 ./internal/task/service ./internal/backendapp ./internal/orchestrator ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/... -run 'Background|Workload|OpenCodePlugin|ManagedAgentctl|ChildInterrupt')
(cd apps/web && pnpm exec vitest run features-contract background-work feature-toggles-settings dockview-add-panel-items mobile-task-view-switcher plugin-panel-picker chat-status-bar use-implement-fresh-draft use-plan-implementation-draft && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/candidate-flags.spec.ts tests/task/background-work-viewer.spec.ts tests/task/background-work-process-end.spec.ts tests/task/opencode-background-work.spec.ts tests/task/claude-background-terminal-exit.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome tests/task/mobile-background-work-viewer.spec.ts tests/task/mobile-background-work-process-end.spec.ts tests/task/mobile-opencode-background-work.spec.ts tests/task/mobile-claude-background-terminal-exit.spec.ts tests/settings/mobile-feature-toggles-restart.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

Tested the working tree against be4b7e352d4f. The original implementation
failed the retirement assertions and accepted conflicting Codex identifiers.
The corrected implementation passed the profile, startup, registry and handler
suites and the focused backend, process, orchestrator, transport and task service
checks. Read-only membership, unowned and wrong-session requests, absent runs
and unadvertised actions cannot dispatch controls. The owner test verifies one
successful dispatch. The service tests use declarations with the same discovery
field as the real adapters.

Repeated the signed-in process-manager checks. Both Claude jobs (VspacCe,
4qsK7qV) ended with distinct files. Native Codex refused a work ID paired with
the sibling process ID. The valid stop prevented job a94d3ef from writing
its marker. A repeat failed and a63b36c wrote its marker. These checks cover
real transports. The browser cases separately exercise deterministic provider
fixtures and reconnect through a real backend.

Used SQLite backup to include committed data from the baseline write-ahead
log. A standalone file copy initially missed the override and was discarded.
On a disposable copy with a completed job, tested stored/environment values
false/true, true/false and false/false. In every case the rebuilt server omitted
the key from both APIs, rejected PATCH with 404, retained both the row and
the completed state and returned history. The previous binary hid the job
again on rollback with a saved false value.

The initial web run exposed an incomplete status-bar mock. After isolating
the chip, 196 tests in 17 files passed along with type checking and lint.
The first Go lint attempt timed out during compilation. The repeated check
reported zero issues. The browser runner required fresh fixture binaries.
Rebuilt those, the plugin, the web bundle and the production code under test
before running the host suite with `--no-build`.

Playwright passed 11 Chromium and 11 mobile Chrome cases, including the
Claude terminal exit fixture on both layouts and mobile feature settings.
The empty viewer opened independently, a reload retained one active job,
and process replacement left exactly one history row. Stale snapshots, long
commands, touch targets, focus return and independent SSH and canvas
restarts passed. Inspected desktop and phone captures in
`apps/web/.pr-assets/manifest.json`. The real provider checks and browser
checks ran separately. External installation usage remains unknown.

Review follow-up moved the phone retirement assertion after the OpenCode
card loads. All three mobile settings scenarios passed again. The full CI
frontend run exposed 21 draft tests whose fixture rejected the newly
unconditional list reads. The fixture now handles only GET requests for
known sessions. The expanded local run passed all 217 tests across 19 files.
Platform owns retired overrides and the Agents requirement links to that
contract. No rendered UI changed in this follow-up.
