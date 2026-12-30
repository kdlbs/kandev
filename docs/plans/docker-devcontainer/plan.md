---
created: 2026-12-26
status: implemented
requirements:
  - REQ-EXECUTORS-DEVCONTAINER-001
  - REQ-EXECUTORS-DEVCONTAINER-002
  - REQ-EXECUTORS-DEVCONTAINER-003
system_design:
  - ../../specs/executors/system-design/docker-devcontainer.md
legacy_specs: []
---

# Implementation Plan: Repository Development Container

## Overview

Let a Local Docker or Remote Docker profile build the task container from the
repository's `devcontainer.json`. The design was discussed in
[#3873](https://github.com/kdlbs/kandev/issues/3873).

## Work orders

- [x] [01: Build and use the image](task-01-devcontainer-image.md)

One work order covers backend and editor, because neither is useful alone.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1, 001.6 | `TestApplyDevcontainer`, `TestEnsureImageReportsFailedBuild` |
| 001.2, 001.3 | `TestApplyDevcontainer`, `config_executor_devcontainer_test.go`, `executor_state_test.go` |
| 001.4 | `TestSourceUsesBaseBranchOnly`, `TestBuildContextComesFromBaseBranch`, `TestBuildContextHasEveryTrackedFile` |
| 001.5 | `TestSetupScript` |
| 001.7 | `TestApplyDevcontainerRefreshesTheClone`, `TestFetchFindsWhatTheCloneDoesNotKnow`, `TestResolveTaskRepoInfoRefreshesManagedCloneWithoutPull` |
| 001.8 | `TestApplyDevcontainerUsesTheTargetOfAForkPullRequest`, `TestResumeKeepsTheTargetOfAForkPullRequest` |
| 001.9 | `executor_devcontainer_admin_test.go`, `devcontainer-card.test.tsx` |
| 002.1, 002.2, 002.3 | `TestParse`, `TestParseRefuses` |
| 003.1, 003.2 | `TestEnsureImageBuildsOncePerContent` |
| 003.3 | `TestEnsureImageRebuildsOncePerRequest`, `TestPullImageReportsFailureFromTheOutput` |
| 003.4 | `serialize-executor-config.test.ts`, `use-devcontainer-form-state.test.tsx` |

All criteria carry the prefix `AC-EXECUTORS-DEVCONTAINER-`.

## E2E tests

| Flow | Project and file | Criteria |
| --- | --- | --- |
| Configure the option and request a rebuild | `chromium`, `settings/devcontainer-profile.spec.ts` | 001.2, 003.4 |
| The same on a phone | `mobile-chrome`, `settings/mobile-devcontainer-profile.spec.ts` | 001.2, 003.4 |
| Launch tasks on the local daemon | `containers`, `docker/docker-devcontainer.spec.ts` | 001.1, 001.5, 001.7, 002.1, 003.1, 003.3 |
| Launch tasks on a remote daemon | `containers`, `remote-docker/remote-docker-devcontainer.spec.ts` | 001.1, 001.5, 001.7, 002.1, 003.1, 003.3 |

## Risks

- A repository file influences what the Docker daemon builds. The base commit,
  the property policy and the operator-only option limit this.
- Setup commands can execute code of the checked-out branch. The public
  documentation states this limit.

## ASCII UI preview

**UI-01: Development container card**, Docker profile editor, option on. It
replaces the Docker image card, which returns when the option is off.

```text
+--------------------------------------------------------------+
| Use the repository's development container             [ on ] |
| Build the task container from the repository's ...           |
|                                                              |
| (i) The configuration is read from the task's base branch... |
| [ Rebuild image ]  Ignores the build cache and pulls ...     |
+--------------------------------------------------------------+
```

On a phone the hint moves below the button. The button is missing while a new
profile is created.
