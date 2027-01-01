---
id: 02-slack
title: Put Slack connection setup first
status: done
wave: 2
depends_on:
  - 01-shared-plugin-setup
plan: plan.md
requirements:
  - REQ-PLUGINS-SETTINGS-006
  - REQ-PLUGINS-SETTINGS-008
acceptance_criteria:
  - AC-PLUGINS-SETTINGS-006.1
  - AC-PLUGINS-SETTINGS-006.2
  - AC-PLUGINS-SETTINGS-008.1
system_design:
  - ../../specs/plugins/system-design/plugin-settings-experience.md
---

# Put Slack connection setup first

## Scope

In `kdlbs/kandev-plugin-slack`, use the existing admin status contribution
in `ui/bundle.js` for status and actions. Put ordered credential fields and
advanced browser-session fields in `manifest.yaml`. Shorten duplicate
instructions, keep field-specific scopes with their fields, and update the
setup steps in `README.md`. Keep the connection modes and token storage in
their existing server paths.

## ASCII UI preview

[UI-02](plan.md#ui-02--slack-setup) shows the first-open and configured states.

```text
Slack connection   Setup needed
[Slack setup guide]
Installation settings
  App-level token       [       ]
  Bot token             [       ]
  Triage agent and task choices
> Advanced
```

On a phone use full-width fields and wrap configured actions below status.

## Implementation acceptance

1. The setup page has one guide, two primary token inputs, and one Advanced
   disclosure for browser-session fields. The older host's form exposes the
   same fields inline.
2. A configured status exposes the test for stored credentials. A configured
   browser session also exposes the scan action. Failures still show the
   existing feedback.
3. A phone operator can expand Advanced, edit a fallback value, and save
   through the existing route. Capture the first-open and configured states
   for the Slack PR.

## Verification

From the attached Slack worktree, provide the repository's pinned Kandev
packaging checkout as `KANDEV_TOOLING`.

```bash
make test
node --check ui/bundle.js
make verify-package-host KANDEV_TOOLING="$KANDEV_TOOLING"
```

From the Kandev follow-up worktree, point `KANDEV_E2E_SLACK_PACKAGE` to the
built archive. Use fixture status and test responses in the disposable
instance.

```bash
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/plugins/mobile-first-party-plugin-settings-packaged.spec.ts --grep Slack
```

## Results

- `make test`, the bundle syntax check, host and all-platform package
  verification passed. Packaging used the pinned tooling checkout at
  `f0e2e774cfe2`.
- The host's packaged phone scenario passed. The runtime smoke and a
  separate Pixel 5 check on released Kandev 0.99.0 passed with fixture
  connection responses and the flat form.
- Captured before-and-after setup views on desktop and phone using the
  released 0.4.0 package and the verified local package.
