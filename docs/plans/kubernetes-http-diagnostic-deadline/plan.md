---
created: 2026-11-30
status: implemented
requirements:
  - REQ-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001
system_design:
  - ../../specs/executors/system-design/kubernetes-http-diagnostics.md
legacy_specs:
  - ../../specs/kubernetes-executor/spec.md
---

# Kubernetes HTTP diagnostic deadline fix plan

## Outcome and evidence

Make slow `POST /api/v1/kubernetes/test` diagnostics return their existing JSON result after the ordinary HTTP server write timeout. The confirmed defect is an unchanged response-write deadline during synchronous work; no deployment-specific root cause is asserted.

The defect was reproduced against upstream main `21b1716bb8b509d8e86a5645432c6a9dfe3ce332`: real HTTP requests lost both successful and unsuccessful diagnostic results when fake discovery exceeded the server write deadline. A separate independent reproduction confirmed the socket deadline mechanism. These observations establish the route defect, not the cause of any particular deployment failure.

## Scope and implementation shape

Follow the existing plugin URL-install deadline pattern in `apps/backend/internal/plugins/handlers.go`. Restrict the correction to `Handler.httpTest` and a local operation scope if needed for safe restoration before JSON serialization. Keep admin checks and JSON binding first. Preserve operation contexts, configured executor budget, UID-guarded cleanup, response fields and status codes. The [design](../../specs/executors/system-design/kubernetes-http-diagnostics.md) defines deadline-control failure handling.

Do not change global defaults, other routes, WebSockets, ingress, shared-dev configuration, retries, or job APIs. No new dependency, configuration key, shared abstraction, or ADR is needed for reusing an existing local pattern. Raising only the client timeout cannot fix an expired server write deadline; raising the global server timeout affects unrelated routes. Asynchronous jobs would add lifecycle and API scope without a present requirement.

## Execution sequence

1. After an explicit implementation request, create an isolated upstream checkout/branch from fresh `main`, respecting the current branch prefix and upstream/fork setup. Verify remotes, actor access, base SHA, current instructions and contribution gates. Preserve the unrelated untracked Stack deployment checkout. Retain the existing experimental patch only as a reference.
2. Recheck the owning executor specs and no duplicate response-lifetime requirement. Apply this draft package to that upstream checkout. The [foundation](../../specs/kubernetes-executor/spec.md) covers diagnostic access but has no explicit response-deadline guarantee; the small executor-owned requirement/design pair fills that gap without migrating the foundation. Reconcile IDs if the base has advanced.
3. Execute the single [work order](task-01-preserve-response.md) with TDD: prove the real-route regression fails on the intended connection boundary, implement the route correction, then test success, failure, cleanup/cancellation and finite restoration. Replace environment-switching experimental assertions with ordinary regressions that always expect correct behavior.
4. Complete cheap static checks, affected package/race checks, manual isolated HTTP smoke, documentation graph checks, and required contributor checks on stable integrated inputs. Capture commands, exit statuses, source SHA, and material gaps once. No shared-dev manipulation is necessary.
5. Run the two user-requested clean review passes below. Resolve actionable findings, rerun affected checks, and synchronize documentation/results. Re-review only changed concerns when a repair invalidates the prior result.
6. Update work-order/plan/spec statuses only when their acceptance and validation evidence support it. Prepare the complete local contribution and truthful PR text for review. Publication, issue creation, push and deployment remain outside this planning authorization.

## Tests and acceptance mapping

| Acceptance | Planned evidence |
| --- | --- |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.1 | Actual route over TCP, slow fake stage, readable success JSON after short server deadline |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.2 | Failed diagnostic and work-timeout/cleanup outcomes still yield structured unsuccessful JSON |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.3 | Context-aware probe cancellation plus existing exact-Pod cleanup regressions; unchanged operation budget |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.4 | Capture restored finite write deadline; disabled timeout/no server context; deliberate unsupported-control behavior |
| AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.5 | Existing member-rejection test and unchanged authorization/JSON-binding source inspection, plus HTTP status/JSON assertions |

Use real connections for transport regressions: a response recorder cannot enforce a server write deadline. Use channel coordination where possible and sufficiently separated scaled deadlines to avoid timing-sensitive flakes. Do not duplicate existing cleanup or authorization coverage when it already exercises the boundary.

## Independent review responsibilities

The primary agent owns implementation, integration, validation and the final report. The user explicitly requested contribution-review subagents; upstream's default against unsolicited broad review does not remove this requested review.

- **Functional reviewer:** a clean read-only subagent receives the final diff, owning specs, existing plugin pattern, and check evidence. It reviews deadline restoration before JSON, failure paths, zero/unsupported deadlines, context cancellation, detached cleanup, preserved API shape, and whether the tests prove the real failure. It must challenge accidental scope expansion and claims about original failure attribution.
- **Contribution-compliance reviewer:** a separate clean read-only subagent receives the exact diff/base/head, current `CONTRIBUTING.md`, applicable `AGENTS.md`, tooling/GitHub guidance, PR template, documentation coverage evaluator, proposed title/body and check receipts. It verifies issue/discussion applicability, one-change scope, REQ/AC/design/plan/work-order links and statuses, required validation/manual evidence, public-doc coverage, formatting/commit/title conventions, and truthful claims. Return concrete blockers and source references, not a generic approval checklist.

Use `fork_turns: none`, bounded task-local briefs, no nested delegation, and no source edits by reviewers. Run these passes against the stable same diff, independently where possible. They do not replace hosted CI, configured upstream reviewers, or human maintainer review. No repetitive review tournament or automatic broad QA/security phase is added.

## Contribution and publication checklist

- Recheck existing issues before proposing a new report. For a narrow internal fix with unchanged public API/protocol, no large-change maintainer-discussion prerequisite is currently indicated. If scope crosses a public contract, execution/auth/persistence boundary or subsystem, stop and resolve the contribution gate before implementation/publication.
- When issue publication is later authorized, use the confirmed synthetic reproduction and distinguish operational attribution. Never claim the unrelated bootstrap issue is fixed by this change. An existing issue key must be verified; do not invent one or publish a new issue now.
- Use English and a Conventional Commit PR title under 100 characters, such as `fix(kubernetes): preserve slow HTTP diagnostic responses`. Do not invent a Jira key for this external upstream repository.
- Use `$write-technical-docs` for the body. Lead with the concrete failure and outcome, include actual validation, remove unneeded template sections/comments, and preserve the template Checklist exactly and unchecked. Assess `docs/public/k8s.md`; record why no public-doc change is needed if that is the supported conclusion.
- Backend-only scope does not require UI screenshots or Playwright changes. If implementation touches `apps/web/`, revisit the repository's UI evidence and E2E requirements before proceeding.
- Use body files for Markdown, reread them before any authorized publication, and verify remote readback afterward. Keep operational receipts, private infrastructure identifiers and credentials out of the contribution.
- On later publication authorization, use the fork/upstream arrangement verified at that time; retain review history through additive fixup commits. Inspect exact-head CI and configured reviewers separately. Fork-workflow approval may leave checks pending: report that state honestly. Monitoring and review replies require their own authorization or an already authorized follow-through scope.

## Work orders

- [x] [Task 01: Preserve slow diagnostic responses](task-01-preserve-response.md)

## Verification results and limitations

The single work order is implemented and its local acceptance checks pass. See its [results](task-01-preserve-response.md#results) for failing-before/passing-after evidence, race checks, the independent reviews, manual HTTP smoke, and check profiles.

Repository-wide verification is not green: broad backend and web test runs reported failures in unchanged areas and their unfinished remainder was stopped. Representative failures reproduced against the original handler; this does not baseline every broad failure. Formatting, full workspace typechecking, affected Go lint, other scoped lint, documentation validation and the actual changed-file documentation coverage evaluator passed. CLI tests passed; the script suite later failed an unchanged Make-variable home-path assertion, leaving its remaining checks unrun. Hosted check/review and publication state are tracked on the pull request; local evidence does not establish source integration, deployment, or live-cluster behavior.
