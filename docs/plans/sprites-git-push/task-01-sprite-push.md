---
id: "01-sprite-push"
specification_version: 1
title: "Prepare Sprite Git push"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-REPOSITORY-BRANCH-004
system_design:
  - ../../specs/executors/system-design/repository-branch-resolution.md
acceptance_criteria:
  - AC-EXECUTORS-REPOSITORY-BRANCH-004.1
  - AC-EXECUTORS-REPOSITORY-BRANCH-004.2
  - AC-EXECUTORS-REPOSITORY-BRANCH-004.3
---

# Task 01: Prepare Sprite Git push

## Summary

Make a plain push work from a generated Sprite task branch, including after
resume from a saved base-only clone with no Git credential helper.

## In scope

Reproduce the two failures, configure local tracking and supply the selected
agent credential to Git on launch. Document first push and recovery.

## Out of scope

Production credentials, live writes, automatic publishing, user-selected
branches, other executors and UI changes.

## Acceptance

- Plain pushes establish a usable upstream and update only the expected branch.
- Repeated setup preserves dirty state, existing choices and non-task checkouts.
- Only a currently authorized child gets host authentication for github.com.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6142.json",
    "apps/backend/cmd/mock-agent/acp_preview_compat.go",
    "apps/backend/internal/agent/runtime/lifecycle/default_scripts.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_git.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_git_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_github.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_github_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
    "apps/backend/internal/agentctl/server/process/blocking_send_sites_test.go",
    "apps/backend/internal/backendapp/agents.go",
    "apps/backend/internal/executors/spritelogin/login.go",
    "apps/backend/internal/github/gh_accounts.go",
    "apps/backend/internal/github/token_client.go",
    "apps/backend/internal/githubauth/environment.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_credentials.go",
    "apps/backend/internal/orchestrator/executor/sprite_login.go",
    "apps/backend/internal/orchestrator/executor/sprite_login_test.go",
    "apps/backend/internal/task/handlers/executor_profile_handlers_test.go",
    "apps/backend/internal/task/repository/sqlite/executor_profile_script_update.go",
    "apps/backend/internal/task/repository/sqlite/executor_profile_test.go",
    "apps/backend/internal/task/service/executor_profile_sprite_login.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/web/app/settings/executors/[profileId]/page.tsx",
    "apps/web/components/settings/profile-edit/build-create-profile-config.ts",
    "apps/web/components/settings/profile-edit/executor-profile-baselines.ts",
    "apps/web/components/settings/profile-edit/profile-edit-form-helpers.ts",
    "apps/web/components/settings/profile-edit/profile-runtime-sections.tsx",
    "apps/web/components/settings/profile-edit/remote-credentials-card.tsx",
    "apps/web/components/settings/profile-edit/serialize-executor-config.test.ts",
    "apps/web/components/settings/profile-edit/serialize-executor-config.ts",
    "apps/web/components/settings/profile-edit/sprite-host-login.tsx",
    "apps/web/e2e/tests/chat/mobile-agent-goal.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-cancel-palette.spec.ts",
    "apps/web/e2e/tests/gitlab/mobile-mr-draft-merge.spec.ts",
    "apps/web/e2e/tests/session/durable-reattachment.spec.ts",
    "apps/web/e2e/tests/settings/mobile-sprite-login.spec.ts",
    "apps/web/e2e/tests/settings/sprite-login-flow.ts",
    "apps/web/e2e/tests/settings/sprite-login.spec.ts",
    "apps/web/src/locales/en/executors.json",
    "apps/web/src/locales/fr/executors.json",
    "apps/web/src/locales/ja/executors.json",
    "apps/web/src/locales/ko/executors.json",
    "apps/web/src/locales/pseudo/executors.json",
    "apps/web/src/locales/pt-pt/executors.json",
    "apps/web/src/locales/zh-cn/executors.json",
    "apps/web/src/locales/zh-hk/executors.json",
    "apps/web/src/locales/zh-tw/executors.json",
    "docs/decisions/2026-12-23-sprites-host-login.md",
    "docs/plans/sprites-github-cli/plan.md",
    "docs/plans/sprites-github-cli/task-01-sprite-login.md",
    "docs/public/executors.md",
    "docs/specs/executors/requirements/sprites-github-cli.md",
    "docs/specs/executors/system-design/sprites-github-cli.md"
  ],
  "scenarios": [
    {
      "id": "fresh",
      "ac": [
        "AC-EXECUTORS-REPOSITORY-BRANCH-004.1"
      ],
      "owner": "01-sprite-push",
      "setup": "Bare file origin, fresh default and saved depth-one main clone, nested task branch",
      "action": "Prepare, check remote refs, push twice with no arguments across two commits and fetch",
      "expected": "No initial publication, matching upstream, correct task tip and unchanged main",
      "check": "TestSpriteGitPushFresh inspects real Git refs and upstream",
      "surfaces": []
    },
    {
      "id": "resume",
      "ac": [
        "AC-EXECUTORS-REPOSITORY-BRANCH-004.2"
      ],
      "owner": "01-sprite-push",
      "setup": "Base-only fetch config, existing remote task ref, dirty files and staged work",
      "action": "Resume twice, push, then repeat setup with detached, switched, custom, wildcard, opt-out and contribution controls",
      "expected": "One effective branch mapping, working upstream, unchanged index and files, no custom routing changes",
      "check": "TestSpriteGitPushResume compares refs, status, file bytes and config before and after repair and retry",
      "surfaces": []
    },
    {
      "id": "auth",
      "ac": [
        "AC-EXECUTORS-REPOSITORY-BRANCH-004.3"
      ],
      "owner": "01-sprite-push",
      "setup": "Isolated child with HTTPS origin, no saved helper and synthetic rotating account",
      "action": "Use noninteractive Git credential fill on fresh and retained launches, rotate, disable and try an unrelated host. Inject push rejection",
      "expected": "Only the authorized github.com request gets the current value, no durable secret or fallback, rejection visible",
      "check": "TestSpriteGitPushAuth checks agent environment behavior, sanitized logs, config and controller isolation",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Start with TestSpriteGitPushAuth. The highest risk is a retained controller
serving stale credentials. Record redacted pass or deny outcomes per host and
launch, never credential output. Confirm the pre-fix tracking failure in
TestSpriteGitPushFresh. Retain the local origin and upstream assertions in
test output. Run the focused suite after wiring both launch paths.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'TestSpriteGitPush|TestSpriteGitHubLaunch' -count=1 -v)
git diff --check
```

### Backend CI regression

The process exit backpressure test now waits for the helper process exit
before measuring the event delivery barrier. This is a test-only fix for
AC-EXECUTORS-SURVIVAL-001.5 and .6. The failure was reproduced with a
temporary overlay that delayed the helper exit by 1.5 seconds.

```bash
(cd apps/backend && go test -p 1 -race -trimpath -tags fts5 ./internal/agentctl/server/process -run 'TestWaitForExitParksTheExitErrorEventOnAFullChannel|TestSend.*Parks.*FullChannel' -count=10 -v)
```

### Browser CI regression

The failing shards exposed test synchronization gaps in the mobile goal and
cancellation journeys and an assertion about a collapsed completed turn
after reconnect. The mobile GitLab toast assertion also matched its
accessibility announcement. The fixes apply to the tests. All seven cases
across the four affected files passed with retries disabled.

### ACP preview fixture regression

Backend shard 4 failed when the mock ACP v2 prompt error missed its
acknowledgment window. The fixture now waits for known prompt errors before
acknowledging the request. An isolated delay reproduced the failure and
passed ten times after the correction. The full mock-agent package passed
with the race detector. No production ACP behavior changed.

```bash
(cd apps/backend && go test -p 1 -race -trimpath ./cmd/mock-agent -count=1)
bash scripts/lint-go-changed apps/backend/cmd/mock-agent/acp_preview_compat.go
```

## Files likely touched

See Scenarios inputs for lifecycle, test and documentation paths.

## Dependencies

The existing named login implementation is present in this checkout. Its
uncommitted files are included in the verification inputs for the combined
change. The push fix changes only Sprite lifecycle code and executor docs.

## Risks

Preserve explicit overrides. Test literal branch names and retry after
configuration write failure. Never use live GitHub credentials in fixtures.

## Parallelism

Sequential.

## Inputs

[Branch requirements](../../specs/executors/requirements/repository-branch-resolution.md)
and [launch design](../../specs/executors/system-design/repository-branch-resolution.md#sprite-task-branch-push).

## Results

```json
[
  {
    "id": "fresh",
    "attempt": 1,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "e770682e89e569d88c189dd6307c78df1e348a85534c8cfc68e8967a7d0356fa",
    "observed": "Both default and saved clones initially rejected plain push. Through a simulated Sprite v2 endpoint, real Git pushed two successive commits to a temporary bare origin, resolved the upstream, preserved main and rejected a non-fast-forward push.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86"
    },
    "verdict": "pass"
  },
  {
    "id": "resume",
    "attempt": 1,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "e770682e89e569d88c189dd6307c78df1e348a85534c8cfc68e8967a7d0356fa",
    "observed": "Repeated repair preserved staged and unstaged bytes and the existing remote branch. A locked config failed and recovered on retry. Switched, detached, excluded, custom routing and explicit opt-out checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86"
    },
    "verdict": "pass"
  },
  {
    "id": "auth",
    "attempt": 1,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "e770682e89e569d88c189dd6307c78df1e348a85534c8cfc68e8967a7d0356fa",
    "observed": "Git credential fill initially exited 128. A fresh agent request and its replacement supplied the respective synthetic token only to GitHub. Disabled and unrelated host lookups failed. The controller and indexed config contained no token.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86"
    },
    "verdict": "pass"
  },
  {
    "id": "fresh",
    "attempt": 2,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "caadd9b055228e11e482faa7b2832f474d7eb738ab2b4dd2224617b464d96752",
    "observed": "Both default and saved clones initially rejected plain push. Through a simulated Sprite v2 endpoint, real Git pushed two successive commits to a temporary bare origin, resolved the upstream, preserved main and rejected a non-fast-forward push.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after updating the login work order receipts. Combined Go regression checks passed and real Git pushed to a temporary repository in a disposable Sprite."
  },
  {
    "id": "resume",
    "attempt": 2,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "caadd9b055228e11e482faa7b2832f474d7eb738ab2b4dd2224617b464d96752",
    "observed": "Repeated repair preserved staged and unstaged bytes and the existing remote branch. A locked config failed and recovered on retry. Switched, detached, excluded, custom routing and explicit opt-out checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after updating the login work order receipts. Combined Go regression checks passed and real Git pushed to a temporary repository in a disposable Sprite."
  },
  {
    "id": "auth",
    "attempt": 2,
    "revision": "472190ae320a33c4dcbeba884ae8aedf833df4d3+dirty",
    "digest": "caadd9b055228e11e482faa7b2832f474d7eb738ab2b4dd2224617b464d96752",
    "observed": "Git credential fill initially exited 128. A fresh agent request and its replacement supplied the respective synthetic token only to GitHub. Disabled and unrelated host lookups failed. The controller and indexed config contained no token.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after updating the login work order receipts. Combined Go regression checks passed and real Git pushed to a temporary repository in a disposable Sprite."
  },
  {
    "id": "fresh",
    "attempt": 3,
    "revision": "80a7fc10d9e37f6d1c7222a16b7e95a244decfd9+dirty",
    "digest": "2b5d25460ff4488c9034b53c564c342a406739326a0d2629edfb5c0514e8e460",
    "observed": "Both default and saved clones initially rejected plain push. Through a simulated Sprite v2 endpoint, real Git pushed two successive commits to a temporary bare origin, resolved the upstream, preserved main and rejected a non-fast-forward push.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352"
    },
    "verdict": "pass",
    "resolution": "Addressed PR review findings in the existing credential and checkout contract. Repeated focused backend checks, settings tests and type checking. Retained desktop and mobile captures of the unchanged selected-account layout."
  },
  {
    "id": "resume",
    "attempt": 3,
    "revision": "80a7fc10d9e37f6d1c7222a16b7e95a244decfd9+dirty",
    "digest": "2b5d25460ff4488c9034b53c564c342a406739326a0d2629edfb5c0514e8e460",
    "observed": "Repeated repair preserved staged and unstaged bytes and the existing remote branch. A locked config failed and recovered on retry. Switched, detached, excluded, custom routing and explicit opt-out checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352"
    },
    "verdict": "pass",
    "resolution": "Addressed PR review findings in the existing credential and checkout contract. Repeated focused backend checks, settings tests and type checking. Retained desktop and mobile captures of the unchanged selected-account layout."
  },
  {
    "id": "auth",
    "attempt": 3,
    "revision": "80a7fc10d9e37f6d1c7222a16b7e95a244decfd9+dirty",
    "digest": "2b5d25460ff4488c9034b53c564c342a406739326a0d2629edfb5c0514e8e460",
    "observed": "Git credential fill initially exited 128. A fresh agent request and its replacement supplied the respective synthetic token only to GitHub. Disabled and unrelated host lookups failed. The controller and indexed config contained no token.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/push/red.txt": "c9a536df0b74e05eff1874f3d98f83e5ea4eaf6d7da3721e1bd8c7df47a35528",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/suite.txt": "e35f937d84843ca71601efa45a5f32deaeed1eccedd8348210713aa6126ba59a",
      "/root/.cache/kdev-control/runs/81dd-sprite/push/related.txt": "03f2e0984bfa592194ad72c01c02675a0dd351a28cd39bfd7459d1de45339a86",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/go.txt": "53735a3549dd61f635c1ba1c2a6f3aa3cdedfa7bf9b2da5b71ef9079d3e21654",
      "/root/.cache/kdev-control/runs/81dd-sprite/pr/web.txt": "d62423ee455fba141f370f4d05a0bf7e8dc219db0de950e7e0d07ec063f23b4b",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/host.txt": "23a8c4bfd9f4b6187092fa5ccfa89dd22629083e4121f36a15ad4ca1c57aade4",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/web.txt": "7e03a5860c34ddf2e37d04ae7d96987c9f4c92fded4635b6d34d6fe8bb955a38",
      "/root/.cache/kdev-control/runs/81dd-sprite/fixup/backend.txt": "02118d69cab006ca85ad1f26637e62b62e65969761193569912f2f901d780352"
    },
    "verdict": "pass",
    "resolution": "Addressed PR review findings in the existing credential and checkout contract. Repeated focused backend checks, settings tests and type checking. Retained desktop and mobile captures of the unchanged selected-account layout."
  },
  {
    "id": "fresh",
    "attempt": 4,
    "revision": "99ca29344a00942621b3eb6e640dbb3e1482014d+dirty",
    "digest": "242e0b7095c576ae2432065775cfdf0b62536e91cc9f7a851b94fadbec066128",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current main and corrected the backend static check findings. Repeated the Go and settings regression suites."
  },
  {
    "id": "resume",
    "attempt": 4,
    "revision": "99ca29344a00942621b3eb6e640dbb3e1482014d+dirty",
    "digest": "242e0b7095c576ae2432065775cfdf0b62536e91cc9f7a851b94fadbec066128",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current main and corrected the backend static check findings. Repeated the Go and settings regression suites."
  },
  {
    "id": "auth",
    "attempt": 4,
    "revision": "99ca29344a00942621b3eb6e640dbb3e1482014d+dirty",
    "digest": "242e0b7095c576ae2432065775cfdf0b62536e91cc9f7a851b94fadbec066128",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a"
    },
    "verdict": "pass",
    "resolution": "Rebased onto current main and corrected the backend static check findings. Repeated the Go and settings regression suites."
  },
  {
    "id": "fresh",
    "attempt": 5,
    "revision": "d3d7ec95bb4f04e3465b01722a8c57a8410534d3+dirty",
    "digest": "0bf8564a8a454680ed27754ff5b1a10010869de53f791ecd15c135d868259d59",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe"
    },
    "verdict": "pass",
    "resolution": "Added the backend CI regression to the verification inputs. Production code is unchanged. The isolated delayed-exit probe reproduced the former failure and passed with the fix. Ten repetitions of the related tests passed under the race detector."
  },
  {
    "id": "resume",
    "attempt": 5,
    "revision": "d3d7ec95bb4f04e3465b01722a8c57a8410534d3+dirty",
    "digest": "0bf8564a8a454680ed27754ff5b1a10010869de53f791ecd15c135d868259d59",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe"
    },
    "verdict": "pass",
    "resolution": "Added the backend CI regression to the verification inputs. Production code is unchanged. The isolated delayed-exit probe reproduced the former failure and passed with the fix. Ten repetitions of the related tests passed under the race detector."
  },
  {
    "id": "auth",
    "attempt": 5,
    "revision": "d3d7ec95bb4f04e3465b01722a8c57a8410534d3+dirty",
    "digest": "0bf8564a8a454680ed27754ff5b1a10010869de53f791ecd15c135d868259d59",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe"
    },
    "verdict": "pass",
    "resolution": "Added the backend CI regression to the verification inputs. Production code is unchanged. The isolated delayed-exit probe reproduced the former failure and passed with the fix. Ten repetitions of the related tests passed under the race detector."
  },
  {
    "id": "fresh",
    "attempt": 6,
    "revision": "0ed79721e2d4364904c50b7c023a7e2091b32d88+dirty",
    "digest": "e7ae5aa9be14c7ad81b65920942e3fa5af4bad94892a1d2302f308dd7e4b0994",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt": "9747a72820d68899c44c1bdedb387314ebed5688ae7496f0860361077782f498"
    },
    "verdict": "pass",
    "resolution": "Retained the previous Sprite verification and reran the four browser specs touched by CI remediation. Seven cases passed with retries disabled."
  },
  {
    "id": "resume",
    "attempt": 6,
    "revision": "0ed79721e2d4364904c50b7c023a7e2091b32d88+dirty",
    "digest": "e7ae5aa9be14c7ad81b65920942e3fa5af4bad94892a1d2302f308dd7e4b0994",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt": "9747a72820d68899c44c1bdedb387314ebed5688ae7496f0860361077782f498"
    },
    "verdict": "pass",
    "resolution": "Retained the previous Sprite verification and reran the four browser specs touched by CI remediation. Seven cases passed with retries disabled."
  },
  {
    "id": "auth",
    "attempt": 6,
    "revision": "0ed79721e2d4364904c50b7c023a7e2091b32d88+dirty",
    "digest": "e7ae5aa9be14c7ad81b65920942e3fa5af4bad94892a1d2302f308dd7e4b0994",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt": "9747a72820d68899c44c1bdedb387314ebed5688ae7496f0860361077782f498"
    },
    "verdict": "pass",
    "resolution": "Retained the previous Sprite verification and reran the four browser specs touched by CI remediation. Seven cases passed with retries disabled."
  },
  {
    "id": "fresh",
    "attempt": 7,
    "revision": "a9349c4e9d2882d6889a9b5e237cb3068af7f3ce+dirty",
    "digest": "82d268c35521c86df9b56823e885beca9318a7a9a76a35fffac2640dac5f6a08",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/package.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/lint.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-before.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt": "9747a72820d68899c44c1bdedb387314ebed5688ae7496f0860361077782f498",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-after.txt": "8b0c3a891ebc58bc18e1ed4fcc1bd8e2d3ebcfad2273370b5dcc5d1ea6597af2",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/package.txt": "a4697fe9ea32943e8a0de8eb2f1abeb8938c4e96e7271b7cf26a8a85eabd5238",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-before.txt": "4ddf7dcd3f56de3079f22c39b84310436af0f71f62dbf4dd15568dabc9ac22a7"
    },
    "verdict": "pass",
    "resolution": "Retained the Sprite verification and exercised the mock-agent CI correction with a simulated scheduling delay, full package race tests and scoped lint."
  },
  {
    "id": "resume",
    "attempt": 7,
    "revision": "a9349c4e9d2882d6889a9b5e237cb3068af7f3ce+dirty",
    "digest": "82d268c35521c86df9b56823e885beca9318a7a9a76a35fffac2640dac5f6a08",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/package.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/lint.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-before.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt": "9747a72820d68899c44c1bdedb387314ebed5688ae7496f0860361077782f498",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-after.txt": "8b0c3a891ebc58bc18e1ed4fcc1bd8e2d3ebcfad2273370b5dcc5d1ea6597af2",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/package.txt": "a4697fe9ea32943e8a0de8eb2f1abeb8938c4e96e7271b7cf26a8a85eabd5238",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-before.txt": "4ddf7dcd3f56de3079f22c39b84310436af0f71f62dbf4dd15568dabc9ac22a7"
    },
    "verdict": "pass",
    "resolution": "Retained the Sprite verification and exercised the mock-agent CI correction with a simulated scheduling delay, full package race tests and scoped lint."
  },
  {
    "id": "auth",
    "attempt": 7,
    "revision": "a9349c4e9d2882d6889a9b5e237cb3068af7f3ce+dirty",
    "digest": "82d268c35521c86df9b56823e885beca9318a7a9a76a35fffac2640dac5f6a08",
    "observed": "Focused backend regressions and profile tests passed on the rebased candidate. Account selection and visible layout matched prior Playwright coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-after.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/package.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/lint.txt",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-before.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/web.txt": "82049df24b01a152416d9a82801462425383fb18c002e9ffcafdf47eae1b7fa5",
      "/root/.cache/kdev-control/runs/81dd-sprite/rebase/backend.txt": "6c200b49b6c8562dfb4a8ba68ddfcd1da55470e77d59512b92e36de0607fd34a",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-before.txt": "11022a41efe3afdf43b196c6ce28d87a8fed99f127157670dbe8d7fd2cc61645",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/slow-after.txt": "20790c96b9079ea43e0858f0f9fa2477b1e680b6b612027d396dc4906d89ceae",
      "/root/.cache/kdev-control/runs/81dd-sprite/ci-fix/race.txt": "d04ec2656b3043eb0254af0c712e774f0b6524f4373ce69193d9d4d872ec00fe",
      "/root/.cache/kdev-control/runs/81dd-sprite/browser-ci-fix/playwright.txt": "9747a72820d68899c44c1bdedb387314ebed5688ae7496f0860361077782f498",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-after.txt": "8b0c3a891ebc58bc18e1ed4fcc1bd8e2d3ebcfad2273370b5dcc5d1ea6597af2",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/package.txt": "a4697fe9ea32943e8a0de8eb2f1abeb8938c4e96e7271b7cf26a8a85eabd5238",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/81dd-sprite/mock-ci/delayed-before.txt": "4ddf7dcd3f56de3079f22c39b84310436af0f71f62dbf4dd15568dabc9ac22a7"
    },
    "verdict": "pass",
    "resolution": "Retained the Sprite verification and exercised the mock-agent CI correction with a simulated scheduling delay, full package race tests and scoped lint."
  }
]
```
