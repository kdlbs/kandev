import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { Switch } from "@kandev/ui/switch";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import { settingsControlClassName } from "@/components/settings/settings-control";
import type { useArchivedDataRetentionDraft } from "@/hooks/domains/system/use-archived-data-retention-draft";
import {
  maxArchivedDays,
  validArchivedDays,
} from "@/hooks/domains/system/use-archived-data-retention-draft";
import {
  ARCHIVED_DATA_TARGETS,
  type ArchivedDataTargetName,
} from "@/lib/types/archived-data-retention";

type Draft = ReturnType<typeof useArchivedDataRetentionDraft>;

export const archivedTargetCopy: Record<
  ArchivedDataTargetName,
  { label: string; age: string; help: string }
> = {
  cleanup_snapshots: {
    label: "system:archivedData.targetCleanupJobs",
    age: "system:archivedData.cleanupAge",
    help: "system:archivedData.cleanupAgeHelp",
  },
  message_metadata: {
    label: "system:archivedData.targetMessages",
    age: "system:archivedData.archivedAge",
    help: "system:archivedData.archivedAgeHelp",
  },
};

const switchRowClass =
  "flex min-h-7 cursor-pointer items-center gap-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

function TargetFields({
  name,
  model,
  disabled,
}: {
  name: ArchivedDataTargetName;
  model: Draft;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const target = model.draft?.[name];
  if (!target) return null;
  const copy = archivedTargetCopy[name];
  const switchId = `archived-data-${name}-enabled`;
  const ageId = `archived-data-${name}-age`;
  return (
    <div className="space-y-2" data-testid={`archived-data-target-${name}`}>
      <label className={switchRowClass} htmlFor={switchId}>
        <Switch
          id={switchId}
          data-testid={switchId}
          checked={target.enabled}
          disabled={disabled}
          className="cursor-pointer"
          onCheckedChange={(enabled) => model.setTargetEnabled(name, enabled)}
        />
        <span className="text-sm font-medium">{t(copy.label)}</span>
      </label>
      <div className="flex flex-col gap-2 md:flex-row md:items-center">
        <label htmlFor={ageId} className="text-sm md:w-64">
          {t(copy.age)}
        </label>
        <Input
          id={ageId}
          data-testid={ageId}
          type="number"
          min={1}
          max={maxArchivedDays}
          value={target.age.days || ""}
          disabled={disabled}
          aria-invalid={!validArchivedDays(target.age)}
          aria-describedby={`${ageId}-help`}
          className={settingsControlClassName("w-24 shrink-0")}
          onChange={(e) => model.setTargetDays(name, Number(e.target.value))}
        />
        <p id={`${ageId}-help`} className="text-xs text-muted-foreground">
          {t(copy.help)}
        </p>
      </div>
    </div>
  );
}

export function ArchivedDataRetentionFields({
  model,
  pending,
}: {
  model: Draft;
  pending: boolean;
}) {
  const { t } = useTranslation();
  if (!model.draft) return null;
  const disabled = !model.canEdit || pending;
  return (
    <div className="space-y-4">
      {ARCHIVED_DATA_TARGETS.map((name) => (
        <TargetFields key={name} name={name} model={model} disabled={disabled} />
      ))}
      <div className="space-y-1">
        <p className="text-xs text-muted-foreground">{t("system:archivedData.targetSwitchHelp")}</p>
        <p className="text-xs text-muted-foreground">{t("system:archivedData.schedule")}</p>
        <p className="text-xs text-muted-foreground">{t("system:archivedData.firstRun")}</p>
        <p className="text-xs text-muted-foreground">{t("system:archivedData.compactionHelp")}</p>
      </div>
    </div>
  );
}

export function ArchivedDataBackupReview({ model, pending }: { model: Draft; pending: boolean }) {
  const { t } = useTranslation();
  if (!model.needsChoice) return null;
  return (
    <fieldset disabled={!model.canEdit || pending} className="space-y-2 border-t pt-3">
      <legend className="text-sm font-medium">{t("system:archivedData.beforeCleanup")}</legend>
      <p className="text-xs text-muted-foreground">{t("system:archivedData.backupHelp")}</p>
      <RadioGroup
        value={model.choice}
        disabled={!model.canEdit || pending}
        onValueChange={(value) => {
          if (value === "backup" || value === "skip") model.setChoice(value);
        }}
      >
        {(["backup", "skip"] as const).map((choice) => (
          <label key={choice} className={switchRowClass}>
            <RadioGroupItem
              id={`archived-data-${choice}`}
              data-testid={`archived-data-${choice}`}
              value={choice}
              className="cursor-pointer"
            />
            <span className="text-sm">{t(`system:archivedData.${choice}`)}</span>
          </label>
        ))}
      </RadioGroup>
    </fieldset>
  );
}
