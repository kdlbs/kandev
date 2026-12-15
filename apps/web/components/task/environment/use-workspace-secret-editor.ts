"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import {
  createSecret,
  deleteSecret,
  listSecretReferences,
  updateSecret,
} from "@/lib/api/domains/secrets-api";
import type {
  SecretListItem,
  SecretReference,
  SharedSecretUsePolicy,
} from "@/lib/types/http-secrets";
import { secretReferencesFromError } from "@/components/settings/secret-delete-error";

type OwnerKind = "user" | "workspace";

type SecretEditorContext = {
  workspaceId: string;
  sessionId: string;
  taskEnvironmentId: string | null;
  /** The edited secret; null when creating one. */
  secret: SecretListItem | null;
  /** True when a repository attached to this task binds the secret. */
  boundToTask: boolean;
  defaultOwnerKind: OwnerKind;
  onSaved: () => void;
};

/** Where the secret is used; `references` stays null until a read succeeds. */
function useSecretReferences(secret: SecretListItem | null, workspaceId: string) {
  const [references, setReferences] = useState<SecretReference[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!secret) return;
    let cancelled = false;
    listSecretReferences(secret.id, { cache: "no-store", workspaceId })
      .then((items) => !cancelled && setReferences(items))
      .catch(() => !cancelled && setFailed(true));
    return () => {
      cancelled = true;
    };
  }, [secret, workspaceId, attempt]);
  const retry = () => {
    setFailed(false);
    setAttempt((count) => count + 1);
  };
  return { references, setReferences, failed, retry };
}

/** Draft and save flow for one Workspace secret, including the Shared confirmation step. */
export function useWorkspaceSecretEditor(context: SecretEditorContext) {
  const { workspaceId, secret, onSaved } = context;
  const { t } = useTranslation();
  const [name, setName] = useState(secret?.name ?? "");
  const [value, setValue] = useState("");
  const [ownerKind, setOwnerKind] = useState<OwnerKind>(
    secret?.owner_kind === "workspace" ? "workspace" : context.defaultOwnerKind,
  );
  const [usePolicy, setUsePolicy] = useState<SharedSecretUsePolicy>(secret?.use_policy ?? "owner");
  const [confirming, setConfirming] = useState<"shared" | "delete" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const referenceState = useSecretReferences(secret, workspaceId);
  const { references, setReferences } = referenceState;
  // Edits and deletion wait until the secret's references are known.
  const referencesKnown = secret === null || references !== null;
  const markPending = useAppStore((state) => state.markEnvironmentApplyPending);
  const options = { cache: "no-store" as const, workspaceId };

  const attempt = async (action: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try {
      await action();
      if (context.boundToTask) markPending(context.sessionId, context.taskEnvironmentId);
      onSaved();
    } catch (err) {
      const blocking = secretReferencesFromError(err);
      if (blocking) setReferences(blocking);
      setError(t(blocking ? "task:envPanelSecretInUse" : "task:envPanelSaveFailed"));
    } finally {
      setBusy(false);
      setConfirming(null);
    }
  };

  const persist = () =>
    attempt(async () => {
      if (secret) {
        await updateSecret(
          secret.id,
          {
            name: name.trim(),
            ...(value ? { value } : {}),
            ...(ownerKind === "workspace" ? { use_policy: usePolicy } : {}),
          },
          options,
        );
        return;
      }
      await createSecret(
        {
          name: name.trim(),
          value,
          scope: "workspace",
          workspace_id: workspaceId,
          ...(ownerKind === "workspace"
            ? { owner_kind: "workspace" as const, use_policy: usePolicy }
            : { owner_kind: "user" as const }),
        },
        options,
      );
    });

  const save = () => {
    if (ownerKind === "workspace" && confirming !== "shared") {
      setConfirming("shared");
      return;
    }
    void persist();
  };

  const requestDelete = () => setConfirming("delete");
  const confirmDelete = () =>
    secret ? void attempt(() => deleteSecret(secret.id, options)) : undefined;

  return {
    name,
    setName,
    value,
    setValue,
    ownerKind,
    setOwnerKind,
    usePolicy,
    setUsePolicy,
    references,
    referencesFailed: referenceState.failed,
    retryReferences: referenceState.retry,
    confirming,
    cancelConfirm: () => setConfirming(null),
    error,
    busy,
    canSave: name.trim() !== "" && (secret !== null || value !== "") && !busy && referencesKnown,
    save,
    requestDelete,
    confirmDelete,
  };
}
