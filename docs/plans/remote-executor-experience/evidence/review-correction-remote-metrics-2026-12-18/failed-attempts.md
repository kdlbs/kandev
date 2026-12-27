# Failed attempts retained for the review correction

- First targeted `pnpm run typecheck` exited 2 because
  `status-surface-metrics.tsx:112` referenced `SystemMetricsSnapshot` without
  importing the type. Added the import; the final typecheck passed.
- First targeted Oxlint run exited 1: `selectScopedMachineFacts` had complexity
  17 and `RemoteResourceMetrics` had complexity 16 (limit 15). Split identity,
  freshness, and panel selection into helpers. A follow-up then reported six
  parameters on `selectRemoteMachineFacts` (limit five); grouped the identity
  into one argument. Final production and E2E sleep lint checks passed.
- First Prettier check after the helper extraction found formatting in
  `lib/remote-session-metrics.ts`. Ran Prettier on that file; the final targeted
  formatting check passed.
- The added scoped timestamp helper initially treated an empty string as if
  the observation time were absent. Changed the check to distinguish an absent
  optional value from an invalid timestamp and added a regression test. The
  final focused suite passes 27 tests.
- The initial phone browser attempt had a locator that looked for a
  `drawer-content` descendant even though the dialog itself was the drawer
  content. The estimate test timed out. The metrics case also expected CPU 7%
  after its fixture had published CPU 9%. Corrected the locator and expected
  sample; the final combined phone rerun passed and captured the machine-facts
  scroll state.
- An earlier managed E2E start was interrupted during the delivery-fixture
  build after confirming that the managed script would also compile the
  prohibited send-now fixture. It was not counted as a test pass. The local
  config was used for browser verification; no send-now fixture compilation was
  attempted.
