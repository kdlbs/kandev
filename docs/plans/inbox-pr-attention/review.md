# Plan review

Reviewed on 2026-12-02 against upstream `7e6535d61ed77c03d6fa1aba9cc341ac7bf15ed3`. This record covers the requirements/design/plan/work orders, not product implementation, tests, integration, or deployment.

Two independent clean-context subagents inspected the package and relevant source. The primary agent owns the artifacts and revisions. Neither reviewer edited files, ran product tests, or mutated external services.

## Correctness review

Round 1 did not agree. Four material findings:

1. Current native GitHub auto-merge is not represented by historical `AutoMergeObservedAt`.
2. Head-only provenance cannot protect review/merge gates after same-head base retargeting; the existing nullable branch-policy path also conflates unavailable policy.
3. Input-to-reason behavior was deferred instead of defined concretely in the plan.
4. Task-group limits did not bound a task with many PR associations or unbounded session histories.

The revision persists current native/provider review facts through existing converters, binds observations to head/base/principal and original time, adds an explicit provider-driven decision table, and bounds associations/bytes with duplicate-free same-task continuation. SQL EXISTS supplies activity. Provider reviewDecision plus the current merge-state gate avoids modifying the branch-protection cache/PAT error behavior or creating a local rules engine. Work orders/tests were updated with each change.

Round 2: agreed; all four findings resolved, no material findings remain. Scores: clarity 9/10, specificity 9/10, completeness/correctness 9/10, simplicity 8/10.

## Reuse review

The user additionally requested a separate duplication/reuse audit. Initial audit identified canonical queue-normalization, converter/writer, URL-link monitor/retirement, rate admission, safe error classification, state/storage/navigation and provider-fixture owners. These are now explicit in the plan's reuse matrix and work orders. Generic scheduler/state/storage/banner frameworks and a second queue algorithm are excluded.

Final rereview: agreed; reuse/simplicity 9/10. No remaining material duplicate machinery or ownership conflicts. The bounded association query, SQL EXISTS activity reader, and small provider-facts/provenance JSON each fill a concrete gap in existing paths.

## Primary-agent disposition

Agree with both final reviews. No unresolved material planning findings remain. The existing separate-tab/mandatory-acknowledgement mockups are superseded by the maintainer's Needs you/current-state scope. Product implementation remains explicitly pending and requires a later implementation request.

## Planning validation

- `python3 scripts/list-docs.py validate`: passed.
- `python3 scripts/lint-spec-files.test.py`: 36 tests passed; linter code unchanged after this run.
- `python3 scripts/lint-spec-files.py --all`: passed after final content revisions.
- Exported `.github/scripts/pr-docs.cjs` `validateCoverage`: documentation-only changes exempt; structural preflight with a representative future runtime path covered all four work orders with zero reference errors. This validates the plan links, not unimplemented runtime code.
- `git diff --check` plus no-index whitespace checks for new documents: passed.
- Product tests, browser tests, PostgreSQL schema verification, provider behavior, hosted checks and deployment: not run during this planning-only turn. All exact implementation checks remain obligations in the pending work orders.


## Implementation review and verification

The later Ship request authorized local implementation and verification. The preceding planning-only statements describe the earlier review, not the final implementation state. Baseline remains `7e6535d61ed77c03d6fa1aba9cc341ac7bf15ed3`; implementation was prepared on `codex/pr-inbox-attention` in the separate upstream checkout. The user subsequently authorized commit and non-draft pull-request publication.

Three fresh, history-free reviewers independently covered correctness/integration, plan conformance/evidence and simplicity. Confirmed findings repaired: continuation access loss and HTTP status mapping; cumulative page completeness; independent Actions provenance and stale `none` gates; sibling continuation labels; unknown-zero phone badge; target-specific health/retry recovery and obsolete healthy-record pruning; unused persisted review-state duplication. Targeted reassessments found no remaining actionable findings in their scopes. The primary agent agrees.

Final contract refinements:

- `complete` is intrinsic coverage of the scanned page; `has_more` separately reports unfinished enumeration. Client append retains every preceding page's incompleteness.
- One shared `!` marker qualifies truncated or unavailable counts; Load more distinguishes remaining enumeration. Unknown zero shows only the marker.
- Actions gets independent head/scope/fingerprint/time provenance, avoiding a false dependency on base-sensitive mergeability. Direct and partial writers preserve the newer same-head observation atomically.
- Runtime health uses existing provider-target identity and credential generation. Disjoint success cannot clear another failure or deadline. Bounded relevance reads prune obsolete records; GET reuses its existing candidate page.
- The existing gh CLI obtains base OID separately because supported CLI versions lack `baseRefOid`. Base-sensitive Inbox gates therefore stay unknown on that fallback; no CLI minimum-version bump or branch-protection rewrite was introduced.

Verified checks (local, no hosted CI):

- Required-store conformance: SQLite and real PostgreSQL passed, 210.297s. Later JSON provenance changes did not alter schema inputs, so this result was reused. The final GitHub suite separately includes PostgreSQL round-trip/direct Actions writes and deterministic concurrent-head fencing.
- `KANDEV_TEST_POSTGRES_DSN=<isolated DSN> go test -trimpath -race -tags fts5 ./internal/github -run 'InboxAttention|InboxEvidence|Unwatched|WorkflowAttention|Retire|BatchedBudget|Continuation|MergeAccess' -count=1`: passed, 9.082s.
- Task repository `-run LoadPRInbox`: passed, 2.302s. Backend boot `-run 'TestBoot(PRInbox|NeedsYouInbox)'`: passed, 4.708s. Orchestrator `-run 'TaskPRWorkflow|QueueRemoval|CIAutomationQueue'`: passed, 3.382s. All used `-trimpath -race -tags fts5`.
- Task service `-run 'Access|Workspace'`: passed, 20.014s with `TMPDIR=/private/tmp`. Initial default macOS temporary paths failed existing symlink-sensitive worktree checks; the two affected scenarios first passed under the canonical temporary path, then the full selected suite passed. Task-service production code is unchanged.
- Changed Go packages via `bash scripts/lint-go-changed` with the current modified/new Go file list: passed, 0 issues. SQL guard and whitespace checks passed.
- Web: typecheck, full lint, i18n check/ratchet and focused 11-file/109-test selection passed; a later empty-provider-URL row repair passed its 2 focused tests, focused lint, rebuilt bundle and current typecheck.
- Fresh backend/Linux-helper/plugin/delivery/send-now artifacts and web E2E bundle built successfully. Guarded Chromium 8/8 passed; guarded mobile-chrome 2/2 passed. Final runs used no freshness bypass. A prior diagnostic run was explicitly excluded from final evidence.
- Specification lint, documentation reference validation, published-doc validation (56 pages), architecture/History isolation, exported PR-doc coverage validation and whitespace checks passed.

A separate `scripts/dev-isolated --web --no-build` instance uses temporary HOME/data and mocks, at backend 48429/web 47429. Browser inspection showed one task with two PRs, independent Questions, correct known count and incomplete marker, no page errors and no phone horizontal overflow. Eight additional managed light/dark desktop/phone assets cover PR rows and failed-read disclosure. No shared-dev settings, live schedules or real provider credentials were changed.

External limits: live GitHub/provider permissions, hosted checks, source integration, artifact promotion, deployment and production behavior were not verified. Browser rate limiting uses a controlled HTTP429 response; actual target-specific failure/recovery/deadline behavior is exercised through the backend/service boundary.



## Pre-publication simplification

Removed the exact 256 KiB serialized-response budget and its dedicated malformed-data fixture. The projection now follows the neighboring Inbox pattern of bounded rows and scans without serializing the entire growing response for every PR. The existing 1,000-association scan cap, 200-PR cap, requested task-group limit, repository/number ordering and duplicate-free sibling continuation remain. Existing oversized-sibling, distinct-task-boundary and empty-prefix regressions continue to protect those behaviors. No exact encoded-size ceiling is promised.

The issue discussion's original earlier-head item-continuity wording is qualified in the PR: a new head invalidates old readiness; without fresh actionable evidence the row can disappear while the section discloses unknown coverage. Same-applicable-head provider failures retain last-known work. The inaccessible original mockup images were not used as visual-validation evidence.

Verification after removing the byte budget: `go test -trimpath -race -tags fts5 ./internal/github -run InboxAttention -count=1` passed (3.656s), retaining grouped pagination, 200-PR continuation, distinct-task boundaries, empty-prefix scanning and health/recovery coverage. Specifications and documentation references passed validation.

## PR review remediation

The completed automated reviews at `69590d9` were deduplicated by failure path before repair. [Task 05](task-05-review-fixes.md) owns this follow-up. The primary session owns code remediation under the repository PR-fixup workflow; earlier independent reviews do not establish correctness of these later edits.

- **Observation ordering:** merge independently observed groups against the locked row; reject outdated terminal observations before watch or comparison-target side effects; preserve explicit association Restore. Workflow-only writes reject older observations. PR-derived facts and REST/feedback evidence preserve the enclosing provider read's original start time.
- **Consumers and collection:** one provider target can serve several task associations. Watched results reach admitted URL-linked siblings. The bounded URL-only inventory now lives with the existing orphan sweep and reuses its selection helper, including workspace/host identity. Failure marking addresses known targets rather than the first 1,000 rows.
- **Partial outcomes and recovery:** REST errors, absent aliases and write failures do not discard successful sibling results. Successful fallback clears its target's failure. Health retains provider deadlines through temporary task activity and probes known targets absent from an incomplete candidate scan before retaining their failures. Staleness marking is credential-scoped.
- **Current and historical actions:** queue reentry supersedes a historical removal; pending requeue is labelled as queue action rather than a claim that recovered checks still fail. One earlier-head provider snapshot restores the original issue's continuity requirement. Its derived reason is explicitly stale and identifies its earlier commit; current-head applicability remains strict. Fresh contradictory observations suppress historical context, including across later heads.
- **Presentation and evidence:** Retry enables at expiry without another interaction, expired deadline copy disappears, dates use app language, and hidden Questions remain restorable while PR work/status is present. Pagination errors reset and Load more requires a cursor. Capture owners are distinct; the desktop auto-start guard runs after the page fixture. Portuguese uses the established pull-request terminology. A dedicated mobile fixture checks wrapping of earlier-head qualification; the service/store regression independently proves its canonical behavior.

The pending-check review needed qualification: ordinary REST status/feedback callers already pass a derived override. The constructor's nil-override inconsistency was corrected and tested without claiming a demonstrated ordinary REST readiness failure. Existing PAT auto-merge presence cases were retained and extended with HTTP requested-review assertions.

Optional changes were not promoted into requirements: no boot-count cache, generic append API refactor, redundant sidebar-only test or broad automation-constant rewrite. The closed-without-merge acknowledgement request contradicts the maintainer's accepted direction and remains excluded. Directly affected documentation, dead code and misleading test assertions were corrected.

Final verification results are recorded in task 05. Hosted checks and maintainer approval are separate from local validation; no deployment or live-provider behavior is inferred.
