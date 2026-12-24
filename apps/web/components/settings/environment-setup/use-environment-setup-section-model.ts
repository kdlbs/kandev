"use client";

import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import { useAppStore } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import type {
  EnvironmentSetupAgentResult,
  EnvironmentSetupRevision,
  EnvironmentSetupRevisionInput,
} from "@/lib/api/domains/environment-setup-api";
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
  const [historyOpen, setHistoryOpen] = useState(false);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [proposalOpen, setProposalOpen] = useState(false);
  const setup = deriveSectionSetup(snapshot);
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
    setEditorOpen(true);
  };
  const saveRevision = async (input: EnvironmentSetupRevisionInput) => {
    await actions.createRevision(input);
    setEditorInitial(null);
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
