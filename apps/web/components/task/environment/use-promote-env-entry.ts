"use client";

import { useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { getRepositoryAction, updateRepositoryAction } from "@/app/actions/workspaces";
import { createSecret, deleteSecret } from "@/lib/api/domains/secrets-api";
import { getWebSocketClient } from "@/lib/ws/connection";
import { requestTaskEnvironmentConflicts } from "@/lib/ws/task-environment";
import type { EnvFile, EnvFileEntry } from "@/lib/types/task-environment";
import { promoteEnvEntry, type PromoteRequest, type PromoteResult } from "./promote-env-entry";
import { submitEnvFileOps } from "./use-env-file-editor";

export type PromoteTarget = {
  file: EnvFile;
  entry: EnvFileEntry;
  repositoryId: string;
  repositoryName: string;
  /** Keys the repository already binds. */
  boundKeys: string[];
  /** Names of the workspace's existing secrets. */
  secretNames: string[];
};

type PromoteContext = {
  sessionId: string;
  workspaceId: string;
  taskEnvironmentId: string | null;
  target: PromoteTarget;
  onDone: () => void;
};

export function defaultSecretName(key: string, repositoryName: string): string {
  return `${key}-${repositoryName}`.toLowerCase().replace(/[^a-z0-9]+/g, "-");
}

/** Runs the promotion with real services and records the apply notice on success. */
export function usePromoteEnvEntry({
  sessionId,
  workspaceId,
  taskEnvironmentId,
  target,
  onDone,
}: PromoteContext) {
  const [outcome, setOutcome] = useState<PromoteResult | { status: "failed" } | null>(null);
  const [busy, setBusy] = useState(false);
  const upsertRepository = useAppStore((state) => state.upsertRepository);
  const markPending = useAppStore((state) => state.markEnvironmentApplyPending);
  const options = { cache: "no-store" as const, workspaceId };

  const promote = async (
    request: Omit<PromoteRequest, "workspaceId" | "repositoryId" | "key" | "value">,
  ) => {
    setBusy(true);
    try {
      const result = await promoteEnvEntry(
        {
          readRepository: getRepositoryAction,
          conflictOrigins: async (repositoryId, bindings, key) => {
            const client = getWebSocketClient();
            if (!client) return [];
            const conflicts = await requestTaskEnvironmentConflicts(client, sessionId, {
              repository_id: repositoryId,
              secret_bindings: bindings,
            });
            return conflicts.find((conflict) => conflict.key === key)?.origins ?? [];
          },
          createSecret: (req) =>
            createSecret(
              {
                name: req.secretName.trim(),
                value: req.value,
                scope: "workspace",
                workspace_id: workspaceId,
                owner_kind: req.ownerKind,
                ...(req.ownerKind === "workspace" ? { use_policy: req.usePolicy ?? "owner" } : {}),
              },
              options,
            ),
          deleteSecret: (id) => deleteSecret(id, options),
          updateBindings: (id, bindings, expectedUpdatedAt) =>
            updateRepositoryAction(id, {
              secret_bindings: bindings,
              expected_updated_at: expectedUpdatedAt,
            }),
          removeFromFile: async () =>
            (await submitEnvFileOps(sessionId, target.file, [
              { op: "remove", key: target.entry.key },
            ])) === null,
        },
        {
          ...request,
          workspaceId,
          repositoryId: target.repositoryId,
          key: target.entry.key,
          value: target.entry.value,
        },
      );
      if (result.status === "done" || result.status === "file_failed") {
        upsertRepository(workspaceId, result.repository);
        markPending(sessionId, taskEnvironmentId);
      }
      setOutcome(result);
      if (result.status === "done") onDone();
    } catch {
      setOutcome({ status: "failed" });
    } finally {
      setBusy(false);
    }
  };

  return { outcome, busy, promote, reset: () => setOutcome(null) };
}
