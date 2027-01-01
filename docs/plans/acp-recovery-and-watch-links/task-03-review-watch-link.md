---
id: "03-review-watch-link"
specification_version: 1
title: Link review-watch tasks to their merge request
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITLAB-WATCH-LINK-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.1
  - AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.2
  - AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.3
  - AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.4
system_design:
  - ../../specs/integrations/system-design/gitlab-integration-03.md
---

# Link review-watch tasks to their merge request

## Summary

A GitLab review watch records its reservation but not the task's merge request
link, so change requests stay empty until an agent pushes. Persist the link when
the task is attached, as GitHub does.

## In scope

Add a GitLab service method that links a known `*MR` to a task using the
repository resolution, identity validation, upsert, comparison-target and publish
steps of `AssociateExistingMRByURL`. Share those steps instead of copying them.
Extend `GitLabWatchService` and call the method from `AttachTaskID` only after
assignment succeeds. Log link failures and return success.

Update the review-watch section of `docs/public/integrations.md`: automatic
linking needs the watch's repository to match the merge request's project.

## Out of scope

Provider requests during linking, backfill, issue watches, merge transitions
(#6167), new settings, schema changes and GitHub.

## Acceptance

1. A matching task lists the merge request immediately and after restart, and shows its badge on desktop and phone.
2. No repository, an ambiguous repository, or a different host or project creates the task with no link.
3. A link failure leaves the task and reservation intact. Lost ownership creates no link.
4. A repeated match creates no second task or link. Automation stays off, and cleanup, reset and manual unlink work.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/source_gitlab.go",
    "apps/backend/internal/orchestrator/source_gitlab_test.go",
    "apps/backend/internal/gitlab/service_task_mr_link.go",
    "apps/backend/internal/gitlab/store_watches.go",
    "apps/backend/internal/gitlab/service_review_watch_link_test.go",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/gitlab.ts",
    "apps/web/e2e/tests/gitlab/gitlab-watches.spec.ts",
    "apps/web/e2e/tests/gitlab/mobile-gitlab-review-watch-link.spec.ts",
    "docs/public/integrations.md"
  ],
  "scenarios": [
    {
      "id": "link-after-assignment",
      "ac": [
        "AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.1",
        "AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.3"
      ],
      "owner": "03-review-watch-link",
      "setup": "A review event with a fake watch service that can fail assignment or linking.",
      "action": "Attach the created task.",
      "expected": "Linking receives the event workspace, repository, task and merge request once, after assignment. An assignment or ownership error prevents linking. A link error returns success.",
      "check": "New AttachTaskID cases in source_gitlab_test.go",
      "surfaces": []
    },
    {
      "id": "repository-identity",
      "ac": [
        "AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.1",
        "AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.2",
        "AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.4"
      ],
      "owner": "03-review-watch-link",
      "setup": "Store tasks with a matching repository, a different host, a different project with the same IID, no repository and two repositories.",
      "action": "Link the merge request twice.",
      "expected": "Only the matching task has one link and one consistent update payload. Other cases return an error and store nothing. No provider call occurs and automation options stay off.",
      "check": "TestLinkWatchedMR in service_review_watch_link_test.go",
      "surfaces": []
    },
    {
      "id": "watch-badge",
      "ac": [
        "AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.1",
        "AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.4"
      ],
      "owner": "03-review-watch-link",
      "setup": "A GitLab-backed repository selected on a review watch, and a matching merge request.",
      "action": "Run the watch twice and open the board on desktop and phone.",
      "expected": "One task exists with one merge request badge and one change request. The phone board has no horizontal overflow.",
      "check": "Extended review-watch case in gitlab-watches.spec.ts and the new mobile-gitlab-review-watch-link.spec.ts",
      "surfaces": [
        "desktop",
        "mobile"
      ]
    }
  ]
}
```

## Verification

Observe the unit regressions fail first. Run the browser checks once inputs are
stable. The E2E watch helper must accept a repository.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/gitlab -count=1 -run 'TaskMR|AssociateExistingMR|ReviewWatch|ReviewMR|LinkWatchedMR')
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator -count=1 -run 'GitLab')
(cd apps/backend && go build -trimpath -tags fts5 ./...)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run tests/gitlab/gitlab-watches.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/gitlab/mobile-gitlab-review-watch-link.spec.ts)
gofmt -l apps/backend/internal/gitlab apps/backend/internal/orchestrator
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/source_gitlab.go`
- `apps/backend/internal/orchestrator/source_gitlab_test.go`
- `apps/backend/internal/gitlab/service_task_mr_link.go`
- `apps/backend/internal/gitlab/store_watches.go`
- `apps/backend/internal/gitlab/service_review_watch_link_test.go`
- `apps/web/e2e/helpers/api-client.ts`
- `apps/web/e2e/tests/gitlab/gitlab-watches.spec.ts`
- `apps/web/e2e/tests/gitlab/mobile-gitlab-review-watch-link.spec.ts` (new)
- `docs/public/integrations.md`

## Dependencies

None.

## Risks

Pipeline and approval fields are empty until an existing refresh runs; the badge
must render that state. PR #6185 changes nearby watch code.

## Parallelism

Independent of the other tasks. Run in order in the shared session.

## Inputs

Use the design section "Review watch links" and `attachTaskToReservation` in
`event_handlers_github.go` for the GitHub order. No new UI layout: the nearest
phone exemplar is `mobile-mr-task-card-badge.spec.ts`.

## Results

```json
[
  {
    "id": "link-after-assignment",
    "attempt": 1,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "ae3471ae0e0b52c183fa31bf38e7f4ba446ea2af5c0d2c811992c2f513ae0c3e",
    "observed": "Linking ran once after assignment. Lost ownership prevented it and link errors kept the task.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/orchestrator.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/orchestrator.log": "c99d0691d81912977889eede54c3ff1014b0bc0d89e3304a11c63bc4cb50dcd1"
    },
    "verdict": "pass"
  },
  {
    "id": "repository-identity",
    "attempt": 1,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "ae3471ae0e0b52c183fa31bf38e7f4ba446ea2af5c0d2c811992c2f513ae0c3e",
    "observed": "Only a matching repository stored one link after two calls. Other cases stored nothing and no provider read was needed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/gitlab.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/gitlab.log": "d774f555b6da39e801ba65a3c0d03d1f449ab52ad1ce76933a994e163e13dcbb"
    },
    "verdict": "pass"
  },
  {
    "id": "watch-badge",
    "attempt": 1,
    "revision": "328a38018f with regressions before the fix",
    "digest": "Historical failing run before the fix, input snapshot unavailable",
    "observed": "The phone board showed the task without a badge. The fixture connected gitlab.com while the merge request used the mock host, so refusing the link was correct.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-mobile-attempt1.log"
    ],
    "verdict": "fail",
    "resolution": "Connected the mock host in the fixture. A second run then failed on a missing import, which was added.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-mobile-attempt1.log": "a15afabff4eba4b77a9692b6b797fe349f2355c61937bf29e9bd6525fd4a9c30"
    }
  },
  {
    "id": "watch-badge",
    "attempt": 2,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "ae3471ae0e0b52c183fa31bf38e7f4ba446ea2af5c0d2c811992c2f513ae0c3e",
    "observed": "Two checks produced one task with one merge request badge. The phone board had no horizontal overflow.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-desktop.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-mobile.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-desktop.log": "03994d122439ce27e3d2389a7fe7bcdc1117949f5ff8b689781baec1c0238783",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-mobile.log": "15fc1c8a437df02c2209df29bfea53fd7b2619e124226834f96cefc98f0b56ff",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/gitlab-watches--watch-link-desktop.png": "56126a84803903768d0107ef8095c01e8d108156e6464c6a6ace3dc1f8d08cb2",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/mobile-gitlab-review-watch-link--watch-link-mobile.png": "f68c35b5aa56c05d9c778f090ddc5753d8bbd42c9bef82b63922e499940150f0"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/gitlab-watches--watch-link-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The badge appears without a manual link step.",
        "visual_verdict": "pass",
        "visual": "The existing badge fits the card and sidebar row."
      },
      "mobile": {
        "capture": "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/mobile-gitlab-review-watch-link--watch-link-mobile.png",
        "simplicity_verdict": "pass",
        "simplicity": "The badge appears without a manual link step.",
        "visual_verdict": "pass",
        "visual": "The badge, status and menu stay separate within the card."
      }
    }
  },
  {
    "id": "link-after-assignment",
    "attempt": 2,
    "revision": "aef2dbd4da before the review fix",
    "digest": "Historical failing run before the review fix, input snapshot unavailable",
    "observed": "A reset during linking left a link, and the stored link lost the merge status and reviewer count.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/review-failures.txt"
    ],
    "verdict": "fail",
    "resolution": "Withdraw the link when the reservation is lost and copy the status the watch supplied.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/review-failures.txt": "57250e29974de546e30882c9fffbd56cf2d5fb1938af2848f4581f6ef1c3b296"
    }
  },
  {
    "id": "link-after-assignment",
    "attempt": 3,
    "revision": "aef2dbd4da with dirty review-fix inputs",
    "digest": "ae3471ae0e0b52c183fa31bf38e7f4ba446ea2af5c0d2c811992c2f513ae0c3e",
    "observed": "A lost reservation stored no link and returned ownership lost. A kept link stored the supplied status.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/gitlab-2.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/orchestrator-2.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-gitlab-desktop-2.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-gitlab-mobile-2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/gitlab-2.log": "0916cc0bf050135aff12ca10c9b8c60aede3bc037952881155881c88a47c3ade",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/orchestrator-2.log": "3f0447a9cb75918d0b99bb3f980ad97b315a5a07b4742c7b3dc2fadd073ebb2b",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-gitlab-desktop-2.log": "b7685793960281480aa3c2f93717e0780a084dc14c935f8bce0c64ae41aa8ca4",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/e2e-gitlab-mobile-2.log": "e55e8d37bcbbb26198f8c3fcbea5e8fa3248628bc39dbb4420406b3ea1d0dbfa"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  }
]
```
