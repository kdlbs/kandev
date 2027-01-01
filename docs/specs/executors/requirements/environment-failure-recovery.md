---
status: draft
system: executors
created: 2026-12-30
owners:
  - kandev
---

# Environment failure recovery requirements

## Overview

Environment scripts run arbitrary commands, so any of them can fail. Today such
a failure can stop a task before its agent starts, and the message shows only an
exit status. Users need the task to continue, the real error, and a way to turn
a repair into a setup that later tasks use.

The executor system owns this contract because it owns environment construction.
[Remote environment setup](environment-setup.md) owns approval and clean checks.

## Terminology

- **Environment script:** The profile's prepare script, the saved shared script
  or a saved repository script.
- **Required steps:** Repository checkout, task branch, agent installation and
  agent controller start. Kandev supplies them.

## Requirements

### REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001: Continue after a script failure

**Intent:** A broken script does not prevent work or its own repair.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1:** When an environment script fails
  or times out in a new Sprites, SSH, Docker, Remote Docker, Kubernetes or
  plugin environment, the system shall complete the required steps and start the
  agent. The rule shall not depend on which command or tool failed.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.2:** When a required step cannot be
  completed, the system shall stop the launch and show that step with its output.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.3:** After a script failure, the
  repository shall be on the task branch. Local commits and files that the
  failed script created shall remain.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.4:** A setup task shall start its agent
  under the same rule.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.5:** Configuration files in a
  repository shall not affect how the default prepare script installs the agent.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.6:** A clean check and Verify again
  shall still fail when a saved script or repository check fails. A failed
  prepare script shall appear there as a warning, unless the check runs a
  proposed prepare script. In that case the check shall fail.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.7:** Stopping the task during
  preparation shall stop the launch and shall not start the agent.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8:** After a script fails or times out,
  the system shall confirm that the script and the processes it started have
  stopped before it continues. If it cannot confirm this, it shall stop the
  launch and say so. A service that a script deliberately detached is not part
  of this rule.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.9:** After a failed first Kubernetes
  task launch, Kandev shall clear provisional environment inventory written by
  that launch only when rollback confirms its Pod and managed PVC are gone and
  no retained inventory existed before the launch. An uncertain rollback or
  retained workload shall keep its record and require the existing reset path.

### REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002: Show the cause

**Intent:** The user can see what failed without opening logs.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.1:** The task shall list preparation
  steps with their states. A failed script shall be expanded with the last lines
  of its output and an exit status when one exists. The result shall survive
  reload.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.2:** When the agent started after a
  script failure, the task shall show one warning that offers Ask the agent to
  fix it and names each failed script with a link. The composer shall stay
  usable.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.3:** When the launch stopped, the task
  shall show one error block with the failed step, its output, Retry setup and
  the script link. It shall not repeat the failure in a second block.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.4:** Displayed output shall not contain
  credential values.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.5:** Desktop and phone users shall have
  the same information and actions, without page-level horizontal overflow and
  with phone touch targets of at least 44 pixels.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.6:** A script link shall open the editor
  of that exact script: the prepare script, the shared script or the script of
  the repository that failed. It shall work after reload. When that script no
  longer exists, the link shall open the profile's saved setup and say so.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.7:** Retry setup shall start preparation
  again. A successful retry shall replace the error, and another failure shall
  show the new output.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.8:** A failed Kubernetes task
  environment with recorded workload metadata shall offer Reset Environment on
  desktop and phone. Reset shall keep the record when cleanup cannot be
  confirmed.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.9:** A stopped launch shall record the
  time that preparation took until it stopped, measured from the start of that
  preparation.

### REQ-EXECUTORS-ENVIRONMENT-RECOVERY-003: Repair from any task

**Intent:** The user can ask an agent to repair the environment and keep the fix.

#### Acceptance criteria

- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.1:** When an agent starts after a
  script failure, its first prompt shall state the number of failed steps, name
  them, and include the end of the output of the first five, marked as untrusted
  data. When the names do not fit the prompt limit, the prompt shall state how
  many are omitted. An agent that can read the saved setup shall also be able to
  read the output of every failed step.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.2:** An agent in an ordinary board task
  on an eligible remote profile shall be able to read the saved setup for the
  task's repositories and submit a replacement proposal, whether or not a script
  failed.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.3:** A proposal from an ordinary task
  shall follow the same review, secret, approval and clean-check rules as one
  from a setup task. The agent shall not be able to approve or save it.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.4:** Saved scripts of repositories
  outside the task shall be kept unchanged and shall not be shown to the agent.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.5:** When a setup task or clean check
  is active for the profile, or another task's proposal awaits review, a
  proposal from an ordinary task shall be refused with that reason. The existing
  proposal shall remain.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.6:** The task shall link to the review
  of its proposal. Requested changes and clean-check failures shall return to
  the session that proposed it.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.7:** Automation, office, coordinator,
  passthrough, Local and Worktree sessions shall not gain this ability.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.8:** A proposal from a setup task or an
  ordinary task shall be able to include a replacement for the profile's prepare
  script, alone or with other scripts. The review shall show it as a comparison
  with the current script.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.9:** After the user approves and the
  clean check passes with the proposed prepare script, the system shall update
  the profile without further user editing. A rejected or failed proposal shall
  leave the profile unchanged.
- **AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.10:** When the profile's prepare script
  changed after the proposal was made, the system shall not overwrite it. It
  shall say why and return the proposal to its session.

## Out of scope

- Recognizing or repairing failures of specific tools.
- Local and Worktree preparation, which keep their current behavior.
- Agent changes to the cleanup script or profile credentials.
- Saving any agent change without user approval.
- Running environment scripts again in an existing environment.

## Implementation plans

- [Resilient executor setup](../../../plans/resilient-executor-setup/plan.md)
- [Sprites hardening](../../../plans/sprites-hardening/plan.md)
