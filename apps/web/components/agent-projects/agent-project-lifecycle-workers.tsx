"use client";

import { useMemo, useState, type Dispatch, type FormEvent, type SetStateAction } from "react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import type { AgentProject, AgentProjectWorker } from "@/lib/types/http-agent-projects";
import { useTranslation } from "react-i18next";

type RepositoryChoice = { id: string; name: string };

export type WorkerCreateDraft = {
  title: string;
  prompt: string;
  tier: "economy" | "frontier";
  autoArchive: boolean;
  repositoryIds: string[];
};

export function createWorkerCreateDraft(): WorkerCreateDraft {
  return {
    title: "",
    prompt: "",
    tier: "economy",
    autoArchive: false,
    repositoryIds: [],
  };
}

function WorkerRepositorySelection({
  choices,
  selected,
  onReset,
  onToggle,
}: {
  choices: RepositoryChoice[];
  selected: string[];
  onReset: () => void;
  onToggle: (id: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <fieldset className="space-y-2 text-sm">
      <legend className="font-medium">{t("projects:workerRepositories")}</legend>
      <label className="flex min-h-8 items-center gap-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
        <input type="checkbox" checked={selected.length === 0} onChange={onReset} />
        {t("projects:workerAllRepositories")}
      </label>
      {choices.map((repository) => (
        <label
          key={repository.id}
          className="flex min-h-8 items-center gap-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          <input
            type="checkbox"
            checked={selected.includes(repository.id)}
            onChange={() => onToggle(repository.id)}
          />
          {repository.name}
        </label>
      ))}
    </fieldset>
  );
}

function WorkerCreationOptions({
  tier,
  autoArchive,
  setTier,
  setAutoArchive,
}: {
  tier: "economy" | "frontier";
  autoArchive: boolean;
  setTier: (tier: "economy" | "frontier") => void;
  setAutoArchive: (enabled: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <label className="block space-y-1 text-sm font-medium">
        {t("projects:workerTier")}
        <select
          className="h-9 w-full rounded-md border bg-background px-2 font-normal max-md:h-11 [@media(pointer:coarse)]:h-11"
          value={tier}
          onChange={(event) => setTier(event.currentTarget.value as "economy" | "frontier")}
        >
          <option value="economy">{t("projects:workerTierEconomy")}</option>
          <option value="frontier">{t("projects:workerTierFrontier")}</option>
        </select>
      </label>
      <div className="space-y-1">
        <label className="flex min-h-8 items-center gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
          <input
            type="checkbox"
            checked={autoArchive}
            onChange={(event) => setAutoArchive(event.currentTarget.checked)}
          />
          {t("projects:autoArchive")}
        </label>
        <p className="text-xs text-muted-foreground">{t("projects:autoArchiveHelp")}</p>
      </div>
    </>
  );
}

type WorkerCreatePayload = {
  title: string;
  prompt: string;
  tier: "economy" | "frontier";
  repositories?: Array<{ repositoryId: string }>;
  autoArchive: boolean;
};

type WorkerCreateFormProps = {
  workspaceId: string;
  project: AgentProject;
  busy: boolean;
  draft: WorkerCreateDraft;
  setDraft: Dispatch<SetStateAction<WorkerCreateDraft>>;
  formId: string;
  showSubmitButton?: boolean;
  onCreate: (payload: WorkerCreatePayload) => Promise<boolean>;
};

function WorkerCreateFormFields({
  workspaceId,
  project,
  draft,
  setDraft,
}: Pick<WorkerCreateFormProps, "workspaceId" | "project" | "draft" | "setDraft">) {
  const { t } = useTranslation();
  const { repositories } = useRepositories(workspaceId, true);
  const choices = useMemo(
    () =>
      project.repository_ids.map((id) => ({
        id,
        name: repositories.find((repo) => repo.id === id)?.name ?? id,
      })),
    [project.repository_ids, repositories],
  );
  const toggleRepository = (id: string) => {
    setDraft((current) => ({
      ...current,
      repositoryIds: current.repositoryIds.includes(id)
        ? current.repositoryIds.filter((value) => value !== id)
        : [...current.repositoryIds, id],
    }));
  };
  return (
    <>
      <label className="block space-y-1 text-sm font-medium">
        {t("projects:workerTitle")}
        <input
          className="h-9 w-full rounded-md border bg-background px-3 font-normal max-md:h-11 [@media(pointer:coarse)]:h-11"
          required
          maxLength={120}
          value={draft.title}
          onChange={(event) => {
            const title = event.currentTarget.value;
            setDraft((current) => ({ ...current, title }));
          }}
        />
      </label>
      <label className="block space-y-1 text-sm font-medium">
        {t("projects:workerPrompt")}
        <textarea
          className="min-h-24 w-full rounded-md border bg-background px-3 py-2 font-normal max-md:min-h-28"
          required
          value={draft.prompt}
          onChange={(event) => {
            const prompt = event.currentTarget.value;
            setDraft((current) => ({ ...current, prompt }));
          }}
        />
      </label>
      <WorkerCreationOptions
        tier={draft.tier}
        autoArchive={draft.autoArchive}
        setTier={(tier) => setDraft((current) => ({ ...current, tier }))}
        setAutoArchive={(autoArchive) => setDraft((current) => ({ ...current, autoArchive }))}
      />
      <WorkerRepositorySelection
        choices={choices}
        selected={draft.repositoryIds}
        onReset={() => setDraft((current) => ({ ...current, repositoryIds: [] }))}
        onToggle={toggleRepository}
      />
    </>
  );
}

export function WorkerCreateForm({
  workspaceId,
  project,
  busy,
  draft,
  setDraft,
  formId,
  showSubmitButton = true,
  onCreate,
}: WorkerCreateFormProps) {
  const { t } = useTranslation();
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void onCreate({
      title: draft.title.trim(),
      prompt: draft.prompt.trim(),
      tier: draft.tier,
      repositories: draft.repositoryIds.length
        ? draft.repositoryIds.map((repositoryId) => ({ repositoryId }))
        : undefined,
      autoArchive: draft.autoArchive,
    });
  };
  return (
    <form id={formId} className="space-y-3" onSubmit={submit}>
      <WorkerCreateFormFields
        workspaceId={workspaceId}
        project={project}
        draft={draft}
        setDraft={setDraft}
      />
      {showSubmitButton && (
        <Button
          type="submit"
          disabled={busy || !draft.title.trim() || !draft.prompt.trim()}
          className="h-7 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          {t("projects:createWorker")}
        </Button>
      )}
    </form>
  );
}

export type WorkerAction = "accept" | "request_changes" | "cancel_cleanup" | "retry_cleanup";
export type WorkerActionHandler = (
  worker: AgentProjectWorker,
  action: WorkerAction,
  message?: string,
) => Promise<boolean>;

function WorkerReportPreview({ worker }: { worker: AgentProjectWorker }) {
  const { t } = useTranslation();
  if (!worker.latest_report_summary) return null;
  const artifacts = worker.latest_report_artifacts ?? [];
  return (
    <div className="space-y-2 rounded-md bg-muted/40 p-3">
      <p className="text-xs font-medium">{t("projects:report")}</p>
      <p className="whitespace-pre-wrap break-words text-sm">{worker.latest_report_summary}</p>
      {artifacts.length > 0 && (
        <div className="space-y-1">
          <p className="text-xs font-medium">{t("projects:artifacts")}</p>
          {artifacts.map((artifact) => (
            <code key={artifact} className="block truncate text-xs text-muted-foreground">
              {artifact}
            </code>
          ))}
        </div>
      )}
    </div>
  );
}

function WorkerActionButtons({
  worker,
  busy,
  showReview,
  onAction,
  onOpenWorker,
  onRequestChanges,
}: {
  worker: AgentProjectWorker;
  busy: boolean;
  showReview: boolean;
  onAction: WorkerActionHandler;
  onOpenWorker: (taskId: string) => void;
  onRequestChanges: () => void;
}) {
  const { t } = useTranslation();
  const hasReport = Boolean(worker.latest_report_id);
  const canAccept = showReview && hasReport && worker.allowed_actions.includes("accept");
  const canRequest = hasReport && worker.allowed_actions.includes("request_changes");
  const canCancel = hasReport && worker.allowed_actions.includes("cancel_cleanup");
  const canRetry = hasReport && worker.allowed_actions.includes("retry_cleanup");
  return (
    <div className="flex flex-wrap items-center gap-2">
      {canAccept && (
        <Button
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={busy}
          onClick={() => void onAction(worker, "accept")}
        >
          {t("projects:acceptWorker")}
        </Button>
      )}
      {canRequest && (
        <Button
          size="sm"
          variant="outline"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={busy}
          onClick={onRequestChanges}
        >
          {t("projects:requestChanges")}
        </Button>
      )}
      {canCancel && (
        <Button
          size="sm"
          variant="outline"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={busy}
          onClick={() => void onAction(worker, "cancel_cleanup")}
        >
          {t("projects:cancelCleanup")}
        </Button>
      )}
      {canRetry && (
        <Button
          size="sm"
          variant="outline"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={busy}
          onClick={() => void onAction(worker, "retry_cleanup")}
        >
          {t("projects:retryCleanup")}
        </Button>
      )}
      {(worker.allowed_actions.includes("archive") || !showReview) && (
        <Button
          size="sm"
          variant={showReview ? "outline" : "ghost"}
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={() => onOpenWorker(worker.worker_task_id)}
        >
          {t("projects:openWorker")}
        </Button>
      )}
    </div>
  );
}

function RequestChangesEditor({
  worker,
  busy,
  onAction,
  onClose,
}: {
  worker: AgentProjectWorker;
  busy: boolean;
  onAction: WorkerActionHandler;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [message, setMessage] = useState("");
  return (
    <form
      className="space-y-2"
      onSubmit={(event) => {
        event.preventDefault();
        if (!message.trim()) return;
        void onAction(worker, "request_changes", message.trim()).then((success) => {
          if (success) onClose();
        });
      }}
    >
      <label className="block space-y-1 text-sm">
        {t("projects:requestChangesPrompt")}
        <textarea
          className="min-h-20 w-full rounded-md border bg-background p-2"
          value={message}
          onChange={(event) => setMessage(event.currentTarget.value)}
          required
        />
      </label>
      <Button
        size="sm"
        className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        disabled={busy || !message.trim()}
      >
        {t("projects:requestChanges")}
      </Button>
    </form>
  );
}

export function WorkerReviewCard({
  worker,
  onAction,
  onOpenWorker,
  busy,
  showReview,
}: {
  worker: AgentProjectWorker;
  onAction: WorkerActionHandler;
  onOpenWorker: (taskId: string) => void;
  busy: boolean;
  showReview: boolean;
}) {
  const { t } = useTranslation();
  const [editing, setEditing] = useState(false);
  return (
    <article
      className="space-y-3 border-b py-4 last:border-b-0"
      data-testid={`agent-project-worker-${worker.worker_task_id}`}
    >
      <div className="flex min-w-0 items-start gap-2">
        <div className="min-w-0 flex-1">
          <h3 className="truncate text-sm font-medium">{worker.title}</h3>
          <p className="text-xs text-muted-foreground">
            {t(`projects:workerStatus.${worker.review_state}`)} ·{" "}
            {t("projects:revision", { generation: worker.generation })}
          </p>
        </div>
        <Badge variant="outline">
          {worker.auto_archive ? t("projects:autoArchive") : t("projects:archiveState.retained")}
        </Badge>
      </div>
      <WorkerReportPreview worker={worker} />
      {worker.blocked_reason && (
        <p role="alert" className="text-sm text-destructive">
          {t("projects:cleanupBlocked", { reason: worker.blocked_reason })}
        </p>
      )}
      <WorkerActionButtons
        worker={worker}
        busy={busy}
        showReview={showReview}
        onAction={onAction}
        onOpenWorker={onOpenWorker}
        onRequestChanges={() => setEditing((value) => !value)}
      />
      {worker.allowed_actions.includes("archive") && (
        <p className="text-xs text-muted-foreground">{t("projects:archiveWorkerHelp")}</p>
      )}
      {editing && (
        <RequestChangesEditor
          worker={worker}
          busy={busy}
          onAction={onAction}
          onClose={() => setEditing(false)}
        />
      )}
    </article>
  );
}
