---
id: "03-acp-v2-images"
title: "Cover ACP v2 and rejected image variants"
status: done
wave: 3
depends_on:
  - "01-tool-images"
plan: "plan.md"
requirements:
  - REQ-TASKS-TOOL-IMAGES-001
acceptance_criteria:
  - AC-TASKS-TOOL-IMAGES-001.1
  - AC-TASKS-TOOL-IMAGES-001.2
  - AC-TASKS-TOOL-IMAGES-001.3
  - AC-TASKS-TOOL-IMAGES-001.5
  - AC-TASKS-TOOL-IMAGES-001.6
system_design:
  - ../../specs/tasks/system-design/tool-result-images.md
---

# Task 03: Cover ACP v2 and rejected image variants

## Summary

Task 01 repaired only the ACP v1 adapter. The ACP v2 adapter passed typed images
into the tool display budget, which replaced them with an omission notice. Both
adapters now use one shared image helper.

## In scope

- ACP v2 tool results, content chunks and assistant message images.
- One delivery per image, under the prompt that opened the tool call.
- Reduced previews above the delivery limit, WebP, and wrong media types.

## Out of scope

The preview Codex app-server adapter, which does not project image items.
Historical backfill and URI fetching.

## Acceptance

- An ACP v2 image is visible live and after reload on desktop and phone.
- Repeated, late and reused tool calls keep correct image identity and turn.
- Oversized, WebP and mislabelled images are visible. Undecodable images are
  explicitly unavailable.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/...)
(cd apps/web && pnpm e2e:run --host --project chromium e2e/tests/session/tool-result-images.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/session/mobile-tool-result-images.spec.ts)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/shared/images.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/tool_images.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tool_images.go`
- `apps/web/e2e/tests/session/tool-result-images.spec.ts`

## Dependencies

Task 01.

## Results

The six new ACP v2 regressions failed before the change and pass after it.
All adapter transport packages pass. The captured frame from the reported
incident now delivers its complete image through the ACP v2 adapter, with no
base64 in the tool card. The ACP v1 and v2 browser journeys pass on desktop and
phone, live and after reload. Changed-file Go lint reports no issues.
