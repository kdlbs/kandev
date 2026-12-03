---
id: plan-provider-usage-phase-one
title: Provider Usage Phase 1
status: pending
created: 2026-12-03
---

# Provider Usage Phase 1 Delivery

Requirements are in [Provider Usage Reporting and Admission](../../specs/plugins/requirements/provider-usage.md). The [system design](../../specs/plugins/system-design/provider-usage.md) follows [#5638](https://github.com/kdlbs/kandev/issues/5638).

| Order | Work order | Publication | Result |
| --- | --- | --- | --- |
| 1 | [Manifest, Host API and snapshot store](task-01-host-reporting.md) | Kandev core | A plugin can submit and replace observations. |
| 2 | [Circuit and credential eligibility](task-02-circuit-admission.md) | Kandev core | Routing consumes eligible observations using the existing circuit. |
| 3 | [Official provider plugin](task-03-provider-plugin.md) | kdlbs/kandev-plugin-provider-usage | Real providers refresh and report through the published contract. |

Each PR links #5638. Document the supported Host/SDK versions before publishing the plugin. Mediate the two core PRs through the existing review process. The usage plugin supplies the integration evidence against a disposable Host. Phase 2, a new limits API, manual/learned policy, and a new profile display are follow-up scopes.
