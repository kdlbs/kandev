"use client";

import { useEffect, useRef, useState, type RefObject } from "react";
import { settingsWithDockerAcknowledgement } from "@/hooks/domains/system/use-storage-maintenance";
import { DedicatedDockerDialog, ExternalGoCacheDialog } from "./storage-confirmation-dialogs";
import {
  StoragePolicyCardContent,
  type StoragePolicyCardProps,
  type StorageRuleId,
} from "./storage-policy-card";
import type { StorageRuleSection } from "./storage-presets";

const SECTION_RULE: Partial<Record<StorageRuleSection, StorageRuleId>> = {
  "go-cache": "go-cache",
  workspaces: "workspaces",
  docker: "docker",
  dependencies: "dependencies",
  "temporary-artifacts": "temporary-artifacts",
  quarantine: "quarantine",
};

const DISABLED_FIELD_RECOVERY: Record<string, string> = {
  "storage-go-cache-max": "storage-go-cache-enabled",
  "storage-orphan-grace": "storage-orphan-workspaces-enabled",
  "storage-docker-build-cache-keep-bytes": "storage-docker-dedicated",
  "storage-docker-build-cache-unused-hours": "storage-docker-dedicated",
  "storage-docker-unused-images-hours": "storage-docker-dedicated",
};

function usePolicyCardDialogs(
  settings: { go_cache: { adopted_path: string } },
  savedSettings: { go_cache: { adopted_path: string } },
) {
  const [dockerDialogOpen, setDockerDialogOpen] = useState(false);
  const [adoptionDialogOpen, setAdoptionDialogOpen] = useState(false);
  const savedAdoptionPath = savedSettings.go_cache.adopted_path;
  const [adoptionPath, setAdoptionPath] = useState(savedAdoptionPath);
  const previousSavedAdoptionPath = useRef(savedAdoptionPath);
  useEffect(() => {
    const previousPath = previousSavedAdoptionPath.current;
    setAdoptionPath((currentPath) =>
      currentPath === previousPath ? savedAdoptionPath : currentPath,
    );
    previousSavedAdoptionPath.current = savedAdoptionPath;
  }, [savedAdoptionPath]);
  return {
    dockerDialogOpen,
    setDockerDialogOpen,
    adoptionDialogOpen,
    setAdoptionDialogOpen,
    adoptionPath,
    setAdoptionPath,
  };
}

function usePolicyRuleState(
  revealIssue: StoragePolicyCardProps["revealIssue"],
  containerRef: RefObject<HTMLDivElement | null>,
) {
  const [openRules, setOpenRules] = useState<ReadonlySet<StorageRuleId>>(new Set());
  const focusedNonce = useRef<number | null>(null);
  useEffect(() => {
    if (!revealIssue) return;
    const rule = SECTION_RULE[revealIssue.sectionId];
    if (rule) {
      setOpenRules((current) => (current.has(rule) ? current : new Set([...current, rule])));
    }
  }, [revealIssue]);
  useEffect(() => {
    if (!revealIssue || focusedNonce.current === revealIssue.nonce) return;
    const rule = SECTION_RULE[revealIssue.sectionId];
    if (rule && !openRules.has(rule)) return;
    focusedNonce.current = revealIssue.nonce;
    const target = containerRef.current?.querySelector<HTMLElement>(
      `[data-testid="${revealIssue.fieldId}"]`,
    );
    if (!target) return;
    const disabled =
      (target as HTMLInputElement).disabled === true ||
      (typeof target.matches === "function" && target.matches(":disabled"));
    const recoveryId = disabled ? DISABLED_FIELD_RECOVERY[revealIssue.fieldId] : undefined;
    const focusTarget =
      (recoveryId
        ? containerRef.current?.querySelector<HTMLElement>(`[data-testid="${recoveryId}"]`)
        : undefined) ?? target;
    if (typeof focusTarget.scrollIntoView === "function") {
      focusTarget.scrollIntoView({ block: "nearest" });
    }
    focusTarget.focus();
  }, [revealIssue, openRules, containerRef]);
  const toggleRule = (rule: StorageRuleId) => {
    setOpenRules((current) => {
      const next = new Set(current);
      if (next.has(rule)) next.delete(rule);
      else next.add(rule);
      return next;
    });
  };
  return { openRules, toggleRule };
}

export function StoragePolicyCard({
  settings,
  savedSettings,
  capabilities,
  pending,
  pendingReason,
  onChange,
  onAdopt,
  onCleanDependencies,
  onCleanTemporaryArtifacts,
  onReviewCleanup,
  sizes,
  validationIssues,
  revealIssue,
  reviewDisabledReason,
  resetRevision,
  allDiskUsageExpanded,
  onToggleAllDiskUsage,
}: StoragePolicyCardProps & {
  allDiskUsageExpanded?: boolean;
  onToggleAllDiskUsage?: () => void;
}) {
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const dialogs = usePolicyCardDialogs(settings, savedSettings);
  const { openRules, toggleRule } = usePolicyRuleState(revealIssue, containerRef);
  return (
    <div ref={containerRef} className="min-w-0">
      <StoragePolicyCardContent
        settings={settings}
        savedSettings={savedSettings}
        capabilities={capabilities}
        pending={pending}
        pendingReason={pendingReason}
        onChange={onChange}
        onCleanDependencies={onCleanDependencies}
        onCleanTemporaryArtifacts={onCleanTemporaryArtifacts}
        onReviewCleanup={onReviewCleanup}
        reviewDisabledReason={reviewDisabledReason}
        resetRevision={resetRevision}
        sizes={sizes}
        issues={validationIssues}
        openRules={openRules}
        toggleRule={toggleRule}
        advancedOpen={advancedOpen}
        setAdvancedOpen={setAdvancedOpen}
        adoptionPath={dialogs.adoptionPath}
        setAdoptionPath={dialogs.setAdoptionPath}
        onOpenAdoption={() => dialogs.setAdoptionDialogOpen(true)}
        onOpenDedicated={() => dialogs.setDockerDialogOpen(true)}
        allDiskUsageExpanded={allDiskUsageExpanded}
        onToggleAllDiskUsage={onToggleAllDiskUsage}
      />
      <DedicatedDockerDialog
        open={dialogs.dockerDialogOpen}
        onOpenChange={dialogs.setDockerDialogOpen}
        onConfirm={() => {
          onChange(settingsWithDockerAcknowledgement(settings, true));
          dialogs.setDockerDialogOpen(false);
        }}
      />
      <ExternalGoCacheDialog
        path={dialogs.adoptionPath}
        open={dialogs.adoptionDialogOpen}
        onOpenChange={dialogs.setAdoptionDialogOpen}
        onConfirm={() => {
          void onAdopt(dialogs.adoptionPath.trim());
          dialogs.setAdoptionDialogOpen(false);
        }}
      />
    </div>
  );
}
