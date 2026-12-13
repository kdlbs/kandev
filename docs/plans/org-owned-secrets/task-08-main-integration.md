---
id: "08-main-integration"
title: "Current main integration"
status: done
wave: 8
depends_on: ["07-review-edge-cases"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-006
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-001.2
  - AC-WORKSPACES-ORG-SECRETS-006.1
  - AC-WORKSPACES-ORG-SECRETS-003.3
  - AC-WORKSPACES-ORG-SECRETS-006.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 08: Current main integration

## Outcome and baseline

While awaiting AI review, `origin/main` advanced from `25b9bc1ad6f7a6bc0e97cebf90ee5926d3714b1c` to `6d1c5df764ee7f1bc04f9d08b0550f74fb9a353a` (external agent access and two runtime fixes). Integration into local head `3f053d73efa0a8388d9f7aea88bd73bf752f735e` has one textual conflict: the required-store catalog. The existing fixup authorization covers additive conflict resolution and compatibility repairs. Preserve incoming contracts and the step-2 outcome.

## Plan

1. Merge current main additively, preserving both new external-auth tables and `org_secret_workspaces`. Inspect automatically merged task authorization, reference validation, startup wiring, upgrade manifest and public docs. Preserve incoming module versions/checksums and run module integrity checks.
2. Align Org-secret authority with main's explicit split between operator authority and tenant membership. Operator status still grants no Org access; a real operator account's separate current OrgID/role can authorize access, as current main now requires. Extend the existing policy matrix and current-identity controls before changing the old blanket Instance rejection. No new tenant reach or token grant.
3. Run full secrets race coverage, affected native Org/external authorization and recovery regressions, SQLguard and SQLite/PostgreSQL store conformance on integrated inputs. Run changed-Go lint sequentially, spec/public-doc checks and normal merge hooks. Reuse unchanged UI screenshots/journeys, with no full browser rerun claim. Record exact commands/results and material gaps.
4. Push the additive merge and reviewed fixes, update the PR's owned validation section, reply to the two completed review findings and request current-head CodeRabbit/Greptile reviews. Retain cubic quota, skipped maintainer workflows and unknown required policy separately.

## Results

The catalog conflict is resolved in favor of both independent schema invariants. Automatically merged task authorization/reference validation retains both the Org-secret gates and incoming external-access checks; startup wiring retains both integrations. The upgrade manifest retains both sets of post-upgrade invariants and has no duplicate JSON keys. `go mod tidy` left incoming module files unchanged; `go mod verify` passed.

The new current-membership regression failed against the obsolete blanket Instance rejection, then passed after the repair (0.871s). It covers administrator/member/guest policy outcomes with and without current-identity refresh, including a stale operator-only request whose current account has joined a tenant. Removing current tenant membership still denies access: the operator bit itself grants nothing.

Backend commands below ran from `apps/backend`, with `TMPDIR=/private/tmp`, `GOMAXPROCS=4`, and an isolated PostgreSQL 17 keyword DSN in `KANDEV_TEST_POSTGRES_DSN` for full owner/conformance runs:

```sh
go mod tidy
go mod verify
go test -trimpath ./internal/secrets -run '^TestOrgSecretOperatorUsesCurrentTenantMembership$' -count=1
go test -trimpath -race -p 2 -tags fts5 ./internal/secrets ./internal/auth ./internal/auth/store ./internal/authz ./internal/org -count=1
go test -trimpath -race -p 2 -tags fts5 ./internal/backendapp ./internal/task/service ./internal/agent/runtime/lifecycle -run 'Org|External|FirstAdmin|KubernetesRecovery|SecretBindings|TaskAgentExecutorCompatibility' -count=1
go run ./cmd/sqlguard ./internal
go test -trimpath -race -tags fts5 ./internal/persistence/storeconformance -count=1
go test -trimpath -race -tags fts5 ./internal/agent/llmproxy -count=1
```

All race commands passed. Full owners: secrets 7.355s, auth 12.558s, auth/store 1.295s, authz 3.355s, org 1.700s. Focused integrated owners: backendapp 19.486s, task service 3.337s, lifecycle 3.309s. Full SQLite/PostgreSQL conformance passed in 211.493s; full proxy passed in 10.386s. SQLguard passed. Web `pnpm run typecheck` passed on the merged source. Spec catalog validation passed (492 decisions / 2,256 specifications), all-spec lint passed, and public-doc validation passed (59 pages). Whitespace checks passed.

Changed-Go lint passed with zero issues on all 80 feature Go files/packages selected against current main. Normal merge hooks remain required before delivery. The earlier 47-test frontend run and desktop/phone receiver journeys predate this main merge; their owning secret UI did not change, and no fresh browser sweep is claimed. Earlier full-lifecycle baseline reproductions apply to pinned main `25b9bc1a`; full lifecycle and the failed/incomplete canonical browser suite were not repeated against `6d1c5df7`. Those gaps remain explicit. Current-head hosted review, maintainer CI and live providers remain external follow-through, not inferred from the merged local checks.
