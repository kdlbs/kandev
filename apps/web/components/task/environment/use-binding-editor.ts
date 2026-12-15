"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { repositorySecretInvalidReason } from "@/components/settings/repository-card";
import { validateRepositorySecretBindings } from "@/components/settings/repository-secret-bindings";
import { getRepositoryAction, updateRepositoryAction } from "@/app/actions/workspaces";
import { getWebSocketClient } from "@/lib/ws/connection";
import { requestTaskEnvironmentConflicts } from "@/lib/ws/task-environment";
import type { RepositorySecretBinding } from "@/lib/types/http";
import type { TaskEnvironmentConflictOrigin } from "@/lib/types/task-environment";
import {
  applyBindingChange,
  saveRepositoryBindings,
  type BindingChange,
} from "./save-repository-bindings";

export type BindingEditorTarget = {
  repositoryId: string;
  repositoryName: string;
  bindings: RepositorySecretBinding[];
  /** The edited row; absent when adding a binding. */
  binding?: RepositorySecretBinding;
};

type BindingEditorContext = {
  sessionId: string;
  workspaceId: string | null;
  taskEnvironmentId: string | null;
  target: BindingEditorTarget;
  onSaved: () => void;
};

async function conflictOriginsFor(
  sessionId: string,
  target: BindingEditorTarget,
  change: BindingChange,
): Promise<TaskEnvironmentConflictOrigin[]> {
  const client = getWebSocketClient();
  if (!client || change.kind !== "set") return [];
  const conflicts = await requestTaskEnvironmentConflicts(client, sessionId, {
    repository_id: target.repositoryId,
    secret_bindings: applyBindingChange(target.bindings, change),
  });
  return conflicts.find((conflict) => conflict.key === change.key)?.origins ?? [];
}

/** Draft, conflict review, and save of one repository binding change. */
export function useBindingEditor({
  sessionId,
  workspaceId,
  taskEnvironmentId,
  target,
  onSaved,
}: BindingEditorContext) {
  const { t } = useTranslation();
  const [key, setKey] = useState(target.binding?.key ?? "");
  const [secretId, setSecretId] = useState(target.binding?.secret_id ?? "");
  const [conflict, setConflict] = useState<TaskEnvironmentConflictOrigin[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const upsertRepository = useAppStore((state) => state.upsertRepository);
  const markPending = useAppStore((state) => state.markEnvironmentApplyPending);

  const run = async (change: BindingChange) => {
    setBusy(true);
    setError(null);
    try {
      const result = await saveRepositoryBindings(
        {
          readLatest: getRepositoryAction,
          update: (id, bindings, expectedUpdatedAt) =>
            updateRepositoryAction(id, {
              secret_bindings: bindings,
              expected_updated_at: expectedUpdatedAt,
            }),
        },
        target.repositoryId,
        change,
      );
      if ("stale" in result) {
        setError(t("task:envPanelRepositoryStale", { repository: target.repositoryName }));
        return;
      }
      if (!result.ok) {
        setError(repositorySecretInvalidReason(t, result.validation) ?? null);
        return;
      }
      if (workspaceId) upsertRepository(workspaceId, result.repository);
      markPending(sessionId, taskEnvironmentId);
      onSaved();
    } catch {
      setError(t("task:envPanelSaveFailed"));
    } finally {
      setBusy(false);
    }
  };

  const change: BindingChange = {
    kind: "set",
    key: key.trim(),
    secretId,
    ...(target.binding ? { previousKey: target.binding.key } : {}),
  };

  const save = async () => {
    const invalid = validateRepositorySecretBindings(applyBindingChange(target.bindings, change));
    if (invalid) {
      setError(repositorySecretInvalidReason(t, invalid) ?? null);
      return;
    }
    if (conflict === null) {
      const origins = await conflictOriginsFor(sessionId, target, change).catch(() => []);
      if (origins.length > 0) {
        setConflict(origins);
        return;
      }
    }
    await run(change);
  };

  const remove = () => (target.binding ? run({ kind: "remove", key: target.binding.key }) : null);

  const edit = (patch: { key?: string; secretId?: string }) => {
    if (patch.key !== undefined) setKey(patch.key);
    if (patch.secretId !== undefined) setSecretId(patch.secretId);
    setConflict(null);
    setError(null);
  };

  return { key, secretId, conflict, error, busy, edit, save, remove };
}
