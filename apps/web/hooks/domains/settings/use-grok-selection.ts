"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { resolveAgentModelConfig } from "@/lib/api/domains/settings-api";
import type { AgentProfile } from "@/lib/types/agent-profile";
import type { ModelEntry } from "@/lib/types/http";
import {
  GROK_AGENT_NAME,
  matchGrokOptions,
  migrateCursorModel,
  type ModelSelection,
} from "@/components/settings/grok-profile-migration";

export type GrokSelectionInput = {
  source: AgentProfile | null;
  currentModel: string;
  /** Null until the account's model list is known. */
  models: ModelEntry[] | null;
  onApply: (selection: { model: string; configOptions: Record<string, string> }) => void;
};

async function resolveOptions(selection: ModelSelection) {
  const names = Object.keys(selection.options);
  if (names.length === 0) return { applied: {}, dropped: [] };
  try {
    const response = await resolveAgentModelConfig(GROK_AGENT_NAME, { model: selection.model });
    if (response.status === "ok") {
      return matchGrokOptions(selection.options, response.config_options ?? []);
    }
  } catch {
    // The model still applies; its options are reported as not copied.
  }
  return { applied: {}, dropped: names };
}

/** Applies an exactly matching model once and returns the options left behind. */
export function useGrokSelection({ source, currentModel, models, onApply }: GrokSelectionInput) {
  const selection = useMemo(
    () => (source ? migrateCursorModel(source.model, source.configOptions) : null),
    [source],
  );
  const offered = selection && models ? models.some((m) => m.id === selection.model) : undefined;
  const [dropped, setDropped] = useState<string[] | null>(null);
  const applied = useRef(false);
  const currentModelRef = useRef(currentModel);
  currentModelRef.current = currentModel;
  const onApplyRef = useRef(onApply);
  onApplyRef.current = onApply;

  // A refreshed catalog or source makes a pending answer outdated.
  useEffect(() => {
    if (!selection || offered !== true || applied.current) return;
    let outdated = false;
    void resolveOptions(selection).then((result) => {
      // A model chosen while the options loaded is the user's decision.
      if (outdated || currentModelRef.current) return;
      applied.current = true;
      setDropped(result.dropped);
      onApplyRef.current({ model: selection.model, configOptions: result.applied });
    });
    return () => {
      outdated = true;
    };
  }, [selection, offered, models]);

  const droppedOptions = offered === false ? Object.keys(selection?.options ?? {}) : dropped;
  return { selection, offered, droppedOptions: droppedOptions ?? [] };
}
