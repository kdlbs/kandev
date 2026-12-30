---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-DEVCONTAINER-001
  - REQ-EXECUTORS-DEVCONTAINER-002
  - REQ-EXECUTORS-DEVCONTAINER-003
---

# Repository Development Container System Design

## Purpose and boundaries

The Docker executors own the choice of a task container's image. This design
replaces that image, and nothing else, with one built from the repository.
Container creation, credentials, the agentctl bootstrap and networks keep their
existing paths. See [Remote Docker executor](remote-docker-executor.md) and
[Docker container networks](docker-container-networks.md).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-DEVCONTAINER-001` | [Profile contract](#profile-contract), [Launch](#launch), [Source](#source) |
| `REQ-EXECUTORS-DEVCONTAINER-002` | [Property policy](#property-policy) |
| `REQ-EXECUTORS-DEVCONTAINER-003` | [Image identity](#image-identity), [Profile contract](#profile-contract) |

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| `internal/agent/devcontainer` | Reads the base commit, parses the configuration, builds the image |
| `lifecycle.applyDevcontainer` | Connects it to a launch and reports the preparation step |
| `docker.Client` | `ImageExists`, `PullImage`, `BuildImage`, `BuildImageFromContext` |
| `DevcontainerCard` | Option and rebuild in the profile editor |

## Profile contract

| Key in `ExecutorProfile.Config` | Meaning |
| --- | --- |
| `devcontainer` | `true` turns the option on |
| `devcontainer_rebuild` | Opaque marker. A new value requests a new image |

Both keys are in `profileConfigAuthoritativeKeys`, so task metadata cannot set
them. Both are in `operatorOnlyConfigKeys`, so the agent-facing profile tools
reject them and keep the stored values. The profile's own image settings stay
stored while the option is on.

Turning the option on or requesting a rebuild needs an administrator, whatever
the executor's type is, because the type can change. The repository compares the
new config with the committed one inside the update transaction, so a stale save
cannot bring the option back. `DevcontainerCard` disables what the caller may
not save.

## Launch

`DockerExecutor.CreateInstance` and `launchDockerContainer` (Remote Docker) call
`applyDevcontainer` after they have built the container configuration. It

1. updates the clone, resolves the base commit and parses the configuration;
2. finds or builds the image and sets `ContainerConfig.ImageTagOverride`;
3. adds the setup commands to `ContainerConfig.PrepareScript`.

The setup commands therefore run inside the container with the same
environment as the prepare script, after the clone and checkout. The prepare
script runs in a subshell, so its `exit 0` does not skip them, and each command
has its own shell. Reconnecting to a container does not pass through this path.
For a pull request, the commands start without the GitHub variables, like the
repository setup script. This is not an isolation boundary: other variables stay
set, and the environment of the container's main process stays readable.

The build context is a tar stream in the Engine API request. For Remote Docker
that request uses the existing SSH transport, so Kandev writes no file to the
remote host.

An error up to this point ends the launch before a container or volume exists.
A setup command that fails later skips the remaining ones and writes a line to
the container's log. The prepare script keeps the exit status it had before,
because the bootstrap refuses to start an agent with durable session state after
a failed prepare script. The preparation limit covers the setup commands too. A
command that exceeds it counts as a failed prepare script.

## Source

The container clones the remote, so the clone in the backend has to be as new.
`refreshDevcontainerSource` calls the launch's `RefreshManagedClone`, which
exists for every clone that Kandev created. Unlike `RefreshRepository` it does
not depend on "pull before worktree", which only concerns worktrees. It uses the
provider's credentials, or the backend's own Git configuration where the
workspace leaves credentials to the executor. Without it, the repository is the
user's own, and `devcontainer.Fetch` updates only the base branch with the
backend's Git configuration. It never prompts, and a failure becomes a warning.

A clone for on-demand downloads has the commits but not the files. Reading one
would make Git download it without the provider's credentials. The refresh
therefore gets the base branch in `FilesOfBranch` and downloads the files of its
newest commit with the credentials. The files of older commits stay on the
server.

If the clone's `origin` is the target of the pull request, its base branch is
the target branch, and the refresh above applies. If the task's repository is
the fork, `origin` belongs to the author of the pull request.
`OpenPullRequestTarget` then fetches the target branch of the other repository
with `gitbase.Materialize`, like the worktree executor.

`Source` holds one commit ID. It prefers `refs/remotes/origin/<base>` over the
local branch. In a clone that Kandev manages, the local branch does not count:
it can outlive a branch that was deleted on the remote. `git show` reads the
configuration. `git ls-tree` and `git cat-file --batch` supply the context as a tar stream from that commit;
`git archive` would leave out files marked `export-ignore`. The context's
`.dockerignore` applies as with Docker's own client, because the daemon does not
filter the files itself. No work tree is read. Git submodules and Git LFS content
are not part of the context.

## Property policy

`Parse` sorts every top-level property into one of four groups:

| Group | Handling |
| --- | --- |
| Supported | Applied, or without meaning for a container |
| Informative | Ignored and listed as a warning of the preparation step |
| Fixed | Accepted only with the value Kandev always has, such as `remoteUser: root` |
| Everything else | Refused. Only for properties Kandev knows, a value that asks for nothing is fine, such as `privileged: false` |

Unknown keys inside `build` are refused as well. Variables are limited to the
two workspace folder names, because `${localEnv:...}` would expose the
backend's environment. Paths cannot leave the repository.

## Image identity

The tag is `kandev/devcontainer:<hash>`. The hash covers the image name or
build definition, the Git tree ID of the build context, `containerEnv`, the
runtime layer and the rebuild marker. The daemon is the only store: an existing
tag is used as it is.

The runtime layer adds Git, curl, certificates and Node.js when they are
missing, and refuses musl.

With a rebuild marker, Kandev pulls the named images, builds the repository's
Dockerfile with `NoCache` and `PullParent`, and puts a label with the marker's
hash before the runtime layer so that its cached layers do not match.

Two launches that miss the same tag at the same time both build it. The
result is equivalent, and the last build keeps the tag.

## Failure and recovery

A build error arrives in the response stream of a successful request, so the
stream is read to its end and its `error` message fails the step. Canceling the
launch cancels the build. The next launch starts over with the daemon's cache.
