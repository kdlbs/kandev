---
status: current
system: ci
requirements:
  - REQ-CI-WALKTHROUGH-RECOVERY-001
---

# Walkthrough generation recovery

## Purpose and boundaries

Keep recovery outside the failed runner. Preserve the [walkthrough supervisor](../../ui/system-design/pr-walkthrough.md),
the [model decision](../../../decisions/2026-10-28-pr-walkthrough-model-fallback.md)
and existing trust gates. CI controls which attempts are eligible. Free-model
eligibility and fallback behavior remain owned by the
[walkthrough model contract](../../ui/system-design/pr-walkthrough.md#model-discovery-and-fallback).

## Requirement mapping

| Requirement | Design |
| --- | --- |
| REQ-CI-WALKTHROUGH-RECOVERY-001 | [Interrupted generation](#interrupted-generation) |

## Interrupted generation

Add a default-branch workflow listening for completed PR Walkthrough runs.
Serialize by source run ID without cancelling active recovery. Use a pinned
checkout of only the recovery workflow SHA with credentials persistence off.
Give its trusted helper actions write, contents read and pull requests read.
Never load PR code, artifacts, caches, logs or event strings as commands.

1. Require the exact repository and workflow path, pull_request_target event,
   completed failure, attempt one and enabled flag. Read the source run and
   attempt jobs from GitHub using numeric IDs and the fixed repository.
   Require one failed pr-walkthrough-generate job with successful setup through
   installation, skipped Verify live eligibility on rerun, cancelled Run OpenCode
   walkthrough and skipped staging, upload and reporting. The cancelled step
   pattern matches [the incident](https://github.com/kdlbs/kandev/actions/runs/49658838758/job/152951595587);
   the skipped live step rejects older workflow versions that cannot repeat
   live eligibility checks on rerun. The signature indicates interruption
   without proving its cause.
2. Require one linked PR and matching original and live head SHA and repository.
   Use the run association when present; when run metadata omits it, resolve
   the exact head SHA through the commit pull-request association endpoint and
   accept only one matching linked PR. If that endpoint returns an empty list
   for a fork, query pull requests on the base repository across all states.
   Filter by the source run's head owner and ref, then require one result.
   Verify its base repository, head repository name and ID, head SHA, and head
   ref before using the PR number. Apply the same resolution to newer runs
   whose head SHA and head repository match the source, then inspect their
   generation jobs. Reject missing, ambiguous, malformed or mismatched
   associations and stale authorization. Never infer identity from branch
   names. Recheck open, non-draft status and current same-repository or approved
   fork eligibility using the existing case-insensitive label and allowlist
   policy. Skip superseded work only for a newer eligible run whose generation
   job was not skipped; unrelated label runs do not block recovery. Refresh
   attempt, source head and repository, and PR identity immediately before
   dispatch; re-resolve omitted associations and reject changed, ambiguous, or
   mismatched identities.
3. Issue a single [job rerun](https://docs.github.com/en/rest/actions/workflow-runs#re-run-a-job-from-a-workflow-run)
   for the verified job ID. GitHub reruns its dependents. Retain the original
   generation budget per job, receipt checks, publication and live-head link
   gates. A rerun uses the original event, so repeat live eligibility checks
   inside retried generation before sending context. Never grant the generator
   actions write. No second automatic retry, including after a lost response.

## Failure and recovery

Keep GitHub run attempts as the only durable retry state. Summarize run ID,
attempt, dispatch or skip reason and API failure without payloads or secrets.
Fail closed on API errors. Serialization and live reads reduce races with
manual reruns but cannot make GitHub reads and writes atomic. A failed
infrastructure run may stay red. Preserve advisory handling for completed
model failures. Never mask validation or publication failures.
