"use client";

import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useSubagents } from "@/hooks/domains/session/use-subagents";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { cn } from "@/lib/utils";
import { PanelBody, PanelRoot } from "../../panel-primitives";
import { AgentList } from "./agent-list";
import { useOpenAgent } from "./open-agent";

export type AgentsPanelProps = {
  touchTargets?: boolean;
};

export function AgentsPanel({ touchTargets = false }: AgentsPanelProps) {
  const { t } = useTranslation();
  const sessionId = useAppStore((state) => state.tasks.activeSessionId);
  const { agents, isInitialLoading, loadError, reload } = useSubagents(sessionId);
  const openAgent = useOpenAgent();

  const handleOpen = useCallback(
    (agent: AgentView) => {
      if (!sessionId) return;
      openAgent({
        sessionId,
        callId: agent.id,
        title: agent.title?.trim() || t("task:subagent"),
      });
    },
    [openAgent, sessionId, t],
  );

  const showEmpty = !isInitialLoading && !loadError && agents.length === 0;
  return (
    <PanelRoot data-testid="agents-panel">
      {loadError && (
        <div
          data-testid="agents-panel-error"
          role="alert"
          className="flex shrink-0 flex-wrap items-center gap-2 border-b border-border px-3 py-2 text-xs text-muted-foreground"
        >
          <span className="min-w-0 flex-1">{t("task:agentsPanelLoadFailed")}</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void reload()}
            className={cn("cursor-pointer", touchTargets && "min-h-11")}
          >
            {t("task:retry")}
          </Button>
        </div>
      )}
      <PanelBody padding={false} className="min-h-0 flex-1 overflow-auto">
        {isInitialLoading && (
          <div
            data-testid="agents-panel-loading"
            role="status"
            className="p-3 text-xs text-muted-foreground"
          >
            {t("task:loading")}
          </div>
        )}
        {showEmpty && (
          <div data-testid="agents-panel-empty" className="p-3 text-xs text-muted-foreground">
            {t("task:noAgentsYet")}
          </div>
        )}
        {!isInitialLoading && agents.length > 0 && (
          <div data-testid="agents-panel-list" className="p-1.5">
            <AgentList
              sessionId={sessionId ?? ""}
              agents={agents}
              touchTargets={touchTargets}
              onOpen={handleOpen}
            />
          </div>
        )}
      </PanelBody>
    </PanelRoot>
  );
}
