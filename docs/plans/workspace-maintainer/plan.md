---
created: 2026-12-11
status: in_progress
requirements:
  - REQ-AUTH-ROLES-AND-SCOPES-002
system_design:
  - ../../specs/auth/system-design/workspace-maintainer.md
legacy_specs: []
---

# Workspace maintainer implementation

Source: https://github.com/kdlbs/kandev/issues/5807
Baseline: upstream dcdb90ba. Execution authorized by the user on 2026-12-11 after planning; subsequent user authorization includes commit, push, and publication of both split PRs as ready for review. Deployment is outside this work package.

## Outcome and invariants

Multiple direct or unit-inherited maintainers can author workflows, automations,
repositories and ordinary workspace defaults, manage team-owned credentials,
integrations and MCP definitions, and run provided profiles without personal
provider keys. Accounts with owner authority retain membership, transfer, deletion
and relocation. One `owner_id` records the accountable owner; unit inheritance can
give additional accounts owner authority.
Existing intended role permissions remain intact; documented owner-only integration
configuration is now enforced through row-aware service guards. Separate workflow
permission fixes may land independently. No organization-wide authority or transcript bypass.

Central credential values, policies, definitions and bindings remain protected.
Credential use eligibility, executor access, task admission, exposure history and
protected automation transcripts remain enforced. Preserve omitted fields and
saved references on unrelated updates. Mixed requests containing forbidden
changes must fail before configuration or cleanup effects; existing provider
compensation owns later I/O failure recovery.

## Implementation shape and simplification

Add maintainer between owner and collaborator in every direct/inherited role
contract. Add workspace.configure and team.config.manage; retain owner-only
workspace.manage, secret.manage and member.manage. Owners also get new scopes.
Keep profile credential assignment writes owner-only. Runtime collaborator use
policies include maintainers without broadening owner-only policies.

Existing resources remain owner-managed. Team resources have an explicit persisted
team_managed flag, fixed at creation; default false preserves legacy protection.
Maintainer creates become team-managed, owner creates may explicitly choose team
management. Any maintainer can manage team resources. Do not infer authority from
creator identity, MCP source, credential eligibility, or UI visibility. No general
ACL/editor and no change-protection operation: immutable management authority
avoids adding cross-service protection transitions and their concurrency protocol
without a current requirement. Delete/recreate never reuses protected identity.

## Work sequence

1. Role/scopes/inheritance, workspace authoring boundary and shared UI contracts.
2. Shared-secret and MCP resource management, persistence and service/API guards.
3. Workspace integration management with immutable authority and guarded copy,
   OAuth/callback, replacement, disable and delete paths.
4. UI capabilities and localized controls, docs and authoritative contract updates.
5. Integrated focused checks, independent correctness/evidence/simplicity review,
   repairs, then stable-input required checks and authorized ready-for-review PR publication.

## Verification

Proposed coverage (not executed at baseline): direct and inherited role maxima;
owner-only lifecycle denials through native API; migration/replay protection;
two maintainers creating/editing shared team resources; protected resource edits,
redirects, removal and replacement rejected before effects; omitted unavailable
references survive unrelated edits; stale revision writes fail atomically; all
profile bindings remain protected; owner-only runtime credentials stay denied;
revocation applies at next native admission; protected transcripts remain creator
restricted. Exercise saved authoring -> persisted bindings -> runtime credential
resolution with two attributable accounts and an adjacent denied account, using
existing backend integration fixtures and mocked external providers. E2E should
exercise actual authenticated settings/tasks, never live schedules or credentials.

Run focused Go tests with -trimpath -tags fts5, changed-file Go lint, affected web
Vitest/typecheck/lint/i18n, sqlguard and race store-conformance for persistence,
SQLite fresh/replay and env-gated PostgreSQL, public-doc validators. Record actual
commands/results and unavailable profiles here. Local checks do not establish
hosted checks, deployment or live multi-user behavior.

## Original combined implementation evidence (2026-12-11)

Implementation and all three independent review assignments are complete. Targeted
follow-ups closed the reported correctness, evidence, and simplicity findings.
The fixed management marker is retained; unused contributor-role helper code was
removed during integration. No custom role editor, mutable protection lifecycle,
new dependency, or configuration reconciler was introduced.

Passed checks:

- Full authz/orgunit/settingscatalog, automation, workflow packages, Shared secrets,
  MCP config/registry/store/handlers suites with `-trimpath -tags fts5`.
- Full five-provider final source suites plus final Jira full `-race` suite after
  its credential-mode repair. Focused provider race checks cover paired striped
  locks, effective ambient authentication, copy, and borrowed-token snapshots.
- `TestMaintainersAuthorAndDeliverProvisionedCredentials` now uses real manual
  `FireTrigger` dispatch through native task/session creation and a child-process
  credential receiver. Each maintainer fires the other's saved automation. Task,
  profile, creator, secret-use, run and session identities match; no personal
  credential rows exist. Demoting the saved creator to viewer produces a failed
  run before task/session/process allocation. No schedules are enabled.
- MCP read-only conversation regression preserves read while rejecting catalog
  create/update/delete under the native collaboration-control boundary.
- SQLite and real isolated PostgreSQL migration/replay cases; race store
  conformance including the tagged upgrade manifest passed (221.374s). PostgreSQL
  repository deletion overlap proves it waits for the binding writer, preserving
  committed bindings and allowing deletion after rollback.
- 175 frontend tests across 21 affected suites, including authenticated Jira
  protected/team opposite controls and existing phone confirmation controls.
  Web lint, typecheck, and all-locale i18n checks passed.
- SQL guard, specification/catalog validators, 59 public-page validation and
  63 public-doc validator tests passed. Source diff has no whitespace errors.

The initial broad core run exposed one introduced owner binding-echo regression;
it is repaired and the existing native HTTP rollback assertion passes. The same
optimization remains limited to non-owner retention. Other archive/path failures
reproduce on clean dcdb90ba and pass with canonical `TMPDIR`; a cursor reconnect
check failed under the broad run but passed focused on both baseline and this
change, with cause unproven. The initial 180-second package ceiling also expired
while unrelated endurance/attachment suites were still progressing. The final full core run with canonical `TMPDIR=/private/tmp` and the standard
Go timeout passed task/service (134.855s), task/handlers (109.282s), task repository
SQLite (432.941s), and backendapp (376.720s). Combined changed-package Go lint
reported zero issues. Subsequent secret-store changes received affected checks
as recorded below; those changes do not alter repository concurrency or schema.

Separate baseline discovery: completely removing an automation creator's workspace
membership blocks native allocation but can leave its admitted run `triggered`,
because destination hydration fails before terminalization. This change does not
modify that lifecycle path. Viewer demotion is covered by the passing native
failed-run test. Hosted checks, real-provider credentials, deployment, and live shared-dev behavior remain unverified.

Final encrypted-storage check found and repaired a cross-maintainer gap hidden by
provider mocks: the raw secret store scoped deterministic integration IDs to the
first saving user. The native store now treats exact backend-generated workspace
integration IDs as service-owned for CRUD and cloning, without identity
substitution or a migration/rekey. Existing personal and private provider keys
remain user-scoped. User-facing APIs and generic agent credential-reference APIs
reject these internal integration IDs. Connection services still own authorization.

A real encrypted SQLite regression failed before the repair and passes afterward.
Full secrets, integration secretadapter, and Linear suites pass with `-race`; real
PostgreSQL ownership, legacy-row, clone, and personal-scope controls also pass.
The real lifecycle regression proves another maintainer can use the native service
key, while selected-provider auth rejects it, legacy profile assembly omits it,
and strict profile assembly rejects it. A normal personal reference and validated
runtime-control secret reads still pass. These lifecycle checks pass with `-race`;
changed secret-package lint reports zero issues. Logs are under
`/tmp/workspace-maintainer-real-secret-*` and
`/tmp/workspace-maintainer-lifecycle-reference-final.log`.

The final affected backendapp race run, including native cross-maintainer manual
automation dispatch and credential delivery, passed after the storage repair
(4.020s). The specification and public-doc validators passed again. Targeted
correctness review of the final narrowed storage/reference boundary found no
actionable findings. The isolated PostgreSQL fixture was removed afterward.

Applicable implementation signals: [dev-02](https://service-signals.dev.int.stackoverflow.net/signals/dev-02.md)
guided repository-native code and verification patterns;
[doc-01](https://service-signals.dev.int.stackoverflow.net/signals/doc-01.md)
guided synchronized role/scope and consumer-facing API documentation.

Final affected Go lint (including the native lifecycle regression and encrypted
storage packages) passed with zero issues. Local implementation, review, and
verification are complete; publication preparation now includes the contribution-guideline corrections recorded below.

## Work orders

- [Task 01: backend/API authority](task-01-implementation.md) owns roles, native authority boundaries, persistence, integrations, and backend verification in PR #5829.
- [Task 02: maintainer settings UI](task-02-maintainer-settings.md) owns settings controls, types, localization, browser tests, and public guidance in a dependent PR.
- [Task 03: review repairs](task-03-review-feedback.md) owns the in-progress AI review fixes, affected verification, and refreshed external review evidence across both PRs.

## ASCII UI preview

UI-01: Workspace team access, member-role selector. Entry: workspace settings, owner viewing an existing member. Required: maintainer appears before collaborator and remains assignable through direct and unit role selectors. Existing dialog, scrolling, and navigation owners remain in place.

```text
Workspace team access
  Member                        Role
  Team member                   [Maintainer v]
                                  Maintainer
                                  Collaborator
                                  Viewer
```

UI-02: Workspace configuration, maintainer viewing saved resources. Entry: workspace secrets/MCP/provider settings. Required: management authority is visible; controls follow server `can_manage`; protected configuration has no edit/delete action. Labels and spacing below are illustrative; rendered copy uses locale catalogs.

```text
Team resource
  Team-managed configuration
  [Edit] [Delete]

Protected resource
  Managed by the workspace owner
```

Desktop and phone use the existing resource forms and rows with the same authority rule. Phone retains the existing action/confirmation presentation, including the delete confirmation; no additional navigation or scroll owner is introduced. UI-01 and UI-02 map to AC-AUTH-ROLES-AND-SCOPES-002.1 through .3. Component regressions cover capability controls; the contribution follow-up adds authenticated Playwright coverage and fresh desktop/phone captures.

## Contribution-guideline follow-up

The requested independent contribution review identified missing work-order metadata, authenticated browser coverage, and screenshot evidence. Metadata now links the plan, requirement, acceptance criteria, and design; Affected desktop and phone browser journeys now pass; final PR-body review and publication follow. The required template checklist remains unmodified and unchecked.

For [dev-04](https://service-signals.dev.int.stackoverflow.net/signals/dev-04.md), the expected Stack pattern uses Aspire to start the application graph. This upstream Go/Vite React repository already owns a native managed Playwright runner and has no Aspire application graph, so this change uses that runner rather than adding another application host. Verification exercises authenticated UI requests against the local native backend with isolated fixtures and mocked external providers; it does not claim the Stack edge/UI-composer graph exists here.

The complete repository-wide `make fmt` then `make typecheck test lint` sequence and the complete `make test-e2e` suite have not been run for this work package. Recorded backend, frontend, persistence, static, documentation, and browser results apply to the affected packages and selected journeys, rather than establishing a clean full-repository run. Harness validator tests initially hit the existing macOS temporary-path alias issue; all 23 pass with canonical `TMPDIR=/private/tmp`. All 207 harness files, the targeted integration-guidance hook, and 36 specification-validator tests also pass.

Authenticated contribution follow-up passed from `apps/web`:

```sh
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project auth tests/auth/workspace-maintainer.spec.ts
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/auth/mobile-workspace-maintainer.spec.ts
```

Desktop: 1 passed (11.5s). Pixel 5 phone: 1 passed (11.8s). The initial desktop run built native backend/helpers, web, and plugin fixtures; final runs reused those current artifacts without a freshness bypass. Direct maintainer creation, inherited maintainer editing over a lower direct viewer role, persisted authority, protected control/API denial and unchanged state, and phone delete-cancellation behavior pass. Temporarily assigning the direct account collaborator caused the expected missing Add secret control failure; the fixture was restored before both final passes. Scoped E2E Oxlint, Prettier, and full web typecheck pass.

Three fresh captures cover desktop team/protected resources, phone team/protected resources, and phone deletion confirmation. The combined ignored `.pr-assets/manifest.json` resolves all three files. Images were visually inspected for synthetic-only data and compressed with the prescribed PNG tool; screenshot binaries stay off the feature branch and publish on a dedicated public-fork media branch. The repository-native runner and actual authenticated UI/backend request path supply the verification for the dev-04 deviation above.

## Sequential PR plan and execution boundary

CodeRabbit declined the original 181-file diff because its current limit is 150 files. The user authorized splitting the work and requested both PRs ready for review. Native GitHub stacks do not support this cross-fork contribution, so the two PRs target upstream `main` independently and declare their merge order explicitly.

1. Backend/API first: retain `apps/backend/**` plus shared requirement, design, decision, and delivery records in #5829. Restore all UI/public-guide changes to the original base on this branch with an additive commit; retain the original full implementation in Git history. Existing clients remain compatible with additive authority metadata. Backend native authorization, persistence, and delivery regressions remain the acceptance evidence for this layer.
2. UI second: create a separate branch from upstream `main`, carrying only `apps/web/**`, `docs/public/team-access.md`, and the shared contracts/delivery records its deterministic documentation check requires. This keeps its review diff under 150 files without including backend code. Its role selectors and resource controls depend on the backend/API PR and must merge after it.
3. Publish both as ready for review, remove issue-closing text from the backend PR, and close #5807 only through the final UI PR. Review the backend API fields and frontend consumers against the same contract. Request CodeRabbit on both smaller diffs and wait for every available AI reviewer before consolidating feedback and planning repairs.
4. Validate frontend component/static behavior on its branch and backend behavior on its branch. Browser authorization journeys require the combined pair: the UI-only branch still has the old backend until the first PR lands, so its standalone maintainer E2E cannot pass before that dependency is integrated. Preserve this limitation in the UI PR; do not skip assertions or introduce a custom CI runner to hide it. Reconcile the UI branch onto fresh upstream `main` and rerun affected browser checks after the backend lands.
5. Retain previous passing evidence only for unchanged source. Re-run affected checks after review repairs and use an integration tree containing both branches for browser/API consumer evidence. No merging or deployment is part of this authorization.

This split adds no product behavior, new runtime, dependency, or test framework. A native upstream stack would require repository branch-write access that the current contributor does not have; two explicit dependent PRs preserve reviewability and the accepted permission boundary. Shared contracts appear in both branch diffs so the standalone documentation validators can resolve their references; keep their contents identical while both are open. The UI-independent API layer can land and be validated first; existing UI controls remain unchanged until its follow-up lands.

The backend split leaves all `apps/backend/**` source byte-for-byte equal to the original tested combined commit. Shared contract and delivery metadata validate after the split. Source-only partitioning retains that backend test evidence; later review repairs invalidate only their affected checks.

Partition verification: backend/API diff is 127 files and UI diff is 66 files including shared contract/delivery documents. Backend Go source equals the original tested combined source; UI source equals that same original source. The unchanged old UI on the backend branch passes native `pnpm run typecheck`. The UI-only branch also passes native `pnpm run typecheck` and 53 tests across eight directly changed Vitest suites (`pnpm exec vitest run --maxWorkers 2` with the GitLab/Jira/Linear/Sentry/settings/role/resource-authority test paths). Both branches' deterministic delivery coverage, catalog/specification validation, and the UI public-page validation pass. The separately documented combined browser evidence remains valid for unchanged inputs; standalone UI maintainer E2E still requires backend integration.

## AI review repair plan

[Task 03: Review repairs](task-03-review-feedback.md) owns the following repair batch.

Both CodeRabbit and Greptile completed on the split heads before repair work. CodeRabbit supplied eight inline findings across the pair; Greptile supplied one overlapping-order finding. Aggregate/outside-diff comments are included below rather than treating an empty thread list as complete feedback. Cubic could not review because its organization monthly quota was exhausted; Claude/OpenCode review workflows were skipped. Required-check policy lookup remains unknown, so visible terminal checks do not establish merge readiness.

### Required invariants and reachable failures

- A maintainer must not add or retarget an MCP binding to an owner-only Shared secret: visible metadata is not use eligibility. The reachable failure is team definition creation/URL change → owner launch → central token delivered to an attacker-chosen endpoint. The native binding validator must apply existing Shared use policy before create/update persistence, with allowed collaborator-policy and owner controls, while unchanged references survive unrelated edits.
- GitHub task Git credential mode changes use the persisted connection's authority, not only workspace access. A maintainer changing executor→managed on an owner-managed connection must be denied under the existing connection gate before settings writes; allowed team connections and unchanged mode echoes remain supported.
- Public GitHub installation completion uses its stored initiating account. Resolve current native identity/authority before provider exchange and again at the locked commit boundary, including role/account revocation; keep the callback public and retain ordinary authorized/auth-disabled completion. Reuse native account lookup and existing connection gates, not an owner identity or a new ACL system.
- Connection authority must never commit ahead of successful fresh credential replacement. After legacy migration/cleanup failure and owner deletion, Jira/Linear recreation without a supplied credential must inspect the same workspace/legacy sources as runtime resolution. A failed replacement must leave no new team-authorized row that can borrow a retained protected token. Use native secret resolution and current mutation gates; do not add a cross-service transaction layer. Verify migration/delete/recreate histories and failed writes, plus successful replacement controls.
- GitLab network probes must not hold the process-wide configuration gate. Snapshot request/config/token under the gate, probe outside it, reacquire and reauthorize, and reject a stale native connection revision before persistence. Exercise an unrelated workspace operation while the first probe is blocked, and a same-workspace concurrent credential change.
- Repository assignment retention compares unique key/secret pairs without array order and rejects duplicates/changed references. Native HTTP rename with reversed bindings must pass without rewriting bindings; owner rollback semantics remain intact.
- Frontend authority remains current across mounted drafts and portaled confirmations. Initial GitLab setup uses create authority, existing connections use row authority, and revoked authority prevents shared Save dispatch while preserving drafts/discard. Jira/Linear confirmations close and refuse dispatch after denial; mounted Sentry forms become disabled/non-savable while Cancel remains available. Verify authorized and revoked states through component tests and fresh affected desktop/phone renders.

### Repair groups and evidence

| Owner | Findings | Smallest implementation and verification |
| --- | --- | --- |
| Backend MCP | 4886064199; aggregate late CAS response | Apply native SharedSecretUsable at changed-binding validation; project late update/delete revision conflicts. Test create, recipient change, retained binding, owner/allowed policy, and repository-originated conflicts. |
| Backend GitHub | 4886064210, 4886064218 | Protect task credential mode under the connection gate; restore stored initiator authority for the public install callback at both stages. Test protected/team mode changes and identity-free HTTP completion after demotion plus normal completion. |
| Backend Jira/Linear | 4886064225, 4886064240, 4886064253, 4886064263 | Reuse secretExists legacy fallback checks and write a fresh replacement before granting new-row team authority. Regress failed replacement, migration-cleanup/delete/recreate, subsequent probe/copy denial, and successful creation. Use Jira's existing detached persistence context for post-exchange authorization/projection. |
| Backend retained assignments | 4885678128; duplicate aggregate | Compare keyed unique pairs, retain non-owner echo omission and full owner rollback. Add a two-binding reversed-array HTTP regression and changed/duplicate opposite controls. |
| Backend errors/concurrency | aggregate Sentry copy/Jira refresh/GitLab gate | Map denied/missing/unexpected failures to403/404/500 respectively. Release the GitLab gate for network I/O and revalidate native revision/authority. Test native handler denials/read failures and synchronized concurrent histories. |
| Frontend | 4886053760; aggregate GitLab/Jira/Linear/Sentry draft/confirmation state | Gate creation separately, guard contributor callbacks and mounted forms, preserve Cancel/discard, and cover revocation while open. Native typecheck, affected Vitest, lint/locales, and fresh desktop/phone browser evidence against the integrated pair. |
| Contracts and generated copy | aggregate role order, inherited owner authority, Shared rules, exact commands, pseudo output | Correct competing statements in place, distinguish one recorded owner_id from multiple possible inherited owner authorities, list exact runnable check commands/workdirs, and regenerate pseudo copy through its existing generator. Keep shared contract contents synchronized. |

The unverified suggestion to add an owner-only creation checkbox is optional: creation-time `team_managed` is already supported and tested by the API; this work's UI defaults owner-created configuration to protected and maintainer-created configuration to team-managed. Do not expand the fixed-role UI into another configuration editor merely to expose every API field; explicitly describe the current API opt-in where needed.

The personal Workspace secret criterion predates a backend restriction requiring secret.manage even for personal Workspace writes. Preserve existing collaborator behavior and its documented intent; clarify this preexisting implementation gap rather than silently changing permissions or absorbing the separate permission-fix work.

### Execution and verification sequence

1. Add focused failing regressions at the actual service/HTTP boundary for confirmed security and retention failures; retain positive adjacent controls. Make backend repairs in #5829, frontend repairs in #5830, and shared contract updates in both.
2. Run focused regressions and affected static checks first. Use native authorization/identity/storage owners and the existing revision, locking, OAuth persistence, and error-mapping mechanisms. No custom permission registry, generalized transaction manager, dependency, or test runner is needed.
3. On stable repaired inputs, run affected backend packages/race cases and frontend unit/type/lint/locale checks. Build an integration tree from both PRs for authenticated browser checks and affected-viewport screenshots; do not hide the UI-only branch's backend dependency.
4. Apply Ship's correctness/evidence/simplicity assignments in the primary fixup conversation because the repository fixup workflow disallows remediation subagents; external CodeRabbit/Greptile supply independent review coverage. Reuse existing reviews for untouched inputs and seek targeted external follow-up on the patched heads.
5. Update work-order results and live PR descriptions while preserving bot sections, commit additively through normal hooks, push, disposition every unresolved thread with fresh state, and refresh matching-head reviews/checks. Keep the backend-first merge order and both PRs ready for review. No merge or deployment is authorized.


### First review repair results (historical)

The planned security, persistence, callback, conflict/error, GitLab concurrency, and mounted UI repairs are implemented. All affected provider/MCP suites and targeted native callback/bootstrap/retention regressions pass. Focused race checks pass for GitHub, GitLab, Jira, Linear, repository retention, and MCP bootstrap; 67 component tests across 13 suites, native web typecheck, scoped lint/formatting, pseudo generation, all-locale validation, SQL guard, and deterministic delivery coverage pass. Fresh combined desktop and phone browser journeys each pass, producing five screenshots including initial GitLab setup. A stale-artifact rejection was corrected by rebuilding before the passing browser runs. Final hosted checks/reviews and thread disposition are externally pending; this record does not claim merge readiness or deployment.

Primary-conversation correctness, conformance/evidence, and simplicity checks traced each finding through its native owner and adjacent positive case. Existing mutation gates, native account lookup, resource projections, and revision checks provide the repair; no new ACL, lock registry, schema, or provider abstraction was added. Repository fixup guidance prohibits remediation review subagents, so this local check is not independent. CodeRabbit/Greptile follow-up at the pushed heads remains the independent review step.

### Full-review follow-up results

The second batch repairs credential-origin/execution changes, method-switch/legacy fallback authority, native status contracts, and queued/draft authority handling. Its plan and exact local results are in [Task 03](task-03-review-feedback.md#full-review-follow-up-plan). Both branches incorporate upstream `4f2e0673` through ordinary merge commits. Updated-base focused native checks, SQLite race conformance, and 78 UI tests pass; the earlier full changed-package run retains one verified upstream macOS failure. Fresh browser publication and new-head configured reviews remain pending.

### Third review repair results

The next full review found eight backend and two UI findings, including aggregates. [Task 03](task-03-review-feedback.md#third-review-repair-plan) records their fixes and results: five complete native packages, seven focused race scopes, SQLite/PostgreSQL conformance/replay, and 82 UI tests pass. Jira replacement and client assembly share the existing gate; retained binding responses use the existing transaction; MCP drafts use the existing deferred-save contract. Final-commit browser/media and external exact-head evidence live in the PR descriptions. No source integration or deployment is claimed.
