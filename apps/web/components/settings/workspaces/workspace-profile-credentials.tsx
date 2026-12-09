"use client";

import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import AppLink from "@/components/routing/app-link";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { SettingsSection } from "@/components/settings/settings-section";
import { SettingsRow } from "@/components/settings/settings-group";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { useWorkspaceProfileBindings } from "@/hooks/domains/settings/use-workspace-profile-bindings";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import type { WorkspaceProfileSlot } from "@/lib/api/domains/workspace-profile-bindings-api";

import {
  SlotControl,
  bindingErrorKey,
  type Bindings,
} from "./workspace-profile-credential-control";

function BindingStatus({ bindings, workspaceId }: { bindings: Bindings; workspaceId: string }) {
  const { t } = useTranslation();
  const errorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if ((bindings.error || bindings.catalogFailed) && !bindings.errorSlotId)
      errorRef.current?.focus();
  }, [bindings.error, bindings.catalogFailed, bindings.errorSlotId]);
  if (bindings.loading || bindings.catalogLoading)
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t("common:loading")}
      </p>
    );
  if (bindings.error || bindings.catalogFailed)
    return (
      <div ref={errorRef} tabIndex={-1} role="alert" className="space-y-2 text-sm text-destructive">
        <p>{t(bindingErrorKey(bindings.error))}</p>
        <Button
          variant="outline"
          className={settingsActionClassName()}
          disabled={bindings.saving}
          onClick={() => void bindings.reload()}
        >
          {t("workspaces:profileSlotReload")}
        </Button>
      </div>
    );
  if (!bindings.slots.length)
    return (
      <p className="text-sm text-muted-foreground">{t("workspaces:profileSlotNoDeclarations")}</p>
    );
  if (!bindings.secrets.length && bindings.slots.some((slot) => slot.can_manage))
    return (
      <AppLink
        className="cursor-pointer text-sm underline"
        href={workspaceSettingsHref(workspaceId, "secrets")}
      >
        {t("workspaces:profileSlotNoSecrets")}
      </AppLink>
    );
  return null;
}

export function WorkspaceProfileCredentials({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const bindings = useWorkspaceProfileBindings(workspaceId);
  useSettingsSaveContributor({
    id: `workspace-profile-credentials:${workspaceId}`,
    revision: JSON.stringify(bindings.choices),
    isDirty: bindings.dirty,
    canSave: bindings.canSave,
    invalidReason: bindings.canSave ? undefined : t(bindingErrorKey(bindings.error)),
    save: bindings.save,
    discard: bindings.discard,
  });
  const groups = new Map<string, WorkspaceProfileSlot[]>();
  for (const slot of bindings.slots) {
    const key = `${slot.profile_kind}:${slot.profile_id}`;
    const group = groups.get(key) ?? [];
    group.push(slot);
    groups.set(key, group);
  }
  return (
    <div className="min-w-0 space-y-6" data-testid="workspace-profile-credentials">
      <SettingsSection
        title={t("workspaces:profileCredentials")}
        description={t("workspaces:profileCredentialsHelp")}
        framed={false}
      >
        <BindingStatus bindings={bindings} workspaceId={workspaceId} />
      </SettingsSection>
      {[...groups].map(([id, slots]) => (
        <SettingsSection
          key={id}
          title={t(
            slots[0].profile_kind === "agent"
              ? "workspaces:profileSlotAgent"
              : "workspaces:profileSlotExecutor",
            { name: slots[0].profile_name },
          )}
        >
          {slots.map((slot) => (
            <SettingsRow
              key={slot.slot_id}
              label={<span className="break-all font-mono text-xs">{slot.key}</span>}
              isDirty={Object.hasOwn(bindings.choices, slot.slot_id)}
              controlWrapperClassName="min-w-0 w-full md:max-w-md"
              control={<SlotControl slot={slot} bindings={bindings} />}
            />
          ))}
        </SettingsSection>
      ))}
      <p role="status" className="sr-only">
        {bindings.saving ? t("settings:saving") : ""}
      </p>
    </div>
  );
}
