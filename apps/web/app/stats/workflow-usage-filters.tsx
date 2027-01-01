"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconFilter } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useOptionalAppStore } from "@/components/state-provider";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { WorkflowStatsFilters } from "@/lib/api/domains/workflow-stats-api";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import type { WorkflowStats, WorkflowStatsOption } from "@/lib/types/workflow-usage";
import type { WorkflowStatsFilterKey } from "./workflow-usage-data";

const ANY = "__any__";
const NO_PROFILES: AgentProfileOption[] = [];

type FilterSelectProps = {
  label: string;
  anyLabel: string;
  value: string | undefined;
  options: WorkflowStatsOption[];
  onChange: (value: string | undefined) => void;
};

function FilterSelect({ label, anyLabel, value, options, onChange }: FilterSelectProps) {
  // A filter kept in the URL stays selectable even when the report omits it.
  const listed =
    !value || options.some((option) => option.id === value)
      ? options
      : [...options, { id: value, name: value }];
  return (
    <Select
      value={value ?? ANY}
      onValueChange={(next) => onChange(next === ANY ? undefined : next)}
    >
      <SelectTrigger
        aria-label={label}
        className="min-h-11 w-full min-w-0 cursor-pointer text-xs sm:w-48 pointer-fine:min-h-7"
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={ANY} className="max-sm:min-h-11">
          {anyLabel}
        </SelectItem>
        {listed.map((option) => (
          <SelectItem key={option.id} value={option.id} className="max-sm:min-h-11">
            {option.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

type FiltersProps = {
  filters: WorkflowStatsFilters;
  options: WorkflowStats["options"] | undefined;
  setFilter: (key: WorkflowStatsFilterKey, value: string | undefined) => void;
};

export function WorkflowStatsFilterBar({ filters, options, setFilter }: FiltersProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const profiles = useOptionalAppStore((state) => state.agentProfiles.items, NO_PROFILES);
  const select = (
    key: WorkflowStatsFilterKey,
    label: string,
    anyLabel: string,
    values: WorkflowStatsOption[],
  ) => (
    <FilterSelect
      label={label}
      anyLabel={anyLabel}
      value={filters[key]}
      options={values}
      onChange={(value) => setFilter(key, value)}
    />
  );
  const workflow = select(
    "workflow",
    t("stats:workflows.workflow"),
    t("stats:workflows.anyWorkflow"),
    options?.workflows ?? [],
  );
  const others = (
    <>
      {select(
        "repository",
        t("stats:workflows.repository"),
        t("stats:workflows.anyRepository"),
        options?.repositories ?? [],
      )}
      {select(
        "agent",
        t("stats:workflows.agent"),
        t("stats:workflows.anyAgent"),
        (options?.agent_profile_ids ?? []).map((id) => ({
          id,
          name: profiles.find((profile) => profile.id === id)?.label ?? id,
        })),
      )}
      {select(
        "model",
        t("stats:workflows.model"),
        t("stats:workflows.anyModel"),
        (options?.models ?? []).map((model) => ({ id: model, name: model })),
      )}
    </>
  );
  if (!isMobile) {
    return (
      <div className="flex flex-wrap gap-2" data-testid="workflow-stats-filters">
        {workflow}
        {others}
      </div>
    );
  }
  const active = [filters.repository, filters.agent, filters.model].filter(Boolean).length;
  return (
    <div className="flex gap-2" data-testid="workflow-stats-filters">
      <div className="min-w-0 flex-1">{workflow}</div>
      <MobilePickerSheet
        open={open}
        onOpenChange={setOpen}
        title={t("stats:workflows.filters")}
        contentTestId="workflow-stats-filter-sheet"
        trigger={
          <Button type="button" variant="outline" className="min-h-11 cursor-pointer text-xs">
            <IconFilter className="h-4 w-4" aria-hidden="true" />
            {active > 0
              ? t("stats:workflows.filtersActive", { count: active })
              : t("stats:workflows.filters")}
          </Button>
        }
      >
        <div className="space-y-3 p-4">{others}</div>
      </MobilePickerSheet>
    </div>
  );
}
