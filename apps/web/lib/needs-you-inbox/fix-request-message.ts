import type { PRAttentionPR } from "@/lib/types/pr-attention";

// i18n-exempt: Labels are part of the agent-facing repair prompt contract.
const FIXABLE_REASON_LABELS = {
  merge_conflict: "Merge conflict",
  checks_failed: "Checks failed",
  unresolved_threads: "Unresolved threads",
  changes_requested: "Changes requested",
} as const;

const FIXABLE_REASON_ORDER = [
  "merge_conflict",
  "checks_failed",
  "unresolved_threads",
  "changes_requested",
] as const;

export function isFixableReason(kind: string): boolean {
  return Object.hasOwn(FIXABLE_REASON_LABELS, kind);
}

function safePromptLabel(value: string): string {
  return value.replace(/[\r\n<>`]/g, " ").trim();
}

function fixableReasons(pr: PRAttentionPR): string[] {
  const currentKinds = new Set(
    pr.reasons.filter((reason) => !reason.stale).map((reason) => reason.kind),
  );
  return FIXABLE_REASON_ORDER.filter((kind) => currentKinds.has(kind)).map(
    (kind) => FIXABLE_REASON_LABELS[kind],
  );
}

export function canAskAgentToFix(sessionId: string, prs: readonly PRAttentionPR[]): boolean {
  return sessionId.trim().length > 0 && buildFixRequestMessage(prs) !== null;
}

export function buildFixRequestMessage(prs: readonly PRAttentionPR[]): string | null {
  const lines = prs.flatMap((pr) => {
    const reasons = fixableReasons(pr);
    if (reasons.length === 0) return [];
    return [
      `- ${safePromptLabel(pr.owner)}/${safePromptLabel(pr.repo)} #${pr.number}: ${reasons.join(", ")}`,
    ];
  });
  if (lines.length === 0) return null;
  // i18n-exempt: This message is sent to the task session as an agent prompt.
  return `Please fix the following pull request issues:\n${lines.join("\n")}`;
}
