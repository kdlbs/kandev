"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useRouter } from "@/lib/routing/client-router";
import { runWithNavigationBlockerBypassed } from "@/lib/routing/navigation-guard";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { resolveAgentModelConfig } from "@/lib/api/domains/settings-api";
import type { AgentProfile } from "@/lib/types/agent-profile";
import type { ModelEntry } from "@/lib/types/http";
import {
  GROK_AGENT_NAME,
  matchGrokOptions,
  migrateCursorModel,
  omittedSettingKeys,
  type ModelSelection,
} from "./grok-profile-migration";

type Props = {
  /** Null when the requested source is missing or is not a Cursor profile. */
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
function useGrokSelection({ source, currentModel, models, onApply }: Props) {
  const selection = useMemo(
    () => (source ? migrateCursorModel(source.model, source.configOptions) : null),
    [source],
  );
  const offered = selection && models ? models.some((m) => m.id === selection.model) : undefined;
  const [dropped, setDropped] = useState<string[] | null>(null);
  const started = useRef(false);
  const mounted = useRef(false);
  const currentModelRef = useRef(currentModel);
  currentModelRef.current = currentModel;
  const onApplyRef = useRef(onApply);
  onApplyRef.current = onApply;

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  useEffect(() => {
    if (!selection || offered !== true || started.current) return;
    started.current = true;
    void resolveOptions(selection).then((result) => {
      // A model chosen while the options loaded is the user's decision.
      if (!mounted.current || currentModelRef.current) return;
      setDropped(result.dropped);
      onApplyRef.current({ model: selection.model, configOptions: result.applied });
    });
  }, [selection, offered]);

  const droppedOptions = offered === false ? Object.keys(selection?.options ?? {}) : dropped;
  return { selection, offered, droppedOptions: droppedOptions ?? [] };
}

export function GrokMigrationPanel(props: Props) {
  const { t } = useTranslation();
  const router = useRouter();
  const { source, currentModel, models } = props;
  const { selection, offered, droppedOptions } = useGrokSelection(props);
  const omitted = source ? omittedSettingKeys(source) : [];
  const hasOmissions = omitted.length > 0 || droppedOptions.length > 0;

  return (
    <div className="space-y-2 rounded-md border p-3 text-sm" data-testid="grok-migration-panel">
      {source ? (
        <>
          <p className="font-medium break-words">
            {t("agents:grokMigrationTitle", { name: source.name })}
          </p>
          <p className="text-muted-foreground">{t("agents:grokMigrationIntro")}</p>
        </>
      ) : (
        <p role="status">{t("agents:grokMigrationUnavailable")}</p>
      )}
      {source && !models && <p role="status">{t("agents:grokMigrationWaiting")}</p>}
      {offered === false && !currentModel && (
        <p role="alert" className="break-words text-destructive">
          {t("agents:grokMigrationReplaceModel", { model: selection?.model })}
        </p>
      )}
      {hasOmissions && (
        <div data-testid="grok-migration-omitted">
          <p className="font-medium">{t("agents:grokMigrationOmitted")}</p>
          <ul className="list-disc pl-5 text-muted-foreground">
            {omitted.map((key) => (
              <li key={key}>{t(key)}</li>
            ))}
            {droppedOptions.map((name) => (
              <li key={name} className="break-words">
                {t("agents:grokMigrationOmittedOption", { name })}
              </li>
            ))}
          </ul>
        </div>
      )}
      <Button
        type="button"
        variant="outline"
        className={settingsActionClassName("cursor-pointer")}
        data-testid="grok-migration-cancel"
        onClick={() => runWithNavigationBlockerBypassed(() => router.push("/settings/agents"))}
      >
        {t("common:cancel")}
      </Button>
    </div>
  );
}

/**
 * Connects a profile draft to the migration panel. A source of undefined means
 * the draft is not a migration, so the form keeps its usual behavior.
 */
export function useGrokMigrationDraft(
  source: AgentProfile | null | undefined,
  currentModel: string,
  onApply: Props["onApply"],
) {
  const [models, setModels] = useState<ModelEntry[] | null>(null);
  const isMigration = source !== undefined;
  return {
    panel: isMigration ? (
      <GrokMigrationPanel
        source={source}
        currentModel={currentModel}
        models={models}
        onApply={onApply}
      />
    ) : null,
    formProps: {
      onCatalogChange: isMigration ? setModels : undefined,
      requireModelChoice: Boolean(source),
    },
  };
}
