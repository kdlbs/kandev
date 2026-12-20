---
id: "01-restore-evidence"
specification_version: 1
title: Restore Codex warning evidence on ACP v2
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-003.9
  - AC-AGENTS-ACP-SESSION-EVENTS-003.10
  - AC-AGENTS-ACP-SESSION-EVENTS-003.11
  - AC-AGENTS-ACP-SESSION-EVENTS-003.12
---

# Restore Codex warning evidence on ACP v2

## Summary

Preserve enough evidence for the existing lifecycle to distinguish a temporary
Codex mismatch from an advisory that still matters.

## In scope

1. Extend TestWireProjectsStartupModelNoticeEvidence through the v2 resume
   fixture. Use the exact Codex warning with recorded gpt-6.3-astra and
   starting gpt-6.1-sol, no metadata, a host attachment ID and an explicit
   replay boundary. First show missing StartupModel and OperationID on main.
2. Factor the strict v1 Codex check into a shared provider helper. Invoke it
   only for Codex when structured evidence is absent. Retain structured
   handling and reject malformed evidence, extra advice and other agents.
3. Bind the host attempt from MCPAttachmentContextFromContext to the pending
   attachment. Carry it through commit for staged root candidates only.
   Round-trip the event and feed the same fields into the lifecycle delayed
   delivery case. Exercise discarded attachments, children, history and
   identical post-commit text without sleeps. Add any new files to inputs.

## Out of scope

Historical cleanup, UI filters, timing delays, provider defaults and new APIs.

## Acceptance

- 003.9 confirms the restored model with no warning even after delayed delivery.
- 003.10 and 003.11 preserve unconfirmed, intentional and later advisories.
- 003.12 isolates attempts and preserves the committed outcome on replay.

## ASCII UI preview

UI-01 applies to desktop and phone after resume and reload (003.9–003.11).
The existing warning wraps on narrow screens. No placeholder or flash.

```text
Confirmed Astra          Unresolved mismatch
Resumed agent Codex      Resumed agent Codex
                         [!] Original warning
[Continue working...]    [Continue working...]
```

See [full plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6046.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_startup_model_notice_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/codex_notice.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/compaction.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/compaction_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_notice_settlement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_notice_origin_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_notice.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_notice_child_test.go",
    "apps/backend/internal/task/repository/sqlite/session_notice_visibility_test.go",
    "apps/web/e2e/tests/chat/session-notice-helpers.ts",
    "apps/web/e2e/tests/chat/session-notice.spec.ts",
    "apps/web/e2e/tests/chat/mobile-session-notice.spec.ts"
  ],
  "scenarios": [
    {
      "id": "wire",
      "ac": [
        "AC-AGENTS-ACP-SESSION-EVENTS-003.9",
        "AC-AGENTS-ACP-SESSION-EVENTS-003.11"
      ],
      "owner": "01-restore-evidence",
      "setup": "Codex v2 with host attempt and no model metadata",
      "action": "Stage exact Astra to Sol warning after replay_complete and commit",
      "expected": "Journal round trip preserves both IDs and origin only for the staged root warning",
      "check": "TestWireProjectsStartupModelNoticeEvidence, TestWireResumeStagesStartupModelNoticeOrigin, TestWireResumeDiscardsStartupModelNoticeOrigin, TestWireResumeDoesNotStampChildStartupModelNotice, TestStartupModelNoticeOriginSurvivesDurablePayload",
      "surfaces": []
    },
    {
      "id": "isolation",
      "ac": [
        "AC-AGENTS-ACP-SESSION-EVENTS-003.9",
        "AC-AGENTS-ACP-SESSION-EVENTS-003.10",
        "AC-AGENTS-ACP-SESSION-EVENTS-003.11",
        "AC-AGENTS-ACP-SESSION-EVENTS-003.12"
      ],
      "owner": "01-restore-evidence",
      "setup": "Hold staged event until ready",
      "action": "Project after matching confirmation, then vary proof, operation and replay",
      "expected": "Matching restore settles only its root warning; children and later advisories remain visible once across delivery order and replay",
      "check": "TestStartupModelWarningSettlement, TestChildStartupModelNoticeDoesNotBorrowRootSettlement, TestChildSessionNoticeSurvivesParentStartupSettlementAndReplay",
      "surfaces": []
    },
    {
      "id": "chat",
      "ac": [
        "AC-AGENTS-ACP-SESSION-EVENTS-003.9",
        "AC-AGENTS-ACP-SESSION-EVENTS-003.10"
      ],
      "owner": "01-restore-evidence",
      "setup": "Mock restored and unresolved sessions",
      "action": "Resume and reload both",
      "expected": "No flash or history row on success, one original warning on mismatch",
      "check": "Playwright session-notice suites",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Record the failing wire assertions before repair, then passing Go results for
wire and isolation with callback counts and persisted visibility. For chat
retain the browser report and live and reload assertions for each viewport.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'SessionNotice|StartupModel|ConfigSettlement' ./internal/agentctl/server/adapter/transport/{acp,acpv2,shared} ./internal/agent/runtime/lifecycle ./internal/task/repository/sqlite)
(cd apps && CI=true E2E_FAIL_ON_FLAKY=1 NODE_OPTIONS=--dns-result-order=ipv4first pnpm --filter @kandev/web run e2e:run --host --project chromium -- tests/chat/session-notice.spec.ts --retries=0)
(cd apps && CI=true E2E_FAIL_ON_FLAKY=1 NODE_OPTIONS=--dns-result-order=ipv4first pnpm --filter @kandev/web run e2e:run --host --no-build --project mobile-chrome -- tests/chat/mobile-session-notice.spec.ts --retries=0)
git diff --check
```

## Files likely touched

- apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go
- apps/backend/internal/agentctl/server/adapter/transport/acpv2/compaction.go
- apps/backend/internal/agentctl/server/adapter/transport/acpv2/compaction_test.go
- apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go
- apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go
- apps/backend/internal/agent/runtime/lifecycle/session_notice_settlement_test.go
- apps/backend/internal/agentctl/server/adapter/transport/shared/codex_notice.go (new helper)

## Dependencies

None.

## Risks

Reusing a completed attachment for a later notice could hide a real warning.
Compare the same title before and after commit and repeat with a replacement.

## Parallelism

sequential

## Inputs

[Provider notices](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices)
and [startup warnings](../../specs/agents/system-design/acp-session-events.md#startup-model-warnings).
Reuse the wire fixture and lifecycle settlement table.

## Results

```json
[
  {
    "id": "wire",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707",
    "digest": "e033aed3333cce0580c9bb30f4000fcdaa9453305f5e33c9935e3d289721b187",
    "observed": "The current race run passed TestWireProjectsStartupModelNoticeEvidence, TestWireResumeStagesStartupModelNoticeOrigin, TestWireResumeDiscardsStartupModelNoticeOrigin, TestWireResumeDoesNotStampChildStartupModelNotice, TestStartupModelWarningDialect, and TestStartupModelNoticeOriginSurvivesDurablePayload. The pre-fix red run recorded missing v2 StartupModel evidence and missing OperationID on staged root notices. The passing cases confirm exact Codex text fallback, structured metadata precedence, malformed and extra-advice rejection, history exclusion, discarded-attempt isolation, child isolation, identical post-commit text remaining live, and durable round trip.",
    "evidence": [
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/red-wire-final.txt",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.iEeHPZt6.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/red-wire-final.txt": "95ed3a6feb65aca469945fe6eec164cf01dc5e63f69316e6e4233905dcedd0a7",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.iEeHPZt6.log": "c80407247b41713458bd98f06774b05132f1d2b724036c526e51b2dd2c90067e"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707",
    "digest": "e033aed3333cce0580c9bb30f4000fcdaa9453305f5e33c9935e3d289721b187",
    "observed": "The current race run passed TestStartupModelWarningSettlement and the durable-origin case. The lifecycle table confirms matching restore evidence stays hidden, unresolved or intentional mismatches surface once, failed and cancelled configuration settles the original occurrence, and retry tokens do not borrow another attempt's proof.",
    "evidence": [
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.iEeHPZt6.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.iEeHPZt6.log": "c80407247b41713458bd98f06774b05132f1d2b724036c526e51b2dd2c90067e"
    },
    "verdict": "pass"
  },
  {
    "id": "chat",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707",
    "digest": "e033aed3333cce0580c9bb30f4000fcdaa9453305f5e33c9935e3d289721b187",
    "observed": "The desktop Chromium run had 2 passed and 1 failed. The unresolved-warning test timed out waiting for the mock reply before reaching its notice assertions; the page remained Starting agent and the backend reported that the ACP stream was not connected during another active Chromium run.",
    "evidence": [
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.LUUfZvD7.log",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-attempt1-failed.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.LUUfZvD7.log": "bbb166036c7f6dc22bf074147b6388cd84b39d54101c59b88c74ce044f8d8c2f",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-attempt1-failed.png": "3c2e77ad8e7d8857c2c8492d8b5a9a749e5a9e8e9a43e6ffc55538abbbc4a5aa"
    },
    "verdict": "fail"
  },
  {
    "id": "chat",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707",
    "digest": "e033aed3333cce0580c9bb30f4000fcdaa9453305f5e33c9935e3d289721b187",
    "observed": "After the concurrent Chromium job cleared, the desktop no-build run passed all 3 tests and the phone no-build run passed all 3 tests. Confirmed restores remained free of a warning before and after reload; unresolved restores showed the original warning once after reload.",
    "resolution": "The first desktop failure occurred while another Chromium job was active. Rerunning desktop without a concurrent build passed, followed by a separate passing phone run. An earlier combined CLI invocation also failed before tests because spec paths after -- were parsed as project names; the corrected commands select each project before the spec path.",
    "evidence": [
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.CXhdqhuO.log",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.ojAfYjr5.log",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-confirmed.png",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-unresolved.png",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/phone-confirmed.png",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/phone-unresolved.png",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/phone-e2e.txt",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/tmp/kandev-run.e2e.PFLcRvfy.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.CXhdqhuO.log": "ca578637881225014111aa2d398b56bcbbeb4e37aef5694b58fbbddc3b13820d",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.ojAfYjr5.log": "dd3e0eb62b0720edd99c18f143ffc238bd6dd00b423f2d8c72bc9173a61e2278",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-confirmed.png": "71af9423c35e0c2beae150a50b5a8308694973e0483de1985b3262d63d5a8e18",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-unresolved.png": "d47a6022655116daffc95dbd51c71ddb014abfab9fd81cc3964a1dd7d9a2c400",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/phone-confirmed.png": "1a6efc773e706c2a7de2d0339cb9a849d3c244747e9e2be53565d371e5eeace7",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/phone-unresolved.png": "c92258fa49fc530fae004cad9085e57f07e82912c8e007e5bc66e4a214cf3b53",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/phone-e2e.txt": "5764be7847a21d68430af55b3e8e4971dc5f821b8c2df4611a3f273c5f69e3f2",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/tmp/kandev-run.e2e.PFLcRvfy.log": "07b1b39765cdb82c62bea31df882c784f73a219e913e8fcdf4a4e206e73703df"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-unresolved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The confirmed transcript stays clear; the unresolved transcript shows one warning and keeps the existing composer available.",
        "visual_verdict": "pass",
        "visual": "The warning is legible within the desktop transcript without clipping. The confirmed state has no warning row."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/codex-v2-resume-warning/phone-unresolved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same result is clear on phone with no extra interaction; the composer remains visible.",
        "visual_verdict": "pass",
        "visual": "The warning wraps to three lines inside the transcript without clipping, and the composer remains visible. The confirmed state has no warning row."
      }
    }
  },
  {
    "id": "wire",
    "attempt": 2,
    "revision": "6f7398f2c3cf42caacaec9c8cc40a4064bece59a",
    "digest": "c1fc45a19eed069f95c5ea51c8cf2d3e3893cc1f251aa296c29211886224adb1",
    "observed": "The focused Go race command passed across ACP v1, ACP v2, shared transport, lifecycle, and SQLite. This run covers metadata-free Codex warning classification, metadata precedence and malformed evidence, staged root origin, discarded and child attempt isolation, post-commit visibility, and durable payload round trip.",
    "resolution": "The package digest changed when the PR release highlight was added to the work-order inputs. Re-ran the focused race suite against the current digest.",
    "evidence": [
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.wNB3hCZ0.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.wNB3hCZ0.log": "394a8f42aa6b3876b92be90539055b3a0b74a8fcca15c2248b7bed56cf829630"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 2,
    "revision": "6f7398f2c3cf42caacaec9c8cc40a4064bece59a",
    "digest": "c1fc45a19eed069f95c5ea51c8cf2d3e3893cc1f251aa296c29211886224adb1",
    "observed": "The focused Go race command passed TestStartupModelWarningSettlement and the durable-origin case. Matching restore evidence stays hidden; unresolved or intentional mismatches surface once; failed and cancelled configuration settles the original occurrence; retry tokens do not borrow another attempt's proof.",
    "resolution": "The package digest changed when the PR release highlight was added to the work-order inputs. Re-ran the focused race suite against the current digest.",
    "evidence": [
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.wNB3hCZ0.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.backend-test.wNB3hCZ0.log": "394a8f42aa6b3876b92be90539055b3a0b74a8fcca15c2248b7bed56cf829630"
    },
    "verdict": "pass"
  },
  {
    "id": "chat",
    "attempt": 3,
    "revision": "6f7398f2c3cf42caacaec9c8cc40a4064bece59a",
    "digest": "c1fc45a19eed069f95c5ea51c8cf2d3e3893cc1f251aa296c29211886224adb1",
    "observed": "The refreshed desktop Chromium and mobile Chrome suites each passed all 3 tests with zero retries. Confirmed restores remained free of a warning before and after reload; unresolved restores showed one original warning after reload. The captured frames show the warning legible and unclipped on desktop and phone, with the composer available.",
    "resolution": "Re-ran both viewports after the PR release highlight changed the work-order input digest. The desktop and phone runs completed sequentially with no concurrent browser run.",
    "evidence": [
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.5cKb2hH3.log",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.BzVTYodf.log",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-confirmed-c1fc.png",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-unresolved-c1fc.png",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/mobile-confirmed-c1fc.png",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/mobile-unresolved-c1fc.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.5cKb2hH3.log": "902b7c91b859f414c2f82c8eaafa8ba3725618172dc62659efdf3cd1b380b725",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/kandev-run.e2e.BzVTYodf.log": "4660122ddf6142cdafc8daffab74d4f343d7ed722851fb6dca0c9bdea293a157",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-confirmed-c1fc.png": "043cf74321347b8d92aee3461a2924629c815ba27f1d05129028d0273146aaea",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-unresolved-c1fc.png": "4e3bbf37c2e53c942cd488c817c4c8e077a9b71ca6b16196897c3a47ab6c3462",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/mobile-confirmed-c1fc.png": "c66b04661571533c6ccf2a72d84ac71b97473679758baf5acddd5620997bb6e8",
      "~/.cache/kdev-control/runs/codex-v2-resume-warning/mobile-unresolved-c1fc.png": "78c52e849af0db0db6bb663a48edb0cda2d349d7f643356f6190d610a82bfe3f"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/codex-v2-resume-warning/desktop-unresolved-c1fc.png",
        "simplicity_verdict": "pass",
        "simplicity": "The confirmed transcript stays clear; the unresolved transcript shows one warning and keeps the existing composer available.",
        "visual_verdict": "pass",
        "visual": "The warning is legible within the desktop transcript without clipping. The confirmed state has no warning row."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/codex-v2-resume-warning/mobile-unresolved-c1fc.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same result is clear on phone with no extra interaction; the composer remains visible.",
        "visual_verdict": "pass",
        "visual": "The warning wraps across three lines inside the transcript without clipping, and the composer remains visible. The confirmed state has no warning row."
      }
    }
  },
  {
    "id": "wire",
    "attempt": 3,
    "revision": "38322376115a59656ab41af709f59f4e0cbcedca",
    "digest": "ae0eddd0a395a731b4795837b38f98193e9e519ac08181aefe4283d5467b861c",
    "observed": "After rebasing onto main e60a71ab, the focused race suite passed across ACP v1, ACP v2, shared transport, lifecycle, and SQLite, including the wire child isolation fixture and durable payload checks.",
    "resolution": "The main branch advanced during review. Rebased the fix onto current main and refreshed the focused race evidence against that combined tree.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.go-test.hflDNDlF.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.go-test.hflDNDlF.log": "7c6a6c68b23784b20baf2fe95aaae90cfc85b5d8d42d974a8ef98bc202331e3c"
    },
    "verdict": "pass"
  },
  {
    "id": "isolation",
    "attempt": 3,
    "revision": "38322376115a59656ab41af709f59f4e0cbcedca",
    "digest": "ae0eddd0a395a731b4795837b38f98193e9e519ac08181aefe4283d5467b861c",
    "observed": "The child event with ParentToolCallID, empty OperationID, and Astra-to-Sol startup evidence now uses ordinary delivery before root settlement, after settlement before close, after close, and during replay. Root confirmation resolves only the root warning. SQLite persists the child payload and replay does not add another row. Changed lifecycle and SQLite packages pass Go lint.",
    "resolution": "The pre-fix run failed on the before-settlement, after-settlement-before-close, and replay cases. The post-rebase race run passed the child lifecycle and SQLite persistence/replay regressions.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.go-test.yYk25I98.log",
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.go-test.hflDNDlF.log",
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.backend-lint.ukzGNNq6.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.go-test.yYk25I98.log": "989ba7f934aa72ba00d12f6f32fe2ac164286b79a340d3c24d1c4d014076d290",
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.go-test.hflDNDlF.log": "7c6a6c68b23784b20baf2fe95aaae90cfc85b5d8d42d974a8ef98bc202331e3c",
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.backend-lint.ukzGNNq6.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "chat",
    "attempt": 4,
    "revision": "38322376115a59656ab41af709f59f4e0cbcedca",
    "digest": "ae0eddd0a395a731b4795837b38f98193e9e519ac08181aefe4283d5467b861c",
    "observed": "After rebasing onto main e60a71ab, the fresh managed desktop and phone session-notice suites each passed all 3 tests with zero retries. Confirmed restores remained free of a warning before and after reload; unresolved restores showed one original warning after reload.",
    "resolution": "The desktop and phone runs completed sequentially on the rebased tree. The visual review uses the reviewer-provided desktop 1280x720 and simulated phone 393x727 captures from this review head; no UI files changed in the lifecycle fix.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.e2e.JpTIb3M5.log",
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.e2e.y9Vca8J8.log",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/confirmed-1280.png",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/unresolved-1280.png",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/confirmed-393.png",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/unresolved-393.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.e2e.JpTIb3M5.log": "d790f2da0bcd7d8c61e89f744ca0ea00bcbdcb07dd11ad5dcc0594aa1c4dea89",
      "~/.cache/kdev-control/runs/review6046-fixup/kandev-run.e2e.y9Vca8J8.log": "05df14617fad452d557eb16ddaa61ad8b88ffc069ccd5a135e0d7b7b3689d8bf",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/confirmed-1280.png": "9f03a1d59eb323508059a83a2f5c639c9d5fc99379110b515c2f8ff6374eed1d",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/unresolved-1280.png": "224aee22bfd52145b8a6e8d310c884691807797216a53afc69f5b2edd1bbeb6c",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/confirmed-393.png": "a51315a8a44337d0199119f942bc94e5648560804f1aa5726eea14b8e630e9b1",
      "~/.cache/kdev-control/runs/review6046.KQQZCP/unresolved-393.png": "74cfd8ff8a855f6e6a7d320021aa93253c1f977efc818dff0641cfe43b511342"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/review6046.KQQZCP/unresolved-1280.png",
        "simplicity_verdict": "pass",
        "simplicity": "The confirmed transcript stays clear; the unresolved transcript shows one warning and keeps the existing composer available.",
        "visual_verdict": "pass",
        "visual": "The original warning is legible in the desktop transcript without clipping. The confirmed state has no warning row."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/review6046.KQQZCP/unresolved-393.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same result is clear on phone with no extra interaction; the composer remains visible.",
        "visual_verdict": "pass",
        "visual": "The warning wraps within the phone transcript without clipping, and the composer remains visible."
      }
    }
  }
]
```
