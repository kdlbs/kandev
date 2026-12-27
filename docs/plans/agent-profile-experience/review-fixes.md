# PR review corrections

PR: [#6325](https://github.com/kdlbs/kandev/pull/6325). These corrections
addressed the current Greptile, CodeRabbit, and Claude review feedback.

- The Add profile action now focuses the new profile name field. A desktop
  keyboard journey verifies Enter activation and focus placement.
- Work-order commands now select their chromium, mobile-chrome,
  first-profile-capability, and mobile-first-profile-capability projects.
  Visual proof links point to tracked `visual-evidence.md` instead of ignored
  local `.pr-assets` files.
- Grok migration forces a fresh initial catalog before carrying over a model
  from the active account.
- Reused backend baselines receive the requesting profile's revision but are
  not promoted into its five-minute cache or used to seed model options.
- Draft edit tracking moved out of render. An abandoned manual refresh clears
  its loading state when its launch settings change, while a newer request's
  loading state remains intact.
- The system design now describes the implemented draft loading and migration
  behavior.

## Verification

- Focused web tests: 50 passed.
- Web typecheck: passed.
- Changed-file Oxlint: passed.
- Hostutility race tests: `go test -trimpath -race -tags fts5 ./internal/agent/hostutility -run 'Profile|Copilot'` passed.
- Changed-file Go lint: zero issues.
- i18n check: passed.
- Documentation index validation and specification lint: passed.
- Managed desktop layout, duplicate, and discovery journeys: 13 passed.
- Managed phone layout, duplicate, and discovery journeys: 11 passed.
- Dedicated desktop and phone first-profile journeys: one passed each.
- Plan artifact lint: passed.

The first sandboxed Playwright attempt could not start Chromium because macOS
denied its Mach port. The same browser batches passed when run with the process
permissions Chromium needs. Tests used deterministic providers; no live Grok
account was exercised.
