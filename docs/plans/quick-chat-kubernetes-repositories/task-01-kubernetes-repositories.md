---
id: "01-kubernetes-repositories"
specification_version: 1
title: "Support repository Quick Chat on Kubernetes"
status: paused
pause_reason: "Changed-behavior acceptance passed; broader macOS executor and baseline composer checks are not green."
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-KUBERNETES-001
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.1
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.2
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.3
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.4
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.5
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.6
system_design:
  - ../../specs/tasks/system-design/quick-chat-kubernetes-repositories.md
---

# Task 01: Kubernetes repository Quick Chat

## Summary

Deliver the narrow Kubernetes exception end to end, preserving native task
lifecycle and host defaults. This order includes contract docs and existing UI
helper copy so the behavioral change does not ship with a Worktree-only promise.

## In scope

Selection/profile resolution, persisted retry/session binding invariants,
ordinary remote clone integration, regression checks, localization, ADR successor
and active/public contract reconciliation. See the design for exact boundaries.
Expand scenario inputs to every actual changed source, test, locale and new ADR
before execution completion; proposed test names below are not existing checks.

## Out of scope

Shared-dev operations, publication, new executors/profile controls, remote clone
machinery, configuration chats, repository-free behavior changes and migrations.

## Acceptance

- New Kubernetes repository chats persist the correct executor/profile and use
  ordinary remote preparation with host execution disabled.
- Durable retry and resume preserve accepted bindings, authorization and one
  conversation/opening payload; legacy host chats remain on their recorded path.
- Existing desktop/phone copy, errors, specs and public docs match the behavior,
  and the required scenarios have current evidence or explicit blocked status.

## ASCII UI preview

UI-01/UI-02, same picker composition on desktop and phone; see the
[combined plan preview](plan.md#ascii-ui-preview). AC .2 and .6.

```text
Add repository
[Search repositories...             ]
Local chats use isolated host worktrees.
Kubernetes chats clone selected branches.
Uncommitted local changes are excluded.
[ repository / branch              ]

[ Existing draft and attachments retained ]
[ Profile error + existing recovery guidance ]
```

Keep existing picker focus, touch targets, and localization; no new controls.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_quick_chat_kubernetes_test.go",
    "apps/backend/internal/task/handlers/quick_chat_creation.go",
    "apps/backend/internal/task/handlers/quick_chat_creation_identity_test.go",
    "apps/backend/internal/task/handlers/quick_chat_executor_profile.go",
    "apps/backend/internal/task/handlers/quick_chat_kubernetes_test.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_http_handlers_test.go",
    "apps/backend/internal/task/handlers/task_http_quick_chat_executor_profile_test.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/web/components/quick-chat/quick-chat-repository-action.test.tsx",
    "apps/web/components/quick-chat/quick-chat-repository-action.tsx",
    "apps/web/e2e/tests/chat/mobile-quick-chat-repository.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-opening-composer.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-plugin-executor.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat.spec.ts",
    "apps/web/e2e/tests/kubernetes-compat/kubernetes-api-smoke.spec.ts",
    "apps/web/e2e/tests/kubernetes-compat/kubernetes-quick-chat.spec.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "docs/decisions/0038-quick-chat-repository-isolation.md",
    "docs/decisions/2026-12-15-quick-chat-kubernetes-repositories.md",
    "docs/public/developer-tools.md",
    "docs/public/executors.md",
    "docs/public/use-kandev.md",
    "docs/specs/tasks/requirements/quick-chat-kubernetes-repositories.md",
    "docs/specs/tasks/requirements/quick-chat-repository-context.md",
    "docs/specs/tasks/system-design/quick-chat-kubernetes-repositories.md",
    "docs/specs/tasks/system-design/quick-chat-opening-composer.md"
  ],
  "scenarios": [
    {
      "id": "selection",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.1",
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.2"
      ],
      "owner": "01-kubernetes-repositories",
      "setup": "Fresh requests with plural and legacy repository fields, host and Kubernetes defaults",
      "action": "POST explicit Kubernetes, omitted executor, explicit host; vary usable profiles 0/1/2",
      "expected": "Correct binding or preallocation typed error; non-Kubernetes and repository-free behavior preserved",
      "check": "Go handler tests",
      "surfaces": []
    },
    {
      "id": "retry",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.3",
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.5"
      ],
      "owner": "01-kubernetes-repositories",
      "setup": "Durable incomplete task, with and without allocated session, including missing saved profile",
      "action": "Retry same token after changing defaults/list; fail metadata write; replay settled/archived receipt",
      "expected": "One identity/session; recorded binding retained; repair persisted before allocation; no dispatch on failed save",
      "check": "Handler/store regression with independent readback",
      "surfaces": []
    },
    {
      "id": "remote-clone",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.4",
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.5"
      ],
      "owner": "01-kubernetes-repositories",
      "setup": "Isolated Kubernetes fixture with two cloneable repositories and dirty host checkout",
      "action": "Start Quick Chat and read committed branch markers; inject missing URL/auth failure",
      "expected": "Correct remote content and retained failure; no host worktree or source mutation",
      "check": "Extend Kubernetes compatibility smoke and inspect pod plus API readback",
      "surfaces": []
    },
    {
      "id": "resume-admission",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.3",
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.5"
      ],
      "owner": "01-kubernetes-repositories",
      "setup": "Accepted Kubernetes/A chat, plus existing Worktree chat; persisted task/session stores",
      "action": "Restart, change defaults/profiles, resume; revoke/restore access; disable host executor",
      "expected": "Original binding retained; prohibited execution blocks; explicit recovery works after restoration; no duplicate opening prompt",
      "check": "Durable runtime regression plus bounded isolated acceptance",
      "surfaces": []
    },
    {
      "id": "ui-guidance",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.2",
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.6"
      ],
      "owner": "01-kubernetes-repositories",
      "setup": "Desktop and phone opening composer with repository picker and submitted draft",
      "action": "Open picker, submit with missing/ambiguous Kubernetes profile",
      "expected": "Accurate localized help and actionable error; draft/attachments retained",
      "check": "Existing repository Playwright specs with captures inspected for UI-01/UI-02",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

From repository root in the implementation checkout; initial dependency install
only if required. Extend existing TestHTTPStartQuickChatBuiltInExecutorProfile,
plugin and creation-identity tests; proposed Kubernetes-specific tests must use
matching QuickChat names or update the focused command. Kubernetes smoke needs
its existing fixture prerequisites, documented in that suite; unavailable cluster
is a blocked acceptance check, not permission to substitute host mocks.

```bash
(cd apps/backend && go test -trimpath ./internal/task/handlers -run 'QuickChat' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator/executor -run 'QuickChat|RemoteSelection' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/handlers ./internal/orchestrator/executor -count=1)
bash scripts/lint-go-changed apps/backend/internal/task/handlers/task_http_handlers.go apps/backend/internal/task/handlers/quick_chat_creation.go apps/backend/internal/task/handlers/quick_chat_executor_profile.go apps/backend/internal/task/handlers/task_http_quick_chat_executor_profile_test.go apps/backend/internal/task/handlers/quick_chat_creation_identity_test.go
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web lint
pnpm --dir apps/web typecheck
pnpm --dir apps/web test components/quick-chat/use-quick-chat-creation.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/quick-chat-opening-composer.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-quick-chat-repository.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project kubernetes-compat tests/kubernetes-compat/kubernetes-api-smoke.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Also perform the bounded isolated acceptance in plan.md, inspect desktop/phone
captures, and record backend/image revision, fixtures, observed binding/content,
startup failure/recovery and cleanup. Add any changed runtime tests to command
coverage and changed Go files to lint arguments. Use existing TDD test-value gate;
no duplicate test merely mirroring the selector helper. Do not run full E2E suites.

Lifecycle coverage: retry tests own duplicate/stale POST and retained metadata;
resume-admission owns restart, pause/resume and permission/policy invalidation;
remote-clone owns asynchronous consuming effects and safe failure. UI and API
entry paths are both covered. Scheduling, run ownership reassignment and workflow
queue transitions are excluded because this change does not introduce those owners.

## Files likely touched

Scenario inputs identify baseline owners; add focused regression files if existing
files exceed upstream size limits. Locale catalogs and a successor ADR are expected
additional inputs. Avoid runtime changes unless the integration scenario proves
an actual gap in the shared preparation path.

## Dependencies

None beyond inspected origin/main, which includes #5906. Refresh and inspect any
new upstream changes before implementation. Do not implement on this inbox branch
without first establishing the intended isolated implementation branch.

## Risks

Profile visibility does not prove runtime usability; native admission must remain
in force. Existing tests intentionally clear repository profiles and need precise
compatibility amendments. Real Kubernetes plural clone/resume is unverified.

## Parallelism

sequential

## Inputs

Paired draft requirements/design, pinned source revision and existing regression
fixtures. The user invoked ship, authorizing bounded independent documentation/E2E work and focused read-only reviewers; main owns Go implementation and integration.

## Reviews

Two fresh read-only reviewers covered correctness/integration and plan/evidence.
Confirmed legacy Local alias, profile-only binding and plugin-specific error-copy
issues were corrected; focused failing/passing regressions and targeted rechecks
closed them. Evidence review also confirmed native policy API use, cleanup order,
managed-PVC lifecycle scope and actual ARM64 consumer results. No outstanding
in-scope finding. Checked-in Linux/x64 provisioning itself remains unexecuted.

## Remaining check gaps

The full executor package failed unchanged macOS worktree recovery. Canonical
/private/tmp and clean Git config fixed lexical path/global URL interference,
but /dev/fd/3 recovery still fails. The existing repo-free composer retry test
failed twice on changed source and identically on a separately built untouched
HEAD production overlay. Do not call the original broad Go/browser runs green.
No neighboring runtime fix was added. EmptyDir resume and vendor auth remain
outside validated profiles; managed-PVC restart/resume passed in real Kind.
The five feature scenario groups pass, but the work order stays blocked because
the original required broader commands have unresolved failures. Linux/x64 CI
requires publication; the user has now separately authorized the draft PR. It has not run.

## Resume

```json
{"progress":"Implementation, two focused reviews and real native Kind feature acceptance complete; original broader checks retain baseline/platform failures.","files":"Backend Quick Chat selection/retry/profile helpers; Go regression tests; Kubernetes smoke; locale helper/error keys; UI test expectations; docs and ADR successor.","evidence":"/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/","remaining":"Linux/x64 checked-in smoke execution and disposition of broader executor/composer baseline failures; no code changes presently required by in-scope reviews.","next":"Review local diff; publish the separately authorized draft PR, then inspect hosted CI. Preserve unrelated inbox work."}
```

## Results

```json
[
  {
    "id": "selection",
    "attempt": 1,
    "revision": "94b6b9602e865bab1fec182b34d1eb7247ea2926+working-tree",
    "digest": "1936e44d80633da647196bb5b8e8875561448d1b1e342d9729163d92a4322cdb",
    "observed": "HTTP selection/profile rejection and native explicit/default Kubernetes creation passed.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-handlers.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-handlers.log": "2d5566b949fd0f64ea0aeb90ad94048b5ccbb4635cf0ac1e083958673ae0118d",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.log": "04c37474cff1912d66aa214082dc0f0d8508ca43f3eb78992afee2d2537489c9",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json": "af3d32a8b86f750fbd05d8c9100c19028d80d96dec8f2857238c5ddcedc38add"
    },
    "verdict": "pass"
  },
  {
    "id": "retry",
    "attempt": 1,
    "revision": "94b6b9602e865bab1fec182b34d1eb7247ea2926+working-tree",
    "digest": "1936e44d80633da647196bb5b8e8875561448d1b1e342d9729163d92a4322cdb",
    "observed": "Recorded binding/profile repair and failure retention HTTP regressions passed; native same-token retry retained IDs after default/profile inventory drift.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-handlers.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-review-red.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-handlers.log": "2d5566b949fd0f64ea0aeb90ad94048b5ccbb4635cf0ac1e083958673ae0118d",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-review-red.log": "b8da1f8904a5e4034d5390d15d15c2b317c3c2ea477216ef7aba6e0e551fef7b",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.log": "04c37474cff1912d66aa214082dc0f0d8508ca43f3eb78992afee2d2537489c9",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json": "af3d32a8b86f750fbd05d8c9100c19028d80d96dec8f2857238c5ddcedc38add"
    },
    "verdict": "pass"
  },
  {
    "id": "remote-clone",
    "attempt": 1,
    "revision": "94b6b9602e865bab1fec182b34d1eb7247ea2926+working-tree",
    "digest": "1936e44d80633da647196bb5b8e8875561448d1b1e342d9729163d92a4322cdb",
    "observed": "Real pods exposed two committed branch markers and exact HEADs; no dirty host content or host worktrees. Kubernetes request assembly rejected host-only source, accepting real remote control.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-runtime.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.ts",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-launch-backend.py"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-runtime.log": "956b80410e35aaa54c2d365120d6cf8ac9da913571928f806362e8b22197983b",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.log": "04c37474cff1912d66aa214082dc0f0d8508ca43f3eb78992afee2d2537489c9",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json": "af3d32a8b86f750fbd05d8c9100c19028d80d96dec8f2857238c5ddcedc38add",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.ts": "0f7cf0da7fe83ffb991ae00b961cfd37ac667724f2e0394ca04d45ac2edb8e6b",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-launch-backend.py": "b52468aef3dec94f341acfdc172fdbda888e953632cf78d01c613b44205f5249"
    },
    "verdict": "pass"
  },
  {
    "id": "resume-admission",
    "attempt": 1,
    "revision": "94b6b9602e865bab1fec182b34d1eb7247ea2926+working-tree",
    "digest": "1936e44d80633da647196bb5b8e8875561448d1b1e342d9729163d92a4322cdb",
    "observed": "Real managed-PVC backend restart/resume preserved binding/pod and allowed follow-up; native saved-owner and revocation tests passed. Policy restored and pods/PVCs cleaned.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-runtime.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-auth.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-pre-restart.json",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.ts",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-launch-backend.py"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-runtime.log": "956b80410e35aaa54c2d365120d6cf8ac9da913571928f806362e8b22197983b",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/go-auth.log": "071c94c8dd20f54ce8b460285e1a3922378c9b076301e9bf31469332f8c49dd6",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-verification-summary.json": "af3d32a8b86f750fbd05d8c9100c19028d80d96dec8f2857238c5ddcedc38add",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-pre-restart.json": "798fe3e718b66c2a6f4d8cb207aade818d39e46f1d233573cad79fbd9793532e",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-acceptance.ts": "0f7cf0da7fe83ffb991ae00b961cfd37ac667724f2e0394ca04d45ac2edb8e6b",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/native-launch-backend.py": "b52468aef3dec94f341acfdc172fdbda888e953632cf78d01c613b44205f5249"
    },
    "verdict": "pass"
  },
  {
    "id": "ui-guidance",
    "attempt": 1,
    "revision": "94b6b9602e865bab1fec182b34d1eb7247ea2926+working-tree",
    "digest": "1936e44d80633da647196bb5b8e8875561448d1b1e342d9729163d92a4322cdb",
    "observed": "Desktop repository and phone flows passed; helper copy fits both inspected captures. Shared profile-error browser check, 19 unit checks, i18n/lint/typecheck passed.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/browser-repository-summary.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/browser-phone-summary.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/browser-initial-summary.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/vitest.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/error-mapping-vitest.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/i18n.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/web-lint.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/web-typecheck.log",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/repository-help-desktop.png",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/repository-help-phone.png"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/browser-repository-summary.log": "e0692474058086f2bbfd85de2feb8992e612abd17f76259ce3af99e447c92df3",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/browser-phone-summary.log": "ba8da36d214ef0d4797781ea8992303b487d55f3b9b2045fd9ed5e70afe82f07",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/browser-initial-summary.log": "a37378b460b472056e2a025d636454bd5c616f57775fbd0076c17c5dadf42acd",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/vitest.log": "2a1939cf654601f7e18afab45adc9aefd1db812568b03b61042691d7888fc5fb",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/error-mapping-vitest.log": "c7fe85fb5ba8f78f79af14979381073abecdbf6ecb7545ad3f2d77e4feb336d3",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/i18n.log": "d87f0f70a19fc0ff85c78c0864a8467dacc51b28f97a6042992c998b3e39d722",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/web-lint.log": "959bbe9151367694aacad35640e7df70cf8010b71868d6e828007465662abeb0",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/web-typecheck.log": "07522e659212da990c8e4a92e54b9c9352c134a15d1613a9afab42c97a2e7234",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/repository-help-desktop.png": "1b713c47cec0b8a17380e98a27b826cf2ebe2deb5d1e11f57b88e0952de35b00",
      "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/repository-help-phone.png": "de1576d77f3f2f213959170c647046efe047c61ab5621579aa2733be60da7aee"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/repository-help-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing picker and error surfaces; no new controls.",
        "visual_verdict": "pass",
        "visual": "Helper copy readable without clipping; existing desktop popover and phone sheet preserved."
      },
      "phone": {
        "capture": "/Users/sknape/.cache/kdev-control/runs/quick-chat-k8s-20261215/repository-help-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing picker and error surfaces; no new controls.",
        "visual_verdict": "pass",
        "visual": "Helper copy readable without clipping; existing desktop popover and phone sheet preserved."
      }
    }
  }
]
```

## Contributor review and publication authorization

The user explicitly authorized a contributor-guidelines subagent review, joint
PR-description drafting, draft PR publication and one concise follow-up comment
on issue #5478. A fresh read-only reviewer found no actionable source/test/contract
blocker; the change reuses the existing Kubernetes boundary and the issue includes
maintainer discussion. The description retains the exact unchecked checklist,
passing scoped/native acceptance and unresolved broader-check limits.
Upstream write access is absent; the public SanderKnape/kandev fork is the verified
head target. Fresh desktop/phone evidence uses commit-pinned images on a separate
fork media branch. Publication does not mark the paused verification work complete.

## Maintainer PR fix-up

The current-main merge had locale conflicts in the Traditional Chinese repository
help strings. The resolution preserves the PR wording for both host Worktree and
Kubernetes cloning. Missing or inaccessible executor selections now fail before
task allocation with a localized client error. Unexpected lookup errors remain
retryable server errors.

Focused verification passed on 2026-12-15:

- `(cd apps/backend && go test ./internal/task/handlers -run '^(TestQuickChatRepositoryUnavailableExecutorIsRejected|TestQuickChatKubernetesRepositorySelection|TestQuickChatKubernetesRepositoryProfileRejection)$' -count=1)`
- `pnpm --filter @kandev/web test -- --run components/quick-chat/quick-chat-setup-errors.test.ts`
- `pnpm run i18n:check` from `apps/web`
- `git diff --check`

Broader acceptance remains paused for the previously recorded unrelated failures.
