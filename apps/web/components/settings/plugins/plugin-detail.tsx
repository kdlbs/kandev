"use client";

import { FilePreviewPolicySetting } from "./file-preview-policy";
import { PluginRepositoryTransport } from "./plugin-repository-transport";

import { createPortal } from "react-dom";
import { useCallback, useMemo, useRef, useState, type RefObject } from "react";
import { IconArrowLeft, IconChevronRight } from "@tabler/icons-react";
import { Trans, useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Separator } from "@kandev/ui/separator";
import { PluginSlot } from "@/components/plugins/plugin-slot";
import Link from "@/components/routing/app-link";
import { useRouter } from "@/lib/routing/client-router";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { usePlugins } from "@/hooks/domains/plugins/use-plugins";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { SettingsGroup } from "@/components/settings/settings-group";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { PluginConfigForm } from "./plugin-config-form";
import { PluginManifestCard } from "./plugin-manifest-card";
import { PluginShortcutsCard } from "./plugin-shortcuts-card";
import { isOwnedByPlugin, useShortcutEditorTargets } from "./use-shortcut-editor-targets";
import { PluginRepoLink } from "./plugin-repo-link";
import { PluginStatusBadge } from "./plugin-status-badge";
import { PluginCapabilityApproval } from "./plugin-capability-approval";
import { PluginIdentityLinks, pluginSupportsIdentityLinks } from "./plugin-identity-links";
import { PluginErrorDiagnostic } from "./plugin-error-diagnostic";
import { PluginUninstallConfirmation } from "./uninstall-plugin-dialog";
import { usePluginActions } from "./use-plugin-actions";
import { usePluginConfigForm } from "./use-plugin-config-form";
import { declaredPluginShortcutHref } from "@/lib/settings-discovery/plugin-targets";
import { navigateToSettingsDiscovery } from "@/lib/settings-discovery/navigation";
import type { PluginRecord } from "@/lib/types/plugins";
import { SETTINGS_TYPOGRAPHY } from "@/components/settings/settings-typography";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { usePluginRegistry } from "@/lib/plugins/registry";

const PLUGINS_SETTINGS_HREF = "/settings/plugins";

function usePluginPersonalSlotProps(
  plugin: PluginRecord | null,
  canManage: boolean,
  push: (href: string) => void,
) {
  return useMemo(
    () =>
      plugin
        ? {
            pluginId: plugin.id,
            status: plugin.status,
            isAdministrator: canManage,
            shortcutLink: (bindingId: string) => {
              const href = declaredPluginShortcutHref(plugin, bindingId);
              if (!href) return null;
              return {
                href,
                onClick: (event: {
                  button: number;
                  metaKey: boolean;
                  altKey: boolean;
                  ctrlKey: boolean;
                  shiftKey: boolean;
                  defaultPrevented: boolean;
                  preventDefault(): void;
                }) => {
                  if (
                    event.defaultPrevented ||
                    event.button !== 0 ||
                    event.metaKey ||
                    event.altKey ||
                    event.ctrlKey ||
                    event.shiftKey
                  ) {
                    return;
                  }
                  event.preventDefault();
                  navigateToSettingsDiscovery(href, push);
                },
              };
            },
          }
        : null,
    [canManage, plugin, push],
  );
}

/**
 * Per-plugin settings page (Settings > Plugins > <plugin>): manifest
 * overview plus the schema-driven settings form declared by the plugin
 * author via the manifest's config_schema (e.g. a GitHub plugin's PAT).
 * Saving restarts a running plugin so it re-reads config via the Host
 * GetConfig RPC.
 */
export function PluginDetail({ pluginId }: { pluginId: string }) {
  return <PluginDetailContent key={pluginId} pluginId={pluginId} />;
}

function useInstallationFormTarget(
  pluginId: string,
  canManage: boolean,
  form: ReturnType<typeof usePluginConfigForm>,
) {
  const [formTarget, setFormTarget] = useState<HTMLDivElement | null>(null);
  const mountForm = useCallback(
    (node: HTMLDivElement | null) => {
      setFormTarget(isOwnedByPlugin(node, pluginId) ? node : null);
    },
    [pluginId],
  );
  const installationForm =
    canManage && form.fields.length
      ? { ref: mountForm, dirty: form.isDirty, savedRevision: form.savedRevision }
      : undefined;
  return { formTarget, installationForm };
}

function PluginDetailContent({ pluginId }: { pluginId: string }) {
  const canManage = useIsAdmin();
  const { items, loaded } = usePlugins();
  const router = useRouter();
  const { isFinePointer } = useResponsiveBreakpoint();
  const actions = usePluginActions();
  const plugin = items.find((p) => p.id === pluginId) ?? null;
  const [confirmingUninstall, setConfirmingUninstall] = useState(false);
  const uninstallAnchorRef = useRef<HTMLButtonElement>(null);
  const form = usePluginConfigForm(canManage ? plugin : null);
  const personalSlotProps = usePluginPersonalSlotProps(plugin, canManage, router.push);
  const { formTarget, installationForm } = useInstallationFormTarget(pluginId, canManage, form);
  const { targets: shortcutTargets, shortcutEditor } = useShortcutEditorTargets(pluginId, plugin);
  useSettingsSaveContributor({
    id: `plugin-config:${pluginId}`,
    revision: form.revision,
    isDirty: canManage && form.isDirty,
    canSave: canManage && form.canSave,
    invalidReason: form.invalidReason,
    save: form.handleSave,
    discard: form.discard,
  });

  if (!plugin) {
    return loaded ? <PluginNotFound pluginId={pluginId} /> : null;
  }

  return (
    <div className="mx-auto w-full max-w-5xl space-y-6" data-testid={`plugin-detail-${plugin.id}`}>
      <PluginDetailHeader plugin={plugin} />
      <Separator />
      {plugin.status === "active" && <PluginWorkspaceConnections pluginId={plugin.id} />}

      {/* Owner-scoped personal contribution. See plugins-authoring.md. */}
      <div className="contents" data-plugin-personal-owner={plugin.id}>
        <PluginSlot
          name="plugin-personal-settings"
          ownerPluginId={plugin.id}
          slotProps={{ ...personalSlotProps, installationForm, shortcutEditor }}
        />
      </div>
      <PluginShortcutsCard plugin={plugin} plugins={items} inlineTargets={shortcutTargets} />

      {canManage && (
        <InstallationSettings
          target={formTarget}
          plugin={plugin}
          form={form}
          busy={actions.busyId === plugin.id || actions.uninstallBusy}
        />
      )}
      <PluginCapabilityApproval pluginId={plugin.id} />
      {pluginSupportsIdentityLinks(plugin) && <PluginIdentityLinks plugin={plugin} />}
      <PluginRepositoryTransportSection plugin={plugin} canManage={canManage} />
      {!!plugin.ui?.file_viewers?.length && <FilePreviewPolicySetting pluginId={plugin.id} />}
      <PluginDetails plugin={plugin} />

      {canManage && (
        <>
          <PluginDangerZone
            plugin={plugin}
            actions={actions}
            isFinePointer={isFinePointer}
            confirmingUninstall={confirmingUninstall}
            uninstallAnchorRef={uninstallAnchorRef}
            onUninstall={() => {
              setConfirmingUninstall(true);
            }}
          />
          <PluginUninstallConfirmation
            target={plugin}
            open={confirmingUninstall}
            isFinePointer={isFinePointer}
            anchorRef={uninstallAnchorRef}
            onOpenChange={setConfirmingUninstall}
            onCancel={() => {
              setConfirmingUninstall(false);
            }}
            onConfirm={async () => {
              const uninstalled = await actions.confirmUninstall(plugin);
              if (uninstalled) router.push(PLUGINS_SETTINGS_HREF);
            }}
          />
        </>
      )}
    </div>
  );
}

type PluginDetailHeaderProps = {
  plugin: PluginRecord;
};

function PluginWorkspaceConnections({ pluginId }: { pluginId: string }) {
  const { t } = useTranslation();
  const registry = usePluginRegistry();
  const integrations = registry
    .getIntegrationSettings()
    .filter((item) => item.pluginId === pluginId);
  if (integrations.length === 0) return null;

  return (
    <div className="flex flex-wrap gap-2">
      {integrations.map(({ id, label }) => (
        <Button key={id} asChild className="whitespace-normal">
          <Link href={`/settings/integrations/${encodeURIComponent(id)}`}>
            {integrations.length === 1
              ? t("plugins:openWorkspaceConnection")
              : t("plugins:openWorkspaceConnectionFor", { name: label })}
          </Link>
        </Button>
      ))}
    </div>
  );
}

function PluginRepositoryTransportSection({
  plugin,
  canManage,
}: {
  plugin: PluginRecord;
  canManage: boolean;
}) {
  if (!canManage || !plugin.repository_providers?.length) return null;
  return <PluginRepositoryTransport key={plugin.id} plugin={plugin} />;
}

function PluginDetailHeader({ plugin }: PluginDetailHeaderProps) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className={SETTINGS_TYPOGRAPHY.pageTitle + " truncate"}>{plugin.display_name}</h2>
        <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
          {t("plugins:installationStatus")}
          <PluginStatusBadge status={plugin.status} />
        </span>
      </div>
      {plugin.description && (
        <p className={SETTINGS_TYPOGRAPHY.pageDescription}>{plugin.description}</p>
      )}
      <PluginErrorDiagnostic plugin={plugin} />
    </div>
  );
}

function PluginDetails({ plugin }: { plugin: PluginRecord }) {
  const { t } = useTranslation();
  return (
    <details
      className="group/details rounded-lg border border-border/70 bg-card"
      data-testid="plugin-details"
    >
      <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 px-4 py-2 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden">
        <IconChevronRight className="size-4 transition-transform group-open/details:rotate-90" />
        {t("plugins:details")}
      </summary>
      <div className="space-y-4 border-t border-border/70 px-4 py-4">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <span className="font-mono">
            {plugin.id} · v{plugin.version}
          </span>
          <PluginRepoLink url={plugin.repo_url} />
        </div>
        <PluginManifestCard plugin={plugin} />
      </div>
    </details>
  );
}

type PluginSettingsCardProps = {
  plugin: PluginRecord;
  form: ReturnType<typeof usePluginConfigForm>;
  busy: boolean;
};

function InstallationSettings({
  plugin,
  form,
  busy,
  target,
}: PluginSettingsCardProps & { target: HTMLDivElement | null }) {
  const presentation = plugin.config_schema?.["x-kandev-settings"];
  const formFirst =
    presentation &&
    typeof presentation === "object" &&
    "form_first" in presentation &&
    presentation.form_first === true;
  const slot = (
    <PluginSlot
      name="plugin-settings"
      ownerPluginId={plugin.id}
      slotProps={{ pluginId: plugin.id, status: plugin.status, savedRevision: form.savedRevision }}
    />
  );
  // Keep the host form, draft and save contributor authoritative in both layouts.
  const settings = target ? (
    createPortal(<PluginSettingsBody plugin={plugin} form={form} busy={busy} />, target)
  ) : (
    <PluginSettingsCard plugin={plugin} form={form} busy={busy} />
  );
  return formFirst ? (
    <>
      {settings}
      {slot}
    </>
  ) : (
    <>
      {slot}
      {settings}
    </>
  );
}

function PluginSettingsCard({ plugin, form, busy }: PluginSettingsCardProps) {
  const { t } = useTranslation();
  if (form.fields.length === 0) return null;
  return (
    <SettingsGroup
      title={t("plugins:installationSettings")}
      description={t("plugins:installationSettingsDescription")}
      isDirty={form.isDirty}
      data-testid="plugin-settings-card"
      contentClassName="space-y-4 divide-y-0"
    >
      <PluginSettingsBody plugin={plugin} form={form} busy={busy} />
    </SettingsGroup>
  );
}

function PluginSettingsBody({ plugin, form, busy }: PluginSettingsCardProps) {
  const { t } = useTranslation();
  if (form.configError) {
    return <p className="text-sm text-destructive">{form.configError}</p>;
  }
  if (form.configLoading) {
    return <p className="text-sm text-muted-foreground">{t("plugins:loadingSettings")}</p>;
  }
  return (
    <div className="space-y-4">
      <PluginConfigForm
        key={plugin.id}
        fields={form.fields}
        values={form.values}
        initialValues={form.initialValues}
        disabled={busy || form.saveStatus === "loading"}
        onChange={form.handleChange}
      />
      {form.showSaveDefaults && (
        <div
          className="flex flex-col gap-3 rounded-md border border-border/70 bg-muted/30 p-3 sm:flex-row sm:items-center sm:justify-between"
          data-testid="plugin-save-defaults"
        >
          <p className="text-sm text-muted-foreground">{t("plugins:saveDefaultsDescription")}</p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className={controlSizingClassName(
              "compact",
              "cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
            )}
            disabled={busy || form.saveStatus === "loading"}
            onClick={() => void form.handleSave().catch(() => undefined)}
          >
            {t("plugins:saveDefaults")}
          </Button>
          <span role="status" className="sr-only">
            {form.saveStatus === "loading" ? t("plugins:saving") : ""}
          </span>
        </div>
      )}
      {plugin.status === "active" && (
        <p className="text-xs text-muted-foreground">{t("plugins:savingRestartsPlugin")}</p>
      )}
    </div>
  );
}

type PluginDangerZoneProps = {
  plugin: PluginRecord;
  actions: ReturnType<typeof usePluginActions>;
  isFinePointer: boolean;
  confirmingUninstall: boolean;
  uninstallAnchorRef: RefObject<HTMLButtonElement | null>;
  onUninstall: () => void;
};

function PluginDangerZone({
  plugin,
  actions,
  isFinePointer,
  confirmingUninstall,
  uninstallAnchorRef,
  onUninstall,
}: PluginDangerZoneProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const busy = actions.busyId === plugin.id || actions.uninstallBusy;
  const canEnable =
    plugin.status === "disabled" || plugin.status === "registered" || plugin.status === "error";
  const canDisable = plugin.status === "active" || plugin.status === "error";

  return (
    <div className="flex flex-wrap items-center gap-2">
      {canEnable && (
        <Button
          variant="outline"
          size="sm"
          className={controlSizingClassName(
            "compact",
            "cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
          )}
          disabled={busy}
          onClick={() => actions.handleEnable(plugin)}
        >
          {t("plugins:enable")}
        </Button>
      )}
      {canDisable && (
        <Button
          variant="outline"
          size="sm"
          className={controlSizingClassName(
            "compact",
            "cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
          )}
          disabled={busy}
          onClick={() => actions.handleDisable(plugin)}
        >
          {t("plugins:disable")}
        </Button>
      )}
      {(isMobile || isFinePointer || !confirmingUninstall) && (
        <Button
          ref={uninstallAnchorRef}
          variant="ghost"
          size="sm"
          className={controlSizingClassName(
            "compact",
            "cursor-pointer text-destructive hover:text-destructive max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
          )}
          disabled={busy}
          onClick={onUninstall}
        >
          {t("plugins:uninstall")}
        </Button>
      )}
    </div>
  );
}

function PluginNotFound({ pluginId }: { pluginId: string }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <Link
        href={PLUGINS_SETTINGS_HREF}
        className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground cursor-pointer"
      >
        <IconArrowLeft className="h-4 w-4" />
        {t("common:plugins")}
      </Link>
      <div className="rounded-md border border-dashed p-6 text-sm text-muted-foreground">
        {/* The plugin id is an identifier the user typed or followed, never copy. */}
        <Trans i18nKey="plugins:noInstalledPluginWithId" values={{ id: pluginId }}>
          No installed plugin with id <span className="font-mono">{pluginId}</span>.
        </Trans>
      </div>
    </div>
  );
}
