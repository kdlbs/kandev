"use client";

import { IconInfoCircle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { CardContent } from "@kandev/ui/card";
import { Switch } from "@kandev/ui/switch";
import { useTranslation } from "react-i18next";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";

export function DevcontainerCard({
  enabled,
  baselineEnabled = false,
  onChange,
  rebuildRequested = false,
  onRebuild,
}: {
  enabled: boolean;
  baselineEnabled?: boolean;
  onChange: (value: boolean) => void;
  rebuildRequested?: boolean;
  /** Absent for a new profile, which has no image to replace yet. */
  onRebuild?: () => void;
}) {
  const { t } = useTranslation();
  // The backend lets others keep or remove the option, but not start a build.
  const canBuild = useIsAdmin();
  const isDirty = enabled !== baselineEnabled || (enabled && rebuildRequested);
  return (
    <SettingsCard isDirty={isDirty}>
      <SettingsCardHeader
        title={t("executors:devcontainerTitle")}
        description={t("executors:devcontainerDescription")}
        actions={
          <label
            htmlFor="use-devcontainer"
            className="inline-flex cursor-pointer items-center justify-center max-md:min-h-11 max-md:min-w-11 [@media(any-pointer:coarse)]:min-h-11 [@media(any-pointer:coarse)]:min-w-11"
          >
            <Switch
              id="use-devcontainer"
              aria-label={t("executors:devcontainerTitle")}
              checked={enabled}
              disabled={!canBuild && !baselineEnabled}
              onCheckedChange={onChange}
              data-settings-dirty={isDirty}
            />
          </label>
        }
      />
      <CardContent className="space-y-4">
        <p className="flex items-start gap-2 text-sm text-muted-foreground">
          <IconInfoCircle className="mt-0.5 h-4 w-4 shrink-0" />
          {t("executors:devcontainerNote")}
        </p>
        {!canBuild && (
          <p className="text-sm text-muted-foreground">{t("executors:buildImageAdminOnly")}</p>
        )}
        {canBuild && enabled && onRebuild && (
          <div className="flex flex-col items-start gap-2 md:flex-row md:items-center">
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="cursor-pointer max-md:min-h-11 [@media(any-pointer:coarse)]:min-h-11"
              onClick={onRebuild}
              disabled={rebuildRequested}
              data-testid="devcontainer-rebuild"
            >
              {t("executors:devcontainerRebuild")}
            </Button>
            <p className="text-sm text-muted-foreground" role="status">
              {rebuildRequested
                ? t("executors:devcontainerRebuildPending")
                : t("executors:devcontainerRebuildHint")}
            </p>
          </div>
        )}
      </CardContent>
    </SettingsCard>
  );
}
