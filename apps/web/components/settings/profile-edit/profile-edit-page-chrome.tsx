"use client";

import type { ReactNode } from "react";
import { useState } from "react";
import { IconTrash } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { Label } from "@kandev/ui/label";
import { Separator } from "@kandev/ui/separator";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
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
    <>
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
      <Separator className="mb-6" />
    </>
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
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("executors:deleteProfile")}</DialogTitle>
          <DialogDescription>{t("executors:areYouSureThisActionCannot")}</DialogDescription>
        </DialogHeader>
        {hasRelatedContainers && (
          <div className="space-y-3 rounded-md border p-3">
            <p className="text-sm text-muted-foreground">
              {t("executors:relatedDockerContainersRemoved", {
                count: relatedDockerContainerCount,
              })}
            </p>
            <div className="flex items-center gap-2">
              <Checkbox
                id="remove-related-docker-containers"
                checked={shouldRemoveRelatedContainers}
                onCheckedChange={(checked) => setRemoveRelatedContainers(checked === true)}
              />
              <Label htmlFor="remove-related-docker-containers" className="cursor-pointer text-sm">
                {t("executors:removeRelatedDockerContainers")}
              </Label>
            </div>
          </div>
        )}
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            variant="destructive"
            onClick={() =>
              onDelete({ removeRelatedDockerContainers: shouldRemoveRelatedContainers })
            }
            disabled={deleting}
            className={settingsActionClassName("cursor-pointer")}
          >
            {deleting ? t("executors:deleting") : t("executors:delete")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
