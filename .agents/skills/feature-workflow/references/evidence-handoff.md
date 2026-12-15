# Evidence handoff

Keep durable implementation results in the existing
[Results and Resume format](../../planner-orchestration/SKILL.md#continue-an-authorized-package).
Use the workflow's handoff channel for a concise pointer. Keep recordings
and raw captures private and out of Git.

For a plan package, replace `<initiative>` with its directory name and run
the following from the repository root.

```sh
python3 scripts/plan.py next "docs/plans/<initiative>" --json
```

For a subset, repeat `--only ID` for each authorized order. Inspect the JSON.
Only `action=complete` indicates finished orders. A zero exit code alone
can also mean work remains. Check the actual results, including legacy
orders whose evidence the validator cannot verify.

## Handoff template

- **Scope** — package path, work orders, acceptance criteria and scenario IDs.
- **Tested inputs** — base, tested revision, input digests and any staged,
  unstaged or untracked changes. Identify which checkout contains the work.
- **Results** — exact commands or interactions, expected and observed behavior,
  first failures, fixes and rechecks. Link each result to its scenario.
- **Regression protection** — include the [TDD record](../../tdd/SKILL.md#2-green--minimal-code-to-pass)
  or the applicable exemption. Flag missing proof for the reviewer.
- **Experience** — viewport, state, evidence location and separate simplicity
  and visual quality verdicts with user impact, or why neither applies.
- **Review focus** — highest-risk path, exclusions, missing prerequisites
  and the next safe action.

The recipient checks the current checkout against those inputs and opens
the evidence. Regenerate missing, stale or inaccessible proof safely or
mark the affected check blocked. Do not copy private captures into a PR.
Keep the reviewer's verdict separate from implementation Results.
