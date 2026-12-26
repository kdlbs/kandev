"use client";

import { useEffect, useState } from "react";
import { ApiError } from "@/lib/api/client";
import { environmentSetupErrorMessage } from "@/lib/settings/environment-setup-errors";
import type {
  EnvironmentSetupRun,
  StartEnvironmentSetupRunRequest,
} from "@/lib/api/domains/environment-setup-api";
import type { Repository } from "@/lib/types/http";
import type { useTranslation } from "react-i18next";
import {
  repositoryBranch,
  useWorkflowAgentNames,
  useWorkspaceRepositories,
  type EnvironmentSetupAgentOption,
} from "./environment-setup-options";
import { isCredentialUsable, type AgentCredentialState } from "./use-agent-credential-states";

export type SetupWorkspaceOption = { id: string; name: string };
type SetupTranslator = ReturnType<typeof useTranslation>["t"];

function initialWorkspaceId(
  workspaces: SetupWorkspaceOption[],
  defaultWorkspaceId?: string | null,
): string {
  return (
    workspaces.find((workspace) => workspace.id === defaultWorkspaceId)?.id ??
    workspaces[0]?.id ??
    ""
  );
}

export function useSetupDialogWorkspace({
  open,
  workspaces,
  defaultWorkspaceId,
}: {
  open: boolean;
  workspaces: SetupWorkspaceOption[];
  defaultWorkspaceId?: string | null;
}) {
  const [workspaceId, setWorkspaceId] = useState("");
  const [selectedRepos, setSelectedRepos] = useState<Record<string, string>>({});
  useEffect(() => {
    if (!open) return;
    setWorkspaceId(initialWorkspaceId(workspaces, defaultWorkspaceId));
    setSelectedRepos({});
    // Reset only when the dialog opens. Selection changes inside stay local.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  useEffect(() => {
    if (!open || workspaceId) return;
    const initial = initialWorkspaceId(workspaces, defaultWorkspaceId);
    if (initial) setWorkspaceId(initial);
  }, [defaultWorkspaceId, open, workspaceId, workspaces]);
  const { repositories, loading: repositoriesLoading } = useWorkspaceRepositories(
    workspaceId || null,
    open,
  );
  const workflowNames = useWorkflowAgentNames(workspaceId || null, open);
  const changeWorkspace = (nextWorkspaceId: string) => {
    setWorkspaceId(nextWorkspaceId);
    setSelectedRepos({});
  };
  const toggleRepo = (repository: Repository, checked: boolean) => {
    setSelectedRepos((prev) => {
      const next = { ...prev };
      if (checked) next[repository.id] = repositoryBranch(repository);
      else delete next[repository.id];
      return next;
    });
  };
  const setBranch = (repositoryId: string, branch: string) => {
    setSelectedRepos((prev) => ({ ...prev, [repositoryId]: branch }));
  };
  return {
    workspaceId,
    selectedRepos,
    repositories,
    repositoriesLoading,
    workflowNames,
    changeWorkspace,
    toggleRepo,
    setBranch,
  };
}

export function useSetupDialogAgents({
  open,
  options,
}: {
  open: boolean;
  options: EnvironmentSetupAgentOption[];
}) {
  const [setupAgentId, setSetupAgentId] = useState("");
  const [testAgents, setTestAgents] = useState<string[]>([]);
  const [instructions, setInstructions] = useState("");
  useEffect(() => {
    if (!open) return;
    setTestAgents([]);
    setInstructions("");
    setSetupAgentId(options[0]?.id ?? "");
    // Reset only when the dialog opens; options changes must not wipe edits.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  useEffect(() => {
    if (!open) return;
    if (!options.some((option) => option.id === setupAgentId)) {
      setSetupAgentId(options[0]?.id ?? "");
    }
  }, [open, options, setupAgentId]);
  const toggleTestAgent = (id: string, checked: boolean) => {
    setTestAgents((prev) =>
      checked ? [...new Set([...prev, id])] : prev.filter((value) => value !== id),
    );
  };
  return {
    setupAgentId,
    setSetupAgentId,
    testAgents,
    toggleTestAgent,
    instructions,
    setInstructions,
  };
}

export function useSetupDialogActions({
  open,
  workspaceId,
  setupAgentId,
  testAgents,
  selectedRepos,
  instructions,
  credentialState,
  activeRun,
  onStart,
  onOpenChange,
  onCancelRun,
  t,
}: {
  open: boolean;
  workspaceId: string;
  setupAgentId: string;
  testAgents: string[];
  selectedRepos: Record<string, string>;
  instructions: string;
  credentialState: AgentCredentialState | undefined;
  activeRun?: EnvironmentSetupRun;
  onStart: (input: StartEnvironmentSetupRunRequest) => Promise<unknown>;
  onOpenChange: (open: boolean) => void;
  onCancelRun?: (runId: string) => Promise<unknown>;
  t: SetupTranslator;
}) {
  const [confirmReplace, setConfirmReplace] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!open) return;
    setConfirmReplace(false);
    setSubmitting(false);
    setError(null);
  }, [open]);
  const repoEntries = Object.entries(selectedRepos);
  const canSubmit =
    Boolean(workspaceId) &&
    Boolean(setupAgentId) &&
    isCredentialUsable(credentialState) &&
    repoEntries.length > 0 &&
    (!activeRun || confirmReplace) &&
    !submitting;
  const submit = async () => {
    if (!canSubmit) return;
    setSubmitting(true);
    setError(null);
    try {
      await onStart({
        workspace_id: workspaceId,
        repositories: repoEntries.map(([repositoryId, baseBranch]) => ({
          repository_id: repositoryId,
          base_branch: baseBranch.trim() || "main",
        })),
        agent_profile_id: setupAgentId,
        agent_profile_ids: testAgents,
        extra_instructions: instructions.trim() || undefined,
        replace: Boolean(activeRun),
      });
      onOpenChange(false);
    } catch (err) {
      if (err instanceof ApiError && err.errorCode === "run_active") {
        setError(t("executors:environmentSetupRunAlreadyActive"));
      } else {
        setError(environmentSetupErrorMessage(err, t));
      }
    } finally {
      setSubmitting(false);
    }
  };
  const cancelActiveRun = async () => {
    if (!activeRun || !onCancelRun) return;
    setSubmitting(true);
    try {
      await onCancelRun(activeRun.id);
    } catch (err) {
      setError(environmentSetupErrorMessage(err, t));
    } finally {
      setSubmitting(false);
    }
  };
  return {
    confirmReplace,
    setConfirmReplace,
    submitting,
    error,
    canSubmit,
    submit,
    cancelActiveRun,
  };
}
