---
status: draft
system: plugins
created: 2026-12-03
owners:
  - kandev
---

# Provider Usage Reporting and Admission Requirements

[Issue #5638](https://github.com/kdlbs/kandev/issues/5638#issuecomment-7347739245) defines the Phase 1 direction. Installed plugins own provider collection and push snapshots after their own refresh. The Host owns admission and serves the same quota suspension behavior that routing already uses for provider refusals.

### REQ-PLUGINS-PROVIDER-USAGE-001: Plugin reporting

- **AC-PLUGINS-PROVIDER-USAGE-001.1:** An active plugin declares the providers it reports and submits a full snapshot through the Host SDK. Each provider row carries an opaque non-secret account key, observation and expiry times, availability, and named windows with utilization. Reset time, absolute usage, and model scope are optional.
- **AC-PLUGINS-PROVIDER-USAGE-001.2:** The Host accepts a report only from the active process of an installed plugin and only for its declared provider IDs. A valid report replaces that plugin's preceding report atomically. Invalid reports preserve the preceding report. The Host caps expiry at 15 minutes from collection and receipt. Expired entries are ignored, and disable or uninstall removes the plugin's contribution.
- **AC-PLUGINS-PROVIDER-USAGE-001.3:** The newest valid observation wins when active plugins report the same provider and account. State lives in memory and is repopulated by plugins after restart. Missing, expired, unavailable, or ambiguous data leaves admission to the existing routing policy.

### REQ-PLUGINS-PROVIDER-USAGE-002: Phase 1 routing

- **AC-PLUGINS-PROVIDER-USAGE-002.1:** A fresh exhausted window applies only to the same canonical provider and model scope, and only when the Host can establish default credential provenance for the target executor. Explicit tokens, profile secrets, independent remote logins, and unresolved provenance follow existing admission.
- **AC-PLUGINS-PROVIDER-USAGE-002.2:** Admission exposes an applicable quota suspension through the current circuit, with a deadline at the earlier of expiry and reset. The suspension is visible for the concrete profile while evidence remains valid. Configured candidate order and pace-ranked tier inputs remain unchanged.
- **AC-PLUGINS-PROVIDER-USAGE-002.3:** The Host reports disabled or unsupported capability cleanly. The feature ships off in every profile. Turning it off leaves provider-refusal circuits and existing plugin behavior intact.

### REQ-PLUGINS-PROVIDER-USAGE-003: Provider plugin

- **AC-PLUGINS-PROVIDER-USAGE-003.1:** Any usage plugin can publish observations for its declared providers using the same Host contract. Provider onboarding and rollout are tracked in the plugin repository and [#5638](https://github.com/kdlbs/kandev/issues/5638).
- **AC-PLUGINS-PROVIDER-USAGE-003.2:** A refresh failure or unknown limit never manufactures a blocking observation. Existing plugin reads and refresh behavior continue on hosts without the report capability.

Phase 2 account matching and manual or learned allowance policy are out of scope. Showing quota and reset time on the dynamic profile screen is the separate web PR listed in [#5638 §8](https://github.com/kdlbs/kandev/issues/5638#issuecomment-7347739245); its requirements are added with that PR.
