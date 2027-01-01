---
id: "02-create-auth-mode"
title: "Set authentication mode at profile creation"
status: complete
wave: 2
depends_on:
  - "01-edit-auth-mode"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 02. Set authentication mode at profile creation

## Summary

Use the shared `RemoteCredentialsCard` on every built-in remote profile
creation route. Save the selected agent mode in the new profile's configuration.

## In scope

1. Initialize the create draft from the shared executor-type defaults.
   SSH begins in `executor`. Choose **Kandev managed** to select a managed
   method. Kubernetes, Local Docker, Remote Docker, and Sprites begin in
   `managed`. Save the displayed choice explicitly on creation even if the
   user leaves the default selected. When create uses the settings Reset
   action, return the mode and its credential fields to their create baselines.
2. In `new/[type]/page.tsx`, pass the mode through the existing Local Docker
   and Sprites form and `buildProfileConfig`. Keep Docker image-build validation,
   Sprites service-token requirements, and existing owner and navigation behavior.
   Reuse the remote-credentials draft and config-building logic for the dedicated
   create routes. Keep method and bundle selections and Git identity independent.
3. In `ssh-create-page.tsx` and `remote-docker-create-page.tsx`, put the card
   before the connection card's local Save action. Send credentials and
   `auth_mode` only in the second call, `createExecutorProfile`. The first call
   keeps `buildSSHExecutorConfig` and the trusted fingerprint. Changing the
   agent mode leaves the tested target and fingerprint valid. Submit a snapshot
   of the form when Save starts. Keep the existing Remote Docker rollback on
   failed profile creation. Use that compensation pattern for the newly
   created SSH parent if its profile save fails, so a retry can create one pair.
4. In `kubernetes-create-page.tsx`, merge the credentials card configuration
   into `payload.profileConfig` along with `serializeKubernetesProfileConfig`.
   Read the draft through the existing revision, discard, and save callbacks.
   Keep `payload.config.auth_mode` from `serializeKubernetesExecutorConfig`
   for kubeconfig or in-cluster access. Keep the diagnostics request scoped to
   connection and workload settings. Preserve read-only rendering for members
   and the create-pair rollback in `useKubernetesExecutorResource`.

## Exclusions

Profile-edit behavior belongs to Task 01. Public docs belong to Task 03.
Executor APIs, trust checks, and plugin profile creation have separate owners.

## Acceptance

1. All five create routes expose UI-01 before their existing save action. Each
   opens with the correct mode. Desktop coverage saves SSH and Kubernetes with an
   explicit choice; mobile coverage verifies the shared touch selector and the
   Kubernetes create/save/reload path.
2. The create request sets `config.auth_mode` on the profile only. The saved
   edit page opens with that choice after reload. SSH transport trust,
   Kubernetes cluster auth, and existing create validations still apply.
3. Reset or a new create draft restores its default. If a pair cannot be
   completed, the error is visible and the draft stays available for retry.

## ASCII UI preview

### UI-01: Remote Credentials Auth Mode Selector

Open **Settings > Executors** and choose a remote executor type. View and
behavior details are in [the plan](plan.md#ui-01-remote-credentials-auth-mode-selector).
This excerpt covers `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5`.

```text
Desktop, new Kubernetes/Docker/Sprites
[(o) Kandev managed]  [( ) Use remote host credentials]
> Git identity
> Agent credential rows
                         [Reset] [Save changes]

Phone, new SSH
+-----------------------------------+
| ( ) Kandev managed                |
+-----------------------------------+
| (o) Use remote host credentials   |
+-----------------------------------+
Remote logins and auth dotfiles are reused.
> Git identity
Connection fields and trust controls
[Test Connection]    [Save]
```

## Verification

- Add create serializer coverage for both modes, preserved remote selections,
  and omission for a local profile. Verify the mode defaults for all five
  types with the baseline tests from Task 01.
- Extend `remote-docker-create-page.test.tsx` to assert the two write payloads
  after trusted connection setup. Retain the existing rollback assertion.
- Extend `executor-agent-config.spec.ts` with a create-default check for the
  five routes. Exercise the SSH profile write with a deterministic successful
  `/api/v1/ssh/test` response and real create requests on the isolated backend.
  Select managed and trust the fixture fingerprint. Fail the first profile
  write at the HTTP boundary and verify that the draft survives and the first
  parent is removed. Retry and verify the profile mode after reload. Verify
  the connection payload separately. Use the existing SSH form IDs and clean
  up the pair.
- Extend the existing desktop and mobile Kubernetes create and reload cases.
  Assert the managed default, select executor, verify the profile request or
  stored key, and verify cluster auth in the diagnostics payload. Tap the
  phone card and compare it to UI-01. Use the existing diagnostics and
  session fixtures. This test needs no Kubernetes cluster.

Run from the repository root after Task 01 setup. Run the browser projects
sequentially with the managed runner and a fresh build.

```bash
pnpm --dir apps/web run test components/settings/profile-edit/build-create-profile-config.test.ts components/settings/profile-edit/executor-profile-baselines.test.ts 'app/settings/executors/new/[type]/remote-docker-create-page.test.tsx'
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run lint:i18n components/settings/profile-edit app/settings/executors
pnpm --dir apps/web run lint
pnpm --dir apps/web run typecheck
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/executor-agent-config.spec.ts tests/settings/kubernetes-executor.spec.ts tests/settings/remote-docker-create.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-executor-agent-config.spec.ts tests/settings/mobile-kubernetes-executor.spec.ts tests/settings/mobile-remote-docker-create.spec.ts
```

## Files likely touched

- `apps/web/app/settings/executors/new/[type]/{page,ssh-create-page,remote-docker-create-page,kubernetes-create-page}.tsx`
- `apps/web/components/settings/profile-edit/build-create-profile-config.ts`
  and its tests, plus the shared create-draft wiring in `profile-edit/`.
- `apps/web/app/settings/executors/new/[type]/remote-docker-create-page.test.tsx`
- `apps/web/e2e/tests/settings/{executor-agent-config,kubernetes-executor,mobile-kubernetes-executor}.spec.ts`

## Dependencies

Task 01 provides the selector, localization, and profile hydration behavior.

## Risks

SSH and Remote Docker create two records. Save the auth selection on the
profile write and retain host trust through mode changes. Kubernetes uses
the same key name in two different configuration objects.

## Parallelism

`sequential`

## Inputs

- [Requirements and system design](plan.md#overview)
- `apps/web/app/settings/executors/new/[type]/page.tsx` and its three dedicated routes
- `apps/web/components/settings/ssh-connection-card.tsx` and
  `apps/web/hooks/domains/settings/use-kubernetes-settings.ts`
- `apps/web/e2e/README.md`, `/mobile-parity`, `/tdd`, and `/e2e`

## Results

Completed. Local Docker and Sprites create forms, and the SSH, Remote Docker, and
Kubernetes create routes, now render the shared Remote Credentials card before
their existing save action. Create defaults come from the shared baseline
function. Creation always writes the displayed mode to the profile config.
SSH and Remote Docker pass credentials and `auth_mode` in the second profile
write, and both roll back the parent executor when that profile write fails.
Kubernetes merges the card config into `profile_config` and keeps cluster
`auth_mode` in the executor config.

Verification:

- `build-create-profile-config.test.ts`, `executor-profile-baselines.test.ts`,
  and `remote-docker-create-page.test.tsx` passed, covering both modes,
  preserved selections, local omission, and the two profile writes.
- Full web Vitest suite passed all 3579 files.
- Desktop `executor-agent-config.spec.ts` passed its five-create-route default
  check plus the SSH create retry that retains and reconciles a parent whose
  rollback was rejected. Mobile mode selection passed in
  `mobile-executor-agent-config.spec.ts`; the mobile Kubernetes create flow
  saves and reloads an explicit executor profile mode. Existing desktop
  Kubernetes (4), Remote Docker (3), mobile Kubernetes (3), and mobile Remote
  Docker (2) specs passed without regression. Kubernetes create/reload
  assertions cover distinct profile `executor` and cluster `kubeconfig` auth
  modes.
