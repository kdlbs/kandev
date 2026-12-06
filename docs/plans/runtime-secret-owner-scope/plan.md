---
created: 2026-12-06
status: done
requirements:
  - REQ-EXECUTORS-RESUME-REMOTE-AUTH-001
system_design:
  - ../../specs/executors/system-design/resume-remote-auth.md
legacy_specs: []
---

# Runtime secret ownership

## Overview

Resuming an SSH or other non-Docker session failed with `secret not found` for
the stored `agentctl` auth token when the resuming user differed from the user
who launched the session. The secret row existed, but the secret store scopes
reads to the calling user and the lifecycle manager wrote the runtime secret
under the launching user's request context.

## Scope

- Create, reveal, update, and delete the lifecycle manager's `kandev-runtime:*`
  secrets with an internal caller context that carries no user ownership.

## Exclusions

- Changes to secret store semantics for user secrets.
- Changes to who may resume a session. The API layer keeps that decision.
- Migration of existing runtime secret rows. An unowned reader already sees
  rows owned by any user.

## Approach

Add one helper that returns the context with a synthetic identity. The secret
store treats a synthetic identity as unscoped, so new runtime secrets are
written with an empty owner and every read, update, and delete of a runtime
secret ignores the caller's user.

The [resume remote auth requirements](../../specs/executors/requirements/resume-remote-auth.md)
define acceptance criterion 001.5.

## Work order

- [x] [Task 01 – Use an internal context for runtime secrets](task-01-runtime-secret-context.md)

## Risks

Runtime secrets written before the change keep their launching user as owner.
They stay readable because the internal context sees every owner.
