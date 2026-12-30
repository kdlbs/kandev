"use client";

import { useCallback, useMemo } from "react";
import { useSessionCatalogRefresh } from "@/hooks/domains/session/use-session-catalog-refresh";
import { projectSessionModelChoices } from "./model-selector-catalog-refresh";
import type { useModelChangeHandlers } from "./model-selector-change-handlers";

type SelectionState = Pick<
  Parameters<typeof projectSessionModelChoices>[0],
  "modelOptions" | "configOptions" | "currentModel" | "providerModelIds"
> &
  ReturnType<typeof useModelChangeHandlers>;

export function useRefreshableModelSelection(sessionId: string | null, state: SelectionState) {
  const {
    currentModel,
    modelOptions: baseModelOptions,
    configOptions: baseConfigOptions,
    providerModelIds,
    handleModelChange,
    handleConfigChange,
    handleConfigurationApply,
  } = state;
  const refresh = useSessionCatalogRefresh(sessionId);
  const { modelOptions, configOptions, refreshModelIds } = useMemo(
    () =>
      projectSessionModelChoices({
        session: refresh.session,
        record: refresh.entry?.record,
        sourceOwner: refresh.sourceOwner,
        modelOptions: baseModelOptions,
        configOptions: baseConfigOptions,
        currentModel,
        providerModelIds,
        provider: refresh.entry?.provider,
      }),
    [
      refresh.session,
      refresh.entry?.record,
      refresh.sourceOwner,
      baseModelOptions,
      baseConfigOptions,
      currentModel,
      providerModelIds,
      refresh.entry?.provider,
    ],
  );
  const onModelChange = useCallback(
    (value: string) => {
      if (!sessionId) return;
      if (refreshModelIds.has(value)) {
        refresh.requestRefresh();
        return;
      }
      handleModelChange(sessionId, value);
    },
    [sessionId, handleModelChange, refreshModelIds, refresh.requestRefresh],
  );
  const onConfigChange = useCallback(
    (configId: string, value: string) => {
      if (!sessionId) return;
      handleConfigChange(sessionId, configId, value);
    },
    [sessionId, handleConfigChange],
  );
  const onConfigurationApply = useCallback(
    (selection: { model: string; configOptions: Record<string, string> }) => {
      if (!sessionId) return;
      if (refreshModelIds.has(selection.model)) {
        refresh.requestRefresh();
        return;
      }
      void handleConfigurationApply(sessionId, selection);
    },
    [sessionId, handleConfigurationApply, refreshModelIds, refresh.requestRefresh],
  );
  return {
    refresh,
    modelOptions,
    configOptions,
    onModelChange,
    onConfigChange,
    onConfigurationApply,
  };
}
