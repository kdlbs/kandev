---
created: 2026-12-11
status: complete
requirements:
  - REQ-AUTH-ROLES-AND-SCOPES-002
system_design:
  - ../../specs/auth/system-design/workspace-maintainer.md
legacy_specs: []
---

# Workspace maintainer implementation

Source: https://github.com/kdlbs/kandev/issues/5807
Baseline: upstream dcdb90ba. Execution authorized by the user on 2026-12-11 after planning; subsequent user authorization includes commit, push, and draft PR publication. Deployment is outside this work package.

## Outcome and invariants

Multiple direct or unit-inherited maintainers can author workflows, automations,
repositories and ordinary workspace defaults, manage team-owned credentials,
integrations and MCP definitions, and run provided profiles without personal
provider keys. One owner retains membership, transfer, deletion and relocation.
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
   repairs, then stable-input required checks and authorized draft PR publication.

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

## Execution evidence (2026-12-11)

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

- [Task 01: implement and verify workspace maintainer](task-01-implementation.md) owns the role, native authority boundaries, UI, persistence, and verification for this vertical slice.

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
