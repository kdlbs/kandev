---
status: draft
system: executors
created: 2026-11-27
owners:
  - kandev
---

# Remote credentials on resume

## Overview

Remote sessions need their selected environment credentials after resume as well as on fresh launch. The executors subsystem owns credential provisioning; the secrets subsystem owns visibility and scope.

## Requirements

### REQ-EXECUTORS-RESUME-REMOTE-AUTH-001: Selected credential continuity

**Intent:** Restore selected credentials when rebuilding a remote session's launch environment.

#### Acceptance criteria

- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.1:** Remote resume shall resolve selected environment authentication methods using the same eligibility and secret-resolution rules as fresh launch. A selected GitHub CLI token shall supply both `GITHUB_TOKEN` and `GH_TOKEN`; selected agent environment credentials shall retain their declared variable names.
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.2:** A resumed session using a selected GitHub CLI token shall retain that token for GitHub operations and its runtime environment without requesting a managed GitHub lease. Managed authentication without an explicit token shall retain its existing lease behavior.
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.3:** Resume shall retain recorded Kubernetes executor, profile, and workload identity. Local and worktree sessions shall retain their existing credential behavior. Reads for selected authentication methods and ordinary environment secrets shall retain the caller's visibility and scope. Unreadable selections shall retain fresh-launch handling. Runtime credentials follow criterion .5.
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.4:** On Kubernetes resume, remote authentication methods shall reflect the current selection of the recorded profile. An empty selection or deleted recorded profile shall not restore an earlier binding from persisted session or runtime metadata.
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5:** After the existing task and session checks succeed, lifecycle shall be able to access verified runtime credentials regardless of which user launched the runtime. These credentials include the `agentctl` auth token, bootstrap nonce, Docker control token, and Kubernetes control recovery token. Each privileged read, write, or deletion shall require the recorded runtime or environment owner and the expected credential purpose. Caller-provided secret references shall not authorize privileged access. A recorded legacy credential with a randomly generated ID shall retain its existing request scope. Runtime credential access shall preserve user-secret visibility and scope.
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.6:** A resumable stop shall retain credentials needed for resume. Existing Kubernetes terminal cleanup shall delete the credentials of the compute it removes. A session stop in a shared Kubernetes environment shall retain that environment's credentials. Task-environment cleanup shall delete those credentials after it removes the environment's compute.

## Out of scope

New authentication methods, secret-sharing permissions, credential caches, provider token validation, and new credential deletion paths for SSH or Docker.

## Related contracts

- [Kubernetes failure recovery](kubernetes-failure-recovery.md)
- [Repository and workspace secrets](../../workspaces/requirements/repository-secrets.md)
