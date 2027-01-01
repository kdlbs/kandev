"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import { useAppStore } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import type {
  EnvironmentSetupAgentResult,
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionInput,
} from "@/lib/api/domains/environment-setup-api";
import type { EnvironmentScriptTarget } from "@/lib/settings/environment-script-link";
import { useEnvironmentSetup } from "./use-environment-setup";
import {
  deriveSectionSetup,
  getFallbackAgentIds,
  getSetupStatusBadge,
} from "./environment-setup-section-model";
import { useSectionActions, useSectionMutation } from "./environment-setup-section-actions";

type AgentProfileLike = { id: string; enabled?: boolean; cli_passthrough?: boolean };

function useFallbackAgentIds(
  activeRunAgentIds: string[] | undefined,
  results: EnvironmentSetupAgentResult[],
  agentProfiles: AgentProfileLike[],
): string[] {
  return useMemo(() => {
    const agentIds = Array.from(
      new Set([...(activeRunAgentIds ?? []), ...results.map((result) => result.agent_profile_id)]),
    );
    return getFallbackAgentIds(agentProfiles, agentIds);
  }, [activeRunAgentIds, results, agentProfiles]);
}

function requestedScriptTarget(search: string) {
  const setupScript = new URLSearchParams(search).get("setup_script");
  if (!setupScript) return null;
  const target: EnvironmentScriptTarget =
    setupScript === "shared"
      ? { kind: "shared" }
      : { kind: "repository", repositoryId: setupScript };
  return { setupScript, target };
}

export function useEnvironmentSetupSectionModel(profileId: string, executorType: string) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const { items: secrets } = useSecrets("global", undefined, undefined, true);
  const agentProfiles = useAppStore((state) => state.agentProfiles.items);
  const { snapshot, revisions, revisionsLoaded, loading, loaded, error, actions } =
    useEnvironmentSetup(profileId, true);
  const [startOpen, setStartOpen] = useState(false);
  const [editorOpen, setEditorOpen] = useState(false);
  const [editorInitial, setEditorInitial] = useState<EnvironmentSetupRevision | null>(null);
  const [editorTarget, setEditorTarget] = useState<EnvironmentScriptTarget | undefined>();
  const [missingRepositoryScript, setMissingRepositoryScript] = useState(false);
  const openedScriptLink = useRef("");
  const [historyOpen, setHistoryOpen] = useState(false);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [proposalOpen, setProposalOpen] = useState(false);
  const setup = deriveSectionSetup(snapshot);
  useEffect(() => {
    if (!loaded || !snapshot || typeof window === "undefined") return;
    const request = requestedScriptTarget(window.location.search);
    if (!request) return;
    const { setupScript, target } = request;
    const key = `${profileId}:${setupScript}`;
    if (openedScriptLink.current === key) return;
    openedScriptLink.current = key;
    const initial = setup.active ?? snapshot.open_revision ?? null;
    const missing =
      target.kind === "repository" &&
      !initial?.repositories.some(
        (repository) => repository.repository_id === target.repositoryId && !repository.removed,
      );
    setEditorInitial(initial);
    setEditorTarget(missing ? { kind: "shared" } : target);
    setMissingRepositoryScript(missing);
    setEditorOpen(true);
  }, [loaded, profileId, setup.active, snapshot]);
  const isSSH = executorType === "ssh";
  const fallbackAgentIds = useFallbackAgentIds(
    setup.activeRun?.agent_profile_ids,
    setup.agentResults,
    agentProfiles,
  );
  const { busy, mutate } = useSectionMutation({ t, toast });
  const sectionActions = useSectionActions({
    actions,
    t,
    toast,
    mutate,
    revisionsLoaded,
    historyOpen,
    setHistoryOpen,
    setConfirmRemove,
  });
  const badge = getSetupStatusBadge(t, setup);
  const openManualEditor = (initial: EnvironmentSetupRevision | null) => {
    setEditorInitial(initial);
    setEditorTarget(undefined);
    setMissingRepositoryScript(false);
    setEditorOpen(true);
  };
  const saveRevision = async (input: EnvironmentSetupRevisionInput) => {
    await actions.createRevision(input);
    setEditorInitial(null);
    setEditorTarget(undefined);
    setMissingRepositoryScript(false);
    toast({ title: t("executors:environmentSetupProposalCreated"), variant: "success" });
  };
  return {
    snapshot,
    revisions,
    loading,
    loaded,
    error,
    badge,
    setup,
    isSSH,
    secrets,
    busy,
    sectionActions,
    startOpen,
    setStartOpen,
    editorOpen,
    setEditorOpen,
    editorInitial,
    editorTarget,
    missingRepositoryScript,
    historyOpen,
    confirmRemove,
    setConfirmRemove,
    proposalOpen,
    setProposalOpen,
    actions,
    fallbackAgentIds,
    openManualEditor,
    saveRevision,
  };
}
