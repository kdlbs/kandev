"use client";

import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useLLMProxyCatalog } from "@/hooks/domains/settings/use-llm-proxy-catalog";
import {
  classifyLLMProxyHandlesError,
  useLLMProxyHandles,
  type LLMProxyHandlesError,
} from "@/hooks/domains/settings/use-llm-proxy-handles";
import type {
  CreateLLMProxySecretHandleRequest,
  LLMProxySecretHandle,
} from "@/lib/api/domains/llm-proxy-api";
import { SCOPE, hasScope } from "@/lib/types/team-access";
import { SettingsGroup } from "./settings-group";
import { LLMProxyHandleForm } from "./llm-proxy-handle-form";
import { llmProxyAuthKindLabel } from "./llm-proxy-handle-labels";
import { LLMProxyHandleRevokeConfirmation } from "./llm-proxy-handle-revoke-confirmation";

type HandlesState = ReturnType<typeof useLLMProxyHandles>;
type CatalogState = ReturnType<typeof useLLMProxyCatalog>;

function readExplanationKey(input: {
  authMode: string;
  authenticated: boolean;
  userId: string;
  workspaceFound: boolean;
  canRead: boolean;
}): string | null {
  if (input.authMode !== "enabled") return "settings:llmProxyHandlesAuthRequired";
  if (!input.authenticated || !input.userId) return "settings:llmProxyHandlesSignInRequired";
  if (!input.workspaceFound) return "settings:llmProxyHandlesNotFound";
  if (!input.canRead) return "settings:llmProxyHandlesViewerExplanation";
  return null;
}

function loadErrorMessageKey(error: LLMProxyHandlesError): string | null {
  switch (error) {
    case "auth_required":
      return "settings:llmProxyHandlesAuthRequired";
    case "forbidden":
      return "settings:llmProxyHandlesForbidden";
    case "unavailable":
      return "settings:llmProxyHandlesUnavailable";
    case "failed":
      return "settings:llmProxyHandlesLoadFailed";
    default:
      return null;
  }
}

function loadErrorCanRetry(error: LLMProxyHandlesError): boolean {
  return error === "unavailable" || error === "failed";
}

function isAccessDenied(error: LLMProxyHandlesError): boolean {
  return error === "auth_required" || error === "forbidden";
}

function revokeErrorMessageKey(error: LLMProxyHandlesError): string | null {
  switch (error) {
    case "auth_required":
      return "settings:llmProxyHandlesRevokeAuthRequired";
    case "forbidden":
      return "settings:llmProxyHandlesRevokeForbidden";
    case "unavailable":
      return "settings:llmProxyHandlesUnavailable";
    case "failed":
      return "settings:llmProxyHandlesRevokeFailed";
    default:
      return null;
  }
}

/** Derives read and manage authority from live auth and workspace scopes. */
function useLLMProxyHandleAccess(workspaceId: string) {
  const authMode = useAppStore((state) => state.auth?.mode ?? "disabled");
  const authenticated = useAppStore((state) => state.auth?.authenticated ?? false);
  const userId = useAppStore((state) => state.auth?.user?.id ?? "");
  const role = useAppStore((state) => state.auth?.user?.role ?? "");
  const workspace = useAppStore((state) =>
    state.workspaces?.items?.find((item) => item.id === workspaceId),
  );
  const isAdmin = useIsAdmin();
  // The synthetic admin used when auth is off must never unlock mutations.
  const authReady = authMode !== "disabled" && authenticated && Boolean(userId);
  const canRead =
    authReady &&
    authMode === "enabled" &&
    hasScope(workspace?.scopes, SCOPE.workspaceRead) &&
    hasScope(workspace?.scopes, SCOPE.sessionPrompt);
  const canManage =
    canRead && isAdmin && authReady && hasScope(workspace?.scopes, SCOPE.secretManage);
  const explanationKey = readExplanationKey({
    authMode,
    authenticated,
    userId,
    workspaceFound: Boolean(workspace),
    canRead,
  });
  return { identityKey: `${authMode}:${userId}:${role}`, canRead, canManage, explanationKey };
}

type HandleUiOptions = {
  handlesState: HandlesState;
  canRead: boolean;
  canCreate: boolean;
  contextKey: string;
};

function useContextVersion(contextKey: string) {
  const version = useRef(0);
  const previousContextKey = useRef(contextKey);
  if (previousContextKey.current !== contextKey) {
    previousContextKey.current = contextKey;
    version.current += 1;
  }
  return version;
}

function revokeConfirmationKey(handle: LLMProxySecretHandle | null): string {
  return handle ? handle.id : "closed";
}

/** Owns the create drawer state, revoke confirmation, and focus return. */
export function useLLMProxyHandleUi({
  handlesState,
  canRead,
  canCreate,
  contextKey,
}: HandleUiOptions) {
  const [formOpen, setFormOpen] = useState(false);
  const [revokeTarget, setRevokeTarget] = useState<LLMProxySecretHandle | null>(null);
  const [revokeError, setRevokeError] = useState<LLMProxyHandlesError>(null);
  const revokeInFlight = useRef<string | null>(null);
  const contextVersion = useContextVersion(contextKey);
  const addButtonRef = useRef<HTMLButtonElement | null>(null);
  const revokeFocusRef = useRef<HTMLElement | null>(null);
  const rowActionRefs = useRef(new Map<string, HTMLButtonElement>());

  useEffect(() => {
    setFormOpen(false);
    setRevokeTarget(null);
    setRevokeError(null);
  }, [contextKey]);

  useEffect(() => {
    if (canRead) return;
    setFormOpen(false);
    setRevokeTarget(null);
    setRevokeError(null);
  }, [canRead]);

  useEffect(() => {
    if (!canCreate) setFormOpen(false);
  }, [canCreate]);

  const registerRowAction = (handleId: string, element: HTMLButtonElement | null) => {
    if (element) rowActionRefs.current.set(handleId, element);
    else rowActionRefs.current.delete(handleId);
  };

  const openRevoke = (handle: LLMProxySecretHandle, trigger: HTMLButtonElement) => {
    revokeFocusRef.current = trigger;
    setRevokeError(null);
    setRevokeTarget(handle);
  };

  const closeRevoke = () => {
    setRevokeTarget(null);
    setRevokeError(null);
  };

  const confirmRevoke = async () => {
    if (!revokeTarget) return;
    const target = revokeTarget;
    const requestKey = `${contextKey}:${target.id}`;
    if (revokeInFlight.current === requestKey) return;
    revokeInFlight.current = requestKey;
    const requestVersion = contextVersion.current;
    const handles = handlesState.handles;
    const index = handles.findIndex((handle) => handle.id === target.id);
    const nextId = handles[index + 1]?.id ?? handles[index - 1]?.id;
    setRevokeError(null);
    try {
      await handlesState.revoke(target.id);
      if (contextVersion.current !== requestVersion) return;
      const next =
        (nextId ? rowActionRefs.current.get(nextId) : undefined) ??
        addButtonRef.current ??
        revokeFocusRef.current;
      revokeFocusRef.current = next;
      setRevokeTarget(null);
      if (next) {
        queueMicrotask(() => {
          if (next.isConnected) next.focus({ preventScroll: true });
        });
      }
    } catch (failure) {
      if (contextVersion.current === requestVersion) {
        setRevokeError(classifyLLMProxyHandlesError(failure));
      }
      throw failure;
    } finally {
      if (revokeInFlight.current === requestKey) revokeInFlight.current = null;
    }
  };

  const createHandle = async (payload: CreateLLMProxySecretHandleRequest) => {
    const requestVersion = contextVersion.current;
    const created = await handlesState.create(payload);
    if (contextVersion.current === requestVersion) setFormOpen(false);
    return created;
  };

  return {
    formOpen,
    setFormOpen,
    revokeTarget,
    revokeError,
    revoking: handlesState.revokingId !== null,
    addButtonRef,
    revokeFocusRef,
    registerRowAction,
    openRevoke,
    closeRevoke,
    confirmRevoke,
    createHandle,
  };
}

function LLMProxyHandlesStatus({ state, onRetry }: { state: HandlesState; onRetry: () => void }) {
  const { t } = useTranslation();
  if (state.loading && state.handles.length === 0) {
    return (
      <p role="status" className="py-2 text-sm text-muted-foreground">
        {t("settings:llmProxyHandlesLoading")}
      </p>
    );
  }
  const errorKey = loadErrorMessageKey(state.error);
  if (errorKey) {
    return (
      <div role="alert" className="space-y-2 py-2">
        <p className="text-sm text-muted-foreground">{t(errorKey)}</p>
        {loadErrorCanRetry(state.error) && (
          <Button variant="outline" onClick={onRetry}>
            {t("settings:llmProxyHandlesRetry")}
          </Button>
        )}
      </div>
    );
  }
  if (!state.loaded && !state.loading) {
    return (
      <p role="status" className="py-2 text-sm text-muted-foreground">
        {t("settings:llmProxyHandlesLoading")}
      </p>
    );
  }
  if (state.loaded && state.handles.length === 0) {
    return (
      <p className="py-2 text-sm text-muted-foreground">{t("settings:llmProxyHandlesEmpty")}</p>
    );
  }
  return null;
}

function LLMProxyCatalogNotice({
  catalog,
  onRetry,
}: {
  catalog: CatalogState;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (!catalog.loaded && !catalog.error) {
    return (
      <p role="status" className="py-2 text-sm text-muted-foreground">
        {t("settings:llmProxyHandlesCatalogLoading")}
      </p>
    );
  }
  if (catalog.error) {
    return (
      <div role="alert" className="space-y-2 py-2">
        <p className="text-sm text-muted-foreground">
          {t("settings:llmProxyHandlesCatalogUnavailable")}
        </p>
        <Button variant="outline" onClick={onRetry}>
          {t("settings:llmProxyHandlesRetry")}
        </Button>
      </div>
    );
  }
  if (catalog.loaded && (catalog.catalog?.routes.length ?? 0) === 0) {
    return (
      <p className="py-2 text-sm text-muted-foreground">
        {t("settings:llmProxyHandlesCatalogEmpty")}
      </p>
    );
  }
  return null;
}

function addHandleAction({
  canManage,
  disabled,
  buttonRef,
  onOpen,
  label,
}: {
  canManage: boolean;
  disabled: boolean;
  buttonRef: RefObject<HTMLButtonElement | null>;
  onOpen: () => void;
  label: string;
}): ReactNode {
  if (!canManage) return undefined;
  return (
    <Button
      ref={buttonRef}
      data-testid="llm-proxy-handle-add"
      disabled={disabled}
      className="w-full md:w-auto"
      onClick={onOpen}
    >
      {label}
    </Button>
  );
}

function LLMProxyHandleRow({
  handle,
  canManage,
  busy,
  onRevoke,
  registerAction,
}: {
  handle: LLMProxySecretHandle;
  canManage: boolean;
  busy: boolean;
  onRevoke: (handle: LLMProxySecretHandle, trigger: HTMLButtonElement) => void;
  registerAction: (handleId: string, element: HTMLButtonElement | null) => void;
}) {
  const { t } = useTranslation();
  return (
    <li
      data-testid={`llm-proxy-handle-row-${handle.id}`}
      className="flex min-w-0 flex-col gap-3 py-3 md:flex-row md:items-center md:justify-between"
    >
      <div className="min-w-0 space-y-1">
        <p className="wrap-anywhere text-sm font-medium text-foreground">{handle.name}</p>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
          <span className="wrap-anywhere font-mono">{handle.route_id}</span>
          <span aria-hidden="true">·</span>
          <span>{llmProxyAuthKindLabel(t, handle.auth_kind)}</span>
        </p>
      </div>
      {canManage && (
        <Button
          ref={(element) => registerAction(handle.id, element)}
          variant="outline"
          data-testid={`llm-proxy-handle-revoke-${handle.id}`}
          aria-label={t("settings:llmProxyHandlesRevokeNamed", { name: handle.name })}
          disabled={busy}
          className="w-full md:w-auto"
          onClick={(event) => onRevoke(handle, event.currentTarget)}
        >
          {t("settings:llmProxyHandlesRevoke")}
        </Button>
      )}
    </li>
  );
}

function LLMProxyHandlesList({
  handles,
  canManage,
  busy,
  onRevoke,
  registerAction,
}: {
  handles: LLMProxySecretHandle[];
  canManage: boolean;
  busy: boolean;
  onRevoke: (handle: LLMProxySecretHandle, trigger: HTMLButtonElement) => void;
  registerAction: (handleId: string, element: HTMLButtonElement | null) => void;
}) {
  return (
    <ul className="divide-y divide-border/70">
      {handles.map((handle) => (
        <LLMProxyHandleRow
          key={handle.id}
          handle={handle}
          canManage={canManage}
          busy={busy}
          onRevoke={onRevoke}
          registerAction={registerAction}
        />
      ))}
    </ul>
  );
}

/** Metadata-only workspace group for admin-bound LLM proxy secret-use handles. */
export function LLMProxyHandlesGroup({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const access = useLLMProxyHandleAccess(workspaceId);
  const identityKey = access.identityKey;
  const contextKey = `${workspaceId}:${identityKey}`;
  const handlesState = useLLMProxyHandles({
    workspaceId,
    enabled: access.canRead,
    identityKey,
  });
  const catalogState = useLLMProxyCatalog({ enabled: access.canManage });
  const routes = catalogState.catalog?.routes ?? [];
  const canCreate = access.canManage && catalogState.loaded && routes.length > 0;
  const ui = useLLMProxyHandleUi({
    handlesState,
    canRead: access.canRead,
    canCreate,
    contextKey,
  });
  const revokeErrorKey = revokeErrorMessageKey(ui.revokeError);
  const addDisabled = !canCreate || isAccessDenied(handlesState.error);
  const action = addHandleAction({
    canManage: access.canManage,
    disabled: addDisabled,
    buttonRef: ui.addButtonRef,
    onOpen: () => ui.setFormOpen(true),
    label: t("settings:llmProxyHandlesAdd"),
  });

  return (
    <>
      <SettingsGroup
        title={t("settings:llmProxyHandlesTitle")}
        description={t("settings:llmProxyHandlesDescription")}
        action={action}
        data-testid="llm-proxy-handles-group"
        contentClassName="space-y-1 px-4 py-3"
      >
        {access.explanationKey ? (
          <p className="py-2 text-sm text-muted-foreground">{t(access.explanationKey)}</p>
        ) : (
          <>
            {access.canManage && (
              <LLMProxyCatalogNotice catalog={catalogState} onRetry={catalogState.retry} />
            )}
            <LLMProxyHandlesStatus state={handlesState} onRetry={handlesState.refresh} />
            {!handlesState.error && handlesState.handles.length > 0 && (
              <LLMProxyHandlesList
                handles={handlesState.handles}
                canManage={access.canManage}
                busy={ui.revoking}
                onRevoke={ui.openRevoke}
                registerAction={ui.registerRowAction}
              />
            )}
          </>
        )}
      </SettingsGroup>
      {ui.formOpen && canCreate && (
        <LLMProxyHandleForm
          key={contextKey}
          routes={routes}
          creating={handlesState.creating}
          onCancel={() => ui.setFormOpen(false)}
          onSubmit={ui.createHandle}
        />
      )}
      <LLMProxyHandleRevokeConfirmation
        key={revokeConfirmationKey(ui.revokeTarget)}
        open={ui.revokeTarget !== null}
        handle={ui.revokeTarget}
        targetKey={ui.revokeTarget?.id ?? ""}
        errorMessage={revokeErrorKey ? t(revokeErrorKey) : null}
        busy={ui.revoking}
        triggerRef={ui.revokeFocusRef}
        onCancel={ui.closeRevoke}
        onConfirm={ui.confirmRevoke}
      />
    </>
  );
}
