---
id: "10-atomic-review-boundaries"
title: "Atomic authorization and write responses"
status: in_progress
wave: 10
depends_on: ["09-git-preflight"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-005
  - REQ-WORKSPACES-ORG-SECRETS-006
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-001.3
  - AC-WORKSPACES-ORG-SECRETS-001.4
  - AC-WORKSPACES-ORG-SECRETS-002.3
  - AC-WORKSPACES-ORG-SECRETS-003.1
  - AC-WORKSPACES-ORG-SECRETS-003.2
  - AC-WORKSPACES-ORG-SECRETS-003.3
  - AC-WORKSPACES-ORG-SECRETS-005.1
  - AC-WORKSPACES-ORG-SECRETS-006.3
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 10: Atomic authorization and write responses

## Outcome and baseline

Both active reviewers completed integrated head `c93eb11cb5cbfd5c49925725259a0593e271d485`. Task 09 handles Greptile's Git preflight finding. This work order handles all CodeRabbit findings and its earlier proxy-thread follow-up. Preserve the accepted admission model: an authorized operation may finish after a later authority change; subsequent operations recheck. No continuous network-handoff fence, new transport, schema, grant or tenancy redesign.

## Plan

1. Extend the existing secret snapshot transaction with an eligibility callback held under its secret lock; reserve the SQLite writer for the same invariant. Metadata reference checks use the corresponding non-decrypting checked snapshot. This keeps the selected policy stable while the native current workspace decision is evaluated. A real PostgreSQL interleaving must deny the viewer/removed-workspace/promoted-collaborator combination, while a collaborator in a still-selected workspace succeeds.
2. Recheck management identity after update/delete locks and refresh identity before workspace-merge checks. Return the committed metadata from the same write transaction, with visible workspace projection prepared before commit. Use the database's returned timestamp. Post-commit reads must not turn a successful rotation into a failure. Cover demotion while waiting and injected post-write read failure; preserve rollback and hidden selections.
3. Reuse the repository's existing versioned binding writer when retaining Org references. A concurrent removal changes the revision, so a stale save conflicts rather than resurrecting a reference it could not newly add. Keep unrelated saves with still-present references working, and verify checkout-default preservation.
4. Return picker metadata from the row that passed authorization. Strengthen the existing validation call with task attribution and the personal-copy assertion with a successful result. Compare normalized Sprites token keys, with padded-key regressions. Correct Global Secrets navigation and personal/Org forced-deletion prose in the remaining public page.
5. Keep the overall plan/acceptance status open while canonical E2E and upstream acceptance remain incomplete. Clarify admission versus later revocation in the requirements, design and PR body. The stronger post-resolution proxy handoff request is outside the accepted contract; verify the existing admitted-operation boundary and later denial, then post a grounded disposition rather than promise cancellation.
6. Run causal RED/GREEN, full affected secret/proxy/remote-auth/environment race suites and focused native service/lifecycle regressions, real PostgreSQL races, SQLguard and storage conformance for transaction changes. Serialize lint and race suites. Validate docs and normal hooks, push additively, disposition every current/older finding, then request fresh exact-head reviews.

## Feedback inventory

| Finding | Initial disposition |
| --- | --- |
| 4841664069 coherent policy/role state | Actionable; authorization callback inside the policy snapshot lock |
| 4841664082 stale preserved repository binding | Actionable; existing transactional version fence |
| 4841664049 committed rotation reported failed | Actionable; committed result without fallible post-commit projection |
| Grouped management demotion during lock wait | Actionable; current manager inside locked update/delete |
| Grouped stale picker row | Actionable; construct from authorized/redacted row |
| Grouped attributed validation ledger | Strengthen existing call; no redundant case |
| Grouped personal-copy assertion | Require success and personal Global result |
| Grouped padded Sprites token keys | Actionable; normalize reserved key before prohibition |
| Grouped Global Secrets navigation | Correct remaining public page |
| Grouped personal force deletion | Scope launch-blocking statement accurately |
| Grouped plan done status | Keep plan/acceptance open; local fix results remain separately recorded |
| Earlier proxy reply 4840740472 | Stronger post-admission cancellation/handoff fence is outside the accepted boundary; verify and explain before resolving |

## Current-main reconciliation

Upstream advanced from `6d1c5df764ee7f1bc04f9d08b0550f74fb9a353a` to `1ac5319b91dd90a9e6575e3bb01212b4003a5a8b` (#5764 and #5767) during remediation. Merge additively before publication. Preserve both launch secret context and the new captured Copilot launch actor, Org-aware utility resolution, and the incoming scoped personal discovery helper. Keep the incoming secrets-load error state and request cancellation in the Org-aware hook wrapper. The incoming credential, profile, catalog and public-doc changes remain owned by upstream.

## Results

In progress. CodeRabbit's complete review is read; delivery waits for this batch's verified dispositions. Task 09's focused/native race checks passed. The atomic policy/role, demoted rotation, stale repository binding, committed-response and stale picker regressions first failed on their original defects. The Sprites regression was corrected to use the actual reserved `SPRITES_API_TOKEN`, then separately failed with the normalization change reverted and passed with it restored.

Full secrets race coverage with real PostgreSQL passed (7.840s). Full proxy (10.330s), remote-auth (1.956s), and environment (1.798s) race suites passed. The first broad run exposed single-connection test-fixture starvation after moving authority checks inside the writer transaction; it was stopped with stack evidence. Secrets tests now use the native separate SQLite reader pool; the integrated MCP fixture permits independent authority-read connections. No production pool setting changed. Focused lifecycle (5.478s), task service (3.194s), and settings controller (1.832s) race cases passed; the full MCP suite also passed (3.917s). Backend integration passed (6.998s) after the fixture correction.

The merged secrets hook tests passed (4 files, 19 tests). A direct `tsc` attempt exhausted its default heap; the repository's `pnpm run typecheck` then passed. Specs and all-spec lint passed (492 decisions, 2256 specs), and all 59 public pages validated. Fresh desktop (17.2s) and 320px phone (20.6s) journeys passed on the merged source with the actual child-environment receipt, no retries, and current captures. Full SQLite/PostgreSQL storage conformance passed (233.253s), and SQLguard passed. Changed-Go lint passed with zero issues across the feature paths against current main. Normal commit hooks are required before publication. Exact-head hosted review and the canonical-suite gaps remain open.


Reproduce the transaction and consumer checks from `apps/backend`, with `KANDEV_TEST_POSTGRES_DSN` set to an isolated PostgreSQL instance for database coverage:

```bash
TMPDIR=/private/tmp GOMAXPROCS=4 go test -trimpath -race -p 2 ./internal/secrets ./internal/agent/llmproxy ./internal/agent/remoteauth ./internal/agent/runtime/environment
TMPDIR=/private/tmp GOMAXPROCS=4 go test -trimpath -race -p 2 ./internal/agent/runtime/lifecycle ./internal/backendapp ./internal/task/service ./internal/agent/settings/controller -run 'Org|SecretBindings|ProfileDiscovery|UtilityProfile|CopilotAppGrant|LLMProxy|RepositoryCheckout|SecretHandle'
TMPDIR=/private/tmp GOMAXPROCS=4 go test -trimpath -race -p 2 ./internal/agent/mcpconfig
TMPDIR=/private/tmp GOMAXPROCS=4 go test -trimpath -race -p 2 ./internal/persistence/storeconformance -count=1
TMPDIR=/private/tmp GOMAXPROCS=4 go run -trimpath ./cmd/sqlguard ./internal
```

From `apps/web`, `pnpm run typecheck` passed. The exact frontend test selection was:

```bash
pnpm exec vitest run hooks/domains/settings/use-secrets.test.ts hooks/domains/settings/use-org-secret-options.test.tsx components/settings/repository-secret-bindings.test.ts app/actions/workspace-repository-secrets.test.ts
```

Four files ran (19 tests). From the repository root, `pnpm --dir apps/web e2e:run --host --project auth -- tests/auth/org-secrets.spec.ts --retries=0` and its `--no-build --project mobile-chrome -- tests/auth/mobile-org-secrets.spec.ts` companion passed. Temporary capture instrumentation was restored afterward. Captures were inspected, compressed, published on a separate immutable media ref and anonymously checked byte-for-byte. The overall plan and canonical-suite gaps remain open; no live provider, deployment or exact-head hosted review is inferred.
