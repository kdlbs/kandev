"use client";

import { useEffect, useMemo, useState } from "react";
import { ExecutorOwnerChoice } from "./executor-ownership";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { PluginExecutorProfileFields } from "@/components/settings/plugin-executor-profile-fields";
import {
  parseExecutorProfileSchema,
  serializeExecutorProfileValues,
  validateExecutorProfileValues,
} from "@/lib/plugins/executor-profile-schema";
import {
  localizedExecutorProviderMessage,
  executorProviderRetentionText,
  executorProviderUnavailableReason,
} from "@/lib/executor-provider-display";
import { createExecutorProfile } from "@/lib/api/domains/settings-api";
import type { ExecutorProfile, ExecutorProvider } from "@/lib/types/http";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsField } from "@/components/settings/settings-field";
import { SettingsOperationError } from "@/components/settings/settings-error";

type PluginExecutorProfileDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  executorId: string;
  provider: ExecutorProvider | undefined;
  onSaved?: (profile: ExecutorProfile) => void;
};

function ProfileCreationFields({
  provider,
  fields,
  supported,
  name,
  values,
  errors,
  onNameChange,
  onValueChange,
  owner,
  onOwnerChange,
}: {
  provider?: ExecutorProvider;
  fields: ReturnType<typeof parseExecutorProfileSchema>["fields"];
  supported: boolean;
  name: string;
  owner: string;
  onOwnerChange: (owner: string) => void;
  values: Record<string, string>;
  errors: ReturnType<typeof validateExecutorProfileValues>;
  onNameChange: (name: string) => void;
  onValueChange: (name: string, value: string) => void;
}) {
  const { t } = useTranslation();
  const unavailableReason = executorProviderUnavailableReason(provider, true, t);
  const retentionText = executorProviderRetentionText(provider, t);
  return (
    <>
      <div
        className="min-h-0 flex-1 space-y-5 overflow-y-auto px-1 py-2"
        data-testid="plugin-executor-profile-create-form"
      >
        <ExecutorOwnerChoice value={owner} onChange={onOwnerChange} creating baseline="" />
        {retentionText && <p className="text-sm text-muted-foreground">{retentionText}</p>}
        {unavailableReason && (
          <p
            role="status"
            className="rounded-md border border-amber-500/40 bg-amber-500/5 p-3 text-sm"
          >
            {unavailableReason}
          </p>
        )}
        {!supported && (
          <p role="alert" className="text-sm text-destructive">
            {t("executors:providerSchemaUnsupported")}
          </p>
        )}
        <SettingsField
          label={t("executors:name")}
          labelProps={{ htmlFor: "plugin-executor-profile-name" }}
          error={!name.trim() ? t("executors:providerProfileNameRequired") : undefined}
        >
          <Input
            id="plugin-executor-profile-name"
            value={name}
            disabled={!supported || Boolean(unavailableReason)}
            className={settingsControlClassName("w-full")}
            onChange={(event) => onNameChange(event.target.value)}
          />
        </SettingsField>
        {supported && (
          <PluginExecutorProfileFields
            fields={fields}
            provider={provider}
            values={values}
            errors={errors}
            disabled={Boolean(unavailableReason)}
            onValueChange={onValueChange}
          />
        )}
      </div>
    </>
  );
}

function usePluginProfileCreation({
  open,
  provider,
  executorId,
  onOpenChange,
  onSaved,
  t,
}: {
  open: boolean;
  provider: ExecutorProvider | undefined;
  executorId: string;
  onOpenChange: (open: boolean) => void;
  onSaved?: (profile: ExecutorProfile) => void;
  t: (key: string) => string;
}) {
  const schemaKey = JSON.stringify(provider?.profile_schema ?? null);
  const profileSchema = useMemo(
    () => JSON.parse(schemaKey) as Record<string, unknown> | null,
    [schemaKey],
  );
  const parsed = useMemo(
    () => parseExecutorProfileSchema(profileSchema ?? undefined),
    [profileSchema],
  );
  const [name, setName] = useState("");
  const [owner, setOwner] = useState("");
  const [values, setValues] = useState<Record<string, string>>({});
  const [fieldErrors, setFieldErrors] = useState<ReturnType<typeof validateExecutorProfileValues>>(
    {},
  );
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const validationErrors = validateExecutorProfileValues(parsed.fields, values);
  const unavailableReason = executorProviderUnavailableReason(provider, true, t);
  const canSave = Boolean(name.trim()) && parsed.supported && !unavailableReason && !saving;

  useEffect(() => {
    if (!open) return;
    setName("");
    setOwner("");
    setValues(Object.fromEntries(parsed.fields.map((field) => [field.name, ""])));
    setFieldErrors({});
    setError(null);
  }, [open, parsed.fields]);

  const handleSave = async () => {
    setFieldErrors(validationErrors);
    if (!canSave || Object.keys(validationErrors).length > 0) return;
    setSaving(true);
    setError(null);
    try {
      const profile = await createExecutorProfile(executorId, {
        name: name.trim(),
        ...(owner ? { owner_user_id: owner } : {}),
        config: serializeExecutorProfileValues(parsed.fields, values),
      });
      onOpenChange(false);
      onSaved?.(profile);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : t("executors:failedToCreateProfile"));
    } finally {
      setSaving(false);
    }
  };
  return {
    parsed,
    name,
    setName,
    owner,
    setOwner,
    values,
    setValues,
    fieldErrors,
    setFieldErrors,
    error,
    saving,
    canSave,
    handleSave,
  };
}

export function PluginExecutorProfileDialog({
  open,
  onOpenChange,
  executorId,
  provider,
  onSaved,
}: PluginExecutorProfileDialogProps) {
  const { t } = useTranslation();
  const state = usePluginProfileCreation({ open, provider, executorId, onOpenChange, onSaved, t });
  const {
    parsed,
    name,
    setName,
    owner,
    setOwner,
    values,
    fieldErrors,
    error,
    saving,
    canSave,
    handleSave,
  } = state;

  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("executors:newProfile")}
      description={localizedExecutorProviderMessage(
        provider,
        "description",
        provider?.description ?? t("executors:providerUnavailable"),
        t,
      )}
      size="wide"
      error={
        error && (
          <SettingsOperationError title={t("executors:failedToCreateProfile")} cause={error} />
        )
      }
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            onClick={() => void handleSave()}
            disabled={!canSave}
            className={settingsActionClassName("cursor-pointer")}
          >
            {saving ? t("executors:creating") : t("executors:createProfile")}
          </Button>
        </>
      }
    >
      <ProfileCreationFields
        owner={owner}
        onOwnerChange={setOwner}
        provider={provider}
        fields={parsed.fields}
        supported={parsed.supported}
        name={name}
        values={values}
        errors={fieldErrors}
        onNameChange={setName}
        onValueChange={(field, value) => {
          state.setValues((current) => ({ ...current, [field]: value }));
          state.setFieldErrors((current) => {
            const next = { ...current };
            delete next[field];
            return next;
          });
        }}
      />
    </SettingsDialog>
  );
}
