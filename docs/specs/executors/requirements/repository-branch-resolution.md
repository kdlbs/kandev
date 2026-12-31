---
status: active
system: executors
created: 2026-09-10
owners:
  - kandev
---

# Repository branch resolution

## Overview

Executor preparation must use the upstream branch name when it materializes a repository.
The executor system owns this representation at the script boundary. The task system retains ownership of the selected base reference.

## Requirements

### REQ-EXECUTORS-REPOSITORY-BRANCH-001: Repository branch names

**Intent:** A selected origin reference must materialize the intended branch without a manual change to the task.

#### Acceptance criteria

- **AC-EXECUTORS-REPOSITORY-BRANCH-001.1:** For `origin/main` or `refs/remotes/origin/main`, repository preparation shall use upstream branch `main`.
  The same rule shall preserve nested branch suffixes.
- **AC-EXECUTORS-REPOSITORY-BRANCH-001.2:** Plain branch names shall remain unchanged, including `feature/login` and `upstream/main`.
  An explicit `refs/heads/origin/topic` shall identify literal branch `origin/topic`.
- **AC-EXECUTORS-REPOSITORY-BRANCH-001.3:** Resolution shall preserve the stored task base reference, worktree base reference, and selected task branch.
- **AC-EXECUTORS-REPOSITORY-BRANCH-001.4:** Current and saved executor scripts that use the repository branch placeholder shall receive the same branch name.
  Branch names shall remain literal shell data.
- **AC-EXECUTORS-REPOSITORY-BRANCH-001.5:** An unavailable branch shall fail preparation without a fallback to a different branch.

### REQ-EXECUTORS-REPOSITORY-BRANCH-002: Selected remote checkout

**Intent:** A fresh remote workspace must materialize the selected branch or pull request before its agent starts.

#### Acceptance criteria

- **AC-EXECUTORS-REPOSITORY-BRANCH-002.1:** A fresh remote workspace with an explicit checkout branch shall use that branch instead of a generated task branch.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.2:** A selected GitHub pull request shall materialize its fetched head, including a head in a fork.
  The comparison base shall remain the selected base branch.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.3:** Review checkout shall not require permission to push to the head repository or create an editable contribution binding.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.4:** Failure to fetch or check out the explicit selection shall fail preparation before agent startup.
  Preparation shall not substitute the base branch or a generated branch.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.5:** Tasks without an explicit selection shall retain generated-branch behavior.
  Resuming an existing workspace shall preserve its commits, uncommitted changes, and branch without a forced reset.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.6:** When remote materialization takes more than 60 seconds, preparation shall accept success before the five-minute request limit and any earlier caller deadline.
  This applies to every primary or additional repository that uses remote workspace materialization.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.7:** When the caller cancels materialization or its earlier deadline expires, preparation shall return the corresponding error before agent startup.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.8:** When no earlier deadline applies, a remote materialization request shall stop after five minutes and return a timeout error.
- **AC-EXECUTORS-REPOSITORY-BRANCH-002.9:** When the POSIX generated task
  branch preparation cannot expand shallow history, emit a credential-free
  warning that the history remains incomplete and continue branch preparation.
  Kubernetes shall show the warning in its existing preparation progress.

These timing criteria apply to remote workspace materialization requests.
Script-based preparation retains its existing [setup and launch budgets](../../platform/requirements/setup-launch-timeout.md).

### REQ-EXECUTORS-REPOSITORY-BRANCH-003: SSH clone session head

**Intent:** A user can open a change request from a single-repository SSH clone without switching branches first.

#### Acceptance criteria

- **AC-EXECUTORS-REPOSITORY-BRANCH-003.1:** Once Git confirms the head of the sole SSH clone, an authorized create action shall reach the provider with that branch, including after execution ends. Capture shall accept an exactly bound prepared execution. A live session missing its initial observation shall recover on demand. Provider errors shall reach the caller.
- **AC-EXECUTORS-REPOSITORY-BRANCH-003.2:** The title owner shall be able to rename a verified generated branch on the first title handoff. For a fresh SSH clone, generated ownership requires evidence that Kandev created the local branch during preparation; the generated branch name alone is not proof. Explicit checkouts, reused local or origin branches, switched branches and branches of uncertain origin shall be preserved under the [title rules](../../tasks/requirements/agent-generated-titles.md).
- **AC-EXECUTORS-REPOSITORY-BRANCH-003.3:** Missing, detached, stale or ambiguous evidence shall never supply a guessed head or replace a later branch change. The action shall remain unavailable without a verified head and shall be retryable after a valid observation. A single primary observation shall never identify one of multiple slots, even for the same repository. A stored live-execution branch may be used only for the exact single-repository, single pathless SSH slot bound to that execution and only when fresh Git recovery is unavailable, with no contradictory detached, unready, changed or unverified observation.
- **AC-EXECUTORS-REPOSITORY-BRANCH-003.4:** Recovery failures shall return a stable reason and an actionable response. Detached, unavailable, unready, changed and unverified checkouts shall remain distinguishable to callers.
- **AC-EXECUTORS-REPOSITORY-BRANCH-003.5:** Title-rename persistence shall not overwrite a branch or repository snapshot changed after it was read. A successful runtime rename shall still attempt to persist the environment snapshot when the runtime also reports a post-operation error.

### REQ-EXECUTORS-REPOSITORY-BRANCH-004: Plain Git push in Sprites

**Intent:** An agent can publish the current task branch with plain `git push` in a trusted Sprite checkout when the selected account has write access.

#### Acceptance criteria

- **AC-EXECUTORS-REPOSITORY-BRANCH-004.1:** For a new generated task branch with default Git settings, the first plain push shall publish the same branch name to origin and establish a usable upstream. Subsequent pushes and fetches shall use that branch. Preparation alone shall never publish.
- **AC-EXECUTORS-REPOSITORY-BRANCH-004.2:** On a new agent launch in a retained Sprite, including a checkout created by a saved single-branch clone script, the same push shall work without recloning. Repeated preparation shall preserve commits, staged and unstaged files, the current branch, base tracking and explicit user choices. Detached, switched, review and contribution checkouts shall retain existing routing.
- **AC-EXECUTORS-REPOSITORY-BRANCH-004.3:** For a trusted github.com HTTPS origin with an authorized [host login](sprites-github-cli.md), Git in a fresh or resumed agent shall authenticate noninteractively with the current credential. Disabling access shall leave no reusable host credential in the checkout. Push rejection shall remain visible without force, fallback credentials or redirection.

## Exclusions

- Discovery or selection of remotes other than the existing clone source, `origin`.
- Changes to branch pickers, task recovery controls, or stored branch selections.
- Automatic retries, deployments, and changes to existing remote workspaces beyond the Sprite Git configuration above.

## System design

- [Repository branch resolution](../system-design/repository-branch-resolution.md)
