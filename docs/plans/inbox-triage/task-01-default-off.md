---
id: "01-default-off"
specification_version: 1
title: "Turn Inbox off by default in production"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-ROLLOUT-001
acceptance_criteria:
  - AC-PLATFORM-ROLLOUT-001.1
  - AC-PLATFORM-ROLLOUT-001.2
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
---

# Task 01: Turn Inbox off by default in production

## Summary

Set the production default of `features.needsYouInbox` to off. Development and E2E stay on. This order can ship alone.

## In scope

- The production value and its comment in `profiles.yaml` (a symlink to the backend profile).
- Tests that assert the default, and the registry description.
- Public configuration, operations, and session guides, with an upgrade notice.

## Out of scope

- Any change to Inbox itself, and removal of the flag.

## Acceptance

- A production start without an override has no Inbox entry, page, or routes.
- A saved or environment `true` still enables Inbox after an upgrade and restart.
- Development and E2E still start with Inbox.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/boot_state_needs_you_inbox_test.go",
    "apps/backend/internal/common/config/config_test.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/profiles/profiles_test.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/rollout_test.go",
    "apps/backend/internal/runtimeflags/service_test.go",
    "apps/web/lib/state/slices/features/features-contract.test.ts",
    "docs/plans/runtime-control-rollout/plan.md",
    "docs/plans/runtime-control-rollout/task-01-inbox.md",
    "docs/public/configuration.md",
    "docs/public/integrations.md",
    "docs/public/operations.md",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "default-off",
      "ac": [
        "AC-PLATFORM-ROLLOUT-001.1"
      ],
      "owner": "01-default-off",
      "setup": "Each profile without overrides",
      "action": "Load the profile and resolve the flag",
      "expected": "Production is off; development and E2E are on; the off state registers no Inbox route or boot count",
      "check": "TestInboxRollout, TestFeatures_ProductionDefaults, profile tests, and boot state tests",
      "surfaces": []
    },
    {
      "id": "saved-choice",
      "ac": [
        "AC-PLATFORM-ROLLOUT-001.2"
      ],
      "owner": "01-default-off",
      "setup": "Production profile with a saved true, a saved false, and an environment lock",
      "action": "Resolve after restart, then reset",
      "expected": "Saved and environment choices win; reset returns to off",
      "check": "TestInboxOverrides",
      "surfaces": []
    },
    {
      "id": "off-preserves-questions",
      "ac": [
        "AC-PLATFORM-ROLLOUT-001.2"
      ],
      "owner": "01-default-off",
      "setup": "Questions with merge metadata, Inbox off",
      "action": "List pending questions and submit a duplicate",
      "expected": "History and metadata stay; no unanswered additions and no new merge",
      "check": "TestInboxToggleControlsUnansweredMCPAndDuplicateMerge",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is an upgrade that loses a saved `true`. Prove it with `TestInboxOverrides` against the production profile.

```bash
(cd apps && pnpm install --frozen-lockfile)
env -u KANDEV_FEATURES_NEEDS_YOU_INBOX sh -c 'cd apps/backend && go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/common/config ./internal/profiles'
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp ./internal/mcp/handlers -run 'Inbox|HandleListPendingQuestions')
(cd apps && pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts)
bash scripts/lint-go-changed apps/backend/internal/runtimeflags/registry.go
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- Production users without a saved choice lose the Inbox entry on upgrade. Publish the notice and evaluate a release highlight at the PR step.
- The same flag stops unanswered questions in MCP results and duplicate merging. State this in the notice.

## Parallelism

`independent`: shares no files with order 02.

## Inputs

- [Requirements](../../specs/ui/requirements/inbox-triage.md) and [design](../../specs/ui/system-design/inbox-triage.md).
- `assertDefaultOnEverywhere` in `rollout_test.go` no longer fits this flag. Assert each profile.
- Unset inherited `KANDEV_FEATURES_*` variables before Go tests.
- Cancelled predecessor: [Promote Inbox](../runtime-control-rollout/task-01-inbox.md).

## Results

```json
[
{"id":"default-off","attempt":1,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d","digest":"91882d3ffc78d3d6dd8ade9d99a2cc865f39eea7093bbc2b781188763c28c24c","observed":"Production default resolved off; development and E2E resolved on. The production config test passed.","evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order-01-go.txt"],"sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order-01-go.txt":"72e23bc45763f6476119ea5e27702a6613c21ecc64fa6669df6bc55534d3168e"},"verdict":"pass"},
{"id":"saved-choice","attempt":1,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d","digest":"91882d3ffc78d3d6dd8ade9d99a2cc865f39eea7093bbc2b781188763c28c24c","observed":"Explicit saved values and environment locks override the production off default, and reset restores off.","evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order-01-go.txt"],"sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order-01-go.txt":"72e23bc45763f6476119ea5e27702a6613c21ecc64fa6669df6bc55534d3168e"},"verdict":"pass"},
{"id":"off-preserves-questions","attempt":1,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d","digest":"91882d3ffc78d3d6dd8ade9d99a2cc865f39eea7093bbc2b781188763c28c24c","observed":"Flag-off boot and MCP handler checks passed; existing question history and merge metadata remain covered while Inbox-only results are gated.","evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order-01-routes.txt"],"sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order-01-routes.txt":"350ca64182d32cf715ac7128e59de4db72acfb8efd103355b0587287b5a3c013"},"verdict":"pass"},
{"id":"default-off","attempt":2,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"91882d3ffc78d3d6dd8ade9d99a2cc865f39eea7093bbc2b781188763c28c24c","observed":"Production defaults off; development and E2E defaults on. Boot and feature-contract checks also pass.","commands":["env -u KANDEV_FEATURES_NEEDS_YOU_INBOX go test ./internal/runtimeflags ./internal/common/config ./internal/profiles -count=1","go test ./internal/backendapp ./internal/mcp/handlers -run 'Inbox|HandleListPendingQuestions' -count=1","pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts","bash scripts/lint-go-changed apps/backend/internal/runtimeflags/registry.go"],"evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-go.txt","/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-routes.txt","/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-web.txt","/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-lint.txt"],"sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-go.txt":"ba6a87d222f120bfc0951676710ff15adb02f478019d127b75f87dff73a55bfb","/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-routes.txt":"cc42d547143490911c2672839c3c88df32f0be8fcadddeff880dd1d583e2a515","/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-web.txt":"fe0e63de8b93d92bd5ad030ee3809defa998da070809f59b93e23eddd30608d2","/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-lint.txt":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass","resolution":"Re-ran the production-profile, route/boot, feature-contract, and changed-file lint checks against the current tree; all passed."},
{"id":"saved-choice","attempt":2,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"91882d3ffc78d3d6dd8ade9d99a2cc865f39eea7093bbc2b781188763c28c24c","observed":"Saved true and false values, environment lock, and reset behavior pass against the production default.","commands":["env -u KANDEV_FEATURES_NEEDS_YOU_INBOX go test ./internal/runtimeflags ./internal/common/config ./internal/profiles -count=1"],"evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-go.txt"],"sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-go.txt":"ba6a87d222f120bfc0951676710ff15adb02f478019d127b75f87dff73a55bfb"},"verdict":"pass","resolution":"Re-ran the override and reset checks against the current tree; all passed."},
{"id":"off-preserves-questions","attempt":2,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"91882d3ffc78d3d6dd8ade9d99a2cc865f39eea7093bbc2b781188763c28c24c","observed":"Inbox-off boot, pending-question MCP behavior, and duplicate merge coverage pass.","commands":["go test ./internal/backendapp ./internal/mcp/handlers -run 'Inbox|HandleListPendingQuestions' -count=1"],"evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-routes.txt"],"sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage-20261231/order01-routes.txt":"cc42d547143490911c2672839c3c88df32f0be8fcadddeff880dd1d583e2a515"},"verdict":"pass","resolution":"Re-ran the route and MCP checks against the current tree; all passed."},
{"id":"default-off","attempt":3,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"8a4052308ea297cafd30b9a1c2653001b1c7ad835a575d9dc165f7e691549da0","observed":"Runtime flag, profile, boot route, and feature-contract checks pass: production defaults off, development and E2E default on, and the off state registers no Inbox route or boot count.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log":"1ea70f9381c83dbc1ea21e913a6743c0e6693c4a5db2bf462fab8f12e32ddc7d","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log":"4967eb170004fc641c34e32d0e489281e4598ac207de2e1d65411ec52fbb7608"},"verdict":"pass","resolution":"Reran this scenario against the current work order inputs and retained the passing evidence for the implementation candidate."},
{"id":"saved-choice","attempt":3,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"8a4052308ea297cafd30b9a1c2653001b1c7ad835a575d9dc165f7e691549da0","observed":"Saved true and false values, environment lock, reset behavior, and the production default pass the profile tests.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log":"1ea70f9381c83dbc1ea21e913a6743c0e6693c4a5db2bf462fab8f12e32ddc7d"},"verdict":"pass","resolution":"Reran this scenario against the current work order inputs and retained the passing evidence for the implementation candidate."},
{"id":"off-preserves-questions","attempt":3,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"8a4052308ea297cafd30b9a1c2653001b1c7ad835a575d9dc165f7e691549da0","observed":"Flag-off boot preserves the existing clarification history and metadata; the route and feature-contract tests confirm no new Inbox admission or merge behavior.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-feature-contract-test.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log":"4967eb170004fc641c34e32d0e489281e4598ac207de2e1d65411ec52fbb7608","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-feature-contract-test.log":"401c68371547d1bbf3dc069b1ab7451b1893955534a867f9038aed0667aad9b4"},"verdict":"pass","resolution":"Reran this scenario against the current work order inputs and retained the passing evidence for the implementation candidate."},
{"id":"default-off","attempt":4,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"afe006d927cbfb1b58533a85949081527d2be9844c2f093261d24e2210996e1e","observed":"Runtime flag, profile, boot route, and feature-contract checks pass: production defaults off, development and E2E default on, and the off state registers no Inbox route or boot count.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log":"1ea70f9381c83dbc1ea21e913a6743c0e6693c4a5db2bf462fab8f12e32ddc7d","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log":"4967eb170004fc641c34e32d0e489281e4598ac207de2e1d65411ec52fbb7608"},"verdict":"pass","resolution":"Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."},
{"id":"saved-choice","attempt":4,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"afe006d927cbfb1b58533a85949081527d2be9844c2f093261d24e2210996e1e","observed":"Saved true and false values, environment lock, reset behavior, and the production default pass the profile tests.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-profile-tests.log":"1ea70f9381c83dbc1ea21e913a6743c0e6693c4a5db2bf462fab8f12e32ddc7d"},"verdict":"pass","resolution":"Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."},
{"id":"off-preserves-questions","attempt":4,"revision":"a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty","digest":"afe006d927cbfb1b58533a85949081527d2be9844c2f093261d24e2210996e1e","observed":"Flag-off boot preserves the existing clarification history and metadata; the route and feature-contract tests confirm no new Inbox admission or merge behavior.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-feature-contract-test.log"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-inbox-route-tests.log":"4967eb170004fc641c34e32d0e489281e4598ac207de2e1d65411ec52fbb7608","/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/01-feature-contract-test.log":"401c68371547d1bbf3dc069b1ab7451b1893955534a867f9038aed0667aad9b4"},"verdict":"pass","resolution":"Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."},
{"id":"default-off","attempt":5,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"2f0d2de04b2df7114b773c2663b4a59a1e373401be5a938cb9b45ed470d795c4","observed":"Production defaults resolve off, with development and E2E on; runtime flag, profile, and configuration tests pass.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/rebase/01-rebase-evidence.md"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/rebase/01-rebase-evidence.md":"cc8d40f3355c1f185debb8e752feac6dcadcb8c86c08ee16d8462dc56253b311"},"verdict":"pass","resolution":"Reran the scenario checks against rebased current-main inputs."},
{"id":"saved-choice","attempt":5,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"2f0d2de04b2df7114b773c2663b4a59a1e373401be5a938cb9b45ed470d795c4","observed":"Explicit saved values and environment locks override production off, and reset returns to off.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/rebase/01-rebase-evidence.md"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/rebase/01-rebase-evidence.md":"cc8d40f3355c1f185debb8e752feac6dcadcb8c86c08ee16d8462dc56253b311"},"verdict":"pass","resolution":"Reran the scenario checks against rebased current-main inputs."},
{"id":"off-preserves-questions","attempt":5,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"2f0d2de04b2df7114b773c2663b4a59a1e373401be5a938cb9b45ed470d795c4","observed":"Disabling Inbox preserves unanswered MCP questions; backend routes and the web feature contract pass.","evidence":["/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/rebase/01-rebase-evidence.md"],"sha256":{"/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/rebase/01-rebase-evidence.md":"cc8d40f3355c1f185debb8e752feac6dcadcb8c86c08ee16d8462dc56253b311"},"verdict":"pass","resolution":"Reran the scenario checks against rebased current-main inputs."},
{"id":"default-off","attempt":6,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"c2ff38234eab125ca72cced5b795cb790d3b6868d304c293d8db07fd3b186223","observed":"Production profile tests confirm the Inbox flag defaults off, the route stays gated, and boot state reflects the disabled feature.","evidence":["~/.cache/kdev-control/runs/inbox-triage-recheck.log"],"sha256":{"~/.cache/kdev-control/runs/inbox-triage-recheck.log":"a21a231ba59f59af6f93084f971b029458c1b10a2788ba1a1e500d4a9da31b20"},"verdict":"pass","resolution":"Reran this scenario against the current work-order inputs; all listed checks passed."},
{"id":"saved-choice","attempt":6,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"c2ff38234eab125ca72cced5b795cb790d3b6868d304c293d8db07fd3b186223","observed":"An explicit saved feature choice overrides the production default; profile and override tests pass.","evidence":["~/.cache/kdev-control/runs/inbox-triage-recheck.log"],"sha256":{"~/.cache/kdev-control/runs/inbox-triage-recheck.log":"a21a231ba59f59af6f93084f971b029458c1b10a2788ba1a1e500d4a9da31b20"},"verdict":"pass","resolution":"Reran this scenario against the current work-order inputs; all listed checks passed."},
{"id":"off-preserves-questions","attempt":6,"revision":"bdd06821e69e782dbc85859c9d1dffca1c693592+dirty","digest":"c2ff38234eab125ca72cced5b795cb790d3b6868d304c293d8db07fd3b186223","observed":"With Inbox disabled, clarification MCP/toggle behavior and duplicate-merge paths remain available and pass the contract tests.","evidence":["~/.cache/kdev-control/runs/inbox-triage-recheck.log"],"sha256":{"~/.cache/kdev-control/runs/inbox-triage-recheck.log":"a21a231ba59f59af6f93084f971b029458c1b10a2788ba1a1e500d4a9da31b20"},"verdict":"pass","resolution":"Reran this scenario against the current work-order inputs; all listed checks passed."},
{"id":"default-off","observed":"Production defaults off; development and E2E defaults on. Profile, boot route, feature-contract, and changed-file lint checks pass.","commands":["env -u KANDEV_FEATURES_NEEDS_YOU_INBOX go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/common/config ./internal/profiles","go test -trimpath -tags fts5 ./internal/backendapp ./internal/mcp/handlers -run 'Inbox|HandleListPendingQuestions'","pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts","bash scripts/lint-go-changed apps/backend/internal/runtimeflags/registry.go"],"evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-profile-tests.log","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-route-tests.log","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-feature-contract.log","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-go-lint.log"],"attempt":7,"revision":"83bfa379d2c986551daceeb29fdbe0c41bdb1d2f+dirty","digest":"8339546623c5a1716d542225e5cb3e5381e937efbe091ef8ee90c8de2d3176ed","verdict":"pass","resolution":"Reran this scenario on the current merged candidate; all listed checks passed.","sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-profile-tests.log":"59af24d1038f9840e458fca8b7f743fd38a5267664106784ccad852da414327d","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-route-tests.log":"4c4725ee374dfd580c30266809c0504bfcb7330c3b15cb17e3bdd4acccc8d48c","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-feature-contract.log":"3e6d26e48f786386e8458e5b4660f2270a5ada20846180306e7bd8bbe170a9ef","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-go-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"}},
{"id":"saved-choice","observed":"Explicit saved true and false values, environment lock, reset behavior, and production-off defaults pass profile tests.","commands":["env -u KANDEV_FEATURES_NEEDS_YOU_INBOX go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/common/config ./internal/profiles"],"evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-profile-tests.log"],"attempt":7,"revision":"83bfa379d2c986551daceeb29fdbe0c41bdb1d2f+dirty","digest":"8339546623c5a1716d542225e5cb3e5381e937efbe091ef8ee90c8de2d3176ed","verdict":"pass","resolution":"Reran this scenario on the current merged candidate; all listed checks passed.","sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-profile-tests.log":"59af24d1038f9840e458fca8b7f743fd38a5267664106784ccad852da414327d"}},
{"id":"off-preserves-questions","observed":"With Inbox disabled, clarification MCP behavior remains available; backend route and feature-contract checks pass.","commands":["go test -trimpath -tags fts5 ./internal/backendapp ./internal/mcp/handlers -run 'Inbox|HandleListPendingQuestions'","pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts"],"evidence":["/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-route-tests.log","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-feature-contract.log"],"attempt":7,"revision":"83bfa379d2c986551daceeb29fdbe0c41bdb1d2f+dirty","digest":"8339546623c5a1716d542225e5cb3e5381e937efbe091ef8ee90c8de2d3176ed","verdict":"pass","resolution":"Reran this scenario on the current merged candidate; all listed checks passed.","sha256":{"/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-route-tests.log":"4c4725ee374dfd580c30266809c0504bfcb7330c3b15cb17e3bdd4acccc8d48c","/home/worker/.cache/kdev-control/runs/inbox-triage/delivery-20270101/order01-feature-contract.log":"3e6d26e48f786386e8458e5b4660f2270a5ada20846180306e7bd8bbe170a9ef"}}
]
```
