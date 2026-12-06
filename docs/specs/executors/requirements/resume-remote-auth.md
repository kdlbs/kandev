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
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.3:** Resume shall retain recorded Kubernetes executor, profile, and workload identity. Local and worktree sessions shall retain their existing credential behavior. Secret reads shall retain the caller's visibility and scope; unreadable remote authentication selections shall retain fresh-launch handling.
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.4:** On Kubernetes resume, remote authentication methods shall reflect the current selection of the recorded profile. An empty selection or deleted recorded profile shall not restore an earlier binding from persisted session or runtime metadata.
- **AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5:** The `agentctl` auth token, bootstrap nonce, and container control token that Kandev stores for a runtime shall be readable, updatable, and deletable by the lifecycle manager regardless of which user launched the session. Resuming a session as a different authorized user shall find the runtime's stored token, and stopping or cleaning up the runtime shall delete it. These runtime secrets shall not be visible as user secrets, and user secret visibility shall not change.

## Out of scope

New authentication methods, secret-sharing permissions, credential caches, provider token validation, and changes to missing-secret policy.

## Related contracts

- [Kubernetes failure recovery](kubernetes-failure-recovery.md)
- [Repository and workspace secrets](../../workspaces/requirements/repository-secrets.md)
