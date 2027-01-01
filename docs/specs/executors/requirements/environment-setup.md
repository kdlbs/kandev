---
status: active
system: executors
created: 2026-12-22
owners:
  - kandev
---

# Remote environment setup requirements

## Overview

A new remote executor profile starts with a generic sandbox. Users must work out
which toolchains, services and dependencies their repositories need, write a
prepare script by hand, and learn that an agent has no working credentials only
when a workflow step fails.

This capability lets a user start an agent on the remote executor with chosen
repositories. The agent works out the setup and proposes scripts. The user
approves them, Kandev proves them in a clean sandbox, and later tasks on that
profile start ready. The same check reports which agents work there.

The executor system owns this contract because it owns executor profiles and
environment construction. Agent identity stays with the agent system, and
workflow step configuration stays with the workflow system.

## Terminology

- **Environment setup:** The saved scripts, repository checks and secret names
  that prepare a sandbox for one executor profile.
- **Shared script:** The part that installs toolchains for every task on the
  profile.
- **Repository script:** The part that prepares one repository, such as a
  dependency install.
- **Repository check:** A short command that shows one repository builds or runs
  a simple test.
- **Setup task:** The agent conversation started to produce a proposal.
- **Proposal:** Scripts awaiting the user's decision.
- **Clean check:** A run of the exact approved proposal in a new sandbox.
- **Agent check:** Evidence that an agent profile is installed, signed in and
  answers a test prompt in the environment.

## Requirements

### REQ-EXECUTORS-ENVIRONMENT-SETUP-001: Saved environment setup

**Intent:** Every new task on a profile starts with the tools its repositories
need.

**User story:** As a user of a remote executor, I want approved setup to run for
each new task, so that agents start working instead of installing tools.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-001.1:** When a task starts in a new remote
  environment on a profile with a saved setup, the system shall run the shared
  script once, then the repository script of each attached repository that has
  one, inside that repository's directory and before the agent starts.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-001.2:** When a task attaches a repository
  without a repository script, the system shall run the shared script and start
  the task without requiring setup for that repository.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-001.3:** When a session resumes or joins an
  existing environment, the system shall not run the environment setup again.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-001.4:** When a saved script fails or runs out
  of preparation time in an ordinary task, the system shall show a warning with
  its output and start the agent, as
  [failure recovery](environment-failure-recovery.md) defines.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-001.5:** The existing prepare script, cleanup
  script and local repository setup scripts shall keep their content, except for
  an approved prepare script change that
  [failure recovery](environment-failure-recovery.md) defines. A profile without
  a saved setup shall run only its prepare script.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-001.6:** Users shall be able to write or edit
  the setup by hand, read earlier versions, start a new proposal from an earlier
  version, and remove the setup. Removal shall affect only later environments.

### REQ-EXECUTORS-ENVIRONMENT-SETUP-002: Agent-assisted setup

**Intent:** An agent does the investigation with minimal user input.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.1:** The page of an eligible remote
  profile, including one just created, shall show whether the environment is set
  up and offer Set up with an agent and Write script manually.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.2:** Before starting, the user shall
  choose one or more repositories with branches and the agent that does the
  setup, and shall be able to choose agents to test and add instructions. No
  prompt shall be required. Agents used by fixed workflow steps in the workspace
  shall be offered first under the heading Used in your workflows. Repositories
  shall come first in the dialog, and workspace and instructions shall be
  optional details.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.3:** When the setup agent has no usable
  credential on the profile, the system shall prevent the start, name the agent
  and link to its credentials. No sandbox shall be created.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.4:** The setup task shall run on the
  selected remote profile with every selected repository. It shall ask the agent
  to find required tools and services, install dependencies, try a build and
  simple tests, and submit a proposal.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.5:** Only one setup task shall be active
  per profile. Starting again shall open the active one or, after confirmation,
  replace it. The profile page shall link to the active setup task at every
  stage, including review and clean check. Setup tasks shall not appear as
  board cards or ordinary chats.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.6:** Only a setup task started by this
  action, or an ordinary task allowed by
  [failure recovery](environment-failure-recovery.md), shall be able to submit a
  proposal, and only for its own profile. A task prompt or an external client
  shall not gain that ability. The proposing agent shall not be able to approve or save its proposal. While its run
  is still starting and has no recorded session ID, a session belonging to that
  exact ephemeral setup task may submit; after the session is recorded, only
  that session may submit.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.7:** Starting setup shall return once the
  run is recorded, before remote session launch completes. Desktop and phone
  shall show the persisted starting state and follow updates. A launch failure
  shall remain visible after reload with Retry. Its environment shall be
  released, and its task and conversation shall stay available through a link
  on the profile until the next setup starts. Backend shutdown shall settle
  its launch work, and startup shall fail and clean up a run that has no recorded
  session.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.8:** After a setup is saved, the system
  shall release the setup task's environment. If release fails, the system shall
  retain a short cleanup error on the finished run and show it with Retry on the
  profile and setup task. Retry shall release that same environment and clear
  the error only after success or confirmed absence. The Files panel shall show
  that the workspace ended only after release succeeds, with no loaded tree or
  ready, pending or failed workspace restoration. A loaded tree shall remain
  visible.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.9:** Stopping or replacing a starting or
  active setup run shall record cancellation before cancelling launch work. A
  late launch failure shall not change the cancelled run, and a task already
  deleted during cancellation shall count as stopped.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.10:** When releasing the environment of
  a failed launch or deleting a cancelled setup task fails, the system shall retain a short cleanup
  error on the failed or cancelled run and show Retry removal on the profile.
  Retry shall delete that same task and clear the error only after success or
  confirmed absence. A release timeout after save shall also be retained as a
  cleanup error.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.11:** While a setup task is starting or
  active, the task sidebar, the phone task list and the board of its workspace
  shall show a link to it with its title and stage: agent setup, your review or
  clean check. The link shall follow updates and disappear when the setup ends.
  Clean check and agent check tasks shall not be listed. A user who cannot read
  the workspace or one of the task's repositories shall not see the link.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.12:** Setup and check progress shall
  update the profile page in place. It shall not hide or reload the page, and
  shall list only steps that have been reported.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.13:** The setup task shall link to its
  executor profile at every stage. Its conversation shall not invite a first
  message while the environment is being prepared or after preparation failed.
  The conversation of a failed launch shall offer the profile instead of a
  session retry. Deleting the profile shall stop its setup and remove its task.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-002.14:** The profile page shall summarize a
  saved setup by its repositories, summary and last check. Its scripts shall
  open on request.

### REQ-EXECUTORS-ENVIRONMENT-SETUP-003: Review and approval

**Intent:** Nothing an agent wrote affects later tasks without the user's
decision.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-003.1:** A proposal shall show the shared
  script, each repository script and check, the difference from the saved setup,
  the agent's summary, and required secret names with a purpose.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-003.2:** When a required secret has no value
  on the profile, approval shall be unavailable until the user chooses a stored
  secret. Agents shall supply only secret names. A proposal that contains the
  value of a secret available to the setup task shall be rejected without
  repeating that value.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-003.3:** Approval shall apply to the exact
  content displayed. When the proposal changed after display, approval shall be
  refused and the new content shown.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-003.4:** Request changes shall return the
  user's comments to the setup agent. A later proposal shall replace the earlier
  one and shall require its own approval.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-003.5:** Reading, starting, approving,
  editing and removing a setup shall require the permissions that apply to the
  profile. Approval shall also require access to every included repository.
  Users without access to a repository shall not see its name or scripts. Run
  details shall require read access to the run's workspace, and shall keep
  repository checks when the setup task still exists. If the task was deleted,
  workspace-authorized callers may still see task-independent run status and
  cleanup details.

### REQ-EXECUTORS-ENVIRONMENT-SETUP-004: Clean check before saving

**Intent:** Saved scripts work without leftovers from the setup agent's sandbox.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-004.1:** After approval, the system shall
  run the exact approved scripts and every repository check in a new environment
  that no agent has used. It shall show each step's state and output.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-004.2:** When the scripts and repository
  checks pass, the system shall save the setup and its chosen secrets together
  without a second approval. The previous setup shall stay in history.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-004.3:** When a script or repository check
  fails, the saved setup shall stay unchanged. The user shall see the failed step
  and output, and an active setup agent shall receive that failure so it can
  propose a correction.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-004.4:** The user shall be able to stop a
  clean check. A stop or a backend restart shall leave the saved setup unchanged,
  return the proposal to review with approval available for a new check, and
  remove the check environment.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-004.5:** The check environment shall be
  removed after success, failure or stop. When removal fails, the system shall
  name the remaining environment and offer a retry.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-004.6:** For an SSH profile, the system shall
  state before start and approval that commands change the shared host and that
  the check uses a new directory on that same host.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-004.7:** Verify again shall run the saved
  setup in a new environment. A failure shall mark the setup as needing attention
  and shall keep it active.

### REQ-EXECUTORS-ENVIRONMENT-SETUP-005: Agent checks

**Intent:** Users know which agents work on the profile before a workflow needs
them.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-005.1:** For each selected agent profile, the
  system shall report installed, signed in and answered a test prompt as separate
  results, using the credentials an ordinary task on that profile would use.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-005.2:** Before a test prompt runs, the user
  shall be told that it uses a small amount of the agent's quota.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-005.3:** An agent failure shall not prevent
  the setup from being saved. That agent shall show Needs attention, the failed
  level and an action to fix it. Other agents shall keep their own results.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-005.4:** The profile page shall list tested
  agents with their results and test time. Test again shall run agent checks
  without requiring another approval of the setup.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-005.5:** An agent that cannot run an
  unattended prompt shall show Cannot be tested automatically with a reason. It
  shall not be reported as passed or failed.

### REQ-EXECUTORS-ENVIRONMENT-SETUP-006: Workflow agent readiness

**Intent:** Credential problems appear when creating a task, not several
workflow steps later.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-006.1:** When a user prepares to start a task
  on a remote profile, the system shall evaluate the starting agent and every
  fixed agent of the selected workflow, after replacements chosen for that task.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-006.2:** When one of those agents has no
  usable credential on the profile, starting shall be blocked, including for a
  direct request. The message shall name the agent, the affected steps and the
  profile, and offer Change agent and Add credentials. Saving the task without
  starting it shall remain available where it exists today.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-006.3:** When the latest agent check failed,
  is more than 30 days old, or predates a change to the agent or executor
  profile, the system shall show a warning with Test now and shall allow the
  start. On a profile with a saved setup, an untested agent shall also warn.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-006.4:** Changing the workflow, executor
  profile, agent or a replacement shall update the result for the new selection.
  An older result shall not appear for the new selection. The task draft shall
  survive following an action and returning.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-006.5:** When task creation supplies an
  executor ID without an executor profile ID, the system shall evaluate the
  selected executor's sole profile when exactly one exists. It shall not use a
  different executor from the workspace default.

### REQ-EXECUTORS-ENVIRONMENT-SETUP-007: Access on desktop and phone

**Intent:** The whole flow works on every supported screen.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-007.1:** Desktop and phone users shall be able
  to start setup, review scripts, choose secrets, approve, request changes,
  follow and stop a check, test agents and resolve task warnings. Phone layouts
  shall have no page-level horizontal overflow, reachable primary actions, and
  touch targets of at least 44 pixels.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-007.2:** Reloading or opening the flow on
  another device shall show the current stage, proposal and check result.
  Controls and status changes shall be available to keyboard and screen-reader
  users, and copy shall be localized in every supported language.

### REQ-EXECUTORS-ENVIRONMENT-SETUP-008: Default availability

**Intent:** Users of supported remote executor profiles can use environment
setup without deployment-specific feature configuration.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-SETUP-008.1:** After upgrading, a supported remote
  executor profile shall expose environment setup, setup task proposals, and
  task readiness checks without an operator enabling a feature toggle.
- **AC-EXECUTORS-ENVIRONMENT-SETUP-008.2:** Existing setup revisions, runs,
  checks and agent results shall remain available without a data migration.
  An active saved setup shall continue to run in new eligible environments.
  The retired environment variable and saved feature-toggle overrides shall
  not hide or disable the capability. Users who do not want the saved setup
  to run after upgrading must remove it from the profile before launching a
  new environment; the retired flag is not a kill switch.

## Out of scope

- Provider snapshots, checkpoints and built container images as a base for later
  environments. These can add speed later without changing this contract.
- Local and Worktree executors, SSH hosts running Windows, and scheduled checks.
- Services that must restart after a sandbox sleeps.
- Testing dynamic agent profiles through each possible candidate.
- Automatic changes to a saved setup when a repository changes.
- Blocking of automations, agent-created tasks and later workflow launches beyond
  their existing launch checks.

## Implementation plans

- [Remote environment setup](../../../plans/remote-environment-setup/plan.md)
- [Remote environment setup review fixes](../../../plans/remote-environment-setup-review-fixes/plan.md)
- [Environment setup flag retirement](../../../plans/environment-setup-flag-retirement/plan.md)
- [Resilient executor setup](../../../plans/resilient-executor-setup/plan.md)
