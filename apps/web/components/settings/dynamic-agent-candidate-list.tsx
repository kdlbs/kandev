"use client";

import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { joinsPrevious, tierNumbers } from "./ordered-dynamic-tiers";
import { IconArrowDown, IconArrowUp, IconTrash } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Switch } from "@kandev/ui/switch";
import { AgentProfilePicker } from "@/components/settings/agent-profile-picker";
import { DynamicPolicyEditor } from "@/components/settings/dynamic-agent-policy-editor";
import {
  DynamicUnclassifiedPolicyEditor,
  DynamicUnclassifiedPolicySummary,
} from "./dynamic-agent-unclassified-policy-editor";
import { DynamicUnclassifiedBulkApply } from "./dynamic-agent-unclassified-bulk-apply";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import type { AgentProfile } from "@/lib/types/http";
import type {
  DynamicAgentCandidate,
  DynamicErrorClass,
  DynamicErrorPolicy,
  DynamicUnclassifiedPolicy,
} from "@/lib/types/agent-profile";
import { settingsActionClassName, settingsControlClassName } from "./settings-control";
import { DynamicTierSelectionControls } from "./dynamic-tier-selection-controls";

type DynamicAgentCandidateListProps = {
  candidates: DynamicAgentCandidate[];
  concreteProfiles: AgentProfile[];
  availableProfileOptions: AgentProfileOption[];
  enabledLabel: string;
  addCandidate: (executionProfileId: string) => void;
  moveCandidate: (index: number, direction: -1 | 1) => void;
  removeCandidate: (index: number) => void;
  toggleJoin?: (index: number) => void;
  updateCandidate: (index: number, patch: Partial<DynamicAgentCandidate>) => void;
  updateCandidatePolicy: (
    index: number,
    errorClass: DynamicErrorClass,
    patch: Partial<DynamicErrorPolicy>,
  ) => void;
  updateCandidateUnclassified: (index: number, patch: Partial<DynamicUnclassifiedPolicy>) => void;
  applyUnclassifiedToAllCandidates: () => void;
};

function candidateLabel(candidate: DynamicAgentCandidate, profiles: AgentProfile[]): string {
  return (
    profiles.find((profile) => profile.id === candidate.executionProfileId)?.name ??
    candidate.executionProfileId
  );
}

// eslint-disable-next-line max-lines-per-function -- keeps the candidate list row actions and policies together.
export function DynamicAgentCandidateList({
  candidates,
  concreteProfiles,
  availableProfileOptions,
  enabledLabel,
  addCandidate,
  moveCandidate,
  removeCandidate,
  toggleJoin,
  updateCandidate,
  updateCandidatePolicy,
  updateCandidateUnclassified,
  applyUnclassifiedToAllCandidates,
}: DynamicAgentCandidateListProps) {
  const { t } = useTranslation();
  const tiersEnabled = useAppStore((state) => state.features?.dynamicProfileTiers ?? false);
  const numbers = tierNumbers(candidates);

  return (
    <div className="space-y-3" data-testid="dynamic-profile-candidates">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-medium">{t("agents:dynamicCandidates")}</h3>
          <p className="text-xs text-muted-foreground">
            {t(
              tiersEnabled
                ? "agents:dynamicTierCandidatesDescription"
                : "agents:dynamicCandidatesDescription",
            )}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <AgentProfilePicker
            profiles={availableProfileOptions}
            value=""
            onValueChange={(value) => {
              if (value) addCandidate(value);
            }}
            testId="add-dynamic-candidate"
            placeholder={t("agents:addDynamicCandidate")}
            searchPlaceholder={t("agents:searchDynamicCandidates")}
            emptyMessage={t("agents:noDynamicCandidatesFound")}
            ariaLabel={t("agents:addDynamicCandidate")}
            triggerClassName={settingsControlClassName("w-full sm:w-auto")}
          />
          {candidates.length > 0 && (
            <DynamicUnclassifiedBulkApply onApply={applyUnclassifiedToAllCandidates} />
          )}
        </div>
      </div>

      {candidates.length === 0 ? (
        <p className="rounded-md border border-dashed p-4 text-sm text-muted-foreground">
          {t("agents:noDynamicCandidates")}
        </p>
      ) : (
        <ol className="grid gap-4">
          {candidates.map((candidate, index) => (
            <li
              key={`${candidate.executionProfileId}:${candidate.position}`}
              className="min-w-0 space-y-4 rounded-md border p-3"
            >
              <div className="flex min-w-0 flex-wrap items-center gap-3">
                <div className="flex min-w-0 basis-full items-center gap-3 sm:basis-auto sm:flex-1">
                  <Badge variant="outline">
                    {tiersEnabled
                      ? t("agents:orderedTierNumber", { tier: numbers[index] })
                      : index + 1}
                  </Badge>
                  <span className="min-w-0 truncate text-sm font-medium">
                    {candidateLabel(candidate, concreteProfiles)}
                  </span>
                </div>
                <div className="flex min-h-11 items-center gap-2 rounded-md border px-2">
                  <span className="text-xs text-muted-foreground">{enabledLabel}</span>
                  <Switch
                    checked={candidate.enabled}
                    onCheckedChange={(checked) => updateCandidate(index, { enabled: checked })}
                    aria-label={`${enabledLabel}: ${candidateLabel(candidate, concreteProfiles)}`}
                  />
                </div>
                <div className="flex items-center gap-1">
                  <Button
                    variant="ghost"
                    size="icon"
                    className={settingsActionClassName("shrink-0 cursor-pointer")}
                    onClick={() => moveCandidate(index, -1)}
                    disabled={index === 0}
                    aria-label={t("agents:moveDynamicCandidateUp")}
                  >
                    <IconArrowUp className="h-4 w-4" />
                  </Button>
                  {tiersEnabled && (
                    <Button
                      type="button"
                      variant={joinsPrevious(candidate) ? "secondary" : "ghost"}
                      size="icon"
                      className={settingsActionClassName("shrink-0 cursor-pointer")}
                      disabled={index === 0}
                      aria-label={t("agents:orderedTierJoin")}
                      aria-pressed={index > 0 && joinsPrevious(candidate)}
                      onClick={() => toggleJoin?.(index)}
                    >
                      <span aria-hidden>{"="}</span>
                    </Button>
                  )}
                  <Button
                    variant="ghost"
                    size="icon"
                    className={settingsActionClassName("shrink-0 cursor-pointer")}
                    onClick={() => moveCandidate(index, 1)}
                    disabled={index === candidates.length - 1}
                    aria-label={t("agents:moveDynamicCandidateDown")}
                  >
                    <IconArrowDown className="h-4 w-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className={settingsActionClassName("shrink-0 cursor-pointer text-destructive")}
                    onClick={() => removeCandidate(index)}
                    aria-label={t("agents:removeDynamicCandidate")}
                  >
                    <IconTrash className="h-4 w-4" />
                  </Button>
                </div>
              </div>
              {tiersEnabled && (
                <DynamicTierSelectionControls
                  candidate={candidate}
                  head={index === 0 || !joinsPrevious(candidate)}
                  onChange={(next) => updateCandidate(index, next)}
                />
              )}
              <DynamicUnclassifiedPolicySummary policy={candidate.policies.unclassified} />
              <div className="grid min-w-0 gap-4 md:grid-cols-2">
                <DynamicPolicyEditor
                  errorClass="transient"
                  policy={candidate.policies.transient}
                  onChange={(patch) => updateCandidatePolicy(index, "transient", patch)}
                />
                <DynamicPolicyEditor
                  errorClass="hard"
                  policy={candidate.policies.hard}
                  onChange={(patch) => updateCandidatePolicy(index, "hard", patch)}
                />
              </div>
              <DynamicUnclassifiedPolicyEditor
                policy={candidate.policies.unclassified}
                onChange={(patch) => updateCandidateUnclassified(index, patch)}
              />
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
