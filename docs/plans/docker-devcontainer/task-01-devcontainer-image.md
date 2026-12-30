---
id: "01-devcontainer-image"
specification_version: 1
title: "Build and use the repository's development container"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-DEVCONTAINER-001
  - REQ-EXECUTORS-DEVCONTAINER-002
  - REQ-EXECUTORS-DEVCONTAINER-003
acceptance_criteria:
  - AC-EXECUTORS-DEVCONTAINER-001.1
  - AC-EXECUTORS-DEVCONTAINER-001.2
  - AC-EXECUTORS-DEVCONTAINER-001.3
  - AC-EXECUTORS-DEVCONTAINER-001.4
  - AC-EXECUTORS-DEVCONTAINER-001.5
  - AC-EXECUTORS-DEVCONTAINER-001.6
  - AC-EXECUTORS-DEVCONTAINER-001.7
  - AC-EXECUTORS-DEVCONTAINER-001.8
  - AC-EXECUTORS-DEVCONTAINER-001.9
  - AC-EXECUTORS-DEVCONTAINER-002.1
  - AC-EXECUTORS-DEVCONTAINER-002.2
  - AC-EXECUTORS-DEVCONTAINER-002.3
  - AC-EXECUTORS-DEVCONTAINER-003.1
  - AC-EXECUTORS-DEVCONTAINER-003.2
  - AC-EXECUTORS-DEVCONTAINER-003.3
  - AC-EXECUTORS-DEVCONTAINER-003.4
system_design:
  - ../../specs/executors/system-design/docker-devcontainer.md
---

# Task 01: Build and Use the Repository's Development Container

## Summary

A Docker profile with the option enabled starts each task in its own container
from an image that the repository describes.

## In scope

- Parse the supported subset and refuse the rest.
- Read configuration and build context from the base commit.
- Build, reuse and, on request, rebuild the image through the Engine API.
- Run the setup commands after the checkout.
- Add the option and the rebuild to the profile editor, with translations.
- Document the subset, its limits and the rebuild.

## Out of scope

- Features, Compose and image metadata labels.
- Overrides for refused properties.
- Removing old images.

## Acceptance

- Two tasks of one repository share an image and have separate containers.
- The image and the list of commands come from the base commit that the task's
  creator selects. Code of the pull request can still change scripts that those
  commands call.
- A configuration Kandev cannot apply fails the launch and names the property.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6308.json",
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/agent/devcontainer/config.go",
    "apps/backend/internal/agent/devcontainer/devcontainer_test.go",
    "apps/backend/internal/agent/devcontainer/image.go",
    "apps/backend/internal/agent/devcontainer/source.go",
    "apps/backend/internal/agent/docker/client.go",
    "apps/backend/internal/agent/docker/client_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/docker_devcontainer.go",
    "apps/backend/internal/agent/runtime/lifecycle/docker_devcontainer_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/docker_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/common/gitbase/materialize.go",
    "apps/backend/internal/mcp/handlers/config_executor_devcontainer_test.go",
    "apps/backend/internal/mcp/handlers/config_executor_handlers.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_clone_transport_test.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_comparison_target_test.go",
    "apps/backend/internal/orchestrator/executor/executor_state.go",
    "apps/backend/internal/orchestrator/executor/executor_state_test.go",
    "apps/backend/internal/repoclone/clone.go",
    "apps/backend/internal/repoclone/clone_files_of_branch_test.go",
    "apps/backend/internal/repoclone/clone_pr_refresh_test.go",
    "apps/backend/internal/repoclone/remote_state.go",
    "apps/backend/internal/task/handlers/executor_ownership_errors.go",
    "apps/backend/internal/task/models/executor_profile_devcontainer.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/executor_profile_script_update.go",
    "apps/backend/internal/task/service/executor_devcontainer_admin_test.go",
    "apps/backend/internal/task/service/executor_ownership.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/web/app/settings/executors/[profileId]/page.tsx",
    "apps/web/app/settings/executors/new/[type]/page.tsx",
    "apps/web/components/settings/plugin-executor-credentials.ts",
    "apps/web/components/settings/profile-edit/build-create-profile-config.test.ts",
    "apps/web/components/settings/profile-edit/build-create-profile-config.ts",
    "apps/web/components/settings/profile-edit/devcontainer-card.test.tsx",
    "apps/web/components/settings/profile-edit/devcontainer-card.tsx",
    "apps/web/components/settings/profile-edit/profile-runtime-sections.tsx",
    "apps/web/components/settings/profile-edit/serialize-executor-config.test.ts",
    "apps/web/components/settings/profile-edit/serialize-executor-config.ts",
    "apps/web/components/settings/profile-edit/use-devcontainer-form-state.test.tsx",
    "apps/web/components/settings/profile-edit/use-devcontainer-form-state.ts",
    "apps/web/components/settings/profile-edit/use-llm-proxy-bindings-state.test.tsx",
    "apps/web/components/settings/profile-edit/use-profile-runtime-form-state.ts",
    "apps/web/e2e/README.md",
    "apps/web/e2e/helpers/devcontainer-scenario.ts",
    "apps/web/e2e/tests/docker/docker-devcontainer.spec.ts",
    "apps/web/e2e/tests/remote-docker/remote-docker-devcontainer.spec.ts",
    "apps/web/e2e/tests/settings/devcontainer-profile-helpers.ts",
    "apps/web/e2e/tests/settings/devcontainer-profile.spec.ts",
    "apps/web/e2e/tests/settings/mobile-devcontainer-profile.spec.ts",
    "apps/web/src/locales/en/executors.json",
    "apps/web/src/locales/fr/executors.json",
    "apps/web/src/locales/ja/executors.json",
    "apps/web/src/locales/ko/executors.json",
    "apps/web/src/locales/pseudo/executors.json",
    "apps/web/src/locales/pt-pt/executors.json",
    "apps/web/src/locales/zh-cn/executors.json",
    "apps/web/src/locales/zh-hk/executors.json",
    "apps/web/src/locales/zh-tw/executors.json",
    "docs/public/executors.md",
    "docs/specs/executors/README.md"
  ],
  "scenarios": [
    {
      "id": "launch-rules",
      "ac": [
        "AC-EXECUTORS-DEVCONTAINER-001.1",
        "AC-EXECUTORS-DEVCONTAINER-001.2",
        "AC-EXECUTORS-DEVCONTAINER-001.3",
        "AC-EXECUTORS-DEVCONTAINER-001.4",
        "AC-EXECUTORS-DEVCONTAINER-001.5",
        "AC-EXECUTORS-DEVCONTAINER-001.6",
        "AC-EXECUTORS-DEVCONTAINER-001.7",
        "AC-EXECUTORS-DEVCONTAINER-001.8",
        "AC-EXECUTORS-DEVCONTAINER-001.9",
        "AC-EXECUTORS-DEVCONTAINER-002.1",
        "AC-EXECUTORS-DEVCONTAINER-002.2",
        "AC-EXECUTORS-DEVCONTAINER-002.3",
        "AC-EXECUTORS-DEVCONTAINER-003.1",
        "AC-EXECUTORS-DEVCONTAINER-003.2",
        "AC-EXECUTORS-DEVCONTAINER-003.3"
      ],
      "owner": "01-devcontainer-image",
      "setup": "Repositories with supported, refused and missing configurations, a stale clone, a fork's pull request and profiles of administrators and other users",
      "action": "Resolve the base commit, parse the configuration, build the image and save the profile option",
      "expected": "The base commit decides the image and the commands. Unsupported properties, failed builds and failed refreshes stop the launch. A failed setup command does not.",
      "check": "The Go packages below",
      "surfaces": []
    },
    {
      "id": "profile-option",
      "ac": [
        "AC-EXECUTORS-DEVCONTAINER-001.2",
        "AC-EXECUTORS-DEVCONTAINER-003.4"
      ],
      "owner": "01-devcontainer-image",
      "setup": "A Docker profile without the option",
      "action": "Turn the option on, save, request a rebuild, save and reload",
      "expected": "The profile keeps the option and the rebuild request. The card is usable by touch.",
      "check": "The settings unit tests and both Playwright profile specs below",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "containers",
      "ac": [
        "AC-EXECUTORS-DEVCONTAINER-001.1",
        "AC-EXECUTORS-DEVCONTAINER-001.5",
        "AC-EXECUTORS-DEVCONTAINER-001.7",
        "AC-EXECUTORS-DEVCONTAINER-002.1",
        "AC-EXECUTORS-DEVCONTAINER-003.1",
        "AC-EXECUTORS-DEVCONTAINER-003.3"
      ],
      "owner": "01-devcontainer-image",
      "setup": "A local and a remote Docker daemon and a repository whose base branch changes between tasks",
      "action": "Launch tasks, request a rebuild, switch to a plain Debian image and to a refused property",
      "expected": "Tasks share an image and have separate containers. The setup command ran. The rebuild ignores cached layers. The refused property fails the launch.",
      "check": "The container specs below",
      "surfaces": []
    }
  ]
}
```

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 -timeout 40m ./internal/task/repository/sqlite ./internal/task/models ./internal/common/gitbase ./internal/agent/devcontainer/... ./internal/agent/docker/... ./internal/agent/runtime/lifecycle/... ./internal/mcp/handlers/... ./internal/orchestrator/executor/... ./internal/repoclone/... ./internal/task/service/... ./internal/task/handlers/... ./internal/backendapp/...)
(cd apps/web && pnpm exec vitest run components/settings)
(cd apps/web && pnpm e2e:run e2e/tests/settings/devcontainer-profile.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-devcontainer-profile.spec.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/docker/docker-devcontainer.spec.ts tests/docker/docker-launch.spec.ts tests/remote-docker)
```

## ASCII UI preview

[UI-01](plan.md#ascii-ui-preview): the card with the switch, the note and the
rebuild button.

## Likely files

- `apps/backend/internal/agent/devcontainer/`
- `apps/backend/internal/agent/runtime/lifecycle/docker_devcontainer.go`
- `apps/backend/internal/agent/docker/client.go`
- `apps/web/components/settings/profile-edit/devcontainer-card.tsx`
- `docs/public/executors.md`

## Results

```json
[
  {
    "id": "launch-rules",
    "attempt": 1,
    "revision": "3d86d5c23653e163f71b9e47be6c0cf027a1c908 with the changes of the commit that adds this record",
    "observed": "All eight package groups pass and golangci-lint reports no issues.",
    "digest": "71785d83b3f666e04c147938049313bf9be41b8fdb75b00457c931b1dd1fe574",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log": "a76999dae136370508a5e07436b97f3a7c33dbb54974985c91d6e033e3f51d94"
    }
  },
  {
    "id": "profile-option",
    "attempt": 1,
    "revision": "3d86d5c23653e163f71b9e47be6c0cf027a1c908 with the changes of the commit that adds this record",
    "observed": "364 test files with 2708 tests pass. The desktop and the phone journey pass, as do the type check, oxlint and Prettier.",
    "digest": "71785d83b3f666e04c147938049313bf9be41b8fdb75b00457c931b1dd1fe574",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The switch, the note and the button are legible and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The text wraps, the switch and the button have touch size and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log": "6b8442b1fe0f9ad1cf2f9e527a3168ac649d1bd16de49b7410bfcc0930c84617",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log": "704fff4b5f7fc39b89f4f2b0fdc241681d20eabd91c4b836593e572eb6374b56",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log": "ce54160fb4e4934e35bdb40a0cd9a076db6fe1770c501c7020ede6624d1d6077",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png": "ed5deed77e51594f91de8cb05d06573370d4b86511ed4fbe43a2a2808c3f66ee",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png": "3e5dc0d25ad05dddf09c788b37cd7f963fda4b3766013d3e0fd2df8a51585197",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log": "0be7f4b7df04b91eb4edff423e619189c8354349010d3a445e29a0f45915f85e",
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log": "fc51df7dfb1b1392d720bb2227b1e0e88729a08e9e82035aa8983013b53f0a36"
    }
  },
  {
    "id": "containers",
    "attempt": 1,
    "revision": "3d86d5c23653e163f71b9e47be6c0cf027a1c908 with the changes of the commit that adds this record",
    "observed": "30 tests pass and one that upstream skips stays skipped, against Docker Engine 29 on Linux amd64.",
    "digest": "71785d83b3f666e04c147938049313bf9be41b8fdb75b00457c931b1dd1fe574",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log": "3e9aacc9d454f323f84f472d96e5a1ba7434177e2b54fe1ede61feb8b3ab1cbb"
    }
  },
  {
    "id": "launch-rules",
    "attempt": 2,
    "revision": "b436a2c186ff656baff71780cff7b9749397e383 with the changes of the commit that adds this record",
    "observed": "Every listed package passes and golangci-lint reports no issues.",
    "digest": "d8e72ce7bf3f1d0cf1b58fe139c473fedc122b22aa9d88406173535f8e6418c9",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log": "9337405dba6ea528cea94fce49bb7c89b1748d2857992e79ff9f5b4802d0424d"
    },
    "resolution": "Repeated after the second review: setup runs after an early exit, a resume keeps the pull request's target, managed clones ignore stale local branches, and a stale save cannot turn the option on again."
  },
  {
    "id": "profile-option",
    "attempt": 2,
    "revision": "b436a2c186ff656baff71780cff7b9749397e383 with the changes of the commit that adds this record",
    "observed": "365 test files with 2709 tests pass. The desktop and the phone journey pass, as do the type check, oxlint and Prettier.",
    "digest": "d8e72ce7bf3f1d0cf1b58fe139c473fedc122b22aa9d88406173535f8e6418c9",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The switch, the note and the button are legible and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The text wraps, the switch and the button have touch size and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log": "7996d4795e761bdf960c157877d77dab6eb41dc665aca103b2370cdaa24ee3c2",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log": "704fff4b5f7fc39b89f4f2b0fdc241681d20eabd91c4b836593e572eb6374b56",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log": "62e08524dd1ffe0e39b4b2e18446a2067ad0b37b8849c56e58188385b995b8a2",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png": "ed5deed77e51594f91de8cb05d06573370d4b86511ed4fbe43a2a2808c3f66ee",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png": "3e5dc0d25ad05dddf09c788b37cd7f963fda4b3766013d3e0fd2df8a51585197",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log": "0be7f4b7df04b91eb4edff423e619189c8354349010d3a445e29a0f45915f85e",
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log": "dfb129a27a6a82abe371d94aaf268528fe9ca88187bd24621b6982577c8c0989"
    },
    "resolution": "Repeated after the second review: the card disables what only an administrator may save."
  },
  {
    "id": "containers",
    "attempt": 2,
    "revision": "b436a2c186ff656baff71780cff7b9749397e383 with the changes of the commit that adds this record",
    "observed": "30 tests pass and one that upstream skips stays skipped, against Docker Engine 29 on Linux amd64.",
    "digest": "d8e72ce7bf3f1d0cf1b58fe139c473fedc122b22aa9d88406173535f8e6418c9",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log": "4fe3bef46bdd6747c654b2d6eb4aac3bf62af5bc37873255b52062e8e52388e7"
    },
    "resolution": "Repeated after the second review, because the setup commands are added to the prepare script in another way."
  },
  {
    "id": "launch-rules",
    "attempt": 3,
    "revision": "755053872fe1d9e05cedf4c4004c07029bc4a769 with the changes of the commit that adds this record",
    "observed": "Every listed package passes and golangci-lint reports no issues.",
    "digest": "a40aeb2ede2a78e629c7572092d9c6024e76c66ad52e02fa4a0db7650ce36607",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log": "477938d2864a668de60b834dc1b1fe57441a39baf2aaff4d8cda7d5a23c7f01f"
    },
    "resolution": "Repeated, because the setup commands of a pull request start without the GitHub variables."
  },
  {
    "id": "profile-option",
    "attempt": 3,
    "revision": "755053872fe1d9e05cedf4c4004c07029bc4a769 with the changes of the commit that adds this record",
    "observed": "365 test files with 2709 tests pass. The desktop and the phone journey pass, as do the type check, oxlint and Prettier.",
    "digest": "a40aeb2ede2a78e629c7572092d9c6024e76c66ad52e02fa4a0db7650ce36607",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The switch, the note and the button are legible and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The text wraps, the switch and the button have touch size and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log": "19ef4468faa59538c4470cfc47713accc0e46a1fc98b87311287685c9dc7608b",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log": "704fff4b5f7fc39b89f4f2b0fdc241681d20eabd91c4b836593e572eb6374b56",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log": "80180b9aaa329f16b2eb3718e4d6c2d16f226835d7b15dfa665e9f57f990fada",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png": "ed5deed77e51594f91de8cb05d06573370d4b86511ed4fbe43a2a2808c3f66ee",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png": "3e5dc0d25ad05dddf09c788b37cd7f963fda4b3766013d3e0fd2df8a51585197",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log": "0be7f4b7df04b91eb4edff423e619189c8354349010d3a445e29a0f45915f85e",
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log": "123567b3e012e3b426576e1940acde21628b470cd863c3e29f65de783f103617"
    },
    "resolution": "Repeated, because the setup commands of a pull request start without the GitHub variables."
  },
  {
    "id": "containers",
    "attempt": 3,
    "revision": "755053872fe1d9e05cedf4c4004c07029bc4a769 with the changes of the commit that adds this record",
    "observed": "30 tests pass and one that upstream skips stays skipped, against Docker Engine 29 on Linux amd64.",
    "digest": "a40aeb2ede2a78e629c7572092d9c6024e76c66ad52e02fa4a0db7650ce36607",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log": "bae9f39b794c8d53ba82791e816b382fec71f77fafd4b055a296b6ccf19fb402"
    },
    "resolution": "Repeated, because the setup commands of a pull request start without the GitHub variables."
  },
  {
    "id": "launch-rules",
    "attempt": 4,
    "revision": "1af6e2761fa167ac41b630d7b19e077edcaafa46",
    "observed": "Every listed package passes and golangci-lint reports no issues.",
    "digest": "0334772fd06e82ac1652377621d233a232f40e3544f180fd0a7c40992e32270a",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log": "477938d2864a668de60b834dc1b1fe57441a39baf2aaff4d8cda7d5a23c7f01f"
    },
    "resolution": "Not run again: the results of attempt 3 are reused, because only the wording of the system design changed."
  },
  {
    "id": "profile-option",
    "attempt": 4,
    "revision": "1af6e2761fa167ac41b630d7b19e077edcaafa46",
    "observed": "365 test files with 2709 tests pass. The desktop and the phone journey pass, as do the type check, oxlint and Prettier.",
    "digest": "0334772fd06e82ac1652377621d233a232f40e3544f180fd0a7c40992e32270a",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The switch, the note and the button are legible and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The text wraps, the switch and the button have touch size and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log": "19ef4468faa59538c4470cfc47713accc0e46a1fc98b87311287685c9dc7608b",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log": "704fff4b5f7fc39b89f4f2b0fdc241681d20eabd91c4b836593e572eb6374b56",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log": "80180b9aaa329f16b2eb3718e4d6c2d16f226835d7b15dfa665e9f57f990fada",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png": "ed5deed77e51594f91de8cb05d06573370d4b86511ed4fbe43a2a2808c3f66ee",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png": "3e5dc0d25ad05dddf09c788b37cd7f963fda4b3766013d3e0fd2df8a51585197",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log": "0be7f4b7df04b91eb4edff423e619189c8354349010d3a445e29a0f45915f85e",
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log": "123567b3e012e3b426576e1940acde21628b470cd863c3e29f65de783f103617"
    },
    "resolution": "Not run again: the results of attempt 3 are reused, because only the wording of the system design changed."
  },
  {
    "id": "containers",
    "attempt": 4,
    "revision": "1af6e2761fa167ac41b630d7b19e077edcaafa46",
    "observed": "30 tests pass and one that upstream skips stays skipped, against Docker Engine 29 on Linux amd64.",
    "digest": "0334772fd06e82ac1652377621d233a232f40e3544f180fd0a7c40992e32270a",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log": "bae9f39b794c8d53ba82791e816b382fec71f77fafd4b055a296b6ccf19fb402"
    },
    "resolution": "Not run again: the results of attempt 3 are reused, because only the wording of the system design changed."
  },
  {
    "id": "launch-rules",
    "attempt": 5,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd with the changes of the commit that adds this record",
    "observed": "Every listed package passes and golangci-lint reports no issues.",
    "digest": "deccbf41ea50da41e3284f934e428844a7d1d589c9a2484f8a78a6a5376096f3",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log": "1470346f620f0a21bb8c5e030d49ebc2441e08db2272974d307b343fec67e1f8"
    },
    "resolution": "Repeated on a newer main, with a corrected warning for a clone that could not be updated."
  },
  {
    "id": "profile-option",
    "attempt": 5,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd with the changes of the commit that adds this record",
    "observed": "365 test files with 2709 tests pass. The desktop and the phone journey pass, as do the type check, oxlint and Prettier.",
    "digest": "deccbf41ea50da41e3284f934e428844a7d1d589c9a2484f8a78a6a5376096f3",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The switch, the note and the button are legible and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The text wraps, the switch and the button have touch size and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log": "b647c1831157c7e4a206d2efdd4b161a3c5f087983797dc8aac38a3e870dc617",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log": "704fff4b5f7fc39b89f4f2b0fdc241681d20eabd91c4b836593e572eb6374b56",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log": "0841d36b49dc1a8a3ff8cfce4094ab14c6d1c2f1fa7b5bcd75eb0f9ee4299c3b",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png": "ed5deed77e51594f91de8cb05d06573370d4b86511ed4fbe43a2a2808c3f66ee",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png": "3e5dc0d25ad05dddf09c788b37cd7f963fda4b3766013d3e0fd2df8a51585197",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log": "0be7f4b7df04b91eb4edff423e619189c8354349010d3a445e29a0f45915f85e",
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log": "735d7e3b5b16141507393c12854fa22380f232b5bab2b43e5799123a41b32737"
    },
    "resolution": "Repeated on a newer main, with a corrected warning for a clone that could not be updated."
  },
  {
    "id": "containers",
    "attempt": 5,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd with the changes of the commit that adds this record",
    "observed": "30 tests pass and one that upstream skips stays skipped, against Docker Engine 29 on Linux amd64.",
    "digest": "deccbf41ea50da41e3284f934e428844a7d1d589c9a2484f8a78a6a5376096f3",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log": "ec471b0c2ea6097a91e15d029404ec358ac94490fddb9d600718eaf873bacd40"
    },
    "resolution": "Repeated on a newer main, with a corrected warning for a clone that could not be updated."
  },
  {
    "id": "launch-rules",
    "attempt": 6,
    "revision": "a3a6045fdde3b2bcfc53d9adbb9f563ac9d52c57 with the changes of the commit that adds this record",
    "observed": "Every listed package passes and golangci-lint reports no issues.",
    "digest": "86e71620edf9481ee4a4220f00ff85f2b18a31ec44b0a4c71ff27829d0a995e6",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log": "28240ea6de286bbd4e47ed7a578e0fbcd3b84009e4fc18754a969642377b08b5"
    },
    "resolution": "Repeated after a review finding: the files of the base branch are now downloaded with the provider's credentials when the clone has none."
  },
  {
    "id": "profile-option",
    "attempt": 6,
    "revision": "a3a6045fdde3b2bcfc53d9adbb9f563ac9d52c57 with the changes of the commit that adds this record",
    "observed": "365 test files with 2709 tests pass. The desktop and the phone journey pass, as do the type check, oxlint and Prettier.",
    "digest": "86e71620edf9481ee4a4220f00ff85f2b18a31ec44b0a4c71ff27829d0a995e6",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The switch, the note and the button are legible and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The text wraps, the switch and the button have touch size and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log": "e293f9af1c899a63c01c4e4e04b616049bd1df41a1113d09633b4ce9a5172a8f",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log": "704fff4b5f7fc39b89f4f2b0fdc241681d20eabd91c4b836593e572eb6374b56",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log": "b4db67397bf4f981b987ac3971a0ccd14e663b2f29999aa6f8bef1e03393c46f",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png": "ed5deed77e51594f91de8cb05d06573370d4b86511ed4fbe43a2a2808c3f66ee",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png": "3e5dc0d25ad05dddf09c788b37cd7f963fda4b3766013d3e0fd2df8a51585197",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log": "0be7f4b7df04b91eb4edff423e619189c8354349010d3a445e29a0f45915f85e",
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log": "7c2f79a8c1a78585825664f3931504940a6586b9b655ecb90d0b398d403d2e7b"
    },
    "resolution": "Repeated after a review finding: the files of the base branch are now downloaded with the provider's credentials when the clone has none."
  },
  {
    "id": "containers",
    "attempt": 6,
    "revision": "a3a6045fdde3b2bcfc53d9adbb9f563ac9d52c57 with the changes of the commit that adds this record",
    "observed": "30 tests pass and one that upstream skips stays skipped, against Docker Engine 29 on Linux amd64.",
    "digest": "86e71620edf9481ee4a4220f00ff85f2b18a31ec44b0a4c71ff27829d0a995e6",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log": "8213d7f456aa6c4854c087d8ae1f3f111cd1b71695a1b3db5b6588f35c908a40"
    },
    "resolution": "Repeated after a review finding: the files of the base branch are now downloaded with the provider's credentials when the clone has none."
  },
  {
    "id": "launch-rules",
    "attempt": 7,
    "revision": "783459cd4b526f365343ab0788e9a5434c1b4da6 with the changes of the commit that adds this record",
    "observed": "Every listed package passes and golangci-lint reports no issues.",
    "digest": "52894e655623f1372db9a0162f70c5eab004b7f615d7b4c46e986b41a1df3c01",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/docker-devcontainer/go.log": "f9fa3ca6bb28a323552623e518c3b5e65e8ac6c978d86366e9a474d58df2888d"
    },
    "resolution": "Repeated on a newer main after the last review findings: .dockerignore applies, a pull request's target is read from the clone's own origin, every unknown property is refused, a resume refreshes the session's repository, and each container journey builds its own images."
  },
  {
    "id": "profile-option",
    "attempt": 7,
    "revision": "783459cd4b526f365343ab0788e9a5434c1b4da6 with the changes of the commit that adds this record",
    "observed": "365 test files with 2713 tests pass. The desktop and the phone journey pass, as do the type check, oxlint and Prettier.",
    "digest": "52894e655623f1372db9a0162f70c5eab004b7f615d7b4c46e986b41a1df3c01",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The switch, the note and the button are legible and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png",
        "simplicity": "One card with a switch, one note and one button.",
        "visual": "The text wraps, the switch and the button have touch size and nothing overflows.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/desktop.log": "1c7fe3d24cbfa94b3eb17acbfab61758ff59408ffbdd3b506fa7b67a45c77255",
      "~/.cache/kdev-control/runs/docker-devcontainer/lint.log": "704fff4b5f7fc39b89f4f2b0fdc241681d20eabd91c4b836593e572eb6374b56",
      "~/.cache/kdev-control/runs/docker-devcontainer/mobile.log": "e6cec39f8a880ea1cd91b6f474f5ef95f974437be8ca0e1cfc199f448f7715bb",
      "~/.cache/kdev-control/runs/docker-devcontainer/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-desktop.png": "ed5deed77e51594f91de8cb05d06573370d4b86511ed4fbe43a2a2808c3f66ee",
      "~/.cache/kdev-control/runs/docker-devcontainer/profile-phone.png": "3e5dc0d25ad05dddf09c788b37cd7f963fda4b3766013d3e0fd2df8a51585197",
      "~/.cache/kdev-control/runs/docker-devcontainer/typecheck.log": "c866a7221cddfc278d944e61f3eb82be7959a899e900fdd5f0232f05e10bf129",
      "~/.cache/kdev-control/runs/docker-devcontainer/vitest.log": "da627654bf951a41d5399c0ee2b2fdb076376cb53e0bda243a00e54febb8717a"
    },
    "resolution": "Repeated on a newer main after the last review findings: .dockerignore applies, a pull request's target is read from the clone's own origin, every unknown property is refused, a resume refreshes the session's repository, and each container journey builds its own images."
  },
  {
    "id": "containers",
    "attempt": 7,
    "revision": "783459cd4b526f365343ab0788e9a5434c1b4da6 with the changes of the commit that adds this record",
    "observed": "30 tests pass and one that upstream skips stays skipped, against Docker Engine 29 on Linux amd64.",
    "digest": "52894e655623f1372db9a0162f70c5eab004b7f615d7b4c46e986b41a1df3c01",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/docker-devcontainer/containers.log": "d97df70121fec4a19aa84f3e7afc5f13e5fede29e7970453a970e6b8a05d0057"
    },
    "resolution": "Repeated on a newer main after the last review findings: .dockerignore applies, a pull request's target is read from the clone's own origin, every unknown property is refused, a resume refreshes the session's repository, and each container journey builds its own images."
  }
]
```

Run on 2026-12-28. An earlier revision, before the review of the pull request,
was also run on arm64:

- The container journey passes for Remote Docker against Docker Engine 28.0.4.
  For Local Docker it passes only with the arm64 `agentctl` in the place of the
  amd64 one, because that executor always requested the amd64 helper then
  (#6312, fixed on main by #6323).
- A manual run with Claude Code passes on a Raspberry Pi 5, with Remote Docker
  over SSH to rootless Podman 5.4.2.
