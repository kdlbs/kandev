# Git fixture isolation verification

Tested on 2026-12-15 against a56c3eea7457 with the work order changes.

## Reproduction

Ran `python3 scripts/lint-harness-files.test.py GitIsolationTest` before
the fix. All three checkout cases failed. The harness CLI exited 0 instead
of 1. Architecture discovery returned 2 instead of 3. The second spec
fixture commit failed after the first changed the outer branch. All three
outer repositories showed config, index and root differences. Each was
disposable. The initial core.bare injection did not reproduce the fault,
so the final configuration case injects core.worktree directly.

## After isolation

The focused regression passed with both checkout and injected configuration
settings for each suite. The expected linter failures were observed by the
nested tests. After cleanup the config and index bytes, refs, working file
contents and resolved root matched the baseline in all six runs.

The work order verification block passed. The harness suite ran 24 tests,
the specification suite 36 and the architecture suite 99. Harness lint
checked 219 files. Catalog validation checked 499 decisions and 2309
specifications. Specification lint, single-order validation, the targeted
harness hook and whitespace check passed.

## Guidance inspection

The synthetic merge section links to the Isolating Git checks heading in
the root tooling guide. It uses a workspace path and normal worktree removal.
The guide covers registration, isolated fallback, child environment cleanup
and comparison of caller root, local configuration and status. These checks
have no rendered UI.
