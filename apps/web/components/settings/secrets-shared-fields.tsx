"use client";

import type { Ref } from "react";
import { useTranslation } from "react-i18next";
import { Label } from "@kandev/ui/label";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import type { SecretOwnerKind, SharedSecretUsePolicy } from "@/lib/types/http-secrets";

type SecretsOwnershipFieldsProps = {
  ownerKind: SecretOwnerKind;
  usePolicy: SharedSecretUsePolicy;
  canCreateShared: boolean;
  canCreatePersonal?: boolean;
  editing: boolean;
  editingShared: boolean;
  disabled?: boolean;
  onOwnerKindChange: (ownerKind: SecretOwnerKind) => void;
  onUsePolicyChange: (policy: SharedSecretUsePolicy) => void;
  shareTriggerRef?: Ref<HTMLButtonElement>;
};

function SecretChoice({
  id,
  value,
  label,
  radioRef,
}: {
  id: string;
  value: string;
  label: string;
  radioRef?: Ref<HTMLButtonElement>;
}) {
  return (
    <Label
      htmlFor={id}
      className="min-h-7 min-w-0 cursor-pointer font-normal max-md:min-h-[44px] [@media(any-pointer:coarse)]:min-h-[44px]"
    >
      <RadioGroupItem value={value} id={id} ref={radioRef} />
      {label}
    </Label>
  );
}

/** Renders secret ownership and the Shared secret use policy. */
export function SecretsOwnershipFields({
  ownerKind,
  usePolicy,
  canCreateShared,
  canCreatePersonal = true,
  editing,
  editingShared,
  disabled,
  onOwnerKindChange,
  onUsePolicyChange,
  shareTriggerRef,
}: SecretsOwnershipFieldsProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3">
      {!editing && canCreateShared && (
        <fieldset className="min-w-0" disabled={disabled}>
          <legend className="mb-1 text-xs font-medium text-muted-foreground">
            {t("settings:secretOwnership")}
          </legend>
          <RadioGroup
            value={ownerKind}
            onValueChange={(value) => onOwnerKindChange(value as SecretOwnerKind)}
            className="flex flex-wrap gap-x-4 gap-y-1"
            orientation="horizontal"
            data-testid="secret-ownership"
          >
            {canCreatePersonal && (
              <SecretChoice
                id="secret-owner-user"
                value="user"
                label={t("settings:secretOwnerPersonal")}
              />
            )}
            <SecretChoice
              id="secret-owner-workspace"
              value="workspace"
              label={t("settings:secretOwnerShared")}
            />
          </RadioGroup>
        </fieldset>
      )}
      {(editingShared || ownerKind === "workspace") && (
        <fieldset className="min-w-0" disabled={disabled}>
          <legend className="mb-1 text-xs font-medium text-muted-foreground">
            {t("settings:sharedSecretUsePolicy")}
          </legend>
          <RadioGroup
            value={usePolicy}
            onValueChange={(value) => onUsePolicyChange(value as SharedSecretUsePolicy)}
            className="gap-1"
            orientation="vertical"
            data-testid="secret-use-policy"
          >
            <SecretChoice
              id="secret-policy-owner"
              value="owner"
              label={t("settings:sharedSecretOwnerOnly")}
            />
            <SecretChoice
              id="secret-policy-collaborators"
              value="collaborators"
              label={t("settings:sharedSecretOwnerAndCollaborators")}
              radioRef={shareTriggerRef}
            />
          </RadioGroup>
        </fieldset>
      )}
    </div>
  );
}
