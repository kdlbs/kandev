"use client";

import { useDisclosureSummary } from "@/components/settings/settings-disclosure-row";
import { useTranslation } from "react-i18next";
import { SecretOptionsStatus } from "../secret-options-status";

import { useCallback, useState } from "react";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import type { AgentProfile, ProfileEnvVar } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import {
  EnvVarsCard,
  envVarsToRows,
  rowsToEnvVars,
  reconcileEnvRowSources,
  type EnvVarRow,
} from "@/components/settings/profile-edit/env-vars-card";

function sameWorkspaceSource(left: ProfileEnvVar, right?: ProfileEnvVar): boolean {
  return (
    (left.workspace_secret_slot_id ?? "") === (right?.workspace_secret_slot_id ?? "") &&
    Boolean(left.workspace_provided ?? left.workspace_secret_slot_id) ===
      Boolean(right?.workspace_provided ?? right?.workspace_secret_slot_id)
  );
}

export function areEnvVarsEqual(a?: ProfileEnvVar[], b?: ProfileEnvVar[]): boolean {
  const left = a ?? [];
  const right = b ?? [];
  if (left.length !== right.length) return false;
  return left.every(
    (ev, i) =>
      ev.key === right[i]?.key &&
      (ev.value ?? "") === (right[i]?.value ?? "") &&
      (ev.secret_id ?? "") === (right[i]?.secret_id ?? "") &&
      sameWorkspaceSource(ev, right[i]),
  );
}

type ProfileEnvVarsEditorProps = {
  envVars?: ProfileEnvVar[];
  baselineEnvVars?: ProfileEnvVar[];
  secrets: SecretListItem[];
  onChange: (envVars: ProfileEnvVar[]) => void;
  discoveryTargetId?: string;
};

export function ProfileEnvVarsEditor({
  envVars,
  baselineEnvVars,
  secrets,
  onChange,
  discoveryTargetId,
}: ProfileEnvVarsEditorProps) {
  // `synced` is what we've acknowledged from the parent (either via the prop
  // or our own last emission). When the prop diverges from it we re-seed
  // local row state; that's how external prop resets propagate without
  // wiping in-progress draft rows on every echo.
  const [synced, setSynced] = useState<ProfileEnvVar[]>(envVars ?? []);
  const [draftRows, setRows] = useState<EnvVarRow[]>(() => envVarsToRows(envVars));
  const rows = reconcileEnvRowSources(draftRows, baselineEnvVars);

  const incoming = envVars ?? [];
  if (!areEnvVarsEqual(incoming, synced)) {
    setSynced(incoming);
    setRows(envVarsToRows(incoming));
  }

  const commit = useCallback(
    (next: EnvVarRow[]) => {
      setRows(next);
      const cleaned = rowsToEnvVars(next);
      if (areEnvVarsEqual(cleaned, synced)) return;
      setSynced(cleaned);
      onChange(cleaned);
    },
    [synced, onChange],
  );

  const handleAdd = useCallback(
    (row: EnvVarRow) => {
      commit([...rows, row]);
    },
    [rows, commit],
  );

  const handleUpdate = useCallback(
    (index: number, field: keyof EnvVarRow, val: string) => {
      commit(rows.map((row, i) => (i === index ? { ...row, [field]: val } : row)));
    },
    [rows, commit],
  );

  const handleRemove = useCallback(
    (index: number) => {
      commit(rows.filter((_, i) => i !== index));
    },
    [rows, commit],
  );

  return (
    <EnvVarsCard
      rows={rows}
      baselineRows={baselineEnvVars ? envVarsToRows(baselineEnvVars) : undefined}
      secrets={secrets}
      onAdd={handleAdd}
      onUpdate={handleUpdate}
      onRemove={handleRemove}
      discoveryTargetId={discoveryTargetId}
    />
  );
}

type ProfileEnvVarsSectionProps = {
  envVars?: ProfileEnvVar[];
  baselineEnvVars?: ProfileEnvVar[];
  onChange: (patch: Partial<AgentProfile>) => void;
  discoveryTargetId?: string;
};

export function ProfileEnvVarsSection({
  envVars,
  baselineEnvVars,
  onChange,
  discoveryTargetId,
}: ProfileEnvVarsSectionProps) {
  const { items, loading, failed } = useSecrets("global", undefined, undefined, true);
  const { t } = useTranslation();
  const count = envVars?.length ?? 0;
  useDisclosureSummary(count > 0 ? t("agents:launchSetCount", { count }) : t("agents:launchNone"));
  const secrets = items.filter((secret) => secret.scope !== "workspace");
  const handleChange = useCallback(
    (next: ProfileEnvVar[]) => onChange({ envVars: next }),
    [onChange],
  );

  return (
    <>
      <SecretOptionsStatus loading={loading} failed={failed} />
      <ProfileEnvVarsEditor
        envVars={envVars}
        baselineEnvVars={baselineEnvVars}
        secrets={secrets}
        onChange={handleChange}
        discoveryTargetId={discoveryTargetId}
      />
    </>
  );
}
