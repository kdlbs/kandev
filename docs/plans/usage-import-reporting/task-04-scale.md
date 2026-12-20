---
id: 04-scale
specification_version: 1
title: Measure isolated import on larger local history
status: done
wave: 6
depends_on:
  - 01-trends
  - 02-repeat
  - 03-coverage
  - 09-settings
  - ../codex-usage-ownership/task-04-integrate.md
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-IMPORT-006
  - REQ-COSTS-USAGE-IMPORT-002
  - REQ-COSTS-TOKEN-USAGE-004
acceptance_criteria:
  - AC-COSTS-USAGE-IMPORT-006.2
  - AC-COSTS-USAGE-IMPORT-006.4
  - AC-COSTS-USAGE-IMPORT-006.5
  - AC-COSTS-USAGE-IMPORT-002.3
  - AC-COSTS-USAGE-IMPORT-002.5
  - AC-COSTS-USAGE-IMPORT-002.6
  - AC-COSTS-TOKEN-USAGE-004.13
system_design:
  - ../../specs/costs/system-design/usage-history-import.md
  - ../../specs/costs/system-design/token-usage.md
---

# Task 04. Measure isolated import on larger local history

## Summary

Report and import costs are measured separately with an independent totals check.

## In scope

Use the installed plugin and disposable host. Stage a small control and at least 1 GiB of completed local Codex rollouts across several days. Record first and repeat report duration, peak RSS, CPU time, IO, progress, import completion and refresh latency. Increase toward the full corpus only with safe storage and resource headroom. Record the actual bound. Instrument the installed source reader and capture opens, parsed files, logical reads, physical reads, peak memory and subprocess counts separately from the CLI oracle. Check activation without backfill against unrelated old files. Compare used SQLite pages including indexes, revisions, WAL and source cache separately across five unchanged and changed ticks. Verify daily coverage and lifetime totals against independent dated and lifetime oracle runs, including gaps and concurrent final writes. Extend the plugin smoke helper to drive this matrix under a disposable QA_HOME.

## Out of scope

Any production database access, invented full-corpus timing, copying prompts into logs or tuning deadlines.

## Acceptance

- Report and import costs are measured separately with an independent totals check.
- No unrelated sessions contribute. Restart, repeat and cancellation leave consistent saved totals.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/helpers/usage-history.ts",
    "apps/web/e2e/tests/layout/stats-usage-history.spec.ts"
  ],
  "scenarios": [
    {
      "id": "scale",
      "ac": [
        "AC-COSTS-USAGE-IMPORT-006.2",
        "AC-COSTS-USAGE-IMPORT-006.4",
        "AC-COSTS-USAGE-IMPORT-006.5",
        "AC-COSTS-USAGE-IMPORT-002.3",
        "AC-COSTS-USAGE-IMPORT-002.5",
        "AC-COSTS-USAGE-IMPORT-002.6",
        "AC-COSTS-TOKEN-USAGE-004.13"
      ],
      "owner": "04-scale",
      "setup": "Isolated home, database, loopback port and private transcript copies with matching temporary session IDs plus an unrelated transcript",
      "action": "Start without import, append to one source, then import, cancel, resume, repeat and restart. Advance daily and weekly clocks on both sizes",
      "expected": "Zero closed transcript reads before import, one combined pass per uninterrupted initial backfill, zero unchanged parses on reconciliation, only the appended source reparsed on change, stable accepted totals, excluded control and responsive status",
      "check": "Compare scoped raw Tokscale rows to independent API and chart readback. Save only redacted timings, aggregate counts and verdicts. Verify teardown.",
      "surfaces": []
    }
  ]
}
```

## Verification

Recreate the private fixture because the failed run was cleaned up. Set QA_HOME to the isolated root with .codex/sessions and control/.codex/sessions. Include replaying siblings across batch and page boundaries, preserving parent references for the oracle. Exclude malformed input from both comparison sets and test it separately for safe failure. Compare affected per-session assignments and exact category totals to the scoped offline oracle. Preserve the prior failure and capture a fresh installed result. Use a disposable test host, a verified TOKSCALE_BIN, a matching Linux reader and a private writable scratch directory. Remove copies and scratch after the run. Suppress source-bearing diagnostics at the process boundary.

Run the scenarios above against the same revisions. Record red and green evidence, read back persistent effects and review visible states against the preview using the QA UI review guide. Follow the [setup](plan.md#verification) for the plugin checkout.

```bash
export KANDEV_HOST_ROOT="$PWD"
(cd "$PLUGIN_ROOT" && make sdk-check test vet && make verify-package-host KANDEV_PACK_ROOT="$KANDEV_HOST_ROOT")
export SESSION_COST_PACKAGE_PATH="$PLUGIN_ROOT/$(make -s -C "$PLUGIN_ROOT" package-file)"
(cd apps/web && NODE_OPTIONS=--import=tsx TSX_TSCONFIG_PATH="$PWD/tsconfig.json" KANDEV_SERVER_HOST=127.0.0.1 SESSION_COST_EXPECT_ACTION=1 pnpm exec playwright test --config "$PLUGIN_ROOT/test/host-action-smoke.playwright.config.mjs" historical-import-smoke --workers=1 --retries=0)
export SESSION_COST_QA_HOME="${QA_HOME:?private staged fixture required}"
export TOKSCALE_BIN="${TOKSCALE_BIN:?verified 4.23.0 required}"
export SESSION_COST_READER_BIN="$PLUGIN_ROOT/.build/readers/source-reader-linux-amd64.bin"
export SESSION_COST_PRIVATE_HOME="$(mktemp -d)"
export SESSION_COST_CONFIG_DIR="$SESSION_COST_PRIVATE_HOME/config"
export SESSION_COST_CACHE_DIR="$SESSION_COST_PRIVATE_HOME/cache"
export SESSION_COST_TMPDIR="$SESSION_COST_PRIVATE_HOME/tmp"
mkdir -m 700 "$SESSION_COST_CONFIG_DIR" "$SESSION_COST_CACHE_DIR" "$SESSION_COST_TMPDIR"
(cd apps/web && NODE_OPTIONS=--import=tsx TSX_TSCONFIG_PATH="$PWD/tsconfig.json" KANDEV_SERVER_HOST=127.0.0.1 SESSION_COST_EXPECT_ACTION=1 pnpm exec playwright test --config "$PLUGIN_ROOT/test/host-action-smoke.playwright.config.mjs" historical-import-scale --project=chromium --workers=1 --retries=0)
```

## Files likely touched

- Session Cost checkout, `test/historical-import-scale-helper.mjs`, `test/historical-import-scale.spec.mjs`, `test/historical-import-smoke-helper.mjs` and `test/historical-import-smoke.spec.mjs`
- `apps/web/e2e/fixtures/backend.ts`
- `apps/web/e2e/helpers/usage-history.ts`
- `apps/web/e2e/tests/layout/stats-usage-history.spec.ts`

## Dependencies

01-trends, 02-repeat, 03-coverage, 09-settings and [Codex replay correction](../codex-usage-ownership/task-04-integrate.md)

## Risks

The source command can scan beyond the eligible workspace. Stop on host pressure and record incomplete scope. Use private copies or an isolated read-only filesystem view, never writable links.

## Parallelism

sequential

## Inputs

Use the linked design and the exact scenario inputs above. Record both repository SHAs when exercising the plugin.

## Results

Final installed attempt 53 passed. The earlier blocked runs and review findings are retained below as historical evidence.

### Earlier blocked attempt — preserved

The installed host/package run passed the collection-enabled pre-import read
gate across 184 watched files: zero open or access events occurred during the
config, status, or target-map requests. The control import matched its offline
oracle. The scale import found and imported all 171 valid targets with no
missing, skipped, unverified, or gapped targets. Malformed input was counted
separately: 12 whole rollouts containing 16 malformed JSONL records were
excluded from target mapping and token totals. One valid target exceeded 16
MiB.

The independent scale comparison then failed on `input_tokens`: the canonical
report returned 259,615,664 against the offline oracle's 156,281,991. The UI
usage and pricing check and the remaining resource matrix were not reached. A
separate aggregate comparison found that the high-level Tokscale API over the
same 171 selected files matches the filtered CLI, while the per-batch source
reader loses cross-file deduplication keys. The reader correction and installed
rerun remain pending; do not treat these results as acceptance.

The scale fixture checks filename UUIDs against embedded session metadata,
rejects duplicate transcript IDs within each source inventory, maps each
selected row to one `task_sessions.metadata.acp.session_id`, and verifies the
eligible target ID set. It does not rewrite or assert parent/fork references in
the copied transcript content. The subsequent aggregate diagnostic found 3,990 shared keys referencing parents outside the selected set. Across 50 files, 37,568 repeated messages explain the full input-token discrepancy. Ordered deduplication over the selected files matched the pinned CLI. No within-file duplicate groups were found.

Aggregate failure evidence, artifact hashes, pre-import state, source counts,
and the deduplication blocker are recorded in
[`installed-scale-blocked.json`](evidence/04-scale/installed-scale-blocked.json).


### Historical independent review finding — resolved in the paired ownership correction

Blocked on 2026-12-16. In the plugin, `reader-rs/src/main.rs:289-305` adds every parsed message to the lifetime and daily groups without preserving its Tokscale key. `server/source_reader.go:134-159` starts separate readers per batch. A synthetic pair with independent usage returned 2,402 input tokens in both tools. With parent usage replayed, the CLI returned 1,201 while the plugin reader returned 2,402 both together and in separate calls. The private fixture copy was removed after diagnosis.

The paired ownership correction preserves winner selection across the full authorized coverage set and page boundaries, and replaces changed-source ownership without retaining both contributions. Attempt 53 verifies replay parity, changed-source totals, restart, repeat and reconciliation on the installed build; no unselected parent was opened. The earlier failure remains available for context in the blocked evidence artifact.

### Final installed scale run — Attempt 53

Attempt 53 passed on core revision `a238eeaed126cea5fa21d28a21683375e23d9893` and plugin revision `4bf08d03a51747f8eb71138a65a249f24d8dc110`. The matched package SHA-256 is `a8cd26a14b77fc45d584acfd01aa89fe43e481bad3e8777803e4cd175c891dda`; bundled plugin `8d0c8b47d7ca74c7a7a9ea0ccdab5f4661b452068abd5d898d127c8bfb0112f8`; reader `0d3dbf5910ab1f6752de79b7dd7bd2b9662f952e84033b1d20bcbc2b71ebed21`; Host `76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39`; helper `c7cccc8eb30196f77be5f8d26c6a6021d8c7ce71f9cf971be1d62e8dc63602c1`.

The private scale corpus had 317 real sources totaling 1,206,558,786 bytes plus 7 synthetic replay sources, for 324 eligible files and 1,206,745,107 bytes. One unrelated file, two invalid files and seven malformed JSONL records were excluded; no oversized records were present. The malformed-input safety probe returned `read_failed` without parser diagnostics. Collection was enabled before scale import, but config, status and target-map requests made zero opens or accesses across 327 watched files.

The 8-file control imported in 4.070 s. The scale run imported 323 of 324 eligible files in 113.277 s; one valid no-usage source remained unverified at reader rank 289. The unchanged repeat completed in 6.080 s. The independent scale CLI report took 1.004 s initially and 0.241 s on the warm repeat; CPU time was 463 ms and 300 ms, and peak RSS was 75,852 KiB and 72,832 KiB. The CLI and installed API matched final token totals of 7,040,422,036 and per-session assignments. The initial post-append cost check differed by one subcent (28,841 expected, 28,840 observed), within the defined tolerance. The final partial USD subtotal was 28,844 subcents, with effective rate unavailable. The unknown-cost control remained unknown with missing coverage and no amount.

The installed reader made 648 opens across 324 unique sources, exactly two opens per selected source for bounded validation and Tokscale parsing. It used 3 metadata and 324 claim subprocesses, read 2,413,490,994 logical bytes and 1,187,160,064 physical bytes, peaked at 19,636 KiB RSS, and processed 54,820 claims in 70.680 s. No unrelated or unselected parent files were opened. The seven synthetic replay sources exercised two Host-page boundaries, one manifest-page boundary and one reader-batch boundary; all replay, zero-amount and single-rounding checks passed.

Cancellation left zero published rows and visible tokens, no receipt or staged generation, and no reader process. Resume performed one claims pass after pending-seal recovery, with no second pass after the durable seal. The import restart became ready in 2.699 s. Eight deliberate reconciliation restarts returned HTTP 200 without startup or post-ready 404/503 responses. All six weekly checks and 162 indexed daily API checks completed; 117 nonempty dates matched the CLI exactly.

Five unchanged daily ticks and the weekly tick caused zero source opens or accesses. The changed tick read only the expected source. Canonical fact count and projection revision remained stable across six snapshots; the transcript cache stayed empty and WAL remained 67,108,864 bytes. Physical database and index growth across unchanged snapshots is recorded rather than treated as zero churn.

The sanitized aggregate result is [`result.json`](evidence/04-scale/attempt53/result.json). Aggregate-only screenshots, detailed JSON artifacts, progress and readiness JSONL, the raw run log, README and SHA-256 manifest remain in the private evidence directory `~/.cache/kdev-control/runs/usage-import-reporting/attempt53/`. The private fixture was restored to the recorded baseline (328 files, 1,234,530,321 bytes) and then removed along with the disposable runtime and scratch roots. No isolated process or source copy remains.

```json
[
  {
    "id": "scale",
    "attempt": 1,
    "revision": "core a238eeaed126cea5fa21d28a21683375e23d9893; plugin 4bf08d03a51747f8eb71138a65a249f24d8dc110; package a8cd26a14b77fc45d584acfd01aa89fe43e481bad3e8777803e4cd175c891dda; plugin 8d0c8b47d7ca74c7a7a9ea0ccdab5f4661b452068abd5d898d127c8bfb0112f8; reader 0d3dbf5910ab1f6752de79b7dd7bd2b9662f952e84033b1d20bcbc2b71ebed21; Host 76e6ce5b7b2c6dab48d29da9f5a354a294c8b2f461a7fd70a31fd166ee142e39; helper c7cccc8eb30196f77be5f8d26c6a6021d8c7ce71f9cf971be1d62e8dc63602c1",
    "digest": "ba3676b8a54bf10b31a5b6c67e3ba4f2a7804464330a804c458d5a04ad666c85",
    "observed": "The installed scale matrix passed with exact token and per-session parity, 323 imported targets, one eligible no-usage target left unverified, and zero missing, skipped, or gapped targets. Cancellation, pending-seal recovery, repeat, restart, daily and weekly checks passed. The cost comparison was within one subcent; the partial USD subtotal and unavailable rate were visible in Stats.",
    "resolution": "The helper now waits for the installed plugin action to become ready after every deliberate restart. Only pre-ready HTTP 404/503 responses are tolerated, and post-ready status errors fail within the original total deadline. The final candidate completed all acceptance gates.",
    "verdict": "pass",
    "metrics": {
      "tokscale_version": "4.23.0",
      "tokscale_sha256": "3f2fe0d7df41e302598a1942b38deba6e117fca78f88ac44c2c8b3d594c31f04",
      "control_files": 8,
      "control_bytes": 21005128,
      "scale_sources": 324,
      "real_sources": 317,
      "real_source_bytes": 1206558786,
      "synthetic_replay_sources": 7,
      "scale_source_bytes": 1206745107,
      "scale_import_ms": 113277,
      "repeat_import_ms": 6080,
      "targets_found": 324,
      "targets_imported": 323,
      "targets_unverified": 1,
      "targets_missing_or_skipped": 0,
      "valid_empty_source_rank": 289,
      "oracle_final_tokens": 7040422036,
      "api_token_parity": true,
      "api_per_session_parity": true,
      "cost_expected_subcents": 28841,
      "cost_observed_subcents": 28840,
      "cost_tolerance_subcents": 1,
      "reader_source_opens": 648,
      "reader_unique_sources": 324,
      "reader_logical_bytes": 2413490994,
      "reader_physical_bytes": 1187160064,
      "reader_peak_rss_kib": 19636,
      "reader_duration_ms": 70680,
      "pending_seal_claim_passes": 1,
      "claims_after_durable_seal": 0,
      "cancellation_published_rows": 0,
      "cancellation_visible_tokens": 0,
      "daily_api_dates": 162,
      "nonempty_daily_oracle_comparisons": 117,
      "reconciliation_restarts_ready": 8,
      "reconciliation_startup_or_post_ready_errors": 0,
      "unchanged_daily_ticks_with_source_reads": 0,
      "unchanged_weekly_source_reads": 0,
      "changed_tick_unique_sources_read": 1
    },
    "commands": [
      "bash ~/.cache/kdev-control/runs/usage-import-reporting/attempt53/run-scale.sh",
      "node --check test/historical-import-scale-helper.mjs",
      "oxlint -A all -D no-undef with the temporary Node-globals config on test/historical-import-scale-helper.mjs"
    ],
    "evidence": [
      "docs/plans/usage-import-reporting/evidence/04-scale/attempt53/result.json",
      "docs/plans/usage-import-reporting/evidence/04-scale/installed-scale-blocked.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-summary-aggregate.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-desktop-total-aggregate.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-mobile-total-aggregate.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/control-unknown-cost-aggregate.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/launcher-result.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-summary.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-api-parity.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/reader-metrics.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pending-seal-recovery.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/cancellation-teardown.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/restart-readiness.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/reconciliation-readiness.jsonl",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/partial-ui-state.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/ui-state.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/progress-gates.jsonl",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-restore-after.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/README.md",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/SHA256SUMS",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pre-repeat-desktop-total-aggregate.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pre-repeat-mobile-total-aggregate.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pre-repeat-summary-aggregate.png",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/import-progress.jsonl",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-control_import.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-scale_cancel.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-scale_repeat_import.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-scale_restart_resume.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/restore.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/restore-after.log",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/result.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-pre-restore.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-pre-restore-after.json",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-restore.json"
    ],
    "sha256": {
      "docs/plans/usage-import-reporting/evidence/04-scale/attempt53/result.json": "57c4d8b8698f1e9e4cc5681b9cd083924df5b4bf3c7c3f88c928401e6562fc43",
      "docs/plans/usage-import-reporting/evidence/04-scale/installed-scale-blocked.json": "342a04fe6d3920cf5df50cbfc5985118c52082372d7e6dd62cca3719d8e97aa8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-summary-aggregate.png": "41cecff98f5c9c6a4a15aa977979c95390803863848016ca9abf775a016f369a",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-desktop-total-aggregate.png": "d6771e5e23c8d44e827a15798b2e2b28e02e7b7e69865b1bd47a0349c38b22f9",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-mobile-total-aggregate.png": "7c457eb9a5d3d3f0fc6792ea372231f48f12a0e606fe8b6e61d55c5218b5cd3c",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/control-unknown-cost-aggregate.png": "142167156d125151c4dbaf5089bb01b9580f06fe2ff185c60d122149f926005e",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/launcher-result.json": "7b90c8eabce8af5238224e599579bb7ed9613d76cf510638f1856fadeefc60bf",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-summary.json": "0d6b874e7e7f748a91c5de44e2b0447f7feca23fa0921ce2f039f03ed934014b",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/scale-api-parity.json": "9f23815ce9875431ff1baeef04d3caa025be5651007a1261f09313f3463dabe4",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/reader-metrics.json": "08526a93b3b242e48c24e6daaac46ef82b3784f34f91b93bc84af04ca4b18266",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pending-seal-recovery.json": "58b740303e9e069c7e14ebbd92a8e5cebb48213615c0116888c1b833c97173b7",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/cancellation-teardown.json": "4dfaa1909a9b3cc6a26660e00350e5a9302df473af6f6d915c250eb9a854709b",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/restart-readiness.json": "ebb815c0502ac725208fdc573e4d9a65f981ab5a2fac0e12a40e74ad235c59a6",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/reconciliation-readiness.jsonl": "d7f63072eed7ef7672fffbeb9d2940c55a294c09a8496e5b9ac6379461663a68",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/partial-ui-state.json": "324ff9643ba5574cf2dbded836fbd366ebedf2e6e7e438187ccf27d7e3699fb2",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/ui-state.json": "69b888a6b4a04772352116f068ac0511d5fac940af149109e1c4d8e0d69d4b61",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/progress-gates.jsonl": "38718ce627878a8cab1de88d27fb2007854b673dce5e80580e1b30fba04317a7",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-restore-after.json": "fed84199897d136be9efa15373f0978126f1d2067bcef90d6ab173064d83fe07",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/README.md": "04330e7f3196320657c08568b83529bf351fbdec47e3fec8a30d7512e5da3e00",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/SHA256SUMS": "5f33bd236744ac518e08ba55c447d993c780972ce5761d312997b4da9b7d1825",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pre-repeat-desktop-total-aggregate.png": "357c9a1cda678d3ceb80be2d147ce35b15d496bca69b0035b809687082cf15e8",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pre-repeat-mobile-total-aggregate.png": "28ee241f0e4d910f05c0d481c5cb462976e0fdcf1c5e6e4f6a66cfcfc2533e5f",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/pre-repeat-summary-aggregate.png": "ffb6919dab1b96bcd4664601e1a051dfcdcf387550232f0afb96c2c98f1b8431",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/import-progress.jsonl": "75640d085b6b656d554bec35d8ef1ceb69ab6a59c40a170f6e1a920ba8d8252e",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-control_import.json": "3608da660ed354f4fbeb186fb4ddc7233fc7c877c955d12015faf8431f7b0001",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-scale_cancel.json": "0c7ce24930c533496dd55604dc49fe687172dd65aaa50c32768ada025520deee",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-scale_repeat_import.json": "17448fd62eac1b673d4d668b998429340cb978c16e77c4286da0095d94a2024e",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/lifecycle/ownership-scale_restart_resume.json": "38c78627a1eee695ef542ebc950db3614befb2b45bd051c4dd59906fb18b3250",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/restore.log": "8b630e2747ae18b84e070b4258ec8e43d1d4d822419206d11833fca9996e090b",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/restore-after.log": "6af6a69e4025957d9ada235b95d13e7d56420cf049f2f72673e392d7adc2f4a3",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/result.json": "57c4d8b8698f1e9e4cc5681b9cd083924df5b4bf3c7c3f88c928401e6562fc43",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-pre-restore.json": "aed598f4da2ad1f98685851fc504e5d593368099e3b78328dfbbd60407409765",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-pre-restore-after.json": "60f5b1d7713424fddd28810126364ebc59c3246230f5595455bf4977a6715171",
      "~/.cache/kdev-control/runs/usage-import-reporting/attempt53/fixture-restore.json": "49e477e8579f3632d522b354dc3b6ece78dff6f22f9d630199c04395812909f4"
    },
    "version": 1
  }
]
```
