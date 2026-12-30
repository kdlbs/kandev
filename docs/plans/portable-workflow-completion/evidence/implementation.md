# Portable workflow completion verification

Linux Go worktree based on `5dc044e8e5883a184edaacd4941d9cab61c4a9c7`. The baseline used the new test files and the original validator.

The baseline command ran the three new regression suites before the validator edit. The green run used the full focused Go command in the work order and passed in all six packages.

- Baseline log SHA-256 `b8e52ccb39de369bb3c858fc7ea883f7a9ed59ee5bbc4ad8ff7231fff6fe5df6`
- Passing log SHA-256 `d8dd663e9b429ee43fc41a3f13a61446d9cfe50a7c078cf315cd44c58ba874a6`

- Baseline. Valid named destinations failed and an unconditional self-move ahead of a fallback passed. Some bad targets returned a policy error. Passing run. YAML and JSON v4 and v5 round trips passed. An unconditional self-move blocks later moves, guarded fallback remains eligible, and bad targets get reference errors.
- Baseline. Preview refused a valid named destination and accepted the invalid self-move fixture. Passing run. Preview accepted the valid YAML without writing. Import persisted the PR checks, signal and named move to the new destination ID. Both requests rejected the invalid fixture.
- Baseline. MCP returned an error after saving the earlier workflow and its step. Passing run. MCP returned a validation error and independent workflow and step reads found no new rows.
