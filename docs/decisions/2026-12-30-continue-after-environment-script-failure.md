# ADR-2026-12-30-continue-after-environment-script-failure: Start the agent when an environment script fails

**Status:** proposed
**Date:** 2026-12-30
**Area:** backend

## Context

A remote launch runs scripts that Kandev does not control: the profile's prepare
script, the saved shared script and repository scripts. Any command in them can
fail. Sprites, SSH and Kubernetes stop the launch when the prepare script fails.
Docker continues but does not tell the user. A failed shared script stops the
launch on every executor.

Stopping removes the one participant that could repair the environment. Setup
tasks run the same prepare script, so a broken script also prevents the setup
agent from starting.

The prepare script mixes user commands with steps the agent needs: repository
checkout, agent installation and controller start. A failure in the first
skips the second. Recognizing individual tools such as mise would cover only
the failures already seen.

## Decision

A failed or timed-out environment script is a warning on every remote executor.
After a prepare script fails, Kandev confirms that the script has stopped and runs
its own required steps again without user commands. The launch fails only when
those required steps fail or a script cannot be confirmed stopped.

The agent receives the failed steps with its first prompt. An agent in an
ordinary task on an eligible remote profile can read the saved setup and submit
a proposal for that profile. This amends the capability rule in
[the setup stage decision](2026-12-22-remote-environment-setup-stage.md).
Approval by an authorized user and a clean check before saving do not change.

A proposal can also replace the profile's `prepare_script`. Approval and a clean
check with the new script update the profile. The setup record and
`prepare_script` stay separate: user tooling still belongs in the setup record,
and a prepare script proposal repairs the script that failed.

## Consequences

- One rule covers every tool and script. No failure catalogue is maintained.
- An agent can start in an incomplete environment. The task states this.
- A failed launch takes longer to settle, bounded by a separate time limit.
- More sessions can propose. A proposal still changes nothing by itself.
- The user accepts a repair instead of editing the script by hand.
- A profile with a changed script no longer matches the default. It has the same
  upgrade limits as a script that a user edited.
- A clean check stays strict, because it decides what later tasks receive.

## Alternatives Considered

- **Detect mise and trust its files.** Rejected because it handles one tool and
  runs repository configuration without a user decision.
- **Remove `set -e` from the default script.** Rejected because profiles store
  copies of the script, and a failed checkout would go unnoticed.
- **Let the agent save directly.** Rejected because the saved script runs with
  profile credentials in every later task, and repository text can influence an
  agent.
- **Tell the user what to change in `prepare_script`.** Rejected because it moves
  the work back to the user when the review flow already exists.
