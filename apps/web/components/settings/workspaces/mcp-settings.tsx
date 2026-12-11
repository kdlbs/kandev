"use client";
import { ConfigurationManagementNotice } from "@/components/settings/configuration-management-notice";
import { MCPAssignmentChooser } from "./mcp-assignment-chooser";
import type { MCPRegistrationReceipt } from "@/hooks/domains/workspace/use-mcp-registration-completion";

import { useState, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Badge } from "@kandev/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { IconPlus, IconServer, IconTrash } from "@tabler/icons-react";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useToast } from "@/components/toast-provider";
import { useMCPWorkspaceSettings } from "@/hooks/domains/workspace/use-mcp-workspace-settings";
import type { MCPServerDefinition, MCPSelectionImpact } from "@/lib/types/http-mcp";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { mcpCatalogUsageHref, readMCPContextHint } from "@/lib/mcp/management-links";
import { MCPUsage } from "./mcp-usage";
import { useWorkspaceResourceManagement } from "@/hooks/domains/workspace/use-workspace-resource-management";
import { useMCPDefinitionEditor } from "@/hooks/domains/workspace/use-mcp-definition-editor";
import { MCPRegistrationCompletion, MCPRegistrationUncertain } from "./mcp-registration-completion";
import type { MCPRegistrationResult } from "@/hooks/domains/workspace/use-mcp-registration-completion";
import { MCPDefinitionForm } from "./mcp-definition-form";
import { MCPMarketplace } from "./mcp-marketplace";

import { BuiltinPackageList } from "@/components/mcp/builtin-package-detail";
import { BuiltinWorkspaceDetail } from "./builtin-workspace-detail";
import { useBuiltinMCPPolicy } from "@/hooks/domains/workspace/use-builtin-mcp-policy";
import type { BuiltinMCPPackage } from "@/lib/types/builtin-mcp";

type MCPSettingsProps = { workspaceId: string };

const STANDARD_ACTION_CLASS = controlSizingClassName("standard", "cursor-pointer");
const METADATA_BADGE_CLASS =
  "h-auto min-h-6 max-w-full whitespace-normal border-border bg-muted px-2 py-0.5 text-xs font-medium leading-4 text-foreground dark:bg-muted";

function modeLabel(mode: string, t: (key: string) => string): string {
  if (mode === "remote") return t("settings:mcpModeRemote");
  if (mode === "managed_package") return t("settings:mcpModeManagedPackage");
  return t("settings:mcpModeExistingExecutable");
}

function transportLabel(transport: string, t: (key: string) => string): string {
  if (transport === "stdio") return t("settings:mcpTransportStdio");
  if (transport === "sse") return t("settings:mcpTransportSse");
  return t("settings:mcpTransportStreamable");
}

/**
 * Count references from every selection owner, including automations, for deletion confirmation.
 */
function selectionImpactTotal(impact?: MCPSelectionImpact): number {
  if (!impact) return 0;
  return (
    impact.profile +
    impact.repository +
    impact.task +
    impact.task_session +
    (impact.automation ?? 0)
  );
}

/**
 * Display all referencing owner counts before a server definition is deleted.
 */
function SelectionImpact({
  impact = { profile: 0, repository: 0, task: 0, task_session: 0 },
}: {
  impact?: MCPSelectionImpact;
}) {
  const { t } = useTranslation();
  const automation = impact.automation ?? 0;
  const total = selectionImpactTotal(impact) - automation;
  return (
    <p className="text-xs text-muted-foreground" data-testid="mcp-selection-impact">
      {total > 0
        ? t("settings:mcpSelectionImpact", {
            profile: t("settings:mcpProfileUsage", { count: impact.profile }),
            repository: t("settings:mcpRepositoryUsage", { count: impact.repository }),
            task: t("settings:mcpTaskUsage", { count: impact.task }),
            taskSession: t("settings:mcpSessionUsage", { count: impact.task_session }),
          })
        : t("settings:mcpSelectionImpactNone")}
      {automation > 0 ? (
        <span className="block">{t("settings:mcpAutomationUsage", { count: automation })}</span>
      ) : null}
    </p>
  );
}

function DefinitionBadges({ server }: { server: MCPServerDefinition }) {
  const { t } = useTranslation();
  return (
    <div data-testid="mcp-definition-badges" className="flex flex-wrap gap-1.5">
      <Badge variant="outline" className={METADATA_BADGE_CLASS}>
        {modeLabel(server.execution_mode, t)}
      </Badge>
      <Badge variant="outline" className={METADATA_BADGE_CLASS}>
        {transportLabel(server.transport, t)}
      </Badge>
      <Badge variant="outline" className={METADATA_BADGE_CLASS}>
        {server.source === "registry"
          ? t("settings:mcpSourceRegistry")
          : t("settings:mcpSourceCustom")}
      </Badge>
    </div>
  );
}

function ServerCard({
  server,
  onEdit,
  onToggle,
  onDelete,
  onUsage,
  onUse,
  canManage,
}: {
  canManage: boolean;
  server: MCPServerDefinition;
  onEdit: () => void;
  onToggle: () => void;
  onDelete: () => void;
  onUsage: () => void;
  onUse: () => void;
}) {
  const { t } = useTranslation();
  const access = useWorkspaceResourceManagement(server.workspace_id);
  canManage = canManage && access.canManage(server);
  return (
    <Card data-testid={`mcp-server-card-${server.id}`} className="min-w-0">
      <CardHeader className="space-y-2">
        <div className="flex min-w-0 items-start justify-between gap-3">
          <CardTitle className="min-w-0 truncate text-base">{server.display_name}</CardTitle>
          <Badge variant={server.enabled ? "default" : "outline"}>
            {server.enabled ? t("settings:mcpEnabled") : t("settings:mcpDisabled")}
          </Badge>
        </div>
        <p className="truncate text-xs text-muted-foreground">{server.runtime_name}</p>
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-sm text-muted-foreground">
          {server.description || t("settings:mcpNoDescription")}
        </p>
        <DefinitionBadges server={server} />
        <ConfigurationManagementNotice teamManaged={server.team_managed} />
        {!canManage && <p className="text-xs text-muted-foreground">{t("settings:mcpReadOnly")}</p>}
        <SelectionImpact impact={server.selection_impact} />
        {!server.enabled && (
          <p className="text-xs text-muted-foreground">{t("settings:mcpAssignmentDisabled")}</p>
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={STANDARD_ACTION_CLASS}
            onClick={onUse}
            disabled={!server.enabled}
          >
            {t("settings:mcpUseIn")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={STANDARD_ACTION_CLASS}
            onClick={onUsage}
          >
            {t("settings:mcpUsedIn")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={STANDARD_ACTION_CLASS}
            onClick={onEdit}
          >
            {canManage ? t("common:edit") : t("settings:mcpViewDefinition")}
          </Button>
          {canManage && (
            <>
              <Button
                type="button"
                size="sm"
                variant="outline"
                className={STANDARD_ACTION_CLASS}
                onClick={onToggle}
              >
                {server.enabled ? t("settings:mcpDisable") : t("settings:mcpEnable")}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className={controlSizingClassName("icon", "cursor-pointer text-destructive")}
                onClick={onDelete}
                aria-label={t("settings:deleteMcpServer")}
              >
                <IconTrash className="size-4" />
              </Button>
            </>
          )}
        </div>
      </CardContent>
    </Card>
  );
}

function EmptyCatalog({ onAdd, addDisabled }: { onAdd: () => void; addDisabled: boolean }) {
  const { t } = useTranslation();
  return (
    <Card>
      <CardContent className="py-12 text-center">
        <IconServer className="mx-auto mb-3 size-8 text-muted-foreground" />
        <p className="text-sm text-muted-foreground">{t("settings:mcpCatalogEmpty")}</p>
        <Button
          type="button"
          className={controlSizingClassName("standard", "mt-4 cursor-pointer")}
          onClick={onAdd}
          disabled={addDisabled}
        >
          <IconPlus className="mr-2 size-4" />
          {t("settings:addMcpServer")}
        </Button>
      </CardContent>
    </Card>
  );
}

function ConfiguredMCPServers({
  servers,
  canManage,
  loading,
  isMobile,
  onAdd,
  addDisabled,
  onEdit,
  onToggle,
  onDelete,
  onUsage,
  onUse,
}: {
  servers: MCPServerDefinition[];
  canManage: boolean;
  loading: boolean;
  isMobile: boolean;
  onAdd: () => void;
  addDisabled: boolean;
  onEdit: (server: MCPServerDefinition) => void;
  onToggle: (server: MCPServerDefinition) => void;
  onDelete: (server: MCPServerDefinition) => void;
  onUsage: (server: MCPServerDefinition) => void;
  onUse: (server: MCPServerDefinition) => void;
}) {
  if (servers.length === 0 && !loading)
    return <EmptyCatalog onAdd={onAdd} addDisabled={addDisabled} />;
  const gridClass = isMobile ? "grid grid-cols-1 gap-3" : "grid grid-cols-1 gap-4 xl:grid-cols-2";
  return (
    <div className={gridClass}>
      {servers.map((server) => (
        <ServerCard
          key={server.id}
          server={server}
          canManage={canManage}
          onEdit={() => onEdit(server)}
          onToggle={() => onToggle(server)}
          onDelete={() => onDelete(server)}
          onUsage={() => onUsage(server)}
          onUse={() => onUse(server)}
        />
      ))}
    </div>
  );
}

function MCPMarketplaceView({
  workspaceId,
  data,
  onSaved,
}: {
  workspaceId: string;
  data: ReturnType<typeof useMCPWorkspaceSettings>;
  onSaved: (result: MCPRegistrationResult) => void;
}) {
  return (
    <MCPMarketplace
      workspaceId={workspaceId}
      entries={data.marketplace?.entries ?? []}
      stale={data.marketplace?.stale ?? false}
      degraded={data.marketplace?.degraded ?? false}
      loading={data.marketplaceLoading}
      onSearch={async (query) => {
        await data.searchMarketplace(query);
      }}
      onRefresh={async () => {
        await data.refresh();
      }}
      onInstall={async (payload) => {
        onSaved(await data.install(payload));
      }}
    />
  );
}

function MCPViewTabs({
  view,
  onChange,
  marketplaceDisabled,
}: {
  view: "configured" | "marketplace";
  onChange: (view: "configured" | "marketplace") => void;
  marketplaceDisabled: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex gap-2 border-b" role="tablist" aria-label={t("settings:mcpServers")}>
      <Button
        type="button"
        role="tab"
        aria-selected={view === "configured"}
        variant={view === "configured" ? "secondary" : "ghost"}
        className={STANDARD_ACTION_CLASS}
        onClick={() => onChange("configured")}
      >
        {t("settings:mcpConfigured")}
      </Button>
      <Button
        type="button"
        role="tab"
        aria-selected={view === "marketplace"}
        variant={view === "marketplace" ? "secondary" : "ghost"}
        className={STANDARD_ACTION_CLASS}
        onClick={() => onChange("marketplace")}
        disabled={marketplaceDisabled}
      >
        {t("settings:mcpMarketplace")}
      </Button>
    </div>
  );
}

/**
 * Require deletion confirmation and explain how stored automation references affect later process
 * starts.
 */
function DeleteMCPServerDialog({
  target,
  deleting,
  onClose,
  onConfirm,
}: {
  target: MCPServerDefinition | null;
  deleting: boolean;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={Boolean(target)} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("settings:deleteMcpServer")}</DialogTitle>
          <DialogDescription>
            {t("settings:mcpDeleteDescription", { name: target?.display_name ?? "" })}
            {(target?.selection_impact?.automation ?? 0) > 0 && (
              <span className="mt-2 block" data-testid="mcp-automation-delete-impact">
                {t("settings:mcpAutomationDeleteWarning")}
              </span>
            )}
          </DialogDescription>
        </DialogHeader>
        {selectionImpactTotal(target?.selection_impact) > 0 && (
          <SelectionImpact impact={target?.selection_impact} />
        )}
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            className={STANDARD_ACTION_CLASS}
            onClick={onClose}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            variant="destructive"
            className={STANDARD_ACTION_CLASS}
            onClick={onConfirm}
            disabled={deleting}
          >
            {deleting ? t("settings:deleting") : t("settings:delete")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function MCPUsageEntry({
  workspaceId,
  data,
}: {
  workspaceId: string;
  data: ReturnType<typeof useMCPWorkspaceSettings>;
}) {
  const router = useRouter();
  const params = useSearchParams();
  const usageHint = readMCPContextHint(params, "serverId");
  const usageOpen = params.getAll("view").length === 1 && params.get("view") === "usage";
  const usageServer = data.servers.find(
    (server) => server.id === usageHint.value && server.workspace_id === workspaceId,
  );
  if (!usageOpen) return null;
  const close = () => {
    const next = new URLSearchParams(params);
    next.delete("view");
    next.delete("serverId");
    router.replace(`?${next}`, { scroll: false });
  };
  return (
    <MCPUsage
      workspaceId={workspaceId}
      definitionId={usageHint.value}
      name={usageServer?.display_name}
      invalid={!usageHint.value || (!data.loading && !data.error && !usageServer)}
      onClose={close}
    />
  );
}

export function MCPSettings({ workspaceId }: MCPSettingsProps) {
  return <MCPSettingsContent key={workspaceId} workspaceId={workspaceId} />;
}

function useMCPServerActions(data: ReturnType<typeof useMCPWorkspaceSettings>, canManage: boolean) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const [deleteTarget, setDeleteTarget] = useState<MCPServerDefinition | null>(null);
  const [deleting, setDeleting] = useState(false);
  const toggleServer = async (server: MCPServerDefinition) => {
    if (!canManage) return;
    try {
      await data.update(server.id, {
        enabled: !server.enabled,
        expected_revision: server.revision,
      });
    } catch {
      toast({ title: t("settings:mcpSaveFailed"), variant: "error" });
    }
  };

  const deleteServer = async () => {
    if (!deleteTarget || !canManage) return;
    setDeleting(true);
    try {
      await data.remove(deleteTarget, true);
      setDeleteTarget(null);
      if (data.registration.receipt?.definitionId === deleteTarget.id) data.registration.dismiss();
      toast({ title: t("settings:mcpDeleted"), variant: "success" });
    } catch {
      toast({ title: t("settings:mcpDeleteFailed"), variant: "error" });
    } finally {
      setDeleting(false);
    }
  };

  return { deleteTarget, setDeleteTarget, deleting, toggleServer, deleteServer };
}

function MCPSettingsHeader({ onAdd, disabled }: { onAdd: () => void; disabled: boolean }) {
  const { t } = useTranslation();
  return (
    <SettingsPageHeader
      title={t("settings:mcpServers")}
      description={t("settings:workspaceMcpServersDescription")}
      actions={
        <Button
          type="button"
          className={controlSizingClassName("standard", "w-full cursor-pointer md:w-auto")}
          data-testid="mcp-add-server"
          onClick={onAdd}
          disabled={disabled}
        >
          <IconPlus className="mr-2 size-4" />
          {t("settings:addMcpServer")}
        </Button>
      }
    />
  );
}

function CatalogLoadError({ error }: { error: unknown }) {
  const { t } = useTranslation();
  return error ? (
    <p
      className="rounded-md border border-destructive/40 p-3 text-sm text-destructive"
      role="alert"
    >
      {t("settings:mcpLoadFailed")}
    </p>
  ) : null;
}

function useBuiltinWorkspacePages(workspaceId: string) {
  const builtin = useBuiltinMCPPolicy(workspaceId);
  const [builtinId, setBuiltinId] = useState<BuiltinMCPPackage | null>(null);
  const returnFocus = useRef<BuiltinMCPPackage | null>(null);
  if (builtinId) returnFocus.current = builtinId;
  const item = builtin.view?.catalog.find((entry) => entry.id === builtinId);
  return {
    detail: item ? (
      <BuiltinWorkspaceDetail editor={builtin} item={item} onBack={() => setBuiltinId(null)} />
    ) : null,
    list: (
      <BuiltinPackageList
        scope="workspaces"
        returnFocus={returnFocus.current}
        editor={builtin}
        onSelect={setBuiltinId}
      />
    ),
  };
}

function MCPSettingsContent({ workspaceId }: MCPSettingsProps) {
  const router = useRouter();
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const data = useMCPWorkspaceSettings(workspaceId);
  const builtinPages = useBuiltinWorkspacePages(workspaceId);
  const [assignment, setAssignment] = useState<MCPRegistrationReceipt | null>(null);
  const [view, setView] = useState<"configured" | "marketplace">("configured");
  const {
    canManage,
    canManageDefinition,
    addDisabled,
    editor,
    openEditor,
    closeEditor,
    finishRegistration,
    saveDefinition,
  } = useMCPDefinitionEditor(workspaceId, data, setView);
  const { deleteTarget, setDeleteTarget, deleting, toggleServer, deleteServer } =
    useMCPServerActions(data, canManage);
  const configured = view === "configured" || !canManage;

  if (builtinPages.detail) return builtinPages.detail;
  if (editor !== undefined)
    return (
      <MCPDefinitionForm
        workspaceId={workspaceId}
        readOnly={editor ? !canManageDefinition(editor) : !canManage}
        server={editor}
        onSave={saveDefinition}
        onClose={closeEditor}
      />
    );

  return (
    <div className="space-y-6 overflow-x-hidden" data-testid="workspace-mcp-settings">
      <MCPSettingsHeader onAdd={() => openEditor(null)} disabled={addDisabled} />
      {!canManage && (
        <p className="text-sm text-muted-foreground" role="status">
          {t("settings:mcpReadOnlyDescription")}
        </p>
      )}
      <MCPViewTabs
        view={configured ? "configured" : "marketplace"}
        onChange={setView}
        marketplaceDisabled={addDisabled}
      />
      {data.registration.uncertain && (
        <MCPRegistrationUncertain onReview={data.reviewRegistration} />
      )}
      {view === "configured" && data.registration.receipt && (
        <MCPRegistrationCompletion
          receipt={data.registration.receipt}
          onDone={data.registration.dismiss}
          onUse={() => setAssignment(data.registration.receipt)}
        />
      )}
      <CatalogLoadError error={data.error} />
      {configured && builtinPages.list}
      {configured ? (
        <ConfiguredMCPServers
          canManage={canManage}
          servers={data.servers}
          loading={data.loading}
          isMobile={isMobile}
          onAdd={() => openEditor(null)}
          addDisabled={addDisabled}
          onUse={(server) =>
            setAssignment({
              workspaceId,
              definitionId: server.id,
              displayName: server.display_name,
            })
          }
          onEdit={openEditor}
          onToggle={(server) => void toggleServer(server)}
          onDelete={setDeleteTarget}
          onUsage={(server) => {
            const href = mcpCatalogUsageHref(workspaceId, server.id);
            if (href) router.push(href, { scroll: false });
          }}
        />
      ) : (
        <MCPMarketplaceView workspaceId={workspaceId} data={data} onSaved={finishRegistration} />
      )}
      {assignment && (
        <MCPAssignmentChooser receipt={assignment} onClose={() => setAssignment(null)} />
      )}
      <MCPUsageEntry workspaceId={workspaceId} data={data} />
      <DeleteMCPServerDialog
        target={canManage ? deleteTarget : null}
        deleting={deleting}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void deleteServer()}
      />
    </div>
  );
}
