"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { normalizeSettingsPath } from "@/lib/routing/path";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { IconChevronRight, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { SettingsFieldLabel } from "@/components/settings/settings-typography";
import { SettingsGroup } from "@/components/settings/settings-group";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import Link from "@/components/routing/app-link";
import { mapWorkspaceItem } from "@/lib/routing/route-bootstrap";
import { createWorkspaceAction } from "@/app/actions/workspaces";
import { useRequest } from "@/lib/http/use-request";
import { useToast } from "@/components/toast-provider";
import { RequestIndicator } from "@/components/request-indicator";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import {
  useWorkspaceSectionCounts,
  workspaceResourceSummary,
} from "@/components/settings/workspaces/workspace-section-links";
import {
  ActiveWorkspaceBadge,
  workspaceSettingsHref,
} from "@/components/settings/workspaces/workspace-settings-shell";
import { orderWorkspacesForDisplay } from "@/lib/settings/workspace-display-order";
import type { WorkspaceState } from "@/lib/state/slices";

import { useFeature } from "@/hooks/domains/features/use-feature";
import { useWorkspaceClone } from "@/hooks/domains/workspace/use-workspace-clone";
import { WorkspaceActionsMenu } from "@/components/settings/workspaces/workspace-actions-menu";
import { WorkspaceCloneDialog } from "@/components/settings/workspaces/workspace-clone-dialog";

type Workspace = WorkspaceState["items"][number];

type AddWorkspaceFormProps = {
  newWorkspaceName: string;
  onNameChange: (value: string) => void;
  onSubmit: (e: React.FormEvent) => void;
  onCancel: () => void;
  isLoading: boolean;
  status: "idle" | "loading" | "success" | "error";
};

function AddWorkspaceForm({
  newWorkspaceName,
  onNameChange,
  onSubmit,
  onCancel,
  isLoading,
  status,
}: AddWorkspaceFormProps) {
  const { t } = useTranslation();
  return (
    <form onSubmit={onSubmit} className="space-y-4 py-3">
      <div className="space-y-2">
        <SettingsFieldLabel htmlFor="workspace-name">
          {t("workspaces:workspaceName")}
        </SettingsFieldLabel>
        <Input
          id="workspace-name"
          value={newWorkspaceName}
          onChange={(e) => onNameChange(e.target.value)}
          placeholder={t("workspaces:workspaceNamePlaceholder")}
          required
          autoFocus
        />
      </div>
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t("common:cancel")}
        </Button>
        <div className="flex items-center gap-2">
          <RequestIndicator status={status} />
          <Button type="submit" disabled={isLoading}>
            {t("workspaces:addWorkspace")}
          </Button>
        </div>
      </div>
    </form>
  );
}

function WorkspaceListItem({
  workspace,
  onClone,
}: {
  workspace: Workspace;
  onClone: (workspace: Workspace) => void;
}) {
  const { t } = useTranslation();
  const activeId = useAppStore((s) => s.workspaces.activeId);
  const isActive = workspace.id === activeId;
  const { counts } = useWorkspaceSectionCounts(workspace.id);
  const canvasesEnabled = useFeature("canvases");
  const coordinatorEnabled = useFeature("coordinator");
  const summary = workspaceResourceSummary(t, counts, canvasesEnabled, coordinatorEnabled);
  return (
    <div
      className="relative flex min-h-11 items-center gap-3 py-3"
      data-testid="workspace-list-item"
      data-settings-row="true"
    >
      <Link
        href={workspaceSettingsHref(workspace.id, "overview")}
        aria-label={workspace.name}
        className="absolute inset-0 rounded-md"
        data-testid="workspace-overview-link"
      />
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 items-center gap-2">
          <h4 className="truncate text-sm font-medium">{workspace.name}</h4>
          {isActive && <ActiveWorkspaceBadge />}
        </div>
        {summary && (
          <p
            className="mt-0.5 truncate text-xs text-muted-foreground"
            data-testid="workspace-resource-summary"
          >
            {summary}
          </p>
        )}
      </div>
      <WorkspaceActionsMenu workspace={workspace} onClone={onClone} />
      <IconChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
    </div>
  );
}

export function WorkspacesPageClient() {
  const items = useAppStore((state) => state.workspaces.items);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const storeApi = useAppStoreApi();
  const [isAdding, setIsAdding] = useState(false);
  const [newWorkspaceName, setNewWorkspaceName] = useState("");
  const createRequest = useRequest(createWorkspaceAction);
  const { toast } = useToast();
  const { t } = useTranslation();
  const orderedItems = orderWorkspacesForDisplay(items, activeWorkspaceId);
  const clone = useWorkspaceClone(t);
  const router = useRouter();
  const searchParams = useSearchParams();

  // The workspace picker opens this page with `?new=1`. Open the form and drop
  // the flag from the live entry so reload and Back do not reopen it. Reading
  // the live URL (not the render snapshot) keeps a concurrent navigation safe.
  useEffect(() => {
    if (searchParams.get("new") !== "1") return;
    const livePathname = window.location.pathname;
    const live = new URLSearchParams(window.location.search);
    if (normalizeSettingsPath(livePathname) !== "/settings/workspaces" || live.get("new") !== "1")
      return;
    setIsAdding(true);
    live.delete("new");
    const query = live.toString();
    router.replace(`${livePathname}${query ? `?${query}` : ""}${window.location.hash}`, {
      scroll: false,
    });
  }, [router, searchParams]);

  // Back and Forward between consumed creation entries can have identical
  // pathname and search, so the query effect above does not rerun. The history
  // traversal still fires popstate; return to the closed list for it.
  useEffect(() => {
    const closeFormOnHistoryNavigation = () => setIsAdding(false);
    window.addEventListener("popstate", closeFormOnHistoryNavigation);
    return () => window.removeEventListener("popstate", closeFormOnHistoryNavigation);
  }, []);

  const handleAddWorkspace = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newWorkspaceName.trim()) return;
    try {
      const created = await createRequest.run({ name: newWorkspaceName.trim() });
      const current = storeApi.getState();
      current.setWorkspaces([
        mapWorkspaceItem(created),
        ...current.workspaces.items.filter((workspace) => workspace.id !== created.id),
      ]);
      setNewWorkspaceName("");
      setIsAdding(false);
    } catch (error) {
      toast({
        title: t("workspaces:failedToCreateWorkspace"),
        description: error instanceof Error ? error.message : t("common:requestFailed"),
        variant: "error",
      });
    }
  };

  return (
    <div className="space-y-6">
      <SettingsPageHeader
        title={t("common:workspaces")}
        description={t("workspaces:manageYourWorkspacesAndWorkflows")}
        actions={
          <Button className={settingsActionClassName()} onClick={() => setIsAdding(true)}>
            <IconPlus className="mr-2 h-4 w-4" />
            {t("workspaces:addWorkspace")}
          </Button>
        }
      />

      <SettingsGroup
        title={t("common:workspaces")}
        showHeader={false}
        contentClassName="divide-y-0"
      >
        {isAdding && (
          <AddWorkspaceForm
            newWorkspaceName={newWorkspaceName}
            onNameChange={setNewWorkspaceName}
            onSubmit={handleAddWorkspace}
            onCancel={() => setIsAdding(false)}
            isLoading={createRequest.isLoading}
            status={createRequest.status}
          />
        )}

        {orderedItems.map((workspace: Workspace) => (
          <WorkspaceListItem key={workspace.id} workspace={workspace} onClone={clone.open} />
        ))}

        {orderedItems.length === 0 && (
          <p className="py-8 text-center text-sm text-muted-foreground">
            {t("workspaces:noWorkspacesConfigured")}
          </p>
        )}
      </SettingsGroup>
      <WorkspaceCloneDialog flow={clone} />
    </div>
  );
}
