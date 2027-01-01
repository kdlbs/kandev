"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { createSecret } from "@/lib/api/domains/secrets-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { SharedSecretUsePolicy } from "@/lib/types/http-secrets";

type OwnerKind = "user" | "workspace";

type SecretEditorContext = {
  workspaceId: string;
  defaultOwnerKind: OwnerKind;
  onSaved: (secret: SecretListItem) => void;
};

/** Creation form for a Workspace-scoped secret opened from a binding editor. */
export function useWorkspaceSecretEditor(context: SecretEditorContext) {
  const { workspaceId, onSaved } = context;
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [value, setValue] = useState("");
  const [ownerKind, setOwnerKind] = useState<OwnerKind>(context.defaultOwnerKind);
  const [usePolicy, setUsePolicy] = useState<SharedSecretUsePolicy>("owner");
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [creationUncertain, setCreationUncertain] = useState(false);
  const submitLock = useRef(false);

  const persist = async () => {
    if (submitLock.current || creationUncertain) return;
    submitLock.current = true;
    setBusy(true);
    setError(null);
    try {
      const secret = await createSecret(
        {
          name: name.trim(),
          value,
          scope: "workspace",
          workspace_id: workspaceId,
          ...(ownerKind === "workspace"
            ? { owner_kind: "workspace" as const, use_policy: usePolicy }
            : { owner_kind: "user" as const }),
        },
        { cache: "no-store" },
      );
      setValue("");
      onSaved(secret);
    } catch {
      setValue("");
      setCreationUncertain(true);
      setError(t("task:envPanelSecretCreationUncertain"));
    } finally {
      setBusy(false);
      setConfirming(false);
      submitLock.current = false;
    }
  };

  const save = () => {
    if (ownerKind === "workspace" && !confirming) {
      setConfirming(true);
      return;
    }
    void persist();
  };

  return {
    name,
    setName,
    value,
    setValue,
    ownerKind,
    setOwnerKind,
    usePolicy,
    setUsePolicy,
    confirming,
    cancelConfirm: () => setConfirming(false),
    error,
    creationUncertain,
    busy,
    canSave: name.trim() !== "" && value !== "" && !busy && !creationUncertain,
    save,
  };
}
