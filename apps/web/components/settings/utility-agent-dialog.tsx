"use client";

import { useEffect, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import {
  type UtilityAgent,
  createUtilityAgent,
  updateUtilityAgent,
  getTemplateVariables,
} from "@/lib/api/domains/utility-api";
import { ApiError, isHandledApiError } from "@/lib/api/client";
import { useAppStore } from "@/components/state-provider";
import { SettingsPromptEditor } from "./settings-prompt-editor";
import { UtilityAgentProfilePicker } from "./utility-agent-profile-picker";
import { SettingsDialog } from "./settings-dialog";
import { SettingsField } from "./settings-field";
import { SettingsOperationError } from "./settings-error";
import { settingsActionClassName, settingsControlClassName } from "./settings-control";
import type { ScriptPlaceholder } from "./profile-edit/script-editor-completions";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  agent: UtilityAgent | null;
  onSuccess: () => void;
};
type FormState = { name: string; description: string; prompt: string; profile_id: string };
type Translate = ReturnType<typeof useTranslation>["t"];
type UtilityAgentSaveResult =
  | { kind: "saved" | "handled" | "name-conflict" }
  | { kind: "operation-error"; title: string; cause?: string };
const PROMPT_VARIABLE_SIGIL = "{{";
const defaultFormState: FormState = { name: "", description: "", prompt: "", profile_id: "" };

async function saveUtilityAgent(
  agent: UtilityAgent | null,
  form: FormState,
  t: Translate,
): Promise<UtilityAgentSaveResult> {
  const data = {
    name: form.name,
    description: form.description,
    prompt: form.prompt,
    agent_profile_id: form.profile_id,
    profile_binding_state: "explicit",
  };
  const title = t(agent ? "agents:failedToSaveAgent" : "agents:failedToCreateAgent");
  try {
    if (agent) await updateUtilityAgent(agent.id, data);
    else await createUtilityAgent(data);
    return { kind: "saved" };
  } catch (error) {
    if (isHandledApiError(error)) return { kind: "handled" };
    if (error instanceof ApiError && error.status === 409) return { kind: "name-conflict" };
    const cause = error instanceof Error && error.message !== title ? error.message : undefined;
    return { kind: "operation-error", title, cause };
  }
}

function toScriptPlaceholders(
  variables: { name: string; description: string; example: string }[],
): ScriptPlaceholder[] {
  return variables.map((variable) => ({
    key: variable.name,
    description: variable.description,
    example: variable.example,
    executor_types: [],
  }));
}

// eslint-disable-next-line max-lines-per-function
export function UtilityAgentDialog({ open, onOpenChange, agent, onSuccess }: Props) {
  const { t } = useTranslation();
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const [form, setForm] = useState<FormState>(defaultFormState);
  const [saving, setSaving] = useState(false);
  const [placeholders, setPlaceholders] = useState<ScriptPlaceholder[]>([]);
  const [nameTouched, setNameTouched] = useState(false);
  const [nameError, setNameError] = useState<string | null>(null);
  const [operationError, setOperationError] = useState<{ title: string; cause?: string } | null>(
    null,
  );
  const isEdit = Boolean(agent);
  useEffect(() => {
    getTemplateVariables()
      .then(({ variables }) => setPlaceholders(toScriptPlaceholders(variables)))
      .catch(() => setPlaceholders([]));
  }, [open]);
  useEffect(() => {
    setNameTouched(false);
    setNameError(null);
    setOperationError(null);
    setForm(
      agent
        ? {
            name: agent.name,
            description: agent.description,
            prompt: agent.prompt,
            profile_id: agent.agent_profile_id || "",
          }
        : defaultFormState,
    );
  }, [agent, open]);
  let submitLabel = t("settings:utilityAgentDialogCreate");
  if (saving) submitLabel = t("settings:saving");
  else if (isEdit) submitLabel = t("settings:utilityAgentDialogSave");
  const nameFieldError =
    nameError ??
    (nameTouched && !form.name.trim() ? t("settings:utilityAgentNameRequired") : undefined);
  const clearOperationError = () => setOperationError(null);
  const submit = async () => {
    setNameTouched(true);
    if (!form.name.trim()) {
      setNameError(t("settings:utilityAgentNameRequired"));
      return;
    }
    if (!form.prompt.trim() || !form.profile_id) return;
    setSaving(true);
    setNameError(null);
    setOperationError(null);
    try {
      const result = await saveUtilityAgent(agent, form, t);
      if (result.kind === "saved") onSuccess();
      if (result.kind === "name-conflict") {
        setNameError(t("settings:utilityAgentNameConflict"));
      }
      if (result.kind === "operation-error") setOperationError(result);
    } finally {
      setSaving(false);
    }
  };
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={
        isEdit
          ? t("settings:utilityAgentDialogEditTitle")
          : t("settings:utilityAgentDialogCreateTitle")
      }
      error={
        operationError && (
          <SettingsOperationError title={operationError.title} cause={operationError.cause} />
        )
      }
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onOpenChange(false)}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="submit"
            className={settingsActionClassName("cursor-pointer")}
            disabled={saving || !form.prompt.trim() || !form.profile_id}
          >
            {saving && <IconLoader2 className="size-4 animate-spin" aria-hidden="true" />}
            {submitLabel}
          </Button>
        </>
      }
    >
      <UtilityAgentDialogFields
        form={form}
        agent={agent}
        profiles={profiles}
        placeholders={placeholders}
        nameFieldError={nameFieldError}
        onNameBlur={() => setNameTouched(true)}
        onNameChange={(name) => {
          setNameError(null);
          clearOperationError();
          setForm((current) => ({ ...current, name }));
        }}
        onDescriptionChange={(description) => {
          clearOperationError();
          setForm((current) => ({ ...current, description }));
        }}
        onProfileChange={(profile_id) => {
          clearOperationError();
          setForm((current) => ({ ...current, profile_id }));
        }}
        onPromptChange={(prompt) => {
          clearOperationError();
          setForm((current) => ({ ...current, prompt }));
        }}
      />
    </SettingsDialog>
  );
}

function UtilityAgentDialogFields({
  form,
  agent,
  profiles,
  placeholders,
  nameFieldError,
  onNameBlur,
  onNameChange,
  onDescriptionChange,
  onProfileChange,
  onPromptChange,
}: {
  form: FormState;
  agent: UtilityAgent | null;
  profiles: AgentProfileOption[];
  placeholders: ScriptPlaceholder[];
  nameFieldError?: string;
  onNameBlur: () => void;
  onNameChange: (value: string) => void;
  onDescriptionChange: (value: string) => void;
  onProfileChange: (value: string) => void;
  onPromptChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  const eligible = profiles.filter(
    (profile) => profile.enabled !== false && !profile.cli_passthrough && !profile.workspace_id,
  );
  const unavailableProfile = Boolean(
    form.profile_id && !eligible.some((profile) => profile.id === form.profile_id),
  );

  return (
    <div className="space-y-4">
      <SettingsField
        label={t("settings:name")}
        labelProps={{ htmlFor: "name" }}
        error={nameFieldError}
      >
        <Input
          id="name"
          data-settings-dialog-autofocus="true"
          value={form.name}
          onBlur={onNameBlur}
          onChange={(event) => onNameChange(event.target.value)}
          placeholder={t("settings:utilityAgentNamePlaceholder")}
          disabled={agent?.builtin ?? false}
          className={settingsControlClassName()}
        />
      </SettingsField>
      <SettingsField
        label={t("settings:utilityAgentDescriptionLabel")}
        labelProps={{ htmlFor: "description" }}
      >
        <Input
          id="description"
          value={form.description}
          onChange={(event) => onDescriptionChange(event.target.value)}
          placeholder={t("settings:utilityAgentDescriptionPlaceholder")}
          className={settingsControlClassName()}
        />
      </SettingsField>
      <SettingsField label={t("settings:utilityAgentProfile")}>
        <UtilityAgentProfilePicker
          profiles={profiles}
          value={form.profile_id}
          onValueChange={onProfileChange}
          unavailableValue={unavailableProfile ? form.profile_id : undefined}
          testId="utility-profile-picker-custom"
          triggerClassName="w-full"
        />
        {unavailableProfile && (
          <p className="text-xs text-destructive">{t("settings:utilityProfileNeedsRepair")}</p>
        )}
      </SettingsField>
      <SettingsField label={t("settings:utilityAgentPromptTemplate")}>
        <SettingsPromptEditor
          value={form.prompt}
          onChange={onPromptChange}
          language="plaintext"
          height="200px"
          placeholders={placeholders}
          testId="utility-agent-prompt-editor"
          help={
            <p className="text-xs text-muted-foreground">
              <Trans
                i18nKey="settings:utilityAgentPromptHint"
                values={{ sigil: PROMPT_VARIABLE_SIGIL }}
              >
                Type <code>{PROMPT_VARIABLE_SIGIL}</code> to see available variables with
                autocomplete
              </Trans>
            </p>
          }
        />
      </SettingsField>
    </div>
  );
}
