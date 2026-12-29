---
created: 2026-12-29
status: implemented
requirements:
  - REQ-EXECUTORS-STORAGE-001
system_design:
  - ../../specs/executors/system-design/docker-storage-bounds.md
legacy_specs: []
---


# Implementation Plan: Docker memory limit

## Overview

Deliver [issue 6440](https://github.com/kdlbs/kandev/issues/6440): an optional
memory limit in Local Docker and Remote Docker profiles. One vertical work order
is enough because the setting follows the existing storage limits end to end.

## Cause

`buildContainerConfigWithContext` in `lifecycle/container.go` always uses the agent
definition's `ResourceLimits.MemoryMB`, which is 4096 for every built-in agent.
No profile key reaches that value.

## Scope

### In scope

- `docker_memory_limit` from the profile editor to the container request.
- Renaming the card from "Storage limits" to "Container limits".
- Editor validation for all four limits, and hints that name each default
  (AC-EXECUTORS-STORAGE-001.10).
- The public executor reference.

### Out of scope

- CPU and swap limits, and limits for other executors.
- Changing a running container or the 4 GiB default.
- Publication is deferred to the assigned PR step.

## Technical approach

Follow `docker_tmp_size` through each layer:

1. Backend: add `MetadataKeyDockerMemoryLimit` to the persistent and
   profile-authoritative keys. Parse it in `buildDockerContainerConfig` with a
   helper shared with `/tmp`. A positive value replaces the agent's limit.
2. Web: add the field to the form state, serializer, card and section types.
3. Locales and `docs/public/executors.md`.

The issue's patch applies cleanly on `f05cdd1e91` and has this shape. Its
backend tests and i18n check passed here, as did the profile-edit component tests.
It was reverted. Start from it and add:

| Gap in the patch | Addition |
|---|---|
| Reset and refresh tests ignore the new field | Extend `executor-profile-reset.test.tsx` |
| Phone test ignores the new field | Extend `mobile-docker-storage-limits.spec.ts` |
| Clearing after save is checked only for `/tmp` | Clear the memory limit in the desktop test |
| Japanese note has a stray space after 「空欄の場合は」 | Remove it |
| Traditional Chinese and pseudo text written by hand | Regenerate with the repository scripts and keep only the relevant keys |

Keep internal names such as `DockerStorageLimitsCard`. Renaming them adds noise
without changing behavior.

## ASCII UI preview

UI-01: Desktop profile editor (AC-EXECUTORS-STORAGE-001.8, 001.10). Entry:
Settings > Executors > a Docker profile. The card title was "Storage limits".

```text
Container limits
Memory limit             [ lots          ]
                         Enter a size such as 10g.          <- invalid
In-memory /tmp size      [ Image default ]
                         For example 2g
Maximum log file size    [ Docker default]
                         For example 100m
Maximum log files        [ Docker default]
                         For example 3. Needs a maximum log file size.

       Fix the container limits to save.  [Reset]  [Save changes: disabled]
```

UI-02: The phone editor stacks each label, field and hint in the same order.
The page scrolls; Reset and Save stay in the existing floating region.

## Tests

| Criterion | Evidence |
|---|---|
| 001.4, 001.9 | `container_storage_bounds_test.go`: `TestBuildDockerContainerConfigCarriesStorageBounds`, `TestBuildDockerContainerConfigRejectsInvalidSizes`, `TestBuildContainerConfigMemoryLimit` |
| 001.4 (task cannot override) | `executor_state_docker_storage_test.go` |
| 001.8 | `serialize-executor-config.test.ts`, `executor-profile-reset.test.tsx` |
| 001.10 | `docker-storage-validation.test.ts`, `profile-edit-form-helpers.test.ts`, both E2E specs |
| 001.3 | Unchanged reconnect path; existing Docker reconnect tests |

## E2E tests

`docker-storage-limits.spec.ts` in `chromium` and
`mobile-docker-storage-limits.spec.ts` in `mobile-chrome`, each for both Docker
profile types (AC-EXECUTORS-STORAGE-001.8).

## Work orders

- [x] [Task 01: Add the memory limit](task-01-memory-limit.md)

## Verification results

- Lifecycle Docker container config and container request tests passed,
  including memory overrides, blanks and invalid sizes naming the setting.
- Orchestrator Docker authority tests passed, including task override rejection.
- Profile-edit component tests, i18n checks, typecheck, lint and both Docker
  storage limit browser cases on desktop and mobile passed.
- Public docs and specification validation passed.

## Risks

- A limit above the host's memory gives no protection. The default is unchanged.
- Docker rejects very small values. Its launch error is shown as for log options.
- French, Japanese, Korean, Portuguese and Chinese copy has no native review.
