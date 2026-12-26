"use client";

import { useState, type Dispatch, type SetStateAction } from "react";
import type { useTranslation } from "react-i18next";
import type { useToast } from "@/components/toast-provider";
import type {
  EnvironmentSetupRevision,
  EnvironmentSetupSecretBinding,
} from "@/lib/api/domains/environment-setup-api";
import { environmentSetupErrorMessage } from "@/lib/settings/environment-setup-errors";
import type { useEnvironmentSetup } from "./use-environment-setup";

type SetupActions = ReturnType<typeof useEnvironmentSetup>["actions"];
type SetupToast = ReturnType<typeof useToast>["toast"];
type SetupTranslator = ReturnType<typeof useTranslation>["t"];
type Mutate = (
  key: string,
  action: () => Promise<unknown>,
  successTitle?: string,
) => Promise<boolean>;

export function useSectionMutation({ t, toast }: { t: SetupTranslator; toast: SetupToast }) {
  const [busy, setBusy] = useState<string | null>(null);
  const mutate: Mutate = async (key, action, successTitle) => {
    setBusy(key);
    try {
      await action();
      if (successTitle) toast({ title: successTitle, variant: "success" });
      return true;
    } catch (err) {
      toast({ title: environmentSetupErrorMessage(err, t), variant: "error" });
      return false;
    } finally {
      setBusy(null);
    }
  };
  return { busy, mutate };
}

function useSectionRevisionActions({
  actions,
  t,
  toast,
  mutate,
  setHistoryOpen,
  setConfirmRemove,
}: {
  actions: SetupActions;
  t: SetupTranslator;
  toast: SetupToast;
  mutate: Mutate;
  setHistoryOpen: Dispatch<SetStateAction<boolean>>;
  setConfirmRemove: (value: boolean) => void;
}) {
  const notifyCheckStarted = () =>
    toast({ title: t("executors:environmentSetupCheckStarted"), variant: "success" });
  const approveProposal = async (
    revisionId: string,
    digest: string,
    bindings: EnvironmentSetupSecretBinding[],
  ) => {
    await actions.approve(revisionId, digest, bindings);
    notifyCheckStarted();
  };
  const checkAgain = async (open: EnvironmentSetupRevision) => {
    try {
      await actions.approve(open.id, open.digest, open.secret_bindings);
      notifyCheckStarted();
    } catch {
      // The hook exposes the localized error in the card.
    }
  };
  const requestChanges = async (revisionId: string, message: string) => {
    await actions.requestChanges(revisionId, message);
    toast({ title: t("executors:environmentSetupChangesSent"), variant: "success" });
  };
  const startFromRevision = async (revisionId: string) => {
    const ok = await mutate(
      "from-source",
      () =>
        actions.createRevision({
          shared_script: "",
          repositories: [],
          required_secrets: [],
          source_revision_id: revisionId,
          summary: "",
        }),
      t("executors:environmentSetupProposalCreated"),
    );
    if (ok) setHistoryOpen(false);
  };
  const removeSetup = () =>
    mutate(
      "remove",
      async () => {
        await actions.removeSetup();
        setConfirmRemove(false);
      },
      t("executors:environmentSetupRemoved"),
    );
  return { approveProposal, checkAgain, requestChanges, startFromRevision, removeSetup };
}

function useSectionCheckActions({
  actions,
  t,
  mutate,
}: {
  actions: SetupActions;
  t: SetupTranslator;
  mutate: Mutate;
}) {
  const startCheckAgain = () =>
    mutate(
      "check-again",
      () => actions.startCheck({ kind: "verify" }),
      t("executors:environmentSetupCheckStarted"),
    );
  const testAgent = (agentProfileId: string) =>
    mutate(
      `test-${agentProfileId}`,
      () => actions.startCheck({ kind: "agents", agent_profile_ids: [agentProfileId] }),
      t("executors:environmentSetupAgentCheckStarted"),
    );
  const testAllAgents = (agentIds: string[]) =>
    mutate(
      "test-all",
      () => actions.startCheck({ kind: "agents", agent_profile_ids: agentIds }),
      t("executors:environmentSetupAgentCheckStarted"),
    );
  const retryCleanup = (checkId: string) =>
    mutate("retry-cleanup", () => actions.retryCleanup(checkId));
  const cancelCheck = (checkId: string) =>
    mutate(
      "cancel-check",
      () => actions.cancelCheck(checkId),
      t("executors:environmentSetupCheckStopped"),
    );
  const cancelRun = (runId: string) =>
    mutate("cancel-run", () => actions.cancelRun(runId), t("executors:environmentSetupRunStopped"));
  const retryRunCleanup = (runId: string) =>
    mutate("retry-run-cleanup", () => actions.retryRunCleanup(runId));
  return {
    startCheckAgain,
    testAgent,
    testAllAgents,
    retryCleanup,
    cancelCheck,
    cancelRun,
    retryRunCleanup,
  };
}

export function useSectionActions({
  actions,
  t,
  toast,
  mutate,
  revisionsLoaded,
  historyOpen,
  setHistoryOpen,
  setConfirmRemove,
}: {
  actions: SetupActions;
  t: SetupTranslator;
  toast: SetupToast;
  mutate: Mutate;
  revisionsLoaded: boolean;
  historyOpen: boolean;
  setHistoryOpen: Dispatch<SetStateAction<boolean>>;
  setConfirmRemove: (value: boolean) => void;
}) {
  const revisionActions = useSectionRevisionActions({
    actions,
    t,
    toast,
    mutate,
    setHistoryOpen,
    setConfirmRemove,
  });
  const checkActions = useSectionCheckActions({ actions, t, mutate });
  const toggleHistory = async () => {
    if (!historyOpen && !revisionsLoaded) await actions.loadRevisions();
    setHistoryOpen((value) => !value);
  };
  return { ...revisionActions, ...checkActions, toggleHistory };
}
