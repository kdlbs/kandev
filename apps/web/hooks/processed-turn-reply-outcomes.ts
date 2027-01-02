import { useMemo } from "react";
import type { Message } from "@/lib/types/http";
import { computeEmptyTurnNotice, type ReplyOutcome } from "@/lib/ws/handlers/empty-turn-notice";
import type { AvailableCommand } from "@/lib/state/slices/session-runtime/types";
import { linkUnansweredQuestion } from "./processed-unanswered-question";

/** A completed turn's durable outcome joined with its loaded prompt. */
export type TurnReplyOutcome = {
  turnId: string;
  replyOutcome: ReplyOutcome;
  completedAt?: string;
};

export type ProjectTurnReplyOutcomesOptions = {
  sessionId: string | null;
  taskId: string | null;
  outcomes?: TurnReplyOutcome[];
  availableCommands?: AvailableCommand[];
  isPassthrough?: boolean;
  isEphemeralSurface?: boolean;
};

type TurnFacts = {
  promptIndex: number;
  lastIndex: number;
  userMessage?: Message;
  hasSubagentTask: boolean;
};

type SyntheticNotice = {
  message: Message;
  isConfigurationReceipt: boolean;
};

type TurnIndex = {
  facts: Map<string, TurnFacts>;
  notices: Map<string, SyntheticNotice>;
  ids: Set<string>;
};

function isEmptyTurnNotice(message: Message): boolean {
  return (message.metadata as { empty_turn?: boolean } | undefined)?.empty_turn === true;
}

function isConfigurationReceipt(message: Message): boolean {
  const metadata = message.metadata as
    | { configuration_command_feedback?: boolean; configuration_picker_feedback?: boolean }
    | undefined;
  return (
    metadata?.configuration_command_feedback === true ||
    metadata?.configuration_picker_feedback === true
  );
}

/** Indexes the transcript once so each committed outcome is O(1) work. */
function indexTranscript(messages: Message[]): TurnIndex {
  const facts = new Map<string, TurnFacts>();
  const notices = new Map<string, SyntheticNotice>();
  const ids = new Set<string>();
  for (let index = 0; index < messages.length; index++) {
    const message = messages[index];
    ids.add(message.id);
    const turnId = message.turn_id;
    if (!turnId) continue;
    let fact = facts.get(turnId);
    if (!fact) {
      fact = { promptIndex: -1, lastIndex: index, hasSubagentTask: false };
      facts.set(turnId, fact);
    }
    fact.lastIndex = index;
    if (message.author_type === "user") {
      fact.promptIndex = index;
      fact.userMessage = message;
    } else if (message.author_type === "agent") {
      const metadata = message.metadata as { normalized?: { kind?: string } } | undefined;
      if (metadata?.normalized?.kind === "subagent_task") fact.hasSubagentTask = true;
    }
    if (isEmptyTurnNotice(message)) {
      notices.set(turnId, {
        message,
        isConfigurationReceipt: isConfigurationReceipt(message),
      });
    }
  }
  return { facts, notices, ids };
}

function buildNotice(
  options: ProjectTurnReplyOutcomesOptions,
  outcome: TurnReplyOutcome,
  userMessage: Message | undefined,
): Message | null {
  if (!options.sessionId || !options.taskId) return null;
  return computeEmptyTurnNotice({
    sessionId: options.sessionId,
    taskId: options.taskId,
    turnId: outcome.turnId,
    hadOutput: undefined,
    replyOutcome: outcome.replyOutcome,
    isEphemeralSurface: false,
    messages: userMessage ? [userMessage] : [],
    availableCommands: options.availableCommands,
    now: outcome.completedAt ?? "",
  });
}

function presentationMatches(existing: Message, notice: Message): boolean {
  const existingMetadata = existing.metadata as
    | { variant?: unknown; message?: unknown }
    | undefined;
  const noticeMetadata = notice.metadata as { variant?: unknown; message?: unknown } | undefined;
  return (
    existing.content === notice.content &&
    existingMetadata?.variant === noticeMetadata?.variant &&
    existingMetadata?.message === noticeMetadata?.message
  );
}

/**
 * Reconciles an existing live synthetic row with the turn's committed outcome.
 * Returns undefined when it already matches, null when it must be removed, or
 * the replacement row. Live configuration receipts always win.
 */
function reconcileExistingNotice(
  existing: SyntheticNotice,
  facts: TurnFacts | undefined,
  options: ProjectTurnReplyOutcomesOptions,
  outcome: TurnReplyOutcome,
): Message | null | undefined {
  if (outcome.replyOutcome === "none") {
    return existing.isConfigurationReceipt ? undefined : null;
  }
  if (existing.isConfigurationReceipt) return undefined;
  if (facts?.hasSubagentTask) return undefined;
  const hasPrompt = Boolean(facts && facts.promptIndex >= 0 && facts.userMessage);
  // Content-filter evidence replaces a stale generic hint even before the
  // prompt page hydrates; an empty outcome keeps the row until its prompt loads.
  if (!hasPrompt && outcome.replyOutcome !== "content_filtered") return undefined;
  const notice = buildNotice(options, outcome, hasPrompt ? facts?.userMessage : undefined);
  if (!notice || presentationMatches(existing.message, notice)) return undefined;
  return {
    ...existing.message,
    content: notice.content,
    metadata: notice.metadata,
  };
}

function applyReconciliation(
  messages: Message[],
  facts: Map<string, TurnFacts>,
  removals: Set<string>,
  replacements: Map<string, Message>,
  insertions: Map<string, Message>,
): Message[] {
  if (removals.size === 0 && replacements.size === 0 && insertions.size === 0) {
    return messages;
  }
  const result: Message[] = [];
  for (let index = 0; index < messages.length; index++) {
    const message = messages[index];
    if (removals.has(message.id)) continue;
    result.push(replacements.get(message.id) ?? message);
    const turnId = message.turn_id;
    if (!turnId || facts.get(turnId)?.lastIndex !== index) continue;
    const notice = insertions.get(turnId);
    if (!notice) continue;
    result.push(notice);
    insertions.delete(turnId);
  }
  for (const notice of insertions.values()) result.push(notice);
  return result;
}

type ReconciliationPlan = {
  options: ProjectTurnReplyOutcomesOptions;
  facts: Map<string, TurnFacts>;
  notices: Map<string, SyntheticNotice>;
  ids: Set<string>;
  removals: Set<string>;
  replacements: Map<string, Message>;
  insertions: Map<string, Message>;
};

function canProject(messages: Message[], options: ProjectTurnReplyOutcomesOptions): boolean {
  return Boolean(
    options.sessionId &&
    options.taskId &&
    !options.isPassthrough &&
    !options.isEphemeralSurface &&
    options.outcomes?.length &&
    messages.length > 0,
  );
}

function planOutcome(plan: ReconciliationPlan, outcome: TurnReplyOutcome): void {
  const existing = plan.notices.get(outcome.turnId);
  if (existing) {
    const reconciled = reconcileExistingNotice(
      existing,
      plan.facts.get(outcome.turnId),
      plan.options,
      outcome,
    );
    if (reconciled === null) plan.removals.add(existing.message.id);
    else if (reconciled) plan.replacements.set(existing.message.id, reconciled);
    return;
  }
  const fact = plan.facts.get(outcome.turnId);
  if (
    outcome.replyOutcome === "none" ||
    !fact ||
    fact.promptIndex < 0 ||
    !fact.userMessage ||
    fact.hasSubagentTask
  ) {
    return;
  }
  const notice = buildNotice(plan.options, outcome, fact.userMessage);
  if (!notice || plan.ids.has(notice.id)) return;
  plan.insertions.set(outcome.turnId, notice);
}

/**
 * Projects or reconciles one status row under each loaded prompt whose turn
 * committed a durable empty or content-filtered outcome. It never infers
 * emptiness from a partial history: a turn without a loaded prompt row is
 * omitted until its page arrives. Existing live rows are updated in place or
 * removed when the committed outcome supersedes them.
 */
export function projectTurnReplyOutcomes(
  messages: Message[],
  options: ProjectTurnReplyOutcomesOptions,
): Message[] {
  const outcomes = options.outcomes;
  if (!outcomes || !canProject(messages, options)) return messages;
  const { facts, notices, ids } = indexTranscript(messages);
  const plan: ReconciliationPlan = {
    options,
    facts,
    notices,
    ids,
    removals: new Set(),
    replacements: new Map(),
    insertions: new Map(),
  };
  for (const outcome of outcomes) planOutcome(plan, outcome);
  return applyReconciliation(messages, facts, plan.removals, plan.replacements, plan.insertions);
}

/** Committed outcome rows, then the latest row's link to an unanswered question. */
export function projectTurnMessages(
  messages: Message[],
  options: ProjectTurnReplyOutcomesOptions,
): Message[] {
  return linkUnansweredQuestion(projectTurnReplyOutcomes(messages, options));
}

/** Memoized projection for the chat pipeline. */
export function useProjectedMessages(
  messages: Message[],
  taskId: string | null,
  resolvedSessionId: string | null,
  options: {
    turnReplyOutcomes?: TurnReplyOutcome[];
    availableCommands?: AvailableCommand[];
    isPassthrough?: boolean;
    isEphemeralSurface?: boolean;
  },
): Message[] {
  return useMemo(
    () =>
      projectTurnMessages(messages, {
        sessionId: resolvedSessionId,
        taskId,
        outcomes: options.turnReplyOutcomes,
        availableCommands: options.availableCommands,
        isPassthrough: options.isPassthrough,
        isEphemeralSurface: options.isEphemeralSurface,
      }),
    [
      messages,
      resolvedSessionId,
      taskId,
      options.turnReplyOutcomes,
      options.availableCommands,
      options.isPassthrough,
      options.isEphemeralSurface,
    ],
  );
}
