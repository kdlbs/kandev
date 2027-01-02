"use client";

import { SettingsFieldError } from "@/components/settings/settings-error";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { SettingsNativeSelect } from "@/components/settings/settings-native-select";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { Input } from "@kandev/ui/input";
import { SettingsField } from "@/components/settings/settings-typography";
import type { OrgUnit } from "@/lib/api/domains/org-units-api";
import type { SsoRoleRule } from "@/lib/api/domains/auth-api";
import { SSO_UNIT_ROLES } from "./sso-policy-utils";
import { generateUUID } from "@/lib/utils";

type Props = {
  initial: SsoRoleRule | null;
  units: OrgUnit[];
  fullPage: boolean;
  onDone: (rule: SsoRoleRule) => void;
  onCancel: () => void;
};

function roleLabel(role: string, t: (key: string) => string): string {
  switch (role) {
    case "viewer":
      return t("workspaces:teamAccess.roleViewer");
    case "collaborator":
      return t("workspaces:teamAccess.roleCollaborator");
    case "maintainer":
      return t("workspaces:teamAccess.roleMaintainer");
    default:
      return role;
  }
}

export function SsoRuleEditor({ initial, units, fullPage, onDone, onCancel }: Props) {
  const { t } = useTranslation();
  const [group, setGroup] = useState(initial?.group ?? "");
  const [unitId, setUnitId] = useState(initial?.unit_id ?? "");
  const [role, setRole] = useState(initial?.role ?? "maintainer");
  const [error, setError] = useState<string | null>(null);
  const groupRef = useRef<HTMLInputElement>(null);
  const unitRef = useRef<HTMLSelectElement>(null);

  useEffect(() => {
    if (!fullPage) groupRef.current?.focus();
  }, [fullPage]);

  const submit = () => {
    if (!group.trim()) {
      setError(t("settings:ssoErrorRuleGroupRequired"));
      groupRef.current?.focus();
      return;
    }
    if (!unitId) {
      setError(t("settings:ssoErrorRuleUnitRequired"));
      unitRef.current?.focus();
      return;
    }
    setError(null);
    onDone({ id: initial?.id ?? generateUUID(), group: group.trim(), unit_id: unitId, role });
  };

  if (fullPage) {
    return (
      <SsoRuleDialog
        group={group}
        unitId={unitId}
        role={role}
        units={units}
        error={error}
        groupRef={groupRef}
        unitRef={unitRef}
        setGroup={setGroup}
        setUnitId={setUnitId}
        setRole={setRole}
        submit={submit}
        onCancel={onCancel}
      />
    );
  }
  return (
    <section
      data-testid="sso-rule-editor"
      aria-label={t("settings:ssoEditRule")}
      className="flex flex-col gap-4 rounded-md border border-border p-4"
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.stopPropagation();
          onCancel();
        }
      }}
    >
      <h2 className="text-base font-semibold">{t("settings:ssoEditRule")}</h2>
      <RuleEditorFields
        group={group}
        unitId={unitId}
        role={role}
        units={units}
        error={error}
        fullPage={false}
        groupRef={groupRef}
        unitRef={unitRef}
        setGroup={setGroup}
        setUnitId={setUnitId}
        setRole={setRole}
      />
      <div className="flex flex-wrap justify-end gap-2">
        <Button onClick={submit} data-testid="sso-rule-done">
          {t("settings:ssoDone")}
        </Button>
        <Button variant="ghost" onClick={onCancel} data-testid="sso-rule-cancel">
          {t("common:cancel")}
        </Button>
      </div>
    </section>
  );
}

function SsoRuleDialog({
  group,
  unitId,
  role,
  units,
  error,
  groupRef,
  unitRef,
  setGroup,
  setUnitId,
  setRole,
  submit,
  onCancel,
}: {
  group: string;
  unitId: string;
  role: string;
  units: OrgUnit[];
  error: string | null;
  groupRef: React.RefObject<HTMLInputElement | null>;
  unitRef: React.RefObject<HTMLSelectElement | null>;
  setGroup: (value: string) => void;
  setUnitId: (value: string) => void;
  setRole: (value: string) => void;
  submit: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open
      onOpenChange={(open) => {
        if (!open) onCancel();
      }}
      title={t("settings:ssoEditRule")}
      contentTestId="sso-rule-editor"
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            onClick={onCancel}
            data-testid="sso-rule-cancel"
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            className={settingsActionClassName("cursor-pointer")}
            onClick={submit}
            data-testid="sso-rule-done"
          >
            {t("settings:ssoDone")}
          </Button>
        </>
      }
    >
      <RuleEditorFields
        group={group}
        unitId={unitId}
        role={role}
        units={units}
        error={error}
        fullPage={false}
        groupRef={groupRef}
        unitRef={unitRef}
        setGroup={setGroup}
        setUnitId={setUnitId}
        setRole={setRole}
      />
    </SettingsDialog>
  );
}

function RuleEditorFields({
  group,
  unitId,
  role,
  units,
  error,
  fullPage,
  groupRef,
  unitRef,
  setGroup,
  setUnitId,
  setRole,
}: {
  group: string;
  unitId: string;
  role: string;
  units: OrgUnit[];
  error: string | null;
  fullPage: boolean;
  groupRef: React.RefObject<HTMLInputElement | null>;
  unitRef: React.RefObject<HTMLSelectElement | null>;
  setGroup: (value: string) => void;
  setUnitId: (value: string) => void;
  setRole: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className={
        fullPage ? "min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-4" : "flex flex-col gap-3"
      }
    >
      <SettingsField
        label={t("settings:ssoExactGroupId")}
        error={error}
        labelProps={{ htmlFor: "sso-rule-group" }}
      >
        <Input
          ref={groupRef}
          id="sso-rule-group"
          data-testid="sso-rule-group"
          value={group}
          onChange={(event) => setGroup(event.target.value)}
        />
      </SettingsField>
      <SettingsField label={t("settings:ssoUnit")} labelProps={{ htmlFor: "sso-rule-unit" }}>
        <SettingsNativeSelect
          ref={unitRef}
          id="sso-rule-unit"
          data-testid="sso-rule-unit"
          value={unitId}
          onChange={(event) => setUnitId(event.target.value)}
        >
          <option value="">{t("settings:ssoChooseUnit")}</option>
          {units.map((unit) => (
            <option key={unit.id} value={unit.id}>
              {unit.name}
            </option>
          ))}
        </SettingsNativeSelect>
      </SettingsField>
      <SettingsField label={t("settings:ssoRole")} labelProps={{ htmlFor: "sso-rule-role" }}>
        <SettingsNativeSelect
          id="sso-rule-role"
          data-testid="sso-rule-role"
          value={role}
          onChange={(event) => setRole(event.target.value)}
        >
          {SSO_UNIT_ROLES.map((value) => (
            <option key={value} value={value}>
              {roleLabel(value, t)}
            </option>
          ))}
        </SettingsNativeSelect>
      </SettingsField>
      {error && (
        <SettingsFieldError role="alert" aria-live="assertive">
          {error}
        </SettingsFieldError>
      )}
    </div>
  );
}
