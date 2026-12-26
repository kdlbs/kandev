"use client";

import { useState } from "react";
import { IconPlayerPause, IconPlayerPlay } from "@tabler/icons-react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Tooltip, TooltipTrigger, TooltipContent } from "@kandev/ui/tooltip";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { timelineMessages } from "@/lib/state/slices/session/timeline";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useWakeups, type WakeupOwner } from "@/hooks/domains/session/use-wakeups";
import { cn } from "@/lib/utils";

export function ManualStopWakeups({ sessionId }: { sessionId: string }) {
  const stopId = useAppStore((state) => {
    if (state.taskSessions.items[sessionId]?.agent_profile_snapshot?.agent_name !== "opencode-acp")
      return;
    const last = timelineMessages(state.messages, sessionId)?.findLast(
      (m) => m.type === "status" || m.author_type === "user",
    );
    return last?.metadata?.cancelled === true ? last.id : undefined;
  });
  const work = useAppStore((state) => state.backgroundWork.workloadsBySessionId[sessionId]);
  const status = useAppStore((state) => state.connection.status);
  if (!stopId) return null;
  return (
    <WakeupChip
      key={stopId}
      sessionId={sessionId}
      stopId={stopId}
      refresh={status === "connected" ? work : status}
    />
  );
}

export function WakeupChip(props: WakeupOwner) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touch = isMobile || !isFinePointer;
  const [open, setOpen] = useState(false);
  const { mode, pending, failed, apply } = useWakeups(props);
  if (!mode || mode === "none") return null;
  const paused = mode === "paused";
  const Icon = paused ? IconPlayerPlay : IconPlayerPause;
  const label = paused ? t("task:resumeWakeups") : t("task:pauseWakeups");
  const help = paused ? t("task:resumeWakeupsHelp") : t("task:pauseWakeupsHelp");
  const confirm = () => {
    setOpen(false);
    void apply();
  };
  const trigger = (
    <button
      type="button"
      className={cn(
        "inline-flex shrink-0 cursor-pointer items-center justify-center gap-1 whitespace-nowrap rounded-full border text-[11px] font-medium focus-visible:ring-2 focus-visible:ring-ring aria-busy:opacity-60",
        paused
          ? "border-amber-500/40 bg-amber-500/10 text-amber-700 hover:bg-amber-500/20 dark:text-amber-400"
          : "border-border bg-muted/50 text-muted-foreground hover:bg-muted",
        touch ? "min-h-11 min-w-11 px-3" : "h-6 px-2.5",
      )}
      aria-busy={pending}
      aria-disabled={pending}
      onClick={touch || pending ? undefined : confirm}
    >
      <Icon aria-hidden className="size-3" />
      {label}
    </button>
  );
  return (
    <>
      {touch ? (
        <Drawer
          open={open}
          onOpenChange={(value) => {
            if (!pending || !value) setOpen(value);
          }}
        >
          <DrawerTrigger asChild>{trigger}</DrawerTrigger>
          <DrawerContent>
            <DrawerHeader>
              <DrawerTitle>{label}</DrawerTitle>
              <DrawerDescription>{help}</DrawerDescription>
            </DrawerHeader>
            <Button className="m-4 min-h-11" disabled={pending} onClick={confirm}>
              {label}
            </Button>
          </DrawerContent>
        </Drawer>
      ) : (
        <Tooltip>
          <TooltipTrigger asChild>{trigger}</TooltipTrigger>
          <TooltipContent side="top" sideOffset={6} className="max-w-72 whitespace-normal">
            {help}
          </TooltipContent>
        </Tooltip>
      )}
      {failed && (
        <span role="alert" className="text-xs text-destructive">
          {t("task:wakeupChangeFailed")}
        </span>
      )}
    </>
  );
}
