import type { Context, ReactNode } from "react";

import {
  SettingsFloatingSave,
  type SettingsSaveErrorKind,
  type SettingsSavePlacement,
  type SettingsSaveStatus,
} from "./settings-floating-save";
import type { SettingsSaveCoordinator, Registry } from "./settings-save-provider";
import type { NavigationIntent } from "@/lib/routing/navigation-guard";

type SettingsSaveProviderBodyProps = {
  registryContext: Context<Registry | null>;
  coordinatorContext: Context<SettingsSaveCoordinator | null>;
  registry: Registry;
  coordinator: SettingsSaveCoordinator;
  placement: SettingsSavePlacement;
  hasInvalid: boolean;
  canRevealInvalid: boolean;
  displayStatus: SettingsSaveStatus;
  errorKind: SettingsSaveErrorKind | null;
  errorMessage: string | undefined;
  dirtyContributorIds: string;
  invalidReason: string | undefined;
  onRevealInvalid: () => void;
  statusMessage: string | undefined;
  pendingNavigation: NavigationIntent | null;
  isDiscarding: boolean;
  onSave: () => Promise<boolean>;
  onReset: () => Promise<boolean>;
  onDiscardAndLeave: () => Promise<void>;
  onContinueEditing: () => void;
  children: ReactNode;
};

/**
 * Renders the settings content and save controls inside the provider contexts.
 */
export function SettingsSaveProviderBody({
  registryContext,
  coordinatorContext,
  registry,
  coordinator,
  placement,
  hasInvalid,
  canRevealInvalid,
  displayStatus,
  errorKind,
  errorMessage,
  dirtyContributorIds,
  invalidReason,
  onRevealInvalid,
  statusMessage,
  pendingNavigation,
  isDiscarding,
  onSave,
  onReset,
  onDiscardAndLeave,
  onContinueEditing,
  children,
}: SettingsSaveProviderBodyProps) {
  const RegistryProvider = registryContext.Provider;
  const CoordinatorProvider = coordinatorContext.Provider;
  const hasDirty = coordinator.hasDirty;
  return (
    <RegistryProvider value={registry}>
      <CoordinatorProvider value={coordinator}>
        {children}
        {(hasDirty || displayStatus === "saved") && (
          <SettingsFloatingSave
            status={displayStatus}
            placement={placement}
            canSave={!hasInvalid && !coordinator.exclusiveBusy}
            canRevealInvalid={canRevealInvalid && !coordinator.exclusiveBusy}
            errorKind={errorKind}
            errorMessage={errorMessage}
            dirtyContributorIds={dirtyContributorIds}
            invalidReason={invalidReason}
            onRevealInvalid={onRevealInvalid}
            statusMessage={statusMessage}
            navigationIntent={pendingNavigation}
            isDiscarding={isDiscarding}
            onSave={onSave}
            onReset={onReset}
            onDiscardAndLeave={onDiscardAndLeave}
            onContinueEditing={onContinueEditing}
          />
        )}
      </CoordinatorProvider>
    </RegistryProvider>
  );
}
