"use client";

import type { Ref } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import type {
  SecretOwnerKind,
  OrgSecretAccessPolicy,
  SharedSecretUsePolicy,
} from "@/lib/types/http-secrets";
import { SettingsRow } from "./settings-group";
import { OrgSecretFields, OrgOwnershipChoice } from "./secrets-org-fields";
import { SecretsOwnershipFields } from "./secrets-shared-fields";

export type SecretFormState = {
  name: string;
  value: string;
  ownerKind: SecretOwnerKind;
  usePolicy: SharedSecretUsePolicy;
  accessPolicy?: OrgSecretAccessPolicy;
  allowedWorkspaceIds?: string[];
};

export const defaultFormState: SecretFormState = {
  name: "",
  value: "",
  ownerKind: "user",
  usePolicy: "owner",
};

/** Returns the form patch for an ownership change; Personal resets the policy. */
function ownershipPatch(ownerKind: SecretOwnerKind): Partial<SecretFormState> {
  if (ownerKind === "user") return { ownerKind, usePolicy: "owner" };
  return { ownerKind };
}

/** Reports whether ownership or use policy differs from the baseline draft. */
function ownershipIsDirty(formState: SecretFormState, baseline?: SecretFormState) {
  return (
    Boolean(baseline) &&
    (formState.ownerKind !== baseline?.ownerKind ||
      formState.usePolicy !== baseline?.usePolicy ||
      formState.accessPolicy !== baseline?.accessPolicy ||
      JSON.stringify(formState.allowedWorkspaceIds) !==
        JSON.stringify(baseline?.allowedWorkspaceIds))
  );
}

function secretDirtyFields(state: SecretFormState, baseline?: SecretFormState) {
  return {
    nameIsDirty: Boolean(baseline) && state.name.trim() !== baseline?.name,
    valueIsDirty: Boolean(baseline) && state.value !== baseline?.value,
  };
}

type SecretFormProps = {
  title: string;
  formState: SecretFormState;
  onFormChange: (patch: Partial<SecretFormState>) => void;
  onSubmit: () => void;
  onCancel: () => void;
  isValid: boolean;
  isBusy: boolean;
  canManage?: boolean;
  submitLabel: string;
  showSubmit?: boolean;
  baselineState?: SecretFormState;
  canCreateShared?: boolean;
  canCreatePersonal?: boolean;
  canCreateOrg?: boolean;
  editing?: boolean;
  editingShared?: boolean;
  shareTriggerRef?: Ref<HTMLButtonElement>;
  onUsePolicyChange?: (policy: SharedSecretUsePolicy) => void;
};

function SecretFormInputs({
  formState,
  onFormChange,
  baselineState,
  disabled,
}: Pick<SecretFormProps, "formState" | "onFormChange" | "baselineState"> & { disabled: boolean }) {
  const { t } = useTranslation();
  const { nameIsDirty, valueIsDirty } = secretDirtyFields(formState, baselineState);
  return (
    <div className="space-y-2">
      <SettingsRow
        controlWrapperClassName="w-full md:w-1/2"
        label={t("settings:name")}
        control={
          <Input
            value={formState.name}
            onChange={(e) => onFormChange({ name: e.target.value })}
            aria-label={t("settings:name")}
            placeholder={t("settings:nameEGOpenaiProductionKey")}
            disabled={disabled}
            data-settings-dirty={nameIsDirty}
          />
        }
      />
      <SettingsRow
        controlWrapperClassName="w-full md:w-1/2"
        label={t("settings:secretValue")}
        control={
          <Textarea
            value={formState.value}
            onChange={(e) => onFormChange({ value: e.target.value })}
            aria-label={t("settings:secretValue")}
            placeholder={t("settings:secretValue")}
            rows={2}
            className="resize-y font-mono text-sm"
            disabled={disabled}
            data-settings-dirty={valueIsDirty}
          />
        }
      />
    </div>
  );
}

function SecretFormActions({
  onSubmit,
  onCancel,
  isValid,
  isBusy,
  submitLabel,
  showSubmit,
  disabled,
}: Pick<
  SecretFormProps,
  "onSubmit" | "onCancel" | "isValid" | "isBusy" | "submitLabel" | "showSubmit"
> & { disabled: boolean }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-2">
      {showSubmit && (
        <Button onClick={onSubmit} disabled={!isValid || disabled} className="cursor-pointer">
          {submitLabel}
        </Button>
      )}
      <Button variant="ghost" onClick={onCancel} disabled={isBusy} className="cursor-pointer">
        {t("settings:cancel")}
      </Button>
    </div>
  );
}

/** Renders the secret name/value form with submit and cancel actions. */
export function SecretForm({
  title,
  formState,
  onFormChange,
  onSubmit,
  onCancel,
  isValid,
  isBusy,
  canManage = true,
  submitLabel,
  showSubmit = true,
  baselineState,
  canCreateShared = false,
  canCreatePersonal = true,
  canCreateOrg = false,
  editing = false,
  editingShared = false,
  shareTriggerRef,
  onUsePolicyChange,
}: SecretFormProps) {
  const mutationDisabled = isBusy || !canManage;
  const { nameIsDirty, valueIsDirty } = secretDirtyFields(formState, baselineState);
  const ownerKindChange = (ownerKind: SecretOwnerKind) => onFormChange(ownershipPatch(ownerKind));
  return (
    <div
      className="rounded-lg border border-border/70 bg-background p-4 space-y-3"
      data-settings-dirty={
        nameIsDirty || valueIsDirty || ownershipIsDirty(formState, baselineState)
      }
    >
      <div className="text-sm font-medium text-foreground">{title}</div>
      {canCreateOrg && !editing && (
        <OrgOwnershipChoice
          ownerKind={formState.ownerKind}
          onChange={onFormChange}
          disabled={mutationDisabled}
        />
      )}
      <SecretFormInputs
        formState={formState}
        onFormChange={onFormChange}
        baselineState={baselineState}
        disabled={mutationDisabled}
      />
      <OrgSecretFields
        formState={formState}
        onFormChange={onFormChange}
        canCreate={canCreateOrg}
        disabled={mutationDisabled}
      />
      <SecretsOwnershipFields
        ownerKind={formState.ownerKind}
        usePolicy={formState.usePolicy}
        canCreateShared={canCreateShared}
        canCreatePersonal={canCreatePersonal}
        editing={editing}
        editingShared={editingShared}
        shareTriggerRef={shareTriggerRef}
        disabled={mutationDisabled}
        onOwnerKindChange={ownerKindChange}
        onUsePolicyChange={onUsePolicyChange ?? ((policy) => onFormChange({ usePolicy: policy }))}
      />
      <SecretFormActions
        onSubmit={onSubmit}
        onCancel={onCancel}
        isValid={isValid}
        isBusy={isBusy}
        submitLabel={submitLabel}
        showSubmit={showSubmit}
        disabled={mutationDisabled}
      />
    </div>
  );
}
