---
created: 2026-12-29
status: implemented
requirements: [REQ-PLUGINS-STYLES-001]
system_design: [../../specs/plugins/system-design/stylesheet-versioning.md]
legacy_specs: []
---

# Version plugin stylesheets

## Overview

Keep declared CSS and JavaScript on the same release across startup and live
activation. One work order covers both paths so they cannot ship separately.
See the [requirements](../../specs/plugins/requirements/stylesheet-versioning.md)
and [design](../../specs/plugins/system-design/stylesheet-versioning.md).

## Scope

All Kandev plugins that declare UI styles are covered. Exclude plugin-specific
changes, cache purges, same-version cache policy and UI redesign.
Publication is deferred to the assigned PR step.

## Technical approach

Extend the existing pluginStyleURLs mappings in backendapp/helpers.go and
lib/plugins/active-plugin.ts with the bundle version. Preserve order and
existing URL components. The browser continues to load ordinary link elements.

## Tests

For AC-PLUGINS-STYLES-001.1 and AC-PLUGINS-STYLES-001.2 extend
TestBootActivePluginsPopulatesFromActiveUIPlugins and
TestBootActivePluginsBundleURLChangesWithVersion in plugins_test.go and
the toActivePlugin cases in active-plugin.test.ts. Check version changes,
repeat loads, encoding, several styles and no styles.

## E2E tests

For AC-PLUGINS-STYLES-001.1 and AC-PLUGINS-STYLES-001.2 run
plugin-stylesheet.spec.ts (chromium) and mobile-plugin-stylesheet.spec.ts
(mobile-chrome) against the same fixture flow. Check the computed style and
link after activation and reload. The plugin owns layout on both viewports.
This change only affects resource selection.

## Work orders

- [x] [Task 01 – Version declared styles](task-01-version-styles.md)

## Verification results

Focused Go and Vitest checks and both managed Playwright projects passed.
See the work order for the observed results.

## Risks

The older Voice CSS reproduced the symptoms in isolation. The affected
browser's cached response was unavailable. A proxy that ignores query parameters
can still serve old bytes.
