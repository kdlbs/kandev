"use client";

import type { ReactNode } from "react";
import { useState } from "react";
import { IconTrash } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { getExecutorLabel } from "@/lib/executor-icons";
import type { Executor, ExecutorProfile } from "@/lib/types/http";
import { useTranslation } from "react-i18next";
import {
  SETTINGS_INLINE_CONTROL_CLASS,
  SETTINGS_INLINE_ROW_CLASS,
  SettingsGroup,
  SettingsRow,
} from "@/components/settings/settings-group";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsField } from "@/components/settings/settings-field";

export type SaveStatus = "idle" | "loading" | "success" | "error";

export function upsertExecutorProfile(
  executors: Executor[],
  executor: Executor,
  updated: ExecutorProfile,
) {
  let foundExecutor = false;
  const replaceProfile = (profiles: ExecutorProfile[] = []) => {
    const foundProfile = profiles.some((p) => p.id === updated.id);
    if (!foundProfile) return [...profiles, updated];
    return profiles.map((p) => (p.id === updated.id ? updated : p));
  };

  const next = executors.map((item) => {
    if (item.id !== executor.id) return item;
    foundExecutor = true;
    return { ...item, profiles: replaceProfile(item.profiles ?? executor.profiles ?? []) };
  });

  if (foundExecutor) return next;
  return [...next, { ...executor, profiles: replaceProfile(executor.profiles ?? []) }];
}

export function ProfileHeader({
  executor,
  profileName,
  description,
  tabs,
  actions,
}: {
  executor: Executor;
  profileName: string;
  /** One line under the name, such as the connection state. */
  description: ReactNode;
  tabs?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="min-w-0">
      <SettingsPageHeader
        title={
          <span className="flex min-w-0 flex-wrap items-center gap-2 break-words">
            <span className="min-w-0 break-words">{profileName}</span>
            <Badge variant="outline">{getExecutorLabel(executor.type)}</Badge>
          </span>
        }
        description={description}
        tabs={tabs}
        actions={actions}
      />
    </div>
  );
}

export function DeleteProfileGroup({
  onDelete,
  disabled = false,
}: {
  onDelete: () => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("executors:deleteProfile")}>
      <SettingsRow
        label={t("executors:deleteProfileRowLabel")}
        description={t("executors:deleteProfileRowDescription")}
        className={SETTINGS_INLINE_ROW_CLASS}
        controlWrapperClassName={SETTINGS_INLINE_CONTROL_CLASS}
        control={
          <Button
            type="button"
            variant="destructive"
            onClick={onDelete}
            disabled={disabled}
            className={settingsActionClassName("cursor-pointer")}
          >
            <IconTrash className="size-3.5" aria-hidden="true" />
            {t("executors:deleteProfile")}
          </Button>
        }
      />
    </SettingsGroup>
  );
}

export function DeleteProfileDialog({
  open,
  onOpenChange,
  onDelete,
  deleting,
  relatedDockerContainerCount = 0,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  onDelete: (options?: { removeRelatedDockerContainers?: boolean }) => void;
  deleting: boolean;
  relatedDockerContainerCount?: number;
}) {
  const { t } = useTranslation();
  const [removeRelatedContainers, setRemoveRelatedContainers] = useState<boolean | null>(null);
  const hasRelatedContainers = relatedDockerContainerCount > 0;
  const shouldRemoveRelatedContainers = hasRelatedContainers && (removeRelatedContainers ?? true);

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) setRemoveRelatedContainers(null);
    onOpenChange(nextOpen);
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={handleOpenChange}
      title={t("executors:deleteProfile")}
      description={t("executors:areYouSureThisActionCannot")}
      contentTestId="delete-profile-dialog"
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            variant="destructive"
            onClick={() =>
              onDelete({ removeRelatedDockerContainers: shouldRemoveRelatedContainers })
            }
            disabled={deleting}
            className={settingsActionClassName("cursor-pointer")}
          >
            {deleting ? t("executors:deleting") : t("executors:delete")}
          </Button>
        </>
      }
    >
      {hasRelatedContainers && (
        <SettingsField
          label={t("executors:relatedDockerContainersRemoved", {
            count: relatedDockerContainerCount,
          })}
          labelProps={{ htmlFor: "remove-related-docker-containers" }}
        >
          <label
            htmlFor="remove-related-docker-containers"
            className="flex cursor-pointer items-center gap-2 text-sm max-md:min-h-11"
          >
            <Checkbox
              id="remove-related-docker-containers"
              checked={shouldRemoveRelatedContainers}
              onCheckedChange={(checked) => setRemoveRelatedContainers(checked === true)}
            />
            <span>{t("executors:removeRelatedDockerContainers")}</span>
          </label>
        </SettingsField>
      )}
    </SettingsDialog>
  );
}
