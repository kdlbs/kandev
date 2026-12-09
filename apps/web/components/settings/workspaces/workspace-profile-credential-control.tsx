"use client";

import type { TFunction } from "i18next";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Combobox, type ComboboxOption } from "@/components/combobox";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { useWorkspaceProfileBindings } from "@/hooks/domains/settings/use-workspace-profile-bindings";
import type { WorkspaceProfileSlot } from "@/lib/api/domains/workspace-profile-bindings-api";

export type Bindings = ReturnType<typeof useWorkspaceProfileBindings>;

function slotOptions(bindings: Bindings, value: string, t: TFunction, slot: WorkspaceProfileSlot) {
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
    options.unshift({
      value,
      label: t(
        slot.state === "bound" && !Object.hasOwn(bindings.choices, slot.slot_id)
          ? "workspaces:profileSlotConfigured"
          : "workspaces:profileSlotUnavailable",
      ),
      description: "",
    });
  return options;
}

export function SlotControl({
  slot,
  bindings,
}: {
  slot: WorkspaceProfileSlot;
  bindings: Bindings;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const errorRef = useRef<HTMLDivElement>(null);
  const hasError = bindings.errorSlotId === slot.slot_id;
  useEffect(() => {
    if (hasError) errorRef.current?.focus();
  }, [hasError]);
  if (!slot.can_manage) return <span className="text-sm">{t(slotStateKey(slot.state))}</span>;
  const value = bindings.selectedSecret(slot);
  const options = slotOptions(bindings, value, t, slot);
  const busy = bindings.loading || bindings.saving || bindings.error === "denied";
  const unavailable =
    slot.state === "unavailable" && !Object.hasOwn(bindings.choices, slot.slot_id);
  return (
    <div
      ref={errorRef}
      tabIndex={-1}
      role="group"
      aria-label={t("workspaces:profileSlotChooseFor", { key: slot.key })}
      aria-invalid={hasError || undefined}
      className="w-full min-w-0 space-y-2"
    >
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
          disabled={busy || bindings.catalogLoading || bindings.catalogFailed}
          touchTarget={isMobile || !isFinePointer}
          triggerClassName="min-w-0 w-full md:w-0 md:flex-1"
          testId={`workspace-profile-slot-${slot.slot_id}`}
          dropdownTestId="workspace-profile-slot-options"
        />
        <Button
          variant="outline"
          className={settingsActionClassName()}
          disabled={(!value && !unavailable) || busy}
          onClick={() => bindings.setChoice(slot.slot_id, "")}
        >
          {t("settings:remove")}
        </Button>
      </div>
      {hasError && (
        <p role="alert" className="text-sm text-destructive">
          {t(bindingErrorKey(bindings.error))}
        </p>
      )}
    </div>
  );
}

function slotStateKey(state: WorkspaceProfileSlot["state"]) {
  if (state === "bound") return "workspaces:profileSlotConfigured";
  if (state === "unbound") return "workspaces:profileSlotUnbound";
  return "workspaces:profileSlotUnavailable";
}
export function bindingErrorKey(error: Bindings["error"]) {
  if (error === "refresh") return "workspaces:profileSlotRefreshFailed";
  if (error === "limit") return "workspaces:profileSlotChangeLimit";
  if (error === "denied") return "workspaces:profileSlotDenied";
  if (error === "conflict") return "workspaces:profileSlotConflict";
  return "workspaces:profileSlotFailed";
}
