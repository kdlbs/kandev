---
id: "03-review-feedback"
title: "Repair maintainer authorization and UI review findings"
status: in_progress
wave: 3
depends_on:
  - "01-implementation"
  - "02-maintainer-settings"
plan: "plan.md"
requirements:
  - REQ-AUTH-ROLES-AND-SCOPES-002
acceptance_criteria:
  - AC-AUTH-ROLES-AND-SCOPES-002.1
  - AC-AUTH-ROLES-AND-SCOPES-002.2
  - AC-AUTH-ROLES-AND-SCOPES-002.3
  - AC-AUTH-ROLES-AND-SCOPES-002.4
  - AC-AUTH-ROLES-AND-SCOPES-002.5
system_design:
  - ../../specs/auth/system-design/workspace-maintainer.md
---

# Repair maintainer review findings

Implement the [AI review repair plan](plan.md#ai-review-repair-plan) on the two existing PR branches. Backend authority, legacy credential, callback, retention, concurrency, projection, and HTTP errors belong to #5829; mounted UI/create/Save/confirmation fixes and generated copy belong to #5830. Keep shared contracts synchronized and preserve the backend-first dependency.

## Acceptance conditions

1. No non-owner operation can redirect an owner-only credential, adopt retained protected credentials after failed cleanup/replacement, or finish an installation using anonymous/removed-initiator authority.
2. Unchanged keyed bindings retain without mutation regardless of order; native conflict/status responses and unrelated-workspace progress stay correct.
3. Initial authorized setup works and subsequent authority loss disables mounted saves/confirmations without discarding drafts or Cancel; affected native/component/browser checks establish both denied and allowed outcomes.

## ASCII UI preview

Use UI-01/UI-02 from [the plan](plan.md#ascii-ui-preview); the composition is unchanged. An unconfigured GitLab card enables creation for a maintainer. After authority loss, the existing form remains visible with disabled inputs/Save and available Cancel/discard. Phone confirmations close on denial. These states map to AC-AUTH-ROLES-AND-SCOPES-002.1 through .3.

```text
GitLab: not configured                 GitLab/Sentry: authority lost
  Host [editable]                       Host [disabled; draft retained]
  Token [editable]                      Token [disabled]
  [Save changes]                        [Save unavailable] [Cancel]
```

## Verification

Run from the backend PR repository root:

```sh
export TMPDIR="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/gitlab ./internal/jira ./internal/linear ./internal/sentry ./internal/agent/mcpconfig)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run TestMaintainerMCPBindingCannotRedirectOwnerOnlyCredential -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service -run TestMaintainerRepositoryEditsPreserveOwnerCredentialAssignments -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --name-only origin/main...HEAD -- '*.go' | xargs bash scripts/lint-go-changed
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
git diff --check -- docs/plans/workspace-maintainer
```

Run Task 02's exact component/type/locale/lint block from the UI PR repository root. On the combined backend/UI tree, build and capture from `apps/web`:

```sh
maintainer_capture_dir="$(mktemp -d "${TMPDIR:-/tmp}/maintainer-captures.XXXXXX")"
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project auth tests/auth/workspace-maintainer.spec.ts
cp -R .pr-assets "$maintainer_capture_dir/desktop"
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/auth/mobile-workspace-maintainer.spec.ts
cp -R .pr-assets "$maintainer_capture_dir/phone"
```

## Results

Provider/MCP suites pass; focused native bootstrap and callback tests pass, including demotion and account unavailability before and during exchange. New regressions reproduced their intended failures before repair. The UI passes 67 tests across 13 suites, native type checking, scoped Oxlint, pseudo generation, and all-locale validation. The provider network-gate regression proves unrelated workspace progress and rejects a stale same-workspace write. Documentation catalog, specification, public-page, and SQL validation pass. Fresh combined desktop and phone journeys each pass, including GitLab initial-setup hit targets and five newly captured screenshots. The targeted provider, repository retention, and native MCP bootstrap regressions also pass with `-race`. Final-head hosted reviews/checks remain pending. Earlier broad implementation verification remains historical evidence for unchanged boundaries; no full repository or full browser suite, deployment, or live provider verification is claimed.


## Full-review follow-up plan

CodeRabbit and Greptile completed full reviews of the first repair heads before this batch. Group their overlapping findings by the invariant rather than treating inline comments as the complete review.

1. Credential provenance and recipients: require a fresh GitLab PAT for a changed normalized origin on save/test; revalidate retained MCP bindings for stdio environment changes; persist Jira replacement credentials before a method change; deny protected legacy fallback after team recreation in Jira/Linear. Check GitHub PAT copy against the same replacement-before-authority invariant, reusing native compensation rather than another persistence owner. Use native HTTP/probe and encrypted-store paths with distinguishable tokens and opposite-outcome controls.
2. Error contracts and evidence: preserve the active-session cause of conditional repository deletion, GitHub 403 and Sentry 404 mappings, and Linear HTTP/WebSocket denial responses. Exercise the production installation actor resolver and both new settings authority mappings. Retain the existing mutation gates and avoid a second ACL or lock owner.
3. UI authority and drafts: keep dirty/discard/navigation state independent of permission to save across GitLab/Jira/Linear/Sentry. Recheck current authority for retained queued callbacks and open secret drafts. Use the existing `SettingsSaveDeferredError` signal so a skipped queued save cannot mark navigation safe or produce a server-error toast. Keep failed GitLab reads distinct from confirmed absence; clear pending Sentry delete state on revocation. Add regressions for retained callback → revocation, dirty → revoked → Reset, and permission loss/recovery without accidental confirmation reopening.
4. Contracts and delivery docs: reconcile external workflow authoring with the already-implemented `workspace.configure` guard, distinguish inherited owner authority, correct Shared grant/MCP eligibility and creation authority, document API-only owner opt-in, use portable verification setup, include every affected native package, and build before browser reuse. This does not expand the separately tracked pre-existing workflow permissions work.
5. Run focused failing regressions first, repair within the owning PR, apply the local correctness/evidence/simplicity rubrics, then run affected checks and fresh desktop/phone captures. Commit additively through hooks, update descriptions/evidence, push both branches, disposition all new inline threads and aggregate findings, and request fresh review. Cubic quota and required-policy lookup remain coverage gaps; no merge/deployment is authorized.

The first repair incorrectly gated dirty tracking with save authority. Preserve draft tracking and Reset while blocking mutation; backend enforcement remains independent. The local results below cover this follow-up; refreshed hosted evidence remains pending.


## Follow-up verification results

The full changed-package command ran all 18 native packages: 17 passed. `internal/agent/runtime/lifecycle` failed only `TestMissingCheckoutRecoveryLifecycleRestoresAndProjectsSelectedWorkspace` with `cd /dev/fd/3: Not a directory` on this Mac. The same focused test fails on an untouched archive of upstream `dcdb90ba`; its source and worktree implementation are unchanged by this feature. This is a remaining baseline gap, not a passing full lifecycle suite. The changed `TestWorkspaceIntegrationCredentialCannotBecomeSelectedProviderAuth` passes separately.

After the final PAT-copy repair, the complete GitHub package passes again. Focused race checks pass for GitHub/GitLab/Jira/Linear, native bootstrap authority, conditional repository deletion, and retention; SQLite store conformance passes under `-race`. No schema history changed. PostgreSQL evidence from the original role implementation remains historical; this follow-up did not rerun PostgreSQL.

The actual GitHub history owner public PAT → failed obsolete-token cleanup during host replacement → owner deletion → failed maintainer copy reproduced protected-token adoption. The existing PAT persistence/compensation path now also owns copies, and the regression passes without creating a destination authority row. This preserves pair locking and avoids a second write/rollback implementation.

UI verification passes 78 tests across 13 suites, native type checking, scoped Oxlint, and all-locale checks. Desktop and phone journeys each passed after the authority-loss/Reset scenario was added; final-commit recapture remains pending. A real save-coordinator regression reproduced a revoked queued draft being reported safe to leave; native deferred-save cancellation keeps navigation blocked without dispatching a mutation. External workflow authoring already used `workspace.configure`; only its stale design text needed reconciliation. The agreed maintainer authoring policy and separate pre-existing workflow-permission work remain unchanged. Final hosted review and check evidence remains pending until the additive repair commits are pushed.

The local correctness, evidence, and simplicity passes traced credential replacement before authority, native settings/bootstrap adapters, conditional delete errors, and queued-save cancellation. Copies reuse the existing PAT compensation owner; retained callbacks use the existing deferred-save signal. No new ACL, mutation gate, dependency, or save coordinator was added. These local passes are not independent reviews; fresh configured external review remains pending.

Both branches now merge upstream `4f2e0673` additively. The backend upgrade manifest preserves all session-notice and maintainer required columns; it parses without duplicate keys. After integration, SQLite store conformance passes under `-race` and SQL guard passes. Focused maintainer/bootstrap, conditional delete, GitHub authority/copy, lifecycle credential-selection, and session-notice checks pass across six native packages. UI typecheck, all 78 tests across 13 suites, locales, public docs (59 pages), specification/catalog validation, and delivery coverage pass on the updated base. The full 18-package results above remain pre-integration evidence; the unrelated macOS baseline failure remains a limitation. Final-commit combined browser recapture and external head review remain pending.


## Third review repair plan

All available reviewers completed on the second repair heads. Greptile reported no findings. CodeRabbit reported one backend inline PostgreSQL replay assertion, seven backend aggregate findings, and two UI aggregate findings. Keep this work in Task 03 and the same two PRs.

- Run the unchanged replay test on an isolated PostgreSQL database, record whether precision failure reproduces, and compare persisted timestamps before/after replay.
- Map protected PAT token-route denials to the native GitHub 403 response. Preserve invalid-token responses.
- Propagate a pre-commit coordinator archive failure before deleting a workflow; retain already-archived and post-commit behavior. This is the existing workflow-delete path newly offered to maintainers, not a change to the separately tracked role policy.
- Capture retained repository bindings inside the existing update transaction and return that committed snapshot without binding writes. Regress a native owner replacement between service read and maintainer commit, including the published response/event.
- Snapshot the previous workspace Jira token before a method-change replacement and compensate if metadata persistence fails, using the existing service gate and detached persistence context where required. Surface rollback failures; retain replacement-before-authority ordering. Cover previous/absent token, metadata failure, and a denied replacement write.
- Keep MCP dirty tracking independent of read-only state and use the native deferred signal for a queued callback after revocation. Preserve Reset/discard and existing backend checks; exercise the real form/coordinator boundary.
- Add Task 03 to the plan manifest, document `team_managed` schema additions separately from runtime delivery, preserve desktop capture manifests before the phone runner clears them, and record exact race/conformance commands.

Validate findings against native owners, add focused failing regressions, then implement the smallest corrections. Apply local correctness/evidence/simplicity checks without remediation agents. Run affected checks, normal-hook additive commits, exact-head tests, refreshed combined browser evidence/media, and new-head external reviews. No merge/deployment is authorized. Local verification is complete and recorded under [Third repair verification results](#third-repair-verification-results). Follow the PRs for current hosted-review and integration status.


### Reproducible race and replay checks

Run from the backend PR root. Set `KANDEV_TEST_POSTGRES_DSN` to an isolated test database for PostgreSQL coverage; native PostgreSQL cases skip without it. The full five-package command selects SQLite explicitly; the subsequent race/replay commands use the supplied PostgreSQL DSN where supported. This batch uses a disposable PostgreSQL 17 fixture, with no shared/live database changes. The browser commands above preserve each manifest before the next invocation clears `.pr-assets`; publish both retained capture sets.

```sh
export TMPDIR="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
(cd apps/backend && env -u KANDEV_TEST_POSTGRES_DSN go test -trimpath -tags fts5 -p 2 ./internal/github ./internal/jira ./internal/secrets ./internal/task/service ./internal/task/repository/sqlite -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race -p 2 ./internal/github ./internal/gitlab ./internal/jira ./internal/linear ./internal/backendapp ./internal/task/repository/sqlite ./internal/task/service -run '^Test(Maintainer|Failed|LegacyCleanup|StoredPAT|ConditionalRepository|UnboundRepository|InstallationActor|WorkspaceSettingsHTTP|DeleteWorkflowStops|CredentialAssembly|PostgresRepositoryRetainedBindingsSnapshot)' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/secrets -run '^Test(SharedSecret|PostgresSharedSecret)TeamManagementSchemaReplay$' -count=1)
```

The pre-repair PostgreSQL replay test passed on this Mac, whose observed timestamp had microsecond precision; it did not reproduce a precision failure here. Comparing persisted snapshots before/after replay preserves the migration invariant without depending on the caller's clock precision. The focused native regressions reproduced Jira overwrite/rollback errors, token-route 500, stale binding response, ignored coordinator archive failure, and MCP dirty/queued-save loss before repair; the adjacent allowed cases remain in their suites.


The Jira read-path review exposed another reachable state during the same replacement: a cache miss could build a client from the old site/auth method and the newly written token before metadata commit. A synchronized native regression observed `old.example api_token replacement-token` while the writer was paused after Set. Client assembly now uses the existing commit gate; network requests remain outside it. This is part of the same config/credential consistency boundary, with no new lock owner.


### Third repair verification results

All ten reported findings are addressed in their native owners or documentation. The complete GitHub, Jira, secrets, task service, and task SQLite packages pass (SQLite profile; no full lifecycle rerun). Focused race checks pass across the seven provider/bootstrap/repository packages, including the new PostgreSQL retained-binding snapshot case. The first PostgreSQL snapshot fixture supplied an unhydrated creation object to a binding-fenced update; reading the persisted binding set before the owner update corrected that fixture, and the affected race cases pass. SQLite/PostgreSQL store conformance passes under `-race`; both Shared-secret replay tests and SQL guard pass. The earlier upstream macOS checkout-recovery failure remains a separate limitation.

The UI passes 82 tests across 14 suites, native typecheck, and scoped Oxlint/formatting. The real MCP coordinator cases cover revoked dirty Reset/beforeunload, revoked queued cancellation, and an allowed queued save. Catalog/specification/public-page validation and delivery coverage pass. Local correctness/evidence/simplicity review kept existing mutation/transaction/save owners, added no schema or dependency, and preserved opposite-outcome controls. Configured external review remains the independent coverage step.

Final-commit combined browser captures, published media, and exact-head hosted evidence are maintained in the PR descriptions after publication. The plan remains in progress while source integration and external gates are outstanding.


## Fourth review repair plan

Both reviewers completed the third repair heads. Greptile reported no findings. CodeRabbit's remaining findings are the stale batch-verification sentence and a Jira token/config mismatch after both metadata persistence and credential restoration fail. The latter is a valid failure state; returning two errors does not make later probes safe.

Use the existing co-located SQL owners: the native encrypted secret store and Jira config store receive the same writer from backend bootstrap. Add a narrow transaction callback to the integration secret adapter, validate that writer identity, and commit encryption-backed token upsert plus the native config upsert in one database transaction. Keep client assembly under the existing gate. Remove compensating writes from this path; avoid a recovery map/journal, staged credential format, new schema, or a second configuration owner. Reject fresh-credential saves before mutation when a supplied custom store cannot provide the atomic capability; metadata-only saves retain their existing path.

Reproduce the double-failure probe first, then replace rollback-mock coverage with native SQLite/PostgreSQL transaction-abort, credential-write failure, cancellation, and successful replacement controls. Retain a meaningful client-assembly interleaving check. Update the local fake fixture's atomic contract explicitly. Correct the stale sentence with a link to completed local results and live PR status. Run affected service/store/adapter/bootstrap checks and normal-hook additive commits; unchanged UI source retains its verified 82 tests and browser/media evidence. Seek exact-head review of the completed change. No merge or deployment is authorized.


### Fourth repair verification results

The original compensating-write double failure reproduced a later probe receiving the replacement token with the old site. Fresh Jira credentials now commit with their configuration in one native encrypted-store transaction. The complete Jira, secrets, and integration secret-adapter suites pass under `-race` using SQLite and an isolated PostgreSQL 17 fixture. Native failure controls reject metadata writes and credential writes; cancellation rolls back the pair; successful retries expose the matching replacement pair. The client-assembly interleaving retains the existing gate. Unsupported custom capabilities and different writers reject fresh saves before effects, while metadata-only updates retain their supported path.

The first all-engine command used a URL DSN; six pre-existing PostgreSQL transfer tests append keyword options and rejected that mixed syntax. Repeating with a native keyword DSN passes all three complete packages. This was fixture invocation, not a product repair. SQL guard and changed Go lint pass. No schema, dependency, credential format, recovery state, or independent configuration owner was added.

Run the affected transaction checks from the backend tree with a disposable PostgreSQL DSN (keyword form also supports the existing transfer fixtures):

```sh
export TMPDIR="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/jira ./internal/secrets ./internal/integrations/secretadapter -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/jira ./internal/backendapp -run 'TestFailedAuthMethodMetadataWriteRestoresPreviousCredential|TestMaintainerMCPBindingCannotRedirectOwnerOnlyCredential' -count=1)
```

The second command passed: Jira 2.344s and native backend bootstrap authority 3.473s. This is the exact executed bootstrap regression; the shared-writer construction was also traced separately in native bootstrap. The bootstrap test checks maintainer credential authority, not real-provider connectivity.

The local correctness, evidence, and simplicity passes traced native bootstrap's shared writer, encrypted storage ownership, config persistence, cancellation, and reader assembly. A single native transaction replaces the compensating-write failure state; no new remediation subagent was used. UI source is unchanged, so its 82 tests, typecheck, and seven desktop/phone captures remain applicable. The stale batch-results sentence now links to completed evidence. Fresh hosted checks and exact-head AI follow-up are tracked in the PRs; source integration and deployment remain outstanding.


## Fifth review repair plan

The completed fourth-repair reviews leave two minor findings: record the already-passing exact bootstrap command/result, and avoid resetting Jira copy-target health before an unsupported atomic credential store rejects the copy. Keep Task 03 as the repair owner. Put the copy's existing health reset inside the same native token/config transaction, rather than adding a capability-preflight protocol that adapters would need to forward. Rejected credential/config writes must leave config, token, and health unchanged; successful copies still return pending health before the asynchronous probe. Exercise direct and adapter-wrapped unsupported stores, native transaction failure, and successful copy controls. Run affected Jira/store/adapter checks, preserve normal hooks and additive history, then seek fresh review.

CodeRabbit's UI Linked Issues pre-merge diagnostic still requires #5829 to land first. The requested sequential fork split deliberately keeps backend files out of #5830. Current combined source (backend `9687c095`, UI `138edeb9`) passes the API-backed desktop and phone journeys; this is local integration evidence, not upstream integration. Keep the dependency gate open until backend landing and rerun on fresh `main` before UI merge.


### Fifth repair verification results

The direct and adapter-wrapped unsupported-store regressions reproduced an attempted health write before credential rejection. Both now reject without touching config, token, or health. Copy-target pending health commits in the same existing native token/config transaction; the separate pre-write mutation and compensating re-probe are removed. Native SQLite/PostgreSQL metadata-failure and successful-copy controls pass, including a matching copied token/site and pending health in the returned snapshot. The complete Jira, secrets, and secret-adapter suites pass under `-race` in SQLite; the complete Jira suite also passes under `-race` with PostgreSQL 17 enabled. Fourth-repair full PostgreSQL secrets/adapter evidence remains valid for those unchanged owners. The exact fourth-repair bootstrap command/result is recorded above.

No additional capability-preflight interface, adapter protocol, storage schema, mutex, or recovery owner was needed. Local correctness/evidence/simplicity review followed both copy callers through the shared writer transaction and the existing asynchronous probe. UI source remains unchanged; its 82 component tests and latest combined desktop/phone journeys remain applicable. Current hosted review and the declared backend-first integration gate belong to the PRs.


Executed fifth-repair checks (all pass; PostgreSQL uses the isolated fixture through `KANDEV_TEST_POSTGRES_DSN`):

```sh
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/jira ./internal/secrets ./internal/integrations/secretadapter -count=1) # SQLite profile
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/jira -count=1) # SQLite and PostgreSQL enabled
(cd apps/backend && go run ./cmd/sqlguard ./internal)
bash scripts/lint-go-changed apps/backend/internal/jira/copy.go apps/backend/internal/jira/service.go apps/backend/internal/jira/service_management.go apps/backend/internal/jira/service_credential_rollback_test.go apps/backend/internal/jira/store.go apps/backend/internal/jira/scope_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

SQL guard reports no findings; changed Go lint reports zero issues. Catalog/specification and delivery coverage validation pass in both owning branches. These are focused local results; the earlier macOS lifecycle baseline gap, unavailable Cubic review, upstream integration, and deployment remain separate limitations.

## Backend CI follow-up

The Backend Static Checks job found a stale settings catalog snapshot. Regeneration puts the backend authority values into the snapshot on #5829. The PostgreSQL 16 job also reproduced the MCP replay failure. The replay test now compares the creation timestamp read before replay with the timestamp read after replay.

The settings contract checks and all 55 settings discovery tests pass. The agent settings store suite passes with the race detector and an isolated PostgreSQL 16 database. The suite also exercises SQLite.

```sh
node --test scripts/settings-contract-ci.test.mjs
(cd apps && pnpm --filter @kandev/web exec vitest run --maxWorkers 2 lib/settings-discovery)
(cd apps/backend && go test -trimpath -race -p=2 ./internal/agent/settings/store -count=1)
```

Set `KANDEV_TEST_POSTGRES_DSN` to the isolated database before the store suite. See #5829 for hosted check results.

The GitLab connection test now returns a permission error from the service. The HTTP regression checks the response when a maintainer requests an ambient credential. It reproduced HTTP 200 before the fix and passes with HTTP 403. The full GitLab suite passes on SQLite and PostgreSQL 16 with `go test -trimpath -race -p=2 ./internal/gitlab -count=1` from `apps/backend`.
