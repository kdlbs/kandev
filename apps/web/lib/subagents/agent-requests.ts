import {
  permissionPresentationFromMetadata,
  permissionRequestsInput,
} from "@/lib/permissions/presentation";
import type { Message } from "@/lib/types/http";
import type { SubagentRun } from "@/lib/types/subagent-run";

/** The launch call ID of the agent that waits on this request, if any. */
function requestingAgentCallId(message: Message): string | undefined {
  if (message.type !== "permission_request") return undefined;
  const metadata = message.metadata as Record<string, unknown> | undefined;
  const owner = metadata?.parent_tool_call_id;
  if (typeof owner !== "string" || !owner) return undefined;
  const status = metadata?.status;
  if (status && status !== "pending") return undefined;
  return permissionRequestsInput(permissionPresentationFromMetadata(metadata)) ? owner : undefined;
}

type RowItem = { type: string; message?: Message };

function callIdOf(item: RowItem): string | undefined {
  const callId = item.message?.metadata?.tool_call_id;
  return typeof callId === "string" && item.message?.type !== "permission_request"
    ? callId
    : undefined;
}

function rowCallIdFor(
  owner: string,
  rowCallIds: ReadonlySet<string>,
  runs: readonly SubagentRun[],
): string | undefined {
  const visited = new Set<string>();
  let current: string | undefined = owner;
  while (current && !rowCallIds.has(current)) {
    if (visited.has(current)) return undefined;
    visited.add(current);
    const callId: string = current;
    current = runs.find((run) => run.tool_call_id === callId)?.parent_tool_call_id;
  }
  return current;
}

/**
 * Moves each agent's pending request directly below the row of that agent, or of
 * the outermost agent that started it. A request without a loaded row stays put.
 */
export function placeAgentRequests<T extends RowItem>(items: T[], runs: readonly SubagentRun[]) {
  const requests = items.filter((item) => item.message && requestingAgentCallId(item.message));
  if (requests.length === 0) return items;
  const rowCallIds = new Set(items.flatMap((item) => callIdOf(item) ?? []));
  const byRow = new Map<string, T[]>();
  const moved = new Set<T>();
  for (const item of requests) {
    const row = rowCallIdFor(requestingAgentCallId(item.message!)!, rowCallIds, runs);
    if (!row) continue;
    byRow.set(row, [...(byRow.get(row) ?? []), item]);
    moved.add(item);
  }
  return items.flatMap((item) => {
    if (moved.has(item)) return [];
    const callId = callIdOf(item);
    return [item, ...((callId && byRow.get(callId)) || [])];
  });
}
