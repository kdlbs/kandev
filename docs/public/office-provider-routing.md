---
title: "Office Provider Routing"
description: "Route persistent Office agent identities through interchangeable provider execution profiles."
status: experimental
---

# Office Provider Routing

Office provider routing separates an agent's persistent role from the CLI profile used to run it. This lets a CTO, reviewer, or other custom Office agent keep the same instructions, skills, permissions, budget, task ownership, and history while Kandev selects a Codex, Claude Code, or another configured execution profile for each launch. Lightweight routine runs use the same routing choices without inventing a task: each fire has its own run-owned session and attempt identity.

Office mode is currently feature-flagged. Each Office agent selects a concrete or dynamic execution profile on its **Configuration** page. Provider order, mappings, retry policy, health, and fallback belong to the selected dynamic profile, shared with task, workflow, and utility execution. The former **Office > Routing** settings, endpoints, and per-agent provider overrides are removed.

Start with [Get started with Office](office-getting-started.md) to enable Office and create a workspace. Use [Configure an Office agent team](office-agents.md) for roles, instructions, skills, and permissions, and [Office operations](office-operations.md) for blocked or failed runs.

## Configure Office Execution

1. Create the concrete agent profiles you want to launch. Each profile contains one provider CLI, account environment, model, mode, flags, permission behavior, passthrough setting, and MCP configuration.
2. For fallback between providers, create a dynamic profile under **Settings > Agents** and add concrete profiles in the order Kandev should try them. Each candidate has transient and hard-error retry, reset-wait, skip, or stop policies.
3. Open an Office agent's **Configuration** page and select the concrete or dynamic execution profile. Save the configuration.

The Office agent ID, instructions, skills, permissions, budget, history, and task ownership stay with the Office identity. The selected profile supplies the launch configuration. Rich Office identities and other dynamic profiles cannot be candidates inside a dynamic profile.

On upgrade, Kandev automatically migrates legacy workspace provider routing, agent overrides, fallback order, role tiers, and provider tier mappings into dynamic profiles and binds Office identities that did not already have an execution profile. Existing bindings and user-edited profiles are never overwritten. Legacy rows are retained unchanged for compatibility and are no longer served or editable. Configuration that cannot be represented by one static execution profile, such as wake-reason tier mapping, is reported in migration warnings on the Office dashboard so you can choose the execution profile for that work explicitly. See [Upgrade notice for Dynamic agent routing](configuration.md#authentication-office-plugins-and-feature-flags).

## Fallback Behavior

A dynamic execution profile evaluates its configured concrete candidates in order. A provider that reports a recognized authentication, quota, rate-limit, outage, subscription, or model-availability failure can be degraded or skipped according to its candidate policy. A concrete execution profile stays on that profile.

If no route is available, Kandev keeps the task assigned to the same Office agent and exposes route recovery on the task session. Retryable limits are retried according to the candidate policy after their retry time. Credential and configuration failures remain blocked until corrected or retried manually.

When the refusal comes from the install-wide automatic session ceiling rather than provider health, the pending launch is still owned by Kandev's ceiling retry sweep, not by the Office scheduler. The run stays visibly parked; once capacity frees, the sweep replays the stored launch and binds its session to the run. If that bind write fails, the launch's ready event retries the same bind. A terminal event can also recover the exact run if it arrives first. If the launch fails, Office applies its normal failure policy; cleanup cannot report the failed launch as successful. If the repository stays unavailable, the run remains parked and visible. Do not clear the run's routing block by hand to retry it: a manual clear re-queues the same run and can launch a second session beside the ceiling's replay. If the ceiling drops the stored launch because it can no longer be replayed, the run is failed with that reason. A failed drop-settlement write keeps the deferral for another ceiling sweep.

A launch rejected because its built agent or continue command is invalid fails the run immediately and reports the error, without consuming the retry budget. Correct the profile command before retrying. Temporary provider and workspace failures retain their existing recovery behavior.

## Keep Reviewers Off The Author's Provider

A review is an independent check only when the reviewer runs on a different provider from the one that did the work. Fallback can otherwise land the reviewer on that same provider. Workflow steps that seat a reviewer or approver can opt into author-provider exclusion.

In workflow YAML, the setting is `exclude_author_provider` on the step's seat action, so export, import, and sync carry it:

```yaml
- type: ensure_participant_seat
  config:
    role: reviewer
    exclude_author_provider: true
```

For eligible runs, Kandev excludes the provider recorded for the task's latest Work-stage launch from the reviewer or approver's dynamic candidates. This applies to the first attempt, fallback, and retries. A provider is the agent CLI, such as `claude-acp` or `codex-acp`, so two models run through the same CLI count as the same author.

- **No other provider available:** the run cannot select the author's provider and stays in manual route recovery instead of reviewing its own work. Configure another eligible candidate or choose the reviewer's execution profile explicitly.
- **No recorded author:** if no Work-stage run launched for the task, for example because a person did the work, the run launches normally.
- **Concrete execution profile:** the setting applies to dynamic candidates. A reviewer bound directly to one concrete profile runs on that profile.

The Office run records a `routing.author_exclusion` event for seat runs with the switch on. The event shows the recorded author provider, or that no author provider was recorded.

## What A Provider Switch Preserves

Kandev preserves the Office agent ID, task, run, task environment, worktree, instructions, and skills. The new execution profile supplies the provider CLI, account, model, mode, flags, environment, permission behavior, passthrough setting, and MCP configuration.

A provider-native session token is never reused by a different execution profile. Cross-provider fallback starts a fresh provider session and tells the new agent to inspect the durable task conversation, run state, and repository state before continuing. Provider chat history itself is not transferred.

For example, a custom CTO can normally run through a Codex GPT profile. When that route reaches its usage limit, an enabled fallback chain can launch a Claude Code Opus profile while the CTO's role, five assigned skills, instructions, task, and current worktree remain unchanged.

For a lightweight routine, provider fallback starts a fresh run-owned session for the next attempt. Delayed lifecycle events and usage from the previous provider are checked against their exact run session and cannot finish or charge the replacement attempt.
