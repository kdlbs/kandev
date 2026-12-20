"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import type { TaskRemoteRepoRow } from "@/components/task-create-dialog-types";
import type { MixedRepositoryChipsState } from "@/components/task-create-dialog-mixed-repository-types";
import { isPickerRemoteProviderUnavailable } from "@/components/task-create-dialog-remote-provider-readiness";
import {
  inspectedRemoteRepositoryUpdate,
  remoteRepositoryUpdateNeeded,
} from "@/components/task-create-dialog-remote-repo-identity";
import { useRemoteRepositories } from "@/hooks/domains/integrations/use-remote-repositories";

export function useMixedRepositoryPicker(
  workspaceId: string | null,
  fs: MixedRepositoryChipsState,
  remoteRows: TaskRemoteRepoRow[],
) {
  const [pickerOpened, setPickerOpened] = useState(false);
  const shouldReadProviders = pickerOpened || remoteRows.some((row) => Boolean(row.url));
  const accessible = useRemoteRepositories(shouldReadProviders ? (workspaceId ?? "") : "", {
    requireProviderReadiness: true,
  });
  const onOpenRepositoryPicker = useCallback(() => {
    if (pickerOpened) accessible.refresh?.();
    else setPickerOpened(true);
  }, [accessible, pickerOpened]);
  useRemoteProviderReadiness(fs, accessible);
  useRemoteRowResolution(fs, remoteRows);
  return { accessible, onOpenRepositoryPicker };
}

export function isRemoteProviderConnectionUnavailable(
  row: TaskRemoteRepoRow,
  accessible: ReturnType<typeof useRemoteRepositories>,
): boolean {
  const readiness = accessible.providerCatalog
    ? Object.fromEntries(
        accessible.providerCatalog.map((entry) => [entry.provider, entry.readiness]),
      )
    : undefined;
  return isPickerRemoteProviderUnavailable(row, readiness);
}

function useRemoteProviderReadiness(
  fs: MixedRepositoryChipsState,
  accessible: ReturnType<typeof useRemoteRepositories>,
) {
  const providerCatalog = accessible.providerCatalog;
  const readiness = useMemo(
    () =>
      providerCatalog
        ? Object.fromEntries(providerCatalog.map((entry) => [entry.provider, entry.readiness]))
        : undefined,
    [providerCatalog],
  );
  const setReadiness = fs.setRemoteProviderReadiness;
  useEffect(() => {
    if (readiness && setReadiness) setReadiness(readiness);
  }, [readiness, setReadiness]);
}

function useRemoteRowResolution(fs: MixedRepositoryChipsState, rows: TaskRemoteRepoRow[]) {
  const ensureBranches = fs.branchesByUrl.ensure;
  const ensurePRInfo = fs.prInfoByUrl.ensure;
  useEffect(() => {
    for (const row of rows) {
      if (!row.url) continue;
      ensureBranches(row.url);
      ensurePRInfo(row.url);
    }
  }, [ensureBranches, ensurePRInfo, rows]);
  const inspection = fs.prInfoByUrl.inspection;
  const updateRemoteRepo = fs.updateRemoteRepo;
  useEffect(() => {
    if (!inspection) return;
    for (const row of rows) {
      const resolved = inspection(row.url);
      const update = resolved ? inspectedRemoteRepositoryUpdate(resolved, row) : undefined;
      if (update && remoteRepositoryUpdateNeeded(row, update)) updateRemoteRepo(row.key, update);
    }
  }, [inspection, rows, updateRemoteRepo]);
}
