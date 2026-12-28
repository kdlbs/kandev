"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconEyeOff, IconHelpCircle, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { useAppStore } from "@/components/state-provider";
import { NewSessionDialog } from "@/components/task/new-session-dialog";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { EnvironmentRetryAction } from "./environment-group";

/** The negative margin keeps the 44px touch target from stretching the text line. */
const WHY_CLASS =
  "h-auto cursor-pointer p-0 align-baseline text-xs pointer-coarse:-my-3 pointer-coarse:min-h-11 pointer-coarse:min-w-11 max-md:-my-3 max-md:min-h-11 max-md:min-w-11";

/** Explanation behind "Why?": a popover on fine pointers, a bottom drawer on touch layouts. */
function WhyDetails({ title, children }: { title: string; children: ReactNode }) {
  const { t } = useTranslation();
  const touch = useTouchDrawer();
  const [open, setOpen] = useState(false);
  const trigger = (
    <Button
      type="button"
      variant="link"
      size="sm"
      className={WHY_CLASS}
      data-testid="env-status-why"
      onClick={touch ? () => setOpen(true) : undefined}
    >
      {t("task:envPanelStatusWhy")}
    </Button>
  );
  if (touch) {
    return (
      <>
        {trigger}
        <Drawer open={open} onOpenChange={setOpen}>
          <DrawerContent data-testid="env-status-details">
            <DrawerHeader className="text-left">
              <DrawerTitle className="text-base">{title}</DrawerTitle>
              <DrawerDescription asChild>
                <div className="space-y-2 text-sm">{children}</div>
              </DrawerDescription>
            </DrawerHeader>
            <DrawerFooter>
              <DrawerClose asChild>
                <Button type="button" variant="outline" className="min-h-11">
                  {t("common:close")}
                </Button>
              </DrawerClose>
            </DrawerFooter>
          </DrawerContent>
        </Drawer>
      </>
    );
  }
  return (
    <Popover>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent align="start" className="gap-2" data-testid="env-status-details">
        <p className="font-medium">{title}</p>
        <div className="space-y-2 leading-relaxed text-muted-foreground">{children}</div>
      </PopoverContent>
    </Popover>
  );
}

function StatusRow({
  icon,
  text,
  testId,
  why,
  action,
}: {
  icon: ReactNode;
  text: string;
  testId: string;
  why: ReactNode;
  action: ReactNode;
}) {
  return (
    <div className="flex w-full flex-wrap items-center justify-end gap-x-2 gap-y-2">
      <span className="flex min-w-0 flex-[1_1_17rem] items-center gap-1.5 [&>svg]:size-3.5 [&>svg]:shrink-0">
        {icon}
        <span className="min-w-0">
          <span data-testid={testId}>{text}</span> {why}
        </span>
      </span>
      {action}
    </div>
  );
}

function NewSessionAction({ sessionId }: { sessionId: string }) {
  const { t } = useTranslation();
  const taskId = useAppStore((state) => state.taskSessions.items[sessionId]?.task_id);
  const [open, setOpen] = useState(false);
  if (!taskId) return null;
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="cursor-pointer text-foreground pointer-coarse:min-h-11 max-md:min-h-11"
        data-testid="env-new-session"
        onClick={() => setOpen(true)}
      >
        <IconPlus aria-hidden />
        {t("task:newSession")}
      </Button>
      {open && <NewSessionDialog open={open} onOpenChange={setOpen} taskId={taskId} />}
    </>
  );
}

/** The session has nothing to compare against, so a retry cannot change the answer. */
export function UntrackedStatus({ sessionId }: { sessionId: string }) {
  const { t } = useTranslation();
  const text = t("task:envPanelUntrackedStatus");
  return (
    <StatusRow
      icon={<IconEyeOff aria-hidden />}
      text={text}
      testId="env-pending-untracked"
      why={
        <WhyDetails title={text}>
          <p>{t("task:envPanelUntrackedCause")}</p>
          <p>{t("task:envPanelUntrackedFix")}</p>
        </WhyDetails>
      }
      action={<NewSessionAction sessionId={sessionId} />}
    />
  );
}

/** A failed or inconclusive check. */
export function UnknownStatus({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation();
  const text = t("task:envPanelUnknownStatus");
  return (
    <StatusRow
      icon={<IconHelpCircle aria-hidden />}
      text={text}
      testId="env-pending-unavailable"
      why={
        <WhyDetails title={text}>
          <p>{t("task:envPanelUnknownCause")}</p>
        </WhyDetails>
      }
      action={<EnvironmentRetryAction onRetry={onRetry} testId="env-retry-pending" />}
    />
  );
}
