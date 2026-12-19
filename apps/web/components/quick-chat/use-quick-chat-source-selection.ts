"use client";

import { useCallback, useMemo, useRef, useState } from "react";
import type {
  TaskRepoRow,
  TaskRemoteRepoRow,
  TaskWorkspaceSelection,
} from "@/components/task-create-dialog-types";
import type { MixedRepositoryChipsState } from "@/components/task-create-dialog-mixed-repository-types";
import type { NewRepositorySelection } from "@/components/task-create-dialog-repositories-state";
import { selectionsFromLastUsedSources } from "@/components/task-create-dialog-workspace-defaults";
import type { QuickChatLastUsedState } from "@/lib/state/slices/settings/types";
import { generateUUID } from "@/lib/utils";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";

function localSelections(selections: TaskWorkspaceSelection[]): TaskRepoRow[] {
  return selections.flatMap((selection) => {
    if (selection.kind !== "local") return [];
    const { kind: _kind, ...row } = selection;
    return [row];
  });
}

function remoteSelections(selections: TaskWorkspaceSelection[]): TaskRemoteRepoRow[] {
  return selections.flatMap((selection) => {
    if (selection.kind !== "remote") return [];
    const { kind: _kind, ...row } = selection;
    return [row];
  });
}

type SelectionArgs = {
  enabled: boolean;
  draft: QuickChatSetupDraft;
  lastUsed?: QuickChatLastUsedState;
  repositoryIds: string[];
};

function useSelectionUpdater(
  selections: TaskWorkspaceSelection[],
  onDraftChange: (patch: Partial<QuickChatSetupDraft>) => boolean | void,
) {
  const latestSelections = useRef(selections);
  latestSelections.current = selections;
  return useCallback(
    (update: (current: TaskWorkspaceSelection[]) => TaskWorkspaceSelection[]) => {
      const next = update(latestSelections.current);
      latestSelections.current = next;
      onDraftChange({ workspaceSources: next, repositoriesExplicit: true });
    },
    [onDraftChange],
  );
}

function useSelectionActions(
  repositoryIds: string[],
  updateSelections: (
    update: (current: TaskWorkspaceSelection[]) => TaskWorkspaceSelection[],
  ) => void,
) {
  const updateLocalSelection = useCallback(
    (key: string, patch: Partial<TaskRepoRow>) =>
      updateSelections((current) =>
        current.map((selection) =>
          selection.kind === "local" && selection.key === key
            ? { ...selection, ...patch }
            : selection,
        ),
      ),
    [updateSelections],
  );
  const updateRemoteSelection = useCallback(
    (key: string, patch: Partial<TaskRemoteRepoRow>) =>
      updateSelections((current) =>
        current.map((selection) =>
          selection.kind === "remote" && selection.key === key
            ? { ...selection, ...patch }
            : selection,
        ),
      ),
    [updateSelections],
  );
  const appendRepositorySelection = useCallback(
    (selection: NewRepositorySelection) => {
      const key = generateUUID();
      updateSelections((current) => [...current, { ...selection, key } as TaskWorkspaceSelection]);
      return key;
    },
    [updateSelections],
  );
  const appendFolderSelection = useCallback(
    (selection: Omit<Extract<TaskWorkspaceSelection, { kind: "folder" }>, "key">) => {
      const key = generateUUID();
      updateSelections((current) => [...current, { ...selection, key }]);
      return key;
    },
    [updateSelections],
  );
  const removeSelection = useCallback(
    (key: string) =>
      updateSelections((current) => current.filter((selection) => selection.key !== key)),
    [updateSelections],
  );
  const addRepository = useCallback(
    () => appendRepositorySelection({ kind: "local", branch: "" }),
    [appendRepositorySelection],
  );
  const addRemoteRepository = useCallback(
    () => appendRepositorySelection({ kind: "remote", url: "", branch: "", source: "paste" }),
    [appendRepositorySelection],
  );
  const updateRepositoryFromPicker = useCallback(
    (key: string, value: string) => {
      const repositoryId = repositoryIds.includes(value) ? value : undefined;
      const selection = repositoryId
        ? { repositoryId, localPath: undefined }
        : { repositoryId: undefined, localPath: value };
      updateLocalSelection(key, {
        ...selection,
        branch: "",
        baseBranch: undefined,
        branchPolicyId: undefined,
        checkoutSource: undefined,
        expectedOrigin: undefined,
        remoteBranches: undefined,
      });
    },
    [repositoryIds, updateLocalSelection],
  );
  const setRepositorySelections = useCallback(
    (next: TaskWorkspaceSelection[]) => updateSelections(() => next),
    [updateSelections],
  );
  return {
    updateLocalSelection,
    updateRemoteSelection,
    appendRepositorySelection,
    appendFolderSelection,
    removeSelection,
    addRepository,
    addRemoteRepository,
    updateRepositoryFromPicker,
    setRepositorySelections,
  };
}

export function useQuickChatSourceSelection(
  args: SelectionArgs & { onDraftChange: (patch: Partial<QuickChatSetupDraft>) => boolean | void },
) {
  const [remoteProviderReadiness, setRemoteProviderReadiness] = useState<
    MixedRepositoryChipsState["remoteProviderReadiness"]
  >({});
  const [currentLocalBranch, setCurrentLocalBranch] = useState("");
  const [currentLocalBranchLoading, setCurrentLocalBranchLoading] = useState(false);
  const [branchValidation, setBranchValidation] = useState<
    Record<string, "checking" | "valid" | "invalid">
  >({});
  const rememberedSelections = useMemo(
    () => selectionsFromLastUsedSources(args.lastUsed?.workspaceSources),
    [args.lastUsed?.workspaceSources],
  );
  const selections = useMemo(() => {
    if (!args.enabled) return [];
    if (args.draft.repositoriesExplicit) return args.draft.workspaceSources;
    return rememberedSelections;
  }, [
    args.draft.repositoriesExplicit,
    args.draft.workspaceSources,
    args.enabled,
    rememberedSelections,
  ]);
  const rows = useMemo(() => localSelections(selections), [selections]);
  const remoteRows = useMemo(() => remoteSelections(selections), [selections]);
  const updateSelections = useSelectionUpdater(selections, args.onDraftChange);
  const actions = useSelectionActions(args.repositoryIds, updateSelections);
  const reportBranchValidation = useCallback(
    (key: string, state: "checking" | "valid" | "invalid") =>
      setBranchValidation((current) =>
        current[key] === state ? current : { ...current, [key]: state },
      ),
    [],
  );
  return {
    selections,
    rows,
    remoteRows,
    remoteProviderReadiness,
    setRemoteProviderReadiness,
    currentLocalBranch,
    setCurrentLocalBranch,
    currentLocalBranchLoading,
    setCurrentLocalBranchLoading,
    branchValidation,
    reportBranchValidation,
    ...actions,
  };
}
