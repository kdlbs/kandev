"use client";

import { useEffect, useState } from "react";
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
import { ProjectLifecycleTabContent, type LifecycleTab } from "./agent-project-lifecycle-tabs";
import type { WorkerActionHandler } from "./agent-project-lifecycle-workers";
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
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : t("projects:workerCreateFailed"));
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

function ProjectLifecycleBody({
  workspaceId,
  project,
  onOpenWorker,
  touch,
}: {
  workspaceId: string;
  project: AgentProject;
  onOpenWorker: (taskId: string) => void;
  touch: boolean;
}) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<LifecycleTab>("workers");
  const [creating, setCreating] = useState(false);
  const actions = useLifecycleActions(workspaceId, project);
  const history = useAgentProjectHistory(workspaceId, project.id, tab === "history");
  const workers = project.workers ?? [];
  const reports = workers.filter((worker) => worker.review_state === "reviewable");
  const tabs: LifecycleTab[] = ["workers", "reports", "history", "settings"];
  const openTab = (next: LifecycleTab) => {
    setTab(next);
    actions.clearError();
  };
  return (
    <div className="flex min-h-0 flex-1 flex-col">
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
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pb-4">
        <ProjectLifecycleTabContent
          tab={tab}
          workspaceId={workspaceId}
          project={project}
          workers={workers}
          reports={reports}
          creating={creating}
          setCreating={setCreating}
          busy={actions.busy}
          onCreate={actions.createWorker}
          onAction={actions.runWorkerAction}
          onOpenWorker={onOpenWorker}
          history={history}
          onSaveDelegation={actions.saveDelegation}
        />
      </div>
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
  const title = project?.name ?? t("projects:manageWorkers");
  const openWorker = (taskId: string) => {
    onOpenChange(false);
    onOpenWorker(taskId);
  };
  const body = project ? (
    <ProjectLifecycleBody
      workspaceId={workspaceId}
      project={project}
      touch={touch}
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
        >
          <DrawerHeader className="shrink-0 border-b text-left">
            <DrawerTitle>{title}</DrawerTitle>
            <DrawerDescription>{t("projects:manageWorkers")}</DrawerDescription>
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
