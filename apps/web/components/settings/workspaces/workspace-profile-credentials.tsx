"use client";

import type { TFunction } from "i18next";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Combobox, type ComboboxOption } from "@/components/combobox";
import { SettingsSection } from "@/components/settings/settings-section";
import { SettingsRow } from "@/components/settings/settings-group";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useWorkspaceProfileBindings } from "@/hooks/domains/settings/use-workspace-profile-bindings";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import type { WorkspaceProfileSlot } from "@/lib/api/domains/workspace-profile-bindings-api";

type Bindings = ReturnType<typeof useWorkspaceProfileBindings>;

function slotOptions(bindings: Bindings, value: string, t: TFunction) {
  const options: ComboboxOption[] = bindings.secrets.map((secret) => ({
    value: secret.id,
    label: secret.name,
    description: t(
      secret.owner_kind === "org" ? "workspaces:profileSlotOrg" : "workspaces:profileSlotShared",
    ),
    renderLabel: () => (
      <span className="flex min-w-0 flex-1 items-center gap-2">
        <span className="min-w-0 flex-1 truncate">{secret.name}</span>
        <span className="shrink-0 text-xs text-muted-foreground">
          {t(
            secret.owner_kind === "org"
              ? "workspaces:profileSlotOrg"
              : "workspaces:profileSlotShared",
          )}
        </span>
      </span>
    ),
  }));
  if (value && !options.some((option) => option.value === value))
    options.unshift({ value, label: t("workspaces:profileSlotUnavailable"), description: "" });
  return options;
}

function SlotControl({ slot, bindings }: { slot: WorkspaceProfileSlot; bindings: Bindings }) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  if (!slot.can_manage)
    return (
      <span className="text-sm">
        {t(
          slot.state === "bound"
            ? "workspaces:profileSlotConfigured"
            : "workspaces:profileSlotUnavailable",
        )}
      </span>
    );
  const value = bindings.selectedSecret(slot);
  const options = slotOptions(bindings, value, t);
  const unavailable =
    slot.state === "unavailable" && !Object.hasOwn(bindings.choices, slot.slot_id);
  return (
    <div className="flex w-full min-w-0 flex-col gap-2 md:flex-row md:items-center">
      <Combobox
        options={options}
        value={value}
        onValueChange={(id) => bindings.setChoice(slot.slot_id, id)}
        ariaLabel={t("workspaces:profileSlotChooseFor", { key: slot.key })}
        drawerTitle={isMobile ? t("workspaces:profileSlotChoose") : undefined}
        placeholder={t(
          unavailable ? "workspaces:profileSlotUnavailable" : "workspaces:profileSlotUnbound",
        )}
        searchPlaceholder={t("common:searchPlaceholder")}
        emptyMessage={t("workspaces:profileSlotNoSecrets")}
        disabled={
          bindings.loading ||
          bindings.catalogLoading ||
          bindings.catalogFailed ||
          bindings.saving ||
          bindings.error === "denied"
        }
        touchTarget={isMobile || !isFinePointer}
        triggerClassName="min-w-0 w-full md:w-0 md:flex-1"
        testId={`workspace-profile-slot-${slot.slot_id}`}
        dropdownTestId="workspace-profile-slot-options"
      />
      <Button
        variant="outline"
        className={settingsActionClassName()}
        disabled={
          (!value && !unavailable) ||
          bindings.loading ||
          bindings.saving ||
          bindings.error === "denied"
        }
        onClick={() => bindings.setChoice(slot.slot_id, "")}
      >
        {t("settings:remove")}
      </Button>
    </div>
  );
}

function bindingErrorKey(error: Bindings["error"]) {
  if (error === "denied") return "workspaces:profileSlotDenied";
  if (error === "conflict") return "workspaces:profileSlotConflict";
  return "workspaces:profileSlotFailed";
}

function BindingStatus({ bindings, workspaceId }: { bindings: Bindings; workspaceId: string }) {
  const { t } = useTranslation();
  const errorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (bindings.error || bindings.catalogFailed) errorRef.current?.focus();
  }, [bindings.error, bindings.catalogFailed]);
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
      <a className="text-sm underline" href={workspaceSettingsHref(workspaceId, "secrets")}>
        {t("workspaces:profileSlotNoSecrets")}
      </a>
    );
  return null;
}

export function WorkspaceProfileCredentials({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const bindings = useWorkspaceProfileBindings(workspaceId);
  const groups = Map.groupBy(bindings.slots, (slot) => `${slot.profile_kind}:${slot.profile_id}`);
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
      {bindings.slots.some((slot) => slot.can_manage) && (
        <Button
          data-testid="workspace-profile-bindings-save"
          className={settingsActionClassName()}
          disabled={
            !bindings.dirty ||
            bindings.loading ||
            bindings.catalogLoading ||
            bindings.catalogFailed ||
            bindings.saving ||
            Boolean(bindings.error)
          }
          onClick={() => void bindings.save()}
        >
          {t("settings:saveChanges")}
        </Button>
      )}
      <p role="status" className="sr-only">
        {bindings.saving ? t("settings:saving") : ""}
      </p>
    </div>
  );
}
