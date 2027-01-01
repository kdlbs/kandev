import type { TFunction } from "i18next";
import { isStoredUserPrompt } from "@/lib/session-last-prompt";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { CommandWait, Message } from "@/lib/types/http";
import { countAgents, type AgentView } from "@/lib/subagents/subagent-views";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { outcomeLabel, summarizeBackgroundWork } from "./command-wait-summary";

export type ActivityChipSegment = {
  kind: "agents" | "background";
  text: string;
};

export type BackgroundSummary = ReturnType<typeof summarizeBackgroundWork>;

export type ActivitySummary = {
  background: BackgroundSummary;
  summaryAgents: AgentView[];
  runningAgents: number;
  segments: ActivityChipSegment[];
  label: string;
  visible: boolean;
  newestUserMessageAt: bigint | null;
};

/** Time of the newest message the user sent, ignoring synthetic ones. */
export function latestUserMessageTime(messages: readonly (Message | undefined)[]): bigint | null {
  let latest: bigint | null = null;
  for (const message of messages) {
    if (!message || !isStoredUserPrompt(message)) continue;
    const at = parseStrictRfc3339Timestamp(message.created_at);
    if (at !== null && (latest === null || at > latest)) latest = at;
  }
  return latest;
}

function agentWorkIds(agent: AgentView): string[] {
  return [agent.workload?.work_id, agent.id].filter((id): id is string => Boolean(id));
}

function isWaitReferencedAgent(agent: AgentView, wait: CommandWait | null | undefined): boolean {
  if (!wait) return false;
  const ids = agentWorkIds(agent);
  const unconfirmed = new Set(wait.unconfirmed_work_ids ?? []);
  const live = new Set(wait.live_work_ids ?? []);
  const finished = new Set(wait.finished_work_ids ?? []);
  if (ids.some((id) => unconfirmed.has(id))) return true;
  if (agent.state === "running" && ids.some((id) => live.has(id))) return true;
  return (
    ["completed", "failed", "stopped", "unknown"].includes(agent.state) &&
    ids.some((id) => finished.has(id))
  );
}

function finishedAfter(agent: AgentView, threshold: bigint | null): boolean {
  if (threshold === null) return false;
  const finishedAt = parseStrictRfc3339Timestamp(agent.finishedAt);
  if (finishedAt !== null) return finishedAt > threshold;
  if (!["completed", "failed", "stopped"].includes(agent.state)) return false;
  const startedAt = parseStrictRfc3339Timestamp(agent.startedAt);
  return startedAt !== null && startedAt > threshold;
}

/** Agents shown in the summary: running/waiting first, then recent or wait-referenced. */
export function selectSummaryAgents({
  agents,
  commandWait,
  newestUserMessageAt,
}: {
  agents: readonly AgentView[];
  commandWait?: CommandWait | null;
  newestUserMessageAt: bigint | null;
}): AgentView[] {
  const active: AgentView[] = [];
  const finished: AgentView[] = [];
  for (const agent of agents) {
    const isActive = agent.state === "running" || agent.state === "waiting";
    const included =
      isActive ||
      isWaitReferencedAgent(agent, commandWait) ||
      finishedAfter(agent, newestUserMessageAt);
    if (!included) continue;
    (isActive ? active : finished).push(agent);
  }
  return [...active, ...finished];
}

function buildChipSegments({
  runningAgents,
  background,
  commandWait,
  t,
}: {
  runningAgents: number;
  background: BackgroundSummary;
  commandWait?: CommandWait | null;
  t: TFunction;
}): ActivityChipSegment[] {
  const segments: ActivityChipSegment[] = [];
  if (runningAgents > 0) {
    segments.push({ kind: "agents", text: t("task:agentCount", { count: runningAgents }) });
  }
  let backgroundText: string | undefined;
  if (background.label) {
    backgroundText = background.label;
  } else if (background.count > 0) {
    backgroundText = t("task:backgroundCount", { count: background.count });
  }
  if (backgroundText) segments.push({ kind: "background", text: backgroundText });
  if (segments.length === 0 && commandWait) {
    segments.push({
      kind: "background",
      text:
        (commandWait.active ? undefined : outcomeLabel(commandWait, t)) ??
        t("task:backgroundCount", { count: commandWait.active }),
    });
  }
  return segments;
}

/** Derive chip segments, the two-section summary, and focus/visibility state. */
export function summarizeActivity({
  agents,
  runningWorkloads,
  workloads,
  commandWait,
  prompts = [],
  t,
}: {
  agents: readonly AgentView[];
  runningWorkloads: readonly WorkloadRunObservation[];
  workloads: readonly WorkloadRunObservation[];
  commandWait?: CommandWait | null;
  prompts?: readonly (Message | undefined)[];
  t: TFunction;
}): ActivitySummary {
  const newestUserMessageAt = latestUserMessageTime(prompts);
  const background = summarizeBackgroundWork([...runningWorkloads], [...workloads], commandWait, t);
  const runningAgents = countAgents(agents).running;
  const segments = buildChipSegments({
    runningAgents,
    background,
    commandWait,
    t,
  });
  return {
    background,
    summaryAgents: selectSummaryAgents({ agents, commandWait, newestUserMessageAt }),
    runningAgents,
    segments,
    label: segments.map((segment) => segment.text).join(" · "),
    visible:
      runningAgents > 0 ||
      background.count > 0 ||
      Boolean(background.label) ||
      Boolean(commandWait),
    newestUserMessageAt,
  };
}
