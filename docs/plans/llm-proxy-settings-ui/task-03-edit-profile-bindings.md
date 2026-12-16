---
id: "03-edit-profile-bindings"
title: "Edit and clear saved executor bindings"
status: completed
wave: 3
depends_on:
  - "01-proxy-discovery"
  - "02-workspace-handles"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 03. Edit and clear saved executor bindings

## Summary

Build the shared per-agent editor in Remote Credentials and connect it to
saved built-in remote profiles. Reconcile auth mode, legacy methods and
proxy draft changes in the same profile PATCH.

## In scope

- Add a typed binding draft owned by the profile form. Keep initial raw config
  available for an unchanged save. Parse defensively, resolve omitted mode
  or kind with the existing defaults for display, and distinguish absent,
  empty, valid, and unparseable stored documents. Give saved unavailable
  bindings a Remove or Clear action even if discovery fails.
- Update `RemoteCredentialsCard`, `AuthSection` and the edit form bridge
  in `SpritesSections` to show status by concrete agent ID. Under explicit
  managed auth, qualify new selections using the live catalog and its route
  groups and limits. Render unqualified choices with an explanation.
  Separate desktop Dialog and phone Drawer presentation while sharing draft
  and validation. Respect the existing profile edit permission and busy
  state in portal controls as well as in the fieldset.
- Use the scoped handle metadata from Task 02 and ordinary personal secret
  metadata from `listSecrets` and the existing secret state. Refresh on
  editor open. Offer Global and same-workspace
  personal Workspace secrets. Validate route, auth kind, reference identity,
  source exclusivity, and the task workspace for scoped choices. An all-handle
  binding forces A2. Filter the choice list against live data and surface
  revoked or inaccessible references in saved rows. Localize errors and
  recovery, including a rejected profile save with stale handle metadata.
- Route mode updates and legacy file/env toggles and selections through one
  conflict decision. Confirm replacement before applying the candidate draft.
  Preserve unrelated methods and agent bindings. Explicitly write the string
  `"{}"` when the last saved binding is cleared. Block known-invalid retained
  documents until the user repairs or clears them.
- Extend `buildSaveConfig` and existing save coordination. Include explicit
  managed auth whenever the incoming nonempty binding requires it. Preserve
  the sparse mode behavior and absence of the proxy key on legacy saves.
  Use the effective draft and last acknowledged mode in
  `useAuthModeSaveContribution`. An explicit managed value required on the
  wire for a retained binding creates no separate mode change.
  Acknowledge the saved revision from the successful request, handle a late
  profile refresh, and retain later edits or a failed draft. Apply Reset to
  both credential mechanisms and the mode. Keep Kubernetes workload and
  connection handling intact, including a same-save partial failure.
- Localize new profile copy in `executors.json` and shared labels in
  `common.json` as applicable. Regenerate Traditional Chinese and pseudo.

## Out of scope

- Create-page save wiring, profile API changes, adapter qualification and
  rewriting other agent-profile or executor environment credentials.

## Acceptance

1. A qualified adapter can save a valid live-catalog binding with stored
   secrets or authorized handles. Auth-disabled, unqualified, contradictory
   or stale choices never produce a new invalid saved binding. Saved
   unavailable bindings have an actionable recovery path.
2. Cancel keeps the current selections. Confirmed mode and legacy transitions
   save compatible fields together. Removing the last saved entry writes
   `"{}"`. A no-binding profile with omitted auth mode sends neither key
   on unrelated Save, and a retained binding sends its required managed mode.
3. Desktop and phone operators can apply, clear and save. Their drafts
   survive recoverable failure and responsive changes, and the accepted
   configuration is visible after reload. Saving an unrelated field with a
   retained binding clears the dirty indicator after one write.

## ASCII UI preview

### UI-02. Remote Credentials, configure a binding

[Full UI-02 preview and states](plan.md#ui-02-remote-credentials-configure-a-binding).
AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2, .002.5, .003.3 and .003.4.

```text
Desktop, edit remote profile
Remote Credentials > Kandev managed > Agent > [Configure LLM proxy]
  Dialog > Source > Workspace > Delivery > Route > Credential > [Apply]
  Saved row: Through Kandev | named handle                 [Remove]

Phone, 375px
+-------------------------------+
| Remote Credentials            |
| [x] Kandev managed            |
| Agent                      v  |
| [ Configure LLM proxy       ] |
+-------------------------------+
  Drawer: Source, workspace
  Through Kandev (required)
  Stacked route and handle rows
  [Cancel] [Apply] in footer
```

### UI-03. Remote Credentials, clear conflicting bindings

[Full UI-03 preview and states](plan.md#ui-03-remote-credentials-clear-conflicting-bindings).
AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3 and .002.5.

```text
Desktop dialog                      Phone, 375px drawer
Switch to remote host credentials?  Switch credentials?
Clear proxy bindings on Save.       Clear proxy bindings on Save.
[Cancel] [Switch and clear]         [Cancel] [Switch and clear]
```

## Verification

Extend serializer and contributor cases for exact payloads, stable dirty
revisions, Reset, a failed PATCH after a Kubernetes connection save, and
an edit made before the previous save completes. In
`use-executor-profile-save-contributor.test.tsx`, use the real
`useAuthModeSaveContribution` with a saved nonempty binding and a draft and
baseline auth mode of `managed`. Assert the contributor starts clean and a
rename makes it dirty. Assert the one successful request carries the
original binding string and explicit managed mode. Verify the contributor
is clean immediately after acknowledgment and again after rerender with
the refreshed profile.

At the draft layer, cover the route slot guard, handle/source constraints,
and both directions of the legacy conflict. Extend the existing Playwright
profile specs for an ordinary save, the unqualified state, Cancel and exact
clear persistence, and legacy omission on both request and reload.
Intercept `GET /api/v1/llm-proxy/catalog` and override only a target declared
adapter's `qualified` field. Set it to false in the unqualified regression
and true in selection cases. Add a member handle-selection scenario to
Task 02's authenticated desktop and phone specs, including revoke then clear.
Use real backend writes. Reuse the mock Codex alias setup if the fixture
needs an enabled concrete adapter.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/remoteauth ./internal/task/service -run 'Test(ProxyBindingsFromConfig|ValidateProxyBindingsConfig|ExecutorProfileProxyHandleValidation|ExecutorProfileRejectsUnsupportedProxyAdapterRoute|ExecutorProfileOrdinarySecretDoesNotRequireHandleValidator)')
pnpm --dir apps/web exec vitest run components/settings/profile-edit/llm-proxy-binding-draft.test.ts components/settings/profile-edit/serialize-executor-config.test.ts components/settings/profile-edit/use-executor-profile-save-contributor.test.tsx components/settings/profile-edit/use-kubernetes-profile-page-save-contributor.test.tsx
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/executor-agent-config.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-executor-agent-config.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project auth tests/auth/llm-proxy-secret-handles.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/auth/mobile-llm-proxy-secret-handles.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/app/settings/executors/[profileId]/page.tsx`.
- `apps/web/components/settings/profile-edit/` including
  `remote-credentials-card.tsx`, `remote-auth-section.tsx`,
  `profile-runtime-sections.tsx`, `profile-edit-form-helpers.ts`,
  `executor-profile-baselines.ts`, `serialize-executor-config.ts`,
  the save contributors and `use-auth-mode-save-contribution.ts` as needed,
  and focused new binding editor and draft files.
- The corresponding Vitest files and desktop/mobile specs named above.
- `apps/web/src/locales/*/{executors,common}.json` as applicable.

## Dependencies

[Task 01](task-01-proxy-discovery.md) and
[Task 02](task-02-workspace-handles.md).

## Risks

The backend validates the request config before merging omitted auth mode
at the repository boundary. A dirty tracker keyed on key presence can
reopen an already saved clear, so verify the stable serialized revision.
Kubernetes can finish connection save before profile validation changes.
Check the latest profile draft before that dispatch and record connection
success independently, as the existing contributor does.

## Parallelism

`sequential`

## Inputs

- [Profile save and recovery matrix](plan.md#save-clear-and-recover).
- `remoteauth/proxy_bindings.go`, `executor_profile_proxy_bindings.go`,
  `service_resources.go`, `executor_profile_script_update.go`,
  `use-auth-mode-save-contribution.ts` and the existing serializer and
  Settings save tests.

## Results

Implemented the shared per-agent binding draft, desktop Dialog and phone
Drawer editor, saved-binding recovery, handle/ordinary source constraints, route
slot validation, legacy/mode/source/workspace conflict confirmations, sparse serializer rules,
explicit managed mode for retained bindings, and `"{}"` clearing. Extended
serializer, create-config, binding-draft, and save-contributor tests. The
desktop Playwright scenario and unqualified regression were added to
`executor-agent-config.spec.ts`; all 10 Chromium cases in that spec pass, including retained-binding
acknowledgment, exact `"{}"` clearing, and the discovery-failure retry.

Follow-up UI polish fixes (`remote-auth-section.tsx`, `llm-proxy-agent-row.tsx`,
`llm-proxy-binding-editor-fields.tsx`, `llm-proxy-binding-editor-choices.tsx`):
show the header `Configured` badge for proxy-configured agents, omit the proxy
card on unbound non-proxy tools once catalog discovery is ready while keeping
stale-binding recovery rows visible, widen dialog/drawer selects to `w-full`,
and hide the permanently disabled `+ Add route` button on single-slot adapters.
Verified with `llm-proxy-ui.test.tsx`, `remote-credentials-card.test.tsx`,
`typecheck`, `oxlint`, `i18n:check`, and desktop/mobile Playwright profile specs.
