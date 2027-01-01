"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Textarea } from "@kandev/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconCheck, IconLock, IconTrash, IconX } from "@tabler/icons-react";
import { BranchSelector } from "@/components/branch-selector";
import {
  settingsActionClassName,
  settingsSelectTriggerClassName,
} from "@/components/settings/settings-control";
import { SettingsField } from "@/components/settings/settings-field";
import { cn } from "@/lib/utils";
import { useBranches } from "@/hooks/domains/workspace/use-repository-branches";
import { useOptionalAppStoreApi } from "@/components/state-provider";
import { useAgentProfileOptions } from "@/components/task-create-dialog-options";
import { AgentProfilePicker } from "@/components/settings/agent-profile-picker";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { executorProfileCredentialsPath } from "@/lib/settings/executor-settings-routes";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import type { EnvironmentSetupRun } from "@/lib/api/domains/environment-setup-api";
import type { Repository } from "@/lib/types/http";
import type { buildEnvironmentSetupAgentOptions } from "./environment-setup-options";
import { SetupMultiSelect } from "./setup-multi-select";
import type { AgentCredentialState } from "./use-agent-credential-states";

type WorkspaceOption = { id: string; name: string };
type AgentOptions = ReturnType<typeof buildEnvironmentSetupAgentOptions>;
const SETTINGS_ACTION_POINTER_CLASS = settingsActionClassName("cursor-pointer");

type BranchFieldProps = {
  workspaceId: string;
  repository: Repository;
  value: string;
  onChange: (branch: string) => void;
};

function BranchSelectorField({
  workspaceId,
  repository,
  value,
  onChange,
  branches,
  loading,
  onOpenChange,
  onRefresh,
}: BranchFieldProps & {
  branches: Array<{ name: string }>;
  loading: boolean;
  onOpenChange?: (open: boolean) => void;
  onRefresh?: () => void;
}) {
  const { t } = useTranslation();
  const options = branches.map((branch) => ({ value: branch.name, label: branch.name }));
  if (value && !options.some((option) => option.value === value)) {
    options.unshift({ value, label: value });
  }
  const label = t("executors:environmentSetupBranchFor", { name: repository.name });
  return (
    <BranchSelector
      options={options}
      value={value}
      onValueChange={onChange}
      disabled={!workspaceId}
      placeholder={t("executors:environmentSetupBranchPlaceholder")}
      searchPlaceholder={t("task:searchBranches")}
      emptyMessage={t("task:noBranchesFound")}
      ariaLabel={label}
      testId={`environment-setup-branch-${repository.id}`}
      triggerClassName={cn(settingsSelectTriggerClassName, "w-36 sm:w-44")}
      loading={loading}
      onRefresh={onRefresh}
      onOpenChange={onOpenChange}
      allowCustomValue
      customValueLabel={(branch) => t("executors:environmentSetupUseBranch", { branch })}
    />
  );
}

function ConnectedBranchField(props: BranchFieldProps) {
  const [opened, setOpened] = useState(false);
  const branchSource = props.workspaceId
    ? ({ kind: "id", workspaceId: props.workspaceId, repositoryId: props.repository.id } as const)
    : null;
  const { branches, isLoading, refresh } = useBranches(branchSource, opened);
  return (
    <BranchSelectorField
      {...props}
      branches={branches}
      loading={opened && isLoading}
      onOpenChange={(open) => {
        if (open) setOpened(true);
      }}
      onRefresh={() => void refresh?.()}
    />
  );
}

function BranchField(props: BranchFieldProps) {
  const store = useOptionalAppStoreApi();
  if (!store) return <BranchSelectorField {...props} branches={[]} loading={false} />;
  return <ConnectedBranchField {...props} />;
}

export function RepositoriesField({
  workspaceId,
  repositories,
  loading,
  selected,
  onToggle,
  onBranchChange,
}: {
  workspaceId: string;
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
      <div className="divide-y divide-border/70 rounded-md border border-input">
        {chosen.map((repository) => (
          <div
            key={repository.id}
            className="flex min-w-0 items-center gap-2 py-1 pl-3 pr-1"
            data-testid="environment-setup-selected-repository"
          >
            <span className="min-w-0 flex-1 truncate text-sm md:text-xs">{repository.name}</span>
            <BranchField
              workspaceId={workspaceId}
              repository={repository}
              value={selected[repository.id]}
              onChange={(branch) => onBranchChange(repository.id, branch)}
            />
            <RemoveButton
              label={t("executors:environmentSetupRemoveRepository", { name: repository.name })}
              onRemove={() => onToggle(repository, false)}
            />
          </div>
        ))}
        <SetupMultiSelect
          id="environment-setup-repositories"
          ariaLabel={t("executors:environmentSetupRepositories")}
          options={repositories.map(({ id, name }) => ({ value: id, label: name }))}
          selected={Object.keys(selected)}
          onToggle={(id, checked) => {
            const repository = repositories.find((item) => item.id === id);
            if (repository) onToggle(repository, checked);
          }}
          addLabel={t(
            repositories.length > 0 ? "executors:environmentSetupAddRepository" : emptyKey,
          )}
          searchPlaceholder={t("task:searchRepositories")}
          emptyMessage={t("task:noRepositoriesFound")}
          disabled={repositories.length === 0}
          triggerClassName="w-full justify-start px-3"
          testId="environment-setup-repository-select"
          optionTestIdPrefix="environment-setup-repository"
        />
      </div>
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
export function useSetupAgentOptions(options: AgentOptions) {
  const { t } = useTranslation();
  const selectorOptions = useAgentProfileOptions(options).map((option) => {
    const workflows = options.find(({ id }) => id === option.value)?.workflowNames ?? [];
    return {
      ...option,
      group:
        workflows.length > 0
          ? t("executors:environmentSetupUsedInWorkflows")
          : t("executors:environmentSetupOtherAgents"),
    };
  });
  return { profiles: options, selectorOptions };
}

export function SetupAgentField({
  profiles,
  disabled,
  value,
  onChange,
  credentialState,
  profileId,
  onRetryCredentials,
}: {
  profiles: AgentOptions;
  disabled: boolean;
  value: string;
  onChange: (value: string) => void;
  credentialState: AgentCredentialState | undefined;
  profileId: string;
  onRetryCredentials: () => void;
}) {
  const { t } = useTranslation();
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  const selected = profiles.find((option) => option.id === value);
  const credentialStatus = selected ? (
    <AgentCredentialLine
      label={selected.label}
      state={credentialState}
      profileId={profileId}
      onRetry={onRetryCredentials}
      testId="environment-setup-agent-credentials-error"
    />
  ) : undefined;
  const credentialIsError =
    credentialState === "missing_credentials" || credentialState === "error";
  return (
    <SettingsField
      label={t("executors:environmentSetupSetupAgent")}
      labelProps={{ htmlFor: "environment-setup-agent" }}
      error={credentialIsError ? credentialStatus : undefined}
    >
      <AgentProfilePicker
        profiles={profiles}
        value={value}
        onValueChange={(next) => next && onChange(next)}
        disabled={disabled}
        profileFilter={(profile) => isSelectableAgentProfile(profile, dynamicRoutingEnabled)}
        group={(profile) =>
          profile.workflowNames.length > 0
            ? t("executors:environmentSetupUsedInWorkflows")
            : t("executors:environmentSetupOtherAgents")
        }
        placeholder={t("executors:environmentSetupSelectAgent")}
        triggerClassName="w-full"
        triggerId="environment-setup-agent"
        testId="environment-setup-agent-select"
      />
      {!credentialIsError && credentialStatus}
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
  const credentialErrors = problems.length > 0 && (
    <span className="block space-y-1">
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
    </span>
  );
  return (
    <SettingsField
      label={t("executors:environmentSetupAgentsToTest")}
      labelProps={{ htmlFor: "environment-setup-test-agents" }}
      helper={t("executors:environmentSetupAgentQuotaNotice")}
      error={credentialErrors || undefined}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-2">
        {options
          .filter(({ value }) => selected.includes(value))
          .map((option) => (
            <button
              key={option.value}
              type="button"
              className={controlSizingClassName(
                "standard",
                "inline-flex min-w-0 max-w-full cursor-pointer items-center gap-1.5 rounded-md border border-input bg-muted/40 px-2 text-xs hover:bg-muted",
              )}
              aria-label={t("executors:environmentSetupRemoveRepository", { name: option.label })}
              onClick={() => onToggle(option.value, false)}
              data-testid={`environment-setup-chosen-agent-${option.value}`}
            >
              <span className="truncate">{option.label}</span>
              <IconX className="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
            </button>
          ))}
        <SetupMultiSelect
          id="environment-setup-test-agents"
          ariaLabel={t("executors:environmentSetupAgentsToTest")}
          options={options}
          groups={[
            t("executors:environmentSetupUsedInWorkflows"),
            t("executors:environmentSetupOtherAgents"),
          ]}
          selected={selected}
          onToggle={onToggle}
          addLabel={t("executors:addAgent")}
          searchPlaceholder={t("task:searchAgents")}
          emptyMessage={t("task:noAgentFound")}
          disabled={options.length === 0}
          triggerClassName="px-2"
          testId="environment-setup-agents-to-test"
          optionTestIdPrefix="environment-setup-test-agent"
        />
      </div>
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
      <span className="flex flex-wrap items-center gap-x-2" data-testid={testId}>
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
      </span>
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
        <Button asChild variant="outline" className={SETTINGS_ACTION_POINTER_CLASS}>
          <Link href={linkToTask(activeRun.task_id)}>
            {t("executors:environmentSetupOpenActiveTask")}
          </Link>
        </Button>
        <Button
          type="button"
          variant="outline"
          className={SETTINGS_ACTION_POINTER_CLASS}
          disabled={submitting}
          onClick={onCancelRun}
        >
          <IconTrash className="mr-1 size-3.5" />
          {t("executors:environmentSetupStopActiveRun")}
        </Button>
        {!confirmReplace && (
          <Button
            type="button"
            variant="outline"
            className={SETTINGS_ACTION_POINTER_CLASS}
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
}: {
  activeRun?: EnvironmentSetupRun;
  canSubmit: boolean;
  submitting: boolean;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Button
        type="button"
        variant="outline"
        className={SETTINGS_ACTION_POINTER_CLASS}
        onClick={onCancel}
        disabled={submitting}
      >
        {t("common:cancel")}
      </Button>
      <Button
        type="submit"
        className={SETTINGS_ACTION_POINTER_CLASS}
        disabled={!canSubmit}
        data-testid="environment-setup-start-submit"
      >
        {activeRun
          ? t("executors:environmentSetupReplaceActiveRun")
          : t("executors:environmentSetupStart")}
      </Button>
    </>
  );
}
