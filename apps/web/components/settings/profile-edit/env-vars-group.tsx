"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "../settings-control";
import { SettingsGroup } from "../settings-group";
import {
  EnvVarAddForm,
  EnvVarRowList,
  rowsToEnvVars,
  sameEnvVars,
  type EnvVarsFieldProps,
} from "./env-vars-card";

/** Profile variables, without the ones another control on the page owns. */
export function EnvVarsGroup({
  hiddenKeys = [],
  hiddenRowNote,
  ...props
}: EnvVarsFieldProps & {
  baselineRows: NonNullable<EnvVarsFieldProps["baselineRows"]>;
  hiddenKeys?: string[];
  hiddenRowNote?: ReactNode;
}) {
  const { t } = useTranslation();
  const [adding, setAdding] = useState(false);
  const visible = props.rows.flatMap((row, index) =>
    hiddenKeys.includes(row.key) ? [] : [{ row, index }],
  );
  const rows = visible.map(({ row }) => row);
  const baselineRows = props.baselineRows.filter((row) => !hiddenKeys.includes(row.key));
  return (
    <SettingsGroup
      title={t("executors:variablesGroup")}
      isDirty={!sameEnvVars(rowsToEnvVars(rows), rowsToEnvVars(baselineRows))}
      discoveryTargetId={props.discoveryTargetId}
      data-testid="env-vars-card"
      inlineAction
      action={
        <Button
          type="button"
          variant="outline"
          aria-expanded={adding}
          className={settingsActionClassName("cursor-pointer")}
          onClick={() => setAdding(true)}
          data-testid="env-var-open-add"
        >
          <IconPlus className="size-3.5" aria-hidden="true" />
          {t("executors:addVariable")}
        </Button>
      }
    >
      {(rows.length === 0 || hiddenRowNote) && (
        <p className="py-3 text-xs text-muted-foreground">
          {rows.length === 0 && (
            <span data-testid="env-vars-empty">{t("executors:noVariablesYet")} </span>
          )}
          {hiddenRowNote && <span data-testid="env-vars-managed-note">{hiddenRowNote}</span>}
        </p>
      )}
      {rows.length > 0 && (
        <div className="py-3">
          <EnvVarRowList
            rows={rows}
            baselineRows={baselineRows}
            rowIndexes={visible.map(({ index }) => index)}
            invalidRowIndex={props.invalidRowIndex}
            secrets={props.secrets}
            onUpdate={props.onUpdate}
            onRemove={props.onRemove}
          />
        </div>
      )}
      {adding && (
        <div className="space-y-2 py-3">
          <EnvVarAddForm
            secrets={props.secrets}
            autoFocus
            onAdd={(row) => {
              props.onAdd(row);
              setAdding(false);
            }}
            onCancel={() => setAdding(false)}
          />
          <p className="text-xs text-muted-foreground">
            {t("executors:injectedIntoTheExecutionEnvironmentUse")}
          </p>
        </div>
      )}
    </SettingsGroup>
  );
}
