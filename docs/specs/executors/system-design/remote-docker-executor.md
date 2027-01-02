---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-REMOTE-DOCKER-001
created: 2026-09-16
owners:
  - kandev
---

# Remote Docker Executor System Design

## Purpose and boundaries

Implement the `remote_docker` runtime by composing two runtimes that already
exist: the Docker executor's container model and the SSH executor's transport.
This design owns the daemon connection, the three host-coupled assumptions that
make the current Docker path local-only, and the profile surface.

It does not change `local_docker` behavior, the container bootstrap contract,
the agentctl protocol, or the executor enum.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `AC-…-001.1`, `AC-…-001.2`, `AC-…-001.3` | [Daemon connection](#daemon-connection) |
| `AC-…-001.4`, `AC-…-001.5`, `AC-…-001.16` | [Profile surface and connection test](#profile-surface-and-connection-test) |
| `AC-…-001.6` | [Image build](#image-build) |
| `AC-…-001.7`, `AC-…-001.8`, `AC-…-001.9` | [Removing host coupling](#removing-host-coupling) |
| `AC-…-001.10`, `AC-…-001.11` | [Endpoint reachability](#endpoint-reachability) |
| `AC-…-001.12`, `AC-…-001.13`, `AC-…-001.18` | [Lifecycle, resume, and liveness](#lifecycle-resume-and-liveness) |
| `AC-…-001.14` | [Failure taxonomy](#failure-taxonomy) |
| `AC-…-001.15` | [Source rules](#source-rules) |
| `AC-…-001.20` | [Multi-repository tasks](#multi-repository-tasks) |

## Why composition, not a new runtime

`ContainerManager` and `docker.Client` are written against the Docker Engine
API, not against a local socket. Every container operation the Docker executor
performs (create, start, inspect, exec, remove, build, port lookup) works
unchanged against a remote daemon once the transport is redirected.

Three things do not survive the move, and they are the whole of this design:

1. bind mounts whose sources are backend-host paths;
2. the published `agentctl` ports, which land on the remote host's loopback;
3. `agentctl` binary delivery, currently a host bind mount.

## Daemon connection

`moby/client` accepts an arbitrary dialer. The Docker CLI's `ssh://` support
spawns the system `ssh` binary through `connhelper`; Kandev must not, because
the SSH executor already owns native `golang.org/x/crypto/ssh` dialing with
fingerprint pinning, `IdentityAgent` expansion, and `ProxyJump`.

The remote client is therefore constructed as:

- `client.WithHost("http://docker.example.invalid")` — a synthetic host so
  `ParseHostURL` and `sockets.ConfigureTransport` take the default branch;
- `client.WithDialContext(dialer)` applied **after** `WithHost`, because the
  default branch of `ConfigureTransport` installs a TCP dialer that must be
  overridden;
- `client.WithAPIVersionNegotiation()`, as the local client already does.

`dialer` opens an SSH session on the pooled connection for the profile's target,
runs `docker system dial-stdio`, and adapts the session's stdin/stdout pipes to
`net.Conn`. Close semantics follow the SSH executor's existing half-close
handling so response bodies drain rather than aborting.

`SSHTarget` resolution, `DialSSH`, and fingerprint verification are reused
verbatim from `executor_ssh_connection.go`. One SSH connection is pooled per
`(host, user, identity-source)` and shared by every session on that profile,
matching the SSH executor.

Daemon address validation rejects any scheme: the profile stores an SSH target,
not a Docker host URL. This satisfies the `tcp://` exclusion by construction
rather than by a denylist.

## Profile surface and connection test

A `remote_docker` profile is a Docker profile plus an SSH target. The create
flow is the SSH executor's test-then-trust flow with two extra probe steps:

| Step | Probe | Failure cause |
| --- | --- | --- |
| Connect | `DialSSH` with a recording host-key callback | SSH unreachable |
| Trust | fingerprint shown, checkbox required | not applicable |
| Platform | `SSHProbeRemote` | unsupported architecture |
| Daemon | `docker system dial-stdio` then `Ping` | socket access denied, daemon down |
| Version | API version from `Ping` | version negotiation failure |

The socket-access failure is distinguished from a dead daemon by the exit status
and stderr of the `dial-stdio` command, which fails with a permission error when
the SSH user is outside the `docker` group. That distinction is required by
`AC-…-001.14` and is the most likely first-run failure.

That classified cause cannot travel back inside the Engine API client's error.
When a request fails with a transport error whose text names a unix socket dial,
the client substitutes a generic "cannot connect to the Docker daemon at
`<host>`" error that wraps nothing, and the remote Docker CLI reports its own
socket failures in exactly that wording (`dial unix /var/run/docker.sock:
connect: permission denied`). The substituted error also names the synthetic
host, which is meaningless to the user. So the transport keeps the cause: the
dialer retains the classified failure of the most recent `dial-stdio` command
and logs it, and `Client.ExplainRemoteFailure` restores it when the Engine API
client reports a connection failure. An error from a daemon that answered is
never substituted, because it already names its own cause.

Each failing step carries a `hint`: a stable identifier for the remediation,
not copy. The connection card maps it to translated text and ignores an
identifier it does not recognize, so a backend that adds a cause does not
render a raw token in the UI.

The trusted fingerprint is written to the executor `Config` as
`host_fingerprint`, reusing the SSH executor's storage key and mismatch
handling.

The editor carries a persistent notice that this profile grants effective root
on the remote host.

## Image build

The existing profile build action sends a Dockerfile-only context to the
configured daemon. Because the remote client is a `docker.Client` like any
other, the build targets the remote daemon with no change to the build request,
and the built image stays on that daemon. No registry is involved.

The existing warning that Dockerfile instructions execute with the daemon's
authority becomes a statement about the remote host.

## Removing host coupling

### Mounts

`ContainerManager.expandMounts` and `buildContainerConfig` currently add:

| Mount | Local source | Remote replacement |
| --- | --- | --- |
| `agentctl` binary | host resolver path | uploaded to the remote, mounted from there |
| per-instance session dir | `<kandev-home>/agent-sessions/<id>` | created on the remote, seeded over SFTP |
| `LocalClonePath` | host clone path | unsupported; rejected by source rules |
| `MainRepoGitDir` | host worktree `.git` | not reachable; `remote_docker` requires clone URLs |
| mock-agent binary | host build path | e2e only; uploaded with the same mechanism |

Workspace content needs no mount: the Docker executor already sets
`WorkspacePath: ""` and clones inside the container.

The seam is a `ContainerHostFiles` provider on `ContainerManager` with a local
implementation (today's behavior, byte-identical) and a remote implementation
that uploads through the SSH executor's `sftpUploadBytes` and
`ensureAgentctlOnHost`, both of which already exist and are sha256-cached.

### agentctl delivery

`ensureAgentctlOnHost` caches the platform-matched helper at
`~/.kandev/bin/agentctl` on the remote and returns its path. That path becomes
the mount source. Platform selection uses `SSHRemotePlatform` from the
connection test, which fixes the current Docker limitation of always selecting
the `linux/amd64` helper.

## Endpoint reachability

The container publishes `AgentCtlPort` and the instance range 41001-41100 on
the daemon host's `127.0.0.1` with ephemeral host ports.
`resolveContainerEndpoint` reads the published port through
`GetContainerHostPort` and hands it to `agentctl.NewClient`.

For a remote daemon those endpoints are on the remote loopback. The design
introduces an `EndpointResolver` on `ContainerManager`:

- local: returns `(host, port)` unchanged;
- remote: calls `StartPortForward(sshClient, publishedPort, logger)` and returns
  `("127.0.0.1", fwd.LocalPort())`.

Forwards are created on demand, because an instance port is only known after
the control server allocates it, and are owned by the session so they close
with it. `StartPortForward` and `SSHPortForwarder` are reused unchanged from
the SSH executor.

This keeps every `agentctl` consumer, including the WebSocket event stream,
pointed at backend loopback and satisfies `AC-…-001.11` without touching the
agentctl client.

## Lifecycle, resume, and liveness

Stop, resume, and reconnect follow the Docker executor: the container is
preserved on stop and `tryReconnect` re-attaches by container ID. Resume
additionally re-dials SSH, re-verifies the fingerprint, and rebuilds the
forwards before reconnecting, mirroring `SSHExecutor.ResumeRemoteInstance`.

Session state records the container ID, the SSH target, and the published
ports, so a backend restart can rebuild forwards without recreating the
container.

### Recoverable failure and failed resume

`AC-EXECUTORS-REMOTE-DOCKER-001.12` also governs cleanup after a recoverable
agent error. A waiting session must retain the workspace that Resume targets.
This applies to an established execution and to bootstrap of a retained
container. Fresh allocation rollback remains separate.

The lifecycle stop policy uses the recorded runtime and workspace-reuse provenance.
Capture reuse when the executor attaches to an existing container, including
workspace reuse without a previous execution ID. A container ID alone does
not distinguish reused compute from a new allocation. Conversation-resume
state must not supply destructive cleanup authority.
`StopReasonRecoverableAgentFailure` preserves an established remote container.
`StopReasonAgentBootstrapFailed` preserves a container reused by that attempt.
For `AC-EXECUTORS-REMOTE-DOCKER-001.19`, bootstrap failure and cancelled resume
also preserve a new container after handoff. The shared
[handoff rule](local-docker-lifecycle.md#launch-rollback-req-executors-local-docker-001)
defines that boundary. Failure before handoff remains a fresh rollback.
Registered-launch rollback and ordinary startup cleanup preserve the retained
runtime and inventory. For `AC-EXECUTORS-REMOTE-DOCKER-001.18`, check for
recorded or unresolved remote ownership before the generic startup stop and
prune path. Keep the container ID, environment binding, and SSH target even
when the session is failed, completed, cancelled, or missing. Explicit reset,
archive, delete, and fresh-allocation rollback use their existing ownership
checks.

Stop the exact failed agent instance with a bounded cleanup context before
releasing its execution slot. A failed or unconfirmed agent stop must retain
the container, credentials, and cleanup ownership. Report the stop error and
keep recovery blocked. `AgentStopFailed` must not turn a recoverable failure
into container removal. A later retry can finish the same cleanup.

Preserve the authoritative environment binding and the evidence needed to
reconnect after a backend restart. Close attempt-local forwards and clients
only after their ownership and stop postconditions permit it. Delayed cleanup
must not stop a successor execution. Keep the existing exact-execution cleanup
claim and dispatch workflow recovery only after successful cleanup.

Reconnection separates the requested execution ID from the prior journal
owner. A new execution ID alone does not authorize another journal open.
The [journal ownership design](../../platform/system-design/durable-agent-journal-ownership.md)
defines authenticated reuse, exact-instance disposal, and blocked outcomes.
The shared Docker reconnect path must preserve distinct-session creation in
the same container. Remote lookup and control traffic still use SSH forwards.

Transport liveness reuses the SSH executor's keepalive so a dead connection
surfaces as a failure rather than a hung session, satisfying `AC-…-001.13`.

The [recoverable resume package](../../../plans/remote-docker-recoverable-resume/plan.md)
records implementation and regression evidence for these failure paths.
The [stopped-agent disposition](../../platform/system-design/durable-restart-reconciliation.md#stopped-agent-in-a-retained-remote-environment)
allows normal resume when an authenticated agentctl confirms agent termination.

### Retained multi-repository verification

The resume guarantee in `AC-EXECUTORS-REMOTE-DOCKER-001.12` includes unpublished
commits already in the retained checkout. For remote-Docker instances carrying
`ExecutorInstance.ReusedWorkspace`, launch verifies every projected repository
instead of materializing it. Require a valid HEAD, the expected origin and the
expected checkout branch (or base branch when no checkout branch is supplied).
Do not require equality with a remote-tracking commit or clone, fetch, checkout,
reset or remove an existing repository. A missing or mismatched repository
aborts launch while preserving existing files and runtime.

Only executor-recorded attachment provenance selects verification. Fresh
instances and other providers retain their existing materialization behavior;
ordinary materialization's exact-commit collision checks are unchanged.
The lifecycle manager uses the retained authenticated agentctl client and a
bounded read-only command with existing shell quoting. It reads an explicit
unique completion marker before stopping only its owned probe process, so
immediate helper process expiry cannot hide the result. Cancellation and
unobservable results fail closed without fallback materialization. Existing
rollback and exact-cleanup ownership remain unchanged.

No database schema, public API, profile setting or UI changes. See the
[verification package](../../../plans/retained-repository-verification/plan.md).

## Failure taxonomy

Each cause in `AC-…-001.14` maps to a distinct typed error surfaced both by the
connection test and by launch preparation. They are not collapsed into a
generic "docker unavailable", which is the current Docker executor behavior and
is not adequate when the daemon is a network hop away.

## Source rules

`remote_docker` already reports `RequiresCloneURL() == true`. Source validation
rejects arbitrary folders for this executor type. A local Git repository needs a
cloneable origin.

When task creation names a `remote_docker` executor, any workspace folder in
`WorkspaceSources` is refused before the task is inserted, including a
folder-only request. This create-time check does not apply when the request
does not name an executor or reuses an existing workspace. Other non-host
executors keep their folder check at launch. Both checks explain that folders
are unsupported and recommend removing them or choosing the worktree or local
executor.

Task creation checks this after repository selection and before inserting the
task. The check applies when the request names an executor whose runtime reports
`RequiresCloneURL() == true`. It uses the runner switch's candidate order:
recorded remote URL, provider-derived URL, then the checkout's `origin`. It
covers every selected repository. Tasks that reuse a parent or group workspace
are exempt because they do not clone. `local_docker` is exempt because it can
clone from a mounted host checkout.

An exhausted candidate list refuses creation. A failed or timed-out lookup does
not; launch performs the authoritative check. Launch also covers executors chosen
after creation. Both refusals name the missing remote and the two remedies: add an
`origin` remote or choose a local executor
([kdlbs/kandev#3778](https://github.com/kdlbs/kandev/issues/3778)).

## Multi-repository tasks

Remote Docker accepts tasks with two or more repositories. A fresh launch
materializes every projected repository inside the task container through the
shared Docker workspace projection; a retained workspace verifies every
projected repository instead, as described under
[retained multi-repository verification](#retained-multi-repository-verification).
No backend multi-repository restriction separates `remote_docker` from
`local_docker`.

The task-create dialog and automation editor share
`getMultiRepoExecutorDisabledReason` in
`apps/web/components/task-create-dialog-multi-repo-guard.ts`. Its supported
executor set contains `worktree`, `local_docker`, `remote_docker`, `ssh`,
`sprites`, and `k8s`, so multi-repository drafts keep Remote Docker profiles
selectable. Local and Local PC remain gated because their initial launch path
cannot project sibling repositories. The source rules above still exclude host
folders.

## Test strategy

Unit coverage: dialer construction and option order, daemon-address validation,
failure classification, mount composition for both host-file providers, endpoint
resolution for both resolvers, and platform selection.

E2E coverage belongs to the `containers` Playwright project, which already
builds `kandev-sshd:e2e` for SSH and already exercises the Docker executor. A
remote Docker scenario runs a Docker daemon reachable over that sshd container,
which is the one piece of fixture work this design adds.

## Implementation notes

- The probe and build live in `internal/agent/runtime`, not a separate
  package. Only `internal/agent/runtime/` may import `runtime/lifecycle`, and
  the architecture lint's baseline is per-file, so a new package had no
  legitimate exemption. `internal/dockerremote` is HTTP only.
- Both HTTP routes require an administrator. The SSH executor's test endpoint
  is not admin-gated, so this deliberately diverges from that precedent: a
  remote Docker profile grants root on the remote host, which matches how
  Kubernetes executors are gated rather than how SSH is.
- Image builds are executor-scoped (`/api/v1/remote-docker/executors/:id/build`)
  and run on that executor's daemon. The create form cannot build, because the
  daemon is not trusted until the profile is saved.

## Open questions

- Whether the pooled SSH connection should be shared with an `ssh` executor
  profile that happens to target the same host, or kept separate per executor
  type. Separate is implemented; sharing is an optimization, not a contract.
- Browser-level coverage of the settings form and a full task launch is not
  written. The Go integration test covers the transport against a real daemon.
