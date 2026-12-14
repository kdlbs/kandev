"use client";

import { useEffect, useMemo, useState, type ReactNode } from "react";
import { IconAdjustmentsHorizontal, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogClose, DialogContent, DialogHeader, DialogTitle } from "@kandev/ui/dialog";
import { Drawer, DrawerClose, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useSettingsSaveCoordinator } from "@/components/settings/settings-save-provider";
import { useAppStore } from "@/components/state-provider";
import { useWorkspaceRouting } from "@/hooks/domains/office/use-workspace-routing";
import { useProviderHealth } from "@/hooks/domains/office/use-provider-health";
import { useRoutingPreview } from "@/hooks/domains/office/use-routing-preview";
import type {
  ProviderProfile,
  ExecutionProfileSummary,
  RoleMeta,
  WorkspaceRouting,
} from "@/lib/state/slices/office/types";
import {
  AuthorExclusionStepsCard,
  AgentPreviewTable,
  DefaultTierSelector,
  ProviderHealthBanner,
  ProviderOrderEditor,
  ProviderTierMapping,
  RoleTierCard,
  RoutingEnableCard,
  RoutingFieldErrors,
  WakeReasonTierCard,
} from "./components";
import { useTranslation } from "react-i18next";
import { AuthorExclusionWarningList } from "@/components/author-exclusion-warning-list";
import type { AuthorExclusionWarning } from "@/lib/types/author-exclusion";
import { providerLabel } from "./components/provider-order-editor";
import { useAuthorExclusionDraft } from "./use-author-exclusion-draft";
import {
  useRoutingSave,
  type RoutingFieldError,
  type RoutingOverrideGroup,
} from "./use-routing-save";

const DEFAULT_PROFILE: ProviderProfile = { tier_map: {} };

// Stable fallback: a Zustand selector that returns a fresh `[]` on every call
// (when `office.meta` hasn't loaded yet) breaks useSyncExternalStore's
// reference-equality snapshot check and infinite-loops into React error #185
// ("Maximum update depth exceeded"), caught by the route error boundary. See
// EMPTY_PREVIEW / EMPTY_HEALTH in the sibling hooks for the same pattern.
const EMPTY_ROLES: RoleMeta[] = [];

function emptyConfig(): WorkspaceRouting {
  return {
    enabled: false,
    provider_order: [],
    default_tier: "balanced",
    provider_profiles: {},
    tier_per_reason: {},
  };
}

export default function ProviderRoutingPage() {
  const { t } = useTranslation();
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const roles = useAppStore((s) => s.office.meta?.roles ?? EMPTY_ROLES);
  const routing = useWorkspaceRouting(workspaceId);
  const health = useProviderHealth(workspaceId);
  const preview = useRoutingPreview(workspaceId);

  const [draft, setDraft] = useState<WorkspaceRouting | null>(null);

  useEffect(() => {
    if (routing.config) setDraft(routing.config);
    else if (!routing.isLoading && routing.config === undefined) setDraft(emptyConfig());
  }, [routing.config, routing.isLoading]);

  const saved = useMemo(() => routing.config ?? emptyConfig(), [routing.config]);
  const exclusion = useAuthorExclusionDraft(routing.authorExclusionSteps);
  const { saving, fieldErrors, discard } = useRoutingSave({
    draft,
    saved,
    exclusionChanges: exclusion.changes,
    currentWarnings: routing.authorExclusionWarnings,
    setDraft,
    resetExclusion: exclusion.reset,
    updateRouting: routing.update,
    updateAuthorExclusion: routing.updateAuthorExclusion,
    onSaved: () => void preview.refresh(),
  });

  if (!workspaceId || !draft) {
    return <div className="p-6 text-sm text-muted-foreground">{t("common:loading")}</div>;
  }

  return (
    <PageBody
      draft={draft}
      setDraft={setDraft}
      roles={roles}
      knownProviders={routing.knownProviders}
      executionProfiles={routing.executionProfiles}
      saving={saving}
      fieldErrors={fieldErrors}
      discard={discard}
      health={health.health}
      onRetry={routing.retry}
      previewAgents={preview.agents}
      previewLoading={preview.isLoading}
      authorExclusionWarnings={routing.authorExclusionWarnings}
      exclusionSteps={
        <AuthorExclusionStepsCard
          steps={routing.authorExclusionSteps}
          draft={exclusion.draft}
          onChange={exclusion.setValue}
          disabled={saving}
        />
      }
    />
  );
}

type PageBodyProps = {
  draft: WorkspaceRouting;
  setDraft: (cfg: WorkspaceRouting) => void;
  roles: RoleMeta[];
  knownProviders: string[];
  executionProfiles: ExecutionProfileSummary[];
  saving: boolean;
  fieldErrors: RoutingFieldError[];
  discard: () => void;
  health: ReturnType<typeof useProviderHealth>["health"];
  onRetry: ReturnType<typeof useWorkspaceRouting>["retry"];
  previewAgents: ReturnType<typeof useRoutingPreview>["agents"];
  previewLoading: boolean;
  authorExclusionWarnings: AuthorExclusionWarning[];
  exclusionSteps: ReactNode;
};

function RoutingMainSections({
  draft,
  setDraft,
  knownProviders,
  executionProfiles,
  disabled,
}: {
  draft: WorkspaceRouting;
  setDraft: (cfg: WorkspaceRouting) => void;
  knownProviders: string[];
  executionProfiles: ExecutionProfileSummary[];
  disabled: boolean;
}) {
  const setOrder = (next: string[]) => {
    const profiles = { ...draft.provider_profiles };
    for (const providerId of next) {
      if (!profiles[providerId]) profiles[providerId] = { ...DEFAULT_PROFILE };
    }
    setDraft({ ...draft, provider_order: next, provider_profiles: profiles });
  };
  return (
    <>
      <DefaultTierSelector
        value={draft.default_tier}
        onChange={(tier) => setDraft({ ...draft, default_tier: tier })}
        disabled={disabled}
      />
      <RoutingEnableCard
        enabled={draft.enabled}
        onChange={(enabled) => setDraft({ ...draft, enabled })}
        disabled={disabled}
      />
      <ProviderOrderEditor
        order={draft.provider_order}
        knownProviders={knownProviders}
        onChange={setOrder}
        disabled={disabled}
      />
      {draft.provider_order.map((providerId) => (
        <ProviderTierMapping
          key={providerId}
          providerId={providerId}
          profile={draft.provider_profiles[providerId] ?? DEFAULT_PROFILE}
          executionProfiles={executionProfiles}
          defaultTier={draft.default_tier}
          onChange={(profile) =>
            setDraft({
              ...draft,
              provider_profiles: { ...draft.provider_profiles, [providerId]: profile },
            })
          }
          disabled={disabled}
        />
      ))}
    </>
  );
}

function PageBody({
  draft,
  setDraft,
  roles,
  knownProviders,
  executionProfiles,
  saving,
  fieldErrors,
  discard,
  health,
  onRetry,
  previewAgents,
  previewLoading,
  authorExclusionWarnings,
  exclusionSteps,
}: PageBodyProps) {
  const { t } = useTranslation();
  const sectionsDisabled = saving;

  return (
    <div className="max-w-4xl mx-auto p-6 pb-32 space-y-4">
      <h1 className="sr-only">{t("office:providerRoutingHeading")}</h1>
      <AuthorExclusionWarningList
        warnings={authorExclusionWarnings}
        formatProvider={providerLabel}
        surface="routing"
      />

      <RoutingMainSections
        draft={draft}
        setDraft={setDraft}
        knownProviders={knownProviders}
        executionProfiles={executionProfiles}
        disabled={sectionsDisabled}
      />

      {exclusionSteps}

      <AgentPreviewTable agents={previewAgents} isLoading={previewLoading} />

      <ProviderHealthBanner health={health} onRetry={onRetry} />

      <RoutingOverridesSection
        draft={draft}
        setDraft={setDraft}
        roles={roles}
        saving={saving}
        fieldErrors={fieldErrors}
        discard={discard}
      />
    </div>
  );
}

function RoutingOverridesSection({
  draft,
  setDraft,
  roles,
  saving,
  fieldErrors,
  discard,
}: {
  draft: WorkspaceRouting;
  setDraft: (cfg: WorkspaceRouting) => void;
  roles: RoleMeta[];
  saving: boolean;
  fieldErrors: RoutingFieldError[];
  discard: () => void;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const coordinator = useSettingsSaveCoordinator();
  const [open, setOpen] = useState(false);
  const [focusGroup, setFocusGroup] = useState<RoutingOverrideGroup | null>(null);
  const openFor = (group?: RoutingOverrideGroup) => {
    setFocusGroup(group ?? null);
    setOpen(true);
  };
  useEffect(() => {
    if (!open || !focusGroup) return;
    const target = document.querySelector<HTMLElement>(
      `[data-routing-override-focus="${focusGroup}"]`,
    );
    if (!target) return;
    target.focus({ preventScroll: true });
    target.scrollIntoView?.({ block: "center" });
    setFocusGroup(null);
  }, [focusGroup, open]);
  const save = async () => {
    const result = await coordinator.saveAll();
    if (result.canLeave) setOpen(false);
  };
  const reset = () => {
    discard();
    coordinator.clearSavedStatus();
    setOpen(false);
  };

  return (
    <div className="space-y-3">
      <Button
        type="button"
        variant="outline"
        aria-label={t("office:openOverrides")}
        onClick={() => openFor()}
        className="w-full justify-between gap-2 whitespace-normal text-left md:w-auto md:whitespace-nowrap"
      >
        <span className="flex min-w-0 items-center gap-2">
          <IconAdjustmentsHorizontal className="h-4 w-4" />
          <span>{t("office:roleAndEventOverrides")}</span>
        </span>
        <span className="text-muted-foreground">{t("office:openOverrides")}</span>
      </Button>
      {!open && <RoutingFieldErrors errors={fieldErrors} onOpenOverrides={openFor} />}
      <RoutingOverridesSurface
        isMobile={isMobile}
        open={open}
        onOpenChange={(isOpen) => {
          setOpen(isOpen);
          if (!isOpen) setFocusGroup(null);
        }}
        onSave={save}
        onReset={reset}
        canSave={
          coordinator.hasDirty &&
          !coordinator.exclusiveBusy &&
          !coordinator.invalidReason &&
          !saving
        }
        canReset={coordinator.hasDirty && !saving}
        saving={saving}
        fieldErrors={fieldErrors}
        onOpenOverrides={openFor}
      >
        <RoleTierCard
          roles={roles}
          config={draft}
          value={draft.role_tiers ?? {}}
          onChange={(roleTiers) => setDraft({ ...draft, role_tiers: roleTiers })}
          disabled={saving}
        />
        <WakeReasonTierCard
          config={draft}
          value={draft.tier_per_reason ?? {}}
          onChange={(tierPerReason) => setDraft({ ...draft, tier_per_reason: tierPerReason })}
          disabled={saving}
        />
      </RoutingOverridesSurface>
    </div>
  );
}

type RoutingOverridesSurfaceProps = {
  isMobile: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSave: () => void;
  onReset: () => void;
  canSave: boolean;
  canReset: boolean;
  saving: boolean;
  fieldErrors: RoutingFieldError[];
  onOpenOverrides: (group?: RoutingOverrideGroup) => void;
  children: ReactNode;
};

function RoutingOverridesSurface({
  isMobile,
  open,
  onOpenChange,
  onSave,
  onReset,
  canSave,
  canReset,
  saving,
  fieldErrors,
  onOpenOverrides,
  children,
}: RoutingOverridesSurfaceProps) {
  const { t } = useTranslation();
  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
        <DrawerContent
          data-testid="routing-overrides-surface"
          aria-describedby={undefined}
          className="flex h-[100dvh] !max-h-[100dvh] flex-col overflow-hidden p-0 data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:!max-h-[100dvh] before:inset-0 before:rounded-none"
        >
          <div className="flex min-h-0 flex-1 flex-col bg-background">
            <DrawerHeader className="shrink-0 !flex-row items-center justify-between border-b border-border/70 px-4 py-3 text-left">
              <DrawerTitle>{t("office:roleAndEventOverrides")}</DrawerTitle>
              <DrawerClose asChild>
                <Button variant="ghost" size="icon" aria-label={t("common:close")}>
                  <IconX className="size-4" />
                </Button>
              </DrawerClose>
            </DrawerHeader>
            <div
              data-testid="routing-overrides-scroll"
              className="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain px-4 py-4"
            >
              {children}
              <RoutingFieldErrors errors={fieldErrors} onOpenOverrides={onOpenOverrides} />
            </div>
            <RoutingOverridesActions
              onSave={onSave}
              onReset={onReset}
              canSave={canSave}
              canReset={canReset}
              saving={saving}
            />
          </div>
        </DrawerContent>
      </Drawer>
    );
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid="routing-overrides-surface"
        aria-describedby={undefined}
        showCloseButton={false}
        className="flex max-h-[92dvh] flex-col gap-0 overflow-hidden p-0 sm:max-w-4xl"
      >
        <DialogHeader className="shrink-0 !flex-row items-center justify-between border-b px-4 py-3 text-left">
          <DialogTitle>{t("office:roleAndEventOverrides")}</DialogTitle>
          <DialogClose asChild>
            <Button variant="ghost" size="icon" aria-label={t("common:close")}>
              <IconX className="size-4" />
            </Button>
          </DialogClose>
        </DialogHeader>
        <div
          data-testid="routing-overrides-scroll"
          className="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain px-4 py-4"
        >
          {children}
          <RoutingFieldErrors errors={fieldErrors} onOpenOverrides={onOpenOverrides} />
        </div>
        <RoutingOverridesActions
          onSave={onSave}
          onReset={onReset}
          canSave={canSave}
          canReset={canReset}
          saving={saving}
        />
      </DialogContent>
    </Dialog>
  );
}

function RoutingOverridesActions({
  onSave,
  onReset,
  canSave,
  canReset,
  saving,
}: Pick<RoutingOverridesSurfaceProps, "onSave" | "onReset" | "canSave" | "canReset" | "saving">) {
  const { t } = useTranslation();
  return (
    <div className="flex shrink-0 justify-end gap-2 border-t px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
      <Button type="button" variant="outline" onClick={onReset} disabled={!canReset}>
        {t("settings:reset")}
      </Button>
      <Button type="button" onClick={onSave} disabled={!canSave}>
        {saving ? t("office:saving") : t("settings:saveChanges")}
      </Button>
    </div>
  );
}
