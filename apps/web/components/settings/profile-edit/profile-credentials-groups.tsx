"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Combobox } from "@/components/combobox";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { ExecutorType } from "@/lib/types/http";
import { ExpandableSettingsRow } from "../expandable-settings-row";
import { settingsActionClassName } from "../settings-control";
import { SettingsGroup, SettingsRow } from "../settings-group";
import { SettingsSegmentedControl } from "../settings-segmented-control";
import {
  automaticAuthMode,
  hasManagedAuthIntent,
  splitSpriteLogin,
  type AgentAuthMode,
} from "./executor-profile-baselines";
import {
  GitIdentityForm,
  gitIdentityDirty,
  type GitIdentityFieldsProps,
} from "./git-identity-fields";
import {
  LLMProxyBindingsProvider,
  useLLMProxyCredentialsContext,
} from "./llm-proxy-credentials-context";
import { AuthSection, getSpecMethods } from "./remote-auth-section";
import {
  authModeStatusMessage,
  automaticHintKey,
  mergeAgentSections,
  ProxyConflictNotice,
  ProxyDiscoveryNotice,
  ProxyInvalidNotice,
  RemoteCredentialsLoading,
  type RemoteAgentSection,
} from "./remote-credentials-card-body";
import {
  useRemoteCredentialCatalog,
  type RemoteCredentialsCardProps,
} from "./remote-credentials-card";
import { SpriteHostLogin } from "./sprite-host-login";

const GITHUB_CLI = "gh_cli";

type ProfileCredentialsProps = RemoteCredentialsCardProps & {
  executorType: ExecutorType;
  authMode: AgentAuthMode | null;
  onAuthModeChange: (mode: AgentAuthMode) => void;
};

/** The saved profile's credentials: Git first, then only the agents that use some. */
export function ProfileCredentialsGroups(props: ProfileCredentialsProps) {
  const catalog = useRemoteCredentialCatalog();
  const groups = <CredentialsGroups {...props} catalog={catalog} />;
  if (!props.llmProxy) return groups;
  return (
    <LLMProxyBindingsProvider config={props.llmProxy} secrets={props.secrets}>
      {groups}
    </LLMProxyBindingsProvider>
  );
}

type CredentialsGroupsProps = ProfileCredentialsProps & {
  catalog: ReturnType<typeof useRemoteCredentialCatalog>;
};

function CredentialsGroups(props: CredentialsGroupsProps) {
  const { catalog, llmProxy } = props;
  const proxy = useLLMProxyCredentialsContext();
  const sections = mergeAgentSections(
    catalog.authSpecs,
    catalog.configBundles,
    llmProxy?.bindings ?? {},
    proxy?.catalog?.adapters ?? [],
  );
  const [openRows, setOpenRows] = useState<ReadonlySet<string>>(() => new Set());
  const setOpen = (id: string, open: boolean) =>
    setOpenRows((current) => {
      const next = new Set(current);
      if (open) next.add(id);
      else next.delete(id);
      return next;
    });
  return (
    <>
      <GitGroup
        {...props}
        section={sections.find(({ spec }) => spec.id === GITHUB_CLI)}
        openRows={openRows}
        setOpen={setOpen}
      />
      <AgentsGroup
        {...props}
        sections={sections.filter(({ spec }) => spec.id !== GITHUB_CLI)}
        openRows={openRows}
        setOpen={setOpen}
      />
    </>
  );
}

type OpenRows = {
  openRows: ReadonlySet<string>;
  setOpen: (id: string, open: boolean) => void;
};

function gitIdentityProps(props: ProfileCredentialsProps): GitIdentityFieldsProps {
  return {
    mode: props.gitIdentityMode,
    baselineMode: props.baselineGitIdentityMode ?? "override",
    onModeChange: props.onGitIdentityModeChange,
    gitUserName: props.gitUserName,
    gitUserEmail: props.gitUserEmail,
    baselineGitUserName: props.baselineGitUserName ?? "",
    baselineGitUserEmail: props.baselineGitUserEmail ?? "",
    onGitUserNameChange: props.onGitUserNameChange,
    onGitUserEmailChange: props.onGitUserEmailChange,
    localGitIdentity: props.localGitIdentity,
  };
}

function GitGroup({
  section,
  openRows,
  setOpen,
  ...props
}: ProfileCredentialsProps & OpenRows & { section?: RemoteAgentSection }) {
  const { t } = useTranslation();
  const identity = gitIdentityProps(props);
  const isSprites = props.executorType === "sprites";
  const hostLogin =
    isSprites && splitSpriteLogin(props.selectedIds).login && !props.agentEnvVars.gh_cli_env;
  return (
    <SettingsGroup title={t("executors:gitGroup")} data-testid="profile-git-group">
      {isSprites && (
        <SpriteHostLogin
          row
          ids={props.selectedIds}
          onChange={props.onChange}
          hasSecret={Boolean(props.agentEnvVars.gh_cli_env || props.hasGitHubToken)}
        />
      )}
      {section && !hostLogin && (
        <AgentRow {...props} section={section} openRows={openRows} setOpen={setOpen} />
      )}
      <ExpandableSettingsRow
        name={t("executors:commitIdentity")}
        label={t("executors:commitIdentity")}
        description={commitIdentitySummary(identity, t)}
        open={openRows.has("git_identity")}
        onOpenChange={(open) => setOpen("git_identity", open)}
        isDirty={gitIdentityDirty(identity)}
        testId="profile-commit-identity"
      >
        <GitIdentityForm {...identity} />
      </ExpandableSettingsRow>
    </SettingsGroup>
  );
}

function commitIdentitySummary(
  identity: GitIdentityFieldsProps,
  t: (key: string) => string,
): string {
  const { localGitIdentity: local } = identity;
  const [name, email] =
    identity.mode === "local"
      ? [local.detected ? local.userName : "", local.detected ? local.userEmail : ""]
      : [identity.gitUserName.trim(), identity.gitUserEmail.trim()];
  if (!name && !email) return t("executors:notConfigured");
  return email ? `${name} <${email}>`.trim() : name;
}

function AgentRow({
  section,
  openRows,
  setOpen,
  ...props
}: ProfileCredentialsProps & OpenRows & { section: RemoteAgentSection }) {
  const { id } = section.spec;
  return (
    <AuthSection
      spec={section.spec}
      authMode={props.authMode}
      selectedIds={new Set(props.selectedIds)}
      baselineSelectedIds={new Set(props.baselineSelectedIds ?? [])}
      onCredentialsChange={props.onChange}
      agentEnvVars={props.agentEnvVars}
      baselineAgentEnvVars={props.baselineAgentEnvVars ?? {}}
      onMethodSecretChange={props.onAgentEnvVarChange}
      secrets={props.secrets}
      configBundles={section.configBundles}
      configBundleIds={props.configBundleIds}
      baselineConfigBundleIds={props.baselineConfigBundleIds ?? []}
      onConfigBundleChange={props.onConfigBundleChange}
      isSSH={props.isSSH ?? false}
      row={{ open: openRows.has(id), onOpenChange: (open) => setOpen(id, open) }}
    />
  );
}

function isAgentConfigured(
  section: RemoteAgentSection,
  draft: Pick<
    RemoteCredentialsCardProps,
    "selectedIds" | "agentEnvVars" | "configBundleIds" | "llmProxy"
  >,
): boolean {
  return (
    getSpecMethods(section.spec).some(
      ({ method_id: id }) => draft.selectedIds.includes(id) || Boolean(draft.agentEnvVars[id]),
    ) ||
    section.configBundles.some(({ id }) => draft.configBundleIds.includes(id)) ||
    Boolean(draft.llmProxy?.bindings[section.spec.id])
  );
}

function AgentsGroup({
  sections,
  openRows,
  setOpen,
  catalog,
  ...props
}: CredentialsGroupsProps & OpenRows & { sections: RemoteAgentSection[] }) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const touch = useTouchDrawer();
  const drawer = isMobile || touch;
  // An agent stays listed after its last credential is cleared, until the page reloads.
  const [added, setAdded] = useState<ReadonlySet<string>>(() => new Set());
  const listed = (section: RemoteAgentSection) =>
    added.has(section.spec.id) ||
    openRows.has(section.spec.id) ||
    isAgentConfigured(section, props) ||
    isAgentConfigured(section, {
      selectedIds: props.baselineSelectedIds ?? [],
      agentEnvVars: props.baselineAgentEnvVars ?? {},
      configBundleIds: props.baselineConfigBundleIds ?? [],
    });
  const others = sections.filter((section) => !listed(section));
  const add = (id: string) => {
    if (!id) return;
    setAdded((current) => new Set([...current, id]));
    setOpen(id, true);
  };
  return (
    <div className="space-y-2">
      <SettingsGroup
        title={t("common:agents")}
        discoveryTargetId={props.discoveryTargetId}
        data-testid="profile-agents-group"
        inlineAction
        action={
          others.length > 0 && (
            <Combobox
              options={others.map(({ spec }) => ({ value: spec.id, label: spec.display_name }))}
              value=""
              onValueChange={add}
              ariaLabel={t("executors:addAgent")}
              placeholder={t("executors:addAgent")}
              drawerTitle={drawer ? t("executors:addAgent") : undefined}
              searchPlaceholder={t("executors:searchAgents")}
              emptyMessage={t("executors:noAgentsAvailable")}
              popoverAlign="end"
              triggerClassName={settingsActionClassName("w-auto border border-input")}
              testId="profile-add-agent"
            />
          )
        }
      >
        <SignInMethodRow {...props} />
        <ProxyInvalidNotice llmProxy={props.llmProxy} />
        <ProxyConflictNotice llmProxy={props.llmProxy} />
        <ProxyDiscoveryNotice llmProxy={props.llmProxy} />
        {catalog.loading && <RemoteCredentialsLoading />}
        {sections.filter(listed).map((section) => (
          <AgentRow
            key={section.spec.id}
            {...props}
            section={section}
            openRows={openRows}
            setOpen={setOpen}
          />
        ))}
      </SettingsGroup>
      {!catalog.loading && props.authMode !== "executor" && others.length > 0 && (
        <p className="text-xs text-muted-foreground" data-testid="agents-without-credentials">
          {t("executors:agentsWithoutCredentials", { count: others.length })}
        </p>
      )}
    </div>
  );
}

function SignInMethodRow({
  executorType,
  authMode,
  authModeInvalid = false,
  baselineAuthMode,
  selectedIds,
  agentEnvVars,
  onAuthModeChange,
}: ProfileCredentialsProps) {
  const { t } = useTranslation();
  const proxy = useLLMProxyCredentialsContext();
  const hint = automaticHintKey(
    automaticAuthMode(executorType, selectedIds, agentEnvVars),
    hasManagedAuthIntent(selectedIds, agentEnvVars),
  );
  const change = (mode: AgentAuthMode) => {
    if (proxy) proxy.requestModeChange(mode, () => onAuthModeChange(mode));
    else onAuthModeChange(mode);
  };
  return (
    <SettingsRow
      id="profile-credentials-auth-mode"
      label={t("executors:signInMethod")}
      description={
        <span role="status">
          {authModeStatusMessage(authMode, authModeInvalid, hint, t) ||
            t("executors:signInManagedDescription")}
        </span>
      }
      controlWrapperClassName="md:max-w-none"
      control={
        <SettingsSegmentedControl<AgentAuthMode>
          ariaLabel={t("executors:signInMethod")}
          value={authMode}
          onChange={change}
          isDirty={authMode !== (baselineAuthMode ?? null)}
          options={[
            { value: "managed", label: t("executors:authModeManaged") },
            { value: "executor", label: t("executors:signInOnHost") },
          ]}
        />
      }
    />
  );
}
