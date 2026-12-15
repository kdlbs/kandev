"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Button } from "@kandev/ui/button";
import { CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { IconLock, IconRefresh } from "@tabler/icons-react";
import { SettingsCard } from "@/components/settings/settings-card";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import {
  COORDINATOR_LEVELS,
  requiresCoordinatorConfirmation,
} from "@/lib/runtime-flags/coordinator-level";
import type { CoordinatorLevel, CoordinatorLevelState } from "@/lib/types/runtime-flags";

type CoordinatorLevelSettingProps = {
  levelState: CoordinatorLevelState;
  draftLevel: CoordinatorLevel;
  defaultLevel: CoordinatorLevel;
  resetDraft: boolean;
  hasOverride: boolean;
  isDirty: boolean;
  saving: boolean;
  onSelect: (level: CoordinatorLevel) => void;
  onReset: () => void;
};

// eslint-disable-next-line max-lines-per-function -- one selector card owns its draft, lock, reset, and confirmation wiring.
export function CoordinatorLevelSetting({
  levelState,
  draftLevel,
  defaultLevel,
  resetDraft,
  hasOverride,
  isDirty,
  saving,
  onSelect,
  onReset,
}: CoordinatorLevelSettingProps) {
  const { t } = useTranslation();
  const [pendingAction, setPendingAction] = useState<{
    kind: "select" | "reset";
    level: CoordinatorLevel;
  } | null>(null);
  const selector = useRef<HTMLSelectElement>(null);
  const reset = useRef<HTMLButtonElement>(null);
  const returnToReset = useRef(false);
  const requestedLevel = draftLevel;
  const locked = levelState.env_locked;
  const disabled = saving || locked;
  const showPending = requestedLevel !== levelState.running || levelState.requires_restart_to_apply;

  const chooseLevel = (next: CoordinatorLevel) => {
    if (next === requestedLevel) return;
    if (requiresCoordinatorConfirmation(requestedLevel, next)) {
      returnToReset.current = false;
      setPendingAction({ kind: "select", level: next });
      return;
    }
    onSelect(next);
  };

  const chooseReset = () => {
    if (
      defaultLevel !== requestedLevel &&
      requiresCoordinatorConfirmation(requestedLevel, defaultLevel)
    ) {
      returnToReset.current = true;
      setPendingAction({ kind: "reset", level: defaultLevel });
      return;
    }
    onReset();
  };

  return (
    <SettingsCard isDirty={isDirty} data-testid="coordinator-level-setting">
      <CardHeader className="space-y-2">
        <CardTitle className="text-base">{t("system:coordinatorLevelLabel")}</CardTitle>
        <p className="text-sm text-muted-foreground">{t("system:coordinatorLevelDescription")}</p>
      </CardHeader>
      <CardContent className="space-y-3">
        <select
          ref={selector}
          aria-label={t("system:coordinatorLevelLabel")}
          className={settingsControlClassName(
            "w-full min-w-0 cursor-pointer rounded-md border border-input bg-background px-2 disabled:cursor-not-allowed",
          )}
          value={requestedLevel}
          disabled={disabled}
          onChange={(event) => chooseLevel(event.target.value as CoordinatorLevel)}
        >
          {COORDINATOR_LEVELS.map((level) => (
            <option key={level} value={level}>
              {levelLabel(level, t)}
            </option>
          ))}
        </select>
        <p className="text-xs leading-relaxed text-muted-foreground">
          {t("system:coordinatorLevelTopDescription")}
        </p>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
          <span className="font-medium text-foreground" data-testid="coordinator-level-running">
            {t("system:coordinatorLevelRunning", {
              level: levelLabel(levelState.running, t),
            })}
          </span>
          {showPending && (
            <span
              className="text-amber-700 dark:text-amber-400"
              data-testid="coordinator-level-pending"
            >
              {t("system:coordinatorLevelPending", {
                level: levelLabel(requestedLevel, t),
              })}
            </span>
          )}
        </div>
        {showPending && (
          <p className="text-xs text-muted-foreground">
            {t("system:coordinatorLevelRestartGuidance")}
          </p>
        )}
        {locked && (
          <p className="flex items-start gap-1.5 text-xs text-muted-foreground">
            <IconLock className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span className="min-w-0 break-words">
              {t("system:coordinatorLevelLockedBy", {
                vars:
                  levelState.locking_env_vars && levelState.locking_env_vars.length > 0
                    ? levelState.locking_env_vars.join(", ")
                    : t("system:featureToggleEnvControlled"),
              })}
            </span>
          </p>
        )}
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <Button
            type="button"
            variant="outline"
            disabled={disabled || !hasOverride || resetDraft}
            ref={reset}
            onClick={chooseReset}
            className={settingsActionClassName("cursor-pointer disabled:cursor-not-allowed")}
          >
            <IconRefresh className="mr-1 h-3.5 w-3.5" />
            {t("system:coordinatorLevelReset")}
          </Button>
        </div>
      </CardContent>
      <CoordinatorLevelConfirmDialog
        pendingLevel={pendingAction?.level ?? null}
        onRestoreFocus={() => {
          const target = returnToReset.current && !reset.current?.disabled ? reset : selector;
          target.current?.focus({ preventScroll: true });
        }}
        onClose={() => setPendingAction(null)}
        onConfirm={(level) => {
          if (pendingAction?.kind === "reset") {
            onReset();
          } else {
            onSelect(level);
          }
          setPendingAction(null);
        }}
      />
    </SettingsCard>
  );
}

function CoordinatorLevelConfirmDialog({
  pendingLevel,
  onRestoreFocus,
  onClose,
  onConfirm,
}: {
  pendingLevel: CoordinatorLevel | null;
  onRestoreFocus: () => void;
  onClose: () => void;
  onConfirm: (level: CoordinatorLevel) => void;
}) {
  const { t } = useTranslation();
  return (
    <AlertDialog open={pendingLevel !== null} onOpenChange={(open) => !open && onClose()}>
      <AlertDialogContent
        data-testid="coordinator-level-confirm-dialog"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          onRestoreFocus();
        }}
      >
        <AlertDialogHeader>
          <AlertDialogTitle>{t("system:coordinatorLevelConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription className="text-left">
            {pendingLevel === "measured"
              ? t("system:coordinatorLevelConfirmMeasured")
              : t("system:coordinatorLevelConfirmAutonomy")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel className="cursor-pointer">{t("common:cancel")}</AlertDialogCancel>
          <AlertDialogAction
            className="cursor-pointer"
            data-testid="coordinator-level-confirm"
            onClick={() => {
              if (pendingLevel) onConfirm(pendingLevel);
            }}
          >
            {t("system:coordinatorLevelConfirmAction")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function levelLabel(level: CoordinatorLevel, t: ReturnType<typeof useTranslation>["t"]): string {
  switch (level) {
    case "disabled":
      return t("system:coordinatorLevelDisabled");
    case "proposals":
      return t("system:coordinatorLevelProposals");
    case "control":
      return t("system:coordinatorLevelControl");
    case "autonomy":
      return t("system:coordinatorLevelAutonomy");
    case "measured":
      return t("system:coordinatorLevelMeasured");
  }
}
