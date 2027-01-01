"use client";

import { memo } from "react";
import type { Message } from "@/lib/types/http";
import { kandevToolStemOf, type ToolCallMetadata } from "@/components/task/chat/types";
import { extractKandevArgs, extractMcpResult, hasExplicitMcpError } from "./kandev/parse";
import { getKandevRenderer } from "./kandev/registry";
import { PermissionActionRow } from "./permission-action-row";
import { PermissionUnavailableFeedback } from "./permission-unavailable-feedback";
import { normalizeToolCallStatus } from "./tool-status";
import { useResolvedPermission } from "./use-permission-handlers";
import { KandevPermissionUIProvider, type KandevPermissionUIState } from "./kandev/shared";
import type { PermissionRequestMetadata } from "./use-permission-handlers";

// Approval falls through to `undefined` on purpose: the tool_call status
// stays the source of truth so an approved-but-still-pending tool does not
// render as complete and a later tool_call error is not masked.
function derivePermissionUI(
  permissionStatus: PermissionRequestMetadata["status"],
  isPermissionPending: boolean,
): KandevPermissionUIState {
  if (isPermissionPending) return "pending";
  if (permissionStatus === "rejected") return "rejected";
  return undefined;
}

function resolveToolStatus(
  status: ReturnType<typeof normalizeToolCallStatus>,
  rawResult: unknown,
): ReturnType<typeof normalizeToolCallStatus> {
  if (status !== "complete" || !hasExplicitMcpError(rawResult)) return status;
  return "error";
}

type KandevToolMessageProps = {
  comment: Message;
  permissionMessage?: Message;
  sessionId?: string;
  onOpenFile?: (path: string, repo?: string) => void;
};

// hasKandevRenderer is the matcher used by the message dispatcher. It accepts
// any `tool_call` whose tool name is recognised as a Kandev MCP tool AND for
// which a per-tool renderer is registered. We require both because we still
// want unregistered Kandev tools to fall through to the generic ToolCallMessage
// (rather than rendering an empty row) until a dedicated renderer ships.
export function hasKandevRenderer(comment: Message): boolean {
  if (comment.type !== "tool_call") return false;
  return !!getKandevRenderer(kandevToolStemOf(comment));
}

// KandevToolMessage is the rendered entry point for every Kandev tool call.
// It parses the metadata once, looks up the per-tool renderer, and hands the
// renderer pre-parsed args + result. If the renderer lookup fails we render
// nothing rather than crashing; the matcher above guards against this in
// practice, but defensive nulling avoids a bad runtime error if the dispatcher
// rules drift out of sync with the registry.
export const KandevToolMessage = memo(function KandevToolMessage({
  comment,
  permissionMessage,
  sessionId,
  onOpenFile,
}: KandevToolMessageProps) {
  const meta = comment.metadata as ToolCallMetadata | undefined;
  const renderer = getKandevRenderer(kandevToolStemOf(comment));
  const {
    permissionStatus: effectivePermissionStatus,
    isPermissionPending: effectivePermissionPending,
    isResponding,
    handleApprove,
    handleAllowAlways,
    hasAllowAlways,
    handleReject,
    offeredChoices,
    handleOfferedChoice,
  } = useResolvedPermission(permissionMessage);
  if (!renderer) return null;

  // The ACP normalizer stores MCP tool args/result inside the Generic payload:
  // `generic.input` holds the call args, `generic.output` the MCP result. We
  // also accept `metadata.args` / `metadata.result` as fallbacks so the
  // component still works for any code path that hasn't routed through the
  // normalizer yet.
  const generic = meta?.normalized?.generic;
  const args = extractKandevArgs(generic?.input) ?? extractKandevArgs(meta?.args);
  const rawResult = generic?.output ?? meta?.result;
  const result = extractMcpResult(rawResult);
  // MCP failures can arrive with ACP status "completed". Keep the transport
  // status otherwise, but use the existing error presentation for explicit
  // failure markers.
  const status = resolveToolStatus(normalizeToolCallStatus(meta?.status), rawResult);

  const permissionUI = derivePermissionUI(effectivePermissionStatus, effectivePermissionPending);

  // Each renderer is a stable function-pointer pulled from the static
  // registry, so invoking it like a function (rather than via JSX) is safe
  // and avoids the lint rule against "components created during render".
  const rendered = (
    <KandevPermissionUIProvider value={permissionUI}>
      {renderer({ args, result, status, sessionId, messageId: comment.id, onOpenFile })}
    </KandevPermissionUIProvider>
  );

  if (!effectivePermissionPending) {
    if (effectivePermissionStatus !== "expired") return rendered;
    return (
      <>
        {rendered}
        <div className="mt-1 ml-7">
          <PermissionUnavailableFeedback />
        </div>
      </>
    );
  }

  return (
    <>
      {rendered}
      <div className="mt-2 ml-7" data-testid="kandev-tool-permission">
        <PermissionActionRow
          onApprove={handleApprove}
          onReject={handleReject}
          onAllowAlways={hasAllowAlways ? handleAllowAlways : undefined}
          offeredChoices={offeredChoices}
          onChooseOfferedChoice={handleOfferedChoice}
          isResponding={isResponding}
        />
      </div>
    </>
  );
});
