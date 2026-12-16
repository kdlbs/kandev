"use client";

import { useEffect, useId, useRef, useState } from "react";
import { IconArrowLeft } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  useAgentProjectHistory,
  useAgentProjectMutations,
  useAgentProjects,
} from "@/hooks/domains/agent-projects/use-agent-projects";
import type { AgentProject } from "@/lib/types/http-agent-projects";
import { cn, generateUUID } from "@/lib/utils";
import { createFocusReturnHandler } from "@/lib/dialog-focus-return";
import { ProjectLifecycleTabContent, type LifecycleTab } from "./agent-project-lifecycle-tabs";
import {
  createWorkerCreateDraft,
  type WorkerActionHandler,
} from "./agent-project-lifecycle-workers";
import { useTranslation } from "react-i18next";

function TabButton({
  active,
  children,
  onClick,
  touch,
}: {
  active: boolean;
  children: string;
  onClick: () => void;
  touch: boolean;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      className={cn(
        "shrink-0 rounded-md px-3 text-sm",
        touch ? "min-h-11" : "h-8",
        active
          ? "bg-muted font-medium text-foreground"
          : "text-muted-foreground hover:text-foreground",
      )}
    >
      {children}
    </button>
  );
}

function tabLabelKey(tab: LifecycleTab): string {
  switch (tab) {
    case "workers":
      return "projectWorkers";
    case "reports":
      return "reports";
    case "history":
      return "projectHistory";
    case "settings":
      return "settings";
  }
}

function useLifecycleActions(workspaceId: string, project: AgentProject) {
  const { t } = useTranslation();
  const mutations = useAgentProjectMutations();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const runWorkerAction: WorkerActionHandler = async (worker, action, message) => {
    if (!worker.latest_report_id) return false;
    setBusy(true);
    setError(null);
    const payload = {
      reportId: worker.latest_report_id,
      generation: worker.generation,
      requestId: generateUUID(),
    };
    try {
      if (action === "accept")
        await mutations.acceptWorker(workspaceId, project.id, worker.worker_task_id, payload);
      else if (action === "request_changes")
        await mutations.requestWorkerChanges(workspaceId, project.id, worker.worker_task_id, {
          ...payload,
          message: message ?? "",
        });
      else if (action === "cancel_cleanup")
        await mutations.cancelWorkerCleanup(
          workspaceId,
          project.id,
          worker.worker_task_id,
          payload,
        );
      else
        await mutations.retryWorkerCleanup(workspaceId, project.id, worker.worker_task_id, payload);
      return true;
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : t("projects:workerActionFailed"));
      return false;
    } finally {
      setBusy(false);
    }
  };
  const createWorker = async (payload: Parameters<typeof mutations.createWorker>[2]) => {
    setBusy(true);
    setError(null);
    try {
      await mutations.createWorker(workspaceId, project.id, payload);
      return true;
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : t("projects:workerCreateFailed"));
      return false;
    } finally {
      setBusy(false);
    }
  };
  const saveDelegation = async (delegationMode: "advisory" | "enforced") => {
    setBusy(true);
    setError(null);
    try {
      await mutations.update(workspaceId, project.id, {
        revision: project.revision,
        delegationMode,
      });
    } catch (caught) {
      const message = caught instanceof Error ? caught.message : "";
      setError(
        message.toLowerCase().includes("idle")
          ? t("projects:delegationBusy")
          : message || t("projects:delegationSaveFailed"),
      );
    } finally {
      setBusy(false);
    }
  };
  return {
    busy,
    error,
    clearError: () => setError(null),
    createWorker,
    runWorkerAction,
    saveDelegation,
  };
}

function isVisibleElement(element: HTMLElement | null): element is HTMLElement {
  return Boolean(element?.isConnected && element.getClientRects().length > 0);
}

function useLifecycleDialogFocus(open: boolean, projectId: string | null) {
  const focusReturnRef = useRef<HTMLElement | null>(null);
  const skipFocusRestore = useRef(false);
  useEffect(() => {
    if (open) skipFocusRestore.current = false;
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const projectRowTestId = `agent-project-row-${projectId ?? ""}`;
    const projectRow = Array.from(
      document.querySelectorAll<HTMLElement>('[data-testid^="agent-project-row-"]'),
    ).find((element) => element.getAttribute("data-testid") === projectRowTestId);
    const projectActions = projectRow?.querySelector<HTMLElement>('button[aria-haspopup="menu"]');
    const projectAction = projectActions ?? null;
    const mobileNavigation = document.querySelector<HTMLElement>('[data-testid="app-nav-trigger"]');
    if (isVisibleElement(projectAction)) focusReturnRef.current = projectAction;
    else if (isVisibleElement(mobileNavigation)) focusReturnRef.current = mobileNavigation;
    else focusReturnRef.current = null;
  }, [open, projectId]);
  const closeFocus = (event: Event) => {
    if (skipFocusRestore.current) {
      event.preventDefault();
      skipFocusRestore.current = false;
      return;
    }
    if (!isVisibleElement(focusReturnRef.current)) {
      const mobileNavigation = document.querySelector<HTMLElement>(
        '[data-testid="app-nav-trigger"]',
      );
      focusReturnRef.current = isVisibleElement(mobileNavigation) ? mobileNavigation : null;
    }
    createFocusReturnHandler(focusReturnRef)(event);
  };
  return {
    closeFocus,
    skipFocusRestoreForNavigation: () => {
      skipFocusRestore.current = true;
    },
  };
}

function ProjectLifecycleBody({
  workspaceId,
  project,
  onOpenWorker,
  touch,
  mobile,
}: {
  workspaceId: string;
  project: AgentProject;
  onOpenWorker: (taskId: string) => void;
  touch: boolean;
  mobile: boolean;
}) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<LifecycleTab>("workers");
  const [creating, setCreating] = useState(false);
  const [workerDraft, setWorkerDraft] = useState(createWorkerCreateDraft);
  const formId = useId();
  const actions = useLifecycleActions(workspaceId, project);
  const history = useAgentProjectHistory(workspaceId, project.id, tab === "history");
  const workers = project.workers ?? [];
  const reports = workers.filter((worker) => worker.review_state === "reviewable");
  const tabs: LifecycleTab[] = ["workers", "reports", "history", "settings"];
  const openTab = (next: LifecycleTab) => {
    setTab(next);
    actions.clearError();
  };
  const createWorker = async (payload: Parameters<typeof actions.createWorker>[0]) => {
    const success = await actions.createWorker(payload);
    if (success) {
      setCreating(false);
      setWorkerDraft(createWorkerCreateDraft());
    }
    return success;
  };
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div className="flex shrink-0 gap-1 overflow-x-auto border-b px-3 py-2" role="tablist">
        {tabs.map((value) => (
          <TabButton
            key={value}
            active={tab === value}
            onClick={() => openTab(value)}
            touch={touch}
          >
            {t(`projects:${tabLabelKey(value)}`)}
          </TabButton>
        ))}
      </div>
      {actions.error && (
        <p role="alert" className="shrink-0 px-4 py-2 text-sm text-destructive">
          {actions.error}
        </p>
      )}
      <div
        data-testid="agent-project-lifecycle-scroll"
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pb-4"
      >
        <ProjectLifecycleTabContent
          tab={tab}
          workspaceId={workspaceId}
          project={project}
          workers={workers}
          reports={reports}
          creating={creating}
          setCreating={setCreating}
          draft={workerDraft}
          setDraft={setWorkerDraft}
          formId={formId}
          showCreateSubmit={!mobile}
          busy={actions.busy}
          onCreate={createWorker}
          onAction={actions.runWorkerAction}
          onOpenWorker={onOpenWorker}
          history={history}
          onSaveDelegation={actions.saveDelegation}
        />
      </div>
      {mobile && tab === "workers" && creating && (
        <div
          data-testid="agent-project-lifecycle-create-footer"
          className="shrink-0 border-t px-4 pt-3 pb-[calc(0.75rem+env(safe-area-inset-bottom,0px))]"
        >
          <Button
            type="submit"
            form={formId}
            disabled={actions.busy || !workerDraft.title.trim() || !workerDraft.prompt.trim()}
            className="min-h-12 w-full"
          >
            {t("projects:createWorker")}
          </Button>
        </div>
      )}
    </div>
  );
}

export function AgentProjectLifecycleDialog({
  open,
  onOpenChange,
  workspaceId,
  initialProject,
  onOpenWorker,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: string;
  initialProject: AgentProject | null;
  onOpenWorker: (taskId: string) => void;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touch = isMobile || isFinePointer === false;
  const projects = useAgentProjects(workspaceId, false, open);
  const project =
    projects.projects.find((item) => item.id === initialProject?.id) ?? initialProject;
  useEffect(() => {
    if (open) void projects.refresh();
  }, [open, projects.refresh]);
  const { closeFocus, skipFocusRestoreForNavigation } = useLifecycleDialogFocus(
    open,
    initialProject?.id ?? null,
  );
  const title = project?.name ?? t("projects:manageWorkers");
  const openWorker = (taskId: string) => {
    skipFocusRestoreForNavigation();
    onOpenChange(false);
    onOpenWorker(taskId);
  };
  const body = project ? (
    <ProjectLifecycleBody
      key={`${workspaceId}:${project.id}:${open ? "open" : "closed"}`}
      workspaceId={workspaceId}
      project={project}
      touch={touch}
      mobile={isMobile}
      onOpenWorker={openWorker}
    />
  ) : (
    <p className="p-4 text-sm text-muted-foreground">{t("common:loading")}</p>
  );
  if (isMobile)
    return (
      <Drawer
        open={open}
        onOpenChange={onOpenChange}
        direction="bottom"
        shouldScaleBackground={false}
      >
        <DrawerContent
          className="!inset-x-0 !bottom-0 !h-[100dvh] !max-h-[100dvh] !rounded-none !p-0 before:inset-0 before:rounded-none [&>div:first-child]:hidden"
          data-testid="agent-project-lifecycle-mobile"
          onCloseAutoFocus={closeFocus}
        >
          <DrawerHeader className="shrink-0 border-b p-0 text-left">
            <div className="flex items-center gap-3 px-4 pt-[max(1rem,env(safe-area-inset-top,0px))] pb-2">
              <Button
                type="button"
                variant="ghost"
                className="min-h-11 shrink-0 px-2"
                aria-label={t("common:back")}
                data-testid="agent-project-lifecycle-back"
                onClick={() => onOpenChange(false)}
              >
                <IconArrowLeft className="mr-1 size-4" aria-hidden="true" />
                {t("common:back")}
              </Button>
              <DrawerTitle className="text-left">{title}</DrawerTitle>
            </div>
            <DrawerDescription className="px-4 pb-3 text-left">
              {t("projects:manageWorkers")}
            </DrawerDescription>
          </DrawerHeader>
          {body}
        </DrawerContent>
      </Drawer>
    );
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="flex max-h-[min(85dvh,760px)] flex-col overflow-hidden sm:max-w-[760px]"
        data-testid="agent-project-lifecycle-desktop"
        onCloseAutoFocus={closeFocus}
      >
        <DialogHeader className="shrink-0">
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{t("projects:manageWorkers")}</DialogDescription>
        </DialogHeader>
        {body}
      </DialogContent>
    </Dialog>
  );
}
