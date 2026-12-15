---
status: current
system: platform
requirements:
  - REQ-PLATFORM-GIT-FIXTURE-ISOLATION-001
---

# Git fixture isolation system design

## Purpose and boundaries

Repository test runners own their child environments. A working directory
alone cannot select a fixture when Git inherits explicit repository paths.
A linked checkout can write configuration shared by every other checkout.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-GIT-FIXTURE-ISOLATION-001 | [Control flow](#control-flow) |

## Components and responsibilities

The three Python lint suites share a small fixture environment function.
Tooling guidance owns the merge validation procedure. The PR conflict
reference links to it at the point where checks run.

## Data and contracts

Build a fresh environment from the caller, excluding keys beginning with
`GIT_` case-insensitively. Disable global and system Git configuration
with `GIT_CONFIG_GLOBAL=os.devnull` and `GIT_CONFIG_NOSYSTEM=1`.
Preserve PATH, locale, temporary directory selection and explicit non-Git
test settings. Never change process-wide environment or production Git calls.

## Control flow

1. Resolve the fixture root. Pass the clean environment and intended cwd to
   every fixture Git process and CLI child, including error paths and the
   architecture GitHub Actions case. Apply scenario overrides to this copy.
2. Run candidate merge checks in a managed checkout following workspace
   rules, with inherited repository overrides cleared for the check process.
   When a linked checkout cannot be used, initialize a separate disposable
   repository with its own Git metadata or stop and report the constraint.
3. Compare the original root, local worktree setting and status before and
   after cleanup from a shell without temporary overrides.

## Failure and recovery

Preserve child failures and clean up only owned temporary files. If caller
state changes, stop and report the differences. Never automatically reset a
checkout or remove a preexisting configuration value.

## Persistence

Only fixture data is disposable. Caller configuration, index, working files
and refs survive both success and failure. No migration is required.

## Security

Test contamination using disposable paths exclusively. Include injected Git
configuration and index paths. Keep unrelated environment values out of logs.

## Observability

Report the failed suite and changed state category. Verify the outer
repository independently after cleanup, since a passing test alone can
mask a redirected write.

## Related decisions

No new architectural decision is required. The fixture pattern follows
`scripts/lint-go-changed.test.py` with explicit configuration isolation.
