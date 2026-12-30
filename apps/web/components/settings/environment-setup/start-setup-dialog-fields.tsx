"use client";

import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { DialogFooter } from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconCheck, IconFolder, IconLock, IconTrash, IconX } from "@tabler/icons-react";
import { SettingsField } from "@/components/settings/settings-field";
import { useAgentProfileOptions } from "@/components/task-create-dialog-options";
import { AgentSelector } from "@/components/task-create-dialog-selectors";
import { executorProfileCredentialsPath } from "@/lib/settings/executor-settings-routes";
import type { EnvironmentSetupRun } from "@/lib/api/domains/environment-setup-api";
import type { Repository } from "@/lib/types/http";
import type { buildEnvironmentSetupAgentOptions } from "./environment-setup-options";
import { SETUP_SELECT_TRIGGER_CLASS, SetupMultiSelect } from "./setup-multi-select";
import type { AgentCredentialState } from "./use-agent-credential-states";

type WorkspaceOption = { id: string; name: string };
type AgentOptions = ReturnType<typeof buildEnvironmentSetupAgentOptions>;

export function RepositoriesField({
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
  const chosen = repositories.filter((repository) => repository.id in selected);
  const emptyKey = loading
    ? "executors:environmentSetupLoadingRepositories"
    : "executors:environmentSetupNoRepositories";
  return (
    <SettingsField
      label={t("executors:environmentSetupRepositories")}
      labelProps={{ htmlFor: "environment-setup-repositories" }}
    >
      <SetupMultiSelect
        id="environment-setup-repositories"
        ariaLabel={t("executors:environmentSetupRepositories")}
        options={repositories.map(({ id, name }) => ({ value: id, label: name }))}
        selected={Object.keys(selected)}
        onToggle={(id, checked) => {
          const repository = repositories.find((item) => item.id === id);
          if (repository) onToggle(repository, checked);
        }}
        placeholder={t(
          repositories.length > 0 ? "executors:environmentSetupSelectRepositories" : emptyKey,
        )}
        searchPlaceholder={t("task:searchRepositories")}
        emptyMessage={t("task:noRepositoriesFound")}
        disabled={repositories.length === 0}
        testId="environment-setup-repository-select"
        optionTestIdPrefix="environment-setup-repository"
      />
      {chosen.map((repository) => (
        <div
          key={repository.id}
          className="flex min-w-0 items-center gap-2 text-xs"
          data-testid="environment-setup-selected-repository"
        >
          <IconFolder className="size-3.5 shrink-0 text-muted-foreground" />
          <span className="min-w-0 flex-1 truncate font-medium">{repository.name}</span>
          <Input
            value={selected[repository.id]}
            onChange={(event) => onBranchChange(repository.id, event.target.value)}
            aria-label={t("executors:environmentSetupBranchFor", { name: repository.name })}
            className="w-36 font-mono sm:w-48"
            data-testid={`environment-setup-branch-${repository.id}`}
          />
          <RemoveButton
            label={t("executors:environmentSetupRemoveRepository", { name: repository.name })}
            onRemove={() => onToggle(repository, false)}
          />
        </div>
      ))}
    </SettingsField>
  );
}

function RemoveButton({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className={controlSizingClassName("icon", "shrink-0 cursor-pointer text-muted-foreground")}
      aria-label={label}
      onClick={onRemove}
    >
      <IconX className="size-3.5" />
    </Button>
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
    <SettingsField
      label={t("executors:environmentSetupWorkspace")}
      labelProps={{ htmlFor: "environment-setup-workspace" }}
    >
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger
          id="environment-setup-workspace"
          className="w-full"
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
    </SettingsField>
  );
}

type SelectorOption = ReturnType<typeof useAgentProfileOptions>[number];

/** The shared agent options, naming the workflows that use each agent. */
export function useSetupAgentOptions(options: AgentOptions): SelectorOption[] {
  const { t } = useTranslation();
  const selectorOptions = useAgentProfileOptions(options);
  return selectorOptions.map((option) => {
    const workflows = options.find(({ id }) => id === option.value)?.workflowNames ?? [];
    if (workflows.length === 0) return option;
    return {
      ...option,
      renderLabel: () => (
        <span className="flex min-w-0 flex-1 flex-col">
          {option.renderLabel()}
          <span className="truncate text-[11px] text-muted-foreground">
            {t("executors:environmentSetupFromWorkflow", { workflows: workflows.join(", ") })}
          </span>
        </span>
      ),
    };
  });
}

export function SetupAgentField({
  options,
  value,
  onChange,
  credentialState,
  profileId,
  onRetryCredentials,
}: {
  options: SelectorOption[];
  value: string;
  onChange: (value: string) => void;
  credentialState: AgentCredentialState | undefined;
  profileId: string;
  onRetryCredentials: () => void;
}) {
  const { t } = useTranslation();
  const selected = options.find((option) => option.value === value);
  return (
    <SettingsField
      label={t("executors:environmentSetupSetupAgent")}
      labelProps={{ htmlFor: "environment-setup-agent" }}
    >
      <AgentSelector
        options={options}
        value={value}
        onValueChange={(next) => next && onChange(next)}
        disabled={options.length === 0}
        placeholder={t("executors:environmentSetupSelectAgent")}
        triggerClassName={SETUP_SELECT_TRIGGER_CLASS}
        triggerId="environment-setup-agent"
        popoverPortal
        testId="environment-setup-agent-select"
      />
      {selected && (
        <AgentCredentialLine
          label={selected.label}
          state={credentialState}
          profileId={profileId}
          onRetry={onRetryCredentials}
          testId="environment-setup-agent-credentials-error"
        />
      )}
    </SettingsField>
  );
}

export function AgentsToTestField({
  options,
  selected,
  states,
  profileId,
  onToggle,
  onRetryCredentials,
}: {
  options: SelectorOption[];
  selected: string[];
  states: Record<string, AgentCredentialState>;
  profileId: string;
  onToggle: (id: string, checked: boolean) => void;
  onRetryCredentials: () => void;
}) {
  const { t } = useTranslation();
  const problems = options.filter(
    ({ value }) =>
      selected.includes(value) &&
      (states[value] === "missing_credentials" || states[value] === "error"),
  );
  return (
    <SettingsField
      label={t("executors:environmentSetupAgentsToTest")}
      labelProps={{ htmlFor: "environment-setup-test-agents" }}
      helper={t("executors:environmentSetupAgentQuotaNotice")}
    >
      <SetupMultiSelect
        id="environment-setup-test-agents"
        ariaLabel={t("executors:environmentSetupAgentsToTest")}
        options={options}
        selected={selected}
        onToggle={onToggle}
        placeholder={t("executors:environmentSetupSelectAgentsToTest")}
        searchPlaceholder={t("task:searchAgents")}
        emptyMessage={t("task:noAgentFound")}
        disabled={options.length === 0}
        testId="environment-setup-agents-to-test"
        optionTestIdPrefix="environment-setup-test-agent"
      />
      {problems.map((option) => (
        <AgentCredentialLine
          key={option.value}
          label={option.label}
          state={states[option.value]}
          profileId={profileId}
          onRetry={onRetryCredentials}
          testId="environment-setup-test-agent-credentials-error"
        />
      ))}
    </SettingsField>
  );
}

/** One line on whether the agent can sign in on this executor profile. */
function AgentCredentialLine({
  label,
  state,
  profileId,
  onRetry,
  testId,
}: {
  label: string;
  state: AgentCredentialState | undefined;
  profileId: string;
  onRetry: () => void;
  testId: string;
}) {
  const { t } = useTranslation();
  if (state === "missing_credentials" || state === "error") {
    const missing = state === "missing_credentials";
    return (
      <div
        role="alert"
        className="flex flex-wrap items-center gap-x-2 text-[11px] text-destructive"
        data-testid={testId}
      >
        <span className="flex min-w-0 items-center gap-1">
          <IconLock className="size-3.5 shrink-0" aria-hidden="true" />
          {missing
            ? t("executors:environmentSetupNoAgentCredentials", { agent: label })
            : t("executors:environmentSetupCredentialsCheckFailed")}
        </span>
        {missing ? (
          <Link
            href={executorProfileCredentialsPath(profileId)}
            className="inline-flex cursor-pointer items-center underline max-md:min-h-11"
          >
            {t("executors:environmentSetupAddCredentials")}
          </Link>
        ) : (
          <button
            type="button"
            className="inline-flex cursor-pointer items-center underline max-md:min-h-11"
            onClick={onRetry}
          >
            {t("executors:environmentSetupCheckAgain")}
          </button>
        )}
      </div>
    );
  }
  const checking = !state || state === "loading";
  return (
    <p className="flex items-center gap-1 text-[11px] text-muted-foreground" role="status">
      {!checking && <IconCheck className="size-3.5 text-emerald-600" aria-hidden="true" />}
      {t(
        checking
          ? "executors:environmentSetupCheckingCredentials"
          : "executors:environmentSetupCredentialsReady",
      )}
    </p>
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
    <SettingsField
      label={t("executors:environmentSetupExtraInstructions")}
      labelProps={{ htmlFor: "environment-setup-instructions" }}
    >
      <Textarea
        id="environment-setup-instructions"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={t("executors:environmentSetupExtraInstructionsPlaceholder")}
        rows={2}
        className="max-h-40"
        data-testid="environment-setup-extra-instructions"
      />
    </SettingsField>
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
