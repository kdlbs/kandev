import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";

const WARNING_ID_SUFFIX = ":copilot-skill-budget-warning";

export type CopilotSkillBudgetWarning = {
  at?: string;
  text?: string;
  revision?: number;
};

/** Stable frontend-only row id for one session's Copilot skill budget warning. */
export function copilotSkillBudgetWarningMessageId(sessionId: string): string {
  return `${sessionId}${WARNING_ID_SUFFIX}`;
}

export function isCopilotSkillBudgetWarningMessageId(id: string): boolean {
  return id.endsWith(WARNING_ID_SUFFIX);
}

function earliestWarningTime(
  existing: string | undefined,
  incoming: string | undefined,
): string | undefined {
  if (!incoming) return existing;
  if (!existing) return incoming;
  const existingTime = parseTurnTimestamp(existing);
  const incomingTime = parseTurnTimestamp(incoming);
  if (existingTime === null) return incoming;
  if (incomingTime === null) return existing;
  return incomingTime < existingTime ? incoming : existing;
}

/**
 * Merges a live or hydrated warning snapshot. The first receipt time is the
 * earliest observed value; text and revision come from the higher revision.
 * A missing field from an older response keeps the existing value.
 */
export function mergeCopilotSkillBudgetWarning(
  existing: CopilotSkillBudgetWarning | undefined,
  incoming: CopilotSkillBudgetWarning | undefined,
): CopilotSkillBudgetWarning | undefined {
  if (!incoming) return existing;
  const at = earliestWarningTime(existing?.at, incoming.at);
  if (!existing) {
    return {
      at: incoming.at,
      text: incoming.text,
      revision: incoming.revision ?? 0,
    };
  }
  const existingRevision = existing.revision ?? 0;
  const incomingRevision = incoming.revision ?? 0;
  if (incomingRevision < existingRevision) {
    return {
      at: at ?? existing.at,
      text: existing.text,
      revision: existingRevision,
    };
  }
  return {
    at: at ?? existing.at,
    text: incoming.text || existing.text,
    revision: Math.max(existingRevision, incomingRevision),
  };
}
