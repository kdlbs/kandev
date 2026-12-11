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
(cd apps/backend && TMPDIR=/private/tmp go test -trimpath -tags fts5 ./internal/github ./internal/gitlab ./internal/jira ./internal/linear ./internal/sentry ./internal/agent/mcpconfig)
(cd apps/backend && TMPDIR=/private/tmp go test -trimpath -tags fts5 ./internal/backendapp -run TestMaintainerMCPBindingCannotRedirectOwnerOnlyCredential -count=1)
(cd apps/backend && TMPDIR=/private/tmp go test -trimpath -tags fts5 ./internal/task/service -run TestMaintainerRepositoryEditsPreserveOwnerCredentialAssignments -count=1)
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
