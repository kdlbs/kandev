"use client";

import { useEffect } from "react";
import { autoSelectBranch } from "@/components/task-create-dialog-helpers";
import type { BranchSource } from "@/hooks/domains/workspace/use-repository-branches";

export function useRepoBranchAutoselect({
  branchSource,
  branchesLoading,
  branches,
  rowBranch,
  onBranchChange,
  preferredDefaultBranch,
  preferredDefaultBranchLoading,
  savedBaseBranch,
  lastUsedBranch,
  userSettingsLoaded,
}: {
  branchSource: BranchSource | null;
  branchesLoading: boolean;
  branches: Parameters<typeof autoSelectBranch>[0];
  rowBranch?: string;
  onBranchChange: (value: string) => void;
  preferredDefaultBranch?: string;
  preferredDefaultBranchLoading?: boolean;
  savedBaseBranch?: string | null;
  lastUsedBranch?: string | null;
  userSettingsLoaded?: boolean;
}) {
  useEffect(() => {
    const hasSelectableBranch = branches.length > 0 || !!preferredDefaultBranch;
    if (!branchSource || branchesLoading || !hasSelectableBranch || rowBranch) return;
    runAutoselect({
      branches,
      preferredDefaultBranch,
      preferredDefaultBranchLoading: !!preferredDefaultBranchLoading,
      savedBaseBranch,
      lastUsedBranch,
      userSettingsLoaded,
      onBranchChange,
    });
  }, [
    branchSource,
    branchesLoading,
    branches,
    rowBranch,
    onBranchChange,
    preferredDefaultBranch,
    preferredDefaultBranchLoading,
    savedBaseBranch,
    lastUsedBranch,
    userSettingsLoaded,
  ]);
}

function runAutoselect({
  branches,
  preferredDefaultBranch,
  preferredDefaultBranchLoading,
  savedBaseBranch,
  lastUsedBranch,
  userSettingsLoaded,
  onBranchChange,
}: {
  branches: Parameters<typeof autoSelectBranch>[0];
  preferredDefaultBranch: string | undefined;
  preferredDefaultBranchLoading: boolean;
  savedBaseBranch?: string | null;
  lastUsedBranch?: string | null;
  userSettingsLoaded?: boolean;
  onBranchChange: (value: string) => void;
}) {
  if (preferredDefaultBranchLoading) return;
  if (preferredDefaultBranch) {
    onBranchChange(preferredDefaultBranch);
    return;
  }
  autoSelectBranch(branches, onBranchChange, {
    savedBaseBranch,
    lastUsedBranch,
    userSettingsLoaded,
  });
}
