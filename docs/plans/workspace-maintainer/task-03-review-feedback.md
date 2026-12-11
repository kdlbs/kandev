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
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project auth tests/auth/workspace-maintainer.spec.ts
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/auth/mobile-workspace-maintainer.spec.ts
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
