---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-BACKEND-TESTS-001
  - REQ-PLATFORM-BACKEND-TESTS-002
  - REQ-PLATFORM-BACKEND-TESTS-003
---

# Backend test portability

## Purpose and boundaries

This design covers backend test entrypoints, fixture prerequisites and execution
evidence. It does not change application process ownership, worktree recovery,
journal semantics or destructive traversal policy. Those systems must review any
confirmed production defect before their behavior changes.

## Requirement mapping

| Requirement | Design boundary |
| --- | --- |
| REQ-PLATFORM-BACKEND-TESTS-001 | Darwin entrypoint and direct invocation |
| REQ-PLATFORM-BACKEND-TESTS-002 | Fixture fidelity and native failure triage |
| REQ-PLATFORM-BACKEND-TESTS-003 | Measurement, isolation and failure reporting |

## Darwin entrypoint and direct invocation

Start with `apps/backend/Makefile`. Apply a test-only Darwin prefix to ordinary,
coverage and specialized test recipes that execute tests. Leave compilation-only
fixture targets and non-Darwin recipes alone. The prefix invokes a small shell
wrapper under `scripts/` that allocates an owner-only short directory under
`/private/tmp`, exports its physical path as `TMPDIR`, strips inherited Kandev
and npm settings (test and diagnostic opt-ins are kept), preserves the test exit status, and cleans up its own directory
after the command exits. Use the existing shell dispatch conventions; do not
inject POSIX syntax into native Windows recipes.

Prefer one wrapper over adding `TestMain` to dozens of unrelated packages.
Go has no module-wide test initialization hook. A shared Go helper would require
every relevant package to opt in and still miss new packages. Document invoking
the wrapper with `go test` directly from `apps/backend`; do not claim an unwrapped
`go test` automatically inherits Make's setup. If a package has a distinct
socket-length requirement, fix that fixture rather than weakening socket checks.

Wrapper verification uses a fake command, requiring no backend rebuild: inspect
the temp path and permissions, poisoned environment filtering, argument fidelity,
exit status, cleanup, and non-Darwin Make expansion. Reuse the repository's
Make-shell harness where applicable. Keep runtime feature flags out of this path.

## Fixture fidelity and native failure triage

Reuse existing cases and helpers. Make changes only after reproducing the case
on the recorded main revision.

- Journal corruption: construct invalid metadata at an OS-page-size-aware
  length; keep corruption and storage-unavailable cases distinct.
- Attachment logging: check absence of a unique payload sentinel, not the word
  `private`, which also occurs in valid Darwin paths.
- Git capture wrappers: normalize numeric `wc` output before constructing
  fixture contents. Verify staged diff content and recovery as before.
- Git repository fixtures: install explicit repository-local settings when
  testing synthetic refs; their existing environment scrub removes `GIT_*`,
  so an outer `GIT_CONFIG_GLOBAL` override alone is insufficient. Preserve
  tests that intentionally exercise user configuration.
- Deleted CWD: test the actual resolution-failure contract with a deterministic
  existing seam where possible. If the OS cannot create that fixture, retain
  supported path-resolution assertions and explain the precise limitation.
- Set-ID permissions: inspect source capabilities before expecting destination
  metadata. An unavailable source capability is distinct from metadata loss
  after a valid source was established.
- Guest shell scripts: run Linux guest semantics through existing test-only
  command fixtures or a small strict tool shim. Do not make production Sprite
  or Kubernetes guest scripts portable to the developer's host unnecessarily.
  Keep corrupt digest, symlink, ownership and atomic-publication assertions.
- Darwin process identity and containment: reconcile the intended native
  contract with the processidentity implementation and owning specifications.
  Keep supported group proof covered and explicitly test refusal of unsupported
  orphan termination. Never skip a whole process suite.
- Non-Linux durable-state traversal currently fails closed because
  `durableStateHasNestedMount` returns true. Cover refusal on those hosts and
  retain Linux deletion coverage; do not remove its mount protection.

The missing-checkout recovery path using `/dev/fd/3` is a suspected application
bug, not a fixture correction. Keep its regression enabled. Report a current-main
reproduction, affected callers and safety constraints before proposing changes
in the owning workspace design. Do not replace descriptor pinning with an
unchecked lexical path. This plan grants no blanket production repair authority.

## Measurement, isolation and failure reporting

Use the existing verification handle mechanism and private run artifacts. Before
launching an expensive command inspect peer Go activity. Record the revision,
toolchain, host, flags, cache state, package limit, environment policy and test
selection. Preserve stdout byte-for-byte when parsing Go JSON events.

Reproduce the slowest named tests first using `-json -count=1 -trimpath -tags
fts5`. Compare package `Elapsed` against command wall time to separate compile
overhead. Inspect time spent in setup and child processes before attributing a
timeout to load. Use one controlled variable per comparison and retain failed
attempts. Do not repeat full suites to obtain timing samples.

Choose a bounded Darwin-only package limit or timeout only after measurements
justify it. Prefer eliminating redundant fixture work without shared mutable
state over simply raising the deadline. Keep production SQLite durability,
assertions and all selected tests intact. The implementation order owns the
final entrypoint run and package-by-package report after independent fixes settle.

## Related contracts and decisions

- [Agent verification](agent-verification.md)
- [Verification efficiency](verification-efficiency.md)
- [Capacity-aware verification](../../../decisions/2026-10-08-capacity-aware-ci-verification.md)
- [Work package](../../../plans/macos-test-portability/plan.md)
