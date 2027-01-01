---
id: "01-show-skill-budget-warning"
title: "Show one Copilot skill prompt budget warning"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-009
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-009.1
  - AC-AGENTS-ACP-SESSION-EVENTS-009.2
  - AC-AGENTS-ACP-SESSION-EVENTS-009.3
  - AC-AGENTS-ACP-SESSION-EVENTS-009.4
  - AC-AGENTS-ACP-SESSION-EVENTS-009.5
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
---

# Task 01. Show one Copilot skill prompt budget warning

The [provider session notices work order](../provider-session-notices/task-01-project-copilot-session-notices.md)
supersedes this implementation. The results here record its original verification.

## Summary

Use the typed Copilot warning before assistant processing. Commit one session
status and refresh its details through the existing session subscription.

## In scope

- Request `session.warning` only from a new Copilot ACP launch with the
  warning projector and native subscription support. Carry the opt-in from
  the launch builder to the adapter through the existing executor configuration.
- Recognize the bounded root `skill_budget` event. Test the paired echo
  before assistant processing and preserve normal handling for unpaired chunks.
  Stage the startup event until the native binding barrier accepts its ID.
- Keep the warning outside turn creation, prompt ownership, continuation
  activity, and notification handling. Use the durable projection transaction
  for its session value and delivery cursor. Check receipt retention and
  migration replay for SQLite and PostgreSQL.
- Publish and hydrate the same versioned session status. Use a single stable
  status row, plain provider details, and the existing unread-divider exclusion.
  Localize the label in all supported catalogs.
- Update the relevant status description in the public sessions guide.

## Out of scope

- Historical chat cleanup.
- General ACP notice support and unrelated Copilot warnings.
- Runtime pin changes.

## Acceptance

- Startup and idle fixture pairs produce status events and zero assistant
  echoes, including the pair before the new-session response. A chunk with a
  message ID, intervening notification, different native ID, or different text
  follows the regular path.
- One session value survives identical deliveries, a changed report, stale
  owner delivery, projection retry, and recovery. The first timestamp stays fixed.
  Changes to the text advance the persisted warning revision.
- Desktop and phone show the same status in the transcript. The row survives
  reload, wraps with readable contrast, and creates zero warning-only turns,
  unread markers, and user notifications. A later prompt receives a normal reply.

## ASCII UI preview

**UI-01. Copilot transcript after a startup warning and an idle refresh**

```text
 (i)      Copilot skill prompt budget warning
          3 of 4 skills exceeded the 450-character budget.
          ... prompt and reply ...
          [Composer]
```

The details wrap in the same transcript row on a phone. Keep its first
position on subsequent updates. Use the [full preview](plan.md#ascii-ui-preview)
for the before view and the comparison against `009.1` through `009.5`.

## Regression sequence

1. Add `TestCopilotSkillBudgetWarningBypassesAssistantOutput`. Use the 1.0.123
   [capture data](plan.md#evidence) with a fixture ID for the native session.
   Replay four pairs after command updates. Check that the zero-echo assertion
   fails for the same reason as the investigation overlay.
2. Test the one-shot candidate in `TestCopilotSkillBudgetWarningPairBoundaries`.
   Include a native-only warning, an intervening update, a second copy of the
   echo, stale or child attribution, invalid data, a full startup buffer,
   a failed bind, and load replay.
   Test the system as launched with and without the warning opt-in.
3. Extend the managed plugin delivery test patterns in
   `TestCopilotSkillBudgetWarningProjection`. Replay after changing the details,
   reopen the store, and assert one session value with the original placement.
   Inject a projection failure before commit and check replay from the same
   cursor. After the committed row is recoverable, exercise receipt pruning.
4. Test delivery and lifecycle routing with both an idle session and an active
   submission. Assert zero extra turn, message, completion, or unread effects.
   Test the DTO, subscription, and state merges against a stale hydration response.
5. Replay the raw pair in the existing mock ACP writer. The startup pair goes
   before the new-session response. Synchronize the idle fixture with completion
   of the setup turn. Assert one warning row before the setup reply at startup,
   after the idle update, and after reload. Assert one setup turn and one
   additional turn after a later real prompt.

## Lifecycle evidence

| Scenario | Invariant | Check |
| --- | --- | --- |
| Startup and idle, `009.1` and `009.3` | Bind one warning to the current native session, with zero synthetic turns. | ACP replay, lifecycle test, and desktop Playwright |
| Duplicate and stale delivery, `009.2` and `009.4` | A repeated event preserves the revision. An old owner cannot change the active session value. | Pair boundaries and repository projection |
| Active turn, `009.3` | Prompt and submission attribution remain with the prompt. | Agentctl journal identity and lifecycle tests |
| Restart, reconnect, and replay, `009.5` | The first position and latest details come from committed session data. | Store reopen and commit retry, stale hydration unit test, and desktop and phone reload |
| Overlapping hydration and live updates, `009.2` and `009.5` | The higher revision wins, with one stable row. | Session-view unit test and E2E |

The verification block supplies the commands for these checks. Record the
results next to each scenario during implementation.

## Verification

From the repository root, install the workspace dependencies on a fresh checkout.
Run PostgreSQL cases with the repository's `KANDEV_TEST_POSTGRES_DSN` set to a
test database. The test output identifies the engine cases that ran.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Copilot(SkillBudget|Native|ManagedPlugins)' \
  ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/process \
  ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/task/dto \
  ./internal/task/repository/sqlite ./cmd/mock-agent)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/persistence/storeconformance)
git ls-files -m -o --exclude-standard -z -- ':(glob)apps/backend/**/*.go' | xargs -0 -r bash scripts/lint-go-changed
(cd apps/web && pnpm exec vitest run \
  lib/ws/handlers/copilot-skill-budget-warning.test.ts \
  hooks/domains/session/session-state-reconciler.test.ts \
  hooks/use-processed-messages.test.ts lib/session-unread-divider.test.ts \
  components/task/chat/messages/status-message.test.tsx)
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run i18n:parity
pnpm --dir apps/web run typecheck
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/copilot-skill-budget-warning.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-copilot-skill-budget-warning.spec.ts
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

| Boundary | Paths |
| --- | --- |
| ACP parsing and FIFO | `apps/backend/internal/agentctl/server/adapter/transport/acp/{adapter.go,adapter_helpers.go,dialect_copilot_session_events.go,adapter_copilot_native.go,adapter_updates.go,adapter_copilot_skill_budget_warning.go,adapter_copilot_skill_budget_warning_test.go,testdata/copilot-native/}` |
| Launch and normalized event | `apps/backend/internal/agent/runtime/lifecycle/{copilot_native.go,manager_launch.go,executor_backend.go,executor_standalone.go,executor_docker.go,docker_launch.go,container.go,executor_ssh_operations.go,executor_sprites_operations.go}`, `apps/backend/internal/agent/runtime/agentctl/control.go`, `apps/backend/internal/agentctl/server/{instance/instance.go,instance/manager.go,config/config.go,process/manager.go,adapter/adapter.go,adapter/transport/shared/config.go}`, `apps/backend/internal/agentctl/types/streams/agent.go` |
| Delivery and schema | `apps/backend/internal/agent/runtime/lifecycle/{durable_delivery_stream.go,stream_event_processor.go,manager_events.go}`, `apps/backend/internal/task/repository/sqlite/{agent_delivery.go,agent_delivery_retention_proof.go,agent_delivery_retention_candidates.go,base_migrations.go,session.go,session_copilot_skill_budget_warning.go,session_copilot_skill_budget_warning_test.go}`, `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json` |
| Authorized session snapshot | `apps/backend/internal/task/models/{models.go,agent_delivery.go}`, `apps/backend/internal/task/dto/dto.go`, `apps/backend/internal/orchestrator/{event_handlers_streaming.go,event_handlers_copilot_skill_budget.go}`, `apps/backend/internal/events/types.go`, `apps/backend/internal/gateway/websocket/session_notifications.go`, `apps/backend/pkg/websocket/actions.go` |
| Chat state and presentation | `apps/web/lib/types/{http,session-events}.ts`, `apps/web/lib/ws/{router.ts,handlers/copilot-skill-budget-warning.ts,handlers/copilot-skill-budget-warning.test.ts}`, `apps/web/lib/state/slices/session/session-merge.ts`, `apps/web/hooks/domains/session/{use-session.ts,session-state-reconciler.ts,session-state-reconciler.test.ts}`, `apps/web/components/task/chat/{use-chat-panel-state.ts,messages/status-message.tsx,messages/status-message.test.tsx}`, `apps/web/lib/session-unread-divider{,.test}.ts`, `apps/web/hooks/use-processed-messages{,.test}.ts`, `apps/web/src/locales/*/task.json` |
| Raw wire and rendered tests | `apps/backend/cmd/mock-agent/{main.go,copilot_skill_budget_warning_fixture.go}`, `apps/web/e2e/tests/chat/{copilot-skill-budget-warning.spec.ts,mobile-copilot-skill-budget-warning.spec.ts}` |
| Public docs | `docs/public/sessions-and-review.md` |

## Dependencies

None. Within the work order, test the wire pair first. Complete delivery
projection before wiring the session view and running the browser tests.

## Risks

- A warning can arrive before native binding or between prompt operations.
  Exercise the real FIFO and binding barrier in the adapter regression.
- A previously committed receipt or old snapshot can arrive after new details.
  Exercise cursor replay and revision-ordered hydration.
- An older helper may still send only the original chunk. Cover the launch
  capability boundary and keep the normal message path available.

## Parallelism

`sequential`

## Inputs

- [GitHub issue #5799](https://github.com/kdlbs/kandev/issues/5799)
- [Requirement 009](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-009-copilot-skill-prompt-budget-warnings)
- [ACP session events design](../../specs/agents/system-design/acp-session-events.md#copilot-skill-prompt-budget-warnings)
- [Managed plugin warning work order](../copilot-managed-plugin-warning/task-01-show-warning-once.md)

## Results

- `TestCopilotSkillBudgetWarningBypassesAssistantOutput` and
  `TestCopilotSkillBudgetWarningPairBoundaries` pass in the ACP adapter
  package. The startup pair binds after `session/new`, both frames arrive before
  the response, four idle pairs emit zero assistant chunks, and the opt-in and
  boundary cases keep ordinary handling.
- `TestCopilotSkillBudgetCapabilitySubscription` pins the separate
  `session.warning` opt-in without changing the existing native event list.
- `TestCopilotSkillBudgetWarningProjection` passes on SQLite for the first
  write, identical repeats, changed details, legacy replay, and retained-payload
  pruning. A canceled projection leaves no session value and the same cursor
  retries successfully. The retention cases require the session marker before
  retirement.
- `TestCopilotSkillBudgetWarningLaunchRequiresProjector` keeps the new opt-in
  off for a repository without the warning projector, an incapable peer, or
  another provider.
- `TestCopilotSkillBudgetWarningDoesNotRecordActivity` passes for an idle
  session and an active submission with zero turn, completion, or assistant
  buffer effects. The durable projection test carries only the committed
  snapshot and clears turn and submission identity.
- `TestCopilotSkillBudgetWarningIsQuiet` publishes once for the first report and
  again only when the details change. The durable-first path publishes only a
  committed change.
- The previous-stable upgrade test proves the three session columns on SQLite
  and PostgreSQL, and the manifest lists them as required after upgrade.
- Web unit tests cover snapshot merging, revision ordering, stale hydration,
  the stable status row, unread exclusion, and transcript ordering.
- `pnpm run typecheck`, `pnpm run i18n:check`, `pnpm run i18n:parity`, the
  changed-file Oxlint pass, the specification catalog and linter, and
  public-doc validation pass.
- Playwright passed with `--host` for
  `tests/chat/copilot-skill-budget-warning.spec.ts` and
  `tests/chat/mobile-copilot-skill-budget-warning.spec.ts`. The tests assert the
  startup snapshot before releasing the idle reports through a fixture signal.
  The desktop test confirmed zero warning-only turns, unread markers, or
  assistant echoes. The phone test confirmed containment, wrapping, 4.5:1
  contrast in both themes, and the composer.
- Review remediation: warning projection rechecks the session incarnation and
  active execution under its write locks, and a delayed superseded receipt is
  projected without changing the session. The rollback test now fails after the
  warning write and proves the session value and cursor roll back together.
- The adapter correlates the original provider text, including whitespace, and
  keeps the live binding window through `session/resume`. Only `session/load`
  replay suppresses warnings, a method-not-found fallback preserves the live
  pair, and a failed resume clears its pair at the FIFO barrier.
- Unqualified warnings no longer occupy binding slots. Warning-only overflow and
  truncation leave the compaction coverage marker intact.
- Fixup remediation: a resume-to-replay fallback drains queued live notifications
  before enabling replay suppression. A deliberately skipped warning receipt is
  marked for retention, so it can retire without a session warning value. The
  stale readiness merge normalizes an absent warning revision as zero, and the
  blocked-worker regression proves the drain ordering.
- PR fixup: both Copilot specs check transcript order against the setup reply.
  The queue-capacity specs retry the yellow background and clock alignment in
  one assertion. A single missing clock measurement recovered on retry. A
  persistently missing clock measurement failed at the assertion deadline.
  All six scenarios passed with test retries disabled.

```bash
cd apps
pnpm --filter @kandev/web run e2e:run --host --project chromium -- \
  --project mobile-chrome --retries=0 \
  tests/chat/copilot-skill-budget-warning.spec.ts \
  tests/chat/mobile-copilot-skill-budget-warning.spec.ts \
  tests/session/message-turn-capacity.spec.ts \
  tests/session/mobile-message-turn-capacity.spec.ts
```

- Backend CI fixup: remote status polling resolves credentials from the runtime
  identity and metadata snapshot. The projection and Kubernetes stop cases each
  passed 20 times with the race detector. The full lifecycle package also passed
  with the race detector and atomic coverage.

```bash
cd apps/backend
go test -trimpath -race -covermode=atomic -timeout=15m -count=20 \
  -run '^(TestPollOneRemoteStatusProjectsExecutionIntoInstance|TestStopAgentSerializesWithActiveKubernetesRefresh)$' \
  ./internal/agent/runtime/lifecycle
go test -trimpath -race -covermode=atomic -timeout=15m -count=1 \
  ./internal/agent/runtime/lifecycle
```

- Picker CI fixup: configuration writes lock the current session row and
  check the route before updating metadata. The SQLite service regression,
  HTTP configuration tests, and PostgreSQL row lock test passed. The two
  picker feedback specs passed all five desktop and phone cases.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 \
  -run 'RuntimeConfig|SessionConfiguration' ./internal/task/service ./internal/task/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 \
  -run '^TestPostgresRuntimeConfigWriteLocksCurrentSessionMetadata$' ./internal/task/repository/sqlite)
(cd apps && E2E_FAIL_ON_FLAKY=1 pnpm --filter @kandev/web run e2e:run --host --project chromium -- \
  --project mobile-chrome --retries=0 tests/chat/session-configuration-feedback.spec.ts \
  tests/chat/mobile-session-configuration-feedback.spec.ts)
```

- GitHub CI fixup: token reads that overlap a rotation use the shared refresh
  coordinator and its current authority check. The runtime replacement test
  passed 150 times with the race detector. Both the GitHub and credential
  refresh packages also passed with the race detector.

```bash
cd apps/backend
go test -trimpath -race -timeout=15m -count=150 \
  -run '^TestPersonalAuthRefreshAcrossAppRuntimeReplacement$' ./internal/github
go test -trimpath -race -timeout=15m -count=1 ./internal/github ./internal/credentialrefresh
```
