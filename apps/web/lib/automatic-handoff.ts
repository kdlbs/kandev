export type AutomaticHandoff = {
  outcome: "switched" | "retried";
  failureCode: string;
  from: string;
  to: string;
};

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function text(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

/** Read the handoff that Kandev recorded on a recovery message. */
export function readAutomaticHandoff(metadata: unknown): AutomaticHandoff | null {
  const record = isRecord(metadata) ? metadata.automatic_handoff : null;
  if (!isRecord(record)) return null;
  const outcome = record.outcome;
  if (outcome !== "switched" && outcome !== "retried") return null;
  const failureCode = text(record.failure_code);
  const from = text(record.from_name);
  const to = text(record.to_name);
  if (!failureCode || !from || !to) return null;
  return { outcome, failureCode, from, to };
}

const TEXT_KEYS = {
  quota_limited: { switched: "chat:handoffQuotaSwitched", retried: "chat:handoffQuotaRetried" },
  rate_limited: { switched: "chat:handoffRateSwitched", retried: "chat:handoffRateRetried" },
  unavailable: {
    switched: "chat:handoffUnavailableSwitched",
    retried: "chat:handoffUnavailableRetried",
  },
} as const;

/** Select the sentence for a handoff. Other failure codes read as unavailable. */
export function automaticHandoffTextKey({ failureCode, outcome }: AutomaticHandoff) {
  const reason =
    failureCode === "quota_limited" || failureCode === "rate_limited" ? failureCode : "unavailable";
  return TEXT_KEYS[reason][outcome];
}
