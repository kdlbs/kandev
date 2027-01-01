---
id: "02-management-bindings"
title: "Management and native bindings"
status: done
wave: 2
depends_on: ["01-ownership-policy"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-005
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-001.1
  - AC-WORKSPACES-ORG-SECRETS-001.2
  - AC-WORKSPACES-ORG-SECRETS-001.3
  - AC-WORKSPACES-ORG-SECRETS-001.4
  - AC-WORKSPACES-ORG-SECRETS-002.1
  - AC-WORKSPACES-ORG-SECRETS-002.2
  - AC-WORKSPACES-ORG-SECRETS-002.3
  - AC-WORKSPACES-ORG-SECRETS-002.4
  - AC-WORKSPACES-ORG-SECRETS-005.1
  - AC-WORKSPACES-ORG-SECRETS-005.2
  - AC-WORKSPACES-ORG-SECRETS-005.3
  - AC-WORKSPACES-ORG-SECRETS-005.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 02: Management and native bindings

## Summary and scope

Make org ownership administrable through existing settings and bindable through native profile/provider/executor, MCP, and repository inputs. Reuse metadata-only service authority from task 01 for HTTP and WebSocket, existing auth/settings interlocks, API clients/types, state/hooks, and selectors. Add safe current policy/ownership labels, reachable workspace filtering, explicit sharing confirmation, usage/reference privacy, and missing-reference retention.

Require org config authority for central management. Workspace binding requires `secret.manage` and eligible org reference; repository mutation keeps its normal `repository.manage` check. A profile can store an own-tenant direct org default even when runtime later needs an allowed workspace. Keep ordinary personal sources and unchanged unavailable refs valid on unrelated edits. Cover all catalog writers/marketplace and both protocols rather than only visible route guards.

Exclude runtime resolution/admission wiring, workspace-provided slots, a new settings dashboard, a second assignment API, and live settings changes.

## Acceptance

1. Real save/readback through each native owner preserves reference IDs and exposes no value/use row. Denied HTTP/WS mutation preserves policy/value/revision; guessed secret/workspace IDs cannot bypass authority or reveal private names.
2. Administrator management and eligible non-admin workspace binding are distinct on desktop/phone; missing/loading/denied states preserve drafts and safe repair actions.
3. Native UI selectors and API validation accept eligible org inputs while preserving personal/Shared semantics, destination/conflict checks, and existing supported auth modes.

## ASCII UI preview

Use the plan's [UI-01](plan.md#ascii-ui-preview) editor and phone composition and UI-02 picker. Structure is required; copy/spacing is illustrative. Desktop aligns field controls; phone stacks them within the existing scrolling editor.

```text
Ownership [Org v]       Access [Selected workspaces v]
Allowed workspaces [Search reachable workspaces]
[x] Search   [x] Data
Use can expose this credential.             [Save]
```

Phone excerpt:

```text
Access
[Selected workspaces             v]
Allowed workspaces
[Search reachable workspaces      ]
[x] Search
[x] Data
[Cancel]                   [Save]
```

Non-admins do not get value/policy edit actions; eligible managers can bind an `Org / Selected workspaces` row. Long selected names truncate within controls; dropdown options expose full names. Include the UI-03 safe missing-reference/read-only/error state, 44px phone actions, visible focus, labels, all supported locales, and contained 320px layout.

## Likely files and dependencies

`apps/backend/internal/secrets/handlers.go`, backend catalog/reference wiring, agent settings profile validation, task service repository/executor-profile validation; `apps/web/lib/{types/http-secrets,api/domains/secrets-api}.ts`, existing settings state/editor/rows, profile inline selector, MCP selector, repository bindings, related hooks and locales. Dependencies: task 01's policy-aware metadata and central transaction contracts. Do not duplicate policy evaluation in frontend or per-consumer guards.

## Verification

Extend existing suites and propose `TestOrgSecretNativeBindingAuthority` with actual owner saves and denied caller readback, not only a helper invocation. Browser management cases are proposed in `tests/auth/org-secrets.spec.ts` and `tests/auth/mobile-org-secrets.spec.ts`; task 05 extends these same files for runtime acceptance.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/secrets ./internal/agent/settings/controller ./internal/agent/settings/handlers ./internal/agent/mcpconfig ./internal/agent/mcpconfig/registry ./internal/task/service ./internal/backendapp -run 'OrgSecret|SecretReference|SecretBinding|SharedMCPCatalog|GlobalSecret' -count=1)
(cd apps/web && pnpm exec vitest run components/settings/secrets-settings.test.ts components/settings/secrets-list-item-row.test.tsx lib/api/domains/secrets-api.test.ts)
(cd apps/web && pnpm run lint && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm run e2e:run --host --project auth -- tests/auth/org-secrets.spec.ts --grep 'management|binding' --retries=0)
(cd apps/web && pnpm run e2e:run --host --project mobile-chrome -- tests/auth/mobile-org-secrets.spec.ts --grep 'management|binding' --retries=0)
git diff --check
```

Do not use `--no-build` for first/changed-input runs. Browser cases must arm causal response waits before save/read-usage/reference actions and assert persisted outcomes after reload. Tests and new files named here are planned additions. Record actual changed-Go lint paths using `bash scripts/lint-go-changed` and the repository's formatting rules. No external credentials/provider needed for settings fixtures.

## Results

Implemented native HTTP/WS org metadata routing, central management, workspace binding checks, native profile/provider/config/repository validation, deletion reference inventory and desktop/phone settings/selectors. Explicit org-inclusive metadata is isolated from personal caches and fenced by current identity; stale results cannot replace current identity or local mutations. Unchanged unavailable org field/source pairs survive unrelated saves; new/changed selections validate. Provisioning-only credentials remain personal.

`TestOrgSecretNativeProfileAndRepositoryReferenceUpdates` exercises actual executor/config/provider/repository writes, reference discovery, blocked normal deletion/forced deletion, unrelated saves/readback and changed-reference rejection. `TestOrgSecretProfileUpdatePreservesUnavailableReferences` exercises the native agent writer. Focused integrated race checks passed. Frontend lint/typecheck/i18n and focused suites passed; task 05 records final browser evidence. Policy-payload regression was reproduced with the old unconditional allowlist payload and passed with the corrected policy-dependent payload. Independent conformance followup found the native writer repairs sound.

Current-tenant callback regression: the real `sharedSecretAuthorityFor` adapter and task workspace resolver accepted a former-tenant workspace from a stale WebSocket context even after the org identity resolver had switched the account to its current tenant. Native RED observed the incorrectly successful selection. Org methods now propagate the refreshed identity context to workspace/privacy owners, and the References entry point rebinds after existing management lookup so its error ordering remains intact. The opposite control uses a current-tenant workspace through the same stale transport context. Focused race checks passed (secrets 3.938s; backendapp 6.787s), and changed-package lint reported zero issues.

### Required-command evidence at the initial Ship checkpoint

- `pnpm install --frozen-lockfile` (from `apps/`): passed before frontend checks.
- The filtered multi-package Go command above: exact aggregate invocation receipt was not retained. Substitute evidence: full race suites passed for secrets, controller, handlers, MCP, registry, task service and backendapp; named native writer regressions are recorded in Results. This is not a claim that the exact filter command passed.
- The three listed Vitest files: passed as part of the focused frontend run (18 suites / 144 tests across the affected surface).
- `pnpm run lint`, `pnpm run typecheck`, `pnpm run i18n:check`: passed.
- Desktop and mobile E2E commands: both full org files passed; the exact `--grep` variants were not separately recorded. Their management and binding checks are included in those journeys.
- `git diff --check`: passed. Later remediation evidence is owned by task 06.
