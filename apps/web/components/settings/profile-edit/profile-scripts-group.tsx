"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { fetchDefaultScripts } from "@/lib/api/domains/executor-api";
import type { ScriptPlaceholder } from "@/lib/api/domains/settings-api";
import { executorProfileDiscoveryTarget } from "@/lib/settings-discovery/dynamic-targets";
import {
  SETTINGS_TARGET_REQUEST_EVENT,
  settingsTargetFromHash,
} from "@/lib/settings-discovery/target";
import type { ExecutorType } from "@/lib/types/http";
import { settingsActionClassName } from "../settings-control";
import {
  SETTINGS_INLINE_CONTROL_CLASS,
  SETTINGS_INLINE_ROW_CLASS,
  SettingsGroup,
  SettingsRow,
} from "../settings-group";
import { ScriptEditor } from "./script-editor";

type ProfileScripts = {
  isRemote: boolean;
  prepareDescription: string;
  prepareValue: string;
  prepareBaseline: string;
  onPrepareChange: (value: string) => void;
  cleanupValue: string;
  cleanupBaseline: string;
  onCleanupChange: (value: string) => void;
  placeholders: ScriptPlaceholder[];
};

type ScriptState = "default" | "custom" | "unset";

/** An empty script runs the default when the executor has one. */
export function scriptState(value: string, defaultValue: string): ScriptState {
  const script = value.trim();
  const fallback = defaultValue.trim();
  if (!script) return fallback ? "default" : "unset";
  return script === fallback ? "default" : "custom";
}

const PREPARE_DESCRIPTION_KEYS: Record<ScriptState, string> = {
  default: "executors:prepareScriptRowDefault",
  custom: "executors:prepareScriptRowCustom",
  unset: "executors:prepareScriptRowUnset",
};

const CLEANUP_DESCRIPTION_KEYS: Record<ScriptState, string> = {
  default: "executors:cleanupScriptRowDefault",
  custom: "executors:cleanupScriptRowCustom",
  unset: "executors:cleanupScriptRowUnset",
};

function useDefaultScripts(executorType: ExecutorType, shell?: string) {
  const [defaults, setDefaults] = useState({ prepare_script: "", cleanup_script: "" });
  useEffect(() => {
    let active = true;
    fetchDefaultScripts(executorType, shell).then(
      (scripts) => active && setDefaults(scripts),
      () => active && setDefaults({ prepare_script: "", cleanup_script: "" }),
    );
    return () => {
      active = false;
    };
  }, [executorType, shell]);
  return defaults;
}

export function ProfileScriptsGroup({
  executorType,
  shell,
  profileId,
  scripts,
}: {
  executorType: ExecutorType;
  shell?: string;
  profileId: string;
  scripts: ProfileScripts;
}) {
  const { t } = useTranslation();
  const defaults = useDefaultScripts(executorType, shell);
  return (
    <SettingsGroup title={t("executors:scriptsGroup")} data-testid="profile-scripts-group">
      <ScriptRow
        title={t("executors:prepareScript")}
        descriptionKeys={PREPARE_DESCRIPTION_KEYS}
        editorDescription={scripts.prepareDescription}
        value={scripts.prepareValue}
        baselineValue={scripts.prepareBaseline}
        defaultValue={defaults.prepare_script}
        onChange={scripts.onPrepareChange}
        placeholders={scripts.placeholders}
        executorType={executorType}
        discoveryTargetId={executorProfileDiscoveryTarget(profileId, "prepare-script")}
        testId="prepare-script-row"
      />
      {scripts.isRemote && (
        <ScriptRow
          title={t("executors:cleanupScript")}
          descriptionKeys={CLEANUP_DESCRIPTION_KEYS}
          editorDescription={t("executors:runsAfterTheAgentSessionEnds")}
          value={scripts.cleanupValue}
          baselineValue={scripts.cleanupBaseline}
          defaultValue={defaults.cleanup_script}
          onChange={scripts.onCleanupChange}
          placeholders={scripts.placeholders}
          executorType={executorType}
          testId="cleanup-script-row"
        />
      )}
    </SettingsGroup>
  );
}

function ScriptRow({
  title,
  descriptionKeys,
  editorDescription,
  value,
  baselineValue,
  defaultValue,
  onChange,
  placeholders,
  executorType,
  discoveryTargetId,
  testId,
}: {
  title: string;
  descriptionKeys: Record<ScriptState, string>;
  editorDescription: string;
  value: string;
  baselineValue: string;
  defaultValue: string;
  onChange: (value: string) => void;
  placeholders: ScriptPlaceholder[];
  executorType: string;
  discoveryTargetId?: string;
  testId: string;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const state = scriptState(value, defaultValue);
  const isDirty = value !== baselineValue;

  useEffect(() => {
    if (!discoveryTargetId) return;
    const openForTarget = (event: Event) => {
      const targetId = (event as CustomEvent<{ targetId?: string }>).detail?.targetId;
      if (targetId === discoveryTargetId) setOpen(true);
    };
    window.addEventListener(SETTINGS_TARGET_REQUEST_EVENT, openForTarget);
    if (settingsTargetFromHash(window.location.hash) === discoveryTargetId) setOpen(true);
    return () => window.removeEventListener(SETTINGS_TARGET_REQUEST_EVENT, openForTarget);
  }, [discoveryTargetId]);

  return (
    <>
      <SettingsRow
        label={title}
        description={t(descriptionKeys[state])}
        discoveryTargetId={discoveryTargetId}
        isDirty={isDirty}
        className={SETTINGS_INLINE_ROW_CLASS}
        controlWrapperClassName={SETTINGS_INLINE_CONTROL_CLASS}
        data-testid={testId}
        control={
          <Button
            type="button"
            variant="outline"
            aria-label={t(state === "unset" ? "executors:addNamed" : "executors:editNamed", {
              name: title,
            })}
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => setOpen(true)}
          >
            {state === "unset" ? t("executors:add") : t("common:edit")}
          </Button>
        }
      />
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="grid max-h-[calc(100dvh-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] sm:max-w-4xl">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{editorDescription}</DialogDescription>
          </DialogHeader>
          <div className="h-[60dvh] min-h-0 overflow-hidden rounded-md border">
            <ScriptEditor
              value={value || defaultValue}
              onChange={onChange}
              height="100%"
              placeholders={placeholders}
              executorType={executorType}
            />
          </div>
          <DialogFooter>
            <Button
              type="button"
              className={settingsActionClassName("cursor-pointer")}
              onClick={() => setOpen(false)}
            >
              {t("executors:done")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
