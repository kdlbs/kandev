"use client";

import { OrgSecretMetadata } from "../secret-options-status";
import { orgSecretLabel } from "@/lib/secrets-metadata";

import { useCallback, useId, useState } from "react";
import { IconPlus, IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { CardContent } from "@kandev/ui/card";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { ProfileEnvVar } from "@/lib/types/http";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { SettingsFieldLabel } from "@/components/settings/settings-typography";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import { useTranslation } from "react-i18next";
import type { SecretListItem } from "@/lib/types/http-secrets";

const VALUE_LABEL_KEY = "executors:value";
const SECRET_LABEL_KEY = "executors:secret";

export type EnvVarRow = {
  key: string;
  mode: "value" | "secret" | "workspace";
  workspaceSlotId?: string;
  workspaceSlotKey?: string;
  value: string;
  secretId: string;
};

function envVarMode(value: ProfileEnvVar): EnvVarRow["mode"] {
  if (value.workspace_provided || value.workspace_secret_slot_id) return "workspace";
  return value.secret_id ? "secret" : "value";
}

export function envVarsToRows(envVars?: ProfileEnvVar[]): EnvVarRow[] {
  if (!envVars || envVars.length === 0) return [];
  return envVars.map((ev) => ({
    key: ev.key,
    mode: envVarMode(ev),
    workspaceSlotId: ev.workspace_secret_slot_id,
    workspaceSlotKey: ev.workspace_secret_slot_id ? ev.key : undefined,
    value: ev.value ?? "",
    secretId: ev.secret_id ?? "",
  }));
}

// Saved source metadata may change while row values are still being edited.
export function reconcileEnvRowSources(rows: EnvVarRow[], saved?: ProfileEnvVar[]): EnvVarRow[] {
  if (!saved) return rows;
  return rows.map((row) => {
    const source =
      saved.find((value) => value.key === row.key.trim()) ??
      saved.find((value) => value.key === row.workspaceSlotKey);
    return {
      ...row,
      workspaceSlotId: source?.workspace_secret_slot_id,
      workspaceSlotKey: source?.workspace_secret_slot_id ? source.key : undefined,
    };
  });
}

export function rowsToEnvVars(rows: EnvVarRow[]): ProfileEnvVar[] {
  return rows
    .filter((r) => r.key.trim())
    .map((r) => {
      if (r.mode === "workspace") {
        return {
          key: r.key.trim(),
          workspace_provided: true,
          ...(r.workspaceSlotId && r.key.trim() === r.workspaceSlotKey
            ? { workspace_secret_slot_id: r.workspaceSlotId }
            : {}),
        };
      }
      const conversion = r.workspaceSlotId ? { workspace_provided: false } : {};
      if (r.mode === "secret" && r.secretId) {
        return { key: r.key.trim(), secret_id: r.secretId, ...conversion };
      }
      return { key: r.key.trim(), value: r.value, ...conversion };
    });
}

function ValueOrSecretInput({
  row,
  index,
  secrets,
  onUpdate,
  baselineRow,
}: {
  row: EnvVarRow;
  index: number;
  secrets: SecretListItem[];
  onUpdate: (index: number, field: keyof EnvVarRow, val: string) => void;
  baselineRow?: EnvVarRow;
}) {
  const { t } = useTranslation();
  const hasMissingSecret =
    Boolean(row.secretId) && !secrets.some((secret) => secret.id === row.secretId);
  if (row.mode === "workspace")
    return (
      <p className="col-span-2 min-w-0 text-xs text-muted-foreground md:flex-[3]">
        {t("workspaces:profileSlotHelp")}
      </p>
    );
  if (row.mode === "value") {
    return (
      <Input
        aria-label={t(VALUE_LABEL_KEY)}
        value={row.value}
        onChange={(e) => onUpdate(index, "value", e.target.value)}
        placeholder="value"
        className="col-span-2 min-w-0 font-mono text-xs md:flex-[3]"
        data-settings-dirty={!baselineRow || row.value !== baselineRow.value}
      />
    );
  }
  return (
    <div className="col-span-2 min-w-0 space-y-1 md:flex-[3]">
      <Select value={row.secretId} onValueChange={(v) => onUpdate(index, "secretId", v)}>
        <SelectTrigger
          className={settingsControlClassName("min-w-0 w-full")}
          aria-label={t(SECRET_LABEL_KEY)}
          data-testid={`env-var-secret-select-${index}`}
          data-settings-dirty={!baselineRow || row.secretId !== baselineRow.secretId}
        >
          <SelectValue placeholder={t("executors:selectSecret")} />
        </SelectTrigger>
        <SelectContent>
          {hasMissingSecret && (
            <SelectItem value={row.secretId}>{t("executors:missingSecretReference")}</SelectItem>
          )}
          {secrets.map((s) => (
            <SelectItem
              key={s.id}
              value={s.id}
              description={s.owner_kind === "org" ? orgSecretLabel(t, s) : undefined}
            >
              {s.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <OrgSecretMetadata secret={secrets.find((secret) => secret.id === row.secretId)} />
    </div>
  );
}

function EnvVarRowComponent({
  row,
  index,
  secrets,
  onUpdate,
  onRemove,
  baselineRow,
  invalidName = false,
}: {
  row: EnvVarRow;
  index: number;
  secrets: SecretListItem[];
  onUpdate: (index: number, field: keyof EnvVarRow, val: string) => void;
  onRemove: (index: number) => void;
  baselineRow?: EnvVarRow;
  invalidName?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <li
      className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-start gap-2 md:flex"
      data-testid={`env-var-row-${index}`}
      data-settings-dirty={!baselineRow || JSON.stringify(row) !== JSON.stringify(baselineRow)}
      data-settings-dirty-level="container"
    >
      <Input
        id={`env-var-key-${index}`}
        value={row.key}
        onChange={(e) => onUpdate(index, "key", e.target.value)}
        placeholder="KEY"
        className={`col-start-1 row-start-1 min-w-0 font-mono text-xs md:flex-[2] ${invalidName ? "border-destructive" : ""}`}
        aria-label={t("executors:key")}
        data-settings-dirty={!baselineRow || row.key !== baselineRow.key}
        aria-invalid={invalidName}
        data-env-var-name-invalid={invalidName ? "true" : undefined}
      />
      <Select value={row.mode} onValueChange={(v) => onUpdate(index, "mode", v)}>
        <SelectTrigger
          className={settingsControlClassName("col-span-2 w-full md:w-[160px]")}
          aria-label={t("executors:mode")}
          data-settings-dirty={!baselineRow || row.mode !== baselineRow.mode}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="value">{t(VALUE_LABEL_KEY)}</SelectItem>
          <SelectItem value="secret">{t(SECRET_LABEL_KEY)}</SelectItem>
          <SelectItem value="workspace" disabled={row.key === "KANDEV_COPILOT_APP_GRANT"}>
            {t("workspaces:profileSlotSource")}
          </SelectItem>
        </SelectContent>
      </Select>
      <ValueOrSecretInput
        row={row}
        baselineRow={baselineRow}
        index={index}
        secrets={secrets}
        onUpdate={onUpdate}
      />
      <Button
        type="button"
        variant="ghost"
        size="icon"
        onClick={() => onRemove(index)}
        className="col-start-2 row-start-1 shrink-0 cursor-pointer"
        data-testid={`env-var-remove-${index}`}
        aria-label={
          row.key ? t("executors:removeEnvVarNamed", { key: row.key }) : t("executors:removeEnvVar")
        }
      >
        <IconTrash className="h-3.5 w-3.5 text-muted-foreground" />
      </Button>
    </li>
  );
}

function baselineRowFor(row: EnvVarRow, index: number, baselineRows?: EnvVarRow[]) {
  return baselineRows?.find((baseline) => baseline.key === row.key.trim()) ?? baselineRows?.[index];
}

function DraftValueInput({
  draft,
  valueId,
  secrets,
  onEnter,
  setDraft,
}: {
  draft: EnvVarRow;
  valueId: string;
  secrets: SecretListItem[];
  onEnter: (e: React.KeyboardEvent<HTMLInputElement>) => void;
  setDraft: React.Dispatch<React.SetStateAction<EnvVarRow>>;
}) {
  const { t } = useTranslation();
  if (draft.mode === "workspace")
    return <p className="text-xs text-muted-foreground">{t("workspaces:profileSlotHelp")}</p>;
  if (draft.mode === "value") {
    return (
      <Input
        id={valueId}
        value={draft.value}
        onChange={(e) => setDraft((d) => ({ ...d, value: e.target.value }))}
        placeholder="value"
        className="font-mono text-xs"
        data-testid="env-var-new-value-input"
        onKeyDown={onEnter}
      />
    );
  }
  return (
    <div className="min-w-0 flex-[3] space-y-1">
      <Select
        value={draft.secretId}
        onValueChange={(v) => setDraft((d) => ({ ...d, secretId: v }))}
      >
        <SelectTrigger
          id={valueId}
          className={settingsControlClassName()}
          data-testid="env-var-new-secret-select"
        >
          <SelectValue placeholder={t("executors:selectSecret")} />
        </SelectTrigger>
        <SelectContent>
          {draft.secretId && !secrets.some((secret) => secret.id === draft.secretId) && (
            <SelectItem value={draft.secretId}>{t("executors:missingSecretReference")}</SelectItem>
          )}
          {secrets.map((s) => (
            <SelectItem
              key={s.id}
              value={s.id}
              description={s.owner_kind === "org" ? orgSecretLabel(t, s) : undefined}
            >
              {s.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <OrgSecretMetadata secret={secrets.find((secret) => secret.id === draft.secretId)} />
    </div>
  );
}

export function EnvVarAddForm({
  onAdd,
  secrets,
  onCancel,
  autoFocus = false,
}: {
  onAdd: (row: EnvVarRow) => void;
  secrets: SecretListItem[];
  onCancel?: () => void;
  autoFocus?: boolean;
}) {
  const { t } = useTranslation();
  const uid = useId();
  const keyId = `${uid}-key`;
  const modeId = `${uid}-mode`;
  const valueId = `${uid}-value`;
  const [draft, setDraft] = useState<EnvVarRow>({
    key: "",
    mode: "value",
    value: "",
    secretId: "",
  });

  const isAddDisabled =
    draft.key.trim() === "" || (draft.mode === "secret" && draft.secretId === "");

  const commit = useCallback(() => {
    if (isAddDisabled) return;
    onAdd({ ...draft, key: draft.key.trim() });
    setDraft({ key: "", mode: "value", value: "", secretId: "" });
  }, [draft, isAddDisabled, onAdd]);

  const onEnter = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" && !isAddDisabled) {
      e.preventDefault();
      commit();
    }
  };

  return (
    <div className="flex flex-col gap-2 md:flex-row md:items-end">
      <div className="flex-[2] space-y-1">
        <SettingsFieldLabel htmlFor={keyId}>{t("executors:key")}</SettingsFieldLabel>
        <Input
          id={keyId}
          value={draft.key}
          onChange={(e) => setDraft((d) => ({ ...d, key: e.target.value }))}
          placeholder="KEY"
          className="font-mono text-xs"
          autoFocus={autoFocus}
          data-testid="env-var-new-key-input"
          onKeyDown={onEnter}
        />
      </div>
      <div className="space-y-1">
        <SettingsFieldLabel htmlFor={modeId}>{t("executors:mode")}</SettingsFieldLabel>
        <Select
          value={draft.mode}
          onValueChange={(v) =>
            setDraft((d) => ({ ...d, mode: v as EnvVarRow["mode"], value: "", secretId: "" }))
          }
        >
          <SelectTrigger id={modeId} className={settingsControlClassName("w-full md:w-[160px]")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="value">{t(VALUE_LABEL_KEY)}</SelectItem>
            <SelectItem value="secret">{t(SECRET_LABEL_KEY)}</SelectItem>
            <SelectItem value="workspace" disabled={draft.key === "KANDEV_COPILOT_APP_GRANT"}>
              {t("workspaces:profileSlotSource")}
            </SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div className="flex-[3] space-y-1">
        <SettingsFieldLabel htmlFor={valueId}>
          {draft.mode === "value" ? t(VALUE_LABEL_KEY) : t(SECRET_LABEL_KEY)}
        </SettingsFieldLabel>
        <DraftValueInput
          draft={draft}
          valueId={valueId}
          secrets={secrets}
          onEnter={onEnter}
          setDraft={setDraft}
        />
      </div>
      <EnvVarAddActions disabled={isAddDisabled} onAdd={commit} onCancel={onCancel} />
    </div>
  );
}

function EnvVarAddActions({
  disabled,
  onAdd,
  onCancel,
}: {
  disabled: boolean;
  onAdd: () => void;
  onCancel?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={onAdd}
        disabled={disabled}
        className={settingsActionClassName("cursor-pointer")}
        data-testid="env-var-add-button"
      >
        <IconPlus className="h-3.5 w-3.5 mr-1" />
        {t("executors:add")}
      </Button>
      {onCancel && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={onCancel}
          className={settingsActionClassName("cursor-pointer")}
        >
          {t("common:cancel")}
        </Button>
      )}
    </>
  );
}

export type EnvVarsFieldProps = {
  rows: EnvVarRow[];
  baselineRows?: EnvVarRow[];
  secrets: SecretListItem[];
  onAdd: (row: EnvVarRow) => void;
  onUpdate: (index: number, field: keyof EnvVarRow, val: string) => void;
  onRemove: (index: number) => void;
  discoveryTargetId?: string;
  invalidRowIndex?: number;
  rowIndexes?: number[];
};

export function EnvVarRowList({
  rows,
  baselineRows,
  secrets,
  onUpdate,
  onRemove,
  invalidRowIndex,
  rowIndexes,
}: Omit<EnvVarsFieldProps, "onAdd" | "discoveryTargetId">) {
  return (
    <ul className="space-y-2" data-testid="env-vars-list">
      {rows.map((row, idx) => {
        const sourceIndex = rowIndexes?.[idx] ?? idx;
        return (
          <EnvVarRowComponent
            key={sourceIndex}
            row={row}
            baselineRow={baselineRowFor(row, idx, baselineRows)}
            invalidName={invalidRowIndex === sourceIndex}
            index={sourceIndex}
            secrets={secrets}
            onUpdate={onUpdate}
            onRemove={onRemove}
          />
        );
      })}
    </ul>
  );
}

function EnvVarsFieldBody(props: EnvVarsFieldProps) {
  const { rows, secrets, onAdd } = props;
  const { t } = useTranslation();
  return (
    <div className="space-y-3" data-testid="env-vars-field">
      {rows.length === 0 ? (
        <p className="text-xs italic text-muted-foreground" data-testid="env-vars-empty">
          {t("executors:noEnvironmentVariablesConfiguredAddOne")}
        </p>
      ) : (
        <EnvVarRowList {...props} />
      )}
      <EnvVarAddForm onAdd={onAdd} secrets={secrets} />
    </div>
  );
}

export function useEnvVarRows(initialEnvVars?: ProfileEnvVar[]) {
  const [draftRows, setEnvVarRows] = useState<EnvVarRow[]>(() => envVarsToRows(initialEnvVars));
  const envVarRows = reconcileEnvRowSources(draftRows, initialEnvVars);

  const resetEnvVars = useCallback((envVars?: ProfileEnvVar[]) => {
    setEnvVarRows(envVarsToRows(envVars));
  }, []);

  const addEnvVar = useCallback((row: EnvVarRow) => {
    setEnvVarRows((prev) => [...prev, row]);
  }, []);

  const removeEnvVar = useCallback((index: number) => {
    setEnvVarRows((prev) => prev.filter((_, i) => i !== index));
  }, []);

  const updateEnvVar = useCallback((index: number, field: keyof EnvVarRow, val: string) => {
    setEnvVarRows((prev) => prev.map((row, i) => (i === index ? { ...row, [field]: val } : row)));
  }, []);

  return { envVarRows, addEnvVar, removeEnvVar, updateEnvVar, resetEnvVars };
}

export function EnvVarsCard(props: EnvVarsFieldProps) {
  const { t } = useTranslation();
  const isDirty =
    props.baselineRows !== undefined &&
    !sameEnvVars(rowsToEnvVars(props.rows), rowsToEnvVars(props.baselineRows));
  return (
    <SettingsCard
      isDirty={isDirty}
      discoveryTargetId={props.discoveryTargetId}
      data-testid="env-vars-card"
    >
      <SettingsCardHeader
        title={t("executors:environmentVariables")}
        description={t("executors:injectedIntoTheExecutionEnvironmentUse")}
        actions={
          props.rows.length > 0 ? (
            <span className="text-[10px] text-muted-foreground" data-testid="env-vars-count">
              {t("executors:envVarsConfiguredCount", { count: props.rows.length })}
            </span>
          ) : undefined
        }
      />
      <CardContent>
        <EnvVarsFieldBody {...props} />
      </CardContent>
    </SettingsCard>
  );
}

export function sameEnvVars(left: ProfileEnvVar[], right: ProfileEnvVar[]): boolean {
  const normalize = (rows: ProfileEnvVar[]) => [...rows].sort((a, b) => a.key.localeCompare(b.key));
  return JSON.stringify(normalize(left)) === JSON.stringify(normalize(right));
}
