---
status: current
system: platform
requirements:
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003
  - REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004
created: 2026-09-06
owners:
  - kandev
---

# External CI Runner Capacity System Design

## Purpose and boundaries

This design adds provider-neutral runner tiers to the normal Linux CI
workflows. Two repository variables store the approved Linux x64 labels. One
burst-mode variable activates those labels when GitHub-hosted capacity is full.
An optional percentage variable lets operators run a deterministic fraction of
eligible jobs on the external fleet during a pilot.

The tier labels remain configured while burst mode is inactive. An operator
can therefore activate or deactivate paid capacity with one variable change.
The operator can also change an instance type without a workflow edit.

The design changes only runner placement. The duration-aware planner, shard
manifests, build artifacts, reports, required gates, and workflow permissions
remain authoritative. Host-Docker, Kind, compatibility, image-resolution,
desktop, service, Windows, E2E reporting, release and deployment jobs remain hosted.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-001` | [Runner-selection contract](#runner-selection-contract), [Job placement](#job-placement), [Failure and recovery](#failure-and-recovery) |
| `REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-002` | [Security and trust boundary](#security-and-trust-boundary), [Rollout and observability](#rollout-and-observability) |
| `REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-003` | [Percentage allocation](#percentage-allocation), [Workflow integration](#workflow-integration), [Failure and recovery](#failure-and-recovery) |
| `REQ-PLATFORM-EXTERNAL-E2E-RUNNER-CAPACITY-004` | [Burst prerequisites](#burst-prerequisites), [Job placement](#job-placement), [Security](#security-and-trust-boundary) |

## Runner-selection contract

The repository stores these Actions variables:

| Variable | Purpose | Initial Ubicloud value |
| --- | --- | --- |
| `KANDEV_CI_EXTERNAL_ENABLED` | Activates configured external tiers only when its value is `true`. | Unset or `false` |
| `KANDEV_CI_EXTERNAL_PERCENT` | Selects the percentage of eligible job instances assigned to external capacity when burst mode is active. | Unset or `0` |
| `KANDEV_CI_RUNNER_LIGHT` | Selects capacity for change detection and eligible gates. | `ubicloud-standard-2-ubuntu-2404` |
| `KANDEV_CI_RUNNER_STANDARD` | Selects capacity for E2E build and eligible test and static jobs. | `ubicloud-standard-4-ubuntu-2404` |

The workflow consumes the planner's resolved light-tier value with this
`runs-on` expression:

```yaml
runs-on: ${{ fromJSON(needs.changes.outputs.plan).test_runner }}
```

The planner returns the configured external label or `ubuntu-latest`, never an
expression fragment. Matrix jobs read their matrix from the same JSON plan and
use `runs-on: ${{ matrix.runner }}`. GitHub evaluates the value before it
dispatches the job.

Percentage rollout cannot be implemented safely with a direct `runs-on`
expression. GitHub expressions provide comparisons and boolean operators but no
random or modulo operator. The `changes` job therefore computes assignments before
eligible jobs start and exposes one JSON plan through a job output. Downstream
jobs consume that plan with `needs` and `fromJSON`.

If burst mode is active, the expression selects the complete label for that
tier. An empty tier label uses `ubuntu-latest`. A non-empty invalid label stays
visible as a queued or failed job.

Use the configuration captured when the workflow queues. For recovery set
the switch to `false` and start a fresh run. Queued runs may retain earlier
values even when change detection starts later.

The workflow does not parse provider names or instance sizes. It also does not
mix instance types inside one shard cohort. Comparable runner capacity keeps
the duration-aware timing profile useful across normal shards.

## Percentage allocation

The generic planner `.github/scripts/runner-plan.py` runs in change detection.
It receives the workflow identifier, run identifier,

workflow-owned JSON family descriptors, burst switch, percentage, and tier
labels. It contains no workflow or job-family catalog. It validates the
percentage and emits one JSON assignment plan plus a visible warning when the
percentage is invalid.

The planner applies these rules:

1. Any burst value other than `true`, or a percentage of `0`, assigns every
   sampled instance to `ubuntu-latest`.
2. A percentage of `100` assigns every eligible instance with a non-empty tier
   label to that tier. Empty tier labels still use `ubuntu-latest`.
3. For a matrix family with `N` instances, it hashes the workflow, job family,
   run identifier, and matrix key, sorts the keys, and assigns exactly
   `floor(N * percentage / 100)` instances to the external tier.
4. For a singleton family, it hashes the workflow, job-family key, and run
   identifier into a stable bucket. A rerun keeps the same allocation, and
   different workflow runs approach the configured percentage.
5. A missing percentage is treated as `0`. A non-integer or out-of-range
   percentage assigns all instances to `ubuntu-latest` and emits a planner
   warning. It never emits an unvalidated external label for invalid input.

Each job family is allocated independently. At 50 percent, the twenty-eight E2E
shards receive fourteen external assignments. Four Go and three repository
shards receive two and one respectively. Static checks use a singleton bucket.
The planner does not promise an exact percentage of

total compute across workflows with different family sizes.

## Burst prerequisites

GitHub evaluates `changes.runs-on` before checkout. Use the existing switch
and light label directly on all three change detectors. Use the same rule
with the standard label on E2E `build`, retaining its selection condition.
These four prerequisites bypass singleton sampling for a positive burst.

Require the enabled switch, a canonical positive integer percentage through
100 and a nonempty tier label. Otherwise use `ubuntu-latest`. Test membership
against a constant list of decimal strings. Avoid loose numeric coercion
of fractions and exponents or parsing untrusted variable text as JSON.
Use the same predicate across workflows. Document GitHub's case-insensitive
switch comparison for direct selection. Use lowercase `true` and unpadded
decimal values for consistent behavior with the existing Python planner,
which checks exact case and accepts padded integers.

## Workflow integration

Reuse the existing checkout and planner in each change detector. In the
backend family JSON retain `test` and add standard `static_checks`,
`test_shards` and `repository_tests`. Preserve the four (shard, index) pairs
(1,0) through (4,3) and repository shard numbers 1 through 3. Consume
`static_checks_runner`, `test_shards_matrix` and `repository_tests_matrix`
from `fromJSON(needs.changes.outputs.plan)`. Both matrices use
`matrix.runner` and keep fail-fast disabled. Preserve previous family keys.

The planner steps use the reusable composite action at
`.github/actions/plan-external-runners/action.yml`. The action owns the
validated environment wiring and `runner-plan.py` invocation, while each
workflow owns the family JSON and exposes one `plan` job output. This keeps the
job contract explicit without copying planner logic or teaching Python about
workflow-specific families.

The JSON plan contains only resolved runner labels and matrix data declared by
the workflow. Protected jobs keep explicit hosted labels and do not
consume planner output. Contract tests assert the output wiring and the
protected-job boundary.

The E2E report job also owns `E2E Tests Passed`; there is no separate E2E gate
allocation. Backend and frontend gates use a hosted fallback only if allocation
produced no output, then fail on the unsuccessful bootstrap result. An invalid
non-empty configured runner label still remains visible.

## Job placement

| Job | Runner selection | Rationale |
| --- | --- | --- |
| All three `changes` jobs | Light during a positive burst | Each job produces its own plan. |
| E2E `build` | Standard during a positive burst | Releases the browser matrix. |
| E2E `helper_compile`, `e2e-report` | `ubuntu-latest` | Outside the expanded set. |
| `e2e` | Standard by percentage | Twenty-eight regular browser shards. |
| Backend `static_checks`, `test_shards`, `repository_tests` | Standard by percentage | Independent Linux workloads with no service containers. |
| Backend SDK jobs and `test_ambient_env` | `ubuntu-latest` | Preserve host and environment assumptions. |
| `Backend test` gate | Light tier with GitHub fallback | The aggregate gate is short and has no checkout or service dependency. |
| `frontend-gate` | Light tier with GitHub fallback | The aggregate gate remains short and queue-sensitive. |
| `Frontend frontend`, `frontend_tests` | Standard tier with GitHub fallback | Static verification and two unit-test shards retain the eligible frontend boundary. |
| `Architecture lint`, action-pinning, harness-lint | `ubuntu-latest` | Their checkout action receives the short-lived job token. |
| `playwright_image` | `ubuntu-latest` | Retains the reviewed host-Docker and GHCR metadata path during the pilot. |
| `e2e-containers` | `ubuntu-latest` | Requires direct host Docker and creates Kind resources. |
| `e2e-kubernetes-compatibility` | `ubuntu-latest` | Requires direct host Docker and pinned Kind clusters. |
| `desktop-e2e` | `ubuntu-latest` | Retains the dedicated desktop container and toolchain boundary during the pilot. |
| Backend `postgres-boot`, Windows, and service jobs | Original hosted OS | Preserve host-service, operating-system, and credential boundaries. |

The runner expression does not alter `needs`, `if`, the matrix, the container
image, the environment, the timeout, or artifacts. The gate keeps
`if: always()` and its current result rules.

## Workflow contract coverage

The E2E, backend, and frontend workflow contract tests own the executable
placement contract. Dedicated checks verify that architecture-lint,
action-pinning, and harness-lint do not create planner jobs. They also verify
that every protected CI job uses its original hosted label without the burst,
percentage, or tier variables.

The contract test also protects the provider-neutral behavior: it asserts the
variable names and GitHub fallback, not the Ubicloud labels. Provider
installation and live variable values remain operator-owned external state.

## Security and trust boundary

An external runner executes pull-request and merge-group code. It receives the
short-lived job token, source, artifacts, and logs for its job. Provider
isolation does not make the provider part of GitHub's hosted trust boundary.

Limit new placements to the named prerequisites and Linux backend families.
Retain `contents: read`, `packages: read` and the existing E2E-only
`actions: read`. Keep `persist-credentials: false`. The build uses
`github.token` to read timing history and fetch artifacts. Treat the provider
as trusted for those reads, plan outputs, cache contents, generated binaries
and uploaded evidence. Preserve cache writer conditions and branch isolation.
No new secrets, write grants or privileged triggers are allowed.

The initial Ubicloud installation uses clean ephemeral x64 VMs and just-in-time
runner registration. Keep the default branch protection if the Ubicloud
transparent cache is enabled. Do not replace the pinned `actions/cache`
references during this rollout.

Jobs triggered by `pull_request_target`, jobs with production or deployment
credentials, unlisted checkout paths, E2E reporting, releases,
publishing, signing, and Windows builds are not eligible for burst mode.
Future container jobs can use a heavy tier only after a separate host-
dependency, performance, and security review.

Ubicloud Premium Runners remain disabled. Ubicloud controls Premium Runners at
the account level, so that setting cannot provide job-level tier selection.

## Failure and recovery

| Condition | Required behavior |
| --- | --- |
| Burst mode is absent, empty, or not `true` | GitHub dispatches every eligible job to `ubuntu-latest`. |
| Burst mode selects the job and its tier has an approved label | GitHub dispatches new jobs in that class to the configured fleet. |
| Burst mode is `true` and the tier label is empty | GitHub dispatches that job class to `ubuntu-latest`. |
| A non-empty tier label is unavailable or invalid | The job remains visibly queued or fails. No unreviewed fallback runs. |
| External provider has an incident | Set burst mode to `false` and rerun. GitHub does not migrate queued or active jobs. |
| External image differs from the GitHub image | The repository container images own most toolchains. The pilot must verify the host-only change-detection and gate behavior. |
| External cache is cold | Existing dependency and artifact paths continue to work. Cache state can affect duration but not correctness. |

## Rollout and observability

1. Merge the workflow while `KANDEV_CI_EXTERNAL_ENABLED` is absent or `false`.
2. Install the Ubicloud GitHub App only for the Kandev repository.
3. Keep transparent-cache branch protection enabled.
4. Disable Premium Runners in the Ubicloud account.
5. Configure `KANDEV_CI_RUNNER_LIGHT` as
   `ubicloud-standard-2-ubuntu-2404`.
6. Configure `KANDEV_CI_RUNNER_STANDARD` as
   `ubicloud-standard-4-ubuntu-2404`.
7. Set the percentage (e.g. `50`). When the GitHub queue is full, set `KANDEV_CI_EXTERNAL_ENABLED` to `true`.
8. Observe at least three representative pull-request or merge-group runs.
   Record runner labels, queue delay, build duration, shard tail, report/gate
   delay, cancellations, retries, infrastructure failures, and cache behavior.
9. After the queue recovers, set `KANDEV_CI_EXTERNAL_ENABLED` to `false`.
10. If the pilot shows a regression, disable burst mode and start a new run.

Keep the two tier labels configured between bursts. Change the standard-tier
label to `ubicloud-standard-8-ubuntu-2404` only after CPU or memory evidence.

The existing timing diagnostics separate queue delay from setup and test
execution. The pilot succeeds when runner wait decreases without a higher job
failure, cancellation, retry, cache-verification, or artifact-transfer rate.
GitHub merge-group ordering remains an independent source of serialization and
is not attributed to runner capacity.

## Related decisions

- [Start Linux verification on burst capacity](../../../decisions/2026-12-19-ci-burst-prerequisites.md)
- [Opt in selected Linux CI jobs to external runners](../../../decisions/2026-09-06-opt-in-external-e2e-runners.md)
- [Duration-aware E2E sharding uses rolling `main` timings](../../../decisions/2026-08-10-duration-aware-e2e-sharding.md)
- [Cache host-runner E2E browser provisioning](../../../decisions/2026-08-30-e2e-browser-cache.md)
