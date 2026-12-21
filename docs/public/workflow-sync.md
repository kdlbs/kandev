---
title: "Workflow Sync"
description: "Reconcile workspace workflows from version-controlled definitions in a GitHub, GitLab, or Git repository."
---

# Workflow Sync

Workflow Sync makes a GitHub, GitLab, or Git directory the source of truth for selected workflows in one Kandev workspace. Each run reads portable workflow files, creates or reconciles sync-owned workflows, and safely removes definitions that no longer exist. Workflows created manually in the same workspace are left alone.

Saved prompts that step prompts reference by `@name` are synced separately with [Prompt Sync](prompt-sync.md); Workflow Sync warns when a synced step references a prompt that does not exist.

Choose sync when workflow changes should be reviewed and versioned in Git. Choose [Workflow Import / Export](workflow-import-export.md) for a one-time copy that remains editable in Kandev.

A workspace has at most one sync configuration, pointed at exactly one provider (GitHub, GitLab, or Git). Switching provider on an existing configuration replaces it on the next save; the following sync reconciles the workspace's workflows from scratch against the new provider's file set and applies the usual [deletion rules](#reconciliation-rules).

## Quick path

1. Put portable workflow YAML in a GitHub, GitLab, or Git repository.
2. Grant the source read access: the workspace connection for GitHub and GitLab, or a clone URL (plus an optional credential) for the generic Git provider.
3. Pick the provider, then fill in the repository (project path or clone URL), branch, and directory in **Workflows > Sync**.
4. Run a sync and review created, updated, skipped, and removed definitions.

![Workflow sync flow from repository files through fetch, per-file validation, safe reconciliation, and a result with counts and warnings.](../screenshots/workflow-sync.svg)

[Open full-size SVG diagram][workflow-sync-diagram]

[workflow-sync-diagram]: ../../docs/screenshots/workflow-sync.svg

One invalid file freezes the workflows last synced from that file, while valid files continue through reconciliation. This protects existing definitions from a bad edit.

## Prerequisites and credentials

You need a repository and a branch containing valid portable workflow files. The Kandev backend, not the browser and not a task executor, reads the repository. The repository must be inside the workspace's effective scope.

### GitHub

The workspace automation connection must have contents-read access to the configured branch, including for private repositories. Configure one automation connection under the workspace's GitHub integration:

- a personal access token;
- an exact named `gh` CLI host/login; or
- a GitHub App installation with **Contents: read** permission for the repository.

GitHub.com, Enterprise Cloud tenant hosts, and GitHub Enterprise Server are supported.
The saved sync configuration retains its repository host. Changing the workspace
connection to a different host pauses that configuration until you save a matching
repository; files already fetched from the old connection cannot overwrite workflows
after replacement.

Without a usable workspace automation connection, sync fails. Existing migrated workspaces may temporarily use **Legacy shared**, which alone consults ambient backend `gh`, `GITHUB_TOKEN`, `GH_TOKEN`, or old globally named secrets.

### GitLab

Sync always uses the workspace's already-configured GitLab connection (Settings → Workspaces → select a workspace → Integrations → GitLab), using a personal access token or the `glab` CLI against whatever host that connection points at, including a self-managed instance. Workflow Sync itself has no separate host or credential field: the project path/link you enter is never used to derive a host, only a repository path. Pasting a full URL for a self-managed instance (any hostname) still works to fill in the project path; the host portion of that link is simply ignored.

### Git

The generic Git source reads any Git host reachable from the Kandev backend over HTTPS or SSH; no workspace connection is involved. Enter the repository's clone URL: `https://`, `ssh://`, or `git@host:path`. Plain `http://` URLs, other schemes, and URLs that embed credentials are rejected at save.

For private HTTPS repositories, optionally enter a username and token. Kandev stores the pair privately for the workspace and never returns it: the dialog reports that a credential is saved instead of showing values, and saving with both fields empty removes a stored credential. SSH sources authenticate with the backend host's SSH keys, agent, and `known_hosts`; an unknown host key or a missing key fails the run with guidance instead of prompting.

Grant only the repository access that this operation needs, protect the backend environment and secret store, and do not commit a token into a workflow file.

## Configure a workspace

Open **Settings → Workspaces → select a workspace → Workflows → Workflow Sync**, then choose **GitHub**, **GitLab**, or **Git**.

1. Enter the repository. For GitHub, paste a repository link on the workspace's connected host; the field accepts an HTTPS URL with or without a scheme, a `www.github.com` URL, a `.git` suffix, or an SSH form such as `git@github.com:OWNER/REPO.git`. For GitLab, enter the project path directly (e.g. `group/project`, or a nested `group/subgroup/project`) or paste a full project link (any host, including self-managed). For Git, enter the clone URL of any host (`https://`, `ssh://`, or `git@host:path`).
2. Set **Branch** and **Directory** directly; these are their own fields, not just derived text. Pasting a `/tree/BRANCH/DIRECTORY` (GitHub) or `/-/tree/BRANCH/DIRECTORY` (GitLab) link still convenience-fills both from the link, but you can always correct either field afterward. This matters because a branch name can itself contain a slash (a common convention, e.g. `features/TICKET-123`). No link parser can always tell where the branch ends and the directory begins, so a wrong guess from a pasted link is fixed directly in these fields rather than by reshaping the link.
3. Enable **Auto-sync** if the background poller should run. Set an interval of at least 60 seconds; the default is 300 seconds.
4. Save the configuration, then select **Sync now** for the first immediate reconciliation. Saving alone does not fetch definitions.

### Stored fields and defaults

There is at most one sync configuration per workspace.

| JSON field | Requirement and default |
|------------|-------------------------|
| `provider` | `"github"`, `"gitlab"`, or `"git"`. Omitted means `"github"`. |
| `github_host` | GitHub web authority, such as `git.company.example` or `acme.ghe.com`. Omitted means `github.com` for compatibility. Must match the workspace connection. Ignored for GitLab and Git. |
| `repo_owner` | GitHub only. Required after trimming; cannot contain a slash or space. |
| `repo_name` | GitHub only. Required after trimming; cannot contain a slash or space. |
| `project_path` | GitLab only. Required; a namespace path such as `group/project` or `group/subgroup/project` (at least two segments, no empty/`.`/`..` segments, no spaces). |
| `repo_url` | Git only. Required; a credential-free clone URL (`https://`, `ssh://`, or `git@host:path`). Plain `http://`, other schemes, and embedded credentials are rejected. |
| `git_username`, `git_token` | Git only. Write-only HTTPS credential: stored privately with the configuration and never returned by the API. Send both together, or omit both to remove the saved credential. |
| `git_credential_configured` | Git only. Computed on read from the stored credential; never accepted in a request. `true` when the workspace has a stored HTTPS credential. |
| `branch` | Defaults to `main`; must be a valid Git branch name. |
| `path` | Leading and trailing slashes are removed. Empty defaults to `.kandev/workflows`; a `..` path segment is rejected. |
| `interval_seconds` | `0` defaults to `300`; valid range is `60` through `2592000` (30 days). |
| `poll_enabled` | Omitted JSON defaults to `true`; `false` allows only **Sync now**. |

`repo_owner`/`repo_name` and `project_path` are mutually exclusive; the backend rejects a request carrying both, and switching the provider in the dialog clears the other provider's fields automatically.

The status also records `last_synced_at`, `last_ok`, `last_error`, and `last_warnings`. Recovery state is reported as `consecutive_failures`, `next_attempt_at`, `last_error_class`, `poll_suspended`, and `poll_suspension_reason`. Auto-sync checks due configurations on a 60-second outer ticker and waits one full tick after backend startup. A configured interval is therefore a minimum cadence, not an exact schedule; a due sync can start roughly another minute later.

## Automatic retry and suspension

Auto-sync does not retry a failing provider on every outer poll tick. Transient failures use equal-jitter exponential backoff: the base is the larger of the configured interval and one minute, each consecutive failure doubles it, and the pre-jitter delay stops growing at one hour. A provider `Retry-After` time or exhausted primary-bucket reset can move `next_attempt_at` later, never earlier.

Kandev suspends GitHub automatic polling after a definite credential/access failure or a missing repository, branch, path, or ref. The configuration retains one actionable failure and suspension reason; later skipped ticks make no provider request and do not repeat the warning. A GitHub credential change resumes polling on the next tick. GitLab sync uses bounded circuit retries and its own error classification.

Saving the configuration clears its retry and suspension schedule. **Sync now** also bypasses the automatic schedule for one interactive recovery attempt. A successful attempt clears the failure state; another definite failure suspends polling again with the current reason.

## Definition directory

Sync reads only immediate files in the configured directory. It does not recurse. Extensions are case-insensitive: `.yml` and `.yaml` use YAML decoding, while `.json` uses JSON decoding; other files and directory entries are ignored. Paths are processed in sorted order.

Every file must use a version 1, 2, or 3 `kandev_workflow` portable envelope documented in [Workflow Import / Export](workflow-import-export.md). Version 3 carries profile options; versions 1 and 2 remain supported. A file may contain one or several workflows. The safest authoring loop is to build and test a workflow in a disposable workspace, export it, commit the export, and then configure the target workspace.

```yaml
version: 2
type: kandev_workflow
workflows:
  - name: Delivery
    steps:
      - name: Todo
        position: 0
        color: bg-slate-500
        events: {}
        is_start_step: true
        show_in_command_panel: true
        allow_manual_move: true
        complete_task_on_enter: false
        auto_advance_requires_signal: false
        cancel_triggers_turn_complete: false
      - name: Done
        position: 1
        color: bg-green-500
        events: {}
        is_start_step: false
        show_in_command_panel: true
        allow_manual_move: true
        complete_task_on_enter: true
        auto_advance_requires_signal: false
        cancel_triggers_turn_complete: false
```

Commit the file, then use **Sync now**. The status card reports created, updated, deleted, warning, or unchanged results.

## Reconciliation rules

A synced workflow is keyed by its exact repository `source_path` and exact workflow `name`. A matched workflow keeps its database ID. Within it, steps are matched by exact name and keep their IDs, so tasks remain attached when a prompt, color, event, WIP rule, profile, or position changes.

These rules matter when editing definitions:

- Renaming a step is equivalent to removing the old step and creating a new one. If the old step has tasks, Kandev skips the whole workflow update and reports a warning.
- Renaming or moving a workflow definition changes its `(source path, name)` key. Kandev creates the new workflow and treats the old one as removed. If the old workflow still has tasks, both remain and a warning explains why. The warning names the workflow ID and source path, so a same-name replacement is not confused with the retained workflow.
- A removed step is deleted only when it has no tasks. A removed workflow is deleted only when the entire workflow has no tasks.
- Duplicate step names in either the desired definition or the existing synced workflow make name matching unsafe; Kandev skips that workflow update and warns.
- A missing or ambiguous profile reference skips the affected workflow and reports a warning. Correct the source descriptor or local profiles and sync again. Other workflows continue. Version 3 can distinguish profiles by configuration options. Any version can carry an optional `profile_name`, which must match exactly and case-sensitively. Profiles that share agent, model, mode, and options, such as multiple Dynamic profiles, need `profile_name` to resolve uniquely. Omitting `profile_name` keeps the older behavior and leaves the profile name unconstrained. When a file no longer matches because a local profile was renamed, rename it back, edit the descriptor, or remove `profile_name` and sync again.
- Manual workflows are never matched, updated, or removed by sync, even when their name is identical.
- Synced workflows are read-only in normal workflow mutation paths. Edit the repository and sync again. Every run performs a full reconciliation, so it also repairs drift; the stored content hash is for status/observability, not a skip condition.

The portable format does not carry every internal or Office field. Sync reconciles the portable Kanban fields, including `complete_task_on_enter` and `cancel_triggers_turn_complete`, and preserves non-portable internal stage type. Completion is active only for the final step; a retained value on a non-final step becomes active if that step is later moved to the final position. Pending clarifications and non-user interruption/failure paths remain ineligible for cancellation completion. Do not use this facility as an Office-workflow backup.

Version 2 can also select an explicit session recipient. Use `session_target:
{kind: initial}` for the task's launch conversation. Use `session_target: {kind:
step, step_position: N}` for an earlier direct-profile step. Sync remaps the
position to the new step ID. It rejects missing, later, indirect, and inherited
sources. Fix the source file and sync again when a target becomes invalid.

### Invalid and empty sources

Parsing and validation happen per file. If one file is invalid, its error becomes a warning, workflows last synced from that exact file are frozen for that run, and valid files continue. This protects existing workflows from deletion because of one broken edit. Fix the file and sync again.

A valid fetch that returns no supported files is different: it is an empty desired set. Synced workflows with no tasks are removed; workflows with tasks remain with warnings. Pointing at the wrong but existing empty directory can therefore remove unused synced workflows.

Repository listing or file-download failures fail the run before apply. Per-workspace locking serializes sync, configuration changes, and removal, so two requests cannot interleave their changes.

> **Network security:** With authentication disabled, the HTTP API is open and can read or change sync configuration with the backend's stored credentials. Experimental authentication requires a session or personal access token, but does not replace TLS. Keep the backend on loopback or behind an authenticated, origin-protected TLS proxy before exposing it.

<details>
<summary>HTTP API, reconciliation, and cleanup details</summary>

## HTTP API

The settings UI uses these backend routes. All require a `workspace_id` query parameter.

| Method | Route | Success behavior |
|--------|-------|------------------|
| `GET` | `/api/v1/workflow-sync/config?workspace_id=ID` | `200` with the configuration, or `204 No Content` when absent. |
| `POST` | `/api/v1/workflow-sync/config?workspace_id=ID` | Validate/upsert the JSON configuration and return it. Does not sync. |
| `DELETE` | `/api/v1/workflow-sync/config?workspace_id=ID` | Release synced workflows to manual ownership, delete the configuration, and return `{"deleted":true}`. |
| `POST` | `/api/v1/workflow-sync/sync?workspace_id=ID` | Run immediately and return the current `config` plus `result` or `error`. A rate failure also returns `error_code` and `rate_limit`. |

Example (GitHub):

```bash
curl -fsS -X POST \
  -H 'Content-Type: application/json' \
  -d '{
    "provider": "github",
    "repo_owner": "acme",
    "repo_name": "engineering",
    "branch": "main",
    "path": ".kandev/workflows",
    "interval_seconds": 300,
    "poll_enabled": true
  }' \
  'http://localhost:38429/api/v1/workflow-sync/config?workspace_id=WORKSPACE_ID'

curl -fsS -X POST \
  'http://localhost:38429/api/v1/workflow-sync/sync?workspace_id=WORKSPACE_ID'
```

Example (GitLab):

```bash
curl -fsS -X POST \
  -H 'Content-Type: application/json' \
  -d '{
    "provider": "gitlab",
    "project_path": "acme/engineering",
    "branch": "main",
    "path": ".kandev/workflows",
    "interval_seconds": 300,
    "poll_enabled": true
  }' \
  'http://localhost:38429/api/v1/workflow-sync/config?workspace_id=WORKSPACE_ID'
```

Example (Git, private HTTPS repository):

```bash
curl -fsS -X POST \
  -H 'Content-Type: application/json' \
  -d '{
    "provider": "git",
    "repo_url": "https://git.example.com/acme/engineering.git",
    "git_username": "sync-bot",
    "git_token": "GLPAT-OR-SIMILAR",
    "branch": "main",
    "path": ".kandev/workflows",
    "interval_seconds": 300,
    "poll_enabled": true
  }' \
  'http://localhost:38429/api/v1/workflow-sync/config?workspace_id=WORKSPACE_ID'
```

Except for “not configured,” a completed force-sync request returns HTTP `200` even when the response contains an `error`; inspect the JSON and `config.last_ok`, not only the HTTP status. A force sync without a configuration returns `404`.

A GitHub rate failure sets `error_code` to `github_rate_limited`. Its
`rate_limit` object contains `kind`, `resource`, `retry_at`,
`retry_after_seconds`, and `source`. These details belong to the failed sync
operation; successful syncs omit them. There is no separate MCP tool for reading
the coordinator's cached quota or admission state.

## Stop syncing and clean up

Choose **Remove sync** to stop polling. Kandev first clears sync ownership from all synced workflows in the workspace, making them normal editable workflows, and then removes the configuration. It does not delete those workflows. If releasing any workflow fails, removal fails and the configuration remains so the operation can be retried.

Deleting an individual repository definition has the different reconciliation behavior described above. Move or archive tasks first when you intend the corresponding synced step or workflow to disappear.

### Resolve blocking tasks

When a removed workflow still has tasks, its warning lists each task that blocks deletion. Archived tasks, ephemeral tasks, and tasks created by automation do not block deletion and do not appear in the list.

Each row has two actions:

- **Move** opens the normal Change workflow form. Select another workflow and step in the same workspace. **Move without starting the agent** is selected by default, so the task lands in the destination without a new session or turn. Clear the option when you want the destination step to start normally.
- **Archive** uses the normal archive confirmation and permissions. Cancelling leaves the task unchanged.

After an action succeeds, the warning refreshes. When no blocking tasks remain, the warning shows **No blocking tasks left**. Before you choose **Sync now**, note that deletion also archives automation-created tasks that the list does not show and cancels their active runs. Choose **Sync now** to run the normal sync, which deletes the old workflow and clears the warning. Actions never delete a workflow by themselves.

</details>

## Troubleshooting

- **Authentication error (GitHub):** run `gh auth status --hostname github.com` in the backend environment or configure one of the token sources above. Confirm that identity can read the repository and branch.
- **Authentication error (GitLab):** check the workspace's GitLab connection status under Integrations; Workflow Sync has no credentials of its own and fails if that connection isn't authenticated.
- **Directory or branch not found:** verify the resolved owner/repository (or project path), branch, and directory shown in the dialog. A branch name containing `/` (e.g. `features/TICKET-123`) is a common cause; set it directly in the Branch field rather than relying on a pasted link to split it correctly.
- **GitLab project path looks right but sync still 404s:** confirm the path doesn't have a trailing `.git` and matches the project's exact namespace path (visible in the GitLab UI or via its clone URL).
- **Nothing happens after Save:** save stores only the configuration. Use **Sync now** or wait until both the configured interval and the poller's next 60-second check have elapsed.
- **Completed with warnings:** read every warning. Invalid files freeze their previous workflows; tasks in removed steps or workflows block deletion; duplicate step names block safe matching; an `@name` that is not a saved prompt is reported per workflow. Removed-workflow warnings list the live blocking tasks and offer Move and Archive actions.
- **Unexpected duplicate after rename:** restore the original `(file path, workflow name)`, or move/archive tasks from the old workflow before deleting it.
- **Changes appear to revert:** a synced workflow is repository-owned. Commit the change to its source file; the next reconciliation repairs local drift.
- **Rate limits or intermittent network failures:** inspect `last_error_class` and `next_attempt_at` before retrying. Lengthen `interval_seconds` when the normal cadence is too aggressive, or use **Sync now** for one interactive recovery attempt.
- **GitHub shows full core quota but real calls still fail with 403:** a healthy `GET /rate_limit` result does not rule out a secondary throttle. Kandev keeps primary quota observations separate from a secondary refusal and waits until its locally enforced `retry_at`, unless an accepted GitHub response clears that estimate earlier.

Related guides: [Prompt Sync](prompt-sync.md), [Workflow Tips](workflow-tips.md), [Workflow Import / Export](workflow-import-export.md), [Configuration](configuration.md), and [Operations](operations.md).
