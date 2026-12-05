"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { CardContent, CardHeader, CardTitle, CardDescription } from "@kandev/ui/card";
import { Accordion } from "@kandev/ui/accordion";
import { Label } from "@kandev/ui/label";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import { SettingsCard } from "@/components/settings/settings-card";
import {
  GitIdentityAccordionItem,
  type GitIdentityMode,
  type GitIdentityState,
} from "./git-identity-fields";
import { listRemoteCredentials, type RemoteAuthSpec } from "@/lib/api/domains/settings-api";
import { listAgentConfigBundles, type AgentConfigBundle } from "@/lib/api/domains/agent-config-api";
import type { ExecutorType } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { AuthSection } from "./remote-auth-section";
import {
  automaticAuthMode,
  hasManagedAuthIntent,
  type AgentAuthMode,
} from "./executor-profile-baselines";
export type { GitIdentityMode, GitIdentityState } from "./git-identity-fields";
export type { AgentAuthMode } from "./executor-profile-baselines";

type RemoteCredentialsCardProps = {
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
};

export function RemoteCredentialsCard({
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
}: RemoteCredentialsCardProps) {
  const { authSpecs, configBundles, loading } = useRemoteCredentialCatalog();
  const isDirty = hasRemoteCredentialsChanges({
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
  });
  const selectedSet = new Set(selectedIds);
  const baselineSelectedSet = new Set(baselineSelectedIds);
  const agentSections = mergeAgentSections(authSpecs, configBundles);

  return (
    <SettingsCard isDirty={isDirty}>
      <RemoteCredentialsHeader />
      <CardContent className="space-y-4">
        <RemoteCredentialsCardBody
          isRemote={isRemote}
          executorType={executorType}
          authMode={authMode ?? null}
          authModeInvalid={authModeInvalid}
          baselineAuthMode={baselineAuthMode}
          onAuthModeChange={onAuthModeChange}
          selectedIds={selectedIds}
          selectedSet={selectedSet}
          baselineSelectedSet={baselineSelectedSet}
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
          agentSections={agentSections}
          loading={loading}
        />
      </CardContent>
    </SettingsCard>
  );
}

type RemoteCredentialsCardBodyProps = RemoteCredentialsCardProps & {
  selectedSet: Set<string>;
  baselineSelectedSet: Set<string>;
  authMode: AgentAuthMode | null;
  agentSections: RemoteAgentSection[];
  loading: boolean;
};

function RemoteCredentialsCardBody({
  isRemote,
  executorType,
  authMode,
  authModeInvalid = false,
  baselineAuthMode,
  onAuthModeChange,
  selectedIds,
  selectedSet,
  baselineSelectedSet,
  onChange,
  configBundleIds,
  baselineConfigBundleIds,
  onConfigBundleChange,
  isSSH,
  agentEnvVars,
  baselineAgentEnvVars,
  onAgentEnvVarChange,
  secrets,
  gitIdentityMode,
  baselineGitIdentityMode,
  onGitIdentityModeChange,
  gitUserName,
  gitUserEmail,
  baselineGitUserName,
  baselineGitUserEmail,
  onGitUserNameChange,
  onGitUserEmailChange,
  localGitIdentity,
  agentSections,
  loading,
}: RemoteCredentialsCardBodyProps) {
  if (!isRemote) {
    return agentSections.length === 0 && !loading ? <NoTransferableCredentials /> : null;
  }
  return (
    <>
      {executorType && onAuthModeChange && (
        <RemoteAuthModeSelector
          value={authMode}
          invalid={authModeInvalid}
          baseline={baselineAuthMode ?? null}
          automaticMode={automaticAuthMode(executorType, selectedIds, agentEnvVars)}
          managedIntent={hasManagedAuthIntent(selectedIds, agentEnvVars)}
          onChange={onAuthModeChange}
        />
      )}
      <Accordion type="multiple">
        <GitIdentityAccordionItem
          mode={gitIdentityMode}
          baselineMode={baselineGitIdentityMode ?? "override"}
          onModeChange={onGitIdentityModeChange}
          gitUserName={gitUserName}
          gitUserEmail={gitUserEmail}
          baselineGitUserName={baselineGitUserName ?? ""}
          baselineGitUserEmail={baselineGitUserEmail ?? ""}
          onGitUserNameChange={onGitUserNameChange}
          onGitUserEmailChange={onGitUserEmailChange}
          localGitIdentity={localGitIdentity}
        />
        {!loading &&
          agentSections.map(({ spec, configBundles: agentConfigBundles }) => (
            <AuthSection
              key={spec.id}
              spec={spec}
              authMode={authMode}
              selectedIds={selectedSet}
              baselineSelectedIds={baselineSelectedSet}
              onCredentialsChange={onChange}
              agentEnvVars={agentEnvVars}
              baselineAgentEnvVars={baselineAgentEnvVars ?? {}}
              onMethodSecretChange={onAgentEnvVarChange}
              secrets={secrets}
              configBundles={agentConfigBundles}
              configBundleIds={configBundleIds}
              baselineConfigBundleIds={baselineConfigBundleIds ?? []}
              onConfigBundleChange={onConfigBundleChange}
              isSSH={isSSH ?? false}
            />
          ))}
      </Accordion>
      {loading && <RemoteCredentialsLoading />}
    </>
  );
}

function RemoteAuthModeSelector({
  value,
  invalid,
  baseline,
  automaticMode,
  managedIntent,
  onChange,
}: {
  value: AgentAuthMode | null;
  invalid: boolean;
  baseline: AgentAuthMode | null;
  automaticMode: AgentAuthMode;
  managedIntent: boolean;
  onChange: (mode: AgentAuthMode) => void;
}) {
  const { t } = useTranslation();
  const changed = value !== baseline;
  const hintKey = automaticHintKey(automaticMode, managedIntent);
  return (
    <fieldset className="space-y-2" data-settings-dirty={changed}>
      <legend className="text-sm font-medium">{t("executors:authenticationMode")}</legend>
      <RadioGroup
        value={value ?? ""}
        onValueChange={(next) => {
          if (next === "managed" || next === "executor") onChange(next);
        }}
        aria-label={t("executors:authenticationMode")}
        className="grid gap-2 md:grid-cols-2"
      >
        <AuthModeOption
          value="managed"
          selected={value === "managed"}
          baselineSelected={baseline === "managed"}
          label={t("executors:authModeManaged")}
          description={t("executors:authModeManagedDescription")}
        />
        <AuthModeOption
          value="executor"
          selected={value === "executor"}
          baselineSelected={baseline === "executor"}
          label={t("executors:authModeExecutor")}
          description={t("executors:authModeExecutorDescription")}
        />
      </RadioGroup>
      <AuthModeStatus value={value} invalid={invalid} hintKey={hintKey} />
    </fieldset>
  );
}

function AuthModeStatus({
  value,
  invalid,
  hintKey,
}: {
  value: AgentAuthMode | null;
  invalid: boolean;
  hintKey: string;
}) {
  const { t } = useTranslation();
  const message = authModeStatusMessage(value, invalid, hintKey, t);
  // Keep the polite region mounted so switching from managed mode updates an
  // existing live region instead of inserting one that may not be announced.
  return (
    <p role="status" className={message ? "text-xs text-muted-foreground" : "sr-only"}>
      {message}
    </p>
  );
}

function authModeStatusMessage(
  value: AgentAuthMode | null,
  invalid: boolean,
  hintKey: string,
  t: (key: string) => string,
): string {
  if (invalid) return t("executors:authModeInvalidPrompt");
  if (value === "executor") return t("executors:authModeExecutorNotice");
  if (value !== null) return "";
  return `${t(hintKey)} ${t("executors:authModeAutomaticAgentNote")}`;
}

// Returns a catalog key: this runs at render, not module scope.
function automaticHintKey(automaticMode: AgentAuthMode, managedIntent: boolean): string {
  if (automaticMode === "executor") return "executors:authModeAutomaticExecutor";
  if (managedIntent) return "executors:authModeAutomaticManagedSelected";
  return "executors:authModeAutomaticManaged";
}

function AuthModeOption({
  value,
  selected,
  baselineSelected,
  label,
  description,
}: {
  value: AgentAuthMode;
  selected: boolean;
  baselineSelected: boolean;
  label: string;
  description: string;
}) {
  return (
    <Label
      className={`flex w-full cursor-pointer items-start gap-3 rounded-md border p-3 text-left transition-colors max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 ${
        selected ? "border-primary bg-primary/5" : "border-border"
      }`}
      data-settings-dirty={selected !== baselineSelected}
    >
      <RadioGroupItem value={value} aria-label={label} className="mt-0.5 flex-none" />
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="break-words text-sm font-medium">{label}</span>
        <span className="break-words text-xs font-normal text-muted-foreground">{description}</span>
      </span>
    </Label>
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

function NoTransferableCredentials() {
  const { t } = useTranslation();
  return (
    <p className="text-sm text-muted-foreground">{t("executors:noTransferableCredentialsFound")}</p>
  );
}

function RemoteCredentialsLoading() {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-2 text-sm text-muted-foreground">
      <IconLoader2 className="h-4 w-4 animate-spin" />
      {t("executors:loading")}
    </div>
  );
}

function useRemoteCredentialCatalog() {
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

type RemoteAgentSection = {
  spec: RemoteAuthSpec;
  configBundles: AgentConfigBundle[];
};

function mergeAgentSections(
  authSpecs: RemoteAuthSpec[],
  configBundles: AgentConfigBundle[],
): RemoteAgentSection[] {
  const sections = new Map<string, RemoteAgentSection>();

  for (const spec of authSpecs) {
    sections.set(spec.id, { spec, configBundles: [] });
  }

  for (const bundle of configBundles) {
    const section = sections.get(bundle.agent_id);
    if (section) {
      section.configBundles.push(bundle);
      continue;
    }

    sections.set(bundle.agent_id, {
      spec: {
        id: bundle.agent_id,
        display_name: bundle.display_name,
        methods: [],
      },
      configBundles: [bundle],
    });
  }

  return [...sections.values()];
}

function hasRemoteCredentialsChanges({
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
