import { activityOperationStatus, describeActivity, isBackgroundTool } from "@/hooks/chat-activity";
import { isSuccessfulAgentBootMessage } from "@/hooks/processed-message-filtering";
import type { RenderItem } from "@/hooks/use-processed-messages";
import type { Message, Turn } from "@/lib/types/http";
import type { TurnChangeSetSummary } from "@/lib/types/turn-changes";
import { messageTurnDurationSeconds } from "@/lib/turn-duration";
import { readReplyOutcome } from "@/lib/ws/handlers/empty-turn-notice";
import { isStoredUserPrompt } from "@/lib/session-last-prompt";
import { hasVisibleRichContent } from "./types";

export type CompletedSpan = { id: string; end: number; seconds: number | null };

function successful(turn: Turn, summary?: TurnChangeSetSummary) {
  const meta = turn.metadata;
  const outcome = readReplyOutcome(meta);
  return (
    !!turn.completed_at &&
    !meta?.interrupted &&
    !meta?.error_terminated &&
    !meta?.cancelled &&
    !meta?.lifecycle_only &&
    (!outcome || outcome === "none") &&
    (!summary?.terminal_outcome || ["end_turn", "completed"].includes(summary.terminal_outcome))
  );
}

function ordinary(message: Message) {
  return (
    message.author_type === "agent" &&
    !message.requests_input &&
    !message.metadata?.actions &&
    !message.metadata?.attachments &&
    !message.metadata?.rich_output &&
    !hasVisibleRichContent(message.metadata) &&
    (message.type === "message" || message.type === "content")
  );
}

function routine(item: RenderItem, protectedCalls: Set<string>) {
  if (item.type === "prepare_progress") return true;
  if (item.type === "message")
    return (
      ordinary(item.message) ||
      item.message.type === "thinking" ||
      isSuccessfulAgentBootMessage(item.message)
    );
  if (item.type !== "turn_group" || item.activityChip) return false;
  if (item.projected) return item.completeCoverage === true && item.projected.fold_eligible;
  if (
    item.messages.some(
      (m) =>
        isBackgroundTool(m) ||
        m.requests_input ||
        protectedCalls.has(String(m.metadata?.tool_call_id)),
    )
  )
    return false;
  const { operations } = describeActivity(item.messages);
  return (
    operations.length > 0 && operations.every((op) => activityOperationStatus(op) === "complete")
  );
}

function itemTurn(item: RenderItem) {
  if (item.type === "message") return item.message.turn_id;
  if (item.type === "turn_group") return item.turnId;
}

function eligibleSpan(
  rows: RenderItem[],
  end: number,
  turn: Turn,
  summary: TurnChangeSetSummary | undefined,
  protectedCalls: Set<string>,
) {
  const first = rows[0],
    last = rows[rows.length - 1];
  if (
    first.type !== "message" ||
    last.type !== "message" ||
    !ordinary(last.message) ||
    !last.message.content?.trim()
  )
    return;
  const prior = rows[rows.length - 2];
  if (summary?.final_assistant_message_id) {
    if (summary.final_assistant_message_id !== last.message.id) return;
  } else if (prior.type === "message" && ordinary(prior.message)) return;
  const work = rows.slice(1, -1);
  if (
    !work.some(
      (item) =>
        item.type !== "prepare_progress" &&
        !(item.type === "message" && isSuccessfulAgentBootMessage(item.message)),
    ) ||
    !work.every((item) => routine(item, protectedCalls))
  )
    return;
  return { id: turn.id, end: end - 1, seconds: messageTurnDurationSeconds(first.message, turn) };
}

function turnEnd(items: RenderItem[], start: number, id: string) {
  let end = start + 1;
  if (items[end]?.type === "prepare_progress") end++;
  while (end < items.length && itemTurn(items[end]) === id) end++;
  return end;
}

// Only complete, contiguous turns may hide intermediate rows. Never bridge a missing prompt.
export function completedTurns(
  items: RenderItem[],
  turns: Turn[],
  active: string | null,
  summaries: TurnChangeSetSummary[] = [],
  protectedCalls = new Set<string>(),
) {
  const spans = new Map<number, CompletedSpan>();
  const records = new Map(turns.map((turn) => [turn.id, turn]));
  const changes = new Map(summaries.map((summary) => [summary.turn_id, summary]));
  for (let i = 0; i < items.length; i++) {
    const prompt = items[i];
    if (prompt.type !== "message" || !isStoredUserPrompt(prompt.message)) continue;
    const id = prompt.message.turn_id;
    const turn = id && records.get(id);
    if (
      !turn ||
      turn.session_id !== prompt.message.session_id ||
      id === active ||
      !successful(turn, changes.get(turn.id))
    )
      continue;
    const end = turnEnd(items, i, turn.id);
    if (end - i >= 3) {
      const span = eligibleSpan(
        items.slice(i, end),
        end,
        turn,
        changes.get(turn.id),
        protectedCalls,
      );
      if (span) {
        const start = items[i + 1]?.type === "prepare_progress" ? i + 2 : i + 1;
        spans.set(start, span);
      }
    }
    i = end - 1;
  }
  return spans;
}
