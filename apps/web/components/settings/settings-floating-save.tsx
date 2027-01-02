"use client";
import { Trans, useTranslation } from "react-i18next";

import { Button } from "@kandev/ui/button";
import { IconAlertCircle, IconCheck, IconDeviceFloppy, IconLoader2 } from "@tabler/icons-react";
import { createPortal } from "react-dom";

import { useConfigChatFloatingActionsHost } from "@/components/shared/config-chat-floating-actions-host";
import type { NavigationIntent } from "@/lib/routing/navigation-guard";
import { cn } from "@/lib/utils";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsConfirmDialog } from "@/components/settings/settings-dialog";

export type SettingsSaveStatus = "dirty" | "saving" | "saved" | "error";
export type SettingsSaveErrorKind = "save" | "reset";
export type SettingsSavePlacement = "column" | "content" | "viewport" | "panel";

function standalonePositioningClass(placement: SettingsSavePlacement): string {
  if (placement === "panel") return "shrink-0 px-1 py-3";
  if (placement === "content")
    return "absolute inset-x-0 bottom-[calc(5rem_+_env(safe-area-inset-bottom))] pl-[calc(1rem_+_env(safe-area-inset-left))] pr-[calc(1rem_+_env(safe-area-inset-right))] md:bottom-[calc(1.6875rem_+_env(safe-area-inset-bottom))]";
  if (placement === "column") {
    return "shrink-0 pb-[calc(0.5rem_+_env(safe-area-inset-bottom))] md:pb-0 md:absolute md:inset-x-0 pl-[calc(1rem_+_env(safe-area-inset-left))] pr-[calc(1rem_+_env(safe-area-inset-right))] md:bottom-[calc(1.6875rem_+_env(safe-area-inset-bottom))]";
  }
  return "fixed inset-x-0 bottom-[calc(5.25rem_+_env(safe-area-inset-bottom)_+_var(--app-status-bar-height))] pl-[calc(1rem_+_env(safe-area-inset-left))] pr-[calc(1rem_+_env(safe-area-inset-right))]";
}

type SettingsFloatingSaveProps = {
  status: SettingsSaveStatus;
  placement?: SettingsSavePlacement;
  saveTestId?: string;
  canSave?: boolean;
  canRevealInvalid?: boolean;
  errorKind?: SettingsSaveErrorKind | null;
  errorMessage?: string;
  dirtyContributorIds?: string;
  invalidReason?: string;
  onRevealInvalid?: () => void;
  statusMessage?: string;
  navigationIntent: NavigationIntent | null;
  isDiscarding: boolean;
  onSave: () => Promise<boolean>;
  onReset: () => Promise<unknown> | void;
  onDiscardAndLeave: () => Promise<void> | void;
  onContinueEditing: () => void;
};

type SaveActionButtonsProps = {
  saveTestId?: string;
  isBusy: boolean;
  isSaved: boolean;
  canSave: boolean;
  canRevealInvalid: boolean;
  accessibleLabel: string;
  labelKey: string;
  status: SettingsSaveStatus;
  primaryAction: () => Promise<unknown> | void;
  onReset: () => Promise<unknown> | void;
};

function SaveActionButtons({
  saveTestId,
  isBusy,
  isSaved,
  canSave,
  canRevealInvalid,
  accessibleLabel,
  labelKey,
  status,
  primaryAction,
  onReset,
}: SaveActionButtonsProps) {
  const { t } = useTranslation();
  return (
    <div className="ml-auto flex max-w-full flex-wrap justify-end gap-1 md:shrink-0 md:gap-2">
      <Button
        type="button"
        variant="outline"
        className={settingsActionClassName(
          "phone-action max-md:border-transparent max-md:shadow-none! shrink-0 cursor-pointer px-3 text-sm max-sm:px-2",
        )}
        disabled={isBusy || isSaved}
        onClick={() => void onReset()}
      >
        {t("settings:reset")}
      </Button>
      <Button
        type="button"
        data-testid={saveTestId}
        className={settingsActionClassName(
          "phone-action shrink-0 cursor-pointer bg-success px-3 text-sm max-sm:px-2 text-success-foreground hover:bg-success/85 focus-visible:border-success focus-visible:ring-success/35",
        )}
        disabled={isBusy || isSaved || (!canSave && !canRevealInvalid)}
        aria-label={accessibleLabel}
        onClick={() => void primaryAction()}
      >
        <span className="hidden md:contents">
          <SaveButtonIcon status={status} />
        </span>
        {status === "dirty" ? (
          <>
            <span className="md:hidden">{t("common:save")}</span>
            <span className="hidden md:inline">{t(labelKey)}</span>
          </>
        ) : (
          t(labelKey)
        )}
      </Button>
    </div>
  );
}

export function SettingsFloatingSave({
  status,
  placement = "viewport",
  saveTestId,
  canSave = true,
  canRevealInvalid = false,
  errorKind,
  errorMessage,
  dirtyContributorIds,
  invalidReason,
  onRevealInvalid,
  statusMessage,
  navigationIntent,
  isDiscarding,
  onSave,
  onReset,
  onDiscardAndLeave,
  onContinueEditing,
}: SettingsFloatingSaveProps) {
  const { t } = useTranslation();
  const isSaving = status === "saving";
  const isSaved = status === "saved";
  const isInvalid = !canSave || Boolean(invalidReason);
  const isBusy = isSaving || isDiscarding;
  const { label: labelKey, accessible: accessibleKey } = saveButtonKeys(status, errorKind);

  const accessibleLabel = t(accessibleKey);
  const configChatFloatingActionsHost = useConfigChatFloatingActionsHost();
  const isHostedByConfigChat = placement !== "panel" && configChatFloatingActionsHost !== null;
  const positioningClass = standalonePositioningClass(placement);
  const primaryAction = status === "error" && errorKind === "reset" ? onReset : onSave;
  const saveAction = (
    <div
      className={cn(
        "pointer-events-none z-40 flex w-full justify-center",
        !isHostedByConfigChat && positioningClass,
      )}
      data-testid="settings-floating-save"
      data-dirty-contributors={dirtyContributorIds}
      data-status={status}
    >
      <div
        className="pointer-events-auto flex w-full flex-wrap md:w-fit md:flex-nowrap max-w-full items-center gap-x-1 rounded-lg border border-border/80 bg-card/95 px-1 shadow-md backdrop-blur-sm md:py-1"
        data-testid="settings-floating-save-surface"
      >
        <SaveMessage
          status={status}
          errorKind={errorKind}
          errorMessage={errorMessage}
          invalidReason={invalidReason}
          onRevealInvalid={onRevealInvalid}
          statusMessage={statusMessage}
        />
        <SaveActionButtons
          saveTestId={saveTestId}
          isBusy={isBusy}
          isSaved={isSaved}
          canSave={canSave}
          canRevealInvalid={canRevealInvalid}
          accessibleLabel={accessibleLabel}
          labelKey={labelKey}
          status={status}
          primaryAction={primaryAction}
          onReset={onReset}
        />
      </div>
    </div>
  );

  return (
    <>
      {isHostedByConfigChat ? createPortal(saveAction, configChatFloatingActionsHost) : saveAction}

      <LeaveWithUnsavedChangesDialog
        open={navigationIntent !== null}
        isBusy={isBusy}
        isInvalid={isInvalid}
        isDiscarding={isDiscarding}
        isSaving={isSaving}
        onSave={onSave}
        onDiscardAndLeave={onDiscardAndLeave}
        onContinueEditing={onContinueEditing}
      />
    </>
  );
}

// LeaveWithUnsavedChangesDialog is the navigation-guard prompt offering save,
// discard, or continue editing when leaving a page with unsaved settings.
function LeaveWithUnsavedChangesDialog({
  open,
  isBusy,
  isInvalid,
  isDiscarding,
  isSaving,
  onSave,
  onDiscardAndLeave,
  onContinueEditing,
}: {
  open: boolean;
  isBusy: boolean;
  isInvalid: boolean;
  isDiscarding: boolean;
  isSaving: boolean;
  onSave: () => Promise<boolean>;
  onDiscardAndLeave: () => Promise<void> | void;
  onContinueEditing: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsConfirmDialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) onContinueEditing();
      }}
      title={t("settings:saveChangesBeforeLeaving")}
      description={t("settings:thisPageHasUnsavedChangesSave")}
      pending={isBusy}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            className={settingsActionClassName("w-full sm:w-auto")}
            disabled={isBusy}
            data-settings-dialog-autofocus="true"
            onClick={onContinueEditing}
          >
            {t("settings:continueEditing")}
          </Button>
          <Button
            type="button"
            variant="outline"
            className={settingsActionClassName("w-full sm:w-auto")}
            disabled={isBusy}
            onClick={() => void onDiscardAndLeave()}
          >
            {isDiscarding ? t("settings:discarding") : t("settings:discardAndLeave")}
          </Button>
          <Button
            type="button"
            className={settingsActionClassName(
              "bg-success text-success-foreground hover:bg-success/85 focus-visible:border-success focus-visible:ring-success/35",
            )}
            data-dialog-default-action
            disabled={isBusy || isInvalid}
            onClick={() => void onSave()}
          >
            {isSaving && <IconLoader2 className="size-4 animate-spin" aria-hidden="true" />}
            {isSaving ? t("settings:saving") : t("settings:saveAndLeave")}
          </Button>
        </>
      }
    />
  );
}

function SaveButtonIcon({ status }: { status: SettingsSaveStatus }) {
  if (status === "saving") return <IconLoader2 className="size-4 animate-spin" />;
  if (status === "saved") return <IconCheck className="size-4" />;
  return <IconDeviceFloppy className="size-4" />;
}

/**
 * Catalog keys for the save button, by status.
 *
 * Returns KEYS, not resolved copy: the caller resolves them with `t()` at render
 * so a locale switch re-renders. The visible label is deliberately shorter than
 * the accessible name while saving ("Saving…" vs "Saving changes"), so the two
 * are separate keys rather than one string compared against itself.
 */
function saveButtonKeys(
  status: SettingsSaveStatus,
  errorKind?: SettingsSaveErrorKind | null,
): { label: string; accessible: string } {
  if (status === "saving") {
    return { label: "settings:saving", accessible: "settings:savingChanges" };
  }
  if (status === "saved") return { label: "settings:saved", accessible: "settings:saved" };
  if (status === "error" && errorKind === "reset") {
    return { label: "settings:retryReset", accessible: "settings:retryReset" };
  }
  if (status === "error") return { label: "settings:retrySave", accessible: "settings:retrySave" };
  return { label: "settings:saveChanges", accessible: "settings:saveChanges" };
}

function errorMessageKeys(errorKind: SettingsSaveErrorKind | null | undefined): {
  labelKey: string;
  fallbackKey: string;
} {
  if (errorKind === "reset") {
    return { labelKey: "settings:couldnTReset", fallbackKey: "settings:couldnTReset2" };
  }
  return { labelKey: "settings:couldnTSave", fallbackKey: "settings:couldnTSave2" };
}

function SaveErrorText({
  errorKind,
  statusMessage,
}: Pick<SettingsFloatingSaveProps, "errorKind" | "statusMessage">) {
  const { t } = useTranslation();
  const errorMessage = errorMessageKeys(errorKind);
  return (
    <span className="flex items-center gap-1 text-xs text-destructive" role="status">
      {statusMessage && errorKind !== "reset" ? (
        <>
          <IconAlertCircle className="size-4 shrink-0" aria-hidden="true" />
          <span data-testid="settings-save-status-message">{statusMessage}</span>
        </>
      ) : (
        <Trans i18nKey={errorMessage.labelKey}>
          <IconAlertCircle className="size-4" />
          {t(errorMessage.fallbackKey)}
        </Trans>
      )}
    </span>
  );
}

function InvalidReason({ reason, onReveal }: { reason?: string; onReveal?: () => void }) {
  if (!reason) return null;
  if (!onReveal) {
    return (
      <span className="block text-xs text-destructive" role="status">
        {reason}
      </span>
    );
  }
  return (
    <button
      type="button"
      className="block max-w-full cursor-pointer text-left text-xs text-destructive underline underline-offset-2"
      onClick={onReveal}
    >
      {reason}
    </button>
  );
}

function SaveMessage({
  status,
  errorKind,
  errorMessage: errorCause,
  invalidReason,
  onRevealInvalid,
  statusMessage,
}: Pick<
  SettingsFloatingSaveProps,
  "status" | "errorKind" | "errorMessage" | "invalidReason" | "onRevealInvalid" | "statusMessage"
>) {
  const { t } = useTranslation();
  const savingMessage = status === "saving" ? statusMessage : undefined;
  const hasStatusMessage = Boolean(statusMessage) && (status === "saving" || status === "error");
  return (
    <div
      className={cn(
        "min-w-0 space-y-0.5 px-1 md:flex-1",
        hasStatusMessage ? "md:max-w-80" : "md:max-w-52",
        invalidReason || savingMessage || status === "error"
          ? "max-md:w-full max-md:pt-2"
          : "flex-auto",
      )}
    >
      {status === "error" ? (
        <span className="space-y-0.5">
          <SaveErrorText errorKind={errorKind} statusMessage={statusMessage} />
          {errorCause && (
            <span className="block break-words text-xs text-muted-foreground">{errorCause}</span>
          )}
        </span>
      ) : (
        <span
          className={cn(
            "text-sm font-medium text-foreground max-sm:text-xs",
            invalidReason && "max-md:hidden",
          )}
          role={savingMessage ? "status" : undefined}
          data-testid={savingMessage ? "settings-save-status-message" : undefined}
        >
          {savingMessage ?? (status === "saved" ? t("settings:saved") : t("common:unsavedChanges"))}
        </span>
      )}
      <InvalidReason reason={invalidReason} onReveal={onRevealInvalid} />
    </div>
  );
}
