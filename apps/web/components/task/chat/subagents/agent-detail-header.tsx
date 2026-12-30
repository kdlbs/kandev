"use client";

import { useState, type ReactNode } from "react";
import { IconChevronLeft, IconChevronRight, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { canRunWorkloadAction } from "@/lib/background-work/capabilities";
import { cn } from "@/lib/utils";
import type { AgentState, AgentView } from "@/lib/subagents/subagent-views";
import { AgentStateIcon } from "./agent-row-status";

export function detailActionButtonClass(touchTargets: boolean) {
  return cn("cursor-pointer", touchTargets && "min-h-11 min-w-11");
}

function AgentDetailActions({
  agent,
  touchTargets,
  onShowInChat,
  onStop,
}: {
  agent: AgentView;
  touchTargets: boolean;
  onShowInChat: () => void;
  onStop: () => void;
}) {
  const { t } = useTranslation();
  const canStop = Boolean(agent.workload && canRunWorkloadAction(agent.workload, "stop"));
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-2">
      {agent.sourceMessageId && (
        <Button
          type="button"
          variant="outline"
          onClick={onShowInChat}
          className={detailActionButtonClass(touchTargets)}
        >
          {t("task:agentShowInChat")}
        </Button>
      )}
      {canStop && (
        <Button
          type="button"
          variant="outline"
          onClick={onStop}
          className={detailActionButtonClass(touchTargets)}
        >
          {t("task:stop")}
        </Button>
      )}
    </div>
  );
}

export function AgentDetailHeader({
  agent,
  title,
  line,
  drawer,
  touchTargets,
  onBack,
  onClose,
  onShowInChat,
  onStop,
}: {
  agent: AgentView;
  title: string;
  line: string;
  drawer: boolean;
  touchTargets: boolean;
  onBack?: () => void;
  onClose?: () => void;
  onShowInChat: () => void;
  onStop: () => void;
}) {
  const { t } = useTranslation();
  const actions = (
    <AgentDetailActions
      agent={agent}
      touchTargets={touchTargets}
      onShowInChat={onShowInChat}
      onStop={onStop}
    />
  );
  const titleRow = (
    <>
      <AgentStateIcon state={agent.state} />
      <h2
        data-testid="agent-detail-title"
        title={title}
        className="min-w-0 flex-1 truncate text-xs font-semibold text-foreground"
      >
        {title}
      </h2>
    </>
  );
  const metadata = (
    <div
      data-testid="agent-detail-meta"
      className="mt-1 truncate text-[11px] text-muted-foreground"
    >
      {line}
    </div>
  );

  return (
    <header
      data-testid="agent-detail-header"
      className={cn(
        "shrink-0 border-b border-border px-3 py-2",
        drawer && "pt-[calc(0.5rem+env(safe-area-inset-top))]",
      )}
    >
      {drawer ? (
        <>
          <div className="flex min-w-0 items-center gap-1">
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("task:back")}
              onClick={onBack}
              className={detailActionButtonClass(true)}
            >
              <IconChevronLeft aria-hidden="true" size={16} />
            </Button>
            {titleRow}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={t("task:close")}
              onClick={onClose}
              className={detailActionButtonClass(true)}
            >
              <IconX aria-hidden="true" size={14} />
            </Button>
          </div>
          {metadata}
          <div className="mt-1">{actions}</div>
        </>
      ) : (
        <>
          <div className="flex min-w-0 items-center gap-2">
            {titleRow}
            {actions}
          </div>
          {metadata}
        </>
      )}
    </header>
  );
}

export function PromptDisclosure({
  prompt,
  touchTargets,
}: {
  prompt: string;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <div className="mb-2">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((value) => !value)}
        className={cn(
          "flex w-full cursor-pointer items-center gap-2.5 text-left text-xs text-muted-foreground hover:text-foreground",
          touchTargets && "min-h-11",
        )}
      >
        <IconChevronRight
          aria-hidden="true"
          size={14}
          className={cn("shrink-0 transition-transform", open && "rotate-90")}
        />
        {t("task:prompt")}
      </button>
      {open && (
        <p className="mt-1 pl-6 whitespace-pre-wrap break-words text-xs text-foreground">
          {prompt}
        </p>
      )}
    </div>
  );
}

export function emptyMessageForState(state: AgentState, t: (key: string) => string): string {
  if (state === "running" || state === "waiting") return t("task:agentNoMessagesYet");
  if (state === "started") return t("task:agentBackgroundNoProgress");
  return t("task:agentNoReportedMessages");
}

export function DetailLoadError({
  touchTargets,
  onRetry,
}: {
  touchTargets: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      data-testid="agent-detail-load-error"
      className="mb-2 flex flex-wrap items-center gap-2 text-xs text-muted-foreground"
      role="status"
    >
      <span>{t("task:agentLoadFailed")}</span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={onRetry}
        className={detailActionButtonClass(touchTargets)}
      >
        {t("task:retry")}
      </Button>
    </div>
  );
}

export function AgentDetailState({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div
      data-testid="agent-detail-panel"
      className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden bg-card text-card-foreground"
    >
      <header className="shrink-0 border-b border-border px-3 py-2">
        <h2 className="truncate text-xs font-semibold text-foreground" title={title}>
          {title}
        </h2>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 py-4 text-xs text-muted-foreground">
        {children}
      </div>
    </div>
  );
}
