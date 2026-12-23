---
status: draft
system: platform
created: 2026-12-22
owners:
  - kandev
---

# On-demand Go build diagnostics

Platform owns repository verification performance. Maintainers need comparable local measurements and existing CI observations before choosing which costs to reduce.

### REQ-PLATFORM-GO-DIAGNOSTICS-001: Reproducible cost attribution

#### Acceptance criteria

- **AC-PLATFORM-GO-DIAGNOSTICS-001.1:** A maintainer shall be able to repeat cold, warm, unchanged, one-line production and test-only trials for orchestrator, agent/runtime/lifecycle, task/repository/sqlite and task/service. Each comparison shall identify inputs, environment, load, cache state, sample counts and peak memory scope.
- **AC-PLATFORM-GO-DIAGNOSTICS-001.2:** Reports shall distinguish compiler queue wait, compilation, linking, focused test execution and CI queue delay. They shall distinguish observed rebuilds from potential reverse consumers and flag missing or ambiguous observations with reasons.
- **AC-PLATFORM-GO-DIAGNOSTICS-001.3:** Maintainers shall see separate delivery and send-now fixture costs, development timestamp and helper selection comparisons, and cache evidence by CI attempt. Follow-up priorities shall cite observations separately from projections.
- **AC-PLATFORM-GO-DIAGNOSTICS-001.4:** Trials shall respect shared locks, preserve original inputs and shared caches, and stop safely on contention, failed commands or resource limits. A fresh run shall remain possible without reusing partial results.

## Exclusions

No automatic PR runs, verification policy or capacity changes, host tuning, package changes or performance target.
