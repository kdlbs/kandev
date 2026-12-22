"use client";

import { useCallback, useEffect, useRef, useState } from "react";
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
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { executeBackgroundAction } from "@/lib/api/domains/background-work-api";
import { cn } from "@/lib/utils";

type Props = {
  sessionId: string;
  stopId: string;
  refresh?: readonly unknown[] | string;
};

export function ManualStopWakeups({ sessionId }: { sessionId: string }) {
  const stopId = useAppStore((state) => {
    if (state.taskSessions.items[sessionId]?.agent_profile_snapshot?.agent_name !== "opencode-acp")
      return;
    const last = state.messages.bySession[sessionId]?.findLast(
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

function useWakeups({ sessionId, stopId, refresh }: Props) {
  const [mode, setMode] = useState<"available" | "paused" | "none">();
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const revision = useRef(0);
  const confirmed = useRef(stopId);
  const changing = useRef(false);
  const request = useCallback(
    async (data: "inspect" | "paused" | "enabled") => {
      if (changing.current) return;
      const seq = ++revision.current;
      const change = data !== "inspect";
      if (change) {
        changing.current = true;
        setPending(true);
        setFailed(false);
      }
      try {
        const reply = await executeBackgroundAction(sessionId, {
          work_id: sessionId,
          run_id: change ? confirmed.current : stopId,
          action: "wakeups",
          data,
        });
        if (seq !== revision.current) return;
        if (reply.run_id) confirmed.current = reply.run_id;
        if (reply.success && reply.wakeups) {
          setMode(reply.wakeups);
          setFailed(false);
        } else if (change || confirmed.current !== stopId) setFailed(true);
      } catch {
        if (change && seq === revision.current) setFailed(true);
      } finally {
        if (change) {
          changing.current = false;
          setPending(false);
        }
      }
    },
    [sessionId, stopId],
  );
  useEffect(() => {
    const inspect = () => {
      if (!document.hidden) void request("inspect");
    };
    inspect();
    window.addEventListener("focus", inspect);
    return () => window.removeEventListener("focus", inspect);
  }, [request, refresh]);
  // Schedules can expire without a workload update. Once the provider
  // reports exhaustion, rely on focus, reconnect and workload updates.
  useEffect(() => {
    if (mode === "none") return;
    const timer = window.setInterval(() => {
      if (!document.hidden) void request("inspect");
    }, 15000);
    return () => window.clearInterval(timer);
  }, [mode, request]);
  return { mode, pending, failed, apply: () => request(mode === "paused" ? "enabled" : "paused") };
}

export function WakeupChip(props: Props) {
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
