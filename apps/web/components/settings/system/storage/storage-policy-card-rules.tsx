"use client";

import { Button } from "@kandev/ui/button";
import { IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import { DockerRuleDetails } from "./storage-docker-rule-details";
import { GoRuleDetails } from "./storage-go-rule-details";
import {
  RuleDisclosure,
  storageRuleSummaries,
  type RuleSummaryValues,
} from "./storage-policy-disclosure";
import {
  DependenciesRuleDetails,
  QuarantineRuleDetails,
  TemporaryRuleDetails,
  WorkspacesRuleDetails,
} from "./storage-policy-rule-details";
import type { StorageRuleId, StorageValidationIssue } from "./storage-presets";
import { formatGigabytes } from "./storage-units";

export interface PolicyRulesProps {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
  pending: boolean;
  pendingReason?: string;
  reviewDisabledReason?: string;
  onChange: (settings: StorageMaintenanceSettings) => void;
  issues?: StorageValidationIssue[];
  sizes?: {
    goCache?: number;
    workspaces?: number;
    docker?: number;
    temporaryArtifacts?: number;
    quarantine?: number;
  };
  openRules: ReadonlySet<StorageRuleId>;
  toggleRule: (rule: StorageRuleId) => void;
  advancedOpen: boolean;
  setAdvancedOpen: (open: boolean) => void;
  adoptionPath: string;
  setAdoptionPath: (path: string) => void;
  onOpenAdoption: () => void;
  onOpenDedicated: () => void;
  onCleanDependencies?: () => void;
  onCleanTemporaryArtifacts?: () => void;
  onReviewCleanup?: (resources: string[]) => void;
  allDiskUsageExpanded?: boolean;
  onToggleAllDiskUsage?: () => void;
}

interface RuleProps extends PolicyRulesProps {
  summaries: RuleSummaryValues;
  sizeLabel: (bytes?: number) => string | undefined;
  t: TFunction;
}

function isDirty(
  settings: StorageMaintenanceSettings,
  saved: StorageMaintenanceSettings,
  select: (value: StorageMaintenanceSettings) => unknown,
): boolean {
  return !Object.is(select(settings), select(saved));
}

function GoCacheRule({
  settings,
  savedSettings,
  capabilities,
  pending,
  pendingReason,
  reviewDisabledReason,
  onChange,
  issues,
  sizes,
  openRules,
  toggleRule,
  advancedOpen,
  setAdvancedOpen,
  adoptionPath,
  setAdoptionPath,
  onOpenAdoption,
  onReviewCleanup,
  summaries,
  sizeLabel,
  t,
}: RuleProps) {
  return (
    <RuleDisclosure
      id="go-cache"
      label={t("system:storageGoBuildCache")}
      summary={summaries.goStatus}
      size={sizeLabel(sizes?.goCache)}
      dirty={isDirty(settings, savedSettings, (value) => JSON.stringify(value.go_cache))}
      open={openRules.has("go-cache")}
      onToggle={() => toggleRule("go-cache")}
    >
      <GoRuleDetails
        settings={settings}
        savedSettings={savedSettings}
        capabilities={capabilities}
        pending={pending}
        pendingReason={pendingReason}
        reviewDisabledReason={reviewDisabledReason}
        onChange={onChange}
        issues={issues}
        onReviewCleanup={onReviewCleanup}
        adoptionPath={adoptionPath}
        setAdoptionPath={setAdoptionPath}
        onOpenAdoption={onOpenAdoption}
        advancedOpen={advancedOpen}
        setAdvancedOpen={setAdvancedOpen}
      />
    </RuleDisclosure>
  );
}

function WorkspacesRule(props: RuleProps) {
  const {
    settings,
    savedSettings,
    pending,
    onChange,
    issues,
    openRules,
    toggleRule,
    sizes,
    summaries,
    sizeLabel,
    t,
  } = props;
  return (
    <RuleDisclosure
      id="workspaces"
      label={t("system:storageTaskWorkspaces")}
      summary={summaries.workspaceStatus}
      size={sizeLabel(sizes?.workspaces)}
      dirty={
        isDirty(settings, savedSettings, (value) => value.workspaces.enabled) ||
        isDirty(settings, savedSettings, (value) => value.orphan_grace_hours)
      }
      open={openRules.has("workspaces")}
      onToggle={() => toggleRule("workspaces")}
    >
      <WorkspacesRuleDetails
        settings={settings}
        savedSettings={savedSettings}
        pending={pending}
        onChange={onChange}
        issues={issues}
      />
    </RuleDisclosure>
  );
}

function DockerRule(props: RuleProps) {
  const {
    settings,
    savedSettings,
    capabilities,
    pending,
    pendingReason,
    onChange,
    issues,
    openRules,
    toggleRule,
    sizes,
    summaries,
    sizeLabel,
    onOpenDedicated,
    t,
  } = props;
  return (
    <RuleDisclosure
      id="docker"
      label={t("system:storageDockerTitle")}
      summary={summaries.dockerStatus}
      size={sizeLabel(sizes?.docker)}
      dirty={
        isDirty(settings, savedSettings, (value) => JSON.stringify(value.docker)) ||
        isDirty(settings, savedSettings, (value) => value.kandev_containers.enabled)
      }
      open={openRules.has("docker")}
      onToggle={() => toggleRule("docker")}
    >
      <DockerRuleDetails
        settings={settings}
        savedSettings={savedSettings}
        capabilities={capabilities}
        pending={pending}
        pendingReason={pendingReason}
        onChange={onChange}
        issues={issues}
        onOpenDedicated={onOpenDedicated}
      />
    </RuleDisclosure>
  );
}

function DependenciesRule(props: RuleProps) {
  const {
    settings,
    savedSettings,
    pending,
    pendingReason,
    reviewDisabledReason,
    onChange,
    openRules,
    toggleRule,
    summaries,
    onCleanDependencies,
    t,
  } = props;
  return (
    <RuleDisclosure
      id="dependencies"
      label={t("system:storageWorkspaceDependencies")}
      summary={summaries.dependencyStatus}
      dirty={isDirty(
        settings,
        savedSettings,
        (value) => value.workspaces.dependency_cleanup_enabled,
      )}
      open={openRules.has("dependencies")}
      onToggle={() => toggleRule("dependencies")}
    >
      <DependenciesRuleDetails
        settings={settings}
        savedSettings={savedSettings}
        pending={pending}
        pendingReason={pendingReason}
        reviewDisabledReason={reviewDisabledReason}
        onChange={onChange}
        onCleanDependencies={onCleanDependencies}
      />
    </RuleDisclosure>
  );
}

function TemporaryRule(props: RuleProps) {
  const {
    settings,
    savedSettings,
    pending,
    pendingReason,
    reviewDisabledReason,
    onChange,
    openRules,
    toggleRule,
    sizes,
    summaries,
    sizeLabel,
    onCleanTemporaryArtifacts,
    t,
  } = props;
  return (
    <RuleDisclosure
      id="temporary-artifacts"
      label={t("system:storageTemporaryFiles")}
      summary={summaries.temporaryStatus}
      size={sizeLabel(sizes?.temporaryArtifacts)}
      dirty={isDirty(
        settings,
        savedSettings,
        (value) => value.temporary_artifacts?.enabled ?? false,
      )}
      open={openRules.has("temporary-artifacts")}
      onToggle={() => toggleRule("temporary-artifacts")}
    >
      <TemporaryRuleDetails
        settings={settings}
        savedSettings={savedSettings}
        pending={pending}
        pendingReason={pendingReason}
        reviewDisabledReason={reviewDisabledReason}
        onChange={onChange}
        onCleanTemporaryArtifacts={onCleanTemporaryArtifacts}
      />
    </RuleDisclosure>
  );
}

function QuarantineRule(props: RuleProps) {
  const {
    settings,
    savedSettings,
    pending,
    onChange,
    issues,
    openRules,
    toggleRule,
    sizes,
    summaries,
    sizeLabel,
    t,
  } = props;
  return (
    <RuleDisclosure
      id="quarantine"
      label={t("system:storageQuarantine")}
      summary={summaries.quarantineStatus}
      size={sizeLabel(sizes?.quarantine)}
      dirty={isDirty(settings, savedSettings, (value) => value.quarantine_retention_hours)}
      open={openRules.has("quarantine")}
      onToggle={() => toggleRule("quarantine")}
    >
      <QuarantineRuleDetails
        settings={settings}
        savedSettings={savedSettings}
        pending={pending}
        onChange={onChange}
        issues={issues}
      />
    </RuleDisclosure>
  );
}

function PolicyRulesHeader({
  allDiskUsageExpanded,
  onToggleAllDiskUsage,
}: Pick<PolicyRulesProps, "allDiskUsageExpanded" | "onToggleAllDiskUsage">) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 items-center justify-between gap-3 pb-1 md:pr-16">
      <h3 className="text-xs font-semibold text-muted-foreground">
        {t("system:storageCleanupRules")}
      </h3>
      {onToggleAllDiskUsage && (
        <Button
          type="button"
          variant="ghost"
          aria-expanded={allDiskUsageExpanded}
          onClick={onToggleAllDiskUsage}
          data-testid="storage-all-disk-usage"
          className="h-7 min-h-7 cursor-pointer px-2 text-xs max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
        >
          {t("system:storageAllDiskUsage")}
          <IconChevronRight
            className={`size-3.5 transition-transform ${allDiskUsageExpanded ? "rotate-90" : ""}`}
            aria-hidden="true"
          />
        </Button>
      )}
    </div>
  );
}

export function PolicyRules(props: PolicyRulesProps) {
  const { t } = useTranslation();
  const summaries = storageRuleSummaries(t, props.settings, props.capabilities);
  const sizeLabel = (bytes?: number) =>
    typeof bytes === "number" ? formatGigabytes(bytes) : undefined;
  const ruleProps: RuleProps = { ...props, summaries, sizeLabel, t };
  return (
    <div className="min-w-0 border-t pt-2">
      <PolicyRulesHeader
        allDiskUsageExpanded={props.allDiskUsageExpanded}
        onToggleAllDiskUsage={props.onToggleAllDiskUsage}
      />
      <GoCacheRule {...ruleProps} />
      <WorkspacesRule {...ruleProps} />
      <DockerRule {...ruleProps} />
      <DependenciesRule {...ruleProps} />
      <TemporaryRule {...ruleProps} />
      <QuarantineRule {...ruleProps} />
    </div>
  );
}
