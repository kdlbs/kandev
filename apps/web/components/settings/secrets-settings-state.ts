"use client";

import { useCallback, useMemo, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { useToast } from "@/components/toast-provider";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import type { ApiRequestOptions } from "@/lib/api/client";
import {
  createSecret,
  updateSecret,
  deleteSecret,
  listSecretReferences,
} from "@/lib/api/domains/secrets-api";
import { useRequest } from "@/lib/http/use-request";
import type {
  SecretListItem,
  SecretReference,
  SecretScope,
  SharedSecretUsePolicy,
  UpdateSecretRequest,
} from "@/lib/types/http-secrets";
import { defaultFormState, type SecretFormState } from "./secret-form";
import { secretDeleteErrorMessage, secretReferencesFromError } from "./secret-delete-error";

/* ------------------------------------------------------------------ */
/*  State + actions hooks                                              */
/* ------------------------------------------------------------------ */

/** Holds the secrets list plus all settings-panel UI state (editing, create form, delete/transfer targets). */
export function useSecretsState(
  scope: SecretScope,
  workspaceId?: string,
  initialItems?: SecretListItem[],
) {
  const { loaded, failed, items, addSecret, updateSecret, removeSecret } = useSecrets(
    scope,
    workspaceId,
    initialItems,
    scope === "global",
  );

  const [editingId, setEditingId] = useState<string | null>(null);
  const [showCreate, setShowCreate] = useState(false);
  const [formState, setFormState] = useState<SecretFormState>(defaultFormState);
  const [deleteTarget, setDeleteTarget] = useState<SecretListItem | null>(null);
  const [deleteReferences, setDeleteReferences] = useState<SecretReference[] | null>(null);
  const [transferTarget, setTransferTarget] = useState<SecretListItem | null>(null);
  const [transferOpen, setTransferOpen] = useState(false);
  const [usageTarget, setUsageTarget] = useState<SecretListItem | null>(null);
  const [usageOpen, setUsageOpen] = useState(false);
  const usageTriggerRef = useRef<HTMLButtonElement | null>(null);
  const [shareConfirmationOpen, setShareConfirmationOpen] = useState(false);

  return {
    loaded,
    failed,
    items,
    addSecret,
    updateSecretInStore: updateSecret,
    removeSecret,
    scope,
    workspaceId,
    editingId,
    setEditingId,
    showCreate,
    setShowCreate,
    formState,
    setFormState,
    deleteTarget,
    setDeleteTarget,
    deleteReferences,
    setDeleteReferences,
    transferTarget,
    setTransferTarget,
    transferOpen,
    setTransferOpen,
    usageTarget,
    setUsageTarget,
    usageOpen,
    setUsageOpen,
    usageTriggerRef,
    shareConfirmationOpen,
    setShareConfirmationOpen,
  };
}

/**
 * Remembers the focused element when a transfer dialog opens and returns
 * focus to it on close. Radix restores to a stale node when the settings list
 * re-renders mid-close, leaving focus on <body>; this makes the keyboard
 * contract deterministic.
 */
function useTransferFocusRestore() {
  const triggerRef = useRef<HTMLElement | null>(null);
  const rememberTransferTrigger = useCallback(() => {
    triggerRef.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
  }, []);
  const restoreTransferTrigger = useCallback(() => {
    const trigger = triggerRef.current;
    triggerRef.current = null;
    if (trigger) {
      window.setTimeout(() => {
        if (document.contains(trigger)) {
          trigger.focus();
        }
      }, 0);
    }
  }, []);
  return { rememberTransferTrigger, restoreTransferTrigger };
}

/** Builds the create/update/delete request runners that mutate the store and reset the form on success. */
function useSecretRequests(
  scope: SecretScope,
  workspaceId: string | undefined,
  requestOptions: ApiRequestOptions,
  deps: {
    addToStore: (item: SecretListItem) => void;
    updateSecretInStore: (item: SecretListItem) => void;
    removeFromStore: (id: string) => void;
    resetForm: () => void;
    editingId: string | null;
  },
) {
  const { addToStore, updateSecretInStore, removeFromStore, resetForm, editingId } = deps;
  const createRequest = useRequest(async (s: SecretFormState) => {
    const item = await createSecret(
      {
        name: s.name.trim(),
        value: s.value,
        ...(scope === "workspace" && workspaceId
          ? {
              scope: "workspace" as const,
              workspace_id: workspaceId,
              ...(s.ownerKind === "workspace"
                ? { owner_kind: "workspace" as const, use_policy: s.usePolicy }
                : { owner_kind: "user" as const }),
            }
          : {
              scope: "global" as const,
              ...(s.ownerKind === "org"
                ? {
                    owner_kind: "org" as const,
                    access_policy: s.accessPolicy ?? "admins_only",
                    allowed_workspace_ids: s.allowedWorkspaceIds ?? [],
                  }
                : {}),
            }),
      },
      requestOptions,
    );
    addToStore(item);
    resetForm();
  });
  const updateRequest = useRequest(
    async (id: string, s: SecretFormState, orgPolicyBaseline?: OrgSecretPolicyBaseline) => {
      const payload: UpdateSecretRequest = {
        name: s.name.trim(),
      };
      if (s.value.trim()) payload.value = s.value;
      if (s.ownerKind === "workspace") payload.use_policy = s.usePolicy;
      if (s.ownerKind === "org") {
        const accessPolicy = s.accessPolicy ?? "admins_only";
        const policyChanged = !orgPolicyBaseline || accessPolicy !== orgPolicyBaseline.accessPolicy;
        if (policyChanged) {
          payload.access_policy = accessPolicy;
        }
        if (
          accessPolicy === "selected_workspaces" &&
          (policyChanged ||
            !sameWorkspaceIds(
              s.allowedWorkspaceIds ?? [],
              orgPolicyBaseline?.allowedWorkspaceIds ?? [],
            ))
        ) {
          payload.allowed_workspace_ids = s.allowedWorkspaceIds ?? [];
        }
      }
      const item = await updateSecret(id, payload, requestOptions);
      updateSecretInStore(item);
      resetForm();
    },
  );
  const deleteRequest = useRequest(async (id: string) => {
    await deleteSecret(id, requestOptions);
    removeFromStore(id);
    if (editingId === id) resetForm();
  });
  return { createRequest, updateRequest, deleteRequest };
}

/** Owns reference preflight, cancellation ordering, and the final guarded deletion. */
function useSecretDeleteActions(
  state: ReturnType<typeof useSecretsState>,
  requestOptions: ApiRequestOptions,
  deleteRequest: ReturnType<typeof useSecretRequests>["deleteRequest"],
) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const requestGeneration = useRef(0);
  const { deleteTarget, deleteReferences, setDeleteTarget, setDeleteReferences } = state;
  const closeDelete = () => {
    requestGeneration.current += 1;
    setDeleteTarget(null);
    setDeleteReferences(null);
  };
  const openDelete = async (secret: SecretListItem) => {
    const generation = requestGeneration.current + 1;
    requestGeneration.current = generation;
    setDeleteTarget(secret);
    setDeleteReferences(null);
    try {
      const references = await listSecretReferences(secret.id, requestOptions);
      if (requestGeneration.current !== generation) return;
      setDeleteReferences(references);
    } catch {
      if (requestGeneration.current !== generation) return;
      setDeleteTarget(null);
      setDeleteReferences(null);
      toast({ description: t("settings:secretReferencesLoadFailed"), variant: "error" });
    }
  };
  const confirmDelete = () => {
    if (!deleteTarget || deleteReferences === null || deleteReferences.length > 0) return;
    const target = deleteTarget;
    setDeleteTarget(null);
    setDeleteReferences(null);
    return deleteRequest.run(target.id).catch((error: unknown) => {
      const references = secretReferencesFromError(error);
      if (references !== null) {
        setDeleteTarget(target);
        setDeleteReferences(references);
        return;
      }
      toast({ description: secretDeleteErrorMessage(error, t), variant: "error" });
    });
  };
  return {
    referencesLoading: deleteTarget !== null && deleteReferences === null,
    openDelete: (secret: SecretListItem) => void openDelete(secret),
    closeDelete,
    confirmDelete,
  };
}

type FormStateSetter = (
  state: SecretFormState | ((prev: SecretFormState) => SecretFormState),
) => void;

/** Owns the transfer, usage, and share-confirmation actions. */
function useSharingActions(
  state: ReturnType<typeof useSecretsState>,
  setFormState: FormStateSetter,
) {
  const { rememberTransferTrigger, restoreTransferTrigger } = useTransferFocusRestore();
  const { setTransferTarget, setTransferOpen } = state;
  return {
    openTransfer: (secret: SecretListItem) => {
      // Remember the focused Copy/Move button; close restores it because
      // Radix targets a stale node when the list re-renders mid-close.
      rememberTransferTrigger();
      setTransferTarget(secret);
      setTransferOpen(true);
    },
    closeTransfer: () => {
      setTransferOpen(false);
      restoreTransferTrigger();
    },
    openUsage: (secret: SecretListItem, trigger: HTMLButtonElement | null) => {
      state.usageTriggerRef.current = trigger;
      state.setUsageTarget(secret);
      state.setUsageOpen(true);
    },
    closeUsage: () => {
      state.setUsageOpen(false);
    },
    requestUsePolicyChange: (policy: SharedSecretUsePolicy) => {
      if (policy === "collaborators") {
        state.setShareConfirmationOpen(true);
        return;
      }
      setFormState((prev) => ({ ...prev, usePolicy: policy }));
    },
    cancelShareConfirmation: () => {
      state.setShareConfirmationOpen(false);
    },
    confirmShareConfirmation: () => {
      setFormState((prev) => ({ ...prev, usePolicy: "collaborators" }));
      state.setShareConfirmationOpen(false);
    },
  };
}

/** Composes request runners and UI actions (create, edit, delete, transfer) from the secrets state. */
export function useSecretsActions(state: ReturnType<typeof useSecretsState>) {
  const {
    addSecret: addToStore,
    updateSecretInStore,
    removeSecret: removeFromStore,
    editingId,
    setEditingId,
    setShowCreate,
    setFormState,
    formState,
    scope,
    workspaceId,
  } = state;
  const orgPolicyBaseline = useRef<OrgSecretPolicyBaseline | null>(null);
  const sharing = useSharingActions(state, setFormState);
  const requestOptions = {
    cache: "no-store" as const,
    ...(scope === "workspace" && workspaceId ? { workspaceId } : {}),
  };
  const resetForm = useCallback(() => {
    orgPolicyBaseline.current = null;
    setEditingId(null);
    setShowCreate(false);
    setFormState(defaultFormState);
  }, [setEditingId, setShowCreate, setFormState]);

  const isValid = useMemo(
    () =>
      formState.name.trim().length > 0 && (editingId ? true : formState.value.trim().length > 0),
    [formState, editingId],
  );
  const { createRequest, updateRequest, deleteRequest } = useSecretRequests(
    scope,
    workspaceId,
    requestOptions,
    {
      addToStore,
      updateSecretInStore,
      removeFromStore,
      resetForm,
      editingId,
    },
  );
  const deletion = useSecretDeleteActions(state, requestOptions, deleteRequest);
  const isBusy =
    createRequest.isLoading ||
    updateRequest.isLoading ||
    deleteRequest.isLoading ||
    deletion.referencesLoading;

  return {
    resetForm,
    isValid,
    isBusy,
    handleCreate: async () => {
      if (!isValid || isBusy) return;
      await createRequest.run(formState);
    },
    createSecret: async (draft: SecretFormState) => {
      await createRequest.run(draft);
    },
    handleUpdate: async () => {
      if (!isValid || isBusy || !editingId) return;
      await updateRequest.run(editingId, formState, orgPolicyBaseline.current ?? undefined);
    },
    startEditing: (secret: SecretListItem) => {
      orgPolicyBaseline.current =
        secret.owner_kind === "org"
          ? {
              accessPolicy: secret.access_policy ?? "admins_only",
              allowedWorkspaceIds: [...(secret.allowed_workspace_ids ?? [])],
            }
          : null;
      setEditingId(secret.id);
      setShowCreate(false);
      setFormState({
        name: secret.name,
        value: "",
        ownerKind: secret.owner_kind ?? "user",
        ...(secret.owner_kind === "org"
          ? {
              accessPolicy: secret.access_policy ?? "admins_only",
              allowedWorkspaceIds: secret.allowed_workspace_ids ?? [],
            }
          : {}),
        usePolicy: secret.use_policy ?? "owner",
      });
    },
    startCreate: () => {
      orgPolicyBaseline.current = null;
      setEditingId(null);
      setShowCreate(true);
      setFormState(defaultFormState);
    },
    openDelete: deletion.openDelete,
    closeDelete: deletion.closeDelete,
    confirmDelete: deletion.confirmDelete,
    ...sharing,
    items: state.items,
  };
}

type OrgSecretPolicyBaseline = {
  accessPolicy: NonNullable<SecretFormState["accessPolicy"]>;
  allowedWorkspaceIds: string[];
};

function sameWorkspaceIds(left: string[], right: string[]) {
  if (left.length !== right.length) return false;
  const sortedLeft = [...left].sort();
  const sortedRight = [...right].sort();
  return sortedLeft.every((id, index) => id === sortedRight[index]);
}

/* ------------------------------------------------------------------ */
/*  Draft metadata                                                     */
/* ------------------------------------------------------------------ */

function secretFormRevision(state: SecretFormState) {
  return JSON.stringify({
    name: state.name.trim(),
    value: state.value,
    ownerKind: state.ownerKind,
    usePolicy: state.usePolicy,
    ...(state.ownerKind === "org"
      ? {
          accessPolicy: state.accessPolicy ?? "admins_only",
          allowedWorkspaceIds: [...(state.allowedWorkspaceIds ?? [])].sort(),
        }
      : {}),
  });
}

/** Computes the edit draft's revision, dirty flag, and baseline from the current form state. */
export function getSecretEditState(
  items: SecretListItem[],
  editingId: string | null,
  formState: SecretFormState,
) {
  const editingSecret = items.find((secret) => secret.id === editingId);
  const revision = secretFormRevision(formState);
  const baseline: SecretFormState = {
    name: editingSecret?.name ?? "",
    value: "",
    ownerKind: editingSecret?.owner_kind ?? "user",
    ...(editingSecret?.owner_kind === "org"
      ? {
          accessPolicy: editingSecret.access_policy ?? "admins_only",
          allowedWorkspaceIds: editingSecret.allowed_workspace_ids ?? [],
        }
      : {}),
    usePolicy: editingSecret?.use_policy ?? "owner",
  };
  const savedRevision = secretFormRevision(baseline);
  return {
    revision,
    isDirty: Boolean(editingId) && revision !== savedRevision,
    baseline,
  };
}

/** Computes the combined draft metadata (dirty flag, revision) covering both create and edit states. */
export function getSecretDraftMeta(
  items: SecretListItem[],
  editingId: string | null,
  showCreate: boolean,
  formState: SecretFormState,
) {
  const edit = getSecretEditState(items, editingId, formState);
  return {
    edit,
    isDirty: showCreate || edit.isDirty,
    revision: `${showCreate ? "new" : (editingId ?? "none")}:${edit.revision}`,
  };
}

export type SecretsSettingsState = {
  loaded: boolean;
  failed?: boolean;
  items: SecretListItem[];
  addSecret: (item: SecretListItem) => void;
  updateSecretInStore: (item: SecretListItem) => void;
  removeSecret: (id: string) => void;
  scope: SecretScope;
  workspaceId?: string;
  editingId: string | null;
  setEditingId: (id: string | null) => void;
  showCreate: boolean;
  setShowCreate: (show: boolean) => void;
  formState: SecretFormState;
  setFormState: (state: SecretFormState | ((prev: SecretFormState) => SecretFormState)) => void;
  deleteTarget: SecretListItem | null;
  setDeleteTarget: (target: SecretListItem | null) => void;
  deleteReferences: SecretReference[] | null;
  setDeleteReferences: (references: SecretReference[] | null) => void;
  transferTarget: SecretListItem | null;
  setTransferTarget: (target: SecretListItem | null) => void;
  transferOpen: boolean;
  setTransferOpen: (open: boolean) => void;
  usageTarget: SecretListItem | null;
  setUsageTarget: (target: SecretListItem | null) => void;
  usageOpen: boolean;
  setUsageOpen: (open: boolean) => void;
  usageTriggerRef: RefObject<HTMLButtonElement | null>;
  shareConfirmationOpen: boolean;
  setShareConfirmationOpen: (open: boolean) => void;
};

export type SecretsSettingsActions = {
  resetForm: () => void;
  isValid: boolean;
  isBusy: boolean;
  handleCreate: () => Promise<void>;
  createSecret: (draft: SecretFormState) => Promise<void>;
  handleUpdate: () => Promise<void>;
  startEditing: (secret: SecretListItem) => void;
  startCreate: () => void;
  openDelete: (secret: SecretListItem) => void;
  closeDelete: () => void;
  confirmDelete: () => void | Promise<void>;
  openTransfer: (secret: SecretListItem) => void;
  closeTransfer: () => void;
  openUsage: (secret: SecretListItem, trigger: HTMLButtonElement | null) => void;
  closeUsage: () => void;
  requestUsePolicyChange: (policy: SharedSecretUsePolicy) => void;
  cancelShareConfirmation: () => void;
  confirmShareConfirmation: () => void;
  items: SecretListItem[];
};
