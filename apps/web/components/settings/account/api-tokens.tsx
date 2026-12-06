"use client";

import { type ReactNode, type RefObject, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { Input } from "@kandev/ui/input";
import { Spinner } from "@kandev/ui/spinner";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { IconCheck, IconCopy } from "@tabler/icons-react";
import { useOptionalAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { ApiError } from "@/lib/api/client";
import {
  listTokens,
  mintExternalAgentToken,
  mintToken,
  revokeToken,
  type ApiToken,
  type ExternalAgentAccess,
  type ExternalAgentManagementGrant,
  type ExternalAgentWorkspaceScope,
  type MintExternalAgentTokenRequest,
  type NonEmptyExternalAgentManagementGrants,
} from "@/lib/api/domains/auth-api";
import { isAdminIdentity } from "@/lib/auth/is-admin";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { SettingsErrorText } from "@/components/settings/settings-typography";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { createFocusReturnHandler } from "@/lib/dialog-focus-return";
import { ApiTokensDisabled, TokenRow } from "./api-tokens-rows";
import {
  MintTokenFormBody,
  type MintTokenFormProps,
  type TokenType,
  type WorkspaceScopeMode,
} from "./api-tokens-external-fields";

const EMPTY_WORKSPACES: { id: string; name: string }[] = [];
const selectAuthMode = (state: { auth: { mode: string } }) => state.auth.mode;
const selectWorkspaces = (state: { workspaces: { items: { id: string; name: string }[] } }) =>
  state.workspaces.items;
const selectIsAdmin = (state: {
  auth: { mode: "disabled" | "setup" | "enabled"; user?: { role?: string } | null };
}) => isAdminIdentity(state.auth.mode, state.auth.user?.role);

function useTokensList() {
  const { t } = useTranslation();
  const [tokens, setTokens] = useState<ApiToken[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const reload = useCallback(async () => {
    setError(null);
    try {
      const res = await listTokens({ cache: "no-store" });
      setTokens(res.tokens);
      setLoaded(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t("account:failedToLoadTokens"));
    }
  }, [t]);

  useEffect(() => {
    void reload();
  }, [reload]);

  return { tokens, loaded, error, reload };
}

function MintTokenResultBody({
  rawToken,
  copied,
  onCopy,
}: {
  rawToken: string;
  copied: boolean;
  onCopy: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 items-center gap-2">
      <Input
        readOnly
        value={rawToken}
        className="min-w-0 flex-1 font-mono text-xs"
        data-testid="api-tokens-raw-value"
      />
      <Button
        size="icon"
        variant="outline"
        className="cursor-pointer max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
        onClick={onCopy}
        aria-label={t("account:copyToken")}
        data-testid="api-tokens-copy"
      >
        {copied ? <IconCheck className="h-4 w-4" /> : <IconCopy className="h-4 w-4" />}
      </Button>
    </div>
  );
}

function TokenDialogBody({
  rawToken,
  copied,
  onCopy,
  form,
}: {
  rawToken: string | null;
  copied: boolean;
  onCopy: () => void;
  form: MintTokenFormProps;
}) {
  if (rawToken) {
    return <MintTokenResultBody rawToken={rawToken} copied={copied} onCopy={onCopy} />;
  }
  return <MintTokenFormBody {...form} />;
}

function TokenDialogFooter({
  rawToken,
  submitting,
  canSubmit,
  onDone,
  onCancel,
  onSubmit,
}: {
  rawToken: string | null;
  submitting: boolean;
  canSubmit: boolean;
  onDone: () => void;
  onCancel: () => void;
  onSubmit: () => void;
}) {
  const { t } = useTranslation();
  if (rawToken) {
    return (
      <Button className="cursor-pointer" onClick={onDone} data-dialog-default-action>
        {t("account:done")}
      </Button>
    );
  }
  return (
    <>
      <Button variant="outline" className="cursor-pointer" onClick={onCancel}>
        {t("account:cancel")}
      </Button>
      <Button
        className="cursor-pointer max-md:h-12 max-md:min-h-12 [@media(pointer:coarse)]:h-12 [@media(pointer:coarse)]:min-h-12"
        disabled={!canSubmit}
        onClick={onSubmit}
        data-testid="api-tokens-mint-submit"
      >
        {submitting ? t("account:creating") : t("account:createToken")}
      </Button>
    </>
  );
}

function TokenDialogShell({
  open,
  onOpenChange,
  isMobile,
  focusReturnRef,
  title,
  description,
  body,
  footer,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isMobile: boolean;
  focusReturnRef: RefObject<HTMLElement | null>;
  title: string;
  description: string;
  body: ReactNode;
  footer: ReactNode;
}) {
  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
        <DrawerContent
          data-testid="api-tokens-mint-dialog"
          className="flex max-h-[100dvh] flex-col"
        >
          <DrawerHeader className="shrink-0 px-4 py-3 text-left">
            <DrawerTitle>{title}</DrawerTitle>
            <DrawerDescription>{description}</DrawerDescription>
          </DrawerHeader>
          <div
            className="min-h-0 flex-1 overflow-y-auto px-4 py-2"
            data-testid="api-tokens-mint-scroll-body"
          >
            {body}
          </div>
          <DrawerFooter className="shrink-0 flex-row justify-end pb-[calc(1rem+env(safe-area-inset-bottom))]">
            {footer}
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid="api-tokens-mint-dialog"
        onCloseAutoFocus={createFocusReturnHandler(focusReturnRef)}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {body}
        <DialogFooter>{footer}</DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function buildExternalAgentRequest(
  name: string,
  workspaceScope: ExternalAgentWorkspaceScope,
  access: ExternalAgentAccess,
  managementGrants: ExternalAgentManagementGrant[],
): MintExternalAgentTokenRequest {
  if (
    access !== "manage" &&
    workspaceScope.mode === "selected" &&
    workspaceScope.workspace_ids.length === 1
  ) {
    return { name, workspace_id: workspaceScope.workspace_ids[0], access };
  }
  if (access === "manage") {
    return {
      name,
      workspace_scope: workspaceScope,
      access,
      management_grants: managementGrants as NonEmptyExternalAgentManagementGrants,
    };
  }
  return { name, workspace_scope: workspaceScope, access };
}

const DEFAULT_MANAGEMENT_GRANTS: ExternalAgentManagementGrant[] = [
  "tasks",
  "sessions",
  "workspaces",
  "agent_profiles",
];

type MintDialogResetters = {
  setName: (value: string) => void;
  setTokenType: (value: TokenType) => void;
  setWorkspaceScopeMode: (value: WorkspaceScopeMode) => void;
  setWorkspaceIDs: (value: string[]) => void;
  setAccess: (value: ExternalAgentAccess) => void;
  setManagementGrants: (value: ExternalAgentManagementGrant[]) => void;
  setError: (value: string | null) => void;
  setRawToken: (value: string | null) => void;
  setCopied: (value: boolean) => void;
  workspaceSelectionInitialized: { current: boolean };
};

function resetMintDialog(state: MintDialogResetters) {
  state.setName("");
  state.setTokenType("personal_access");
  state.setWorkspaceScopeMode("selected");
  state.setWorkspaceIDs([]);
  state.setAccess("read");
  state.setManagementGrants([...DEFAULT_MANAGEMENT_GRANTS]);
  state.setError(null);
  state.setRawToken(null);
  state.setCopied(false);
  state.workspaceSelectionInitialized.current = false;
}

type MintTokenSubmissionOptions = {
  name: string;
  tokenType: TokenType;
  externalWorkspaceScope: ExternalAgentWorkspaceScope;
  access: ExternalAgentAccess;
  managementGrants: ExternalAgentManagementGrant[];
  setError: (value: string | null) => void;
  setSubmitting: (value: boolean) => void;
  setRawToken: (value: string | null) => void;
  onCreated: () => void;
  translate: (key: string) => string;
};

async function submitMintTokenFromDialog(options: MintTokenSubmissionOptions) {
  options.setError(null);
  options.setSubmitting(true);
  try {
    const res =
      options.tokenType === "external_agent"
        ? await mintExternalAgentToken(
            buildExternalAgentRequest(
              options.name,
              options.externalWorkspaceScope,
              options.access,
              options.managementGrants,
            ),
          )
        : await mintToken({ name: options.name });
    options.setRawToken(res.token);
    options.onCreated();
  } catch (err) {
    options.setError(
      err instanceof ApiError ? err.message : options.translate("account:couldNotCreateToken"),
    );
  } finally {
    options.setSubmitting(false);
  }
}

function copyMintedToken(rawToken: string | null, setCopied: (value: boolean) => void) {
  if (!rawToken) return;
  void copyToClipboard(rawToken).then((success) => {
    if (success) setCopied(true);
  });
}

function useMintTokenDialogState(
  workspaces: { id: string; name: string }[],
  isAdmin: boolean,
  onCreated: () => void,
) {
  const { t } = useTranslation();
  const workspaceSelectionInitialized = useRef(false);
  const [name, setName] = useState("");
  const [tokenType, setTokenType] = useState<TokenType>("personal_access");
  const [workspaceScopeMode, setWorkspaceScopeMode] = useState<WorkspaceScopeMode>("selected");
  const [workspaceIDs, setWorkspaceIDs] = useState<string[]>([]);
  const [access, setAccess] = useState<ExternalAgentAccess>("read");
  const [managementGrants, setManagementGrants] = useState<ExternalAgentManagementGrant[]>([
    ...DEFAULT_MANAGEMENT_GRANTS,
  ]);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [rawToken, setRawToken] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const handleOpenChange = (next: boolean) => {
    if (!next)
      resetMintDialog({
        setName,
        setTokenType,
        setWorkspaceScopeMode,
        setWorkspaceIDs,
        setAccess,
        setManagementGrants,
        setError,
        setRawToken,
        setCopied,
        workspaceSelectionInitialized,
      });
  };

  useEffect(() => {
    if (
      tokenType === "external_agent" &&
      !workspaceSelectionInitialized.current &&
      workspaces.length > 0
    ) {
      setWorkspaceIDs([workspaces[0].id]);
      workspaceSelectionInitialized.current = true;
    }
  }, [tokenType, workspaces]);

  const externalWorkspaceScope: ExternalAgentWorkspaceScope =
    workspaceScopeMode === "selected"
      ? { mode: "selected", workspace_ids: workspaceIDs }
      : { mode: "all_accessible" };
  const hasWorkspaceReach =
    workspaceScopeMode === "selected" ? workspaceIDs.length > 0 : workspaces.length > 0;
  const canManageWithoutExistingWorkspace =
    workspaceScopeMode === "all_accessible" &&
    access === "manage" &&
    (managementGrants.includes("workspaces") ||
      (isAdmin && managementGrants.includes("agent_profiles")));
  const hasValidManagementGrants =
    access !== "manage" ||
    managementGrants.some((grant) =>
      ["tasks", "sessions", "workspaces", "agent_profiles"].includes(grant),
    );

  const onSubmit = () =>
    submitMintTokenFromDialog({
      name,
      tokenType,
      externalWorkspaceScope,
      access,
      managementGrants,
      setError,
      setSubmitting,
      setRawToken,
      onCreated,
      translate: t,
    });
  const copy = () => copyMintedToken(rawToken, setCopied);
  return {
    name,
    setName,
    tokenType,
    setTokenType,
    workspaceScopeMode,
    setWorkspaceScopeMode,
    workspaceIDs,
    setWorkspaceIDs,
    access,
    setAccess,
    managementGrants,
    setManagementGrants,
    error,
    submitting,
    rawToken,
    copied,
    externalWorkspaceScope,
    hasWorkspaceReach,
    canManageWithoutExistingWorkspace,
    hasValidManagementGrants,
    handleOpenChange,
    onSubmit,
    copy,
  };
}

function MintTokenDialog({
  open,
  onOpenChange,
  onCreated,
  workspaces,
  isAdmin,
  focusReturnRef,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
  workspaces: { id: string; name: string }[];
  isAdmin: boolean;
  focusReturnRef: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const state = useMintTokenDialogState(workspaces, isAdmin, onCreated);
  const {
    name,
    setName,
    tokenType,
    setTokenType,
    workspaceScopeMode,
    setWorkspaceScopeMode,
    workspaceIDs,
    setWorkspaceIDs,
    access,
    setAccess,
    managementGrants,
    setManagementGrants,
    error,
    submitting,
    rawToken,
    copied,
  } = state;
  const handleOpenChange = (next: boolean) => {
    state.handleOpenChange(next);
    onOpenChange(next);
  };

  const external = tokenType === "external_agent";
  const canSubmit =
    !!name &&
    (!external ||
      ((state.hasWorkspaceReach || state.canManageWithoutExistingWorkspace) &&
        state.hasValidManagementGrants)) &&
    !submitting;
  const title = rawToken ? t("account:tokenCreated") : t("account:createApiToken");
  let description = t("account:createApiTokenDescription");
  if (rawToken) {
    description = t("account:tokenShownOnlyOnce");
  } else if (external) {
    description = t("account:createExternalAgentTokenDescription");
  }
  const form = {
    name,
    setName,
    tokenType,
    setTokenType,
    workspaceScopeMode,
    setWorkspaceScopeMode,
    workspaceIDs,
    setWorkspaceIDs,
    access,
    setAccess,
    managementGrants,
    setManagementGrants,
    workspaces,
    isAdmin,
    error,
  };
  const body = (
    <TokenDialogBody rawToken={rawToken} copied={copied} onCopy={state.copy} form={form} />
  );
  return (
    <TokenDialogShell
      open={open}
      onOpenChange={handleOpenChange}
      isMobile={isMobile}
      focusReturnRef={focusReturnRef}
      title={title}
      description={description}
      body={body}
      footer={
        <TokenDialogFooter
          rawToken={rawToken}
          submitting={submitting}
          canSubmit={canSubmit}
          onDone={() => handleOpenChange(false)}
          onCancel={() => handleOpenChange(false)}
          onSubmit={() => void state.onSubmit()}
        />
      }
    />
  );
}

export function ApiTokens() {
  const { t } = useTranslation();
  const { tokens, loaded, error, reload } = useTokensList();
  const authMode = useOptionalAppStore(selectAuthMode, "enabled");
  const workspaces = useOptionalAppStore(selectWorkspaces, EMPTY_WORKSPACES);
  const isAdmin = useOptionalAppStore(selectIsAdmin, false);
  const [mintOpen, setMintOpen] = useState(false);
  const createButtonRef = useRef<HTMLButtonElement>(null);

  if (authMode === "disabled") {
    return (
      <div className="min-w-0 space-y-3" data-testid="api-tokens-card">
        <ApiTokensDisabled />
      </div>
    );
  }

  const onRevoke = async (id: string) => {
    await revokeToken(id);
    await reload();
  };

  return (
    <div className="min-w-0 space-y-3" data-testid="api-tokens-card">
      <div className="flex w-full justify-end">
        <Button
          size="sm"
          className={settingsActionClassName("cursor-pointer")}
          onClick={() => setMintOpen(true)}
          ref={createButtonRef}
          data-testid="api-tokens-create"
        >
          {t("account:newToken")}
        </Button>
      </div>
      <div className="space-y-3">
        {error && <SettingsErrorText data-testid="api-tokens-error">{error}</SettingsErrorText>}
        {!loaded && !error && (
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner className="size-4" /> {t("account:loadingTokens")}
          </div>
        )}
        {loaded &&
          tokens.map((token) => <TokenRow key={token.id} token={token} onRevoke={onRevoke} />)}
        {loaded && tokens.length === 0 && !error && (
          <p className="text-sm text-muted-foreground" data-testid="api-tokens-empty">
            {t("account:noTokensYet")}
          </p>
        )}
      </div>
      <MintTokenDialog
        open={mintOpen}
        onOpenChange={setMintOpen}
        onCreated={() => void reload()}
        workspaces={workspaces}
        isAdmin={isAdmin}
        focusReturnRef={createButtonRef}
      />
    </div>
  );
}
