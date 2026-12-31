"use client";

import { useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import {
  IconActivity,
  IconChevronDown,
  IconFolder,
  IconGitBranch,
  IconListCheck,
  IconMessage,
  IconTerminal2,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";
import {
  MobileConfirmationHost,
  MobileConfirmationHostBody,
} from "@/components/confirmation/mobile-confirmation-host";
import { keepMoveOpenForPromptSuggestions } from "../workflow-move-surface";
import { useBackDismiss } from "@/hooks/use-back-dismiss";
import { MobileSessionsList } from "./mobile-sessions-section";
import { MobileTaskViewRow } from "./mobile-task-view-row";

const QUICK_VIEWS: Array<{
  panel: MobileSessionPanel;
  key: string;
  Icon: typeof IconMessage;
}> = [
  { panel: "chat", key: "task:chat", Icon: IconMessage },
  { panel: "changes", key: "task:changes", Icon: IconGitBranch },
  { panel: "files", key: "task:files", Icon: IconFolder },
  { panel: "terminal", key: "task:terminal", Icon: IconTerminal2 },
];

type MobileTaskContextDrawerProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  triggerRef: RefObject<HTMLButtonElement | null>;
  taskId: string | null;
  taskTitle?: string;
  workflowStepTitle?: string;
  sessionId: string | null;
  activePanel: MobileSessionPanel;
  changesCount: number;
  hasReview: boolean;
  hasSession: boolean;
  onSelectPanel: (panel: MobileSessionPanel) => void;
  onSwitchTask?: () => void;
  onOpenTaskActions: () => void;
  onOpenAppMenu: () => void;
};

export function MobileTaskContextDrawer({
  open,
  onOpenChange,
  triggerRef,
  taskId,
  taskTitle,
  workflowStepTitle,
  sessionId,
  activePanel,
  changesCount,
  hasReview,
  hasSession,
  onSelectPanel,
  onSwitchTask,
  onOpenTaskActions,
  onOpenAppMenu,
}: MobileTaskContextDrawerProps) {
  const { t } = useTranslation();
  useBackDismiss(open, onOpenChange);
  const [moreViewsOpen, setMoreViewsOpen] = useState(false);
  const title = taskTitle ?? t("task:taskDetails");
  const selectPanel = (panel: MobileSessionPanel) => {
    onOpenChange(false);
    onSelectPanel(panel);
  };
  const closeAndRun = (action: () => void) => {
    onOpenChange(false);
    action();
  };
  const handleCloseAutoFocus = (event: Event) => {
    event.preventDefault();
    if (triggerRef.current?.isConnected) triggerRef.current.focus({ preventScroll: true });
  };

  return (
    <MobileConfirmationHost open={open} surface="drawer">
      {({ contentProps }) => (
        <Drawer open={open} onOpenChange={onOpenChange}>
          {open && (
            <DrawerContent
              data-testid="mobile-task-context-drawer"
              onCloseAutoFocus={handleCloseAutoFocus}
              {...contentProps}
              toastOutlet={false}
              onEscapeKeyDown={contentProps.onEscapeKeyDown ?? keepMoveOpenForPromptSuggestions}
              className="h-[88dvh] max-h-[calc(100dvh-env(safe-area-inset-bottom,0px))] overflow-hidden pb-[max(0.5rem,env(safe-area-inset-bottom,0px))]"
            >
              <MobileTaskContextDrawerBody
                title={title}
                workflowStepTitle={workflowStepTitle}
                taskId={taskId}
                sessionId={sessionId}
                open={open}
                activePanel={activePanel}
                changesCount={changesCount}
                hasReview={hasReview}
                hasSession={hasSession}
                moreViewsOpen={moreViewsOpen}
                onMoreViewsOpenChange={setMoreViewsOpen}
                onClose={() => onOpenChange(false)}
                onSelectPanel={selectPanel}
                onSwitchTask={onSwitchTask && (() => closeAndRun(onSwitchTask))}
                onOpenTaskActions={() => closeAndRun(onOpenTaskActions)}
                onOpenAppMenu={() => closeAndRun(onOpenAppMenu)}
              />
            </DrawerContent>
          )}
        </Drawer>
      )}
    </MobileConfirmationHost>
  );
}

type MobileTaskContextDrawerBodyProps = {
  title: string;
  workflowStepTitle?: string;
  taskId: string | null;
  sessionId: string | null;
  open: boolean;
  activePanel: MobileSessionPanel;
  changesCount: number;
  hasReview: boolean;
  hasSession: boolean;
  moreViewsOpen: boolean;
  onMoreViewsOpenChange: (open: boolean) => void;
  onClose: () => void;
  onSelectPanel: (panel: MobileSessionPanel) => void;
  onSwitchTask?: () => void;
  onOpenTaskActions: () => void;
  onOpenAppMenu: () => void;
};

function MobileTaskContextDrawerBody(props: MobileTaskContextDrawerBodyProps) {
  const { t } = useTranslation();
  return (
    <MobileConfirmationHostBody>
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl bg-background">
        <DrawerHeader className="shrink-0 border-b border-border px-4 pb-3 pt-4 text-left">
          <DrawerTitle className="line-clamp-2 text-base">{props.title}</DrawerTitle>
          {props.workflowStepTitle && (
            <p
              className="truncate text-sm text-muted-foreground"
              data-testid="mobile-task-context-step"
            >
              {props.workflowStepTitle}
            </p>
          )}
        </DrawerHeader>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pb-3 pt-3">
          <MobileSessionsList
            taskId={props.taskId}
            activeSessionId={props.sessionId}
            open={props.open}
            onClose={props.onClose}
          />
          <MobileTaskContextDrawerViews
            activePanel={props.activePanel}
            changesCount={props.changesCount}
            hasReview={props.hasReview}
            hasSession={props.hasSession}
            moreViewsOpen={props.moreViewsOpen}
            onMoreViewsOpenChange={props.onMoreViewsOpenChange}
            onSelectPanel={props.onSelectPanel}
            label={t("task:views")}
          />
        </div>
        <MobileTaskContextDrawerFooter
          onSwitchTask={props.onSwitchTask}
          onOpenTaskActions={props.onOpenTaskActions}
          onOpenAppMenu={props.onOpenAppMenu}
        />
      </div>
    </MobileConfirmationHostBody>
  );
}

function MobileTaskContextDrawerViews({
  activePanel,
  changesCount,
  hasReview,
  hasSession,
  moreViewsOpen,
  onMoreViewsOpenChange,
  onSelectPanel,
  label,
}: Pick<
  MobileTaskContextDrawerBodyProps,
  | "activePanel"
  | "changesCount"
  | "hasReview"
  | "hasSession"
  | "moreViewsOpen"
  | "onMoreViewsOpenChange"
  | "onSelectPanel"
> & { label: string }) {
  const { t } = useTranslation();
  return (
    <section className="mt-4 border-t border-border pt-3" aria-label={label}>
      <div className="flex flex-col gap-1">
        {QUICK_VIEWS.map(({ panel, key, Icon }) => (
          <MobileTaskViewRow
            key={panel}
            label={t(key)}
            icon={<Icon className="size-5" />}
            current={activePanel === panel}
            decoration={
              panel === "changes" && changesCount > 0 ? (
                <span className="tabular-nums text-muted-foreground">
                  {changesCount > 99 ? "99+" : changesCount}
                </span>
              ) : undefined
            }
            onSelect={() => onSelectPanel(panel)}
            testId={`mobile-context-view-${panel}`}
          />
        ))}
        <Button
          type="button"
          variant="ghost"
          className="min-h-11 w-full justify-between px-3 text-sm"
          aria-expanded={moreViewsOpen}
          data-testid="mobile-context-more-views"
          onClick={() => onMoreViewsOpenChange(!moreViewsOpen)}
        >
          {t("task:moreViews")}
          <IconChevronDown
            className={`size-4 transition-transform ${moreViewsOpen ? "rotate-180" : ""}`}
            aria-hidden="true"
          />
        </Button>
        {moreViewsOpen && (
          <div className="flex flex-col gap-1" data-testid="mobile-context-more-view-list">
            <MobileTaskViewRow
              label={t("task:plan")}
              icon={<IconListCheck className="size-5" />}
              current={activePanel === "plan"}
              onSelect={() => onSelectPanel("plan")}
              testId="mobile-context-view-plan"
            />
            {hasReview && (
              <MobileTaskViewRow
                label={t("task:review")}
                icon={<IconActivity className="size-5" />}
                current={activePanel === "review"}
                onSelect={() => onSelectPanel("review")}
                testId="mobile-context-view-review"
              />
            )}
            {hasSession && (
              <MobileTaskViewRow
                label={t("task:environmentView")}
                icon={<IconActivity className="size-5" />}
                current={activePanel === "environment"}
                onSelect={() => onSelectPanel("environment")}
                testId="mobile-context-view-environment"
              />
            )}
          </div>
        )}
      </div>
    </section>
  );
}

function MobileTaskContextDrawerFooter({
  onSwitchTask,
  onOpenTaskActions,
  onOpenAppMenu,
}: Pick<MobileTaskContextDrawerBodyProps, "onSwitchTask" | "onOpenTaskActions" | "onOpenAppMenu">) {
  const { t } = useTranslation();
  return (
    <div className="shrink-0 border-t border-border px-3 pb-2 pt-2">
      <div className={cn("grid gap-2", onSwitchTask && "grid-cols-2")}>
        {onSwitchTask && (
          <Button
            type="button"
            variant="outline"
            className="min-h-11 cursor-pointer"
            data-testid="mobile-context-switch-task"
            onClick={onSwitchTask}
          >
            {t("task:switchTask")}
          </Button>
        )}
        <Button
          type="button"
          variant="outline"
          className="min-h-11 cursor-pointer"
          data-testid="mobile-context-task-actions"
          onClick={onOpenTaskActions}
        >
          {t("task:taskActions")}
        </Button>
      </div>
      <Button
        type="button"
        variant="ghost"
        className="mt-1 min-h-11 w-full cursor-pointer"
        data-testid="mobile-context-app-menu"
        onClick={onOpenAppMenu}
      >
        {t("common:openNavigationMenu")}
      </Button>
    </div>
  );
}
