"use client";

import { type ReactNode, useCallback, useEffect, useState } from "react";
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Spinner } from "@kandev/ui/spinner";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { IconCheck, IconCopy, IconKey } from "@tabler/icons-react";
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
} from "@/lib/api/domains/auth-api";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { SettingsErrorText, SettingsFieldLabel } from "@/components/settings/settings-typography";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsGroup } from "@/components/settings/settings-group";
import { ApiTokensDisabled, TokenRow } from "./api-tokens-rows";

type TokenType = "personal_access" | "external_agent";

const EMPTY_WORKSPACES: { id: string; name: string }[] = [];
const selectAuthMode = (state: { auth: { mode: string } }) => state.auth.mode;
const selectWorkspaces = (state: { workspaces: { items: { id: string; name: string }[] } }) =>
  state.workspaces.items;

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
    <div className="flex items-center gap-2">
      <Input
        readOnly
        value={rawToken}
        className="font-mono text-xs"
        data-testid="api-tokens-raw-value"
      />
      <Button
        size="icon"
        variant="outline"
        className="cursor-pointer"
        onClick={onCopy}
        aria-label={t("account:copyToken")}
        data-testid="api-tokens-copy"
      >
        {copied ? <IconCheck className="h-4 w-4" /> : <IconCopy className="h-4 w-4" />}
      </Button>
    </div>
  );
}

type MintTokenFormProps = {
  name: string;
  setName: (v: string) => void;
  tokenType: TokenType;
  setTokenType: (v: TokenType) => void;
  workspaceID: string;
  setWorkspaceID: (v: string) => void;
  access: ExternalAgentAccess;
  setAccess: (v: ExternalAgentAccess) => void;
  workspaces: { id: string; name: string }[];
  error: string | null;
};

function ExternalAgentFields({
  workspaceID,
  setWorkspaceID,
  access,
  setAccess,
  workspaces,
}: Pick<
  MintTokenFormProps,
  "workspaceID" | "setWorkspaceID" | "access" | "setAccess" | "workspaces"
>) {
  const { t } = useTranslation();
  return (
    <>
      <div className="flex flex-col gap-1">
        <SettingsFieldLabel htmlFor="api-tokens-workspace">
          {t("account:workspace")}
        </SettingsFieldLabel>
        <Select value={workspaceID} onValueChange={setWorkspaceID}>
          <SelectTrigger id="api-tokens-workspace" data-testid="api-tokens-workspace">
            <SelectValue placeholder={t("account:selectWorkspace")} />
          </SelectTrigger>
          <SelectContent>
            {workspaces.map((workspace) => (
              <SelectItem key={workspace.id} value={workspace.id} className="cursor-pointer">
                {workspace.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="flex flex-col gap-1">
        <SettingsFieldLabel htmlFor="api-tokens-access">{t("account:access")}</SettingsFieldLabel>
        <Select value={access} onValueChange={(value) => setAccess(value as ExternalAgentAccess)}>
          <SelectTrigger id="api-tokens-access" data-testid="api-tokens-access">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="read" className="cursor-pointer">
              {t("account:accessRead")}
            </SelectItem>
            <SelectItem value="create" className="cursor-pointer">
              {t("account:accessCreate")}
            </SelectItem>
            <SelectItem value="create_and_start" className="cursor-pointer">
              {t("account:accessCreateAndStart")}
            </SelectItem>
          </SelectContent>
        </Select>
      </div>
      {access !== "read" && (
        <p className="text-xs text-muted-foreground" data-testid="api-tokens-automation-notice">
          {t("account:externalAgentAutomationNotice")}
        </p>
      )}
      <p className="text-xs text-muted-foreground">{t("account:externalAgentExpiry")}</p>
      {workspaces.length === 0 && (
        <p className="text-xs text-destructive" data-testid="api-tokens-no-workspaces">
          {t("account:noWorkspacesAvailable")}
        </p>
      )}
    </>
  );
}

function MintTokenFormBody(props: MintTokenFormProps) {
  const {
    name,
    setName,
    tokenType,
    setTokenType,
    workspaceID,
    setWorkspaceID,
    access,
    setAccess,
    workspaces,
    error,
  } = props;
  const { t } = useTranslation();
  const external = tokenType === "external_agent";
  return (
    <>
      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <SettingsFieldLabel htmlFor="api-tokens-type">
            {t("account:tokenType")}
          </SettingsFieldLabel>
          <Select value={tokenType} onValueChange={(value) => setTokenType(value as TokenType)}>
            <SelectTrigger id="api-tokens-type" data-testid="api-tokens-type">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="personal_access" className="cursor-pointer">
                {t("account:personalAccessToken")}
              </SelectItem>
              <SelectItem value="external_agent" className="cursor-pointer">
                {t("account:externalAgent")}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="flex flex-col gap-1">
          <SettingsFieldLabel htmlFor="api-tokens-name">{t("account:name")}</SettingsFieldLabel>
          <Input
            id="api-tokens-name"
            data-testid="api-tokens-name"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </div>
        {external && (
          <ExternalAgentFields
            workspaceID={workspaceID}
            setWorkspaceID={setWorkspaceID}
            access={access}
            setAccess={setAccess}
            workspaces={workspaces}
          />
        )}
      </div>
      {error && <SettingsErrorText data-testid="api-tokens-mint-error">{error}</SettingsErrorText>}
    </>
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
        className="cursor-pointer"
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
  title,
  description,
  body,
  footer,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isMobile: boolean;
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
          <div className="min-h-0 flex-1 overflow-y-auto px-4 py-2">{body}</div>
          <DrawerFooter className="shrink-0 flex-row justify-end pb-[calc(1rem+env(safe-area-inset-bottom))]">
            {footer}
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent data-testid="api-tokens-mint-dialog">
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

function useMintTokenDialogState(
  workspaces: { id: string; name: string }[],
  onCreated: () => void,
) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [tokenType, setTokenType] = useState<TokenType>("personal_access");
  const [workspaceID, setWorkspaceID] = useState("");
  const [access, setAccess] = useState<ExternalAgentAccess>("read");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [rawToken, setRawToken] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setName("");
      setTokenType("personal_access");
      setWorkspaceID("");
      setAccess("read");
      setError(null);
      setRawToken(null);
      setCopied(false);
    }
  };

  useEffect(() => {
    if (tokenType === "external_agent" && !workspaceID && workspaces.length > 0) {
      setWorkspaceID(workspaces[0].id);
    }
  }, [tokenType, workspaceID, workspaces]);

  const onSubmit = async () => {
    setError(null);
    setSubmitting(true);
    try {
      const res =
        tokenType === "external_agent"
          ? await mintExternalAgentToken({ name, workspace_id: workspaceID, access })
          : await mintToken({ name });
      setRawToken(res.token);
      onCreated();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t("account:couldNotCreateToken"));
    } finally {
      setSubmitting(false);
    }
  };
  const copy = () => {
    if (!rawToken) return;
    void copyToClipboard(rawToken).then((success) => {
      if (success) setCopied(true);
    });
  };
  return {
    name,
    setName,
    tokenType,
    setTokenType,
    workspaceID,
    setWorkspaceID,
    access,
    setAccess,
    error,
    submitting,
    rawToken,
    copied,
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
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
  workspaces: { id: string; name: string }[];
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const state = useMintTokenDialogState(workspaces, onCreated);
  const {
    name,
    setName,
    tokenType,
    setTokenType,
    workspaceID,
    setWorkspaceID,
    access,
    setAccess,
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
    !!name && (!external || (!!workspaceID && workspaces.length > 0)) && !submitting;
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
    workspaceID,
    setWorkspaceID,
    access,
    setAccess,
    workspaces,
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
  const [mintOpen, setMintOpen] = useState(false);

  if (authMode === "disabled") {
    return <ApiTokensDisabled />;
  }

  const onRevoke = async (id: string) => {
    await revokeToken(id);
    await reload();
  };

  return (
    <SettingsGroup
      title={
        <span className="flex items-center gap-2">
          <IconKey className="h-4 w-4" /> {t("account:apiTokens")}
        </span>
      }
      description={t("account:apiTokensBlurb")}
      action={
        <Button
          size="sm"
          className={settingsActionClassName("cursor-pointer")}
          onClick={() => setMintOpen(true)}
          data-testid="api-tokens-create"
        >
          {t("account:newToken")}
        </Button>
      }
      data-testid="api-tokens-card"
      contentClassName="space-y-3 divide-y-0"
    >
      <div className="space-y-1 divide-y">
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
      />
    </SettingsGroup>
  );
}
