---
created: 2026-12-21
status: implemented
requirements:
  - REQ-AGENTS-RUNTIME-UPDATES-001
system_design:
  - ../../specs/agents/system-design/runtime-updates-01.md
legacy_specs: []
---

# Repair runtime pin qualification on hosted runners

## Overview

The [December 11](https://github.com/kdlbs/kandev/actions/runs/48750503212/job/149864772419) and
[December 18](https://github.com/kdlbs/kandev/actions/runs/50262305254/job/155023714438) runs
staged the new catalogue on `ubuntu-26.04` and stopped at proxy isolation setup.
The probe creates a directory under the host's root-owned `/run`. Mapping the
caller to root inside a user namespace leaves the caller's host filesystem
permissions in force. Running the existing probe command as an unprivileged
user reproduced `mktemp: Permission denied`. Repeating the mount and loopback
operations as that same user with a writable source outside the remounted
temporary directories passed. The hosted logs contain only the generic error,
so the patched workflow still needs a hosted run to confirm the image permits
all namespace operations.

## Scope

Restore the validation gate for `AC-AGENTS-RUNTIME-UPDATES-001.9` while
preserving the publication and authorization contract under
`AC-AGENTS-RUNTIME-UPDATES-001.10`. The hosted job already calls the failing
script at the correct point. Fix the shared script and its regression coverage.
Claude's version-specific fixtures and runtime pin selection policy are
outside this work order.

## Technical approach

Use the runner-owned scratch tree for the readiness probe. Reuse the same
mount and loopback setup for the probe and case execution. Reject an isolated
scratch location that would be hidden by those mounts. Attribute a failed
setup to its underlying operation in the redacted runner output. Keep the
existing qualification cases and fail-closed publication order.

## Work orders

- [x] [Task 01: Repair qualification namespace setup](task-01-namespace-setup.md)

## Verification results

The original probe failed the new regression. The repair passed the 18 workflow
contract tests, all five local proxy qualification cases, and the isolated
harness as an unprivileged user. Hosted verification is pending.

## Risks

- A hosted image may independently restrict user namespaces. The first
  scheduled run using the repaired workflow must show the qualification step
  passing. Its setup diagnostics will distinguish any remaining host-policy
  failure from a scratch-directory error. Manual dispatch of the existing
  workflow can publish a bot branch, so use a separately authorized run for
  any earlier hosted confirmation.
