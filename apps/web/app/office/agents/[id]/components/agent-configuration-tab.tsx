"use client";

import { useState, useCallback, useEffect, useMemo, useRef } from "react";
import { Input } from "@kandev/ui/input";
import { Button } from "@kandev/ui/button";
import { Badge } from "@kandev/ui/badge";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { toast } from "@/lib/toast/sonner";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeAgentProfiles } from "@/lib/state/slices/office/selectors";
import { updateAgentProfile } from "@/lib/api/domains/office-api";
import { ApiError } from "@/lib/api/client";
import type { AgentProfile, AgentRole } from "@/lib/state/slices/office/types";
import { AgentRoutingCard } from "./agent-routing-card";
import { reportsToOptions } from "./reports-to-options";
import { useTranslation } from "react-i18next";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { AgentSelector } from "@/components/task-create-dialog-selectors";
import { useAgentProfileOptions } from "@/components/task-create-dialog-options";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useFeature } from "@/hooks/domains/features/use-feature";
import Link from "@/components/routing/app-link";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { hasScope, SCOPE } from "@/lib/types/team-access";

type AgentConfigurationTabProps = {
  agent: AgentProfile;
};

function agentValidationMessage(error: unknown, translate: (key: string) => string): string | null {
  if (!(error instanceof ApiError) || !error.body || typeof error.body !== "object") return null;
  const code = "code" in error.body ? error.body.code : null;
  if (typeof code !== "string") return null;
  // i18n-exempt: backend validation codes, not user-facing copy.
  switch (code) {
    case "agent_ceo_reports_to":
      return translate("office:agentCeoReportsToError");
    case "agent_reports_to_invalid":
      return translate("office:agentReportsToInvalidError");
    case "agent_reports_to_self":
      return translate("office:agentReportsToSelfError");
    case "agent_reports_to_cycle":
      return translate("office:agentReportsToCycleError");
    default:
      return null;
  }
}

// Catalog keys, not copy — module scope freezes a `t()` at the boot locale.
// The record keys are wire values and stay untranslated.
const FALLBACK_ROLES: Array<{ id: string; labelKey: string }> = [
  { id: "ceo", labelKey: "office:roleCeo" },
  { id: "worker", labelKey: "office:roleWorker" },
  { id: "specialist", labelKey: "office:roleSpecialist" },
  { id: "assistant", labelKey: "office:roleAssistant" },
  { id: "security", labelKey: "office:roleSecurity" },
  { id: "qa", labelKey: "office:roleQa" },
  { id: "devops", labelKey: "office:roleDevops" },
];

const FALLBACK_EXECUTOR_TYPES: Array<{ id: string; labelKey: string }> = [
  { id: "local_pc", labelKey: "office:localStandalone" },
  { id: "local_docker", labelKey: "office:localDocker" },
  { id: "sprites", labelKey: "office:spritesRemoteSandbox" },
];

const CAPABILITY_LABEL_KEYS: Record<string, string> = {
  post_comment: "office:capabilityPostComment",
  update_task_status: "office:capabilityUpdateTaskStatus",
  create_subtask: "office:capabilityCreateSubtask",
  create_agent: "office:capabilityCreateAgent",
  request_approval: "office:capabilityRequestApproval",
  read_memory: "office:capabilityReadMemory",
  write_memory: "office:capabilityWriteMemory",
  list_skills: "office:capabilityListSkills",
  spawn_agent_run: "office:capabilitySpawnAgentRun",
  modify_agents: "office:capabilityModifyAgents",
  delete_skills: "office:capabilityDeleteSkills",
};

type FormState = {
  name: string;
  role: AgentRole;
  reportsTo: string;
  budgetMonthlyCents: number;
  maxConcurrentSessions: number;
  executorType: string;
  executionAgentProfileId: string;
};

type FormField = keyof FormState;

const FORM_FIELDS: FormField[] = [
  "name",
  "role",
  "reportsTo",
  "budgetMonthlyCents",
  "maxConcurrentSessions",
  "executorType",
  "executionAgentProfileId",
];

function initialForm(agent: AgentProfile): FormState {
  return {
    name: agent.name,
    role: agent.role,
    reportsTo: agent.role === "ceo" ? "" : (agent.reportsTo ?? ""),
    budgetMonthlyCents: agent.budgetMonthlyCents,
    maxConcurrentSessions: agent.maxConcurrentSessions,
    executorType: agent.executorPreference?.type ?? "",
    executionAgentProfileId: agent.executionAgentProfileId ?? "",
  };
}

export function AgentConfigurationTab({ agent }: AgentConfigurationTabProps) {
  const { t } = useTranslation();
  const meta = useAppStore((s) => s.office.meta);
  const allOfficeAgents = useAppStore(selectOfficeAgentProfiles);
  const allExecutionProfiles = useAppStore((s) => s.agentProfiles.items);
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  useSettingsData(true);

  const roles =
    meta?.roles.map((r) => ({ id: r.id, label: r.label })) ??
    FALLBACK_ROLES.map((r) => ({ id: r.id, label: t(r.labelKey) }));
  const executorTypes =
    meta?.executorTypes.map((e) => ({ id: e.id, label: e.label })) ??
    FALLBACK_EXECUTOR_TYPES.map((e) => ({ id: e.id, label: t(e.labelKey) }));

  const { form, saving, dirty, patch, handleSave } = useAgentConfigurationForm(agent);

  const reportsToChoices = useMemo(
    () => (form.role === "ceo" ? [] : reportsToOptions(allOfficeAgents, agent.id)),
    [allOfficeAgents, agent.id, form.role],
  );
  const dynamicExecutionProfiles = useMemo(
    () =>
      allExecutionProfiles.filter(
        (profile) =>
          profile.kind === "dynamic" &&
          (!profile.workspace_id || profile.workspace_id === agent.workspaceId),
      ),
    [agent.workspaceId, allExecutionProfiles],
  );
  const executionProfileOptions = useAgentProfileOptions(dynamicExecutionProfiles);

  return (
    <div className="space-y-4 mt-4" data-testid="agent-configuration-tab">
      <IdentitySettings
        name={form.name}
        role={form.role}
        roles={roles}
        reportsTo={form.reportsTo}
        reportsToChoices={reportsToChoices}
        onNameChange={(v) => patch({ name: v })}
        onRoleChange={(v) => patch(v === "ceo" ? { role: v, reportsTo: "" } : { role: v })}
        onReportsToChange={(v) => patch({ reportsTo: v })}
      />
      <RuntimeSettings
        budgetCents={form.budgetMonthlyCents}
        maxConcurrent={form.maxConcurrentSessions}
        executorType={form.executorType}
        executorTypes={executorTypes}
        executionProfileId={form.executionAgentProfileId}
        executionProfileOptions={executionProfileOptions}
        showExecutionProfile={dynamicRoutingEnabled}
        onBudgetChange={(v) => patch({ budgetMonthlyCents: v })}
        onMaxConcurrentChange={(v) => patch({ maxConcurrentSessions: v })}
        onExecutorChange={(v) => patch({ executorType: v })}
        onExecutionProfileChange={(v) => patch({ executionAgentProfileId: v })}
      />
      <CapabilitiesSummary agent={agent} role={form.role} />
      <AgentRoutingCard agentId={agent.id} />
      {dirty && (
        <div className="flex justify-end">
          <Button
            onClick={handleSave}
            disabled={saving}
            className={controlSizingClassName("standard", "cursor-pointer")}
          >
            {saving ? t("office:saving") : t("office:saveConfiguration")}
          </Button>
        </div>
      )}
    </div>
  );
}

function reconcileForm(
  previousForm: FormState,
  nextForm: FormState,
  dirtyFields: Set<FormField>,
): FormState {
  const reconciled = { ...previousForm };
  for (const field of FORM_FIELDS) {
    if (!dirtyFields.has(field)) {
      Object.assign(reconciled, { [field]: nextForm[field] });
    }
  }
  return reconciled;
}

function buildAgentUpdate(
  form: FormState,
  canonical: FormState,
  dirtyFields: Set<FormField>,
): Partial<AgentProfile> {
  function valueFor<T extends FormField>(field: T): FormState[T] {
    return dirtyFields.has(field) ? form[field] : canonical[field];
  }

  const executorType = valueFor("executorType");
  return {
    name: valueFor("name"),
    role: valueFor("role"),
    reportsTo: valueFor("reportsTo"),
    budgetMonthlyCents: valueFor("budgetMonthlyCents"),
    maxConcurrentSessions: valueFor("maxConcurrentSessions"),
    executorPreference: executorType ? { type: executorType } : undefined,
    ...(dirtyFields.has("executionAgentProfileId")
      ? { executionAgentProfileId: form.executionAgentProfileId }
      : {}),
  };
}

function useAgentConfigurationForm(agent: AgentProfile) {
  const { t } = useTranslation();
  const updateStore = useAppStore((s) => s.updateOfficeAgentProfile);
  const [form, setForm] = useState<FormState>(() => initialForm(agent));
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const dirtyFieldsRef = useRef<Set<FormField>>(new Set());
  const previousAgentRef = useRef(agent);
  const activeAgentIdRef = useRef(agent.id);
  const saveRequestRef = useRef(0);
  const editGenerationRef = useRef(0);

  activeAgentIdRef.current = agent.id;

  useEffect(() => {
    const previousAgent = previousAgentRef.current;
    previousAgentRef.current = agent;
    const nextForm = initialForm(agent);

    if (previousAgent.id !== agent.id) {
      dirtyFieldsRef.current.clear();
      setForm(nextForm);
      setDirty(false);
      setSaving(false);
      return;
    }

    if (dirtyFieldsRef.current.size === 0) {
      setForm(nextForm);
      return;
    }

    setForm((previousForm) => reconcileForm(previousForm, nextForm, dirtyFieldsRef.current));
  }, [agent]);

  const patch = useCallback((p: Partial<FormState>) => {
    editGenerationRef.current += 1;
    for (const field of Object.keys(p) as FormField[]) {
      dirtyFieldsRef.current.add(field);
    }
    setForm((prev) => ({ ...prev, ...p }));
    setDirty(true);
  }, []);

  const handleSave = useCallback(async () => {
    const targetAgentId = agent.id;
    const requestId = saveRequestRef.current + 1;
    saveRequestRef.current = requestId;
    const canonical = initialForm(agent);
    const dirtyFields = dirtyFieldsRef.current;
    const editGeneration = editGenerationRef.current;

    setSaving(true);
    try {
      const update = buildAgentUpdate(form, canonical, dirtyFields);
      const saved = await updateAgentProfile(targetAgentId, update);
      updateStore(agent.workspaceId, targetAgentId, saved);
      if (
        activeAgentIdRef.current !== targetAgentId ||
        saveRequestRef.current !== requestId ||
        editGenerationRef.current !== editGeneration
      ) {
        return;
      }
      dirtyFieldsRef.current.clear();
      setForm(initialForm(saved));
      setDirty(false);
      toast.success(t("office:agentConfigurationUpdated"));
    } catch (err) {
      toast.error(
        agentValidationMessage(err, t) ??
          (err instanceof Error ? err.message : t("office:failedToUpdateAgent")),
      );
    } finally {
      if (activeAgentIdRef.current === targetAgentId && saveRequestRef.current === requestId) {
        setSaving(false);
      }
    }
  }, [agent, form, t, updateStore]);

  return { form, saving, dirty, patch, handleSave };
}

function CapabilitiesSummary({ agent, role }: { agent: AgentProfile; role: AgentRole }) {
  const { t } = useTranslation();
  const canManage = useAppStore((state) =>
    hasScope(
      state.workspaces.items.find((workspace) => workspace.id === agent.workspaceId)?.scopes,
      SCOPE.workspaceManage,
    ),
  );
  const capabilities = effectiveCapabilities(agent, role);
  const permissionsHref = `/office/agents/${encodeURIComponent(agent.id)}/permissions?workspaceId=${encodeURIComponent(agent.workspaceId)}`;
  return (
    <SettingsGroup
      title={t("office:runtimeCapabilities")}
      action={
        canManage && (
          <Button
            asChild
            size="sm"
            variant="outline"
            className={controlSizingClassName("standard")}
          >
            <Link href={permissionsHref} data-testid="agent-configuration-permissions">
              {t("office:tabPermissions")}
            </Link>
          </Button>
        )
      }
    >
      <div className="flex flex-wrap gap-1.5 py-2" data-testid="agent-capability-preview">
        {capabilities.map((key) => (
          <Badge key={key} variant="secondary">
            {CAPABILITY_LABEL_KEYS[key] ? t(CAPABILITY_LABEL_KEYS[key]) : key}
          </Badge>
        ))}
      </div>
    </SettingsGroup>
  );
}

function effectiveCapabilities(agent: AgentProfile, role: AgentRole): string[] {
  const permissions = agent.permissions ?? {};
  const allowed = new Set<string>([
    "post_comment",
    "update_task_status",
    "create_subtask",
    "read_memory",
    "write_memory",
    "list_skills",
  ]);
  if (role === "ceo" || permissions.can_create_agents === true) allowed.add("create_agent");
  if (permissions.can_approve === true) allowed.add("request_approval");
  if (permissions.can_spawn_agent_run === true) allowed.add("spawn_agent_run");
  if (permissions.can_modify_agents === true) allowed.add("modify_agents");
  if (permissions.can_delete_skills === true) allowed.add("delete_skills");
  return Object.keys(CAPABILITY_LABEL_KEYS).filter((key) => allowed.has(key));
}

const CONFIGURATION_CONTROL_WIDTH = "w-full md:w-72";

function ReportsToField({
  reportsTo,
  choices,
  disabled,
  onChange,
}: {
  reportsTo: string;
  choices: Array<{ id: string; name: string }>;
  disabled: boolean;
  onChange: (v: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      label={t("office:reportsTo")}
      controlId="cfg-reports-to"
      controlWrapperClassName={CONFIGURATION_CONTROL_WIDTH}
      control={
        <Select
          value={reportsTo || "__none__"}
          disabled={disabled}
          onValueChange={(v) => onChange(v === "__none__" ? "" : v)}
        >
          <SelectTrigger
            id="cfg-reports-to"
            className={controlSizingClassName("standard", "w-full cursor-pointer")}
          >
            <SelectValue placeholder={t("office:noneTopLevel")} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__none__" className="cursor-pointer">
              {t("office:none")}
            </SelectItem>
            {choices.map((option) => (
              <SelectItem key={option.id} value={option.id} className="cursor-pointer">
                {option.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      }
    />
  );
}

function IdentitySettings({
  name,
  role,
  roles,
  reportsTo,
  reportsToChoices,
  onNameChange,
  onRoleChange,
  onReportsToChange,
}: {
  name: string;
  role: AgentRole;
  roles: Array<{ id: string; label: string }>;
  reportsTo: string;
  reportsToChoices: Array<{ id: string; name: string }>;
  onNameChange: (v: string) => void;
  onRoleChange: (v: AgentRole) => void;
  onReportsToChange: (v: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("office:identity")}>
      <SettingsRow
        label={t("office:name")}
        controlId="cfg-name"
        controlWrapperClassName={CONFIGURATION_CONTROL_WIDTH}
        control={
          <Input
            id="cfg-name"
            value={name}
            onChange={(e) => onNameChange(e.target.value)}
            className={controlSizingClassName("standard")}
          />
        }
      />
      <SettingsRow
        label={t("office:role")}
        controlId="cfg-role"
        controlWrapperClassName={CONFIGURATION_CONTROL_WIDTH}
        control={
          <Select value={role} onValueChange={(v) => onRoleChange(v as AgentRole)}>
            <SelectTrigger
              id="cfg-role"
              className={controlSizingClassName("standard", "w-full cursor-pointer")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {roles.map((option) => (
                <SelectItem key={option.id} value={option.id} className="cursor-pointer">
                  {option.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        }
      />
      <ReportsToField
        reportsTo={reportsTo}
        choices={reportsToChoices}
        disabled={role === "ceo"}
        onChange={onReportsToChange}
      />
    </SettingsGroup>
  );
}

function RuntimeSettings({
  budgetCents,
  maxConcurrent,
  executorType,
  executorTypes,
  executionProfileId,
  executionProfileOptions,
  showExecutionProfile,
  onBudgetChange,
  onMaxConcurrentChange,
  onExecutorChange,
  onExecutionProfileChange,
}: {
  budgetCents: number;
  maxConcurrent: number;
  executorType: string;
  executorTypes: Array<{ id: string; label: string }>;
  executionProfileId: string;
  executionProfileOptions: Array<{
    value: string;
    label: string;
    renderLabel: () => React.ReactNode;
  }>;
  showExecutionProfile: boolean;
  onBudgetChange: (v: number) => void;
  onMaxConcurrentChange: (v: number) => void;
  onExecutorChange: (v: string) => void;
  onExecutionProfileChange: (v: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("office:runtime")}>
      <SettingsRow
        label={t("office:executorPreference")}
        controlId="cfg-executor"
        controlWrapperClassName={CONFIGURATION_CONTROL_WIDTH}
        control={
          <Select
            value={executorType || "__inherit__"}
            onValueChange={(v) => onExecutorChange(v === "__inherit__" ? "" : v)}
          >
            <SelectTrigger
              id="cfg-executor"
              className={controlSizingClassName("standard", "w-full cursor-pointer")}
            >
              <SelectValue placeholder={t("office:inheritFromProjectWorkspace")} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__inherit__" className="cursor-pointer">
                {t("office:inherit")}
              </SelectItem>
              {executorTypes.map((et) => (
                <SelectItem key={et.id} value={et.id} className="cursor-pointer">
                  {et.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        }
      />
      {showExecutionProfile && executionProfileOptions.length > 0 && (
        <ExecutionProfileField
          options={executionProfileOptions}
          value={executionProfileId}
          onChange={onExecutionProfileChange}
        />
      )}
      <RuntimeLimits
        budgetCents={budgetCents}
        maxConcurrent={maxConcurrent}
        onBudgetChange={onBudgetChange}
        onMaxConcurrentChange={onMaxConcurrentChange}
      />
    </SettingsGroup>
  );
}

function RuntimeLimits({
  budgetCents,
  maxConcurrent,
  onBudgetChange,
  onMaxConcurrentChange,
}: {
  budgetCents: number;
  maxConcurrent: number;
  onBudgetChange: (value: number) => void;
  onMaxConcurrentChange: (value: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <SettingsRow
        label={t("office:monthlyBudget")}
        controlId="cfg-budget"
        controlWrapperClassName={CONFIGURATION_CONTROL_WIDTH}
        control={
          <Input
            id="cfg-budget"
            type="number"
            min={0}
            value={budgetCents / 100}
            onChange={(e) => onBudgetChange(Math.round(Number(e.target.value) * 100))}
            className={controlSizingClassName("standard")}
          />
        }
      />
      <SettingsRow
        label={t("office:maxConcurrentSessions")}
        controlId="cfg-concurrent-sessions"
        controlWrapperClassName={CONFIGURATION_CONTROL_WIDTH}
        control={
          <Input
            id="cfg-concurrent-sessions"
            type="number"
            min={1}
            max={10}
            value={maxConcurrent}
            onChange={(e) => onMaxConcurrentChange(Number(e.target.value))}
            className={controlSizingClassName("standard")}
          />
        }
      />
    </>
  );
}

function ExecutionProfileField({
  options,
  value,
  onChange,
}: {
  options: Array<{ value: string; label: string; renderLabel: () => React.ReactNode }>;
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      label={t("office:executionProfile")}
      controlId="cfg-execution-profile"
      controlWrapperClassName={CONFIGURATION_CONTROL_WIDTH}
      control={
        <AgentSelector
          options={options}
          value={value}
          onValueChange={onChange}
          disabled={false}
          placeholder={t("office:selectExecutionProfile")}
          triggerId="cfg-execution-profile"
          triggerClassName="w-full"
          touchTarget
          testId="agent-execution-profile-selector"
        />
      }
    />
  );
}
