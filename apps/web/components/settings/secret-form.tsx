"use client";

import type { Ref } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import type { SecretOwnerKind, SharedSecretUsePolicy } from "@/lib/types/http-secrets";
import { SecretsOwnershipFields } from "./secrets-shared-fields";

export type SecretFormState = {
  name: string;
  value: string;
  ownerKind: SecretOwnerKind;
  usePolicy: SharedSecretUsePolicy;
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
    (formState.ownerKind !== baseline?.ownerKind || formState.usePolicy !== baseline?.usePolicy)
  );
}

type SecretFormProps = {
  title: string;
  formState: SecretFormState;
  onFormChange: (patch: Partial<SecretFormState>) => void;
  onSubmit: () => void;
  onCancel: () => void;
  isValid: boolean;
  isBusy: boolean;
  submitLabel: string;
  showSubmit?: boolean;
  baselineState?: SecretFormState;
  canCreateShared?: boolean;
  editing?: boolean;
  editingShared?: boolean;
  shareTriggerRef?: Ref<HTMLButtonElement>;
  onUsePolicyChange?: (policy: SharedSecretUsePolicy) => void;
};

/** Renders the secret name/value form with submit and cancel actions. */
export function SecretForm({
  title,
  formState,
  onFormChange,
  onSubmit,
  onCancel,
  isValid,
  isBusy,
  submitLabel,
  showSubmit = true,
  baselineState,
  canCreateShared = false,
  editing = false,
  editingShared = false,
  shareTriggerRef,
  onUsePolicyChange,
}: SecretFormProps) {
  const { t } = useTranslation();
  const nameIsDirty = Boolean(baselineState) && formState.name.trim() !== baselineState?.name;
  const valueIsDirty = Boolean(baselineState) && formState.value !== baselineState?.value;
  const ownerKindChange = (ownerKind: SecretOwnerKind) => onFormChange(ownershipPatch(ownerKind));
  return (
    <div
      className="rounded-lg border border-border/70 bg-background p-4 space-y-3"
      data-settings-dirty={
        nameIsDirty || valueIsDirty || ownershipIsDirty(formState, baselineState)
      }
    >
      <div className="text-sm font-medium text-foreground">{title}</div>
      <div className="space-y-2">
        <Input
          value={formState.name}
          onChange={(e) => onFormChange({ name: e.target.value })}
          aria-label={t("settings:name")}
          placeholder={t("settings:nameEGOpenaiProductionKey")}
          disabled={isBusy}
          data-settings-dirty={nameIsDirty}
        />
        <Textarea
          value={formState.value}
          onChange={(e) => onFormChange({ value: e.target.value })}
          aria-label={t("settings:secretValue")}
          placeholder={t("settings:secretValue")}
          rows={2}
          className="resize-y font-mono text-sm"
          disabled={isBusy}
          data-settings-dirty={valueIsDirty}
        />
      </div>
      <SecretsOwnershipFields
        ownerKind={formState.ownerKind}
        usePolicy={formState.usePolicy}
        canCreateShared={canCreateShared}
        editing={editing}
        editingShared={editingShared}
        shareTriggerRef={shareTriggerRef}
        disabled={isBusy}
        onOwnerKindChange={ownerKindChange}
        onUsePolicyChange={onUsePolicyChange ?? ((policy) => onFormChange({ usePolicy: policy }))}
      />
      <div className="flex items-center gap-2">
        {showSubmit && (
          <Button onClick={onSubmit} disabled={!isValid || isBusy} className="cursor-pointer">
            {submitLabel}
          </Button>
        )}
        <Button variant="ghost" onClick={onCancel} disabled={isBusy} className="cursor-pointer">
          {t("settings:cancel")}
        </Button>
      </div>
    </div>
  );
}
