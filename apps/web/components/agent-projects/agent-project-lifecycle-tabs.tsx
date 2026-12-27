"use client";

import { useEffect, useState, type Dispatch, type SetStateAction } from "react";
import { IconPlus } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { useAgentProjectHistory } from "@/hooks/domains/agent-projects/use-agent-projects";
import type { AgentProject, AgentProjectWorker } from "@/lib/types/http-agent-projects";
import { useTranslation } from "react-i18next";
import {
  WorkerCreateForm,
  WorkerReviewCard,
  type WorkerCreateDraft,
  type WorkerActionHandler,
} from "./agent-project-lifecycle-workers";

export type LifecycleTab = "workers" | "reports" | "history" | "settings";

function WorkerListTab({
  workspaceId,
  project,
  workers,
  creating,
  setCreating,
  draft,
  setDraft,
  formId,
  showCreateSubmit,
  busy,
  onCreate,
  onAction,
  onOpenWorker,
}: {
  workspaceId: string;
  project: AgentProject;
  workers: AgentProjectWorker[];
  creating: boolean;
  setCreating: (value: boolean) => void;
  draft: WorkerCreateDraft;
  setDraft: Dispatch<SetStateAction<WorkerCreateDraft>>;
  formId: string;
  showCreateSubmit: boolean;
  busy: boolean;
  onCreate: Parameters<typeof WorkerCreateForm>[0]["onCreate"];
  onAction: WorkerActionHandler;
  onOpenWorker: (taskId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3 py-3">
      {creating ? (
        <WorkerCreateForm
          workspaceId={workspaceId}
          project={project}
          busy={busy}
          draft={draft}
          setDraft={setDraft}
          formId={formId}
          showSubmitButton={showCreateSubmit}
          onCreate={onCreate}
        />
      ) : (
        <Button
          variant="outline"
          onClick={() => setCreating(true)}
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          <IconPlus className="mr-2 size-4" />
          {t("projects:newWorker")}
        </Button>
      )}
      {workers.length === 0 ? (
        <p className="py-4 text-sm text-muted-foreground">{t("projects:workersEmpty")}</p>
      ) : (
        workers.map((worker) => (
          <WorkerReviewCard
            key={worker.worker_task_id}
            worker={worker}
            showReview={false}
            onAction={onAction}
            onOpenWorker={onOpenWorker}
            busy={busy}
          />
        ))
      )}
    </div>
  );
}

function ReportsTab({
  reports,
  onAction,
  onOpenWorker,
  busy,
}: {
  reports: AgentProjectWorker[];
  onAction: WorkerActionHandler;
  onOpenWorker: (taskId: string) => void;
  busy: boolean;
}) {
  const { t } = useTranslation();
  if (reports.length === 0)
    return <p className="py-6 text-sm text-muted-foreground">{t("projects:reportsEmpty")}</p>;
  return (
    <div className="divide-y">
      {reports.map((worker) => (
        <WorkerReviewCard
          key={worker.worker_task_id}
          worker={worker}
          showReview
          onAction={onAction}
          onOpenWorker={onOpenWorker}
          busy={busy}
        />
      ))}
    </div>
  );
}

function HistoryTab({
  history,
  workers,
}: {
  history: ReturnType<typeof useAgentProjectHistory>;
  workers: AgentProjectWorker[];
}) {
  const { t } = useTranslation();
  return (
    <div className="divide-y">
      {history.error && (
        <p role="alert" className="py-3 text-sm text-destructive">
          {t("projects:historyLoadFailed")}
        </p>
      )}
      {history.loading && history.items.length === 0 && (
        <p role="status" className="py-3 text-sm text-muted-foreground">
          {t("common:loading")}
        </p>
      )}
      {!history.loading && !history.error && history.items.length === 0 && (
        <p className="py-6 text-sm text-muted-foreground">{t("projects:noHistory")}</p>
      )}
      {history.items.map((item) => (
        <article key={item.report_id} className="space-y-2 py-4">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-medium">
              {workers.find((worker) => worker.worker_task_id === item.worker_task_id)?.title ??
                item.worker_task_id}
            </h3>
            <Badge variant="outline">{t(`projects:archiveState.${item.archive_state}`)}</Badge>
          </div>
          <p className="whitespace-pre-wrap break-words text-sm">{item.summary}</p>
          <p className="text-xs text-muted-foreground">
            {t("projects:historyAcceptedAt", { date: new Date(item.accepted_at).toLocaleString() })}{" "}
            · {t("projects:revision", { generation: item.generation })}
          </p>
          {item.artifacts.map((artifact) => (
            <code key={artifact} className="block truncate text-xs text-muted-foreground">
              {artifact}
            </code>
          ))}
          <a
            className="inline-flex items-center text-sm text-primary underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            href={item.history_link}
          >
            {t("projects:openReport")}
          </a>
        </article>
      ))}
      {history.nextCursor && (
        <Button
          variant="outline"
          disabled={history.loading}
          onClick={() => void history.loadMore()}
          className="my-3 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          {t("projects:loadMoreHistory")}
        </Button>
      )}
    </div>
  );
}

function DelegationTab({
  project,
  busy,
  onSave,
}: {
  project: AgentProject;
  busy: boolean;
  onSave: (mode: "advisory" | "enforced") => Promise<void>;
}) {
  const { t } = useTranslation();
  const [mode, setMode] = useState<"advisory" | "enforced">(project.delegation_mode ?? "advisory");
  useEffect(
    () => setMode(project.delegation_mode ?? "advisory"),
    [project.delegation_mode, project.revision],
  );
  const changed = mode !== project.delegation_mode;
  return (
    <section className="space-y-3 py-4">
      <div>
        <h3 className="text-sm font-medium">{t("projects:delegation")}</h3>
        <p className="text-xs text-muted-foreground">{t("projects:delegationHelp")}</p>
      </div>
      <label className="block space-y-1 text-sm">
        {t("projects:delegation")}
        <select
          className="h-9 w-full rounded-md border bg-background px-2 max-md:h-11 [@media(pointer:coarse)]:h-11"
          value={mode}
          onChange={(event) => setMode(event.currentTarget.value as "advisory" | "enforced")}
        >
          <option value="advisory">{t("projects:delegationAdvisory")}</option>
          <option value="enforced" disabled={!project.enforced_eligible && mode !== "enforced"}>
            {t("projects:delegationEnforced")}
          </option>
        </select>
      </label>
      {!project.enforced_eligible && project.ineligible_reason && (
        <p className="text-sm text-muted-foreground">
          {t("projects:delegationUnavailable", { reason: project.ineligible_reason })}
        </p>
      )}
      <Button
        disabled={busy || !changed}
        onClick={() => void onSave(mode)}
        className="max-md:min-h-11"
      >
        {t("projects:saveDelegation")}
      </Button>
    </section>
  );
}

export function ProjectLifecycleTabContent({
  tab,
  workspaceId,
  project,
  workers,
  reports,
  creating,
  setCreating,
  draft,
  setDraft,
  formId,
  showCreateSubmit,
  busy,
  onCreate,
  onAction,
  onOpenWorker,
  history,
  onSaveDelegation,
}: {
  tab: LifecycleTab;
  workspaceId: string;
  project: AgentProject;
  workers: AgentProjectWorker[];
  reports: AgentProjectWorker[];
  creating: boolean;
  setCreating: (value: boolean) => void;
  draft: WorkerCreateDraft;
  setDraft: Dispatch<SetStateAction<WorkerCreateDraft>>;
  formId: string;
  showCreateSubmit: boolean;
  busy: boolean;
  onCreate: Parameters<typeof WorkerCreateForm>[0]["onCreate"];
  onAction: WorkerActionHandler;
  onOpenWorker: (taskId: string) => void;
  history: ReturnType<typeof useAgentProjectHistory>;
  onSaveDelegation: (mode: "advisory" | "enforced") => Promise<void>;
}) {
  switch (tab) {
    case "workers":
      return (
        <WorkerListTab
          workspaceId={workspaceId}
          project={project}
          workers={workers}
          creating={creating}
          setCreating={setCreating}
          draft={draft}
          setDraft={setDraft}
          formId={formId}
          showCreateSubmit={showCreateSubmit}
          busy={busy}
          onCreate={onCreate}
          onAction={onAction}
          onOpenWorker={onOpenWorker}
        />
      );
    case "reports":
      return (
        <ReportsTab reports={reports} onAction={onAction} onOpenWorker={onOpenWorker} busy={busy} />
      );
    case "history":
      return <HistoryTab history={history} workers={workers} />;
    case "settings":
      return <DelegationTab project={project} busy={busy} onSave={onSaveDelegation} />;
  }
}
