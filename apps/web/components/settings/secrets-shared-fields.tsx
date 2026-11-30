"use client";

import { useTranslation } from "react-i18next";
import { Label } from "@kandev/ui/label";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import type { SecretOwnerKind, SharedSecretUsePolicy } from "@/lib/types/http-secrets";

type SecretsOwnershipFieldsProps = {
  ownerKind: SecretOwnerKind;
  usePolicy: SharedSecretUsePolicy;
  canCreateShared: boolean;
  editing: boolean;
  editingShared: boolean;
  disabled?: boolean;
  onOwnerKindChange: (ownerKind: SecretOwnerKind) => void;
  onUsePolicyChange: (policy: SharedSecretUsePolicy) => void;
};

/** Renders secret ownership and the Shared secret use policy. */
export function SecretsOwnershipFields({
  ownerKind,
  usePolicy,
  canCreateShared,
  editing,
  editingShared,
  disabled,
  onOwnerKindChange,
  onUsePolicyChange,
}: SecretsOwnershipFieldsProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3">
      {!editing && canCreateShared && (
        <fieldset className="space-y-2" disabled={disabled}>
          <legend className="text-xs font-medium text-muted-foreground">
            {t("settings:secretOwnership")}
          </legend>
          <RadioGroup
            value={ownerKind}
            onValueChange={(value) => onOwnerKindChange(value as SecretOwnerKind)}
            className="flex flex-wrap gap-4"
            data-testid="secret-ownership"
          >
            <div className="flex min-h-11 items-center gap-2 [@media(any-pointer:coarse)]:min-h-12">
              <RadioGroupItem value="user" id="secret-owner-user" />
              <Label htmlFor="secret-owner-user" className="flex min-h-11 items-center">
                {t("settings:secretOwnerPersonal")}
              </Label>
            </div>
            <div className="flex min-h-11 items-center gap-2 [@media(any-pointer:coarse)]:min-h-12">
              <RadioGroupItem value="workspace" id="secret-owner-workspace" />
              <Label htmlFor="secret-owner-workspace" className="flex min-h-11 items-center">
                {t("settings:secretOwnerShared")}
              </Label>
            </div>
          </RadioGroup>
        </fieldset>
      )}
      {(editingShared || ownerKind === "workspace") && (
        <fieldset className="space-y-2" disabled={disabled}>
          <legend className="text-xs font-medium text-muted-foreground">
            {t("settings:sharedSecretUsePolicy")}
          </legend>
          <RadioGroup
            value={usePolicy}
            onValueChange={(value) => onUsePolicyChange(value as SharedSecretUsePolicy)}
            className="space-y-2"
            data-testid="secret-use-policy"
          >
            <div className="flex min-h-11 items-center gap-2 [@media(any-pointer:coarse)]:min-h-12">
              <RadioGroupItem value="owner" id="secret-policy-owner" />
              <Label htmlFor="secret-policy-owner" className="flex min-h-11 items-center">
                {t("settings:sharedSecretOwnerOnly")}
              </Label>
            </div>
            <div className="flex min-h-11 items-center gap-2 [@media(any-pointer:coarse)]:min-h-12">
              <RadioGroupItem value="collaborators" id="secret-policy-collaborators" />
              <Label htmlFor="secret-policy-collaborators" className="flex min-h-11 items-center">
                {t("settings:sharedSecretOwnerAndCollaborators")}
              </Label>
            </div>
          </RadioGroup>
        </fieldset>
      )}
    </div>
  );
}
