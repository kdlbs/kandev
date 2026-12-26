"use client";

import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { Badge } from "@kandev/ui/badge";
import { DialogFooter } from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconAlertTriangle, IconTrash } from "@tabler/icons-react";
import { executorProfileCredentialsPath } from "@/lib/settings/executor-settings-routes";
import type { EnvironmentSetupRun } from "@/lib/api/domains/environment-setup-api";
import type { Repository } from "@/lib/types/http";
import { buildEnvironmentSetupAgentOptions, repositoryBranch } from "./environment-setup-options";
import type { AgentCredentialState } from "./use-agent-credential-states";

type WorkspaceOption = { id: string; name: string };
type AgentOptions = ReturnType<typeof buildEnvironmentSetupAgentOptions>;

export function RepositoryChecklist({
  repositories,
  loading,
  selected,
  onToggle,
  onBranchChange,
}: {
  repositories: Repository[];
  loading: boolean;
  selected: Record<string, string>;
  onToggle: (repository: Repository, checked: boolean) => void;
  onBranchChange: (repositoryId: string, branch: string) => void;
}) {
  const { t } = useTranslation();
  if (loading) {
    return (
      <p className="text-xs text-muted-foreground">
        {t("executors:environmentSetupLoadingRepositories")}
      </p>
    );
  }
  if (repositories.length === 0) {
    return (
      <p className="text-xs text-muted-foreground">
        {t("executors:environmentSetupNoRepositories")}
      </p>
    );
  }
  return (
    <div className="space-y-2" data-testid="environment-setup-repository-options">
      {repositories.map((repository) => {
        const checked = Object.prototype.hasOwnProperty.call(selected, repository.id);
        return (
          <div
            key={repository.id}
            className="flex min-w-0 flex-col gap-2 rounded-md border border-border/70 p-2.5 sm:flex-row sm:items-center"
          >
            <label className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-2 text-xs">
              <Checkbox
                checked={checked}
                onCheckedChange={(value) => onToggle(repository, value === true)}
                data-testid={`environment-setup-repository-${repository.id}`}
              />
              <span className="truncate font-medium">{repository.name}</span>
            </label>
            <Input
              value={selected[repository.id] ?? repositoryBranch(repository)}
              disabled={!checked}
              onChange={(event) => onBranchChange(repository.id, event.target.value)}
              aria-label={t("executors:environmentSetupBranchFor", { name: repository.name })}
              className="h-11 w-full font-mono text-xs sm:h-10 sm:w-40"
              data-testid={`environment-setup-branch-${repository.id}`}
            />
          </div>
        );
      })}
    </div>
  );
}

function AgentCredentialBadge({
  state,
  profileId,
}: {
  state: AgentCredentialState | undefined;
  profileId: string;
}) {
  const { t } = useTranslation();
  if (state === "missing_credentials") {
    return (
      <div className="flex items-center gap-2">
        <Badge variant="destructive" className="gap-1">
          <IconAlertTriangle className="size-3" />
          {t("executors:environmentSetupNoCredentials")}
        </Badge>
        <Link
          href={executorProfileCredentialsPath(profileId)}
          className="inline-flex min-h-9 items-center text-xs text-primary hover:underline max-md:min-h-11"
        >
          {t("executors:environmentSetupAddCredentials")}
        </Link>
      </div>
    );
  }
  if (state === "error") {
    return (
      <span className="text-[11px] text-destructive">
        {t("executors:environmentSetupCredentialsCheckFailed")}
      </span>
    );
  }
  if (state === "ready") {
    return <Badge variant="secondary">{t("executors:environmentSetupCredentialsReady")}</Badge>;
  }
  if (state && state !== "loading") {
    return <Badge variant="outline">{t("executors:environmentSetupNeedsAttention")}</Badge>;
  }
  return (
    <span className="text-[11px] text-muted-foreground">
      {t("executors:environmentSetupCheckingCredentials")}
    </span>
  );
}

export function AgentsToTest({
  options,
  selected,
  states,
  profileId,
  onToggle,
}: {
  options: AgentOptions;
  selected: string[];
  states: Record<string, AgentCredentialState>;
  profileId: string;
  onToggle: (id: string, checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="divide-y rounded-md border border-border/70"
      data-testid="environment-setup-agents-to-test"
    >
      {options.map((option) => {
        const checked = selected.includes(option.id);
        return (
          <div
            key={option.id}
            className="flex min-h-11 min-w-0 flex-wrap items-center gap-2 px-2.5 py-2"
          >
            <label className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-2 text-xs">
              <Checkbox
                checked={checked}
                onCheckedChange={(value) => onToggle(option.id, value === true)}
                data-testid={`environment-setup-test-agent-${option.id}`}
              />
              <span className="min-w-0">
                <span className="block truncate font-medium">{option.label}</span>
                {option.workflowNames.length > 0 && (
                  <span className="block truncate text-[11px] text-muted-foreground">
                    {t("executors:environmentSetupFromWorkflow", {
                      workflows: option.workflowNames.join(", "),
                    })}
                  </span>
                )}
              </span>
            </label>
            {checked && <AgentCredentialBadge state={states[option.id]} profileId={profileId} />}
          </div>
        );
      })}
    </div>
  );
}

export function WorkspaceSelectField({
  workspaces,
  value,
  onChange,
}: {
  workspaces: WorkspaceOption[];
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      <div className="text-xs font-medium">{t("executors:environmentSetupWorkspace")}</div>
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger
          className="w-full cursor-pointer max-md:min-h-11"
          data-testid="environment-setup-workspace-select"
        >
          <SelectValue placeholder={t("executors:environmentSetupSelectWorkspace")} />
        </SelectTrigger>
        <SelectContent>
          {workspaces.map((workspace) => (
            <SelectItem key={workspace.id} value={workspace.id}>
              {workspace.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

export function SetupAgentSelectField({
  options,
  value,
  onChange,
  credentialState,
  profileId,
  onRetryCredentials,
}: {
  options: AgentOptions;
  value: string;
  onChange: (value: string) => void;
  credentialState: AgentCredentialState | undefined;
  profileId: string;
  onRetryCredentials: () => void;
}) {
  const { t } = useTranslation();
  const selectedProfile = options.find((option) => option.id === value);
  return (
    <div className="space-y-2">
      <div className="text-xs font-medium">{t("executors:environmentSetupSetupAgent")}</div>
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger
          className="w-full cursor-pointer max-md:min-h-11"
          data-testid="environment-setup-agent-select"
        >
          <SelectValue placeholder={t("executors:environmentSetupSelectAgent")} />
        </SelectTrigger>
        <SelectContent>
          {options.map((option) => (
            <SelectItem key={option.id} value={option.id}>
              {option.label}
              {option.workflowNames.length > 0
                ? ` · ${t("executors:environmentSetupFromWorkflow", {
                    workflows: option.workflowNames.join(", "),
                  })}`
                : ""}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <SetupAgentCredentialStatus
        selectedProfile={selectedProfile}
        credentialState={credentialState}
        profileId={profileId}
        onRetry={onRetryCredentials}
      />
    </div>
  );
}

function SetupAgentCredentialStatus({
  selectedProfile,
  credentialState,
  profileId,
  onRetry,
}: {
  selectedProfile: AgentOptions[number] | undefined;
  credentialState: AgentCredentialState | undefined;
  profileId: string;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (!selectedProfile) return null;
  if (credentialState === "missing_credentials") {
    return (
      <div
        role="alert"
        className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/5 p-2 text-xs text-destructive"
        data-testid="environment-setup-agent-credentials-error"
      >
        <span className="flex min-w-0 items-start gap-1.5">
          <IconAlertTriangle className="mt-0.5 size-3.5 shrink-0" />
          {t("executors:environmentSetupNoAgentCredentials", { agent: selectedProfile.label })}
        </span>
        <Link
          href={executorProfileCredentialsPath(profileId)}
          className="inline-flex min-h-9 shrink-0 items-center underline max-md:min-h-11"
        >
          {t("executors:environmentSetupAddCredentials")}
        </Link>
      </div>
    );
  }
  if (credentialState === "error") {
    return (
      <div
        role="alert"
        className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/5 p-2 text-xs text-destructive"
        data-testid="environment-setup-agent-credentials-error"
      >
        <span>{t("executors:environmentSetupCredentialsCheckFailed")}</span>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          onClick={onRetry}
        >
          {t("executors:environmentSetupCheckAgain")}
        </Button>
      </div>
    );
  }
  if (credentialState === "loading") {
    return (
      <p className="text-[11px] text-muted-foreground">
        {t("executors:environmentSetupCheckingCredentials")}
      </p>
    );
  }
  if (credentialState === "ready") {
    return (
      <p className="text-[11px] text-emerald-600">
        {t("executors:environmentSetupCredentialsReady")}
      </p>
    );
  }
  return (
    <p className="text-[11px] text-amber-600">{t("executors:environmentSetupNeedsAttention")}</p>
  );
}

export function ActiveSetupRunNotice({
  activeRun,
  profileName,
  submitting,
  confirmReplace,
  onConfirmReplace,
  onCancelRun,
}: {
  activeRun: EnvironmentSetupRun;
  profileName: string;
  submitting: boolean;
  confirmReplace: boolean;
  onConfirmReplace: () => void;
  onCancelRun: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="space-y-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-xs"
      data-testid="environment-setup-active-run-notice"
    >
      <p className="font-medium">
        {t("executors:environmentSetupActiveRunNotice", { profile: profileName })}
      </p>
      <p className="text-muted-foreground">{t("executors:environmentSetupActiveRunHint")}</p>
      <div className="flex flex-wrap gap-2">
        <Button asChild size="sm" variant="outline" className="cursor-pointer max-md:min-h-11">
          <Link href={linkToTask(activeRun.task_id)}>
            {t("executors:environmentSetupOpenActiveTask")}
          </Link>
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          disabled={submitting}
          onClick={onCancelRun}
        >
          <IconTrash className="mr-1 size-3.5" />
          {t("executors:environmentSetupStopActiveRun")}
        </Button>
        {!confirmReplace && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="cursor-pointer max-md:min-h-11"
            onClick={onConfirmReplace}
          >
            {t("executors:environmentSetupReplaceActiveRun")}
          </Button>
        )}
      </div>
      {confirmReplace && (
        <p className="text-destructive">{t("executors:environmentSetupReplaceActiveRunConfirm")}</p>
      )}
    </div>
  );
}

export function ExtraInstructionsField({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      <label htmlFor="environment-setup-instructions" className="text-xs font-medium">
        {t("executors:environmentSetupExtraInstructions")}
      </label>
      <Textarea
        id="environment-setup-instructions"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={t("executors:environmentSetupExtraInstructionsPlaceholder")}
        rows={3}
        className="min-h-20"
        data-testid="environment-setup-extra-instructions"
      />
    </div>
  );
}

export function StartSetupDialogFooter({
  activeRun,
  canSubmit,
  submitting,
  onCancel,
  onStart,
}: {
  activeRun?: EnvironmentSetupRun;
  canSubmit: boolean;
  submitting: boolean;
  onCancel: () => void;
  onStart: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DialogFooter className="border-t px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
      <Button
        type="button"
        variant="outline"
        className="cursor-pointer max-md:min-h-11"
        onClick={onCancel}
        disabled={submitting}
      >
        {t("common:cancel")}
      </Button>
      <Button
        type="button"
        className="cursor-pointer max-md:min-h-11"
        onClick={onStart}
        disabled={!canSubmit}
        data-testid="environment-setup-start-submit"
      >
        {activeRun
          ? t("executors:environmentSetupReplaceActiveRun")
          : t("executors:environmentSetupStart")}
      </Button>
    </DialogFooter>
  );
}
