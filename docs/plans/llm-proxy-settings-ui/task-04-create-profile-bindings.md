---
id: "04-create-profile-bindings"
title: "Configure bindings during profile creation"
status: completed
wave: 4
depends_on:
  - "03-edit-profile-bindings"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 04. Configure bindings during profile creation

## Summary

Connect the shared binding editor to the five built-in remote create paths.
Send selected bindings in the first profile write and retain the existing
per-type auth defaults, connection checks and retry behavior.

## In scope

- Extend `useCreateRemoteCredentials`, `remoteCredentialsCardProps`,
  and `buildRemoteProfileConfig` with the shared binding draft and
  validation. Clear unsaved bindings when the user confirms a conflicting
  mode or legacy change. Omit the proxy key when there is no applied binding.
  Preserve the displayed explicit create default, including SSH's
  `executor` default. Reset clears the unsaved draft and restores that default.
- For Local Docker and Sprites, use the normal create payload and Save
  contributor in `new/[type]/page.tsx`. Keep Docker network configuration and
  the Sprites API token requirement. For Kubernetes, use the workload
  `profileConfig` in the pair create. Keep cluster auth and profile auth in
  their own config maps and exclude bindings from connection diagnostics.
- For SSH and Remote Docker, use the existing managed binding and
  fingerprint trust flows. Surface the localized validation result through
  their Save controls and check it before any parent write. Keep the existing
  rollback, retained-parent retry and catalogue publication behavior. Save a
  single settled draft snapshot after Git identity is ready. Ensure an edited
  or invalid draft cannot slip through a deferred create callback.
- Reuse Task 03's desktop and phone editor, conflict dialog, labels and
  availability states. Translate any create-specific validation or feedback.

## Out of scope

- Changing connection setup, Kubernetes diagnostics, Sprites token
  custody, or rollback policy for an existing executor.

## Acceptance

1. Each create path writes a nonempty binding only in the profile request
   with explicit managed auth. Empty and reset drafts preserve the current
   payload shape and per-type defaults.
2. An invalid proxy draft does not trigger a parent create. A rejected
   profile request preserves the choices for retry and uses existing
   rollback or retained-parent handling.
3. A desktop and phone operator can apply a binding, create a profile, and
   see the same saved metadata after reload.

## ASCII UI preview

### UI-02. Remote Credentials, configure a binding

[Full UI-02 preview and states](plan.md#ui-02-remote-credentials-configure-a-binding).
AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2, .002.3 and .002.5.

```text
Desktop, new remote profile
Name [...]   Remote Credentials > Kandev managed > Agent
[Configure LLM proxy] > Dialog > Source, delivery, routes > [Apply]
Existing profile create action

Phone, 375px
+-------------------------------+
| New remote profile            |
| Remote Credentials            |
| [x] Kandev managed            |
| Agent                      v  |
| [ Configure LLM proxy       ] |
+-------------------------------+
  Drawer > stacked route form
  [Cancel] [Apply]
  Return to profile > Create
```

### UI-03. Remote Credentials, clear conflicting bindings

[Full UI-03 preview and states](plan.md#ui-03-remote-credentials-clear-conflicting-bindings).
For a new unsaved selection, the confirmation explains the loss of the draft.
AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3 and .002.5.

```text
Desktop dialog and phone drawer
Switch credentials?
This clears your draft proxy bindings.
[Cancel] [Switch and clear]
```

## Verification

Extend the serializer tests for both generic remote types, and extend
`create-profile-catalogue-publication.test.tsx`, `ssh-create-page.test.tsx`,
and `remote-docker-create-page.test.tsx` at the wire boundary. Check the
existing Kubernetes create scenario's parent and profile POSTs. Cover
default/unselected payloads and a rejected profile's retry. Reuse the
profile-settings Playwright specs in desktop and phone projects for user
creation using a real profile API. Use the Task 03 interception of
`GET /api/v1/llm-proxy/catalog`. Set the target declared adapter's
`qualified` to true for the create-and-reload path and false for the
unqualified create regression. Assert the false case shows the explanation
and leaves Create usable without writing a binding. These Settings checks
use a disposable backend and exercise profile creation without launching
an external workload.

```bash
pnpm --dir apps/web exec vitest run components/settings/profile-edit/build-create-profile-config.test.ts components/settings/profile-edit/use-create-remote-credentials.test.tsx 'app/settings/executors/new/[type]/create-profile-catalogue-publication.test.tsx' 'app/settings/executors/new/[type]/remote-docker-create-page.test.tsx' 'app/settings/executors/new/[type]/ssh-create-page.test.tsx'
pnpm --dir apps/web run typecheck
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/executor-agent-config.spec.ts tests/settings/kubernetes-executor.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-executor-agent-config.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/components/settings/profile-edit/{use-create-remote-credentials,build-create-profile-config}.ts`
  and their tests.
- `apps/web/app/settings/executors/new/[type]/{page,kubernetes-create-page,ssh-create-page,remote-docker-create-page}.tsx`
  and the create wiring tests.
- `apps/web/components/settings/ssh-connection-card.tsx` and
  `apps/web/components/settings/ssh-connections/managed-binding.tsx`
  for propagating the create validation reason.
- The targeted Playwright specs and any needed create-copy changes in
  `apps/web/src/locales/*/executors.json`.

## Dependencies

[Task 03](task-03-edit-profile-bindings.md).

## Risks

Three create routes write a parent before its profile. Validate before
creating the parent and keep the existing response and retry code in
charge of partial failure. Kubernetes uses `auth_mode` at both levels, so
assert the parent retains its connection-auth token.

## Parallelism

`sequential`

## Inputs

- [Create paths and existing save boundaries](plan.md#save-clear-and-recover).
- `buildRemoteProfileConfig`, `useCreateRemoteCredentials`,
  `createKubernetesExecutorPair`, `SSHConnectionEditor` and
  `SSHConnectionCard`.

## Results

Wired applied bindings through `useCreateRemoteCredentials`,
`remoteCredentialsCardProps`, `buildRemoteProfileConfig`, and the Local Docker,
Sprites, SSH, Remote Docker, and Kubernetes create paths. Empty drafts preserve
the existing payload shape and per-type auth defaults. Existing create wiring
tests and new serializer cases pass.
