"use client";

import type { ReactNode } from "react";
import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { IconPencil, IconPlus, IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  SettingsErrorText,
  SettingsField,
  SettingsFieldDescription,
} from "@/components/settings/settings-typography";
import type { SsoBinding, SsoRoleRule } from "@/lib/api/domains/auth-api";
import type { OrgUnit } from "@/lib/api/domains/org-units-api";
import { SsoRuleEditor } from "./sso-rule-editor";
import type { SsoPolicyDraft, SsoPolicyDraftErrors } from "./sso-policy-utils";

export function GroupDelta({ label, groups }: { label: string; groups: string[] }) {
  return (
    <div className="flex flex-wrap items-baseline gap-1.5 text-xs">
      <span className="font-medium">{label}:</span>
      {groups.map((group) => (
        <code key={group} className="max-w-full break-all rounded bg-muted px-1.5 py-0.5 font-mono">
          {group}
        </code>
      ))}
    </div>
  );
}

export function PolicyConflictPanel({
  binding,
  onKeep,
  onDiscard,
}: {
  binding: SsoBinding;
  onKeep: () => void;
  onDiscard: () => void;
}) {
  const { t } = useTranslation();
  return (
    <section
      data-testid="sso-policy-conflict"
      role="alert"
      className="flex flex-col gap-3 rounded-md border border-destructive p-4"
    >
      <p className="text-sm font-medium">{t("settings:ssoConflictTitle")}</p>
      <SettingsFieldDescription>{t("settings:ssoConflictDescription")}</SettingsFieldDescription>
      <p className="break-all text-xs text-muted-foreground">
        {t("settings:ssoConflictRevision", { revision: binding.revision })}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          className="min-h-11 cursor-pointer"
          onClick={onKeep}
          data-testid="sso-conflict-keep"
        >
          {t("settings:ssoConflictKeepEdits")}
        </Button>
        <Button
          variant="outline"
          className="min-h-11 cursor-pointer"
          onClick={onDiscard}
          data-testid="sso-conflict-discard"
        >
          {t("settings:ssoConflictDiscardEdits")}
        </Button>
      </div>
    </section>
  );
}

type FieldsProps = {
  draft: SsoPolicyDraft;
  errors: SsoPolicyDraftErrors;
  onChange: <K extends keyof SsoPolicyDraft>(key: K, value: SsoPolicyDraft[K]) => void;
  enabled: boolean;
  onEnabledChange: (enabled: boolean) => void;
  busy: boolean;
  rules: {
    units: OrgUnit[];
    editing: { open: boolean; rule: SsoRoleRule | null };
    isMobile: boolean;
    onOpen: (rule: SsoRoleRule | null, trigger: HTMLButtonElement | null) => void;
    onDone: (rule: SsoRoleRule) => void;
    onCancel: () => void;
    onRemove: (id: string) => void;
  };
};

export function PolicyFieldsPanel({
  draft,
  errors,
  onChange,
  enabled,
  onEnabledChange,
  busy,
  rules,
}: FieldsProps) {
  const { t } = useTranslation();
  const admissionError = errors.admissionGroups;
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <SettingsField
        label={t("settings:ssoAdmissionDomains")}
        helper={t("settings:ssoAdmissionDomainsHelp")}
        labelProps={{ htmlFor: "sso-admission-domains" }}
      >
        <Textarea
          id="sso-admission-domains"
          data-testid="sso-admission-domains"
          className="min-h-16 text-sm"
          value={draft.admissionDomainsText}
          onChange={(event) => onChange("admissionDomainsText", event.target.value)}
          aria-invalid={Boolean(admissionError)}
          placeholder={t("settings:ssoCommaSeparatedPlaceholder")}
        />
      </SettingsField>
      <SettingsField
        label={t("settings:ssoAdmissionGroups")}
        helper={t("settings:ssoAdmissionGroupsHelp")}
        error={admissionError}
        labelProps={{ htmlFor: "sso-admission-groups" }}
      >
        <Textarea
          id="sso-admission-groups"
          data-testid="sso-admission-groups"
          className="min-h-16 text-sm"
          value={draft.admissionGroupsText}
          onChange={(event) => onChange("admissionGroupsText", event.target.value)}
          aria-invalid={Boolean(admissionError)}
          placeholder={t("settings:ssoCommaSeparatedPlaceholder")}
        />
      </SettingsField>
      <SettingsField
        label={t("settings:ssoAdminGroups")}
        helper={t("settings:ssoAdminGroupsHelp")}
        error={errors.adminGroups}
        labelProps={{ htmlFor: "sso-admin-groups" }}
      >
        <Input
          id="sso-admin-groups"
          data-testid="sso-admin-groups"
          className="min-h-11"
          aria-invalid={Boolean(errors.adminGroups)}
          value={draft.adminGroupsText}
          onChange={(event) => onChange("adminGroupsText", event.target.value)}
          placeholder={t("settings:ssoCommaSeparatedPlaceholder")}
        />
      </SettingsField>
      <PolicyRulesSection draft={draft} rules={rules} />
      {errors.unitRules && <SettingsErrorText>{errors.unitRules}</SettingsErrorText>}
      <label className="flex min-h-11 cursor-pointer items-center gap-2 text-sm">
        <input
          type="checkbox"
          className="size-5 cursor-pointer"
          checked={enabled}
          onChange={(event) => onEnabledChange(event.target.checked)}
          data-testid="sso-policy-enabled"
          disabled={busy}
        />
        {t("settings:ssoEnabledLabel")}
      </label>
      <SettingsFieldDescription>{t("settings:ssoEnabledHelp")}</SettingsFieldDescription>
      {errors.policy && <SettingsErrorText>{errors.policy}</SettingsErrorText>}
      {rules.editing.open && (
        <SsoRuleEditor
          initial={rules.editing.rule}
          units={rules.units}
          fullPage={rules.isMobile}
          onDone={rules.onDone}
          onCancel={rules.onCancel}
        />
      )}
    </div>
  );
}

function PolicyRulesSection({
  draft,
  rules,
}: {
  draft: SsoPolicyDraft;
  rules: FieldsProps["rules"];
}) {
  const { t } = useTranslation();
  const addRef = useRef<HTMLButtonElement>(null);
  return (
    <section aria-label={t("settings:ssoUnitMappings")} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-medium">
          {t("settings:ssoUnitMappings")} ({draft.unitRules.length})
        </h3>
        <Button
          ref={addRef}
          variant="outline"
          className="min-h-11 cursor-pointer"
          onClick={(event) => rules.onOpen(null, event.currentTarget)}
          data-testid="sso-rule-add"
        >
          <IconPlus className="size-4" aria-hidden />
          {t("settings:ssoAddRule")}
        </Button>
      </div>
      {draft.unitRules.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("settings:ssoNoUnitRules")}</p>
      )}
      <ul id="sso-rule-list" tabIndex={-1} className="flex flex-col gap-2">
        {draft.unitRules.map((rule) => (
          <RuleRow
            key={rule.id || rule.group}
            rule={rule}
            units={rules.units}
            onEdit={(button) => rules.onOpen(rule, button)}
            onRemove={() => rules.onRemove(rule.id ?? "")}
          />
        ))}
      </ul>
    </section>
  );
}

const ROLE_KEYS: Record<string, string> = {
  viewer: "settings:ssoRoleViewer",
  collaborator: "settings:ssoRoleCollaborator",
  maintainer: "settings:ssoRoleMaintainer",
};

function RuleRow({
  rule,
  units,
  onEdit,
  onRemove,
}: {
  rule: SsoRoleRule;
  units: OrgUnit[];
  onEdit: (trigger: HTMLButtonElement) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const unit = units.find((candidate) => candidate.id === rule.unit_id)?.name ?? rule.unit_id;
  return (
    <li
      data-testid="sso-unit-rule-row"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border px-3 py-2"
    >
      <div className="min-w-0">
        <code className="break-all text-sm font-medium">{rule.group}</code>
        <p className="break-all text-xs text-muted-foreground">
          {unit} · {t(ROLE_KEYS[rule.role] ?? "settings:ssoRoleViewer")}
        </p>
      </div>
      <div className="flex flex-wrap gap-1">
        <Button
          variant="ghost"
          size="icon"
          className="size-11 cursor-pointer"
          aria-label={t("settings:ssoEditRule")}
          onClick={(event) => onEdit(event.currentTarget)}
          data-testid="sso-rule-edit"
        >
          <IconPencil className="size-4" aria-hidden />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="size-11 cursor-pointer"
          aria-label={t("settings:ssoRemoveRule")}
          onClick={onRemove}
          data-testid="sso-rule-remove"
        >
          <IconTrash className="size-4" aria-hidden />
        </Button>
      </div>
    </li>
  );
}

export function PolicyPreviewPanel({
  hasGroupChanges,
  changes,
  isLive,
  requiredGroups,
}: {
  hasGroupChanges: boolean;
  changes: { added: string[]; removed: string[] };
  isLive: boolean;
  requiredGroups: string[];
}) {
  const { t } = useTranslation();
  return (
    <section
      data-testid="sso-change-preview"
      aria-label={t("settings:ssoChangePreview")}
      className="flex flex-col gap-2 rounded-md border border-border p-4"
    >
      <h3 className="text-sm font-medium">{t("settings:ssoChangePreview")}</h3>
      {hasGroupChanges ? (
        <>
          {changes.added.length > 0 && (
            <GroupDelta label={t("settings:ssoGroupsAdded")} groups={changes.added} />
          )}
          {changes.removed.length > 0 && (
            <GroupDelta label={t("settings:ssoGroupsRemoved")} groups={changes.removed} />
          )}
          {isLive && (
            <p className="text-sm text-destructive" data-testid="settings:sso-live-warning">
              {t("settings:ssoChangedSetWarning")}
            </p>
          )}
        </>
      ) : (
        <p className="text-sm text-muted-foreground">
          {isLive ? t("settings:ssoSameSetLiveWarning") : t("settings:ssoNoGroupChanges")}
        </p>
      )}
      <p className="break-all text-xs text-muted-foreground">
        {t("settings:ssoRequiredGroupsLabel")}:{" "}
        <code className="font-mono">
          {requiredGroups.length ? requiredGroups.join(", ") : t("settings:ssoNoRequiredGroups")}
        </code>
      </p>
    </section>
  );
}

export function PolicyActionsPanel({
  busy,
  hasGroupChanges,
  isLive,
  password,
  passwordError,
  error,
  status,
  onPassword,
  onSave,
}: {
  busy: boolean;
  hasGroupChanges: boolean;
  isLive: boolean;
  password: string;
  passwordError?: string;
  error: string | null;
  status: string | null;
  onPassword: (value: string) => void;
  onSave: () => void;
}) {
  const { t } = useTranslation();
  const passwordRef = useRef<HTMLInputElement>(null);
  let label = t("settings:ssoSaveDraft");
  if (hasGroupChanges && isLive) label = t("settings:ssoSaveAndSuspend");
  else if (isLive) label = t("settings:ssoSaveLive");
  return (
    <>
      <SettingsField
        label={t("settings:ssoConfirmPassword")}
        helper={t("settings:ssoConfirmPasswordHelp")}
        error={passwordError}
        labelProps={{ htmlFor: "sso-policy-password" }}
      >
        <Input
          ref={passwordRef}
          id="sso-policy-password"
          type="password"
          autoComplete="current-password"
          className="min-h-11"
          value={password}
          onChange={(event) => onPassword(event.target.value)}
          data-testid="sso-policy-password"
        />
      </SettingsField>
      {error && (
        <SettingsErrorText role="alert" data-testid="sso-policy-error">
          {error}
        </SettingsErrorText>
      )}
      {status && (
        <p role="status" className="text-sm text-muted-foreground" data-testid="sso-policy-saved">
          {status}
        </p>
      )}
      <Button
        className="min-h-11 cursor-pointer"
        disabled={busy}
        onClick={onSave}
        data-testid="sso-policy-save"
      >
        {label}
      </Button>
    </>
  );
}

export function PolicyConfirmDialog({
  open,
  busy,
  hasGroupChanges,
  changes,
  onCancel,
  onConfirm,
}: {
  open: boolean;
  busy: boolean;
  hasGroupChanges: boolean;
  changes: { added: string[]; removed: string[] };
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const description = hasGroupChanges
    ? t("settings:ssoConfirmPolicySuspend")
    : t("settings:ssoConfirmPolicySameSet");
  return (
    <DialogShell
      open={open}
      title={t("settings:ssoConfirmPolicyTitle")}
      description={description}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) onCancel();
      }}
    >
      {hasGroupChanges && (
        <div className="flex flex-col gap-1 text-sm">
          {changes.added.length > 0 && (
            <GroupDelta label={t("settings:ssoGroupsAdded")} groups={changes.added} />
          )}
          {changes.removed.length > 0 && (
            <GroupDelta label={t("settings:ssoGroupsRemoved")} groups={changes.removed} />
          )}
        </div>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className="min-h-11 cursor-pointer" onClick={onCancel}>
          {t("common:cancel")}
        </Button>
        <Button
          className="min-h-11 cursor-pointer"
          disabled={busy}
          onClick={onConfirm}
          data-testid="sso-policy-save-confirm"
        >
          {hasGroupChanges ? t("settings:ssoSaveAndSuspend") : t("settings:ssoSaveLive")}
        </Button>
      </div>
    </DialogShell>
  );
}

function DialogShell({
  open,
  title,
  description,
  onOpenChange,
  children,
}: {
  open: boolean;
  title: string;
  description: string;
  onOpenChange: (open: boolean) => void;
  children: ReactNode;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent data-testid="sso-policy-confirm-dialog">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-3">{children}</div>
      </DialogContent>
    </Dialog>
  );
}
