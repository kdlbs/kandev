"use client";

import { Trans, useTranslation } from "react-i18next";
import ReactMarkdown from "react-markdown";
import type { ReactNode } from "react";
import { Badge } from "@kandev/ui/badge";
import { Checkbox } from "@kandev/ui/checkbox";
import { AccordionContent, AccordionItem, AccordionTrigger } from "@kandev/ui/accordion";
import { cn } from "@/lib/utils";
import { ExpandableSettingsRow } from "@/components/settings/expandable-settings-row";
import { SettingsStatusDot } from "@/components/settings/settings-status-dot";
import { AgentLogo } from "@/components/agent-logo";
import { InlineSecretSelect } from "@/components/settings/profile-edit/inline-secret-select";
import type { RemoteAuthMethod, RemoteAuthSpec } from "@/lib/api/domains/settings-api";
import type { AgentConfigBundle } from "@/lib/api/domains/agent-config-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { AgentConfigOptions } from "./portable-config-bundles";
import type { AgentAuthMode } from "./executor-profile-baselines";
import { useLLMProxyAgentBinding } from "./llm-proxy-credentials-context";
import { LLMProxyAgentRow } from "./llm-proxy-agent-row";
import { llmProxyBindingsEqual, type LLMProxyBindingDraft } from "./llm-proxy-binding-draft";

const OPTION_LABEL_BASE =
  "flex min-h-11 w-full cursor-pointer items-start gap-3 rounded-md border p-3 text-left transition-colors";
const SELECTED_BORDER = "border-primary bg-primary/5";
const DEFAULT_BORDER = "border-border";
const AGENT_LOGO_IDS = new Set(["claude_code", "auggie", "codex", "gemini", "copilot", "amp"]);

export function getSpecMethods(spec: RemoteAuthSpec): RemoteAuthMethod[] {
  return Array.isArray(spec.methods) ? spec.methods : [];
}

type AuthSectionProps = {
  spec: RemoteAuthSpec;
  authMode: AgentAuthMode | null;
  selectedIds: Set<string>;
  baselineSelectedIds: Set<string>;
  onCredentialsChange: (ids: string[]) => void;
  agentEnvVars: Record<string, string | null>;
  baselineAgentEnvVars: Record<string, string | null>;
  onMethodSecretChange: (methodId: string, secretId: string | null) => void;
  secrets: SecretListItem[];
  configBundles: AgentConfigBundle[];
  configBundleIds: string[];
  baselineConfigBundleIds: string[];
  onConfigBundleChange: (ids: string[]) => void;
  isSSH: boolean;
  /** Renders a settings row with an Edit button instead of an accordion item. */
  row?: { open: boolean; onOpenChange: (open: boolean) => void };
};

type AgentProxy = ReturnType<typeof useLLMProxyAgentBinding>;

function useAgentAuthSelection({
  methods,
  selectedIds,
  baselineSelectedIds,
  agentEnvVars,
  baselineAgentEnvVars,
  onCredentialsChange,
  onMethodSecretChange,
  proxy,
}: {
  methods: RemoteAuthMethod[];
  selectedIds: Set<string>;
  baselineSelectedIds: Set<string>;
  agentEnvVars: Record<string, string | null>;
  baselineAgentEnvVars: Record<string, string | null>;
  onCredentialsChange: (ids: string[]) => void;
  onMethodSecretChange: (methodId: string, secretId: string | null) => void;
  proxy: AgentProxy;
}) {
  const envMethods = methods.filter((m) => m.type === "env");
  const envMethodIds = new Set(envMethods.map((m) => m.method_id));
  const fileMethod = methods.find((m) => m.type === "files");
  const fileSelected = fileMethod ? selectedIds.has(fileMethod.method_id) : false;
  const baselineFileSelected = fileMethod ? baselineSelectedIds.has(fileMethod.method_id) : false;
  const anyEnvSelected = envMethods.some(
    (method) => selectedIds.has(method.method_id) || Boolean(agentEnvVars[method.method_id]),
  );
  const anyEnvHasSecret = envMethods.some((method) => Boolean(agentEnvVars[method.method_id]));
  const envDirty = envMethods.some(
    (method) =>
      (selectedIds.has(method.method_id) || Boolean(agentEnvVars[method.method_id])) !==
        (baselineSelectedIds.has(method.method_id) ||
          Boolean(baselineAgentEnvVars[method.method_id])) ||
      (agentEnvVars[method.method_id] ?? null) !== (baselineAgentEnvVars[method.method_id] ?? null),
  );
  const applyMethodToggle = (methodId: string, checked: boolean) => {
    const nextSelectedIds = new Set(selectedIds);
    setMethodSelected(nextSelectedIds, methodId, checked);
    if (envMethodIds.has(methodId) && !checked) {
      onMethodSecretChange(methodId, null);
    }
    onCredentialsChange([...nextSelectedIds]);
  };
  const handleMethodToggle = (methodId: string, checked: boolean) => {
    const apply = () => applyMethodToggle(methodId, checked);
    if (checked && proxy) {
      proxy.requestLegacyChange(apply);
      return;
    }
    apply();
  };
  const handleSecretChange = (methodId: string, secretId: string | null) => {
    const apply = () => onMethodSecretChange(methodId, secretId);
    if (secretId && proxy) {
      proxy.requestLegacyChange(apply);
      return;
    }
    apply();
  };
  return {
    envMethods,
    fileMethod,
    fileSelected,
    baselineFileSelected,
    anyEnvSelected,
    anyEnvHasSecret,
    isDirty: fileSelected !== baselineFileSelected || envDirty,
    handleMethodToggle,
    handleSecretChange,
  };
}

function agentSectionDirty({
  agentId,
  showAuthControls,
  selectionDirty,
  configDirty,
  binding,
  baselineBinding,
}: {
  agentId: string;
  showAuthControls: boolean;
  selectionDirty: boolean;
  configDirty: boolean;
  binding?: LLMProxyBindingDraft;
  baselineBinding?: LLMProxyBindingDraft;
}) {
  const proxyDirty = !llmProxyBindingsEqual(
    binding ? { [agentId]: binding } : {},
    baselineBinding ? { [agentId]: baselineBinding } : {},
  );
  if (showAuthControls) return selectionDirty || configDirty || proxyDirty;
  return configDirty || proxyDirty;
}

function configsDirty(
  bundles: AgentConfigBundle[],
  selected: string[],
  baseline: string[],
): boolean {
  return bundles.some((bundle) => selected.includes(bundle.id) !== baseline.includes(bundle.id));
}

export function AuthSection({
  spec,
  authMode,
  selectedIds,
  baselineSelectedIds,
  onCredentialsChange,
  agentEnvVars,
  baselineAgentEnvVars,
  onMethodSecretChange,
  secrets,
  configBundles,
  configBundleIds,
  baselineConfigBundleIds,
  onConfigBundleChange,
  isSSH,
  row,
}: AuthSectionProps) {
  const methods = getSpecMethods(spec);
  const proxy = useLLMProxyAgentBinding(spec.id, authMode);
  const selection = useAgentAuthSelection({
    methods,
    selectedIds,
    baselineSelectedIds,
    agentEnvVars,
    baselineAgentEnvVars,
    onCredentialsChange,
    onMethodSecretChange,
    proxy,
  });
  const configIsDirty = configsDirty(configBundles, configBundleIds, baselineConfigBundleIds);
  if (authMode === "executor" && configBundles.length === 0 && !proxy?.binding) return null;
  const dirty = agentSectionDirty({
    agentId: spec.id,
    showAuthControls: authMode !== "executor",
    selectionDirty: selection.isDirty,
    configDirty: configIsDirty,
    binding: proxy?.binding,
    baselineBinding: proxy?.baselineBinding,
  });
  const content = (
    <AuthSectionContent
      spec={spec}
      authMode={authMode}
      selection={selection}
      agentEnvVars={agentEnvVars}
      baselineAgentEnvVars={baselineAgentEnvVars}
      selectedIds={selectedIds}
      baselineSelectedIds={baselineSelectedIds}
      secrets={secrets}
      configBundles={configBundles}
      configBundleIds={configBundleIds}
      baselineConfigBundleIds={baselineConfigBundleIds}
      onConfigBundleChange={onConfigBundleChange}
      isSSH={isSSH}
      proxy={proxy}
    />
  );
  if (row) {
    return (
      <ExpandableSettingsRow
        name={spec.display_name}
        label={<AgentName spec={spec} />}
        description={
          <AgentAuthSummary
            executorLogin={authMode === "executor"}
            fileSelected={selection.fileSelected}
            hasSecret={selection.anyEnvSelected && selection.anyEnvHasSecret}
            hasProxyBinding={Boolean(proxy?.binding)}
            hasConfigFiles={configBundles.some((bundle) => configBundleIds.includes(bundle.id))}
          />
        }
        open={row.open}
        onOpenChange={row.onOpenChange}
        isDirty={dirty}
        testId={`profile-agent-${spec.id}`}
      >
        {content}
      </ExpandableSettingsRow>
    );
  }
  return (
    <AccordionItem value={spec.id} data-settings-dirty={dirty}>
      <AccordionTrigger>
        <div className="flex items-center gap-2 flex-1">
          <AgentName spec={spec} className="text-sm" />
          {authMode !== "executor" && (
            <AuthStatusBadge
              fileSelected={selection.fileSelected}
              envSelected={selection.anyEnvSelected}
              hasSecret={selection.anyEnvHasSecret}
              hasProxyBinding={Boolean(proxy?.binding)}
            />
          )}
        </div>
      </AccordionTrigger>
      <AccordionContent className="h-auto">{content}</AccordionContent>
    </AccordionItem>
  );
}

type AgentSelection = ReturnType<typeof useAgentAuthSelection>;

function AuthSectionContent({
  spec,
  authMode,
  selection,
  agentEnvVars,
  baselineAgentEnvVars,
  selectedIds,
  baselineSelectedIds,
  secrets,
  configBundles,
  configBundleIds,
  baselineConfigBundleIds,
  onConfigBundleChange,
  isSSH,
  proxy,
}: Omit<AuthSectionProps, "onCredentialsChange" | "onMethodSecretChange"> & {
  selection: AgentSelection;
  proxy: AgentProxy;
}) {
  return (
    <div className="space-y-3 text-sm">
      {authMode !== "executor" && (
        <AuthOptions
          fileMethod={selection.fileMethod}
          envMethods={selection.envMethods}
          fileSelected={selection.fileSelected}
          baselineFileSelected={selection.baselineFileSelected}
          agentEnvVars={agentEnvVars}
          baselineAgentEnvVars={baselineAgentEnvVars}
          selectedIds={selectedIds}
          baselineSelectedIds={baselineSelectedIds}
          onMethodToggle={selection.handleMethodToggle}
          onSecretIdChange={selection.handleSecretChange}
          secrets={secrets}
        />
      )}
      {proxy && (proxy.binding || authMode === "managed") && (
        <LLMProxyAgentRow
          agentId={spec.id}
          binding={proxy.binding}
          catalog={proxy.catalog}
          catalogState={proxy.catalogState}
          authMode={proxy.authMode}
          referenceStatus={proxy.referenceStatus}
          disabled={proxy.disabled}
          onConfigure={proxy.onConfigure}
          onRemove={proxy.onRemove}
          onRetryCatalog={proxy.onRetryCatalog}
        />
      )}
      {configBundles.length > 0 && (
        <AgentConfigOptions
          agentId={spec.id}
          bundles={configBundles}
          selectedIds={configBundleIds}
          baselineSelectedIds={baselineConfigBundleIds}
          onChange={onConfigBundleChange}
          isSSH={isSSH}
        />
      )}
    </div>
  );
}

function AgentName({ spec, className }: { spec: RemoteAuthSpec; className?: string }) {
  return (
    <span className="inline-flex items-center gap-2">
      {AGENT_LOGO_IDS.has(spec.id) && <AgentLogo agentName={spec.id} size={18} />}
      <span className={cn("font-medium", className)}>{spec.display_name}</span>
    </span>
  );
}

function agentAuthSummaryKey(state: {
  executorLogin: boolean;
  fileSelected: boolean;
  hasSecret: boolean;
  hasProxyBinding: boolean;
  hasConfigFiles: boolean;
}): string | null {
  if (state.hasProxyBinding) return "executors:agentAuthProxy";
  if (!state.executorLogin && state.fileSelected && state.hasSecret) {
    return "executors:agentAuthFilesAndSecret";
  }
  if (!state.executorLogin && state.fileSelected) return "executors:agentAuthFiles";
  if (!state.executorLogin && state.hasSecret) return "executors:agentAuthSecret";
  return state.hasConfigFiles ? "executors:agentAuthConfigOnly" : null;
}

function AgentAuthSummary(state: Parameters<typeof agentAuthSummaryKey>[0]) {
  const { t } = useTranslation();
  const key = agentAuthSummaryKey(state);
  return (
    <SettingsStatusDot tone={key ? "success" : "muted"}>
      {t(key ?? "executors:agentAuthNone")}
    </SettingsStatusDot>
  );
}

function AuthOptions({
  fileMethod,
  envMethods,
  fileSelected,
  baselineFileSelected,
  agentEnvVars,
  baselineAgentEnvVars,
  selectedIds,
  baselineSelectedIds,
  onMethodToggle,
  onSecretIdChange,
  secrets,
}: {
  fileMethod?: RemoteAuthMethod;
  envMethods: RemoteAuthMethod[];
  fileSelected: boolean;
  baselineFileSelected: boolean;
  agentEnvVars: Record<string, string | null>;
  baselineAgentEnvVars: Record<string, string | null>;
  selectedIds: Set<string>;
  baselineSelectedIds: Set<string>;
  onMethodToggle: (methodId: string, checked: boolean) => void;
  onSecretIdChange: (methodId: string, id: string | null) => void;
  secrets: SecretListItem[];
}) {
  const { t } = useTranslation();
  const showEnvVarInLabel = envMethods.length > 1;
  return (
    <div role="group" aria-label={t("executors:remoteAuthMethod")} className="grid gap-2">
      {fileMethod && (
        <FileOption
          method={fileMethod}
          isSelected={fileSelected}
          isDirty={fileSelected !== baselineFileSelected}
          filesAvailable={fileMethod.has_local_files ?? false}
          onCheckedChange={(checked) => onMethodToggle(fileMethod.method_id, checked)}
        />
      )}
      {envMethods
        .filter((method) => method.env_var)
        .map((method) => {
          const secretId = agentEnvVars[method.method_id] ?? null;
          const baselineSecretId = baselineAgentEnvVars[method.method_id] ?? null;
          const isSelected = selectedIds.has(method.method_id) || Boolean(secretId);
          const baselineSelected =
            baselineSelectedIds.has(method.method_id) || Boolean(baselineSecretId);
          return (
            <EnvOption
              key={method.method_id}
              method={method}
              isSelected={isSelected}
              isDirty={isSelected !== baselineSelected || secretId !== baselineSecretId}
              secretId={secretId}
              baselineSecretId={baselineSecretId}
              showEnvVarInLabel={showEnvVarInLabel}
              onSecretIdChange={(sid) => onSecretIdChange(method.method_id, sid)}
              secrets={secrets}
              onCheckedChange={(checked) => onMethodToggle(method.method_id, checked)}
            />
          );
        })}
    </div>
  );
}

function FileOption({
  method,
  isSelected,
  isDirty,
  filesAvailable,
  onCheckedChange,
}: {
  method: RemoteAuthMethod;
  isSelected: boolean;
  isDirty: boolean;
  filesAvailable: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  const filesLabel = method.source_files?.join(", ") ?? "";
  return (
    <AuthOption
      selected={isSelected}
      isDirty={isDirty}
      onCheckedChange={onCheckedChange}
      label={method.label ?? t("executors:copyAuthFiles")}
    >
      <div className="flex flex-col gap-0.5">
        <span className="text-sm font-medium">{method.label ?? t("executors:copyAuthFiles")}</span>
        <span className="text-xs text-muted-foreground">
          {filesAvailable
            ? filesLabel
            : t("executors:authFilesNotFoundOnThisMachine", { files: filesLabel })}
        </span>
      </div>
    </AuthOption>
  );
}

function EnvOption({
  method,
  isSelected,
  isDirty,
  secretId,
  baselineSecretId,
  showEnvVarInLabel,
  onSecretIdChange,
  secrets,
  onCheckedChange,
}: {
  method: RemoteAuthMethod;
  isSelected: boolean;
  isDirty: boolean;
  secretId: string | null;
  baselineSecretId: string | null;
  showEnvVarInLabel: boolean;
  onSecretIdChange: (id: string | null) => void;
  secrets: SecretListItem[];
  onCheckedChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  const label = showEnvVarInLabel
    ? t("executors:provideSecretForEnvVar", { envVar: method.env_var })
    : t("executors:provideSecret");
  return (
    <div>
      <AuthOption
        selected={isSelected}
        isDirty={isDirty}
        onCheckedChange={onCheckedChange}
        label={label}
      >
        <div className="flex flex-col gap-0.5">
          <span className="text-sm font-medium">{label}</span>
          <span className="text-xs text-muted-foreground">
            <Trans i18nKey="executors:setEnvVarViaStoredSecret" values={{ envVar: method.env_var }}>
              Set <code className="text-[11px] bg-muted px-1 rounded">{method.env_var}</code> via a
              stored secret
            </Trans>
          </span>
          {method.setup_hint && (
            <div className="markdown-body text-xs text-muted-foreground [&_p]:m-0">
              <ReactMarkdown>{method.setup_hint}</ReactMarkdown>
            </div>
          )}
        </div>
      </AuthOption>
      {isSelected && (
        <div className="pl-7 pt-2">
          <InlineSecretSelect
            secretId={secretId}
            onSecretIdChange={onSecretIdChange}
            secrets={secrets}
            placeholder={t("executors:selectOrCreateASecret")}
            isDirty={secretId !== baselineSecretId}
          />
        </div>
      )}
    </div>
  );
}

function AuthOption({
  selected,
  isDirty,
  onCheckedChange,
  label,
  children,
}: {
  selected: boolean;
  isDirty: boolean;
  onCheckedChange: (checked: boolean) => void;
  label: string;
  children: ReactNode;
}) {
  return (
    <label
      data-settings-dirty={isDirty}
      className={`${OPTION_LABEL_BASE} ${selected ? SELECTED_BORDER : DEFAULT_BORDER}`}
    >
      <Checkbox
        checked={selected}
        onCheckedChange={(checked) => onCheckedChange(checked === true)}
        aria-label={label}
        className="mt-0.5"
      />
      {children}
    </label>
  );
}

function setMethodSelected(selectedIds: Set<string>, methodId: string, selected: boolean) {
  if (selected) {
    selectedIds.add(methodId);
    return;
  }
  selectedIds.delete(methodId);
}

function AuthStatusBadge({
  fileSelected,
  envSelected,
  hasSecret,
  hasProxyBinding = false,
}: {
  fileSelected: boolean;
  envSelected: boolean;
  hasSecret: boolean;
  hasProxyBinding?: boolean;
}) {
  const { t } = useTranslation();
  if (hasProxyBinding || (envSelected && hasSecret)) {
    return (
      <Badge variant="default" className="bg-green-600 text-[10px] px-1.5 py-0">
        {t("executors:configured")}
      </Badge>
    );
  }
  if (fileSelected) {
    return (
      <Badge variant="default" className="bg-green-600 text-[10px] px-1.5 py-0">
        {t("executors:filesSelected")}
      </Badge>
    );
  }
  return (
    <Badge variant="secondary" className="text-[10px] px-1.5 py-0">
      {t("executors:notConfigured")}
    </Badge>
  );
}
