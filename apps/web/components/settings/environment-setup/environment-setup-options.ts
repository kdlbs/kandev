"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { listRepositories, listWorkspaces } from "@/lib/api/domains/workspace-api";
import { listWorkflows } from "@/lib/api/domains/kanban-api";
import { listWorkflowSteps } from "@/lib/api/domains/workflow-api";
import type { Repository, Workflow } from "@/lib/types/http";
import type { AgentProfileOption } from "@/lib/state/slices";

export type EnvironmentSetupAgentOption = AgentProfileOption & {
  workflowNames: string[];
};

export function useEnvironmentSetupWorkspaces(enabled: boolean) {
  const storeWorkspaces = useAppStore((s) => s.workspaces.items);
  const [workspaces, setWorkspaces] = useState(storeWorkspaces);
  useEffect(() => {
    if (!enabled) return;
    if (storeWorkspaces.length > 0) {
      setWorkspaces(storeWorkspaces);
      return;
    }
    let cancelled = false;
    listWorkspaces({ cache: "no-store" })
      .then((response) => {
        if (!cancelled) setWorkspaces(response.workspaces ?? []);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [enabled, storeWorkspaces]);
  return workspaces;
}

export function useWorkspaceRepositories(workspaceId: string | null, enabled: boolean) {
  const [repositories, setRepositories] = useState<Repository[]>([]);
  const [loading, setLoading] = useState(false);
  const requestSeq = useRef(0);
  useEffect(() => {
    const requestId = ++requestSeq.current;
    setRepositories([]);
    if (!workspaceId || !enabled) {
      setLoading(false);
      return;
    }
    setLoading(true);
    listRepositories(workspaceId, { includeScripts: false }, { cache: "no-store" })
      .then((response) => {
        if (requestId === requestSeq.current) setRepositories(response.repositories ?? []);
      })
      .catch(() => {
        if (requestId === requestSeq.current) setRepositories([]);
      })
      .finally(() => {
        if (requestId === requestSeq.current) setLoading(false);
      });
  }, [enabled, workspaceId]);
  return { repositories, loading };
}

export function useWorkflowAgentNames(workspaceId: string | null, enabled: boolean) {
  const [map, setMap] = useState<Record<string, string[]>>({});
  const requestSeq = useRef(0);
  useEffect(() => {
    const requestId = ++requestSeq.current;
    if (!workspaceId || !enabled) {
      setMap({});
      return;
    }
    listWorkflows(workspaceId, { cache: "no-store" })
      .then(async (response) => {
        const workflows: Workflow[] = response.workflows ?? [];
        const stepsByWorkflow = await Promise.all(
          workflows.map((workflow) =>
            listWorkflowSteps(workflow.id, { cache: "no-store" }).catch(() => null),
          ),
        );
        if (requestId !== requestSeq.current) return;
        const next: Record<string, string[]> = {};
        workflows.forEach((workflow, index) => {
          for (const step of stepsByWorkflow[index]?.steps ?? []) {
            if (!step.agent_profile_id || step.session_target) continue;
            const names = next[step.agent_profile_id] ?? [];
            if (!names.includes(workflow.name)) names.push(workflow.name);
            next[step.agent_profile_id] = names;
          }
        });
        setMap(next);
      })
      .catch(() => {
        if (requestId === requestSeq.current) setMap({});
      });
  }, [enabled, workspaceId]);
  return map;
}

export function buildEnvironmentSetupAgentOptions(
  profiles: AgentProfileOption[],
  workflowNamesByAgent: Record<string, string[]>,
): EnvironmentSetupAgentOption[] {
  return profiles
    .filter((profile) => profile.enabled !== false && !profile.cli_passthrough)
    .filter((profile) => profile.kind !== "dynamic")
    .map((profile) => ({
      ...profile,
      workflowNames: workflowNamesByAgent[profile.id] ?? [],
    }))
    .sort((a, b) => {
      if (a.workflowNames.length > 0 && b.workflowNames.length === 0) return -1;
      if (a.workflowNames.length === 0 && b.workflowNames.length > 0) return 1;
      return a.label.localeCompare(b.label);
    });
}

export function repositoryBranch(repository: Repository): string {
  return repository.default_branch || "main";
}

export function useAgentProfileOptions() {
  const profiles = useAppStore((s) => s.agentProfiles.items);
  return useMemo(() => profiles, [profiles]);
}
