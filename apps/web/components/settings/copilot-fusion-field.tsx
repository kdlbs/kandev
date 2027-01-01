import { useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { fusionTier } from "./cli-flags-field-model";
import type { ProfileFormData } from "./profile-form-fields";
import { settingsControlClassName } from "./settings-control";

// Picker-only identity. Copilot exposes the requested routing model as Auto.
const fusionChoice = "kandev:copilot-fusion";

function tierLabel(id: string) {
  return id.charAt(0).toUpperCase() + id.slice(1);
}

function fusionOption(name: string, tiers: string[] | undefined, selected?: string) {
  if (!tiers?.length && !selected) return undefined;
  return { id: fusionChoice, name: selected ? `${name} / ${tierLabel(selected)}` : name };
}

function FusionTiers({
  tiers,
  selected,
  onSelect,
  checking,
}: {
  tiers: string[];
  selected?: string;
  onSelect: (tier: string) => void;
  checking: boolean;
}) {
  const { t } = useTranslation();
  const group = useId();
  const controls = useRef<HTMLFieldSetElement>(null);
  useEffect(() => {
    // A phone sheet may contain the entire provider catalog above the tiers.
    controls.current?.scrollIntoView?.({ block: "nearest" });
  }, []);
  return (
    <fieldset ref={controls} className="min-w-0 shrink-0 space-y-1 border-t pt-1">
      <div className="flex items-center justify-between gap-2 text-xs">
        <span id={group} className="font-medium">
          {t("agents:fusionTier")}
        </span>
        <a
          className="inline-flex min-h-7 items-center text-primary hover:underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          href="https://docs.github.com/en/copilot/concepts/models/copilot-fusion"
          target="_blank"
          rel="noopener noreferrer"
        >
          {t("agents:fusionLearnMore")}
        </a>
      </div>
      <div
        role="radiogroup"
        aria-busy={checking}
        aria-labelledby={group}
        className="flex flex-wrap rounded-md bg-background ring-1 ring-inset ring-border"
      >
        {tiers.map((tier) => (
          <label key={tier} className="relative min-w-0 flex-1 basis-20 cursor-pointer">
            <input
              type="radio"
              name={group}
              className="peer sr-only"
              checked={tier === selected}
              disabled={checking && tier !== selected}
              onChange={() => onSelect(tier)}
            />
            <span
              className={settingsControlClassName(
                "flex items-center justify-center rounded-md px-2 text-muted-foreground hover:bg-muted peer-disabled:cursor-wait peer-disabled:opacity-60 peer-checked:bg-primary/25 peer-checked:text-foreground peer-checked:ring-1 peer-checked:ring-inset peer-checked:ring-primary/70 peer-focus-visible:outline-2 peer-focus-visible:outline-ring",
              )}
            >
              <span className="truncate">{tierLabel(tier)}</span>
            </span>
          </label>
        ))}
      </div>
      <p className="text-xs text-muted-foreground">{t("agents:fusionNewSessions")}</p>
    </fieldset>
  );
}

export function useCopilotFusionPicker(
  profile: ProfileFormData,
  tiers: string[] | undefined,
  change: (patch: Partial<ProfileFormData>) => void,
  refresh?: () => Promise<void>,
) {
  const { t } = useTranslation();
  const [choosing, setChoosing] = useState(false);
  const [refreshingTiers, setRefreshingTiers] = useState<string[]>();
  const preset = tiers ? profile.cli_flags.find((flag) => fusionTier(flag)) : undefined;
  const selected = preset && fusionTier(preset);
  const pendingRefresh = useRef(false);
  useEffect(() => {
    if (!pendingRefresh.current) return;
    pendingRefresh.current = false;
    const snapshot = refreshingTiers;
    void refresh?.().finally(() =>
      setRefreshingTiers((current) => (current === snapshot ? undefined : current)),
    );
  }, [selected, refresh, refreshingTiers]);
  const available = tiers?.length;
  const active = selected || (choosing && available);
  const remaining = preset
    ? profile.cli_flags.filter((flag) => flag !== preset)
    : profile.cli_flags;
  function selectModel(model: string) {
    if (model === fusionChoice && available) {
      setChoosing(true);
      return;
    }
    setChoosing(false);
    setRefreshingTiers(undefined);
    pendingRefresh.current = Boolean(preset);
    change(preset ? { model, cli_flags: remaining } : { model });
  }
  function selectTier(tier: string) {
    const config_options = { ...profile.config_options };
    delete config_options.reasoning_effort;
    pendingRefresh.current = true;
    setRefreshingTiers(tiers);
    setChoosing(false);
    change({
      model: "auto",
      config_options,
      cli_flags: [
        ...remaining,
        {
          flag: `--model fusion --fusion-tier ${tier} --reasoning-effort none`,
          enabled: true,
          description: "",
        },
      ],
    });
  }
  const name = t("agents:copilotFusion");
  // Keep the focused radio mounted across the launch-key change without
  // offering unverified alternatives while discovery runs.
  const displayedTiers = available ? tiers : refreshingTiers;
  return {
    option: fusionOption(name, tiers, selected),
    current: active ? fusionChoice : undefined,
    selectModel,
    cancel: () => {
      setChoosing(false);
      setRefreshingTiers(undefined);
    },
    footer:
      active && displayedTiers ? (
        <FusionTiers
          tiers={displayedTiers}
          selected={selected}
          onSelect={selectTier}
          checking={!available}
        />
      ) : null,
    recovery:
      selected && !tiers?.includes(selected) ? (
        <div className="col-span-full flex flex-wrap items-center gap-2 text-xs">
          <span>{t("agents:fusionUnavailable", { tier: tierLabel(selected) })}</span>
          <Button type="button" variant="outline" onClick={() => selectModel("auto")}>
            {t("agents:fusionRemove")}
          </Button>
        </div>
      ) : null,
  };
}
