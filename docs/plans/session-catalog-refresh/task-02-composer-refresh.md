---
id: "02-composer-refresh"
title: "Refresh session catalogs from the composer"
status: in_progress
wave: 2
depends_on:
  - "01-scoped-publication"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CATALOG-001
  - REQ-AGENTS-SESSION-CATALOG-002
  - REQ-AGENTS-SESSION-CATALOG-003
acceptance_criteria:
  - AC-AGENTS-SESSION-CATALOG-001.1
  - AC-AGENTS-SESSION-CATALOG-001.2
  - AC-AGENTS-SESSION-CATALOG-001.3
  - AC-AGENTS-SESSION-CATALOG-001.4
  - AC-AGENTS-SESSION-CATALOG-001.5
  - AC-AGENTS-SESSION-CATALOG-001.6
  - AC-AGENTS-SESSION-CATALOG-001.7
  - AC-AGENTS-SESSION-CATALOG-001.8
  - AC-AGENTS-SESSION-CATALOG-002.1
  - AC-AGENTS-SESSION-CATALOG-002.2
  - AC-AGENTS-SESSION-CATALOG-002.3
  - AC-AGENTS-SESSION-CATALOG-002.4
  - AC-AGENTS-SESSION-CATALOG-002.5
  - AC-AGENTS-SESSION-CATALOG-003.1
  - AC-AGENTS-SESSION-CATALOG-003.2
  - AC-AGENTS-SESSION-CATALOG-003.3
system_design:
  - ../../specs/agents/system-design/session-catalog-refresh.md
  - ../../specs/agents/system-design/session-catalog-task-discovery.md
---

# Task 02: Refresh session catalogs from the composer

## Summary

Connect saved-profile Refresh to the publication endpoint and expose candidate
choices plus explicit session rediscovery in task, preview, and Quick Chat
composers. Finish the flow with real desktop, phone, and isolated-executor browser
evidence, translations, and guidance. Reuse existing restart rather than
introducing a second runtime lifecycle.

## In scope

- Route only explicit saved-baseline refreshes to Task 01's endpoint. Preserve
  pure draft/new-profile/automatic discovery and all existing save/draft guards.
- Add typed API/event/boot contracts, revision-aware store hydration, and the
  dependency-neutral candidate view model. An ordinary provider snapshot must
  not erase a pending host observation; a clearing tombstone must survive stale
  boot/HTTP data.
- Accept candidate choices only with current `task_probe_v1` provenance and owner.
  Legacy generic candidates become a revisioned notice without resetting provider
  selections. Task probe failure/unsupported is not a provider terminal result,
  never starts the post-Resume deadline and cannot settle its notice.
- Integrate model and mode candidates without importing host defaults or dependent
  option state. Preserve normalized grouping, current labels, and exact identity.
  Advertised choices use normal handlers; host-only activation opens confirmation
  with no SetModel/SetConfigOption request.
- Expose the localized composer notice even when the model trigger is hidden.
  Capture task/session/revision, reuse existing confirmation and `useSessionRestart`,
  disclose current profile environment/flags/wrapper resolution, and retain
  pending/recovery distinctions until an owner-correlated terminal result.
  An idle session with an attached execution uses the same notice, picker and
  confirmation on desktop and phone; idle sessions without an execution do not
  gain restart eligibility.
  Bound missing-result checking to 60 seconds after Resume ACK in one shared
  store-scoped deadline; timeout retains a retryable notice without runtime action.
- Add all translations, Traditional Chinese and pseudo generation, accessibility,
  desktop density, touch targets, responsive state/focus guards, and concise user
  guidance in `docs/public/agents-and-profiles.md` (reference page). Update the
  root README only if its future-session-only summary becomes inaccurate; do
  not change screenshot catalog entries without an actual replacement asset.
- Add focused component/state tests and desktop/phone/Docker E2E flows using the
  real saved refresh and runtime paths. Record actual screenshots and inspect
  the changed surface against the previews.
- Verify ordinary resume uses current saved launch inputs, including edits made
  while confirmation is open. Preserve saved model/mode/config-option overrides
  under the existing policy; do not promise or implement frozen env/flags/wrapper.
  An account/wrapper-related restore failure must preserve native conversation
  identity and expose recovery rather than create a replacement conversation.

## Out of scope

- Adapter cache injection, unadvertised RPCs, automatic restart/retry, remote host
  catalog import, runtime package updates, or changing resume-settings policy.
- A new conversation, context reset, uncertain prompt replay, global notification
  integration, or completing the separate Fusion qualification work.

## Acceptance

1. Explicit saved-profile Refresh reaches an already-open compatible host picker,
   while dirty drafts do not publish and remote sessions keep executor choices.
   New models and modes are visible as candidates without changing current work;
   existing advertised choices remain normally selectable.
2. The notice/candidate flow requires explicit restart consent, targets the same
   captured session/executor, retains conversation and input, rejects duplicate
   restarts/submissions while pending, and distinguishes terminal complete-empty,
   unsupported, failure, and missing-report outcomes. Checking ends by 60 seconds
   after Resume ACK if no terminal result arrives. Cancel, changed profile launch
   inputs, failed requests, and blocked recovery retain honest state and recovery.
3. Desktop, phone, preview, and Quick Chat share state semantics. Phone controls,
   containment, focus, loading/failure announcements, reload/reconnect ordering,
   translations, public guidance, and the complete planned E2E flows pass.

## ASCII UI preview

Use [the full plan previews](plan.md#ascii-ui-preview). These excerpts retain the
same labels and apply to 002.1-002.5 and 003.1-003.3.

### UI-5237-01: Desktop composer and candidates

```text
[Current model v] [Profile models refreshed *]               [Send]
  Current model                                         selected
  Newly discovered model                Requires session refresh >
```

### UI-5237-02: Desktop confirmation

```text
Refresh session
Restart this agent to check models and modes.
This can interrupt its current turn. Conversation and draft retained.
Current profile environment, flags, and wrapper apply on resume.
                                      [Cancel] [Refresh session]
```

### UI-5237-03: Phone composer and confirmation

```text
[Current model v]          [Send]
Profile models refreshed
[Refresh session]

+-----------------------------------+
| Refresh session                   |
| Restart to check models/modes.    |
| This can interrupt this turn.     |
| Conversation and draft retained.  |
| Current profile inputs apply.     |
| [Cancel]       [Refresh session]  |
+-----------------------------------+
```

### UI-5237-04: Status

```text
Restarting session...           (editable draft; Send blocked)
Checking session models...     (request ACK is not completion)
No additional choices reported by this executor.
Session refresh failed.        [existing recovery action]
No choices reported by this executor.     (terminal complete-empty)
Model discovery unsupported.             [existing recovery]
Could not confirm choices.               [Refresh session]
```

Required: current label, notice outside the trigger's hydration gate, explicit
interruption consent, one scoped status, phone wrapping without hover, and
44px phone/coarse-pointer actions. Reuse the existing confirmation scroll owner
and safe-area clearance. No new composer scroller. Labels are illustrative;
all product copy is localized.

## Verification

Run from repository root; load `/tdd`, `/e2e`, and `/mobile-parity`. Follow the
Task 01 cache-drive prerequisite and export the same TMPDIR/GOTMPDIR/Go-cache
environment. Confirm `/dev/sdd` backing before pnpm caches, generated assets,
Vite output, backend binaries, mock runtime data, Playwright output, or browser
profiles can be written. Use existing cache-drive binds or supported runner output
configuration; do not build into an unbound iSCSI checkout. In a fresh worktree,
install once before the first pnpm command:

```bash
(cd apps && pnpm install --frozen-lockfile)
```

Use behavioral RED cases for saved-only publication, advertised-versus-candidate
selection, mode preservation, revision ordering, and explicit consent. Do not
accept a missing-selector failure as behavioral RED. Proposed test files:
Cover the no-report deadline with a controlled clock at just before and at 60
seconds after Resume ACK, a matching late result, a newer notice, navigation,
reload, and multiple composer mounts. Test terminal-result-before-ACK as well as
ACK-before-result: already-settled state must not become a new checking spinner.
Suppress the actual terminal result in the browser fixture; never substitute a
delayed ACK as the missing-result scenario.

```bash
(cd apps/web && pnpm exec vitest run \
  hooks/domains/settings/use-profile-capability-discovery.test.tsx \
  lib/ws/handlers/session-catalog-refresh.test.ts \
  lib/state/slices/session-runtime/session-model-hydration.test.ts \
  lib/state/slices/session-runtime/session-model-catalog-hydration.test.ts \
  components/model-config-selector-catalog.test.tsx \
  components/task/model-selector-catalog-refresh.test.tsx \
  components/task/model-selector-catalog-modes-routing.test.tsx \
  components/task/session-catalog-refresh-notice.test.tsx \
  hooks/domains/session/use-session-restart.test.ts \
  hooks/domains/session/use-session-catalog-restart.test.ts \
  components/task/chat/chat-input-area-restart.test.tsx \
  components/task/chat/chat-input-area.test.tsx)
(cd apps/backend && go test -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'TestSessionCatalogRefreshUsesCurrentLaunchSettings|TestSessionCatalogRefresh' -count=1)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/session/session-catalog-refresh.spec.ts tests/session/session-tab-restart.spec.ts tests/settings/profile-capability-discovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-session-catalog-refresh.spec.ts tests/session/mobile-session-tab-restart.spec.ts tests/settings/mobile-profile-capability-discovery.spec.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --project containers tests/docker/session-catalog-refresh.spec.ts)
```

Managed E2E rebuilds the production assets; do not use `--no-build` after changes.
Check discovery includes every named new spec. Do not overlap suites or override
the managed worker budget. If a new pure helper suite is added, run it too and
list its actual command in Results. No mock-only provider event may stand in for
the real endpoint-to-session path. Docker absence is a runtime-proof blocker,
not justification to claim remote execution was verified.

Capture and inspect actual UI-5237-01 through UI-5237-04 at desktop fine pointer,
phone touch, and 767px fine-pointer phone. Exercise the two-tab refresh while a
turn is running and observe that no stop/launch/model-mutation request occurs
until explicit consent. Verify a real new candidate/mode and later provider
selection after rediscovery, not merely that a notice exists. Include unchanged
catalog and Resume failure. Confirm persisted session/native conversation identity,
history, unsent draft/attachments, and exact executor before/after; preserve
normal uncertain-delivery recovery instead of forcing its completion.
For revised acquisition, additionally prove two authorized task contexts receive
distinct task-owned catalogs while settings may show a third generic catalog.
Real native fresh-helper acquisition must run through the endpoint; mock frames
alone do not qualify the native positive path. Unsupported ACP/remote sessions
keep their own choices and truthful notice. Repeat legacy metadata/reload and
stale-owner tests against versioned provenance. Existing screenshots/runs are
historical until this new source contract is exercised.

The user requested these final implementation commands, in this order, after
the focused checks and with cache-backed generated/build outputs:

```bash
make fmt
make typecheck test lint
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check -- docs/specs docs/plans/session-catalog-refresh docs/public README.md
```

Run the plan's documentation-coverage preflight on every actual changed path and
all referenced artifacts; record the results. Keep work orders pending/in progress
until all specified evidence exists. Do not repeatedly run broad checks mid-edit.

When the implemented behavior matches the pair and both work orders pass,
record every command/result, promote requirements to `active`, design to
`current`, plan to `implemented`, and both work orders to `done`. Leave unresolved
provider/runtime evidence explicit rather than marking it complete. Commit only
in the later authorized implementation/delivery turn, using explicit paths and
the `/commit` skill; the planning package remains unstaged and uncommitted.

## Files likely touched

Existing boundaries:

- `apps/web/hooks/domains/settings/use-profile-capability-discovery.ts`
- `apps/web/hooks/domains/settings/use-profile-capability-discovery.test.tsx`
- `apps/web/lib/api/domains/profile-capability-api.ts`
- `apps/web/lib/types/http-agents.ts` and generated backend wire types
- `apps/web/lib/state/slices/session-runtime/` types, actions, hydration
- `apps/web/lib/ws/handlers/` event registration and scoped session handling
- `apps/web/components/task/model-selector.tsx`
- `apps/web/components/task/model-selector-change-handlers.ts`
- `apps/web/hooks/domains/session/use-session-restart.ts` and its test
- Existing mode-control and task/preview/Quick Chat composer integration points
- `apps/web/components/task/chat/chat-input-area-restart.test.tsx`
- `apps/web/src/locales/` task/agents catalogs
- `apps/backend/cmd/mock-agent/` deterministic discovery fixture support if needed
- `apps/web/e2e/helpers/profile-capability-discovery.ts`
- `docs/public/agents-and-profiles.md`, `README.md` when required

Proposed feature files:

- `apps/web/lib/ws/handlers/session-catalog-refresh.ts` and `.test.ts`
- `apps/web/hooks/domains/session/use-session-catalog-refresh.ts`
- `apps/web/components/task/session-catalog-refresh-notice.tsx` and `.test.tsx`
- `apps/web/components/task/model-selector-catalog-refresh.test.tsx`
- `apps/web/e2e/tests/session/session-catalog-refresh.spec.ts`
- `apps/web/e2e/tests/session/mobile-session-catalog-refresh.spec.ts`
- `apps/web/e2e/tests/docker/session-catalog-refresh.spec.ts`
- Shared E2E helpers beside the new specs when reused

Discover current concrete mode/composer callers before editing. Existing
`ConfigChatRestartConfirmation` is a pattern, not a domain component to import
into Task UI. Keep logic in shared session hooks and dependency-neutral helpers.

## Dependencies

Task 01: the saved-refresh endpoint, persisted bounded observation, scoped event,
boot shape, revision tombstone, and replacement-owner settlement are complete.
Task 01's terminal result contract also covers complete-empty/mode-only and
unsupported/failed outcomes. The frontend owns bounded no-report presentation,
not a new runtime discovery timeout or automatic recovery policy.

## Risks

- Showing a host candidate as an ordinary applied option recreates the
  adapter-cache bug; do not bypass provider validation to make a test pass.
- Hiding the notice behind `configHydrated` removes recovery for empty catalogs.
- A request acknowledgment is not a fresh provider catalog or proof of startup.
- Mode/option controls, multiple composer mounts, and stale HTTP boot can each
  clobber the wrong session unless all read the same scoped revision owner.
- A running turn may require explicit durable recovery after confirmed restart;
  conversation preservation does not authorize silent prompt replay.
- Dirty launch settings must never be saved or published implicitly.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/agents/requirements/session-catalog-refresh.md), all
  criteria, and [design](../../specs/agents/system-design/session-catalog-refresh.md),
  Projection through Verification.
- [Plan](plan.md), compatibility matrix, all UI previews and E2E scenarios.
- Existing profile capability discovery, session restart, mobile selector,
  confirmation, state hydration, and session-scoped event patterns.
- Web/backend guidance and scoped confirmation guidance before using those
  primitives. Root cache/output constraints apply to every verification process.

## Results

### PR review: live idle session refresh

The focused notice and caller Vitest files passed (77 tests). The explicit
refresh scenarios in `session-catalog-refresh.spec.ts` (Chromium, grep
`publishes saved catalog drift`) and `mobile-session-catalog-refresh.spec.ts`
(`mobile-chrome`, grep `keeps catalog consent in one picker sheet`) passed with
host Playwright and retries disabled. Both kept the idle agent's execution
attached and required confirmation before Stop/Resume. Desktop and phone still
use their existing picker and confirmation surfaces.

### Revised acquisition implementation (2026-11-21)

The paragraphs after this section are historical generic-candidate evidence and
do not qualify task-owned provenance.

- **Provenance gate.** `sessionCatalogRecordSchema` accepts host candidates only
  with `source: "task_probe_v1"` and a complete `probe`. A missing or legacy
  source becomes a `context_unverified` rediscovery notice; an unsupported probe
  surface drops its list. Because every HTTP, boot and WebSocket parse uses the
  schema, no consumer can reinterpret legacy candidates. Behavioral RED: the
  existing projection kept the legacy record and stripped the new provenance;
  GREEN after the transform. Six affected frontend suites passed 44 tests,
  with fixtures migrated to the task-owned shape.
- **Mock fixture.** The mock agent answers a read-only `initialize` extension
  from its own catalog file and records a `catalog_probe` trace event. It opens
  no session (RED: invalid result before wiring; GREEN after).
- **Browser fixture.** The desktop catalog scenario no longer aligns GitLab
  credentials between the settings probe and the task, because candidates no
  longer depend on that equality. It asserts `source: task_probe_v1` and that
  helper processes emitted only `initialize`/`catalog_probe`. The Docker spec
  additionally asserts that no task probe provenance reaches an isolated
  executor.
- **Guidance.** The public profile guide describes per-session fresh readers,
  the qualified native capability, distinct task catalogs, notice-only cases and
  the 60-second fan-out bound. `i18n:check` and the new-code ratchet passed.
- **Browser collections.** After rebuilding the backend, fixtures, plugin
  package and `build:e2e` assets on cache-backed outputs, the final-source
  desktop collection (catalog, restart and profile discovery specs, project
  `chromium`) passed 22 tests in 7.9 minutes, and the phone collection (project
  `mobile-chrome`) passed 19 tests in 5.1 minutes. Inspected captures show the
  task-owned candidate marked **Requires session refresh**, the provider-only
  group, retained draft, and the phone confirmation with 44px actions.
- **Native proof.** The actual Codex 0.169.0 Local/Worktree experiment in Task 01
  ran through the real saved endpoint and native helper; two tasks received
  distinct task-owned catalogs while the editor reported a third.
- **Docker.** Still unavailable: no `docker`/`podman` binary or socket, and the
  install's Local Docker executor has no profile and points to a missing
  socket. `tests/docker/session-catalog-refresh.spec.ts` now also asserts that no
  task-probe provenance reaches the container, but it has not run. This remains
  the open external gate for this work order.
- **Root gates.** `make fmt` passed; its only rewrite outside this change
  (`apps/packages/plugin-sdk/sdk-release.json`) was restored to committed bytes.
  `make -k typecheck test lint` then ran once in a sanitized environment with
  `GOFLAGS='-p=2 -timeout=2h'`: typecheck, every backend package, CLI and
  script tests, backend `golangci-lint` (0 issues), harness, specification and
  architecture lint passed. Web tests passed 31,437 with 2 load timeouts in
  unrelated files (`scripts/lib/migrated-system-query-owner-wiring.test.ts`,
  `storage-maintenance-settings.test.tsx`); both files passed alone (66 tests).
  Oxlint flagged complexity 16 in the Docker spec after its new assertions; the
  record checks moved into `expectExecutorScopedNotice` and `make lint-web` then
  reported 0 warnings.

In progress with two open blockers: the real Docker run above, and the complete
web gate. The full root run recorded 2 web failures; the isolated 66/66 pass is
diagnosis, not a passing complete web or root gate.

Full-web diagnosis (2026-11-21). The retained root log shows both failures are
deadline-bound: the first cold ESLint config load in
`migrated-system-query-owner-wiring` took 19.6s against 15s, and the storage
test took 5.6s against 5s while neighbouring cases took 1.7-4.7s. One complete
retry then ran `make test-web` as the only gate from this task, with
`VITEST_MAX_WORKERS=4` (default 8), the default Node heap, unchanged selection
and unchanged deadlines. It finished in 1135s with 31,436 passed, 4 skipped and
3 failed. The original two passed. The new failures were also deadline-bound: two
cold ESLint loads (`tanstack-query-eslint-config`, `task-link-wiring`) over 15s,
and `ssh-failure-diagnostics`, whose fake-Docker read has a 1s limit and left no
output. Host load, sampled every 30s and including this run plus other agents'
services, averaged 11.85 (1-minute, peak 18.53) on 40 CPUs. The complete web gate
is still not passed. The remaining
cause is deadline-bound tests on a shared host with varying load. No assertion,
deadline or selection was changed.

Serialized retry (requested configuration): `make test-web` as this task's only
heavy job with `VITEST_MAX_WORKERS=1 RAYON_NUM_THREADS=1 TOKIO_WORKER_THREADS=1
GOMAXPROCS=1`, default Node heap, unchanged selection and deadlines. Result rc=2
in 1125s: 31,436 passed, 4 skipped, 3 failed. Two cold ESLint loads
(`eslint-i18n-config`, `migrated-system-query-owner-wiring`) exceeded 15s, and
`goal-section.test.tsx:135` saw the Set goal button still disabled immediately
after a name change. Sampled 1-minute load averaged 10.91 (peak 13.52). Wall time
matched the 4-worker run, so the cap did not measurably reduce suite contention.
Retries stop here.

The `goal-section.test.tsx:135` failure is a real pre-existing product bug, not
host load: a deterministic jsdom probe using React's real scheduler showed that
a name typed after the first-data commit but before the goal editor's passive
adoption effect is overwritten by `EMPTY_GOAL_FORM`. It has not been reproduced
in an actual browser. It is outside this change and is tracked by
[#5425](https://github.com/kdlbs/kandev/issues/5425) in a separate task; no
coordinator code or fixture was changed here. The two ESLint cold-load failures
each finished in 7-8s when run alone with `--testTimeout=120000`. That is
diagnosis only. The complete web gate remains unpassed: the #5425 failure plus
the two ESLint cold-load timeouts under load. Real Docker also remains open.

### Rebased verification (2026-11-22, HEAD after upstream `cef5eb5e61`)

The parent rebased this branch onto upstream `cef5eb5e61`, which includes the
#5425 goal-editor fix (#5430) and the picker configuration-feedback work (#5411).

- **Merge review.** The mode and model selectors run the `requiresRefresh`
  guards before `feedback.begin()`. The configuration-feedback and catalog-refresh
  slices both remain.
- **Browser collections on fresh builds.** The desktop catalog, restart,
  profile-discovery, model-selector and configuration-feedback specs passed 36
  and failed 1. The phone equivalents (including mode mismatch) passed 25. The
  failure was real: the upstream `session-configuration-feedback.spec.ts` first
  launch of a `prepare_session` task failed with `catalog discovery startup owner
  changed`. Temporary diagnostics, since removed, showed that the executor row was
  still `prepared`, and the starting and terminal catalog owner queries admitted
  only `starting`, `running` and `ready`. A repository regression
  (`prepared-execution`) failed on SQLite before the fix. Commit `76d69821c4`
  admits `prepared` for startup and terminal ownership only; live publication
  still requires `running` or `ready`. The SQLite and PostgreSQL catalog
  contracts passed afterwards. On rebuilt binaries the desktop feedback spec
  passed 3/3 and the phone spec 2/2. The other 33 desktop cases ran on the
  pre-fix binary; the fix changes only these two SQL predicates.
- **`make fmt`** made no changes.
- **`make -k typecheck test lint`**, run once with PostgreSQL enabled, failed.
  The causes, exactly:
  - Typecheck ran out of memory at the default Node heap. A rerun with the
    5 GiB heap used by the earlier passing root run passed.
  - Backend: every package passed except four.
    - `office/routines` (3 PostgreSQL tests: `relation "tasks" does not exist`).
    - `secrets` (6 PostgreSQL transfer tests).
    - `sentry` (`TestPostgresStoreSchemaReplay`).
    - `orchestrator` (`TestStepCompletionOutcome_SupersededConsumerRetryThroughHandler`).
    The office, secrets and sentry packages are untouched by this branch. Their
    failures reproduce on a pristine `cef5eb5e61` extraction, including on a
    freshly created database. The orchestrator case passed 3/3 alone on both
    trees.
  - Web: 31,894 passed, 4 skipped and 11 failed, all on time limits. Eight are
    in `linear-watch-dialog-lifetime`, two in `sentry-watch-dialog-lifetime`,
    and one is the `migrated-system-query-owner-wiring` ESLint cold load.
    `goal-section.test.tsx` passed 17/17. Run alone, the three files passed
    91/91; that is diagnosis only.
  - CLI and script tests, backend `golangci-lint` (0 issues), and harness,
    specification and architecture lint passed.
  - Web lint failed: `model-selector-composed-config.test.tsx` reached 602
    lines. Commit `eebe4c5b78` adds the repository's file-level test
    `max-lines` exemption, and `make lint-web` then reported 0 warnings.
- **Docs.** `list-docs.py validate` (461 decisions, 2091 specifications),
  `lint-spec-files` tests and `--all`, public docs (63 tests, 56 pages),
  `git diff --check` and pr-docs coverage (`covered`) passed.

The complete backend and web gates remain unpassed. Backend has pre-existing
upstream PostgreSQL failures plus one orchestrator case that failed in the
aggregate and passed alone. Web has time-limit failures under shared-host load.

### Real Docker run (2026-11-25, at the commit now rebased as `f6bea6712d`)

The containers project ran `tests/docker/session-catalog-refresh.spec.ts` against
a real Docker 29.1.3 daemon (data root on the cache drive) and passed 1/1 in
2.8 minutes with no retries. It built the repository's unchanged
`kandev-agent:e2e` image. APT inside that build reached Debian through the host
APT cache, via a Docker client-config `httpProxy`; neither the repository nor
the test changed. The run verified the following:

- The saved refresh left an `executor_scoped` notice with no candidates and no
  task-probe `source` or `probe`.
- The execution was unchanged.
- The host-only model was absent.
- Consented refresh stopped and resumed the session in the same environment and
  executor profile, loaded the original native session ID, created no new
  session and did not replay the prompt.
- The draft, runtime configuration and messages were retained.
- The provider then advertised `Profile env host-only-new`, and selecting it
  updated the session.

The executor-notice and rediscovered captures were inspected. Earlier attempts
failed in image setup only, because registry and Debian egress was blocked; no
product step ran in those attempts. The real Docker gate is now passed. The
complete backend and web aggregate gates above remain unpassed.

### Remaining aggregate failures: root causes (2026-11-26)

None of the remaining aggregate failures is caused by the catalog change. Each
is pre-existing, and none was edited on this branch except the timeout revert at
the end.

1. **Fixture DSN-format mismatch (`secrets`, 6 PostgreSQL tests).**
   `openPGWithConns` appends ` options=-csearch_path=<schema>`, which works only
   for key=value DSNs. The local URL DSN swallowed it, so the tests shared one
   schema and hit duplicate keys. They pass with a key=value DSN, the form CI
   uses.
2. **PostgreSQL 18 `23001` product gap (`sentry`
   `TestPostgresStoreSchemaReplay`).** `db.IsForeignKeyViolation` matches only
   SQLSTATE `23503`. PostgreSQL 18.6 reports `23001` for `ON DELETE RESTRICT`
   (reproduced in psql), so `DeleteInstance` returns a raw error instead of
   `ErrInstanceInUse`. CI pins PostgreSQL 16.
3. **Missing referenced table in the `office/routines` fixture (3 PostgreSQL
   tests).** The fixture creates only the settings and office schemas, but
   office tables reference `tasks(id)`. SQLite tolerates the missing table;
   PostgreSQL rejects it. CI never runs this package with a PostgreSQL DSN.
4. **Orchestrator event-count race
   (`TestStepCompletionOutcome_SupersededConsumerRetryThroughHandler`).** It
   failed 2 of 300 runs under CPU contention. In every case the extra
   `task_session.state_changed` came from the asynchronous
   `launchProcessOnEnter` waiting event after the move to step2, and the
   assertion counts all subjects.
5. **Slow tests under load (Linear/Sentry `*-watch-dialog-lifetime`).** Run
   alone, cases take 2.1–3.9 seconds against a 5-second limit. Commit
   `4ad7a8fe56` had raised three cases to `10_000` milliseconds; this branch now
   reverts them to upstream bytes. One run of both files afterwards (1-minute
   load about 2–4): Sentry passed 20/20; Linear failed 1 of 28. The failure was
   `create scope switch preserves portable fields and clears captured scoped
   selections` at 5621 ms, one of the reverted cases.
6. **ESLint cold load (ESLint wiring tests).** The first configuration
   resolution takes 4.0–7.3 seconds alone and over 19.6 seconds under aggregate
   contention, against a 15-second limit.

### Rebased re-verification (2026-11-26, upstream `f675a554a5`)

The branch was rebased onto upstream `f675a554a5` (56 new commits). Upstream
split the AGENTS trees into `STORE-STRUCTURE.md` and `API-GUIDANCE.md`; the
catalog lines moved there. The mode selector keeps upstream's Pi thinking-level
handling, now in `mode-selector-state.ts`, alongside the catalog projection.

One sequential run on fresh builds:

- **Browser and Docker specs.** Desktop (catalog, restart, profile discovery,
  model selector, picker feedback) passed 37/37. Phone (equivalents plus mode
  mismatch) passed 25/25. The real Docker catalog spec passed 1/1.
- **`make fmt`** made no changes.
- **`make -k typecheck test lint`** ran once with the 5 GiB Node heap and
  PostgreSQL through a key=value DSN (as CI uses), and returned rc=2.
  - Typecheck, CLI and script tests, backend `golangci-lint` (0 issues), web
    lint (0 warnings), and harness, specification and architecture lint passed.
  - Backend: every package passed except `office/routines` (item 3: three
    PostgreSQL fixture failures) and `sentry` (item 2: PostgreSQL 18 `23001`).
    `secrets` (item 1) and the orchestrator test (item 4) passed.
  - Web: 32,082 passed, 4 skipped and 3 failed, all on time limits. The Linear
    `create scope switch …` case took 5104 ms (item 5). The ESLint cold loads
    took 18.7 s (`tanstack-query-eslint-config`) and 27.5 s (`task-link-wiring`)
    (item 6). `goal-section` passed.

Every remaining failure is one of the pre-existing, non-catalog causes listed
above. The complete aggregate gate remains unpassed.

### Rebased re-verification (2026-11-27, upstream `6388b86453`)

The branch was rebased onto upstream `6388b86453` (23 further commits). Upstream
added shared `streams.ConfigOptionsSource*` constants, so the duplicate local
constant was removed and catalog enrichment now uses the shared keys. Build,
vet, gofmt and the ACP adapter package passed.

One sequential run on fresh builds (sampled 1-minute load peaked at 45.9):

- **Browser and Docker specs.** Desktop passed 38/38, phone passed 26/26 and the
  real Docker spec passed 1/1.
- **`make fmt`** again reformatted only `apps/packages/plugin-sdk/sdk-release.json`,
  which was restored to committed bytes.
- **`make -k typecheck test lint`** returned rc=2.
  - Typecheck, CLI and script tests, backend `golangci-lint` (0 issues), web
    lint (0 warnings), and harness, specification and architecture lint passed.
  - Backend: every package passed except `office/routines` (item 3) and
    `sentry` (item 2).
  - Web: 32,623 passed, 4 skipped and 8 failed, all load-bound.
    - Item 6: four ESLint cold loads took 16.3–22.8 s.
    - Item 5: two Linear cases timed out at 5506 ms and 5868 ms. A third Linear
      case did not find its dialog within the default query wait (3920 ms
      total).
    - Item 5: one Sentry case timed out.
    - `storage-maintenance-settings` timed out at 6172 ms.

No catalog test failed. The complete aggregate gate remains unpassed for the
recorded non-catalog causes.

### Review round 2 fixes (2026-11-27)

- **Mode picker for models-only providers.** A current provider record without a
  supported mode surface no longer produces an empty "Unknown" mode trigger.
  With no host mode candidates and no current mode, the projection returns the
  original state: it stays hidden for Codex app-server and mode-less ACP agents.
  A current mode still remains visible and disabled when the surface is
  unsupported, and an empty projected list renders nothing. Behavioral RED: the
  trigger rendered for `mock-agent` and `codex-app-server` models-only providers.
- **Stale provider records (scope decision).** A provider record is projected only
  as the current owner's evidence. When the current owner is proven (the
  settings source matches the live execution) and differs from the record's
  owner, the record is ignored. A failed start or an earlier ACP v1 launch
  therefore cannot disable the live choices of a later launch whose transport
  never publishes discovery, such as acpv2; acpv2 discovery itself is not
  implemented. While the owner is unproven (the live execution has moved past
  the settings source), the record still retires choices instead of reviving a
  possibly stale live list. The existing "does not revive a previous provider's
  choices" test covers that path. Behavioral RED: a previous-owner record hid the
  live `Provider only` model and the live modes.
- **New-owner settings reservation.** `reserveCatalogSettingsSource` merged the
  new owner's identity into the previous execution's ACP settings snapshot. The
  previous `current_mode_id`, `current_model_id`, lists and
  `config_options_settled=true` were therefore relabelled as the new owner's, and
  the merge also zeroed the previous generation counters. A different source now
  starts a fresh snapshot with the new identity and policy. It keeps only the
  durable `catalog_discovery` availability record, as the event projection does
  on owner change; consumers scope that record by its own owner. Same-source
  re-entry stays a merge. RED on SQLite and PostgreSQL showed the old mode, the
  settled flag and the lists after `Begin`. An orchestrator RED (run against the
  previous implementation) showed the new owner's unsettled `session_models`
  report persisting as settled with `old-mode`.

### Review round 3 fixes (2026-11-27)

- **Generic static modes after discovery.** The round-2 projection returned the
  original selector state when a provider record applied but advertised no
  modes, offered no host candidates and had no current mode. That state is built
  from the generic profile's static modes, so an "Unknown" trigger offered
  enabled, unadvertised modes and called `setSessionMode` for them. Such a
  projection now returns nothing for both current and unproven owners. A current
  mode still goes through disabled retention.
  - RED: with seeded `settingsAgents` and `model_config.available_modes`, the
    failed, unsupported and models-only outcomes rendered the trigger on desktop
    and phone (6/6 failures).
  - GREEN: no trigger, no "Static A", and no `setSessionMode` call.
- **Selection-preservation assertions.** The round-2 assertions compared an
  absent `current_model_id` with an absent one. Both orchestrator tests keep the
  post-`Begin` check that the previous model is not relabelled, then write a
  same-owner selection (`owner-selected-model`) and assert that availability and
  settlement leave it unchanged. Sensitivity: a temporary mutation that rebuilt
  the ACP snapshot in `PersistSessionCatalogAvailability` made both tests fail
  (expected `owner-selected-model`, got nil), and it was reverted.
- **Same-owner reservation merge.** Round 3 kept the merge on the claim that
  recovery reaches it: `restoreRecoveredSessionSettingsSource` writes the same
  execution's snapshot at the next generation and no catalog launch marker. The
  claim was wrong, and so was the test, which called `Begin` with that restored
  owner directly. See round 4 below. The duplicate `catalogDiscoveryMetadataKey`
  now uses `sessioncatalog.ProviderMetadataField`.

### Review round 4 fix (2026-11-28)

Review round 4 found no blockers. It showed that the round-3 merge is
unreachable in production.

- **Why it is unreachable.** `InitializeAndPromptWithLayers` takes its catalog
  owner from `execution.startupAttemptSnapshot()` (`session.go:615`).
  `restoreSessionSettingsSource` sets that counter to the restored generation G'
  (`types.go:1107`). Every production path into ACP initialization advances the
  counter first:
  - `startAgentProcess` → `bindPassthroughStartupOrBegin` →
    `beginStartupAttemptWithID` (`manager_startup.go:200`,
    `manager_passthrough_reuse.go:47`); its live-passthrough return is PTY-only
    and never reaches ACP initialization;
  - the managed-runtime retry, `beginStartupRecoveryWithCancel`
    (`managed_runtime_startup.go:569`);
  - restart, `beginStartupAttemptPreservingIdentity`;
  - workspace rebind.

  Recovered executions are adopted already initialized. The next `Begin` owner is
  therefore G'+1 and never matches the stored source, while same-owner re-entry
  returns early on the launch marker.
- **Change.** `reserveCatalogSettingsSource` always builds a fresh snapshot: the
  owner identity and policy plus the retained provider availability. The merge
  branch and the restored-owner scenario are deleted.
- **Test.** The test now covers what production does: a second `Begin` by the
  same owner returns the existing launch and leaves that owner's reported
  selection and settled flag untouched. The new-owner red/green coverage is
  unchanged.

### Review round 6 fixes (2026-11-28)

Review round 6 found one blocker and two suggestions.

- **Blocker: the saved refresh outlived the server write timeout.** The
  synchronous `POST /api/v1/agent-profiles/:id/model-catalog/refresh` runs the
  forced saved probe (up to `hostutility.ProbeTimeout`, 60s) and then the session
  fan-out (up to `sessioncatalog.TaskProbeFanoutTimeout`, 60s). The server-wide
  write timeout defaults to 30s, so a slow refresh dropped its connection and
  the editor reported a failed discovery. The handler now extends its write
  deadline by `controller.ProfileCatalogRefreshResponseBudget`. That budget is
  the probe bound plus the fan-out bound plus a 30s margin, the same pattern
  that `handlers/update_status_deadline.go` uses. The probe and fan-out bounds
  are now exported shared constants rather than private duplicates. The web
  client `refreshAgentProfileCatalog` uses `fetchJson`, which sets no client
  timeout, so the web code needs no change.
  - RED: `TestSavedProfileCatalogRefreshOutlivesServerWriteTimeout` uses a
    100ms server `WriteTimeout` and a profile read that takes 300ms. It failed
    with `saved refresh lost its response: ... EOF`.
  - GREEN: the client receives 200 with the `devin-acp` discovery result.
- **Suggestion: publication failures were not logged.** The orchestrator now
  logs one Warn for each failed session, with `profile_id`, `task_id`,
  `session_id`, `execution_id`, a stable `reason`, and a sanitized `cause`. The
  reasons are `execution_evidence_failed`, `fanout_deadline`, and
  `commit_failed`. The controller logs one aggregate Warn with `profile_id`,
  `agent`, `reason`, and `cause`. Its reasons are `publisher_unavailable`,
  `precheck_fence`, and `fanout_failed`. `sessioncatalog.FailureCause` maps an
  error to `none`, `deadline_exceeded`, `canceled`, or `error` and never emits
  error text. Logs carry no environment, argv, paths, or catalog content.
  - RED: `TestSavedRefreshDoesNotPublishDraftOrFailedProbe` failed with
    `publication failure logs = 0, want one aggregate entry`.
    `TestSessionCatalogRefreshBoundedAuthorizedPartialPublication` failed with
    `"[]" should have 1 item(s), but has 0`.
  - GREEN: both pass. Both also assert that the injected `TOKEN=` error text
    appears in no logged message or field. `TestFailureCauseNeverExposesErrorText`
    covers the classifier.
- **Suggestion: the public doc described the retired raw-observation
  publication.** `docs/public/websocket-api.md` now states the current contract:
  - the saved probe only gates publication;
  - each qualifying authorized Local/Worktree session gets its own
    `task_probe_v1` read;
  - every other session gets a rediscovery notice;
  - saved choices are never published.

  It also lists the record `reason` values and states that the response can
  take longer than ordinary requests.

Verification: `go test -tags fts5 -count=1` passed for `sessioncatalog`,
`settings/handlers`, `settings/controller`, `hostutility`, and the orchestrator
run `-run 'TestSessionCatalog|Catalog'`. `validate-public-docs.mjs` validated
56 pages, and its 63 tests passed. `list-docs.py validate`,
`lint-spec-files.py --all`, `git diff --check`, and `scripts/lint-go-changed`
on the changed Go files (`0 issues`) passed.

### Review round 7 fixes (2026-11-28)

- **Superseded refreshes kept probing, and busy became a false failure.**
  `beginCatalogRefresh` only bumped the generation, so a superseded or fenced
  refresh kept starting task probes that could never commit. agentctl admits
  one helper per instance and answers 429 (`ErrTaskProbeBusy`) to the next, and
  `taskProbeProjection` recorded that as `task_discovery_failed`. An overlapping
  current refresh could therefore replace valid `task_probe_v1` candidates with
  a false failure.
  - **Cancellation.** Each profile flight now owns a cancel func
    (`catalogRefreshFlight`). `beginCatalogRefresh` cancels the predecessor, and
    `beginCatalogProfileMutation` cancels the flight it fences. Publication runs
    under the flight context; the saved probe keeps the request context, so the
    stale request still answers.
  - **Busy outcome (skip, not retry).** `acquire` returns `ErrTaskProbeBusy`
    instead of a projection. `publishSession` writes nothing, keeps the prior
    record, logs `reason=helper_busy`, and marks the publication failed.
    AC-AGENTS-SESSION-CATALOG-001.7 keeps honest notices for the target's own
    unsupported or failed discovery and forbids one success from concealing
    another target's failure. Busy is neither: the target produced no result,
    so a failure record would be false, while the failed publication keeps the
    partial result visible. The task-discovery design already forbids automatic
    retries. A successor reaches the fan-out only after its own saved probe, by
    which time the cancelled helper has normally been reaped.
  - **Acquire deadline.** `sessioncatalog.TaskProbeAcquireTimeout` =
    helper timeout (15s) + `TaskProbeHelperReapTimeout` (5s) +
    `TaskProbeHelperWaitDelay` (2s) + 3s margin. agentctl's
    `catalogHelperReapTimeout` and `catalogHelperWaitDelay` now alias the shared
    constants. `TaskProbeFanoutTimeout` is unchanged, so
    `ProfileCatalogRefreshResponseBudget` is unchanged.
  - RED: `TestSavedProfileCatalogRefreshCancelsSupersededFanout` failed in both
    the `refresh` and `saved mutation` subtests with
    `in chain: "superseded fan-out kept running"`.
    The first draft of the overlap test, which expected a retry, committed
    `["task_discovery_failed", "new_candidates", "new_candidates"]` on the old
    code. `TestSessionCatalogRefreshBusyHelperKeepsPriorRecord` failed with
    `An error is expected but got nil`. The overlap test was then rewritten for
    the skip outcome as `TestSessionCatalogRefreshBusyHelperFromSupersededFanout`;
    the mutation below proves the final version.
  - GREEN: all three pass. The overlap test asserts that the cancelled stale
    fan-out never probes `own-002` and that each busy session gets one call
    with no retry. The busy sessions keep their revision-1 `task_probe_v1`
    records, the free session gets its fresh revision-2 record, no
    `task_discovery_failed` event is committed, and the current refresh
    returns an error. The table row that mapped busy to `task_discovery_failed`
    is removed.
  - Sensitivity: a temporary mutation that disabled the busy branch in `acquire`
    made both orchestrator busy tests fail with
    `An error is expected but got nil`. It was reverted.
- **Public doc gaps.** `docs/public/websocket-api.md` now lists the settlement
  reasons `discovery_complete`, `unsupported` and `failed`, and states that only
  `host_candidates` records carry top-level candidate `models`/`modes`/`catalog`.
  Settled records carry `result`, the owner-correlated provider discovery,
  which is provider evidence and not host candidates. The saved-refresh section
  describes the busy and supersession outcomes. The task-discovery system
  design records the acquire bound, supersession cancellation, and busy
  outcome.

### Review round 9 fixes (2026-11-28)

Review round 9 found one blocker. The checkpoint commit `4ad7a8fe56`
resolved a stale rebase by deleting or weakening regression tests for
behavior this branch does not change. Coverage is restored from upstream
`8e0d003da8`; only mocks change where the composer now needs a real store.

- **Restored cases.**
  - `chat-input-area.test.tsx`: `projects the derived %s input mode on the
    composer surface` (direct and queue), `resolveInputPlaceholder invites
    queueing while a clarification remains pending`, `ChatInputArea proceed
    visibility keeps proceed hidden until durable clarification hydration
    clears`, and `useChatPanelHandlers can disable the global focus shortcut
    for embedded panels`. The store mock now uses `createAppStore()`. The
    catalog-refresh composer case moved to
    `chat-input-area-catalog-refresh.test.tsx`, which keeps the base file under
    the 600-line limit.
  - `selector-trigger-class.test.tsx`: `forwards custom trigger classes to the
    model selector trigger`, `subscribes only to the active session model
    entry`, and `forwards custom trigger classes to the mode selector trigger`.
    The store mock now uses `createAppStore()`.
  - `agent-setup-fields.test.tsx`: the onboarding refresh-button case is now
    `publishes the saved catalog when refreshing an unchanged saved profile`.
    It asserts `refreshAgentProfileCatalog("profile-1")` and no second probe.
    Onboarding has no editable launch settings, and a model-only dirty draft
    still publishes the saved catalog. A dirty-draft probe case therefore has
    no reachable onboarding path. The pure-probe boundary stays covered by
    `use-profile-capability-discovery.test.tsx`.
- **Reverted to base content.** These files are now byte-identical to
  `8e0d003da8`: `worktree/manager_refresh_lock_test.go`,
  `mcpconfig/cursor_auth_bridge_test.go`, `e2e/helpers/seed-repository-origin.test.ts`,
  `lib/http-git-server.test.ts`, and `gitlab/watch-dialog-ownership.test.tsx`.
- **Rest of the branch test diff.** Every other modified test file only adds
  catalog cases or store fields that the catalog slice needs, except
  `mcp_session_result_test.go`, which follows the
  `LoadSessionWithResult`/`ResumeSessionWithResult` signature change. Round 9
  wrongly kept the interrupted-turn rewrite in
  `e2e/tests/session/session-tab-restart.spec.ts` as intentional; review round
  10 restored the replaced base case (see "Review round 10 fixes").
- **Pre-existing environmental failures.** These tests fail identically on an
  untouched `8e0d003da8` worktree in this environment (git 2.53.0):
  - `TestCreateWorktree_RefreshLockPolicy` (two strict-refresh subtests): the
    error lacks the `lock contention` text.
  - `TestAggregateCursorMCPAuthExcludesLegacyConfiguredTaskRootSlug`: the
    legacy task slug is aggregated.
  - `seed origin ownership > preserves Git failure evidence when an explicit
    refresh fails`: git reports `reference already exists` rather than
    `cannot lock ref`.
  - In the combined requested Vitest run, `watch-dialog-ownership.test.tsx`
    (two to four cases) and `chat-input-area-context-submission.test.tsx` hit
    the 5s default timeout under load. The same combined run on the base
    worktree times out the same way. Both files pass when run alone on this
    branch.

Verification: the requested Vitest set ran 2,590 tests; only the failures
listed above failed. The isolated run of the onboarding, seed-origin, GitLab
watch-dialog and context-submission files failed only the seed-origin case.
`go test -tags fts5 -count=1 ./internal/worktree/ ./internal/agent/mcpconfig/`
failed only the two base-identical tests. `tsrs --noEmit --fast`,
`oxlint --deny-warnings` and `prettier --check` on the changed web files, and
`scripts/lint-go-changed` on the two Go files (`0 issues`), passed.

Follow-up fix in this round: onboarding built `savedLaunchSettings` without
`mode` but passed the saved mode in the discovery profile. For a saved profile
with a non-empty mode, `savedPublicationProfileId` therefore saw a mode-only
difference, and Refresh fell back to a pure probe instead of the saved
publication. `buildAgentSettings` now includes `mode` in
`savedLaunchSettings`, matching `savedProfileLaunchSettings` in the settings
editor; the separate `savedMode` field is removed and the discovery profile
reads the mode from the saved launch settings. The canonical comparison is
unchanged.

- **RED/GREEN.** `agent-setup-fields.test.tsx` adds `publishes the saved
  catalog for a saved profile with a mode (%s)` for an unchanged profile and a
  model-only draft, both built through `buildAgentSettings` with `mode: "plan"`.
  Before the fix both failed (`refreshAgentProfileCatalog` called 0 times);
  after it both pass, together with the existing unchanged-profile case.
- **Checks.** Vitest on `components/onboarding`, `hooks/domains/settings` and
  `components/settings/profile*` passed 96 files (783 tests).
  `tsrs --noEmit --fast`, `oxlint -c oxlint.config.mjs --deny-warnings` and
  `prettier --check` on the three changed files passed.
- **Browser.** On a fresh managed host build, `onboarding-agent-setup.spec.ts`
  (project `chromium`) passed 6 tests. One of them, `opens the install catalog
  from a first run with no installed agents`, was flaky: the first two attempts
  timed out waiting for the install catalog button, and the third passed. That
  case marks every agent unavailable and renders no setup fields, so it does
  not reach the changed code. `mobile-onboarding-dialog.spec.ts` (project
  `mobile-chrome`, same build) passed 1 test. Neither spec clicks Refresh, and
  the seeded mock profile has an empty mode. They cover the saved-context
  auto-probe and the model and config edits in the same discovery path.

### Review round 10 fixes (2026-11-28)

Review round 10 found one blocker. The branch had replaced the base test
`keeps history and recovery available after restarting an interrupted turn`
in `e2e/tests/session/session-tab-restart.spec.ts` with a
`--fail-on-resume` variant. After that, no E2E covered restart of an
interrupted turn with a successful native restore, which
AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.21 and the no-replay invariant behind
AC-AGENTS-SESSION-CATALOG-002.3 depend on. The two earlier justifications were
wrong. The contract does require the block after a successful restore, and
the spec is desktop-only, so a phone failure could not apply.

- **Restored case.** The base test is back from `8e0d003da8` as an additional
  test, with two changes. Its launch waiter now matches only the explicit
  Resume (`session_id`, `intent === "resume"`, no `activation_source`). The
  legacy failed-session-banner wording is replaced by the shipped
  `user-message-delivery-blocked` element plus an enabled
  `recovery-resume-button`. It keeps the `unknown_prompt_outcome` check on a
  launch rejection, the persisted `unknown_prompt_outcome` block, retained
  history and the exact single Stop and single Resume for the target.
- **Rejection case.** The native-restore-rejection test remains separate. Its
  waiter now accepts only the rejection that the failed native restore
  produces, the orchestrator's post-resume readiness failure surfaced by
  `orchestrator/handlers/handlers.go`:
  `Failed to launch session: session not ready after resume: session failed: The agent could not start.`
  It also asserts that the launch rejects. The persisted
  `unknown_prompt_outcome` block is still asserted separately.
- **Coverage audit.** `git diff 8e0d003da8 HEAD -- apps/web/e2e` modifies one
  existing file, `session-tab-restart.spec.ts`; every other changed E2E file
  (the five `session-catalog-*` helpers, the desktop, phone and Docker catalog
  specs) is new. No base E2E file is deleted, and no other base case is
  replaced or weakened.
- **Browser.** On a fresh managed host build (project `chromium`), the
  restored successful-restore case passed on its first attempt. The rejection
  case with a waiter that required `unknown_prompt_outcome` in the launch
  rejection failed all four attempts, which identified the actual rejection
  string above. With the exact-string waiter, the whole spec passed 7 of 7
  (3.1m), with no retries.
- **Checks.** `oxlint -c oxlint.config.mjs --deny-warnings`,
  `prettier --check` and `node scripts/check-new-e2e-sleeps.mjs` passed.

### Review round 12 fixes (2026-11-28)

Review round 12 made two suggestions; both are applied.

- **Startup legacy-candidate retirement removed.** Every backend start ran
  `RetireLegacySessionCatalogCandidates`, which did a synchronous paged
  `metadata LIKE '%"profile_catalog_refresh"%'` scan over all task sessions,
  with a 30-second bound. The scan never became a no-op, because retired and
  task-probe records keep the key. Upstream `8e0d003da8` has no session catalog
  record, so only this branch's unmerged checkpoints wrote generic-origin
  candidates. Boundary check before removal: no backend reader offers choices
  from the record. Settlement (`settleCatalogDiscovery`) discards its
  candidates. Notice and launch bookkeeping read only revision and disposition.
  `catalogProjectionMatches` compares `Source`, so a legacy record cannot
  suppress a fresh `task_probe_v1` publication. Selectable choices exist only
  in the browser. There, `sessionCatalogRecordSchema` demotes host candidates
  without complete `task_probe_v1` provenance on every boot, HTTP and WebSocket
  parse. No backend read guard was therefore needed. The following were
  removed: the startup call in `backendapp/main.go`, its wrapper and interface
  in `backendapp/session_catalog_refresh.go`, the repository code in
  `session_catalog_legacy.go`, its SQLite and PostgreSQL tests, and
  `Observation.TaskOwnedCandidates`, which only that code used. The
  orchestrator eligibility test now asserts `Source` and `Probe` directly.
- **AC-001.8 evidence.** The read-time refusal tests now carry
  `@covers AC-AGENTS-SESSION-CATALOG-001.8`. The WebSocket case is
  `lib/ws/handlers/session-catalog-refresh.test.ts`. A new stored-metadata
  reload case, `session-model-hydration.test.ts`, checks that a stored
  generic-origin record hydrates as a same-revision `context_unverified` notice
  with no models, modes or catalog. Provider choices and runtime configuration
  stay unchanged. Mutating the schema to keep probe-less host candidates failed
  both cases; restoring it passed both. The design and Task 01 now describe
  read-time refusal instead of startup retirement.
- **Stale commit references.** Four references to pre-rebase commits were not
  ancestors of HEAD. Each was matched by its unique subject and replaced with
  the branch's own commit: `76d69821c4` (prepared startup owners), `eebe4c5b78`
  (selector fixture lint), `f6bea6712d` (the Docker-run HEAD) and `4ad7a8fe56`
  (the checkpoint). Every remaining commit-shaped token in the plan and task
  docs is either an ancestor of HEAD or an external identifier.
- **Checks.** These all passed:
  - `go build ./...` and `go vet` on the touched packages.
  - `scripts/lint-go-changed` on the touched packages (0 issues).
  - `go test -tags fts5 -count=1 -run 'Catalog|Startup'` for
    `task/repository/sqlite`, `orchestrator` and `backendapp`.
  - Vitest for both affected files (10/10).
  - `oxlint --deny-warnings` and `prettier --check`.
  - `list-docs.py validate`, `lint-spec-files.py --all` and `git diff --check`.

  Correction (review round 13): `docs/public/websocket-api.md` described
  `context_unverified` as marking "retired legacy candidates", a server
  rewrite that no longer exists. The public contract now states that the
  server does not rewrite stored records, and that clients must treat a
  `host_candidates` record without `source: "task_probe_v1"` and a complete
  `probe` as a same-revision `context_unverified` notice, ignoring its
  candidates and any surface that is not present and supported.

### Review round 15 fixes (2026-11-28)

Review round 15 made five suggestions; all are applied.

- **Unexported commit guard.** `ProfileCapabilityResult.CommitIfCurrent` is now
  the unexported `commitIfCurrent`; `Manager.CommitProfileCapability` is its
  only caller. `TestSavedProfileCatalogRefreshRuntimeCurrency` exercises
  `Manager.CommitProfileCapability` directly and the test-only
  `catalogProbeCommitter` interface is gone. It still asserts that
  invalidation and a newer probe reject an older result and that a fresh probe
  commits.
- **Candidates stored once.** `taskProbeProjection` stored each candidate twice:
  in `Probe` (full choices and catalog) and in the top-level `Models`, `Modes`
  and `Catalog`. No reader uses `probe.*.choices` or `probe.*.catalog`; the
  browser reads only `probe.outcome` and per-surface `present`/`supported`.
  The digest still covers the full result. `Probe` now keeps only `outcome`,
  `generation` and per-surface `present`/`supported`, through
  `taskProbeSupport`. Consumer audit: `catalogProjectionMatches` compares the
  digest, not `Probe`. Settlement clears `Probe`. The repository CAS compares
  whole JSON values and never validates `Probe`. `ValidateDiscovery` is not
  applied to stored records, and it accepts empty supported surfaces anyway.
  The web `sessionCatalogSurfaceSchema` already allows `choices: null` and no
  `catalog`. RED: `TestSessionCatalogRefreshTaskProbeOutcomes` expected the
  stripped probe and the top-level catalog, and failed on the persisted
  record's probe choices and catalog. GREEN after the change. The web fixtures
  in the WebSocket, hydration-restart and both selector tests now use the
  stripped wire shape and still project the same candidates. The desktop E2E
  asserts that the published record's probe has `choices: null`.
  `docs/public/websocket-api.md` describes `probe` as a support summary.
- **No-op E2E release removed.** `releaseBackend` (field, no-op definition,
  its try/catch and the cleanup `finally`) is gone.
  `cleanupSessionCatalogScenario` deletes only the task and profile. No caller
  referenced the field.
- **Timeout copy.** `docs/public/agents-and-profiles.md` now says checking ends
  with an unavailable status, the notice stays, and the user can choose
  **Refresh session** again, matching `sessionCatalogUnavailable`.
- **Explicit refresh in the executor notice.** AC-001.5 requires the notice to
  say that checking this executor needs an explicit session refresh.
  `sessionCatalogNoticeExecutor` is now "The saved profile was refreshed.
  Refresh this session to check this executor's own choices." in en, with
  ja, ko, pt-pt and zh-cn translated, zh-hk and zh-tw from `i18n:zh-hant` and
  pseudo from `i18n:pseudo`. Unrelated drift that both generators rewrote was
  reverted. No unit or E2E test pinned the old text.
- **Checks.** These all passed:
  - `go build ./...` and `scripts/lint-go-changed` on the touched Go files
    (0 issues).
  - `go test -tags fts5 -count=1` for `agent/hostutility` and
    `common/sessioncatalog`, and with `-run Catalog` for `orchestrator`,
    `task/repository/sqlite` and `agentctl/server/process`. PostgreSQL was not
    rerun: the CAS compares whole JSON values and the stored shape only drops
    nested probe choices.
  - Vitest for eight catalog files (hydration, WebSocket, restart hook,
    composer, both selector tests, notice, reconciler): 61/61.
  - `tsrs --noEmit`, `oxlint --deny-warnings` (main, i18n and e2e-sleeps
    configs), the e2e sleep ratchet, `prettier --check`, `i18n:parity` and
    `i18n:check`.
  - `validate-public-docs.mjs`, `list-docs.py validate`,
    `lint-spec-files.py --all` and `git diff --check`.
  - On a fresh managed host build, `session-catalog-refresh.spec.ts`
    (`chromium`) passed 13/13 and `mobile-session-catalog-refresh.spec.ts`
    (`mobile-chrome`) passed 11/11. An earlier run against a backend binary
    built without the projection change failed the new assertion with the
    full probe choices, which confirms that the E2E detects the stored shape.

### Review round 16 fixes (2026-11-29)

- **Category-only settlement logs.** `logCatalogSettlementFailure` no longer
  logs error text. Each caller passes a stable reason (`availability_failed`,
  `provider_delivery_failed`, `settlement_failed`,
  `settlement_delivery_failed`, `provider_advertisement_failed`) and the log
  records `sessioncatalog.FailureCause(err)` plus the existing correlation ids.
  A scan of the branch diff under `apps/backend` and `apps/agentctl` found no
  other catalog log that carries `zap.Error` or raw error text.
- **Test.** `TestSessionCatalogSettlementFailureLogsCategoryOnly` injects
  `TOKEN=private-storage-detail` into settlement and availability storage. It
  failed before the fix (no `reason` field) and passes after it.
- **Checks.** `go build ./...`, `go test -tags fts5 ./internal/orchestrator -run
  Catalog`, `scripts/lint-go-changed` (0 issues), `list-docs.py validate` and
  `git diff --check` passed.

### Review round 19 fixes (2026-11-29)

Review round 19 made three suggestions; all are applied.

- **Rationale moved to an ADR.**
  [ADR-2026-11-29-session-catalog-task-context-discovery](../../decisions/2026-11-29-session-catalog-task-context-discovery.md)
  records the saved-only gate, the fresh sealed per-session task probe,
  exact-version capabilities, notice-only remote/isolated/unknown executors,
  candidates without provider authority and consented restart. It also records
  the rejected alternatives with their evidence: generic settings-probe
  transfer, the installer-digest predicate, launch-context attestation,
  universal notice-only and automatic restart. The surviving facts of the
  superseded attestation proposal are in the ADR, and
  `session-catalog-launch-context-evidence.md` is deleted. Both catalog designs
  lost their evidence, rejected-alternative and superseded-feasibility sections
  and now link the ADR under Related decisions. Links in `plan.md` and Task 01
  point to the ADR, including a Task 01 anchor to a design section that no
  longer existed.
- **Tautological installer assertion removed.**
  `session_catalog_refresh_test.go` no longer declares
  `catalogPublisherInstaller` or asserts it on `*Controller`; both sites call
  `ctrl.SetCatalogRefreshPublisher` directly.
- **Draft assertion made meaningful.** The composer test types into the draft,
  applies a newer catalog record (revision 2, a different reason) inside `act`,
  then requires the same textarea node with the typed value. Sensitivity: a
  temporary change that keyed `ChatInputContainer` by catalog revision made the
  test fail on node identity; the change was reverted and the test passes.
- **Checks.** `go test -tags fts5 -count=1 ./internal/agent/settings/controller
  -run 'TestSavedRefresh|TestSavedProfileCatalogRefresh'`, `go vet` on that
  package, vitest on `chat-input-area-catalog-refresh.test.tsx` (1/1),
  `oxlint --deny-warnings` and `prettier --check` on it, `list-docs.py
  validate`, `lint-spec-files.py --all`, `list-docs.py decisions --format
  paths` (lists the ADR) and `git diff --check` passed.

### Review round 21 fixes (2026-11-29)

Review round 21 raised three blockers and two suggestions; all are fixed.

- **ACP mode presence uses the adapter's mode predicate.**
  `catalogSurfacePresence` built `streams.ConfigOption` values without `Type`,
  so `isModeConfigOption` (which requires `select`) never matched, and it
  ignored the Pi `thought_level` alias. It is now an adapter method that
  normalizes with `convertACPConfigOptions` (SDK options) or
  `extractConfigOptions` (meta) and applies `a.modeConfigOption` and
  `hasModelConfigOption`. `noteCatalogOptionsLocked` uses the same two
  predicates, and `ResumeSession` now derives config-option modes with the
  agent-aware `a.sessionModesFromConfig`.
  - RED/GREEN: `TestSessionCatalogDiscoveryConfigOptionModes` covers New, Load
    and Resume for a typed config-option mode, a meta-only config-option mode
    and Pi `thought_level`. Before the fix the typed and Pi cases (6) failed
    with outcome `unsupported`; the meta cases were added after that run. After
    the fix all 9 cases report complete, present and supported modes with the
    advertised choices. `TestSessionCatalogDiscoveryPiThinkingUpdate` covers the
    later `config_option_update` path.
- **Codex startup follows every `model/list` page.** The task helper's
  paginated reader moved to `codexappserver.ReadModelCatalog`, and both the
  helper and the live adapter's `Initialize` use it. The bounds and failure
  rules are therefore the same: 16 pages, 1,024 choices, 1 MiB, and an empty,
  repeated or unfollowed cursor fails. A failed read fails `Initialize`, as a
  failed single-page read already did. The adapter therefore advertises, and
  validates selection against, the complete catalogue, and a restart never
  settles from a partial first page.
  - RED/GREEN: `TestSessionCatalogDiscoveryFollowsEveryModelPage` (two pages
    through `Initialize` and `LoadSession`) returned only the first page
    before the fix. `TestSessionCatalogDiscoveryRejectsUnfollowablePages`
    (repeated cursor, empty cursor, page bound) expected an error and got nil.
    Both pass after the fix.
- **Onboarding shows the publication failure.** `AgentSetupFields` renders the
  shared `ProfileCatalogPublicationAlert` (`role="alert"`,
  `agents:profileCatalogPublicationFailed`) below the model status, and the
  settings profile row uses the same component.
  - RED/GREEN: the new `agent-setup-fields.test.tsx` case resolves the saved
    refresh with `publication: {status: "failed"}`. It failed on the missing
    alert before the fix. After it, the alert shows and the refreshed choice
    stays selectable.
  - Composition: the alert is inline in the expanded agent row on desktop.
    Phones do not show the first-run dialog; at the 768 px width where it
    appears on a phone-class device, the alert stays inside the setup column.
- **Task probe is instance-owned work.** `DiscoverCatalogCandidates` calls
  `BeginOwnedOperation`, maps an admission failure to
  `ErrTaskProbeUnavailable`, and runs capture, helper and recheck under the
  owned context. Teardown cancellation also maps to unavailable; caller
  cancellation still returns the caller's error.
  - RED/GREEN: `TestSessionCatalogTaskDiscoveryTeardownDrainsHelper` failed
    because `StopForTeardown` returned while the helper still ran.
    `TestSessionCatalogTaskDiscoveryAfterCloseAdmission` failed because a
    probe after `CloseAdmission` returned nil and spawned a helper. Both pass.
- **Function limits.** Catalog additions moved into helpers:
  `emitResumedSessionSettings`, `installResumedSessionSettingsLocked`,
  `failResumeSession`, `emitResumeMCPAccepted` and
  `resetCopilotNativeBinding` (ACP resume); `AgentExecution.applyAgentCommands`
  (both launch paths); `loadSessionResponse` (agentctl WS load); and
  `startupCatalogDiscovery` with `initializeCatalogOwnedACPConnection`
  (lifecycle startup).
  - Lint comparison: a full `golangci-lint run --new=false` with a fresh
    cache on the acp, codexappserver, process, api and lifecycle packages,
    against the same run on `8e0d003da8`. The four flagged metrics are gone:
    `ResumeSession` (cyclop, and its statements drop from 61 at base to
    within 50), `buildExecutionFromInstance`, `handleWSLoadSession` and
    `InitializeAndPromptWithLayers` gocognit. `InitializeAndPromptWithLayers`
    cyclop is back to its base value (24). Four functions that were already
    over a limit at base each carry one inherent line or statement from the
    branch: `initializeSessionWithSettingsPolicy` (83 lines, base 82),
    `handleAgentStreamRequest` (cyclop 23, base 22, the catalog action case),
    `setupRoutes` (136 statements, base 135, the catalog route) and
    `startManagedProcess` (55 statements, base 54, the sealed launch store).
    No other function-level issue differs from base.
- **Checks.** `go build ./...`; `scripts/lint-go-changed` on every Go file
  changed in this round (0 issues). `go test -tags fts5 -count=1` passed for
  acp, codexappserver, lifecycle `-run 'Catalog|Initialize|Resume|Load'` and
  orchestrator `-run Catalog`. The process and api packages passed except
  `TestProcessRunnerCapturesOutput`, `TestProcessRunnerStopLogsSignalAttempts`,
  `TestProcessLifecycle_StartListGetCapturesOutput` and
  `TestHandleGetProcess_OmitsOutputByDefault`; all four fail identically on
  an extracted `8e0d003da8` tree on this host. Vitest on
  `components/onboarding`, `hooks/domains/settings` and
  `components/settings/profile*` (96 files, 784 tests); `tsrs --noEmit
  --fast`; `oxlint --deny-warnings` (main and i18n) and `prettier --check` on
  the changed web files; `list-docs.py validate`, `lint-spec-files.py --all`
  and `git diff --check`.
- **Browser.** On a fresh managed host build: `session-catalog-refresh.spec.ts`
  and `onboarding-agent-setup.spec.ts` (`chromium`) ran 18 passed and 1 flaky,
  the known `opens the install catalog from a first run with no installed
  agents` case, which passed on retry. `mobile-session-catalog-refresh.spec.ts`,
  `mobile-onboarding-dialog.spec.ts` and `mobile-onboarding.spec.ts`
  (`mobile-chrome`) passed 19. A throwaway spec in each project (passed, not
  counted above) intercepted the saved refresh with
  `publication: {status: "failed"}` and confirmed the alert, its containment
  in the setup column and a selectable choice at desktop size and at 768 px
  on Pixel 5; it was deleted after capture.

### Review round 23 fixes (2026-11-29)

Review round 23 raised one blocker and two suggestions; all are fixed.

- **Provider catalogues keep live model presentation.** Every ordinary
  ACP/Codex startup publishes `catalog_discovery`, and the projection rebuilt
  the model rows from the raw provider choices. That dropped the
  `optionDescription` rule (#3726: a Copilot description equal to its name
  showed twice and hid the id), legacy `usageMultiplier` values and the
  `(fallback)` suffix. The provider now decides only which models are
  available: each advertised choice reuses its enabled live row, and a choice
  the live list lacks gets a row built with the exported `optionDescription`.
  A live row marked gone is rebuilt once the provider advertises it again.
  Projected config items keep the raw live or provider entry, so the trigger
  label does not repeat the fallback suffix.
  - RED/GREEN: `model-selector-catalog-presentation.test.ts`. Before the fix
    the config case showed `GPT-5` instead of the id `gpt-5`, and the legacy
    case lost `3x`/`1x` and `(fallback)`. Both pass after the fix. The
    gone-then-advertised and unadvertised-current cases passed before and
    after. Host-only candidates and disabled-current retention are covered by
    the existing `model-selector-catalog-refresh.test.tsx` cases, which still
    pass.
- **Catalog modes follow the picker's presentation rules.** The rules of
  `buildModeState` moved to `presentModeChoices`
  (`mode-selector-presentation.ts`), which both the live state and the catalog
  projection use: the selected mode leads (#2935) and an unavailable current
  mode is prepended. Provider-only lists keep the one-mode and empty-`default`
  hide rules; the `default` rule applies only when the live session had no
  modes either, so a session whose provider stops advertising modes still
  shows its current mode, disabled. Host candidates, and a list that lets the
  user leave an unavailable current mode, are always offered.
  - RED/GREEN: `mode-selector-catalog-refresh.test.ts`. Before the fix
    `[build, plan]` with current `plan` kept `build` first, the unavailable
    current mode was appended, a lone advertised current mode and an empty
    `default` still showed a picker. All four pass after the fix, as do the
    existing catalog-mode routing tests, including the lone `fresh-mode`
    advertised while the session is in `default`.
- **Launch tokens reuse the resolved launch inputs.** `catalogSavedSource` is
  now a pure digest of already-resolved inputs. A standalone launch passes the
  flag and prefix tokens and the managed runtime options its command build
  resolved; `CurrentCatalogSavedSource` resolves the same inputs afresh with
  the same resolvers, including the agent-specific flag normalization.
  Profile environment entries are digested by binding (literal value or
  secret ID, with the launch's precedence), as the provider key already was,
  so neither path reveals a secret. A secret rebind still changes the token.
  - RED/GREEN: `TestSessionCatalogLaunchTokenReusesResolvedLaunchInputs` uses
    a counting native `opencode` fixture. Before the fix one
    `buildAgentCommandWithContext` ran the version probe twice; after it, once
    per build. The launch token equals `CurrentCatalogSavedSource` for literal
    and secret-bound environments, and rebinding the secret changes it.
- **Checks.** `go build ./...`; `scripts/lint-go-changed` on the three changed
  lifecycle files with a fresh cache (0 issues). `go test -tags fts5 -count=1`
  passed for orchestrator `-run Catalog` and for lifecycle
  `-run 'Catalog|Launch|Managed|OpenCode'` except seven
  `TestLaunchRepositoryReconciliation*`/`TestVerifyRetainedLaunchWorkspace*`
  cases (`get process failed with status 404`); the same seven fail on a
  detached worktree of the parent commit `1e8cae6902` on this host. Vitest on
  the model, mode, model-config and session-catalog selector suites with the
  new files (15 files, 172 tests), then the chat-input, composer,
  session-catalog type/restart and session-runtime suites (49 files, 451
  tests, repeating the model-config selector files);
  `tsrs --noEmit --fast`; `oxlint --deny-warnings` (main and i18n) and
  `prettier --check` on the changed web files; `list-docs.py validate`,
  `lint-spec-files.py --all` and `git diff --check`.
- **Browser.** On a fresh managed host build (`chromium`):
  `session-catalog-refresh.spec.ts`, `model-selector-consecutive-switch`,
  `model-selector-error`, `model-selector-provider-icon` and
  `session-configuration-feedback` passed 29. On the same build
  (`mobile-chrome`): `mobile-session-catalog-refresh.spec.ts`,
  `mobile-model-selector`, `mobile-session-configuration-feedback` and
  `mobile-session-mode-mismatch` passed 18. The cache drive was at 90%, so the
  phone run reused the fresh build (`--no-build`) instead of rebuilding.

### Review round 24 fixes (2026-11-29)

Review round 24 raised one blocker and one suggestion; both are fixed.

- **A context-reset process restart keeps an unchanged saved source.** Native
  Codex app-server has no in-process session reset, so `ResetAgentContext`
  restarts its process. That restart built its command without a saved-source
  token, and it also left the fresh session uninitialized, so a reset Local or
  Worktree session was skipped by every later saved refresh. The restart takes
  flags, wrapper and runtime selection from the current profile but reuses the
  launch environment snapshot. It therefore keeps the recorded token only when
  the current saved inputs resolve to that token. A mixed process gets no
  token, and a process without one never gains one. A completed restart now
  marks its configured session initialized, as a launch does; the in-process
  reset never cleared the flag. Prompt readiness and live session settings
  read the same flag, so they also treat a restarted session as live again.
  - RED/GREEN: `session_catalog_restart_test.go` launches a Codex app-server
    host session and resets it through `RestartAgentProcess` against the
    restart agentctl fixture, which can now advertise the launch-wrapper
    capability. Before the fix every case failed because the restarted session
    was uninitialized. With only the initialization fix, the unchanged profile
    was still not current. After both fixes the unchanged profile is current,
    and edited CLI flags, wrapper and runtime selection are not. An edited
    environment binding stays not current across two restarts while the
    configured environment keeps the launch value. Two mutations were caught:
    returning the fresh token failed every edited case, and adopting it when
    none was recorded failed the second drifted restart.
- **Mode projection returns its own state.** `projectSessionModeChoices` copied
  `requestedModeId` from an input state that never carries it;
  `withRequestedMode` applies it afterwards. The copy is removed.
- **Checks.** `go build ./...`; `scripts/lint-go-changed` on the four changed
  lifecycle files with a fresh cache (0 issues). `go test -tags fts5 -count=1`
  passed for orchestrator `-run Catalog`. The full lifecycle package passed
  except the seven known `TestLaunchRepositoryReconciliation*`/
  `TestVerifyRetainedLaunchWorkspace*` cases and
  `TestRetainedProbeSurvivesRealProcessResultExpiry`, all failing with
  `get process failed with status 404`; the last also fails on a detached
  worktree of the parent commit `a0a8518752`. Vitest on the mode-selector and
  model-selector-catalog suites (4 files, 44 tests); `tsrs --noEmit --fast`;
  `oxlint --deny-warnings` (main and i18n) and `prettier --check` on the
  changed web file; `list-docs.py validate`, `lint-spec-files.py --all` and
  `git diff --check`.

### Review round 26 fixes (2026-11-29)

Review round 26 raised one suggestion; it is fixed.

- **The refresh marker no longer joins descriptions with an ASCII `. `.**
  Host-only models, catalog nodes and groups, and modes joined the provider
  description and `task:sessionCatalogChoiceRequiresRefresh` with `". "`, so
  sentence descriptions rendered `..` and CJK rows mixed ASCII punctuation into
  the visible and `aria-describedby` text. `withRefreshRequirement` in
  `model-selector-catalog-refresh.ts` now renders one interpolated key,
  `task:sessionCatalogChoiceDescriptionRequiresRefresh`, whose per-locale
  template owns the punctuation (full-width parentheses in CJK), and falls back
  to the bare phrase without a description. Every description consumer
  (model rows, config values, catalog groups and compositions, desktop and
  mobile modes) shares it. A separate row badge was not used: catalog nodes
  are the shared wire type and have no refresh flag.
- **RED/GREEN.** New cases in `model-selector-catalog-presentation.test.ts` and
  `mode-selector-catalog-refresh.test.ts` use descriptions ending in `.`; RED
  received `Fast frontier model.. Requires session refresh` and
  `Reviews the diff.. Requires session refresh`. GREEN asserts the template
  output, no `..`, no `. R`, the bare phrase without a description, and no
  marker on provider-advertised rows.
- **Checks.** Vitest on the catalog presentation, mode, model-selector catalog
  refresh and modes-routing suites plus `model-config-selector` (8 files,
  101 tests); `tsrs --noEmit --fast`; `oxlint --deny-warnings` (main and
  i18n); `prettier --check`; `i18n:check` and `i18n:parity` (pseudo generator
  drift in `agents.json` and `diff.json` reverted). Fresh managed host build:
  desktop `session-catalog-refresh.spec.ts` 13 passed, mobile
  `mobile-session-catalog-refresh.spec.ts` 11 passed; output under
  `~/.cache/tmp/e2e-5237-r26`. `list-docs.py validate` and `git diff --check`.

### Review round 27 fixes (2026-11-29)

Review round 27 raised two suggestions; both are fixed.

- **Mode and composition rows announce their description.** The mobile mode
  button and the composition row set an `aria-label` but never referenced
  the description, so screen readers did not hear the
  `(requires session refresh)` marker or the disabled
  `Not selectable…` reason. Desktop mode items had no `aria-label`, so the
  description was folded into the accessible name instead. Mobile and desktop
  mode rows (`DesktopModeItem` is extracted so each item owns a `useId`) and
  `CompositionRow` now name the row by its label and point
  `aria-describedby` at the description element when one exists, as
  `ModelRow` already did.
- **Touch rows wrap the description.** Model and composition row
  descriptions were always `truncate`, so on phones and coarse pointers, with
  no hover `title`, a long description clipped the trailing marker. Both now
  share `ROW_SECONDARY_TEXT_CLASS` with the detail line: truncated with a
  `title` on desktop and wrapped below 768px or on coarse pointers. The
  composition description gained the desktop `title`. The interpolated-key
  marker decision is unchanged.
- **Fixture.** `new-choices` and `newer-choices` now give the candidate model
  a 73-character description and `catalog-plan` a sentence description, in
  both the mode config option and `availableModes`.
- **RED/GREEN.**
  - `model-config-selector-catalog.test.tsx` renders a composition group with
    the host-only marker, the bare phrase and a plain provider description;
    RED resolved an empty accessible description for all three. GREEN
    asserts each exact text and no `aria-describedby` without a description.
  - Desktop `session-catalog-refresh.spec.ts` finds the host-only mode by its
    exact name `Catalog plan` and asserts its marked accessible description,
    plus the host-only model's. RED found no such menuitem: the name was
    `Catalog plan Plans the change before editing. (requires session refresh)`.
  - Mobile `mobile-session-catalog-refresh.spec.ts` asserts the host-only
    model's marked description, that its description element is not clipped
    (`scrollWidth <= clientWidth`) and stays inside a row of at least 44px
    within the 320px viewport, no document horizontal overflow, the marked
    host-only mode description, and the bare provider descriptions of both
    rows after refresh. RED with neither fix: `scrollWidth` 586 against
    `clientWidth` 210. RED with only the wrapping fix: the mode description
    was `""`. GREEN after both.
- **Checks.** Vitest on the mode-selector, `model-config-selector*` and
  model-selector catalog suites (8 files, 105 tests); `tsrs --noEmit --fast`;
  `oxlint --deny-warnings` (main and i18n) and `prettier --check` on the
  changed files. Fresh managed host build: desktop
  `session-catalog-refresh.spec.ts` with `session-configuration-feedback.spec.ts`
  16 passed; mobile `mobile-session-catalog-refresh.spec.ts`,
  `mobile-model-selector.spec.ts`, `mobile-session-mode-mismatch.spec.ts` and
  `mobile-session-configuration-feedback.spec.ts` 18 passed. The phone
  candidates screenshot shows the marker wrapped inside the row with no
  horizontal overflow; the desktop one keeps the truncated line. Output under
  `~/.cache/tmp/e2e-5237-r27`. `list-docs.py validate`,
  `lint-spec-files.py --all` and `git diff --check`.

### Historical generic-candidate evidence

In progress. Root formatting/typecheck, earlier scoped backend/PostgreSQL/race
results and complete desktop/phone collections passed. The full scripts gate
now passes after native Rust and cache-backed desktop-build prerequisites were
restored. Current final backend/lint and full-web gates remain incomplete after
the cache-threshold interruption. Actual launch-equivalence eligibility still
needs a design decision and correction; real Docker proof remains unavailable.
No complete verified implementation or commit is claimed.

- Explicit saved-profile refresh is separate from automatic/draft probing,
  including a mode-only dirty draft. An automatic runtime activation was found
  using the saved publication path; its behavioral RED was corrected to use
  the pure probe. The combined discovery/capabilities run passed 26 tests.
- Session-scoped WebSocket projections validate bounded input and preserve
  independent monotonic host-notice and provider-availability revisions.
  The handler suite passed four tests, including stale tombstones, malformed
  input, and foreign-task rejection.
- Ordinary captured-target Stop/Resume starts one store-owned 60-second
  observation after the accepted Resume ACK. Controlled-clock tests cover
  result-before-ACK, timeout, late result, newer notice, multiple consumers,
  unmount/navigation, and reload without recreating checking.
- Host-only models, modes, grouped leaves, and composed bindings open refresh
  consent before model/config/resolve or lifecycle requests. Provider-only
  choices retain their normal handlers. Explicit empty, mode-only, unsupported,
  and failed results retire stale selectable controls without changing intent.
- Phone model and mode pickers reuse their existing confirmation host, preserving
  one modal and the origin choice step on Cancel. Desktop uses the anchored
  confirmation. The shared notice remains outside model hydration, toolbar
  visibility, and composer disclosure gates, including Quick Chat's composer.
- Real-store hydration passed four tests: stale full-session data cannot replace
  a live tombstone; malformed host metadata does not discard valid provider data.
- A fine-pointer desktop runtime smoke exercised the real saved POST, visible
  notice, Cancel, and confirmed ordinary Stop/Resume. SQL retained native
  `mock-session-801539-1` at generation 1 while execution identity changed.
  Runtime model/mode/config intent and the unsent draft remained unchanged.
- That smoke exposed fresh provider choices being disabled while the full HTTP
  snapshot still carried the previous execution/source. Behavioral RED cases
  now cover both metadata and live-execution ordering. The hook reuses
  `sessionAgentctl` identity and newer owner-correlated provider evidence; a
  previous execution's provider remains rejected. The latest combined
  picker/notice/restart run passed 33 tests. The real picker then displayed all
  four current executor choices enabled without a page reload.
- Desktop screenshots were captured and inspected under
  `/home/clem/.cache/kandev-session-catalog-runtime/`, including
  `desktop-native-refresh-consent.png` and
  `desktop-refreshed-provider-choices.png`. Phone visual proof remains pending.
- A process-captured JSON advertisement fixture progressed from missing-model
  RED to GREEN. Existing initialized agents retain their catalog; fresh probe
  and native LoadSession use the new file, and ordinary provider validation
  admits only advertised selections.
- `TestSessionCatalogRefreshUsesCurrentLaunchSettings` passed through ordinary
  `Manager.StopAgent` and `Launch`, exercising current saved launch inputs rather
  than frozen historical inputs. It uses the earlier installer-based context
  projection and is not proof of final child-environment equivalence. Task 01's
  correction continuation records that newly identified defect and required
  replacement evidence. Its strict-environment setup failure was not feature RED.
- Managed desktop runs built real backend, production web assets, and packaged
  fixtures. The candidate fixture supplies matching disposable saved credentials
  and an explicit Local executor profile. The latest run passed saved
  publication and unchanged-intent assertions, then failed an immediate grouped
  choice read; its web-first wait has not been exercised. Those earlier
  publication assertions do not qualify the defective installer-based
  compatibility predicate. Temporary diagnostics were removed.
- Added desktop/phone browser cases for actual withheld terminal delivery, the
  shared post-ACK deadline boundary, late current results, newer notices and
  reload. Added the 767px fine-pointer boundary, edits while consent is open,
  and real native-restore rejection/recovery scenarios. Phone coverage also
  checks touch-only dismissal, modal focus containment, retained attachments and
  on-screen 44px actions. These new scenarios have not yet passed a browser run.
- All seven required locales and pseudo were generated. `i18n:check` passed,
  with 622 unused-key warnings and no blocking key/copy errors. Host notice
  wording describes refreshed observations, including unchanged catalogs.
- Public agent/profile guidance, public transport contracts, and the owning
  design now describe saved-only publication and independent provider evidence.
  Read-only catalog validation passed (451 decisions, 2010 specifications), and
  all-file specification lint passed. Public-document tests/validation and
  final documentation coverage remain unexecuted.

Remaining: run the complete desktop/phone collections with adjacent
restart/settings suites, and complete scoped/race/broad checks and
documentation coverage.
Real native PostgreSQL is now available and its scoped
conditional-write/concurrent-CAS checks pass. Real Docker executor access is
still unavailable; the parent has been asked for the equipped executor.
The unresolved eligibility correction and every remaining gate stay mandatory.

Verification previously paused at 91% cache-drive usage after safe reclamation
and a successful Hermes alert. Cache headroom is now restored, dependencies and
managed artifacts remain available, and unchanged-contract browser work has
resumed. Root/iSCSI/tmpfs fallback remains forbidden.

The resumed desktop run reproduced missing grouped choices after a full
web-first assertion window. Pre-teardown evidence showed complete source-owned
provider availability in persisted metadata, but only an initial minimal model
snapshot in the mounted client. The initial empty attempt ID is omitted by the
Go snapshot serializer; the frontend now normalizes that omission without
accepting missing execution/generation evidence. Independently revisioned catalog
availability now hydrates before ordinary stale-session timestamp rejection,
without replacing current session state, effective settings or draft metadata.

Both consumer regressions ran RED before their production corrections. The
focused reconciler/picker suites then passed all 28 tests. A fresh `build:e2e`
and the managed desktop saved-refresh flow passed (one test, 38.6 seconds).
The candidate, consent and completed-flow screenshots were inspected: grouped
host candidates remain refresh-only, provider-only choices remain available,
consent discloses current launch inputs, and conversation/draft/attachment intent
survives ordinary Stop/Resume. Temporary capture code was removed after proof.
Animation waits now pass Locators, and restore-error handling no longer swallows
unrelated timeouts. The remaining desktop cases initially stopped in the shared
test helper because it treated Fetch Response.status as a function; that helper
is corrected. Native current-input consent, real restore failure with explicit
recovery, and mode-only discovery have now passed their desktop browser cases;
the corresponding screenshots were inspected. Stored draft content survives
the ordinary failed-session composer gate and returns editable after recovery.
Subsequent desktop and phone deadline proof is recorded below; the complete
planned browser collections remain open.
These results do not qualify the defective launch-equivalence predicate.

Three additional consumer regressions ran RED for concrete routed profiles and
stale consent after concrete-profile replacement. Model/mode candidate projection,
provider ownership and confirmation now use the established
`execution_profile_id || agent_profile_id` precedence. The picker, reconciler
and shared session-consumer suites passed all 41 tests after correction.

Actual native empty/unsupported discovery exposed settings rejection being
misclassified as discovery failure. Lifecycle RED/GREEN now preserves the owned
explicit terminal report without bypassing mode/model validation. The real
unsupported browser case passed after rebuilding the guarded backend artifacts.
The empty case stopped at an execution-ID mismatch in its failure assertion;
its test now correlates the source with the persisted discovery-owner marker,
while successful ACKs still require matching response and session identities.
That empty-case path subsequently passed on desktop and phone. Mode-only and
unsupported paths also passed on phone, including an explicit unsupported-status
assertion with the latest notice owner guards.

Deadline diagnostics identified another genuine terminal-evidence carrier:
`session.state_changed.session_metadata`. The loss fixture now withholds those
catalog fields as well as dedicated events and HTTP metadata, leaving the
ordinary Resume ACK and unrelated lifecycle/settings data unchanged. The
observed result-before-ACK settlement was valid product behavior, not a timer
failure. Temporary loss diagnostics were removed after matching late-delivery
proof passed.

Disposable native PostgreSQL 18.6 is running on cache-backed storage. Scoped
repository/orchestrator checks, including its real conditional-write and
concurrent-CAS contracts, passed without PostgreSQL skips. Full changed-package,
race and broad pipelines remain outstanding; Docker and launch-equivalence
feasibility are not waived.

The latest user instruction also requests that, only after complete verified
implementation, the parent run `@50-luna-review-fix` with Sol: at most 50 rounds
or three consecutive clean rounds, with findings addressed between rounds.
The parent has been notified of that future handoff. No review worker, commit
or completion signal has been started.

### Further consumer and browser proof (2026-11-17)

Three additional notice regressions ran RED: unsupported/failed presentation
survived replacement ownership, and another concrete profile's notice remained
visible. The notice now derives terminal presentation only from its current
source owner and hides an explicitly mismatched concrete profile. All five
notice component tests passed after correction, without pinning English copy.

Managed desktop proof now also includes explicit empty discovery, preview,
Quick Chat, matching late delivery after the exact post-ACK deadline, and the
767px fine-pointer/newer-notice boundary. Their screenshots were inspected.
Quick Chat's observed environment lacks proven concrete host context; its
refresh remains notice-only rather than inventing host eligibility. Its own
ordinary Stop/Resume retains native identity, history, configuration and draft.

The first full coarse-pointer phone collection passed eight of ten cases:
both deadline/late-result paths, current inputs, restore failure/recovery,
empty, mode-only, unsupported and Quick Chat. The basic candidate/consent case
then passed after replacing a nonexistent drawer-overlay selector with the
shipped mode sheet's touch Close action. Candidate Cancel retains the owning
picker and focus; its final real provider model/mode selections pass.

The remaining interrupted-turn fixture previously matched a separate
`session_focus` restore-inspection response before the ordinary Resume
completed. Its waiter now excludes automatic activation sources. An actual
desktop run observed the typed `unknown_prompt_outcome` conflict, retained
recovery and exactly two original prompts, without replay. Generic cancellation
did not reliably retain that block on phone. The fixture now reuses the
established cancel-hold and native-restore-rejection controls, and refreshes
through a real second Settings tab while the accepted turn is running. This
deterministic case passed on phone (25.5s) and desktop (24.4s), with inspected
screenshots, a retained real uncertainty block, existing recovery actions and
exactly two original native prompts. No replay or forced recovery completion
occurred. The assertions use the shipped recovery surface rather than requiring
the legacy banner on phone. Temporary launch diagnostics were removed.

Correction (review round 10): this phone observation concerns the catalog
fixture only. It does not justify replacing the desktop-only
`session-tab-restart.spec.ts` base case; the `chromium` project ignores
`mobile-*.spec.ts`, so that spec never ran on phone. The restored base case
covers restart with a successful native restore.

No result here qualifies the defective launch-equivalence predicate. No final
formatter/broad pipeline, real Docker proof, complete verified implementation,
commit or Sol review handoff is claimed.

All fourteen affected frontend consumer/store suites subsequently passed,
130 tests, with the configured single-worker focused command:

```sh
pnpm exec vitest run --maxWorkers=1 components/task/model-selector-catalog-refresh.test.tsx components/task/session-catalog-refresh-notice.test.tsx lib/ws/handlers/session-catalog-refresh.test.ts components/task/chat/chat-input-area-restart.test.tsx components/task/chat/chat-input-area.test.tsx components/task/model-selector-composed-config.test.tsx components/task/model-selector-consecutive-switch.test.tsx components/task/model-selector-stale-config.test.tsx hooks/domains/session/session-state-reconciler.test.ts hooks/domains/session/use-session-restart.test.ts hooks/domains/session/use-session.test.ts hooks/domains/settings/use-profile-capability-discovery.test.tsx hooks/domains/settings/use-profile-model-capabilities.test.tsx lib/state/slices/session-runtime/session-model-hydration.test.ts
```

The scoped architecture guides now identify the shared catalog ownership types
and session-runtime observation state. Harness validation passed 19 tests and
all 205 harness files; both guides remain at 300 lines.

The first complete backend package run passed settings controller/handlers,
orchestrator, ACP and native Codex. The repository package exceeded Go's default
ten-minute package deadline while creating another isolated PostgreSQL schema;
the currently running test had been active for one second, and its stack was in
migrations. Lifecycle retained-workspace probes returned process 404. A direct
`sh -lc` smoke established that the inherited personal login profile fails
before any command by sourcing a missing `/tmp/cargo/env`. No personal profile
or forbidden temporary file was changed. A private cache-backed disposable HOME
passes the actual login-shell smoke. Under that isolation, the targeted retained-
workspace regressions passed (25.117s), followed by the complete lifecycle package
(413.839s). No retained-workspace production code or tests changed. The complete
PostgreSQL repository package first reached the global 45-minute deadline near
the final worktree-ownership tests, with its then-current test only two seconds
old. Its untrimmed, verbose two-hour-deadline run then passed (2646.706s).

The required independent ordering/settlement race command passed (2.024s), with
the disposable PostgreSQL DSN configured:

```sh
go test -race -p=2 -tags fts5 ./internal/orchestrator -run 'TestSessionCatalogRefreshOrderingAndSettlement' -count=1
```

The exact Traditional Chinese generation, pseudo-locale generation and
`i18n:check` sequence also passed. Required locale keys, placeholders, plurals,
module-scope translation, punctuation and non-JSX copy checks were clean. The
existing unused-key report emitted 622 non-blocking warnings. Backend, helper,
fixture-package and web production assets were rebuilt before further browser
proof.

### Additional runtime and scope proof (2026-11-17)

The desktop saved-refresh case now proves that a repeated identical refresh
leaves the complete pending record and execution unchanged. A real unchanged
native catalog is also covered on desktop (16.1s) and phone (17.5s): valid
baseline models remain selectable, host-only candidates retire, and no new
model is fabricated. All eleven phone cases have passed across focused runs;
this is not yet a passing combined collection with the adjacent suites.

The running-turn flow now launches two actual siblings: one using the same
saved profile and one using another concrete profile. Before consent, the
running target and input-waiting sibling receive candidates under the current
predicate without execution, mode, model or configuration changes. The other
profile's record and runtime state stay unchanged. Only after consent opens
does the fixture enable the established native restore rejection, proving
ordinary Resume resolves those current flags. Phone (31.7s) and desktop (32.4s)
then retain normal uncertain-delivery recovery, saved conversation/input and
exactly the two original prompts. The phone driver uses its shipped Sessions
sheet rather than nonexistent desktop tabs. Runtime comparisons use full
session GETs, not the lightweight list projection, which omits metadata.
Eligibility remains explicitly unqualified.

Inspected phone captures include the 320px candidate list and picker-owned
confirmation, unchanged catalog, empty/mode-only/unsupported outcomes, current-
input consent, native restore rejection, unknown-prompt recovery, late/newer
notice and Quick Chat. The complete collections subsequently passed sequentially:
22 desktop tests and 19 phone tests, including every named adjacent suite.

Additional complete backend package checks passed for mock-agent, hostutility,
runtime/agentctl, server/api, stream types, gateway, executor and websocket.
The common sessioncatalog and event packages compile and have no direct test
files; their consumers supply behavioral coverage.

Documentation validation passed for 451 decisions, 2011 specifications,
36 specification-validator tests, 63 public-document tests and 55 published
pages. The coverage preflight accepted both work orders with no errors across
all 159 current tracked/untracked paths, including temporary cache bindings
that must not be staged. A focused browser command mistakenly used an
unsupported output environment name; its own artifacts were moved from the
checkout to verified cache storage, and that checkout output was removed.
Subsequent browser commands use explicit cache-backed `--output` paths.
The five compiler state outputs were resolved using TypeScript's own API and
bound to the cache drive before any final typecheck. Generated release metadata
was already individually cache-backed.

No final formatter/full pipeline, real Docker gate, completed implementation,
commit or Sol review-ready handoff is claimed.

### Combined browser collections (2026-11-17)

The first combined desktop run passed all thirteen catalog cases, all three
profile-discovery cases and five of six ordinary restart cases. The remaining
test asserted legacy recovery-banner wording while the captured UI was still
restarting; its waiter did not correlate the explicit Resume source.

Correction (review round 10): this run replaced that base test instead of
fixing its waiter, on the claim that the restart contract does not require the
uncertainty block after a successful native restore. That claim is wrong:
AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.21 requires a successful native restore
to preserve the interrupted submission's uncertain outcome. The failure was the
uncorrelated Resume waiter plus the wording assertion. The base case is
restored alongside the native-restore-rejection case described next.

The rejection case uses its own profile with the existing native-restore
rejection and controlled cancel-hold, correlates the ordinary Resume, and
asserts the actual unknown-delivery block, available recovery action, retained
history and exact Stop/Resume target. Its implementation-specific wording
assertion was deleted rather than re-pinned. The focused case passed (20.0s),
followed by both complete collections:

- Desktop: 22 passed (7.0m), log
  `/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.e2e.IdLPrJ2Q.log`.
- Phone: 19 passed (6.0m), log
  `/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.e2e.fgDB709M.log`.

The requested `make fmt` passed (248.32s) before any broad typecheck/test/lint
invocation. Its unrelated SDK release-JSON formatting change was restored.
Cache use reached 86%; an audit of immutable Go cache entries checked access,
modification and change times, link counts, and open/mapped files. Oldest-first
reclamation removed 8 GiB of unused pre-today entries from the ordinary Go
cache, without touching today's files, the managed Go cache or live PostgreSQL
data. Cache use returned to 79%.

Passing these fixtures does not qualify actual launch equivalence. The parent's
design selection and real Docker access remain outstanding; no complete,
commit or Sol review-ready signal is issued.

The initial requested `make typecheck test lint` invocation stopped in classic
`tsc`: its live heap reached the default 4 GiB V8 ceiling and aborted with
`JavaScript heap out of memory`. No type diagnostic, tests or lint completed in
that invocation. Its saved log is
`/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.verify.8FI0sEhH.log`.
Measured host memory availability was about 6.4 GiB; the service cgroup has no
memory ceiling. Raising the heap to 5 GiB exposed real compiler errors: the
canonical `AppState` contract omitted the new catalog state/actions, and new
fixtures used unbranded profile/session IDs, omitted required session timestamps
or supplied Playwright's `exact` option to Testing Library.

The canonical state field and typed action composition now include the catalog
slice, following existing store conventions. Fixtures use the existing branded
ID constructors and valid required timestamps; Testing Library retains its
default exact string-name matching. No casts, weakened production types or
compiler substitution were added. The fourteen affected frontend suites passed
again (130 tests, 67.76s). The complete requested root targets are running with
the 5 GiB heap, serialized workspace execution, 2 GiB Go memory targets, two Go
build workers, a two-hour package deadline, a 16 GiB inherited address-space
ceiling and core dumps disabled. Tests and lint did not run in either prior
failed compiler invocation.

### Full root verification continuation (2026-11-17)

The corrected classic compiler passed for every app. The subsequent complete
backend invocation ran to completion but failed ten packages; its log is
`/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.verify.u0548tgE.log`.
Failures included this live service's inherited home, ports, trusted proxies,
feature toggles and service-install metadata affecting unit expectations.
Additional opt-in PostgreSQL failures included missing foundational tables,
duplicate fixture IDs and a Sentry typed-foreign-key assertion. These results
are not a passing full test gate.

Source inspection also found a legacy Cursor-auth fixture using normalized
parent slugs with a legacy child suffix. The cache temp path contains `.cache`,
so that synthetic mixed encoding is not a real legacy project slug. The fixture
now uses the existing legacy parent encoder; production credential aggregation
is unchanged. The first service-isolated retry was cancelled after that fixture
issue was identified; no passing result is claimed for the cancelled run.

Six affected failing packages are being checked with service-specific `KANDEV_*`
variables removed. The full remaining web/CLI/script/lint targets are running
independently with `make -k`, so a failure cannot suppress the other gates.
The baseline full-test environment does not enable every unrelated opt-in
PostgreSQL suite. Required feature PostgreSQL contracts and the complete
PostgreSQL-enabled repository package have already run and passed against the
real disposable server; that evidence is retained, not replaced by a skip.
No further production change or launch-eligibility qualification is claimed.

### Lint and verification-resource continuation (2026-11-17)

The remaining root targets passed all five CLI tests, all 205 harness files,
specification lint and architecture lint, but did not pass the complete gate.
The 16 GiB virtual-address ceiling prevented Wasm instantiation and the native
Oxlint allocator, despite available physical memory. Removing that ceiling
while retaining the Node heap/Go memory/worker budgets passed the actual notice
suite (five tests, 7.61s) and native toolchain probe checks. The full web suite
is running with that corrected resource configuration.

Backend lint reported eight complexity and twenty-four repeated-literal
findings in this implementation. Catalog validation, publication projection,
owner admission, provider availability and transactional metadata writes now
use small named helpers. Catalog outcomes/dispositions/policies use shared
catalog-owned constants; executor classification uses canonical local/worktree
kinds plus the explicit legacy alias. Transaction scope, ownership fences,
previous-record CAS, prior-revision increment and the metadata size limits
remain unchanged. No host-eligibility correction or new attestation was added.

The catalog-focused command passed the seven tested backend packages with real
PostgreSQL enabled; the common package compiled without direct tests. Repository
cases passed in 5.011s. A final launch-marker write extraction is included in the
subsequent complete seven-package run, followed by the required race and full
lint gates. These post-refactor gates are still running.

After memory correction, script tests progressed through the release-desktop
gate and stopped because `cargo` was absent from PATH. The existing real Rust
1.92 toolchain was located. Its locked/offline verifier build uses the existing
cache-backed Cargo home, a cache-backed target, one build worker and no
incremental/debug artifacts; no root-drive dependency/cache writes are allowed.
That gate is being exercised, not waived.

Five previously failing complete packages passed with live-service environment
removed: MCP configuration, settings handlers, configuration, launcher and
updates. The unmodified worktree strict-lock cases still fail with Git 2.53.0;
an isolated trace, also without inherited Git config, reports `fetching ref
refs/remotes/origin/main failed: reference already exists`. No production
worktree change or weakened assertion was introduced. Actual launch-context
eligibility and real Docker execution remain unresolved.

### Current completed checks and interrupted gates (2026-11-17)

The locked/offline real Rust verifier made the full release-desktop script pass
(215.26s). The next complete script invocation reached the startup browser case
and exposed its missing `dist` prerequisite. Desktop output is now cache-backed,
the existing Chromium executable was confirmed, and `build:vite` plus the
entire `make test-scripts` target passed (257.57s combined). Saved logs:

- `/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.desktop-script-prerequisite.n269IQKX.log`
- `/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.desktop-startup-prerequisite.m7bKoW6e.log`
- `/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.scripts-final-prerequisites.wutzSpUO.log`

The cache drive later reached 90%. Full web, full post-refactor backend and
focused consumer runs were cancelled, not counted as passes; the owned
PostgreSQL server stopped cleanly. Safe oldest-first removal of unopened
pre-today generated Go intermediates restored 87% use. Current managed-cache
entries and unrelated active Kandev binaries were not removed. PostgreSQL has
resumed on its private socket with a bounded WAL budget; checks now proceed
within the available headroom.

An owned terminal-validation regression also ran RED before correction:
`discovery-presence-red.I6qPWerA.log` reports acceptance of support and presence
from different surfaces despite no observed supported surface. Requiring the
pair on one surface matches the existing browser predicate. The regression
then passed (`discovery-presence-green-focused.F4v1VHie.log`), and an actual
temporary CLI decoded JSON and reported:

```text
cross-surface completion rejected
supported empty mode-only completion accepted
```

The CLI scaffold was removed. No new browser schema or copy was required.
Current consumer checks include the native PostgreSQL DSN. The earlier complete
backend/PostgreSQL/race evidence precedes these refactors and is retained as
historical proof, not substituted for the still-open final gates.

### Lint remediation and current-source checks (2026-11-17)

The latest completed full lint run reported one equivalent Go boolean rewrite
and owned TypeScript complexity, size, parameter-count and fixture findings:
`/home/clem/.cache/tmp/session-catalog-runlogs-20261117/kandev-run.lint-current.3Pq8I6cQ.log`.
The paired-surface guard was rewritten without changing its predicate; its
regression passed in `kandev-run.catalog-guard-style.fcclzr6F.log`.

Catalog owner matching, availability, notice presentation, composed-draft
ownership, saved-publication eligibility and restart target lookup now have
bounded helpers. The existing eight consumer suites passed 101 tests before
the test-module split:
`kandev-run.catalog-orchestration-refactor.My61pcEd.log`. Mode/routed-profile
and shared post-ACK observation cases then moved into independent test modules.
Consent assertions now inspect the exposed modal instead of Radix data-state
attributes; forwarding/mock-echo tests were removed rather than re-pinned.

Browser helpers use a typed context rather than long positional lists; all
13 affected callers migrated. Pointer activation reuses the existing strict
mouse/touch helper. Terminal evidence, delayed metadata stripping, deadline
advancement and late delivery retain their original runtime boundaries and
assertions. Fresh browser qualification remains pending.

The required `make fmt` passed after these changes (231.26s):
`kandev-run.format-after-remediation.SHU3ltoE.log`. The unrelated generated SDK
manifest formatting was restored to its unchanged committed bytes. The latest
full-app typecheck completed, but the full web suite was cancelled at the cache
threshold. Its partial log reports a separate Linear lifetime case failure and
connection refusals to 127.0.0.1:3000:
`kandev-run.current-types-web.rnEZW9fQ.log`. It is not a passing web gate.

On 2026-11-18 the last owned restart-callback complexity finding was addressed
by extracting the unchanged post-ACK observation phase. The captured notice,
accepted-owner parsing and store-owned deadline are unchanged. Scoped formatting
passed. With explicit Node 24.19.0, all twelve required frontend suites passed
106 tests (58.05s), including both split modules and accessible consent
assertions. Full-app typecheck and full web lint then passed after the final
extraction. The combined supported-runtime invocation completed in 154.74s.

All seven required backend packages now have current-source passing results;
the complete PostgreSQL-enabled repository passed in 2397.394s and the required
race test in 2.025s. Full Go lint reported zero issues. The handler fixture
correction and exact logs are recorded in Task 01. Four remaining backend
packages also pass after service-environment isolation. The separate unmodified
worktree strict-lock failure still prevents a passing full root test gate.

The Linear lifetime case was isolated from the full suite and live service
settings for diagnosis. It still reaches its existing 5000 ms deadline.
No timeout or assertion was changed; full web tests remain unqualified.
Final harness, architecture, specification, public-document and locale checks
passed, as did coverage validation for all 168 known changed paths.

Cache use reached 91% again; owned writers and PostgreSQL stopped cleanly.
Revalidated oldest-first removal of 1,018,114,048 allocated bytes of unopened,
single-link older tool-cache artifacts restored 90%. Current/recent files,
hardlinked dependencies, source and databases were preserved. Bounded checks
completed, but less than 0.5 GB of policy headroom cannot accommodate the 1 GB
fresh managed-browser-build budget. Hermes reported the capacity blocker to
Clem successfully.

Actual launch eligibility, fresh desktop/phone qualification and real Docker
proof remain open. No final commit or Sol review-ready handoff exists.

### Continued verification after capacity recovery (2026-11-18)

Capacity recovered to 30% use, clearing the earlier cache blocker. The first
interrupted desktop build supplied no inferred pass. Subsequent fresh full-build
collections passed all 22 desktop and 19 phone cases, and current consent,
terminal-empty, unavailable/late-notice and QuickChat captures were inspected.
These results do not qualify the defective launch-eligibility predicate.

Temporary Linear probes and keyboard experiments were removed. The original
input helper was restored. The final complex lifetime case uses the existing
same-file 10-second harness-budget pattern; serial qualification passed all 28
cases (105.53s). All interaction/focus/selection assertions remain; production's
shared 60-second deadline is unchanged. The earlier concurrent trial's eleven
timeouts were not treated as a qualified fix.

The complete worktree package passes after removing incidental error-text
assertions while retaining typed strict-failure/no-worktree assertions. No
production Git behavior changed. Real Docker proof and qualified launch
eligibility remain open.

### Research direction and current gate evidence (2026-11-19)

The later parent user choice is provider-specific contract research, not the
earlier child task-context choice. No parent contract rewrite is awaited.
Task 01 records the exact-version model-and-mode matrix and primary citations;
no provider exclusion, new transport or ordinary positive host path is
qualified. The existing candidate/live authority and restart/terminal UI proofs
remain independent evidence, not an AC001.1 waiver.

`make fmt` completed. The original exact typecheck/test/lint aggregate passed
typecheck and the other backend packages but failed SQLite's cumulative
10-minute timeout. The complete isolated SQLite suite then passed in 1008.424s
with a 2-hour budget. The same retained follow-on chain is running full web
checks and has reported restart/selector/onboarding failures; CLI/scripts/lint
must not be inferred passed if the chain stops there.

Both work orders remain in progress. No final verified implementation, commit,
Docker waiver or Sol review-ready handoff exists.

### Cancelled full-web gate and read-only diagnosis (2026-11-19)

Cache use reached 91% before further TDD. The owned aggregate was cancelled and
its output retained. SQLite's complete isolated pass remains valid; full web
has only partial observed failures, not a complete terminal verdict. No later
CLI/scripts/lint result is inferred. Hermes reported the capacity blocker
successfully; no current-day/open/hardlinked/source/database data was deleted.

Read-only source diagnosis found:

- The restart regression fixture omits required `sessionCatalogRefresh`, while
  `use-session-restart.ts` reads it before its transport try/catch.
- Selector fixtures omit that slice and `hydrateSessionCatalogRefresh`, both
  consumed by the catalog-aware hook. The existing full `createAppStore`
  fixture used by catalog restart tests is the reusable pattern; production
  optional chaining/no-ops would mask the fixture defect.
- The onboarding refresh case asserts a second pure-probe call after explicit
  saved refresh. The implementation correctly calls `refreshAgentProfileCatalog`;
  its test mock exports only `probeAgentProfile`. The obsolete forwarding-count
  assertion must not be re-pinned. Preserve consumer-visible catalog/draft,
  pending/replay, unconfirmed-mode and phone focus behavior instead.

These are source-grounded diagnoses, not exercised fixes or GREEN claims.
Production/test writes and requalification remain blocked by cache capacity.

### Observed web failure remediation (2026-11-19)

After cache expansion cleared the write gate, the restart fixture received the
required empty catalog slice. Selector tests now use the existing full
`createAppStore` API, including its real hydration action. Obsolete trigger-class,
subscription-detail and onboarding pure-probe forwarding-count assertions were
deleted rather than re-pinned. No production fallback/no-op was added to hide
missing test state.

The three previously failing suites passed all 49 remaining tests (11.69s).
Consumer-visible restart selection/pending/replay, dynamic hydration,
unconfirmed mode and phone choice/focus cases remain exercised. Full web and
remaining aggregate qualification are not inferred from this focused pass.

Before the following four-file remediation, documentation qualification passed:
451 decisions/2012 specifications,
36 specification-lint tests, 63 public-document tests and 55 published pages.
The documentation whitespace check passed after removing trailing empty lines.
Changed-path preflight returned `covered` for 174 actual paths (94 triggering),
with complete contents for all six referenced documents, including the intervening
draft task-discovery design. That is structural coverage, not approval of its new
API/helper architecture. The inventory includes cache/output links and is not an
explicit staging list.

### Completed full-web run and focused remediation (2026-11-19)

`bg_28` completed root typecheck, then full web in 7635.32s: 3369 files passed,
four failed; 30811 tests passed, eight failed, four skipped. Its `&&` chain did
not reach CLI/scripts/lint. `artifact://890` retains the complete result.

Three direct-host HTTP Git fixture cases now use the existing explicit loopback
gateway option. Actual asynchronous `git ls-remote` proves trusted-origin reads
through both backend/global and executor/environment rewrites; copying/config
format assertions were removed. The production helper/default Docker path is
unchanged, so this cannot substitute for real Docker qualification.

The incidental Git stderr-regex test was deleted; no-fetch lock ownership and
stale/live worktree behavior remain. Repeated full-parent GitLab/Sentry cases use
the existing scoped 10-second test-budget convention, with all draft/focus,
stale-settlement and pending-save assertions retained. No production deadline,
global test timeout or recovery guard changed.

All four remediated suites passed 63 tests (160.21s). Root formatting then passed
(241.95s). `bg_31` completed current root typecheck and full web successfully:
3373 files passed, 30818 tests passed/four skipped, 7189.17s. CLI five tests passed.
Scripts stopped at an offline Cargo dependency miss in the updater-signature
verifier; no script/lint aggregate pass is inferred.

The complete raw log is retained byte-for-byte at
`/home/clem/.cache/tmp/kandev-session-catalog-root-current-fddb34e4.log`
(SHA-256 `1840b3a5e9c1f5c98dc045597a5180598c6d1fa8e71fc34d43fd00985e09cd15`).
Exact locked Linux Cargo fetch succeeded in verified cache-backed storage,
without manifest substitutions. Exact `make test-scripts` then passed (363.76s).
Root lint initially failed ST1005 on a new native error's initial capital.
After that case-only correction, the full native transport package passed
(0.106s), and exact `make lint` passed (812.31s): backend zero reported issues,
web, 205 harness files, all specifications and architecture. Its older external
checkout generated-file-filter warning is retained, not suppressed.

Additional byte-preserved logs:
- `/home/clem/.cache/tmp/kandev-session-catalog-scripts-current-fddb34e4.log`,
  SHA-256 `6161ebf229d81a8918b3ce4ee8451174661630ac6fc50817ec321cad2924596c`.
- `/home/clem/.cache/tmp/kandev-session-catalog-lint-current-fddb34e4.log`,
  SHA-256 `ad009733e3939b144772309a4db73460a2f72a92d6daba94dc3319f1621cc4fa`.

Current six-document coverage preflight returned `covered` for 178 actual paths
(94 triggering), with zero errors; requested documentation whitespace also passed.
Cache/output links remain excluded from any eventual explicit staging list.

### Review round 42 remediation (2026-11-29)

Starting HEAD `a411df9e2c`. The main desktop single-session test no longer
claims 001.4 (other-profile/sibling scoping) or 001.5 (remote notice-only); it
never exercises either. Both desktop and phone interrupted-turn tests, which
publish to a running session, a waiting same-profile sibling and an unchanged
other-profile session, now claim 001.1 and 001.4. The Docker test keeps the
001.5 notice-only claim.

The main desktop test now runs the planned dirty-profile flow in its open
settings tab before the saved refresh, through
`verifyDirtyCatalogRefreshUnpublished`. With the new-choices catalog already
on disk, it edits an unsaved launch environment value, clicks the actual
Refresh models control, and asserts the draft `POST
/api/v1/agent-models/mock-agent/probe` (`refresh: true`, profile ID and the
edited value). A context-wide request observer armed before the click records
zero `model-catalog/refresh` POSTs across a named negative-assertion window.
The session's catalog record (including revision), execution, runtime config
and notice absence stay unchanged. Reset then restores the saved value and the
existing saved publication path continues unchanged. No product code changed.

Managed host runs, each with cache-backed TMPDIR and `--output`, `--retries=0`:

- `pnpm e2e:run --host --project chromium tests/session/session-catalog-refresh.spec.ts`
  with a fresh backend, web and plugin build: 13 passed (4.5m).
- `pnpm e2e:run --host --no-build --project mobile-chrome
  tests/session/mobile-session-catalog-refresh.spec.ts` on the same build:
  11 passed (3.6m).

The desktop blob report the runner wrote into the checkout was moved to
cache storage; the phone run used the line reporter.

### Upstream rebase onto 295305842

- Upstream moved phone modes into the model settings sheet. A mode that needs a
  refresh now uses that sheet's single confirmation step. The unit case covers
  both the standalone picker and the embedded list, and the phone E2E follows
  the embedded path.
- The French locale was added upstream, so all catalog copy is translated there.
- The interrupted-turn restart E2E now expects the typed
  `session_restore_required` conflict with reason `unknown_prompt_outcome`.
  Upstream refuses Resume for that state instead of returning a generic failure.
- Managed host runs with `--retries=0`: catalog 13 desktop and 11 phone; session
  tab restart 7 desktop; configuration feedback, model picker, mode mismatch
  and tab restart 11 phone, and configuration feedback 3 desktop. All passed.
  The Docker spec was not rerun after this rebase.
