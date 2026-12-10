---
id: "05-public-docs"
title: "Document the Settings and API workflows"
status: completed
wave: 5
depends_on:
  - "02-workspace-handles"
  - "03-edit-profile-bindings"
  - "04-create-profile-bindings"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.6
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 05. Document the Settings and API workflows

## Summary

Update the Remote Credentials reference in the Executors guide with short
operator workflows for the shipped Settings controls. Keep the existing API
reference discoverable and reconcile scope and custody wording in related docs.

## In scope

- Add the Settings workflows within **Managed LLM proxy bindings** and
  **Admin-bound secret-use handles** in `docs/public/executors.md`. Use the
  final labels for workspace Secrets and profile create/edit. Cover
  permissions, multi-user availability, write-only create, revoke
  confirmation, route and auth discovery, A1-static and A2 tradeoffs,
  and credential scopes. Describe qualification at the point where it
  affects selection. Keep the agent qualification and support matrix under
  the parallel `qualify-proxy-agents` task's ownership.
- Document automatic legacy mode, changing modes or choosing legacy
  credentials with explicit clearing, and repair or removal of missing
  references. Explain when profile edits take effect and what future streams
  do after revocation. Keep provider qualification and existing runtime
  requirements explicit.
- Document the new discovery GET alongside the existing handle API and
  profile map. Include complete metadata-only example rows and the exact
  clear string. Correct the current blanket 403 description. The handle
  endpoints return 403 for auth-disabled mode. Profile validation rejects
  handle selection through the existing profile invalid-config path.
- Add short cross-links under the secrets sections in
  `docs/public/security.md` and `docs/public/team-access.md`. Distinguish
  an admin-bound handle scoped to A2 from ordinary Shared secret runtime
  use. Clarify that the Global-only profile environment guidance refers
  to environment bindings.

## Out of scope

- Agent qualification and support matrix edits, new docs pages, navigation
  entries, screenshots, runtime or API changes, and unrelated rewrites.

## Acceptance

1. The guide describes the implemented UI paths and the permissions, modes
   and failure behavior accurately. A reader can create and revoke a handle,
   configure a proxy binding and clear it by UI or API.
2. The security and team-access descriptions agree with the live scope,
   credential custody and revocation behavior. Examples use opaque references
   and no upstream secret values.

## Verification

Read the adapted sections alongside the final UI and test outcomes. Confirm
the exact single-user error boundary, qualification status, config format
and clear behavior against the handlers and browser evidence. Inspect the
Executors guide diff for changes outside the Settings workflow subsections.

```bash
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `docs/public/executors.md`
- `docs/public/security.md`
- `docs/public/team-access.md`

## Dependencies

[Task 02](task-02-workspace-handles.md),
[Task 03](task-03-edit-profile-bindings.md) and
[Task 04](task-04-create-profile-bindings.md).

## Risks

The qualification work can merge before or after this slice. Describe the
live catalog as the source for choices and keep API details next to their
Settings workflows. Review the support matrix on the current base before
editing these sections so both changes can land independently.

## Parallelism

`sequential`

## Inputs

- [Remote Credentials](../../public/executors.md#remote-credentials),
  [Team Access](../../public/team-access.md#what-stays-with-the-owner),
  and [the public docs guide](../../public/README.md).
- [Remote Credentials system design](../../specs/executors/system-design/remote-agent-credentials.md#remote-credentials-settings-ui)
  and the implementation evidence from Tasks 02 to 04.

## Results

Updated `docs/public/executors.md` with handle creation and revocation, per-agent
profile binding create and edit, A1-static and A2 tradeoffs, qualification and
catalog discovery, clearing and repair, edit timing, revocation behavior, and
metadata-only catalog, profile, and handle API examples. Added scope and
custody cross-links in `docs/public/security.md` and `docs/public/team-access.md`.

Verification passed:

- `node --test scripts/validate-public-docs.test.mjs`
- `node scripts/validate-public-docs.mjs`
- `git diff --check`
