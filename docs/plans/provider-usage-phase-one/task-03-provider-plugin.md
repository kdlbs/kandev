---
id: task-provider-usage-03
title: Report Usage From the Official Plugin
status: pending
wave: 3
depends_on: [task-provider-usage-02]
plan: docs/plans/provider-usage-phase-one/plan.md
requirements: [REQ-PLUGINS-PROVIDER-USAGE-003]
acceptance_criteria:
  - AC-PLUGINS-PROVIDER-USAGE-003.1
  - AC-PLUGINS-PROVIDER-USAGE-003.2
system_design: docs/specs/plugins/system-design/provider-usage.md
---

# Report Usage From the Official Plugin

In kdlbs/kandev-plugin-provider-usage, add OpenCode Go, OpenCode Zen free, OpenRouter, and LLM Gateway to the existing provider collector. Retain plugin settings and refresh ownership. Where usage and allowances come from separate upstream fields, document the mapping in fixtures. Preserve the current UI and keep provider credentials in the plugin.

- Report full normalized observations on successful refresh and clear obsolete observations on unavailable or missing data.
- Preserve the plugin's current behavior against older hosts and show usable circuit observations on a compatible disposable host.

Verification in the plugin repo: **go test ./server/...** and **node --test test/*.test.mjs**. Run **make verify-package-host** from the plugin root, using the packaging checkout documented in its README. Follow the [built-package Host smoke procedure](https://github.com/kdlbs/kandev-plugin-provider-usage/blob/main/test/host-smoke/README.md) for the disposable Host and synthetic fixture setup. For circuit integration, use a compatible Host with both the provider usage and dynamic routing flags enabled. Submit a synthetic full snapshot with an exhausted window, a future reset, and a default account matching the disposable executor. Dispatch its candidate and inspect `GET /api/v1/routing/circuits`. The package smoke fixtures also cover the plugin UI independently.
