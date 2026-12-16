import { useTranslation } from "react-i18next";
import type { DynamicAgentCandidate } from "@/lib/types/agent-profile";
import { settingsControlClassName } from "./settings-control";

export function withTierSelection(
  candidate: DynamicAgentCandidate,
  field: "mode" | "on_failure",
  value: string,
): DynamicAgentCandidate {
  const selection = candidate.policies.selection;
  return {
    ...candidate,
    policies: {
      ...candidate.policies,
      selection: {
        ...selection,
        tier: { ...selection?.tier, [field]: value },
      },
    },
  };
}

function SelectionField({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: Array<[string, string]>;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <label className="grid min-w-0 gap-1 text-xs text-muted-foreground">
      {label}
      <select
        className={settingsControlClassName(
          "w-full min-w-0 cursor-pointer rounded-md border border-input bg-background px-2 text-foreground",
        )}
        aria-label={label}
        value={value}
        onChange={(event) => onChange(event.target.value)}
      >
        {options.map(([key, text]) => (
          <option key={key} value={key}>
            {text}
          </option>
        ))}
        {!options.some(([key]) => key === value) && (
          <option value={value}>{t("agents:tierStoredUnsupported", { value })}</option>
        )}
      </select>
    </label>
  );
}

export function DynamicTierSelectionControls({
  candidate,
  head,
  onChange,
}: {
  candidate: DynamicAgentCandidate;
  head: boolean;
  onChange: (candidate: DynamicAgentCandidate) => void;
}) {
  const { t } = useTranslation();
  if (!head) return null;
  const selection = candidate.policies.selection;
  const mode = selection?.tier?.mode ?? "order";
  return (
    <div
      className="grid min-w-0 gap-3 sm:grid-cols-2"
      data-testid={`tier-selection-${candidate.executionProfileId}`}
    >
      <SelectionField
        label={t("agents:tierSelectionMode")}
        value={mode}
        options={[
          ["order", t("agents:tierModeOrder")],
          ["round_robin", t("agents:tierModeRoundRobin")],
          ["pace", t("agents:tierModePace")],
        ]}
        onChange={(value) => onChange(withTierSelection(candidate, "mode", value))}
      />
      <SelectionField
        label={t("agents:tierFailureDirection")}
        value={selection?.tier?.on_failure ?? "same_tier_next"}
        options={[
          ["same_tier_next", t("agents:tierSameTierNext")],
          ["next_tier", t("agents:tierNextTier")],
        ]}
        onChange={(value) => onChange(withTierSelection(candidate, "on_failure", value))}
      />
      {mode === "round_robin" && (
        <p className="text-xs text-muted-foreground sm:col-span-2">
          {t("agents:tierRoundRobinDescription")}
        </p>
      )}
      {mode === "pace" && (
        <p className="text-xs text-muted-foreground sm:col-span-2">
          {t("agents:tierUsageUnknownHint")}
        </p>
      )}
    </div>
  );
}
