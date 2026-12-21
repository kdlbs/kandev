---
id: "04-settings-ui-git-source"
specification_version: 1
title: "Settings UI for the git source"
status: done
wave: 3
depends_on: ["02-workflow-sync-git", "03-prompt-sync-git"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-001
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-002
  - REQ-INTEGRATIONS-GIT-SYNC-SOURCE-003
acceptance_criteria:
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3
  - AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1
system_design:
  - ../../specs/integrations/system-design/generic-git-sync-source.md
---

# Task 04: Settings UI for the git source

## Summary

Add the `git` provider to the shared sync settings UI used by Workflow Sync
and Prompt Sync: a third provider tab, a clone URL field, optional write-only
credential fields, saved-config redaction, and i18n across every shipped
locale. Desktop and phone share the same components; no phone-only
composition is introduced.

## In scope

- `lib/types/workflow-sync.ts`: `WorkflowSyncProvider` gains `"git"`;
  config/payload types gain `repo_url`, `git_username`, `git_token`,
  `git_credential_configured`.
- `lib/settings/repo-sync-form.ts`: form state/payloads carry `repo_url`;
  git validation accepts credential-free HTTPS and SSH forms (`ssh://`,
  scp-style) and rejects plain HTTP, `git://`, and password-bearing URLs (no
  owner/repo or project-path parsing); `displayUrl` returns `repo_url` for
  git.
- `components/settings/repo-sync-fields.tsx`: `SYNC_PROVIDERS` gains `"git"`;
  `RepoUrlField` renders a clone-URL input for git (placeholder
  `https://dev.azure.com/{organization}/{project}/_git/{repository}`, helper
  copy noting SSH clone links are also accepted); new
  `GitCredentialFields` (username + password-type token, optional hint
  "for private HTTPS repositories", hidden-value semantics) rendered only
  for git.
- `workflow-sync-dialog.tsx` and `prompt-sync-dialog.tsx` /
  `prompt-sync-section.tsx`: compose `GitCredentialFields`; saved config
  shows "credential configured" and never round-trips a token into the form.
- Hooks/API clients: `use-workflow-sync`, `use-prompt-sync`,
  `lib/api/domains/prompt-sync-api.ts` carry the new fields.
- i18n: new keys in `workflows.json` and `settings.json` for en, fr, ja, ko,
  pt-pt, zh-cn, zh-hk, zh-tw (pseudo is generated; no `t()` at module
  scope; no Unicode em dashes in copy).
- Component/unit tests: `workflow-sync-dialog.test.tsx`,
  `prompt-sync-section.test.tsx`, `repo-sync-form` unit tests, API client
  tests for the new payload fields.
- UI review pass (qa ui-review) on desktop and phone viewports of both
  dialogs.

## Out of scope

- Backend config/validation/wiring (tasks 02/03). E2E journeys (task 05).
- Any change to github/gitlab tabs' fields or behavior.

## Acceptance

- Both dialogs show GitHub / GitLab / Git tabs; selecting Git replaces the
  owner/repo (or project path) field with the clone URL field and shows the
  optional credential fields; switching back restores the previous
  provider's fields and keeps the replacement warning.
- Saving a git config sends `provider: "git"` + `repo_url` (+ credentials
  when typed); a saved config with a credential shows "credential
  configured" and never displays the token; editing a saved git config does
  not pre-fill any token.
- Valid HTTPS and SSH URLs (`https://...`, `ssh://...`, `git@host:path`) are
  accepted; invalid URLs (plain `http://`, `git://`, password-bearing, empty)
  are rejected inline before the save request, mirroring the existing
  provider validation.
- All new copy exists in all eight shipped locales; locale lint passes.
- Desktop and phone render the same controls with touch-sized inputs and no
  horizontal overflow (same components; existing control conventions).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/settings/repo-sync-fields.tsx","apps/web/components/settings/workflow-sync-dialog.tsx","apps/web/components/settings/prompt-sync-dialog.tsx","apps/web/components/settings/prompt-sync-section.tsx","apps/web/lib/settings/repo-sync-form.ts","apps/web/lib/types/workflow-sync.ts","apps/web/lib/api/domains/prompt-sync-api.ts","apps/web/src/locales/en/workflows.json","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/workflows.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/workflows.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/workflows.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pt-pt/workflows.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/workflows.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/workflows.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/workflows.json","apps/web/src/locales/zh-tw/settings.json"],"scenarios":[{"id":"ui-git-tab-save-payload","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5","AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3"],"owner":"04-settings-ui-git-source","setup":"component test harness for both dialogs","action":"select Git tab, enter a valid HTTPS URL and optional credentials, save; enter a valid ssh:// and a scp-style URL and save; enter http://, git://, and password-bearing URLs; then switch provider tabs","expected":"HTTPS and SSH forms save with provider=git + repo_url (+ git_username/git_token when typed); invalid forms rejected inline without a save request; tab switch restores the other provider's fields and keeps the replacement warning","check":"pnpm --dir apps/web vitest run components/settings/workflow-sync-dialog.test.tsx components/settings/prompt-sync-section.test.tsx lib/settings","surfaces":["desktop","mobile"]},{"id":"ui-git-credential-redaction","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1"],"owner":"04-settings-ui-git-source","setup":"component test with a saved git config reporting git_credential_configured=true","action":"open the dialog for the saved config; edit and save without touching credentials","expected":"credential fields show the configured note, never a token value; saving without re-entering credentials sends no token fields; the token is never pre-filled","check":"pnpm --dir apps/web vitest run components/settings","surfaces":["desktop","mobile"]},{"id":"ui-git-i18n-completeness","ac":["AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.5","AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3"],"owner":"04-settings-ui-git-source","setup":"all shipped locale files present","action":"run the localization lint/parity check and inspect the new keys","expected":"every new key exists in en, fr, ja, ko, pt-pt, zh-cn, zh-hk, zh-tw; no module-scope t(); no Unicode em dashes in copy","check":"pnpm --dir apps/web run lint","surfaces":["desktop"]}]}
```

## Lifecycle evidence

- Not applicable: this order changes presentation of already-durable
  config; no scheduling, persistence, delivery, or ownership behavior is
  introduced here. Persistence/resume invariants are owned by tasks 02/03;
  the integrated journeys are owned by task 05.

## Verification

```bash
pnpm --dir apps/web vitest run components/settings lib/settings lib/api/domains/prompt-sync-api.test.ts
pnpm --dir apps/web run lint
bash scripts/check-i18n 2>/dev/null || true
```

Run the repository's i18n completeness check if `scripts/check-i18n` does
not exist; the localization lint above gates missing keys.

## Files likely touched

- `apps/web/lib/types/workflow-sync.ts`
- `apps/web/lib/settings/repo-sync-form.ts` (+ tests)
- `apps/web/components/settings/repo-sync-fields.tsx` (+ tests)
- `apps/web/components/settings/workflow-sync-dialog.tsx` (+ test)
- `apps/web/components/settings/prompt-sync-dialog.tsx`,
  `prompt-sync-section.tsx` (+ tests)
- `apps/web/hooks/domains/settings/use-workflow-sync*.ts`,
  `use-prompt-sync*.ts` (payload fields)
- `apps/web/lib/api/domains/prompt-sync-api.ts` (+ test)
- `apps/web/src/locales/{en,fr,ja,ko,pt-pt,zh-cn,zh-hk,zh-tw}/*.json`

## Dependencies

- `02-workflow-sync-git` and `03-prompt-sync-git` (API fields must exist
  before the UI wires them; the UI can be built against the payloads in the
  design and finalized once 02/03 land).

## Risks

- 8-locale translation completeness is the most common CI failure; add keys
  to every locale in the same commit.
- The shared `repo-sync-fields.tsx` is used by both dialogs; a regression
  here breaks github/gitlab flows — existing component tests must stay
  green untouched in behavior.

## Parallelism

sequential (single shared component surface)

## Inputs

- Tasks 02/03 API contracts; `docs/specs/integrations/system-design/generic-git-sync-source.md`
  (Frontend section); `apps/web/LOCALIZATION.md`; mobile-parity control
  conventions.

## Results

- Implemented the `git` provider across the shared sync settings UI used by
  Workflow Sync and Prompt Sync: `SYNC_PROVIDERS` gains `"git"` (three
  compact icon tabs with tooltips); `RepoUrlField` renders a clone-URL input
  for git (placeholder, helper copy, inline validation via the new
  `lib/utils/git-clone-url.ts`); new `GitCredentialFields` (write-only
  username + password-type token, "credential configured" note,
  both-or-neither validation) rendered only for git.
- Types: `WorkflowSyncProvider` gains `"git"`; config and payload types gain
  `repo_url` (required, consistent with the other required string fields),
  `git_credential_configured`, and write-only `git_username`/`git_token`;
  six pre-existing fixtures gained `repo_url: ""`.
- Both dialogs and hooks wire the git form: defaults, provider switching,
  save payload (credential fields sent only when typed), resolved-target
  confirmation line, and the git branch of the status banner.
- i18n: nine `workflows.json` keys in en/fr/pt-pt/zh-cn/ja/ko plus zh-hk and
  zh-tw via `i18n:zh-hant`; pt-pt keeps "Token" registered in
  `_verbatim.json`; pseudo locales regenerated. CJK values are assembled
  from verified repo fragments and are flagged for native-speaker review.
- UI review pass (desktop 1280x800, phone 390x844, landscape 568x320): no
  horizontal overflow; save disabled with incomplete credentials and enabled
  when complete; a saved config shows the configured note and never
  round-trips the token; a live Workflow Sync save shows the git status
  banner. Prompt Sync save fails fast (422) when the source is unreachable,
  matching the existing check-before-save behavior.
- Defect found and fixed during the review pass: the Prompt Sync
  "Credential workspace" hint asserted a GitHub/GitLab connection read that
  git sources never perform (design: provider connections are not consulted
  for git). The hint now renders only for provider-backed sources; the
  workspace select itself stays required for git (authorization role).
- Verification: TDD red phase preserved before implementation (component
  tests plus the workspace-hint red case); 475 files / 3590 tests green;
  `oxlint --deny-warnings` clean; official typecheck clean; i18n checks and
  the hook guards (em-dash, new-code i18n, allowlist) pass.
