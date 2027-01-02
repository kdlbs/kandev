import type { AvailableAgent } from "@/lib/types/http-agents";

const CONNECTION_SUFFIX = /-(?:app-server|acp)$/;
const BUILTIN_AGENT_LABELS: Record<string, string> = { claude: "Claude", codex: "Codex" };

export type UsageAgentOption = Pick<AvailableAgent, "name" | "display_name">;

export function canonicalUsageAgentId(agent: string | null | undefined): string {
  return agent?.replace(CONNECTION_SUFFIX, "") ?? "";
}

export function usageAgentFilterValue(agent: string | null | undefined): string {
  return canonicalUsageAgentId(agent) || "unknown";
}

export function usageAgentLabel(
  agent: string | null | undefined,
  available: UsageAgentOption[],
  t: (key: string) => string,
): string {
  const canonical = canonicalUsageAgentId(agent);
  if (!canonical) return t("common:unknown");
  const match = available.find((item) => canonicalUsageAgentId(item.name) === canonical);
  return match?.display_name || match?.name || BUILTIN_AGENT_LABELS[canonical] || canonical;
}
