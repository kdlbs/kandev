"use client";

import { IconX } from "@tabler/icons-react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { AgentList } from "../subagents/agent-list";

export function AgentListDrawer({
  sessionId,
  agents,
  onOpenAgent,
  onClose,
  onReturnFocus,
}: {
  sessionId: string;
  agents: AgentView[];
  onOpenAgent: (agent: AgentView) => void;
  onClose: () => void;
  onReturnFocus: () => void;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  return (
    <Drawer
      open
      direction={isMobile ? "bottom" : "right"}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DrawerContent
        data-testid="background-work-agents-drawer"
        style={{ height: "100dvh", maxHeight: "100dvh", marginTop: 0 }}
        className={cn(
          "h-dvh max-h-dvh gap-0 overflow-hidden p-0",
          !isMobile && "data-[vaul-drawer-direction=right]:sm:max-w-xl",
        )}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          onReturnFocus();
        }}
      >
        <DrawerHeader className="sr-only">
          <DrawerTitle>{t("common:agents")}</DrawerTitle>
          <DrawerDescription>{t("task:agentDetailsDescription")}</DrawerDescription>
        </DrawerHeader>
        <div className="flex h-full min-h-0 min-w-0 flex-col bg-background pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]">
          <div className="flex shrink-0 items-center gap-1 border-b border-border/60 px-3 py-1">
            <span className="min-w-0 flex-1 truncate text-xs font-medium text-foreground/80">
              {t("common:agents")}
            </span>
            <button
              type="button"
              onClick={onClose}
              aria-label={t("task:backgroundWorkClose")}
              data-testid="background-work-agents-drawer-close"
              className="inline-flex min-h-11 min-w-11 shrink-0 cursor-pointer items-center justify-center rounded px-2 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <IconX aria-hidden size={15} />
            </button>
          </div>
          <div className="min-h-0 min-w-0 flex-1 overflow-y-auto overflow-x-hidden overscroll-contain p-1.5">
            <AgentList
              sessionId={sessionId}
              agents={agents}
              touchTargets={isMobile || !isFinePointer}
              onOpen={onOpenAgent}
              testId="background-work-all-agents-list"
            />
          </div>
        </div>
      </DrawerContent>
    </Drawer>
  );
}
