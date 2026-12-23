"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@kandev/ui/dialog";
import { Input } from "@kandev/ui/input";
import { SettingsField, SettingsErrorText } from "@/components/settings/settings-typography";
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

  const Heading = fullPage ? DialogTitle : "h2";
  return (
    <RuleEditorSurface fullPage={fullPage} onCancel={onCancel} groupRef={groupRef}>
      <div className="flex shrink-0 items-center gap-2 border-b border-border px-4 py-3">
        {fullPage && (
          <Button
            variant="ghost"
            className="min-h-11 cursor-pointer px-2"
            onClick={onCancel}
            data-testid="sso-rule-back"
          >
            {t("common:back")}
          </Button>
        )}
        <Heading className="text-base font-semibold">{t("settings:ssoEditRule")}</Heading>
      </div>
      <RuleEditorFields
        group={group}
        unitId={unitId}
        role={role}
        units={units}
        error={error}
        fullPage={fullPage}
        groupRef={groupRef}
        unitRef={unitRef}
        setGroup={setGroup}
        setUnitId={setUnitId}
        setRole={setRole}
      />
      <div
        className={
          fullPage
            ? "flex shrink-0 flex-wrap gap-2 border-t border-border px-4 pt-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))]"
            : "flex flex-wrap justify-end gap-2"
        }
      >
        <Button className="min-h-11 cursor-pointer" onClick={submit} data-testid="sso-rule-done">
          {t("settings:ssoDone")}
        </Button>
        <Button
          variant="ghost"
          className="min-h-11 cursor-pointer"
          onClick={onCancel}
          data-testid="sso-rule-cancel"
        >
          {t("common:cancel")}
        </Button>
      </div>
    </RuleEditorSurface>
  );
}

function RuleEditorSurface({
  fullPage,
  onCancel,
  groupRef,
  children,
}: Pick<Props, "fullPage" | "onCancel"> & {
  groupRef: React.RefObject<HTMLInputElement | null>;
  children: React.ReactNode;
}) {
  const { t } = useTranslation();
  if (fullPage) {
    return (
      <Dialog
        open
        onOpenChange={(open) => {
          if (!open) onCancel();
        }}
      >
        <DialogContent
          data-testid="sso-rule-editor"
          showCloseButton={false}
          enterConfirms={false}
          aria-describedby={undefined}
          className="flex h-dvh min-h-0 max-w-none flex-col gap-0 rounded-none border-0 bg-background p-0 sm:max-w-none"
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            groupRef.current?.focus();
          }}
          onCloseAutoFocus={(event) => event.preventDefault()}
        >
          {children}
        </DialogContent>
      </Dialog>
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
      {children}
    </section>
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
          className="min-h-11"
          value={group}
          onChange={(event) => setGroup(event.target.value)}
        />
      </SettingsField>
      <SettingsField label={t("settings:ssoUnit")} labelProps={{ htmlFor: "sso-rule-unit" }}>
        <select
          ref={unitRef}
          id="sso-rule-unit"
          data-testid="sso-rule-unit"
          className="min-h-11 w-full rounded-md border border-input bg-background px-3 text-sm"
          value={unitId}
          onChange={(event) => setUnitId(event.target.value)}
        >
          <option value="">{t("settings:ssoChooseUnit")}</option>
          {units.map((unit) => (
            <option key={unit.id} value={unit.id}>
              {unit.name}
            </option>
          ))}
        </select>
      </SettingsField>
      <SettingsField label={t("settings:ssoRole")} labelProps={{ htmlFor: "sso-rule-role" }}>
        <select
          id="sso-rule-role"
          data-testid="sso-rule-role"
          className="min-h-11 w-full rounded-md border border-input bg-background px-3 text-sm"
          value={role}
          onChange={(event) => setRole(event.target.value)}
        >
          {SSO_UNIT_ROLES.map((value) => (
            <option key={value} value={value}>
              {roleLabel(value, t)}
            </option>
          ))}
        </select>
      </SettingsField>
      {error && (
        <SettingsErrorText role="alert" aria-live="assertive">
          {error}
        </SettingsErrorText>
      )}
    </div>
  );
}
