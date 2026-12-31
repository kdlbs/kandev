---
status: draft
system: platform
created: 2026-12-30
owners:
  - kandev
---

# Backend test portability

## Overview

Contributors need backend test failures to distinguish application regressions
from host-specific fixture failures. Platform owns repository validation;
application systems retain ownership of the behavior being tested. This
contract complements [agent verification](agent-verification.md), whose
evidence and isolation requirements remain authoritative.

## Requirements

### REQ-PLATFORM-BACKEND-TESTS-001: Reproducible test entrypoints

**Intent:** Make ordinary backend verification usable on supported hosts.

#### Acceptance criteria

- **AC-PLATFORM-BACKEND-TESTS-001.1:** On macOS, backend Make test entrypoints
  shall provide an owned canonical temporary root, including a short root for
  Unix sockets, without changing production symlink or containment protections.
- **AC-PLATFORM-BACKEND-TESTS-001.2:** Linux and Windows invocation behavior
  shall remain unchanged. Contributors running Go directly on macOS shall
  have a documented equivalent invocation and its environment requirements.

### REQ-PLATFORM-BACKEND-TESTS-002: Faithful platform coverage

**Intent:** Preserve regression detection while removing machine noise.

#### Acceptance criteria

- **AC-PLATFORM-BACKEND-TESTS-002.1:** Fixtures shall establish their declared
  prerequisites rather than assume GNU utility formatting, a fixed page size,
  ambient Git configuration, filesystem permission capabilities or path spelling.
- **AC-PLATFORM-BACKEND-TESTS-002.2:** A platform limitation may exclude only
  the specific behavior unavailable on that platform, with a precise reason
  and retained coverage of the platform's supported or fail-closed behavior.
  Assertions for supported behavior shall not be weakened or deleted.
- **AC-PLATFORM-BACKEND-TESTS-002.3:** A genuine application failure shall remain
  visible as a failure and be reported with reproduction evidence before a
  production behavior change. Test-only repairs shall not redefine application
  safety contracts to obtain a passing suite.

### REQ-PLATFORM-BACKEND-TESTS-003: Attributable execution and safe reporting

**Intent:** Make slow runs diagnosable without disrupting a live installation.

#### Acceptance criteria

- **AC-PLATFORM-BACKEND-TESTS-003.1:** A timeout investigation shall distinguish
  compilation, package execution, individual test and fixture setup time, and
  observed host contention. Concurrency or timeout changes shall have matched
  measurements; unavailable evidence shall remain unknown.
- **AC-PLATFORM-BACKEND-TESTS-003.2:** The final verification report shall identify
  the source revision, exact invocation, before/after package outcomes, remaining
  failures, skips and reasons. A failed, cancelled or incomplete suite shall not
  be reported as passing.
- **AC-PLATFORM-BACKEND-TESTS-003.3:** Verification shall preserve live Kandev
  processes and data, on macOS remove inherited `KANDEV_*` and `npm_config_*`
  settings from child test runs except explicit test and diagnostic opt-ins, use owned
  scratch and remove only owned resources.
  Full suites shall not run concurrently on the same host.

## Out of scope

Profile deletion, changes to production path safety, automatic process cleanup
outside the run's ownership, external credential acquisition, and publication.
This capability has no rendered UI outcomes.
