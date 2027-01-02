"use client";

import { useEffect, useState } from "react";
import { listAutomations } from "@/lib/api/domains/automation-api";
import { listWorkflows } from "@/lib/api/domains/kanban-api";
import { listRepositories } from "@/lib/api/domains/workspace-api";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import { listWorkspaceCanvases } from "@/lib/api/domains/canvas-api";
import { fetchGitHubStatus } from "@/lib/api/domains/github-auth-api";
import { getGitLabConfig } from "@/lib/api/domains/gitlab-api";
import { getJiraConfig } from "@/lib/api/domains/jira-api";
import { getLinearConfig } from "@/lib/api/domains/linear-api";
import { listSentryInstances } from "@/lib/api/domains/sentry-api";
import { useFeature } from "@/hooks/domains/features/use-feature";
import type { TFunction } from "i18next";
import {
  getWorkspaceSettingsTabs,
  workspaceSettingsTabSpec,
  type WorkspaceSettingsTab,
} from "@/lib/settings/workspace-settings-tabs";

export type SectionCounts = {
  repositories?: number;
  workflows?: number;
  integrations?: number;
  automations?: number;
  secrets?: number;
  canvases?: number;
};

// One probe per integration service; counts the ones configured/connected for
// this workspace. There is no aggregate endpoint, but the probes are tiny
// config GETs and workspaces are few.
async function countConfiguredIntegrations(workspaceId: string): Promise<number> {
  const probes: Array<Promise<boolean>> = [
    fetchGitHubStatus(workspaceId).then((status) => !!status.authenticated),
    getGitLabConfig({ workspaceId }).then((config) => config !== null),
    getJiraConfig({ workspaceId }).then((config) => config !== null),
    getLinearConfig({ workspaceId }).then((config) => config !== null),
    listSentryInstances(workspaceId).then((instances) => instances.length > 0),
  ];
  const results = await Promise.allSettled(probes);
  return results.filter((result) => result.status === "fulfilled" && result.value).length;
}

/**
 * Lazy per-workspace counts for the list page's rows. Fetched client-side per
 * row: workspaces are few and the lists are small, so a burst of parallel
 * requests per row beats a dedicated summary endpoint for now. Each count
 * lands as soon as its request resolves — one slow endpoint (the integration
 * probes can wait on external services) must not hold the others hostage.
 * `settled` flips once every probe finished, fulfilled or not.
 */
export function useWorkspaceSectionCounts(workspaceId: string): {
  counts: SectionCounts;
  settled: boolean;
} {
  const [counts, setCounts] = useState<SectionCounts>({});
  const [settled, setSettled] = useState(false);
  const canvasesEnabled = useFeature("canvases");

  useEffect(() => {
    let cancelled = false;
    setCounts({});
    setSettled(false);
    const apply = (patch: SectionCounts) => {
      if (!cancelled) setCounts((prev) => ({ ...prev, ...patch }));
    };
    // The backend serializes empty lists as null — count defensively.
    const probes = [
      listRepositories(workspaceId)
        .then((res) => apply({ repositories: (res.repositories ?? []).length }))
        .catch(() => undefined),
      listWorkflows(workspaceId)
        .then((res) => apply({ workflows: (res.workflows ?? []).length }))
        .catch(() => undefined),
      listAutomations(workspaceId)
        .then((automations) => apply({ automations: (automations ?? []).length }))
        .catch(() => undefined),
      countConfiguredIntegrations(workspaceId)
        .then((integrations) => apply({ integrations }))
        .catch(() => undefined),
      listSecrets({ scope: "workspace", workspaceId })
        .then((secrets) => apply({ secrets: (secrets ?? []).length }))
        .catch(() => undefined),
      ...(canvasesEnabled
        ? [
            listWorkspaceCanvases(workspaceId)
              .then((response) =>
                apply({
                  canvases: (response.canvases ?? []).filter(
                    (canvas) =>
                      canvas.status === "active" && canvas.active_release_status === "valid",
                  ).length,
                }),
              )
              .catch(() => undefined),
          ]
        : []),
    ];
    void Promise.allSettled(probes).then(() => {
      if (!cancelled) setSettled(true);
    });
    return () => {
      cancelled = true;
    };
  }, [canvasesEnabled, workspaceId]);

  return { counts, settled };
}

type SectionStat = {
  key: keyof SectionCounts;
  tab: WorkspaceSettingsTab;
};

// Name and mark come from the tab table, so a tile and the tab it opens cannot
// end up labelled or marked differently.
function workspaceSectionStats(
  canvasesEnabled: boolean,
  coordinatorEnabled: boolean,
): SectionStat[] {
  return getWorkspaceSettingsTabs(canvasesEnabled, coordinatorEnabled)
    .filter(({ tab }) => tab !== "overview")
    .map(({ tab }) => ({ key: tab as keyof SectionCounts, tab }));
}

/**
 * One-line summary of a workspace's non-empty resources. Loading and failed
 * probes stay undefined and are omitted rather than shown as zeroes.
 */
export function workspaceResourceSummary(
  t: TFunction,
  counts: SectionCounts,
  canvasesEnabled: boolean,
  coordinatorEnabled: boolean,
): string {
  return workspaceSectionStats(canvasesEnabled, coordinatorEnabled)
    .map(({ key, tab }) => ({ count: counts[key], tab }))
    .filter(({ count }) => typeof count === "number" && count > 0)
    .map(({ count, tab }) =>
      t("workspaces:resourceSummary", {
        label: t(workspaceSettingsTabSpec(tab).labelKey),
        value: count,
      }),
    )
    .join(" \u00b7 ");
}
