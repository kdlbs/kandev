---
id: "01-preserve-response"
title: "Preserve slow Kubernetes HTTP diagnostic responses"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.1
  - AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.2
  - AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.3
  - AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.4
  - AC-EXECUTORS-K8S-HTTP-DIAGNOSTICS-001.5
system_design:
  - ../../specs/executors/system-design/kubernetes-http-diagnostics.md
---

# Preserve slow Kubernetes HTTP diagnostic responses

## Summary and scope

Repair only the Kubernetes connection-test HTTP response lifetime. The handler remains the transport owner; existing diagnostic contexts and cleanup remain the operation owners. Add real TCP regressions, preserve rejection behavior, and keep the linked design package accurate.

## Implementation acceptance

1. `TestHTTPTestConnectionResponseOutlivesServerWriteTimeout` fails against the current handler for the expected unreadable-response reason, then passes for success and unsuccessful diagnostic outcomes after the repair.
2. Focused assertions verify response allowance restoration and disabled/unsupported deadline behavior without extending diagnostic work or breaking context-aware cancellation and UID-guarded cleanup.
3. A stable integrated diff passes affected checks, contains truthful documentation/status/results, and receives the two scoped reviews described in the plan.

## Likely files

- `apps/backend/internal/kubernetes/handlers.go`.
- New `apps/backend/internal/kubernetes/handlers_http_deadline_test.go`; reuse existing helpers in `handlers_test.go` without growing that large file.
- Linked requirement, design, plan, and this work order.
- `docs/public/k8s.md` only if the public-doc assessment finds guidance requiring a change.

## Exclusions and dependencies

No live deployment/settings changes, global deadline changes, WebSocket changes, archive changes, new shared middleware, retries, or background job protocol. No external dependency. One sequential work order; implementation need not be split across agents.

## Verification

Run from the upstream repository root. New test names below are planned; existing commands have been inspected. Use repository toolchain versions and `-trimpath`.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/kubernetes -run '^TestHTTPTestConnectionResponseOutlivesServerWriteTimeout$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/kubernetes -count=1)
bash scripts/lint-go-changed apps/backend/internal/kubernetes/handlers.go apps/backend/internal/kubernetes/handlers_http_deadline_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Run cheap format/static checks before the affected package/race pass on stable inputs. Complete the contributor-level root commands once: `make fmt`, then `make typecheck test lint`, subject to the documented backend changed-code lint routing. Record any disagreement between broad CONTRIBUTING commands and scoped lint guidance explicitly; do not silently skip or claim a full lint pass. Serialize checks that share mutable fixtures or inputs. Independent read-only TypeScript checks can overlap backend tests when resource capacity and separate outputs are established. Inspect formatting changes and discard unrelated formatter churn without disturbing other work.

Perform an isolated end-to-end HTTP smoke using synthetic Kubernetes dependencies and a separate client, record observed result/body after the short server deadline, and distinguish this manual check from automated tests and any real-cluster evidence. No browser or live shared-dev experiment is required for this backend-only repair.

Before publication, run the PR documentation coverage evaluator in the same local fixture mode documented by the repository against the proposed changed-file set. Determine the supported invocation from its tests; do not use publication as a way to discover missing doc links.

## Results

The real-route regression failed with EOF in each intended success, failure, and request-timeout case before the handler changed. All three returned readable structured results after the correction. The full Kubernetes package passed `go test -trimpath -tags fts5 -race ./internal/kubernetes -count=1` with Go 1.26.0 on macOS arm64. The timeout case uses an inherited request deadline; it does not independently retest expiration of executor configuration.

The response-write capture observed a finite fresh deadline before JSON writes. Focused cases cover missing server context, disabled timeout, rejected deadline control, and actual client disconnect followed by exact-owned probe cleanup. Existing member authorization and unchanged authorization/JSON-binding source were inspected; no nonexistent malformed-input test is claimed.

Changed-Go lint passed with zero issues. `make fmt` completed; its sole unrelated plugin-SDK JSON formatting change was inspected and restored. `make typecheck` passed after generating the documented ignored changelog/release-note inputs and raising Node's heap to 8 GiB. Web, harness (206 files), specification, and architecture lint passed. The scoped backend lint path follows `apps/backend/AGENTS.md` and the Go pre-commit lint design; no full-backend local lint pass or hosted lint result is claimed.

An isolated manual smoke used a separate `curl` client against the real HTTP route with synthetic Kubernetes dependencies. A 600 ms probe returned HTTP 200 and successful JSON despite a 200 ms server write timeout. A second run also enabled a 200 ms server read timeout and passed. No real cluster or deployment was involved.

A fresh correctness/integration reviewer found no actionable defect. A separate fresh plan/contribution reviewer found no implementation or contribution blocker and identified one inaccurate evidence mapping, which was corrected. Both reviewers were read-only and did not delegate. They inspected local source and receipts; neither supplies hosted exact-head review evidence.

### Broader verification limitations

The whole-repository check is not green. `make test` reported failures in unchanged runtime, fixture, process, and integration packages; a process test hit its ten-minute timeout. The remaining backend run was stopped after these failures. Representative managed-runtime cache and plugin-fixture failures reproduced with the original handler restored through a Go source overlay. The selected cache failure passed when its temporary directory used a physical path, establishing a host-path limitation for that case only. Other failures were not all independently baselined.

The web suite reported a composer-test failure and repeated connection-refused errors to an absent local backend. It was stopped after progress stalled; no full web-suite pass is claimed. CLI tests passed (five tests). `make test-scripts` passed its PR-state and PR-await checks, then failed an unchanged Make-variable home-path assertion in `scripts/dev-prod-db-path.test.sh`; later script checks did not run. These broad failures were not repaired as part of the diagnostic-route change.

Implementation acceptance is locally verified; repository-wide readiness remains unestablished. Publication and hosted review/check results are tracked on the pull request. No deployment or live shared-cluster validation is part of this repair.
