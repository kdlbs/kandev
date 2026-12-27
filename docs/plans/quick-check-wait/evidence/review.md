# Review follow-up for PR #6261

An unknown required-status policy with a successful gate row reproduced
the incorrect `gate-passed` report. The regression now checks exit 3 and
`unverified` in JSON and text. A known publisher can still pass. The
post-ready fixture confirms that quick mode respects the registration window.

- `bash scripts/pr-await.test.sh` passed 101 checks.
- `bash scripts/pr-state.test.sh` passed 58 checks.
- Harness and specification tests and lint passed.

The fixtures cover status interpretation. No hosted full run was requested.
