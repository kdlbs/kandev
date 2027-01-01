"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { CardContent, CardHeader, CardTitle, CardDescription } from "@kandev/ui/card";
import { SettingsCard } from "@/components/settings/settings-card";
import type { GitIdentityMode, GitIdentityState } from "./git-identity-fields";
import { listRemoteCredentials, type RemoteAuthSpec } from "@/lib/api/domains/settings-api";
import { listAgentConfigBundles, type AgentConfigBundle } from "@/lib/api/domains/agent-config-api";
import type { ExecutorType } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import {
  LLMProxyBindingsProvider,
  type LLMProxyCredentialsConfig,
} from "./llm-proxy-credentials-context";
import { llmProxyBindingsEqual } from "./llm-proxy-binding-draft";
import { splitSpriteLogin, type AgentAuthMode } from "./executor-profile-baselines";
import { SpriteHostLogin } from "./sprite-host-login";
import { RemoteCredentialsCardBody } from "./remote-credentials-card-body";
export type { GitIdentityMode, GitIdentityState } from "./git-identity-fields";
export type { AgentAuthMode } from "./executor-profile-baselines";

export type RemoteCredentialsCardProps = {
  isRemote: boolean;
  executorType?: ExecutorType;
  authMode?: AgentAuthMode | null;
  authModeInvalid?: boolean;
  baselineAuthMode?: AgentAuthMode | null;
  onAuthModeChange?: (mode: AgentAuthMode) => void;
  selectedIds: string[];
  baselineSelectedIds?: string[];
  onChange: (ids: string[]) => void;
  configBundleIds: string[];
  baselineConfigBundleIds?: string[];
  onConfigBundleChange: (ids: string[]) => void;
  isSSH?: boolean;
  agentEnvVars: Record<string, string | null>;
  hasGitHubToken?: boolean;
  baselineAgentEnvVars?: Record<string, string | null>;
  onAgentEnvVarChange: (methodId: string, secretId: string | null) => void;
  secrets: SecretListItem[];
  gitIdentityMode: GitIdentityMode;
  baselineGitIdentityMode?: GitIdentityMode;
  onGitIdentityModeChange: (mode: GitIdentityMode) => void;
  gitUserName: string;
  gitUserEmail: string;
  baselineGitUserName?: string;
  baselineGitUserEmail?: string;
  onGitUserNameChange: (value: string) => void;
  onGitUserEmailChange: (value: string) => void;
  localGitIdentity: GitIdentityState;
  llmProxy?: LLMProxyCredentialsConfig;
  discoveryTargetId?: string;
};

export function RemoteCredentialsCard(props: RemoteCredentialsCardProps) {
  const { authSpecs, configBundles, loading } = useRemoteCredentialCatalog();
  const { secrets, llmProxy } = props;
  const dirty =
    hasRemoteCredentialsChanges(props) ||
    (llmProxy ? !llmProxyBindingsEqual(llmProxy.bindings, llmProxy.baselineBindings) : false);
  const card = (
    <RemoteCredentialsCardView
      {...props}
      authSpecs={authSpecs}
      configBundles={configBundles}
      loading={loading}
      dirty={dirty}
      hasGitHubToken={Boolean(props.agentEnvVars.gh_cli_env || props.hasGitHubToken)}
    />
  );
  if (!llmProxy) return card;
  return (
    <LLMProxyBindingsProvider config={llmProxy} secrets={secrets}>
      {card}
    </LLMProxyBindingsProvider>
  );
}

type RemoteCredentialsCardViewProps = RemoteCredentialsCardProps & {
  authSpecs: RemoteAuthSpec[];
  configBundles: AgentConfigBundle[];
  loading: boolean;
  dirty: boolean;
};

function RemoteCredentialsCardView({
  isRemote,
  executorType,
  authMode,
  authModeInvalid = false,
  baselineAuthMode = null,
  onAuthModeChange,
  selectedIds,
  baselineSelectedIds = [],
  onChange,
  configBundleIds,
  baselineConfigBundleIds = [],
  onConfigBundleChange,
  isSSH = false,
  agentEnvVars,
  hasGitHubToken,
  baselineAgentEnvVars = {},
  onAgentEnvVarChange,
  secrets,
  gitIdentityMode,
  baselineGitIdentityMode = "override",
  onGitIdentityModeChange,
  gitUserName,
  gitUserEmail,
  baselineGitUserName = "",
  baselineGitUserEmail = "",
  onGitUserNameChange,
  onGitUserEmailChange,
  localGitIdentity,
  llmProxy,
  discoveryTargetId,
  authSpecs,
  configBundles,
  loading,
  dirty,
}: RemoteCredentialsCardViewProps) {
  return (
    <SettingsCard isDirty={dirty} discoveryTargetId={discoveryTargetId}>
      <RemoteCredentialsHeader />
      <CardContent className="space-y-4">
        {executorType === "sprites" && (
          <SpriteHostLogin
            ids={selectedIds}
            onChange={onChange}
            hasSecret={Boolean(hasGitHubToken)}
          />
        )}
        <RemoteCredentialsCardBody
          isRemote={isRemote}
          executorType={executorType}
          authMode={authMode ?? null}
          authModeInvalid={authModeInvalid}
          baselineAuthMode={baselineAuthMode}
          onAuthModeChange={onAuthModeChange}
          selectedIds={selectedIds}
          selectedSet={new Set(selectedIds)}
          baselineSelectedSet={new Set(baselineSelectedIds)}
          onChange={onChange}
          configBundleIds={configBundleIds}
          baselineConfigBundleIds={baselineConfigBundleIds}
          onConfigBundleChange={onConfigBundleChange}
          isSSH={isSSH}
          agentEnvVars={agentEnvVars}
          baselineAgentEnvVars={baselineAgentEnvVars}
          onAgentEnvVarChange={onAgentEnvVarChange}
          secrets={secrets}
          gitIdentityMode={gitIdentityMode}
          baselineGitIdentityMode={baselineGitIdentityMode}
          onGitIdentityModeChange={onGitIdentityModeChange}
          gitUserName={gitUserName}
          gitUserEmail={gitUserEmail}
          baselineGitUserName={baselineGitUserName}
          baselineGitUserEmail={baselineGitUserEmail}
          onGitUserNameChange={onGitUserNameChange}
          onGitUserEmailChange={onGitUserEmailChange}
          localGitIdentity={localGitIdentity}
          authSpecs={
            executorType === "sprites" &&
            splitSpriteLogin(selectedIds).login &&
            !agentEnvVars.gh_cli_env
              ? authSpecs.filter((spec) => spec.id !== "gh_cli")
              : authSpecs
          }
          configBundles={configBundles}
          loading={loading}
          llmProxy={llmProxy}
        />
      </CardContent>
    </SettingsCard>
  );
}

function RemoteCredentialsHeader() {
  const { t } = useTranslation();
  return (
    <CardHeader>
      <CardTitle>{t("executors:remoteCredentials")}</CardTitle>
      <CardDescription>{t("executors:configureAuthenticationForToolsAndAgents")}</CardDescription>
    </CardHeader>
  );
}

export function useRemoteCredentialCatalog() {
  const [authSpecs, setAuthSpecs] = useState<RemoteAuthSpec[]>([]);
  const [configBundles, setConfigBundles] = useState<AgentConfigBundle[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    void Promise.allSettled([listRemoteCredentials(), listAgentConfigBundles()]).then(
      ([authResult, configResult]) => {
        if (authResult.status === "fulfilled") setAuthSpecs(authResult.value.auth_specs ?? []);
        if (configResult.status === "fulfilled") setConfigBundles(configResult.value.bundles ?? []);
        setLoading(false);
      },
    );
  }, []);

  return { authSpecs, configBundles, loading };
}

export function hasRemoteCredentialsChanges({
  authMode,
  baselineAuthMode,
  selectedIds,
  baselineSelectedIds,
  configBundleIds,
  baselineConfigBundleIds,
  agentEnvVars,
  baselineAgentEnvVars,
  gitIdentityMode,
  baselineGitIdentityMode,
  gitUserName,
  gitUserEmail,
  baselineGitUserName,
  baselineGitUserEmail,
}: Pick<
  RemoteCredentialsCardProps,
  | "authMode"
  | "baselineAuthMode"
  | "selectedIds"
  | "baselineSelectedIds"
  | "configBundleIds"
  | "baselineConfigBundleIds"
  | "agentEnvVars"
  | "baselineAgentEnvVars"
  | "gitIdentityMode"
  | "baselineGitIdentityMode"
  | "gitUserName"
  | "gitUserEmail"
  | "baselineGitUserName"
  | "baselineGitUserEmail"
>): boolean {
  const authModeDirty = (authMode ?? null) !== (baselineAuthMode ?? null);
  const credentialsDirty = !sameStringSet(new Set(selectedIds), new Set(baselineSelectedIds));
  const configBundlesDirty = !sameStringSet(
    new Set(configBundleIds),
    new Set(baselineConfigBundleIds),
  );
  const agentEnvVarsDirty = JSON.stringify(agentEnvVars) !== JSON.stringify(baselineAgentEnvVars);
  const gitIdentityDirty =
    gitIdentityMode !== baselineGitIdentityMode ||
    (gitIdentityMode === "override" &&
      (gitUserName !== baselineGitUserName || gitUserEmail !== baselineGitUserEmail));
  return (
    authModeDirty || credentialsDirty || configBundlesDirty || agentEnvVarsDirty || gitIdentityDirty
  );
}

function sameStringSet(left: Set<string>, right: Set<string>): boolean {
  return left.size === right.size && [...left].every((value) => right.has(value));
}
