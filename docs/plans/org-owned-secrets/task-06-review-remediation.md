---
id: "06-review-remediation"
title: "AI review remediation"
status: done
wave: 6
depends_on: ["05-acceptance-docs"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-004
  - REQ-WORKSPACES-ORG-SECRETS-005
  - REQ-WORKSPACES-ORG-SECRETS-006
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-001.1
  - AC-WORKSPACES-ORG-SECRETS-001.2
  - AC-WORKSPACES-ORG-SECRETS-001.3
  - AC-WORKSPACES-ORG-SECRETS-001.4
  - AC-WORKSPACES-ORG-SECRETS-002.1
  - AC-WORKSPACES-ORG-SECRETS-002.2
  - AC-WORKSPACES-ORG-SECRETS-002.3
  - AC-WORKSPACES-ORG-SECRETS-002.4
  - AC-WORKSPACES-ORG-SECRETS-003.1
  - AC-WORKSPACES-ORG-SECRETS-003.2
  - AC-WORKSPACES-ORG-SECRETS-003.3
  - AC-WORKSPACES-ORG-SECRETS-003.4
  - AC-WORKSPACES-ORG-SECRETS-003.5
  - AC-WORKSPACES-ORG-SECRETS-004.1
  - AC-WORKSPACES-ORG-SECRETS-004.2
  - AC-WORKSPACES-ORG-SECRETS-004.3
  - AC-WORKSPACES-ORG-SECRETS-004.4
  - AC-WORKSPACES-ORG-SECRETS-005.1
  - AC-WORKSPACES-ORG-SECRETS-005.2
  - AC-WORKSPACES-ORG-SECRETS-005.3
  - AC-WORKSPACES-ORG-SECRETS-005.4
  - AC-WORKSPACES-ORG-SECRETS-006.1
  - AC-WORKSPACES-ORG-SECRETS-006.2
  - AC-WORKSPACES-ORG-SECRETS-006.3
  - AC-WORKSPACES-ORG-SECRETS-006.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 06: AI review remediation

## Outcome and baseline

Address all still-valid feedback on PR #5781 at `2c05ba7fe2416e2183f1d21134bcecf77b01895b`, including the grouped CodeRabbit review body. Greptile and CodeRabbit posted findings; cubic reached its monthly review quota and performed no review (neutral check); Claude/OpenCode skipped. The user explicitly authorized planning, implementation and additive PR updates. Preserve the original policies, personal compatibility, hidden metadata and admission boundaries. No merge, live credential or deployment change.

## Implementation plan

1. Restore effective personal automation choices before terminal/existing-workspace executor env resolution, using the existing personal-only reader and source-ID fence. Carry launch automation-run attribution through selected env resolution. Initialize workspace-only execution and session-bound utility secret contexts before resolving values. Reconstruct native agent-specific provider exclusions during Kubernetes recovery; exclude unused provider inputs while resolving unrelated env values.
2. Resolve proxy binding credentials after the asynchronous peer probe, retaining the existing post-resolution current-record authorization, rather than keeping pre-probe plaintext or adding another authority callback. Re-read the canonical task through the existing resolver. Preserve existing record CAS, revoke races and conservative exposure history.
3. Prevent name/value edits from replacing eligibility. For selection edits, reread preserved eligibility after workspace locks before merging hidden selections. Skip genuinely deleted rows/workspaces in read-only catalogs, while propagating actual storage failures and rejecting submitted unavailable workspaces. Keep inaccessible workspace IDs out of public proxy-reference keys without dropping deletion blockers.
4. Fence org creation against tenant cleanup using a tenant lock in the existing secret store, and refresh management identity while holding it. Reorder the native tenant deletion to remove accounts before secret cleanup: an admitted create either commits before cleanup (and is removed), or sees revoked account authority after cleanup. This avoids a permanent tombstone table and cross-owner organization-table queries. Preserve the implicit-organization path when Organizations is off. Extend native deletion/concurrency tests before relying on this sequence.
5. Refetch the org catalog after a committed local mutation to reconcile pre-existing rows; preserve identity and stale-response fences. Clear usage results between dialog openings. Strengthen both org browser journeys to assert the existing mock-agent child-process environment probe contains the delivered value. Repo-free launch intentionally skips setup scripts; asserting a preparation step is not a valid oracle here.
6. Add the missing native compatibility-callback control, reduce the two reported function complexity breaches with narrow helpers, fix public settings/deletion wording, and reconcile work-order command/result records and dependency prerequisites. Do not rerun unaffected broad checks solely for record formatting; unavailable historical command-level evidence remains explicit.

## Verification and sequencing

Extend existing focused cases first, demonstrate each material regression before its production fix, then rerun affected owners under `go test -race -trimpath`: secrets, lifecycle, llmproxy, backendapp, task service and org. Use isolated PostgreSQL with independent connections and real lock barriers for deletion races; SQLite remains covered. No schema change is planned, but run SQLguard and storage conformance for transaction changes. Serialize Go lint and broad race runs.

Run affected frontend hook/unit cases, typecheck, lint/i18n, and the desktop/320px org browser journeys with a deliberate wrong-value control for the strengthened process oracle. Existing UI layout is unchanged; recapture screenshots only if user-visible presentation changes. Run spec/public-doc validators and normal commit hooks. Record per-finding disposition, local results, gaps and current-head hosted evidence. Reuse valid initial verification; retain the known failed/incomplete suite limitations.

## Feedback inventory

Inline: Greptile restart choices and catalog race; CodeRabbit recovery exclusions, workspace-only execution, session utility context, proxy probe/transfer, eligibility resurrection and duplicate catalog race. Grouped body: tenant-create cleanup race; deleted-secret and deleted-workspace read races; proxy reference privacy; compatibility callback coverage; repository validation complexity; automation-run attribution; usage reopen freshness; process-step oracle; per-command results; fresh-worktree install prerequisites; personal deletion wording; actual settings path; ListScoped complexity. The duplicate catalog reports share one fix. Every unresolved inline thread receives a verified disposition; grouped findings are recorded here and summarized in the PR update.

## Results

Local remediation and affected verification are complete on the additive working tree based on `2c05ba7fe2416e2183f1d21134bcecf77b01895b`. PR delivery, thread replies and exact-head hosted review remain external follow-through; no full-suite, deployment or merge-readiness claim is made.


### Finding dispositions

| Finding | Disposition and verification scope |
| --- | --- |
| Greptile restart choice (4839624648) | Restore personal-only choices and source fence before executor env resolution; focused terminal regression and native saved-choice writer/launch fixture |
| Greptile catalog race (4839624659), duplicate CodeRabbit 4839958876 | Refetch after committed mutation; preserve existing rows, saved row and identity/stale-response fences; deferred-read regression |
| Recovery exclusions (4839958824) | Load native session profile/agent before filtering provider keys/prefixes; auth.env consumer test with unrelated-token control |
| Workspace-only creation (4839958835) | Install operation context before preparation and remote create; native creation -> Sprites selected-auth consumer; removing the context reproduces failure |
| Session utility context (4839958846) | Bind existing execution before provider/env resolution; actual inference receiver, ledger and denied-workspace control |
| Proxy probe-time authority (4839958853) | Build binding after probe and retain reauthorization after credential lookup, using current task/account; probe-time authority mutation denies peer installation |
| Eligibility resurrection (4839958863) | Skip untouched eligibility; reread preserved IDs after workspace locks; real PostgreSQL deletion interleavings |
| Grouped: create versus tenant cleanup | Tenant fence plus in-fence current manager check; accounts removed before cleanup; native lifecycle ordering and PostgreSQL admitted-create cleanup |
| Grouped: deleted picker row | Skip only not-found/denied entries; retain storage-error propagation; deleted-row and storage-fault controls |
| Grouped: deleted workspace metadata | Omit missing workspaces only in read-only filtering; submitted-workspace validation remains strict |
| Grouped: proxy reference privacy | Remove workspace component from public keys; retain route identity and deletion blocker; actual reference collector regression |
| Grouped: compatibility setter coverage | Native pointer validator installs callback, forwards workspace, and propagates denial; allowed/denied controls |
| Grouped: repository validation complexity | Extract reference lookup; retain count/key/duplicate checks and existing native write regressions |
| Grouped: automation-run attribution | Inherit operation run ID when caller omits it; native selected env -> ledger assertion |
| Grouped: usage reopen freshness | Clear prior history/error before a fresh dialog request; deferred response regression |
| Grouped: process oracle | Use the existing actual child-process environment probe; the suggested setup-script step is intentionally absent for repo-free tasks. Wrong-value sensitivity failed as expected; corrected desktop/phone journeys passed |
| Grouped: per-command records | Record known command results and explicit missing historical aggregate receipts, with stronger substitute evidence; do not reconstruct unretained history |
| Grouped: dependency prerequisites | Add frozen workspace install before frontend commands; initial install already passed |
| Grouped: personal force-deletion docs | Scope fail-closed guarantee to Org; explain personal env omission |
| Grouped: actual secret settings path | Use Settings > Global Secrets |
| Nit: ListScoped complexity | Extract global list branch without changing authorization or error propagation |

The first new frontend regression run failed for the two reported behaviors; all nine focused tests passed after the fixes. Runtime RED reproduced terminal choice, lost run attribution and utility context; provider-exclusion RED recorded three exposures where only the unrelated input should be resolved. The probe-time authority regression reproduced a successful installation before the resolution-order repair. PostgreSQL RED reproduced both workspace eligibility resurrection cases; the current-manager create test reproduced a successful late orphan write. These records establish causal regressions rather than assuming every review suggestion was correct.

Broader race checks exposed an existing archive-during-credential-lookup control invalidated by the first proxy reorder. Final ordering is probe -> resolve current credentials -> existing reauthorization -> CAS/push. The archive/revoke controls remain intact. The initial strengthened browser assertion failed on an empty step list with both correct and incorrect values: source confirms repo-free preparation is skipped. That attempted oracle is rejected; the shared journey now reuses the existing mock-agent child-environment evidence writer instead. No repository-free script behavior is added.

The corrected child-process oracle passed on desktop (17.2s; 27.1s runner). With only the UI-created credential changed to a distinguishable wrong value, the same journey failed at the receiver-value assertion, rather than a mocked resolver or unrelated setup error. Positive test source was restored. The final proxy reorder also preserves generation-conflict classification by validating the freshly read install record after lookup; the existing revoke-fence assertion remains unchanged.


### Final local verification (December 8, 2026)

All commands below ran against the integrated remediation tree. Backend commands use `apps/backend`; web commands use `apps/web`. PostgreSQL used an isolated PostgreSQL 17 container and a keyword DSN via `KANDEV_TEST_POSTGRES_DSN`; `TMPDIR=/private/tmp` avoids the documented macOS symlink issue. Raw logs and synthetic assets remain outside the source branch.

| Command or retained check evidence | Result |
| --- | --- |
| `GOMAXPROCS=4 go test -trimpath -race -tags fts5 ./internal/secrets -count=1` | Full package passed, 6.841s, including independent-connection PostgreSQL deletion interleavings |
| `go run ./cmd/sqlguard ./internal` | Passed |
| `GOMAXPROCS=4 go test -trimpath -race -tags fts5 ./internal/persistence/storeconformance -count=1` | Full SQLite/PostgreSQL conformance passed, 207.228s |
| Affected backend race command below | Secrets, org, task service, lifecycle and backendapp passed. Proxy failed existing archive/revoke assertions during the first reorder; both were preserved and repaired, with the final full proxy rerun below |
| `go test -trimpath -race -tags fts5 ./internal/agent/llmproxy -count=1` | Full proxy package passed, 10.077s |
| `go test -trimpath -race -tags fts5 ./internal/backendapp -run '^TestOrgSecretProxyBrokerCurrentAuthorityAndExposure$' -count=1 -v` | Exact-name verbose rerun passed, 3.768s; both A2 and A1-static cases executed |
| `bash scripts/lint-go-changed` with the changed-Go path list | Passed, zero issues after extracting the two reported complex helpers; final commit hooks check the last broker edit |
| `pnpm run lint`, `pnpm run typecheck`, `pnpm run i18n:check` | Each passed; final direct TypeScript/lint checks also passed after restoring permanent child-probe source |
| Focused Vitest run | Initial retained aggregate: six suites / 42 tests passed, but its exact selection was not retained. Task 07 reran the six explicit files below: 47 tests passed, including catalog, identity, usage and workspace-option controls |
| Prettier check of six affected TS/TSX source/test files | Passed |
| `pnpm run e2e:run --host --project auth -- tests/auth/org-secrets.spec.ts --retries=0` | Passed: actual child receiver, exposure history and revoked-access behavior; 17.2s case / 27.1s runner |
| `pnpm run e2e:run --host --project mobile-chrome -- tests/auth/mobile-org-secrets.spec.ts --retries=0` | Passed at 320px: same child receiver and revocation assertions; 19.7s case / 30.4s runner |
| Wrong-value browser control | Failed at receiver equality with expected `synthetic-org-credential-value`, received `synthetic-wrong-delivered-value`; positive test source restored |
| `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, `git diff --check` | Passed before final result reconciliation; normal commit hooks validate committed documentation |

The first full secrets run used a URI DSN that the legacy transfer-test fixture cannot extend with its keyword `options` suffix. Repeating with a keyword DSN passed without code changes. This was fixture configuration, not a production defect. The original failed/incomplete canonical browser run, full lifecycle host/baseline failures and mobile plugin-form intermittency in task 05 remain explicit gaps; unaffected broad suites were not repeated. Fresh desktop/phone screenshots from the corrected journeys were published separately and anonymously verified. No real provider or hosted runtime CI is inferred from local mocks.


### Reproducible focused commands

Run the affected backend selection from `apps/backend` (the first combined run had the proxy failures documented above; use the final package results for its repaired behavior). Ordinary regex pipes are intentional:

```sh
go test -trimpath -race -p 2 ./internal/secrets ./internal/agent/llmproxy ./internal/org ./internal/task/service ./internal/agent/runtime/lifecycle ./internal/backendapp -run 'OrgSecret|OrgReview|SharedSecret|SecretReference|RepositorySecret|SecretBindings|TaskAgentExecutorCompatibility|ExecuteInferenceProfilePrompt|ExecutorProfileEnv|KubernetesRecovery|CreateExecution|GetOrEnsureExecution|ProviderEnv|LLMProxy|OrganizationDeletionUsesWorkspaceLifecycle'
```

Run these six frontend suites from `apps/web`. Task 07's rerun passed all 47 tests; the earlier 42-test aggregate is historical and is not claimed to be this exact file selection. The run also wrote an external JSON report using Vitest's JSON reporter.

```sh
pnpm exec vitest run \
  hooks/domains/settings/use-org-secret-options.test.tsx \
  hooks/domains/settings/use-secret-usage.test.ts \
  hooks/domains/settings/use-workspace-secret-options.test.ts \
  components/settings/secrets-settings.test.ts \
  components/settings/secrets-list-item-row.test.tsx \
  lib/api/domains/secrets-api.test.ts
```
