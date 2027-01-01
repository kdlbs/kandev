"use client";

import { type RefObject, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Spinner } from "@kandev/ui/spinner";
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
} from "@/lib/api/domains/auth-api";
import { isAdminIdentity } from "@/lib/auth/is-admin";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { SettingsErrorText } from "@/components/settings/settings-typography";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { TokenDialogShell } from "./api-tokens-dialog-shell";
import { ApiTokensDisabled, TokenRow } from "./api-tokens-rows";
import { deriveExternalAgentFormState, type TokenWorkspace } from "./api-tokens-grants";
import {
  MintTokenFormBody,
  type MintTokenFormProps,
  type TokenType,
  type WorkspaceScopeMode,
} from "./api-tokens-external-fields";
import {
  expirationTtlHours,
  formatTokenExpiration,
  resolveTokenExpiration,
  useTokenTypeAndExpiration,
  type TokenExpirationChoice,
} from "./api-tokens-expiration";
import { buildExternalAgentRequest } from "./api-tokens-request";

const EMPTY_WORKSPACES: TokenWorkspace[] = [];
const selectAuthMode = (state: { auth: { mode: string } }) => state.auth.mode;
const selectWorkspaces = (state: { workspaces: { items: TokenWorkspace[] } }) =>
  state.workspaces.items;
const selectIsAdmin = (state: {
  auth: { mode: "disabled" | "setup" | "enabled"; user?: { role?: string } | null };
}) => isAdminIdentity(state.auth.mode, state.auth.user?.role);

function useTokensList() {
  const { t } = useTranslation();
  const [tokens, setTokens] = useState<ApiToken[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const latestRead = useRef(0);

  const reload = useCallback(async () => {
    const read = ++latestRead.current;
    setError(null);
    try {
      const res = await listTokens({ cache: "no-store" });
      if (read !== latestRead.current) return;
      setTokens(res.tokens);
      setLoaded(true);
    } catch (err) {
      if (read === latestRead.current)
        setError(err instanceof ApiError ? err.message : t("account:failedToLoadTokens"));
    }
  }, [t]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const revoke = async (id: string) => {
    await revokeToken(id);
    setTokens((current) => current.filter((token) => token.id !== id));
    void reload();
  };

  return { tokens, loaded, error, reload, revoke };
}

function MintTokenResultBody({
  rawToken,
  expiresAt,
  copied,
  onCopy,
}: {
  rawToken: string;
  expiresAt: string | null;
  copied: boolean;
  onCopy: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-2">
      <p className="text-xs text-muted-foreground" data-testid="api-tokens-result-expiration">
        {formatTokenExpiration(expiresAt, t)}
      </p>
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
    </div>
  );
}

function TokenDialogBody({
  rawToken,
  rawTokenExpiresAt,
  copied,
  onCopy,
  form,
  submitting,
}: {
  rawToken: string | null;
  rawTokenExpiresAt: string | null;
  copied: boolean;
  onCopy: () => void;
  form: MintTokenFormProps;
  submitting: boolean;
}) {
  if (rawToken) {
    return (
      <MintTokenResultBody
        rawToken={rawToken}
        expiresAt={rawTokenExpiresAt}
        copied={copied}
        onCopy={onCopy}
      />
    );
  }
  return (
    <fieldset className="min-w-0" disabled={submitting}>
      <MintTokenFormBody {...form} />
    </fieldset>
  );
}

const mintDialogSecondaryButtonClassName =
  "cursor-pointer max-md:min-h-11 max-md:min-w-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11";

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
      <Button
        className={mintDialogSecondaryButtonClassName}
        onClick={onDone}
        data-dialog-default-action
      >
        {t("account:done")}
      </Button>
    );
  }
  return (
    <>
      <Button
        variant="outline"
        className={mintDialogSecondaryButtonClassName}
        disabled={submitting}
        onClick={onCancel}
      >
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

type MintTokenSubmissionOptions = {
  name: string;
  tokenType: TokenType;
  expiration: TokenExpirationChoice;
  customDays: string;
  externalWorkspaceScope: ExternalAgentWorkspaceScope;
  access: ExternalAgentAccess;
  managementGrants: ExternalAgentManagementGrant[];
  setError: (value: string | null) => void;
  setSubmitting: (value: boolean) => void;
  setRawToken: (value: string | null) => void;
  setRawTokenExpiresAt: (value: string | null) => void;
  onCreated: () => void;
  translate: (key: string) => string;
};

async function submitMintTokenFromDialog(options: MintTokenSubmissionOptions) {
  const expiration = resolveTokenExpiration(options.expiration, options.customDays);
  if (!expiration.valid) return;
  const ttlHours = expirationTtlHours(expiration.days);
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
              ttlHours,
            ),
          )
        : await mintToken(
            ttlHours === null
              ? { name: options.name }
              : { name: options.name, ttl_hours: ttlHours },
          );
    options.setRawToken(res.token);
    options.setRawTokenExpiresAt(res.record.expires_at ?? null);
    options.onCreated();
  } catch (err) {
    if (options.tokenType === "external_agent" && err instanceof ApiError && err.status === 403) {
      options.setError(options.translate("account:tokenGrantPermissionDenied"));
    } else {
      options.setError(
        err instanceof ApiError ? err.message : options.translate("account:couldNotCreateToken"),
      );
    }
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

function useExternalAgentFormState(
  workspaces: TokenWorkspace[],
  isAdmin: boolean,
  tokenType: TokenType,
) {
  const workspaceSelectionInitialized = useRef(false);
  const [workspaceScopeMode, setWorkspaceScopeMode] = useState<WorkspaceScopeMode>("selected");
  const [workspaceIDs, setWorkspaceIDs] = useState<string[]>([]);
  const [access, setAccess] = useState<ExternalAgentAccess>("read");
  const [grantSelection, setManagementGrants] = useState<ExternalAgentManagementGrant[] | null>(
    null,
  );
  useEffect(() => {
    const first = workspaces[0];
    if (tokenType !== "external_agent" || workspaceSelectionInitialized.current || !first) return;
    setWorkspaceIDs([first.id]);
    workspaceSelectionInitialized.current = true;
  }, [tokenType, workspaces]);
  const derived = deriveExternalAgentFormState({
    workspaces,
    isAdmin,
    workspaceScopeMode,
    workspaceIDs,
    access,
    grantSelection,
  });
  const reset = () => {
    setWorkspaceScopeMode("selected");
    setWorkspaceIDs([]);
    setAccess("read");
    setManagementGrants(null);
    workspaceSelectionInitialized.current = false;
  };
  return {
    workspaceScopeMode,
    setWorkspaceScopeMode,
    workspaceIDs,
    setWorkspaceIDs,
    access,
    setAccess,
    setManagementGrants,
    ...derived,
    reset,
  };
}

function useMintTokenDialogFields(workspaces: TokenWorkspace[], isAdmin: boolean) {
  const tokenFields = useTokenTypeAndExpiration();
  const external = useExternalAgentFormState(workspaces, isAdmin, tokenFields.tokenType);
  const [name, setName] = useState("");
  const reset = () => {
    tokenFields.reset();
    external.reset();
    setName("");
  };
  const form: MintTokenFormProps = {
    name,
    setName,
    tokenType: tokenFields.tokenType,
    setTokenType: tokenFields.setTokenType,
    expiration: tokenFields.expiration,
    setExpiration: tokenFields.setExpiration,
    customDays: tokenFields.customDays,
    setCustomDays: tokenFields.setCustomDays,
    workspaceScopeMode: external.workspaceScopeMode,
    setWorkspaceScopeMode: external.setWorkspaceScopeMode,
    workspaceIDs: external.workspaceIDs,
    setWorkspaceIDs: external.setWorkspaceIDs,
    access: external.access,
    setAccess: external.setAccess,
    availableGrants: external.availableGrants,
    managementGrants: external.managementGrants,
    setManagementGrants: external.setManagementGrants,
    workspaces,
    isAdmin,
  };
  return { form, external, reset };
}

function useMintTokenDialogState(
  workspaces: TokenWorkspace[],
  isAdmin: boolean,
  onCreated: () => void,
) {
  const { t } = useTranslation();
  const { form, external, reset: resetFields } = useMintTokenDialogFields(workspaces, isAdmin);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [rawToken, setRawToken] = useState<string | null>(null);
  const [rawTokenExpiresAt, setRawTokenExpiresAt] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const reset = () => {
    resetFields();
    setError(null);
    setRawToken(null);
    setRawTokenExpiresAt(null);
    setCopied(false);
  };
  const onSubmit = () =>
    submitMintTokenFromDialog({
      name: form.name,
      tokenType: form.tokenType,
      expiration: form.expiration,
      customDays: form.customDays,
      externalWorkspaceScope: external.externalWorkspaceScope,
      access: form.access,
      managementGrants: form.managementGrants,
      setError,
      setSubmitting,
      setRawToken,
      setRawTokenExpiresAt,
      onCreated,
      translate: t,
    });
  const copy = () => copyMintedToken(rawToken, setCopied);
  return {
    form,
    error,
    submitting,
    rawToken,
    rawTokenExpiresAt,
    copied,
    hasWorkspaceReach: external.hasWorkspaceReach,
    canManageWithoutExistingWorkspace: external.canManageWithoutExistingWorkspace,
    hasValidManagementGrants: external.hasValidManagementGrants,
    reset,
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
  workspaces: TokenWorkspace[];
  isAdmin: boolean;
  focusReturnRef: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const state = useMintTokenDialogState(workspaces, isAdmin, onCreated);
  const { form, error, submitting, rawToken, rawTokenExpiresAt, copied } = state;
  const handleOpenChange = (next: boolean) => {
    if (!next && submitting) return;
    if (!next) state.reset();
    onOpenChange(next);
  };

  const external = form.tokenType === "external_agent";
  const expirationValid = resolveTokenExpiration(form.expiration, form.customDays).valid;
  const canSubmit =
    !!form.name &&
    expirationValid &&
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
  const body = (
    <TokenDialogBody
      rawToken={rawToken}
      rawTokenExpiresAt={rawTokenExpiresAt}
      copied={copied}
      onCopy={state.copy}
      form={form}
      submitting={submitting}
    />
  );
  return (
    <TokenDialogShell
      open={open}
      onOpenChange={handleOpenChange}
      isMobile={isMobile}
      focusReturnRef={focusReturnRef}
      title={title}
      description={description}
      error={error}
      busy={submitting}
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
  const { tokens, loaded, error, reload, revoke } = useTokensList();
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
          tokens.map((token) => <TokenRow key={token.id} token={token} onRevoke={revoke} />)}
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
