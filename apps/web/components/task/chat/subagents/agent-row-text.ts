import type { TFunction } from "i18next";
import type { AgentState } from "@/lib/subagents/subagent-views";
import { agentStateLabelKey } from "./agent-row-status";

/** The first non-empty line of a finished result. */
export function firstResultLine(resultText: string | undefined): string {
  if (!resultText) return "";
  for (const line of resultText.split("\n")) {
    const trimmed = line.trim();
    if (trimmed) return trimmed;
  }
  return "";
}

/** Middle-column copy shared by chat agent rows and agent lists. */
export function agentRowMiddleText(
  state: AgentState,
  latestStep: string | null | undefined,
  resultLine: string,
  t: TFunction,
): string {
  if (state === "running") return latestStep ?? "";
  if (state === "waiting") return t("task:workflowUsage.waitingForYou");
  if (state === "completed") return resultLine;
  if (state === "failed") {
    return resultLine ? `${t("task:failed")}: ${resultLine}` : t("task:failed");
  }
  return t(agentStateLabelKey(state));
}
