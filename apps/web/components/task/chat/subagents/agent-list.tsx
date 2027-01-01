"use client";

import { IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { cn } from "@/lib/utils";
import {
  AgentStateIcon,
  agentStateLabelKey,
  computeAgentDurationMs,
  formatAgentDuration,
  isAgentLive,
  useAgentClock,
} from "./agent-row-status";
import { agentRowMiddleText, firstResultLine } from "./agent-row-text";
import { useAgentLatestStep } from "./use-agent-latest-step";

export type AgentListProps = {
  sessionId: string;
  agents: AgentView[];
  touchTargets?: boolean;
  onOpen: (agent: AgentView) => void;
  testId?: string;
};

const MAX_INDENT_DEPTH = 3;
const INDENT_PX = 16;

function AgentRowContent({
  agent,
  title,
  middle,
  now,
  touchTargets,
}: {
  agent: AgentView;
  title: string;
  middle: string;
  now: number;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  const waiting = agent.state === "waiting";
  const durationText = formatAgentDuration(
    computeAgentDurationMs({
      durationMs: agent.durationMs,
      startedAt: agent.startedAt,
      finishedAt: agent.finishedAt,
      now,
      live: isAgentLive(agent.state),
    }),
    t,
  );
  return (
    <>
      <AgentStateIcon state={agent.state} />
      <span
        data-testid={`agent-list-title-${agent.id}`}
        className={cn(
          "min-w-0 truncate text-[13px]",
          middle && !waiting ? "max-w-[60%] shrink-0" : "flex-1",
        )}
      >
        {title}
      </span>
      {middle && (
        <span
          data-testid={`agent-list-step-${agent.id}`}
          className={cn(
            "text-[11px] text-muted-foreground",
            waiting ? "shrink-0" : "min-w-0 flex-1 truncate",
          )}
        >
          {middle}
        </span>
      )}
      {durationText && (
        <span
          data-testid={`agent-list-duration-${agent.id}`}
          className="shrink-0 text-[11px] tabular-nums text-muted-foreground"
        >
          {durationText}
        </span>
      )}
      {agent.hasDetails && (
        <IconChevronRight
          aria-hidden="true"
          size={14}
          data-testid={`agent-list-chevron-${agent.id}`}
          className={cn(
            "shrink-0 text-muted-foreground transition-opacity",
            touchTargets
              ? "opacity-70"
              : "opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100",
          )}
        />
      )}
    </>
  );
}

function AgentListRow({
  sessionId,
  agent,
  now,
  touchTargets,
  onOpen,
}: {
  sessionId: string;
  agent: AgentView;
  now: number;
  touchTargets: boolean;
  onOpen: (agent: AgentView) => void;
}) {
  const { t } = useTranslation();
  const latestStep = useAgentLatestStep(
    sessionId,
    agent.id,
    agent.sourceMessageId,
    agent.state === "running",
  );
  const title = agent.title?.trim() || t("task:subagent");
  const middle = agentRowMiddleText(
    agent.state,
    latestStep,
    firstResultLine(agent.resultPreview),
    t,
  );
  const depth = Math.min(Math.max(agent.depth, 0), MAX_INDENT_DEPTH);
  const row = {
    "data-testid": `agent-list-row-${agent.id}`,
    title: middle ? `${title}: ${middle}` : title,
    className: cn(
      "group flex w-full min-w-0 items-center gap-2 rounded-md text-left text-foreground transition-colors",
      touchTargets ? "min-h-11 px-2.5 py-1.5" : "min-h-8 px-2 py-1",
      agent.hasDetails &&
        "cursor-pointer hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
    ),
    children: (
      <AgentRowContent
        agent={agent}
        title={title}
        middle={middle}
        now={now}
        touchTargets={touchTargets}
      />
    ),
  };
  return (
    <div
      data-testid={`agent-list-item-${agent.id}`}
      style={{ paddingLeft: `${depth * INDENT_PX}px` }}
    >
      {agent.hasDetails ? (
        <button
          {...row}
          type="button"
          aria-label={`${t("task:agentOpen")}, ${title}, ${t(agentStateLabelKey(agent.state))}`}
          onClick={() => onOpen(agent)}
        />
      ) : (
        <div {...row} />
      )}
    </div>
  );
}

/** Ordered agent rows shared by the activity summary, its phone drawer, and the Agents panel. */
export function AgentList({
  sessionId,
  agents,
  touchTargets = false,
  onOpen,
  testId,
}: AgentListProps) {
  const clockNow = useAgentClock(agents.some((agent) => isAgentLive(agent.state)));
  return (
    <div data-testid={testId ?? "agent-list"} className="min-w-0">
      {agents.map((agent) => (
        <AgentListRow
          key={agent.id}
          sessionId={sessionId}
          agent={agent}
          now={isAgentLive(agent.state) ? clockNow : Date.now()}
          touchTargets={touchTargets}
          onOpen={onOpen}
        />
      ))}
    </div>
  );
}
