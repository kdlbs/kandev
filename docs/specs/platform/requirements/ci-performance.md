---
status: draft
system: platform
created: 2026-09-12
owners:
  - kandev
---

# CI performance requirements

## Overview

Maintainers need bounded review execution and shorter CI feedback without lost test coverage.
Platform owns these shared operational guarantees across repository workflows.
The CI automation system retains ownership of contributor authorization and approval rules.
The existing external-runner contract retains ownership of fleet selection and trust boundaries.

## Terminology

- **Execution:** The interval from a job start to its completion.
- **Queue delay:** The interval from job creation to job start.
- **Workflow elapsed time:** The interval from workflow creation to completion, including approval and dependency waits.
- **Comparable runs:** Runs with the same source snapshot, test selection, runner class, toolchain, and recorded cache state.

## Requirements

### REQ-PLATFORM-CI-PERFORMANCE-001: Bounded Claude execution

**Intent:** Stop stalled review jobs without changing contributor approval rules.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-001.1:** Each automatic or comment-triggered Claude job shall have a 30-minute execution budget. GitHub shall cancel jobs that exceed that budget.
- **AC-PLATFORM-CI-PERFORMANCE-001.2:** A timeout shall not count as a successful review. Existing authorization, trigger, credential, and runner boundaries shall remain unchanged.

### REQ-PLATFORM-CI-PERFORMANCE-002: Reusable dependency caches

**Intent:** Reuse compatible dependencies without making test results depend on cache availability.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-002.1:** A successful frontend dependency installation shall support cache reuse by a later compatible run. Evidence shall show an actual save and restore.
- **AC-PLATFORM-CI-PERFORMANCE-002.2:** A missing or unavailable cache shall permit a complete dependency installation. Dependency resolution shall continue to enforce the lockfile.
- **AC-PLATFORM-CI-PERFORMANCE-002.3:** Each E2E execution environment shall support compatible dependency reuse. Cache errors shall not skip installation or conceal dependency errors.

### REQ-PLATFORM-CI-PERFORMANCE-003: Complete verification with less overhead

**Intent:** Reduce repeated test setup and shorten feedback without weakening verification.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-003.1:** Optimized frontend verification shall retain every selected test file and test case exactly once across its test partitions.
- **AC-PLATFORM-CI-PERFORMANCE-003.2:** Browser, multilingual, and production-environment regression tests shall retain their existing behavior. Test files shall retain isolated state.
- **AC-PLATFORM-CI-PERFORMANCE-003.3:** Required frontend verification shall fail when any selected partition or mandatory check fails or is cancelled. Deliberate change-based skips shall remain valid.
- **AC-PLATFORM-CI-PERFORMANCE-003.4:** Partitioned Windows process verification shall retain every runnable native test, fuzz seed corpus, example, and nested subtest in the existing package selection exactly once, with race detection and the existing per-command and job budgets preserved.
- **AC-PLATFORM-CI-PERFORMANCE-003.5:** Windows process verification shall fail when native enumeration, complete disjoint selection, any selected command, or completion evidence fails. A failed or cancelled cohort shall block the existing required backend gate; other started cohorts shall still be joined. Existing independent native Windows checks shall remain required.
- **AC-PLATFORM-CI-PERFORMANCE-003.6:** Both existing frontend partitions shall use the same duration evidence. Missing or unusable evidence shall produce a complete deterministic fallback.
- **AC-PLATFORM-CI-PERFORMANCE-003.7:** Current discovery shall retain new and changed tests. Historical durations shall never authorize a test omission or substitute for current completion evidence.
- **AC-PLATFORM-CI-PERFORMANCE-003.8:** A managed E2E run whose complete selection excludes a specialized fixture shall skip compiling and requiring that fixture. Mixed, full or ambiguous selections shall retain every potentially needed fixture. A missing or stale required fixture shall fail before its tests run. Test selection, isolation and shard coverage shall remain unchanged.

### REQ-PLATFORM-CI-PERFORMANCE-004: Attributable performance evidence

**Intent:** Distinguish useful optimization from queue variation or reduced coverage.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-004.1:** Performance reports shall distinguish job execution, queue delay, and workflow elapsed time. Missing job evidence shall appear as unknown execution.
- **AC-PLATFORM-CI-PERFORMANCE-004.2:** Optimization comparisons shall identify source, attempts, runner class, cache state, test counts, failures, retries, and sample size.
- **AC-PLATFORM-CI-PERFORMANCE-004.3:** Runner-capacity assessments shall preserve the existing eligible-job boundary. They shall report cost assumptions and rollback conditions before activation.
- **AC-PLATFORM-CI-PERFORMANCE-004.4:** Reports shall distinguish dependency waits from delays after prerequisites finish. Attribution to capacity saturation shall require concurrent-job evidence.

### REQ-PLATFORM-CI-PERFORMANCE-005: Efficient verification within shared capacity

**Intent:** Reduce runner occupancy and scheduling stages within the existing fleet.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-005.1:** Each optimization comparison shall report total runner-minutes, execution critical path, scheduling delay, and workflow elapsed time separately. Failed and cancelled attempts shall remain visible.
- **AC-PLATFORM-CI-PERFORMANCE-005.2:** Frontend setup changes shall preserve the complete test identity multiset, outcomes, isolation, and environment guards. Their adoption shall require lower median execution and runner-minutes across three comparable samples.
- **AC-PLATFORM-CI-PERFORMANCE-005.3:** Additional frontend partitions shall reduce median execution critical path by at least 30%. Their runner-minute increase shall not exceed 10% against the optimized unsharded baseline. Representative loaded feedback shall not regress.
- **AC-PLATFORM-CI-PERFORMANCE-005.4:** Consolidated workflow stages shall preserve required check names and fail on mandatory failures, cancellations, missing evidence, or failed change detection. Deliberate irrelevant-change skips shall still conclude successfully.
- **AC-PLATFORM-CI-PERFORMANCE-005.5:** Performance acceptance shall use the existing runner capacity. More capacity, fewer assertions, disabled isolation, and increased retries shall not count as execution-efficiency improvements.
- **AC-PLATFORM-CI-PERFORMANCE-005.6:** Fixed-job optimizations shall preserve matrix sizes, runner placement, permissions, and the shared 60-job capacity constraint. Waiting time shall remain a separate measure.
- **AC-PLATFORM-CI-PERFORMANCE-005.7:** Rebalancing existing partitions shall reduce median execution critical path without increasing median runner-minutes across three comparable pairs. Reports shall retain loaded feedback observations.

### REQ-PLATFORM-CI-PERFORMANCE-006: Conservative selection for test-only pull requests

**Intent:** Avoid application E2E work when a pull request changes only inputs that cannot affect the application build or E2E execution.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-006.1:** A pull request containing only verified application-independent unit-test changes shall run the affected unit and static checks. It shall omit application E2E execution.
- **AC-PLATFORM-CI-PERFORMANCE-006.2:** Runtime, shared dependency, build, E2E fixture, E2E specification, workflow, ambiguous, or mixed changes shall retain the existing applicable verification. Missing comparison evidence shall select full verification.
- **AC-PLATFORM-CI-PERFORMANCE-006.3:** Change classification shall cover additions, modifications, deletions, and both sides of renames. An unrecognized path shall never prove that a change is test-only.
- **AC-PLATFORM-CI-PERFORMANCE-006.4:** Required E2E checks shall report the deliberate skip and its reason. Main-branch, merge-group, and manual verification shall retain their existing selection policy.

### REQ-PLATFORM-CI-PERFORMANCE-007: Fifteen-minute complete CI

**Intent:** Shorten the time to complete all application verification, rather than only one test step.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-007.1:** Acceptance shall record three complete successful hosted workflow sets with at most 900 seconds from the earliest backend/frontend/E2E workflow creation to the latest completion. Report every sample and intervening failed, cancelled, or partial attempt. This is a measured delivery target, not a guarantee against future runner queues.
- **AC-PLATFORM-CI-PERFORMANCE-007.2:** Every selected backend, PostgreSQL 16/18, native Windows, frontend, normal/container E2E, desktop and Kubernetes compatibility check shall remain required. Partitions shall preserve selected identities, assertions, platform coverage, race checks, isolation, retries and failure propagation.
- **AC-PLATFORM-CI-PERFORMANCE-007.3:** Evidence shall distinguish full-workflow elapsed time, execution, waiting and runner-minutes. Baseline/candidate comparisons shall identify source and selection differences; path-filtered or cancelled runs shall never establish achievement.
- **AC-PLATFORM-CI-PERFORMANCE-007.4:** Candidates may redistribute work across existing hosted jobs after measuring setup costs and available capacity. Paid capacity activation and trust-boundary expansion remain separate operator decisions. Reject coverage loss and loaded feedback regression; report any occupancy increase explicitly.

### REQ-PLATFORM-CI-PERFORMANCE-008: Reusable compilation caches

**Intent:** Reuse compatible compilation work while every required command still validates the current source.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-008.1:** Compilation reuse shall support refresh after source changes without a dependency change. Reuse shall retain compiler, platform, and build-environment compatibility.
- **AC-PLATFORM-CI-PERFORMANCE-008.2:** Missing, incompatible, unavailable, or unreadable caches shall leave required build and verification commands operational. Cache results shall never replace their exits.
- **AC-PLATFORM-CI-PERFORMANCE-008.3:** Cache publication shall retain branch access boundaries and have an explicit owner per shared snapshot. Evidence shall include publication and restoration costs.

### REQ-PLATFORM-CI-PERFORMANCE-009: Native web lint coverage

**Intent:** Reduce web lint execution while contributors retain the existing source checks.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-009.1:** Full web lint shall cover every previously eligible source file. Selected-file checks shall retain their requested scope.
- **AC-PLATFORM-CI-PERFORMANCE-009.2:** Existing rule severities, exclusions, inline suppressions, and zero-warning behavior shall remain effective. Native and plugin rules shall detect their invalid fixtures.
- **AC-PLATFORM-CI-PERFORMANCE-009.3:** Localization, task navigation, E2E wait, Query ownership, and query-key guards shall retain their supported syntax and scoped behavior.
- **AC-PLATFORM-CI-PERFORMANCE-009.4:** Migration fixes shall preserve rendered text, callback assertions, helper requests, and effective page selectors. Broader exemptions and disabled rules shall not resolve compatibility findings.
- **AC-PLATFORM-CI-PERFORMANCE-009.5:** Missing plugins, invalid configuration, parser errors, and unsuccessful required checks shall fail verification. A different linter shall not provide an automatic success fallback.

### REQ-PLATFORM-CI-PERFORMANCE-010: Fast native type verification

**Intent:** Reduce typecheck execution without concealing type errors or changing application behavior.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-010.1:** Native type verification shall cover the complete configured project and retain strictness, library-check policy, generation checks, and no-emission behavior.
- **AC-PLATFORM-CI-PERFORMANCE-010.2:** The selected fast compiler shall match its pinned reference on the current project and the migration regression corpus. Missing diagnostics shall block adoption.
- **AC-PLATFORM-CI-PERFORMANCE-010.3:** Compatibility fixes shall preserve terminal frame bytes and runtime behavior. Test doubles shall implement their required interfaces without weaker assertions or broad type escapes.
- **AC-PLATFORM-CI-PERFORMANCE-010.4:** Existing consumers of the TypeScript JavaScript API shall remain operational. Other workspace packages shall retain their compiler contracts.
- **AC-PLATFORM-CI-PERFORMANCE-010.5:** Compiler errors, crashes, unsupported required behavior, and unusable binaries shall fail verification. Tool replacement shall not disable the selected fast mode silently.

### REQ-PLATFORM-CI-PERFORMANCE-011: Measured toolchain adoption

**Intent:** Adopt reproducible tool changes that reduce occupied execution within existing capacity.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-011.1:** Tool versions and dependency resolution shall be reproducible. Local package commands, changed-file hooks, and hosted checks shall enforce the same required coverage.
- **AC-PLATFORM-CI-PERFORMANCE-011.2:** Three comparable successful pairs shall show at least 50% lower median full-lint execution and 75% lower median typecheck execution.
- **AC-PLATFORM-CI-PERFORMANCE-011.3:** Adoption evidence shall include complete command and setup costs, source identities, cache states, sample counts, memory, CPU, failures, and occupied runner time.
- **AC-PLATFORM-CI-PERFORMANCE-011.4:** Existing job counts, matrices, runners, permissions, required gates, test isolation, assertions, retries, and worker budgets shall remain unchanged.
- **AC-PLATFORM-CI-PERFORMANCE-011.5:** A failed compatibility or performance gate shall retain the previous required commands. Rollback shall restore the last accepted toolchain without concealing the failed measurement.

### REQ-PLATFORM-CI-PERFORMANCE-012: Removing repeated verification work

**Intent:** Maintainers can remove duplicated setup and assertions while still detecting every distinct regression under shared capacity.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-012.1:** A browser case shall start with a default sidebar in the seeded workspace after customization by a previous case. The page reset shall issue one revision-checked sidebar update during normal setup. An API-only case shall retain its independent reset. A stale write shall fail visibly.
- **AC-PLATFORM-CI-PERFORMANCE-012.2:** When maintainers consolidate frontend cases, each retired assertion shall have an identified surviving check with equivalent inputs and failure behavior. Distinct device, provider, language and storage coverage shall remain independently runnable.
- **AC-PLATFORM-CI-PERFORMANCE-012.3:** A combined browser journey shall preserve intermediate and final outcomes, including in-flight feedback, actual submission, touch controls and persisted queue counts. A busy turn shall stay active until the case observes its required state. Failed checks shall release held work.
- **AC-PLATFORM-CI-PERFORMANCE-012.4:** When a session journey moves between browser partitions, each selected case shall remain discoverable exactly once per intended project, including after a missing timing estimate. Missing results shall remain visible as incomplete verification.
- **AC-PLATFORM-CI-PERFORMANCE-012.5:** A required backend check may retire a repeated execution only when the retained run proves the same platform, environment-sensitive behavior and required outcomes. Missing, skipped, failed or cancelled mandatory results shall block success.
- **AC-PLATFORM-CI-PERFORMANCE-012.6:** Runtime packaging shall honor configured local Go concurrency and compiler admission controls alongside existing build flags. An explicit caller override shall remain effective.
- **AC-PLATFORM-CI-PERFORMANCE-012.7:** Maintainers shall distinguish eliminated work from measured time savings. Comparisons shall preserve the existing worker budgets and separate setup changes from scheduling effects. Incomplete evidence shall leave the corresponding speedup unclaimed.

### REQ-PLATFORM-CI-PERFORMANCE-013: Change-aware PR verification

**Intent:** Contributors get evidence for the entire candidate on every draft and ready PR update within the shared 60-job capacity. Platform owns selection and resource use.

#### Acceptance criteria

- **AC-PLATFORM-CI-PERFORMANCE-013.1:** Each update shall retain required gates and explain the cumulative impact, affected dependents, mandatory smoke coverage and exclusions. Uncertain, shared or high-risk changes shall retain full applicable verification. Maintainers can force full coverage.
- **AC-PLATFORM-CI-PERFORMANCE-013.2:** Before narrowing coverage, maintainers shall see the proposed selection against full results, missed failures, incomplete evidence, runner use and cache costs. A miss or incomplete comparison shall block promotion.
- **AC-PLATFORM-CI-PERFORMANCE-013.3:** A verified narrow selection shall use fewer partitions when work fits, retain each selected case once per intended project and preserve platform, device, isolation and manual burst policies. Estimates shall never decide relevance.
- **AC-PLATFORM-CI-PERFORMANCE-013.4:** Reuse shall apply only to compatible successful work with verified origin and unchanged inputs. A base change, missing proof or incompatible environment shall invalidate affected reuse. Contributors shall distinguish fresh results from reuse.
- **AC-PLATFORM-CI-PERFORMANCE-013.5:** Every required gate shall reject missing, duplicate, stale, failed or cancelled mandatory evidence. Only reviewed independent exclusions may reduce PR coverage beyond the existing test-only rule. Full rollback shall preserve gate names and integration coverage.
- **AC-PLATFORM-CI-PERFORMANCE-013.6:** E2E jobs that install pnpm shall use a job-local installation directory so concurrent runner slots on the same host can initialize independently.
- **AC-PLATFORM-CI-PERFORMANCE-013.7:** For frontend unit tests, maintainers shall see related and changed tests against full discovery and both live partitions, including unknowns, missed failures and retry recoveries. Maintainers shall see how often ambiguity forces full coverage and whether any useful reduction remains. Evaluation shall preserve full execution and separate measured analysis cost from projected job savings. Incomplete evidence shall remain inconclusive until a complete replay.

## Out of scope

- Automatic approval, automatic reruns, or changes to contributor trust policy.
- Automatic paid-capacity activation or expansion to protected runner workloads.
- Lower test coverage, disabled isolation, increased retries, or increased E2E worker counts.
- Application UI changes, release build redesign, or changes to an externally managed dashboard.

## Related contracts

- [External CI runner capacity](external-e2e-runner-capacity.md)
- [Contributor automation](../../ci/requirements/unified-contributor-pr-automation.md)

## Implementation plans

- [CI performance](../../../plans/ci-performance/plan.md)
- [First-commit Unstage delivery dependency](../../../plans/unstage-all-before-first-commit/plan.md)
- [Native web verification](../../../plans/native-web-verification/plan.md) owns requirements 009–011 and their paired [design](../system-design/web-native-verification.md).
- [Verification efficiency](../../../plans/verification-efficiency/plan.md) covers requirement 012 and its [design](../system-design/verification-efficiency.md).
- [Change-aware CI](../../../plans/change-aware-ci/plan.md) covers requirement 013 and its [design](../system-design/change-aware-ci.md).
- [Frontend Vitest evaluation](../../../plans/affected-vitest/plan.md) covers the observation in criterion 013.7.
