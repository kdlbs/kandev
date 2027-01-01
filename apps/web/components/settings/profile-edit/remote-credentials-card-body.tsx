"use client";

import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Accordion } from "@kandev/ui/accordion";
import { Label } from "@kandev/ui/label";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import { GitIdentityAccordionItem } from "./git-identity-fields";
import type { RemoteAuthSpec } from "@/lib/api/domains/settings-api";
import type { AgentConfigBundle } from "@/lib/api/domains/agent-config-api";
import type { ExecutorType } from "@/lib/types/http";
import type { LLMProxyAdapter } from "@/lib/api/domains/llm-proxy-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { AuthSection } from "./remote-auth-section";
import {
  useLLMProxyCredentialsContext,
  type LLMProxyCredentialsConfig,
} from "./llm-proxy-credentials-context";
import {
  automaticAuthMode,
  hasManagedAuthIntent,
  type AgentAuthMode,
} from "./executor-profile-baselines";
import type { RemoteCredentialsCardProps } from "./remote-credentials-card";

type RemoteCredentialsCardBodyProps = RemoteCredentialsCardProps & {
  selectedSet: Set<string>;
  baselineSelectedSet: Set<string>;
  authMode: AgentAuthMode | null;
  authSpecs: RemoteAuthSpec[];
  configBundles: AgentConfigBundle[];
  loading: boolean;
};

export function RemoteCredentialsCardBody({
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
  authSpecs,
  configBundles,
  loading,
  llmProxy,
}: RemoteCredentialsCardBodyProps) {
  const proxyContext = useLLMProxyCredentialsContext();
  const agentSections = mergeAgentSections(
    authSpecs,
    configBundles,
    llmProxy?.bindings ?? {},
    proxyContext?.catalog?.adapters ?? [],
  );
  if (!isRemote) {
    return agentSections.length === 0 && !loading ? <NoTransferableCredentials /> : null;
  }
  return (
    <RemoteCredentialsContent
      executorType={executorType}
      authMode={authMode}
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
      llmProxy={llmProxy}
    />
  );
}

type RemoteCredentialsContentProps = Omit<
  RemoteCredentialsCardBodyProps,
  "authSpecs" | "configBundles" | "isRemote"
> & {
  agentSections: RemoteAgentSection[];
};

function RemoteCredentialsContent({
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
  llmProxy,
}: RemoteCredentialsContentProps) {
  return (
    <>
      <AuthModeField
        executorType={executorType}
        authMode={authMode}
        authModeInvalid={authModeInvalid}
        baselineAuthMode={baselineAuthMode ?? null}
        selectedIds={selectedIds}
        agentEnvVars={agentEnvVars}
        onAuthModeChange={onAuthModeChange}
      />
      <ProxyInvalidNotice llmProxy={llmProxy} />
      <ProxyConflictNotice llmProxy={llmProxy} />
      <ProxyDiscoveryNotice llmProxy={llmProxy} />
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
        <AuthSectionList
          sections={agentSections}
          loading={loading}
          authMode={authMode}
          selectedSet={selectedSet}
          baselineSelectedSet={baselineSelectedSet}
          onChange={onChange}
          agentEnvVars={agentEnvVars}
          baselineAgentEnvVars={baselineAgentEnvVars ?? {}}
          onAgentEnvVarChange={onAgentEnvVarChange}
          secrets={secrets}
          configBundleIds={configBundleIds}
          baselineConfigBundleIds={baselineConfigBundleIds ?? []}
          onConfigBundleChange={onConfigBundleChange}
          isSSH={isSSH ?? false}
        />
      </Accordion>
      {loading && <RemoteCredentialsLoading />}
    </>
  );
}

export function ProxyConflictNotice({ llmProxy }: { llmProxy?: LLMProxyCredentialsConfig }) {
  const { t } = useTranslation();
  if (!llmProxy?.conflict) return null;
  return (
    <div
      role="alert"
      className="space-y-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm"
    >
      <p>{t("executors:llmProxyConflictDescription")}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={llmProxy.onUseObservedConflict}
        >
          {t("executors:llmProxyConflictUseServer")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={llmProxy.onKeepLocalConflict}
        >
          {t("executors:llmProxyConflictKeepLocal")}
        </Button>
      </div>
    </div>
  );
}

export function ProxyDiscoveryNotice({ llmProxy }: { llmProxy?: LLMProxyCredentialsConfig }) {
  const { t } = useTranslation();
  const failed = llmProxy?.catalogState === "unavailable" || llmProxy?.catalogState === "failed";
  if (!failed) return null;
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm"
    >
      <span>{t("executors:llmProxyCatalogUnavailable")}</span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={llmProxy?.retryCatalog}
      >
        {t("executors:llmProxyRetry")}
      </Button>
    </div>
  );
}

function AuthModeField({
  executorType,
  authMode,
  authModeInvalid,
  baselineAuthMode,
  selectedIds,
  agentEnvVars,
  onAuthModeChange,
}: {
  executorType?: ExecutorType;
  authMode: AgentAuthMode | null;
  authModeInvalid: boolean;
  baselineAuthMode: AgentAuthMode | null;
  selectedIds: string[];
  agentEnvVars: Record<string, string | null>;
  onAuthModeChange?: (mode: AgentAuthMode) => void;
}) {
  if (!executorType || !onAuthModeChange) return null;
  return (
    <RemoteAuthModeSelector
      value={authMode}
      invalid={authModeInvalid}
      baseline={baselineAuthMode}
      automaticMode={automaticAuthMode(executorType, selectedIds, agentEnvVars)}
      managedIntent={hasManagedAuthIntent(selectedIds, agentEnvVars)}
      onChange={onAuthModeChange}
    />
  );
}

export function ProxyInvalidNotice({ llmProxy }: { llmProxy?: LLMProxyCredentialsConfig }) {
  const { t } = useTranslation();
  if (!llmProxy?.invalid) return null;
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm"
    >
      <span>{t("executors:llmProxySavedInvalid")}</span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={llmProxy.onClearAll}
      >
        {t("executors:llmProxyClearAll")}
      </Button>
    </div>
  );
}

function AuthSectionList({
  sections,
  loading,
  authMode,
  selectedSet,
  baselineSelectedSet,
  onChange,
  agentEnvVars,
  baselineAgentEnvVars,
  onAgentEnvVarChange,
  secrets,
  configBundleIds,
  baselineConfigBundleIds,
  onConfigBundleChange,
  isSSH,
}: {
  sections: RemoteAgentSection[];
  loading: boolean;
  authMode: AgentAuthMode | null;
  selectedSet: Set<string>;
  baselineSelectedSet: Set<string>;
  onChange: (ids: string[]) => void;
  agentEnvVars: Record<string, string | null>;
  baselineAgentEnvVars: Record<string, string | null>;
  onAgentEnvVarChange: (methodId: string, secretId: string | null) => void;
  secrets: SecretListItem[];
  configBundleIds: string[];
  baselineConfigBundleIds: string[];
  onConfigBundleChange: (ids: string[]) => void;
  isSSH: boolean;
}) {
  if (loading) return null;
  return (
    <>
      {sections.map(({ spec, configBundles: agentConfigBundles }) => (
        <AuthSection
          key={spec.id}
          spec={spec}
          authMode={authMode}
          selectedIds={selectedSet}
          baselineSelectedIds={baselineSelectedSet}
          onCredentialsChange={onChange}
          agentEnvVars={agentEnvVars}
          baselineAgentEnvVars={baselineAgentEnvVars}
          onMethodSecretChange={onAgentEnvVarChange}
          secrets={secrets}
          configBundles={agentConfigBundles}
          configBundleIds={configBundleIds}
          baselineConfigBundleIds={baselineConfigBundleIds}
          onConfigBundleChange={onConfigBundleChange}
          isSSH={isSSH}
        />
      ))}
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
  const proxy = useLLMProxyCredentialsContext();
  const changed = value !== baseline;
  const hintKey = automaticHintKey(automaticMode, managedIntent);
  return (
    <fieldset className="space-y-2" data-settings-dirty={changed}>
      <legend className="text-sm font-medium">{t("executors:authenticationMode")}</legend>
      <RadioGroup
        value={value ?? ""}
        onValueChange={(next) => {
          if (next !== "managed" && next !== "executor") return;
          if (proxy) {
            proxy.requestModeChange(next, () => onChange(next));
            return;
          }
          onChange(next);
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

export function authModeStatusMessage(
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
export function automaticHintKey(automaticMode: AgentAuthMode, managedIntent: boolean): string {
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

function NoTransferableCredentials() {
  const { t } = useTranslation();
  return (
    <p className="text-sm text-muted-foreground">{t("executors:noTransferableCredentialsFound")}</p>
  );
}

export function RemoteCredentialsLoading() {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-2 text-sm text-muted-foreground">
      <IconLoader2 className="h-4 w-4 animate-spin" />
      {t("executors:loading")}
    </div>
  );
}

export type RemoteAgentSection = {
  spec: RemoteAuthSpec;
  configBundles: AgentConfigBundle[];
};

export function mergeAgentSections(
  authSpecs: RemoteAuthSpec[],
  configBundles: AgentConfigBundle[],
  bindings: Record<string, unknown>,
  adapters: LLMProxyAdapter[],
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

  // Enabled adapter-only agents and saved bindings must stay visible even
  // when they have no legacy methods or portable bundle.
  for (const adapter of adapters) {
    if (sections.has(adapter.agent_id)) continue;
    sections.set(adapter.agent_id, {
      spec: { id: adapter.agent_id, display_name: adapter.display_name, methods: [] },
      configBundles: [],
    });
  }
  for (const agentId of Object.keys(bindings)) {
    if (sections.has(agentId)) continue;
    sections.set(agentId, {
      spec: { id: agentId, display_name: agentId, methods: [] },
      configBundles: [],
    });
  }

  return [...sections.values()];
}
