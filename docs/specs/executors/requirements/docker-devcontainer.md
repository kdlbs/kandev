---
status: draft
system: executors
created: 2026-12-26
owners:
  - kandev
---

# Repository Development Container Requirements

## Overview

A Docker executor profile names one image for every repository. A repository
that needs other tools has to install them in each task, or the operator
maintains an image and a profile per repository.

Many repositories already describe their environment in a `devcontainer.json`.
This capability lets a Local Docker or Remote Docker profile build the task
container from that file.

## Terms

- **Development container configuration.** The repository's
  `.devcontainer/devcontainer.json`, or `.devcontainer.json`.
- **Base commit.** The commit the task's base branch resolves to in Kandev's
  clone of the repository when the container is created, after Kandev has
  updated that clone from the remote.
- **Setup commands.** `onCreateCommand`, `updateContentCommand` and
  `postCreateCommand`.

## Requirements

### REQ-EXECUTORS-DEVCONTAINER-001: Image from the repository

**Intent:** A task shall run in the environment that the base commit of its
repository describes. The commit's configuration decides, not the checked-out
branch. Code of that branch, such as a script that a setup command calls, can
still change what the setup does.

As an operator, I want one Docker profile to serve several repositories, so
that each repository brings its own tools.

#### Acceptance criteria

- **AC-EXECUTORS-DEVCONTAINER-001.1:** When a `local_docker` or `remote_docker`
  profile enables the option, a new task container shall use the image that the
  development container configuration describes with `image` or `build`.
- **AC-EXECUTORS-DEVCONTAINER-001.2:** The option shall be off by default. A
  profile without it shall launch as before.
- **AC-EXECUTORS-DEVCONTAINER-001.3:** Only the executor profile shall control
  the option. Task metadata and the agent-facing profile tools shall not enable
  or remove it.
- **AC-EXECUTORS-DEVCONTAINER-001.4:** The configuration, the Dockerfile and the
  complete build context shall come from the base commit. Changes on the task's
  checked-out branch shall not affect them. The build context shall contain every
  tracked file that its `.dockerignore` does not exclude.
- **AC-EXECUTORS-DEVCONTAINER-001.5:** The setup commands shall run in the
  container's workspace after the checkout and before the agent starts. A
  failing command shall skip the remaining ones, the container's log shall name
  the failure, and the agent shall start, for every prepare script and agent.
  When the commands exceed the preparation limit, an agent that needs durable
  state shall not start.
- **AC-EXECUTORS-DEVCONTAINER-001.6:** When the configuration is missing or the
  build fails, the launch shall fail with the reason. Kandev shall not fall back
  to the profile's image.
- **AC-EXECUTORS-DEVCONTAINER-001.7:** A base branch or commit that only the
  remote has shall be used. When a clone that Kandev manages cannot be updated,
  or its remote no longer has the base branch, the launch shall fail. When
  any other clone cannot be updated, Kandev shall use its state and show a
  warning.
- **AC-EXECUTORS-DEVCONTAINER-001.8:** When the task's repository is a fork and
  its pull request targets another repository, the base commit shall come from
  the target branch of that other repository. When Kandev cannot fetch it, the
  launch shall fail. The same applies when a resume has to create a new
  container.
- **AC-EXECUTORS-DEVCONTAINER-001.9:** Only an administrator shall turn the
  option on or request a rebuild. Others shall still be able to turn it off and
  to edit the profile's other settings. A save that is based on an older state
  shall not turn it on again. Remote Docker profiles stay editable by
  administrators only.

### REQ-EXECUTORS-DEVCONTAINER-002: Explicit subset

**Intent:** A task shall never start in an environment that silently differs
from the described one, and a repository shall not gain access to the Docker
host.

#### Acceptance criteria

- **AC-EXECUTORS-DEVCONTAINER-002.1:** When the configuration uses a property
  that affects execution, users, permissions, paths, lifecycle or host access
  and that Kandev does not apply, the launch shall fail and name the property.
  The same applies to a property Kandev does not know, whatever its value.
- **AC-EXECUTORS-DEVCONTAINER-002.2:** A property that only informs an editor
  shall not fail the launch. The preparation step shall name it when it has a
  runtime meaning elsewhere, such as `forwardPorts`.
- **AC-EXECUTORS-DEVCONTAINER-002.3:** The configuration shall not read the
  backend's environment or files outside the repository.

### REQ-EXECUTORS-DEVCONTAINER-003: Image reuse and rebuild

**Intent:** Tasks shall not wait for a build that already happened, and an
operator shall be able to refresh an image on purpose.

#### Acceptance criteria

- **AC-EXECUTORS-DEVCONTAINER-003.1:** Tasks with the same image definition and
  build context shall share one image on a daemon and shall each have their own
  container.
- **AC-EXECUTORS-DEVCONTAINER-003.2:** A change to the image definition or the
  build context shall lead to a new image for the next new container.
- **AC-EXECUTORS-DEVCONTAINER-003.3:** When an operator requests a rebuild in
  the profile, the next new container shall use an image built without cached
  layers from newly pulled base images. Each request shall build at most once
  per image definition, apart from simultaneous launches.
- **AC-EXECUTORS-DEVCONTAINER-003.4:** The profile editor shall offer the option
  and the rebuild on desktop and phone, in every shipped locale.

## Exclusions

- Development Container Features, Docker Compose and image metadata labels.
- An administrator override for `mounts`, `runArgs` or `privileged`.
- Users other than root, and images based on musl.
- Automatic removal of old images.
- Protection from untrusted code in the checked-out branch. Setup commands can
  execute it.
- Restricting which base branch a task may use. Whoever creates a task with the
  profile chooses it, and with it the image.
- The Kubernetes, SSH, Sprites and Standalone executors.
