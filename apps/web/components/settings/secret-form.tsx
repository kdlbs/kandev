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
import { SettingsField } from "./settings-field";
import { settingsControlClassName } from "./settings-control";
import { OrgSecretFields, OrgOwnershipChoice } from "./secrets-org-fields";
import { SecretsOwnershipFields } from "./secrets-shared-fields";

const HALF_WIDTH = "w-full md:w-1/2";
const SECRET_TEXTAREA_CLASS = "resize-y font-mono text-sm";
const SECRET_NAME_KEY = "settings:name";
const SECRET_VALUE_KEY = "settings:secretValue";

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
  title?: string;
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
  framed?: boolean;
  showActions?: boolean;
  fieldLayout?: boolean;
  nameError?: string;
  valueError?: string;
};

type SecretInputsProps = Pick<
  SecretFormProps,
  "formState" | "onFormChange" | "baselineState" | "fieldLayout" | "nameError" | "valueError"
> & { disabled: boolean };

function SecretInputsFields({
  formState,
  onFormChange,
  baselineState,
  disabled,
  nameError,
  valueError,
}: SecretInputsProps) {
  const { t } = useTranslation();
  const { nameIsDirty, valueIsDirty } = secretDirtyFields(formState, baselineState);
  return (
    <div className="space-y-4">
      <SettingsField label={t(SECRET_NAME_KEY)} error={nameError}>
        <Input
          value={formState.name}
          onChange={(e) => onFormChange({ name: e.target.value })}
          aria-label={t(SECRET_NAME_KEY)}
          placeholder={t("settings:nameEGOpenaiProductionKey")}
          disabled={disabled}
          className={settingsControlClassName("w-full")}
          data-settings-dirty={nameIsDirty}
        />
      </SettingsField>
      <SettingsField label={t(SECRET_VALUE_KEY)} error={valueError}>
        <Textarea
          value={formState.value}
          onChange={(e) => onFormChange({ value: e.target.value })}
          aria-label={t(SECRET_VALUE_KEY)}
          placeholder={t(SECRET_VALUE_KEY)}
          rows={3}
          className="w-full resize-y font-mono text-sm"
          disabled={disabled}
          data-settings-dirty={valueIsDirty}
        />
      </SettingsField>
    </div>
  );
}

function SecretFormInputs(props: SecretInputsProps) {
  const { t } = useTranslation();
  const { formState, onFormChange, baselineState, disabled, fieldLayout } = props;
  if (fieldLayout) return <SecretInputsFields {...props} />;
  const { nameIsDirty, valueIsDirty } = secretDirtyFields(formState, baselineState);
  return (
    <div className="space-y-2">
      <SettingsRow
        controlWrapperClassName={HALF_WIDTH}
        label={t(SECRET_NAME_KEY)}
        control={
          <Input
            value={formState.name}
            onChange={(e) => onFormChange({ name: e.target.value })}
            aria-label={t(SECRET_NAME_KEY)}
            placeholder={t("settings:nameEGOpenaiProductionKey")}
            disabled={disabled}
            data-settings-dirty={nameIsDirty}
          />
        }
      />
      <SettingsRow
        controlWrapperClassName={HALF_WIDTH}
        label={t(SECRET_VALUE_KEY)}
        control={
          <Textarea
            value={formState.value}
            onChange={(e) => onFormChange({ value: e.target.value })}
            aria-label={t(SECRET_VALUE_KEY)}
            placeholder={t(SECRET_VALUE_KEY)}
            rows={2}
            className={SECRET_TEXTAREA_CLASS}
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

type DefaultedSecretFormKey =
  | "canManage"
  | "showSubmit"
  | "canCreateShared"
  | "canCreatePersonal"
  | "canCreateOrg"
  | "editing"
  | "editingShared"
  | "framed"
  | "showActions"
  | "fieldLayout";

type ResolvedSecretFormProps = Omit<SecretFormProps, DefaultedSecretFormKey> &
  Required<Pick<SecretFormProps, DefaultedSecretFormKey>>;

function resolveSecretFormProps(props: SecretFormProps): ResolvedSecretFormProps {
  return {
    ...props,
    canManage: props.canManage ?? true,
    showSubmit: props.showSubmit ?? true,
    canCreateShared: props.canCreateShared ?? false,
    canCreatePersonal: props.canCreatePersonal ?? true,
    canCreateOrg: props.canCreateOrg ?? false,
    editing: props.editing ?? false,
    editingShared: props.editingShared ?? false,
    framed: props.framed ?? true,
    showActions: props.showActions ?? true,
    fieldLayout: props.fieldLayout ?? false,
  };
}

function SecretFormOwnership({
  formState,
  onFormChange,
  onUsePolicyChange,
  canCreateOrg,
  canCreateShared,
  canCreatePersonal,
  editing,
  editingShared,
  shareTriggerRef,
  disabled,
}: Pick<SecretFormProps, "formState" | "onFormChange" | "onUsePolicyChange" | "shareTriggerRef"> & {
  canCreateOrg: boolean;
  canCreateShared: boolean;
  canCreatePersonal: boolean;
  editing: boolean;
  editingShared: boolean;
  disabled: boolean;
}) {
  const ownerKindChange = (ownerKind: SecretOwnerKind) => onFormChange(ownershipPatch(ownerKind));
  return (
    <>
      {canCreateOrg && !editing && (
        <OrgOwnershipChoice
          ownerKind={formState.ownerKind}
          onChange={onFormChange}
          disabled={disabled}
        />
      )}
      <OrgSecretFields
        formState={formState}
        onFormChange={onFormChange}
        canCreate={canCreateOrg}
        disabled={disabled}
      />
      <SecretsOwnershipFields
        ownerKind={formState.ownerKind}
        usePolicy={formState.usePolicy}
        canCreateShared={canCreateShared}
        canCreatePersonal={canCreatePersonal}
        editing={editing}
        editingShared={editingShared}
        shareTriggerRef={shareTriggerRef}
        disabled={disabled}
        onOwnerKindChange={ownerKindChange}
        onUsePolicyChange={onUsePolicyChange ?? ((policy) => onFormChange({ usePolicy: policy }))}
      />
    </>
  );
}

/** Renders the secret name/value form with submit and cancel actions. */
export function SecretForm(inputProps: SecretFormProps) {
  const {
    title,
    formState,
    onFormChange,
    onSubmit,
    onCancel,
    isValid,
    isBusy,
    canManage,
    submitLabel,
    showSubmit,
    baselineState,
    canCreateShared,
    canCreatePersonal,
    canCreateOrg,
    editing,
    editingShared,
    shareTriggerRef,
    onUsePolicyChange,
    framed,
    showActions,
    fieldLayout,
    nameError,
    valueError,
  } = resolveSecretFormProps(inputProps);
  const mutationDisabled = isBusy || !canManage;
  const { nameIsDirty, valueIsDirty } = secretDirtyFields(formState, baselineState);
  const dirty = nameIsDirty || valueIsDirty || ownershipIsDirty(formState, baselineState);
  return (
    <div
      className={
        framed ? "space-y-3 rounded-lg border border-border/70 bg-background p-4" : "space-y-4"
      }
      data-settings-dirty={dirty}
    >
      {title && <div className="text-sm font-medium text-foreground">{title}</div>}
      <SecretFormOwnership
        formState={formState}
        onFormChange={onFormChange}
        onUsePolicyChange={onUsePolicyChange}
        canCreateOrg={canCreateOrg}
        canCreateShared={canCreateShared}
        canCreatePersonal={canCreatePersonal}
        editing={editing}
        editingShared={editingShared}
        shareTriggerRef={shareTriggerRef}
        disabled={mutationDisabled}
      />
      <SecretFormInputs
        formState={formState}
        onFormChange={onFormChange}
        baselineState={baselineState}
        fieldLayout={fieldLayout}
        nameError={nameError}
        valueError={valueError}
        disabled={mutationDisabled}
      />
      {showActions && (
        <SecretFormActions
          onSubmit={onSubmit}
          onCancel={onCancel}
          isValid={isValid}
          isBusy={isBusy}
          submitLabel={submitLabel}
          showSubmit={showSubmit}
          disabled={mutationDisabled}
        />
      )}
    </div>
  );
}
