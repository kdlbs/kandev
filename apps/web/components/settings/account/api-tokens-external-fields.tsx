"use client";

import { SettingsFieldError } from "@/components/settings/settings-error";
import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type {
  ExternalAgentAccess,
  ExternalAgentManagementGrant,
  ExternalAgentWorkspaceScope,
} from "@/lib/api/domains/auth-api";
import { formatDateTime } from "@/lib/i18n/formats";
import { SettingsFieldLabel } from "@/components/settings/settings-typography";
import {
  canSelectManagementGrant,
  validManagementSelection,
  type TokenWorkspace,
} from "./api-tokens-grants";
import {
  estimatedExpiration,
  resolveTokenExpiration,
  type TokenExpirationChoice,
} from "./api-tokens-expiration";

export type TokenType = "personal_access" | "external_agent";
export type WorkspaceScopeMode = ExternalAgentWorkspaceScope["mode"];

export type MintTokenFormProps = {
  name: string;
  setName: (value: string) => void;
  tokenType: TokenType;
  setTokenType: (value: TokenType) => void;
  expiration: TokenExpirationChoice;
  setExpiration: (value: TokenExpirationChoice) => void;
  customDays: string;
  setCustomDays: (value: string) => void;
  workspaceScopeMode: WorkspaceScopeMode;
  setWorkspaceScopeMode: (value: WorkspaceScopeMode) => void;
  workspaceIDs: string[];
  setWorkspaceIDs: (value: string[]) => void;
  access: ExternalAgentAccess;
  setAccess: (value: ExternalAgentAccess) => void;
  availableGrants: ExternalAgentManagementGrant[];
  managementGrants: ExternalAgentManagementGrant[];
  setManagementGrants: (value: ExternalAgentManagementGrant[]) => void;
  workspaces: TokenWorkspace[];
  isAdmin: boolean;
};

type GrantOption = {
  grant: ExternalAgentManagementGrant;
  labelKey: string;
  descriptionKey: string;
  testId: string;
};

const BASE_GRANTS: GrantOption[] = [
  {
    grant: "tasks",
    labelKey: "account:managementTasks",
    descriptionKey: "account:managementTasksDescription",
    testId: "api-tokens-management-tasks",
  },
  {
    grant: "sessions",
    labelKey: "account:managementSessions",
    descriptionKey: "account:managementSessionsDescription",
    testId: "api-tokens-management-sessions",
  },
  {
    grant: "workspaces",
    labelKey: "account:managementWorkspaces",
    descriptionKey: "account:managementWorkspacesDescription",
    testId: "api-tokens-management-workspaces",
  },
  {
    grant: "agent_profiles",
    labelKey: "account:managementAgentProfiles",
    descriptionKey: "account:managementAgentProfilesDescription",
    testId: "api-tokens-management-agent-profiles",
  },
];

const OPT_IN_GRANTS: GrantOption[] = [
  {
    grant: "configure_execution",
    labelKey: "account:managementConfigureExecution",
    descriptionKey: "account:managementConfigureExecutionDescription",
    testId: "api-tokens-management-configure-execution",
  },
  {
    grant: "delete",
    labelKey: "account:managementPermanentDeletion",
    descriptionKey: "account:managementPermanentDeletionDescription",
    testId: "api-tokens-management-delete",
  },
];

type ExternalAgentFieldsProps = Pick<
  MintTokenFormProps,
  | "workspaceScopeMode"
  | "setWorkspaceScopeMode"
  | "workspaceIDs"
  | "setWorkspaceIDs"
  | "access"
  | "setAccess"
  | "availableGrants"
  | "managementGrants"
  | "setManagementGrants"
  | "workspaces"
  | "isAdmin"
>;

type ManagementGrantRowProps = {
  option: GrantOption;
  checked: boolean;
  disabled: boolean;
  unavailable: boolean;
  onChange: (value: boolean) => void;
};

function ManagementGrantRow({
  option,
  checked,
  disabled,
  unavailable,
  onChange,
}: ManagementGrantRowProps) {
  const { t } = useTranslation();
  const descriptionId = `${option.testId}-description`;
  return (
    <label
      htmlFor={option.testId}
      className="flex min-h-7 cursor-pointer items-start gap-2 rounded-md px-1 py-1 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
      data-testid={`${option.testId}-row`}
    >
      <Checkbox
        id={option.testId}
        checked={checked}
        disabled={disabled}
        onCheckedChange={(value) => onChange(value === true)}
        data-testid={option.testId}
        aria-label={t(option.labelKey)}
        aria-describedby={descriptionId}
      />
      <span className="min-w-0 flex-1">
        <span className="block font-medium">{t(option.labelKey)}</span>
        <span
          className="block text-xs text-muted-foreground"
          id={descriptionId}
          data-testid={descriptionId}
        >
          {t(option.descriptionKey)}
          {unavailable && (
            <span className="block">
              {t(
                option.grant === "agent_profiles"
                  ? "account:profileGrantUnavailable"
                  : "account:managementGrantUnavailable",
              )}
            </span>
          )}
        </span>
      </span>
    </label>
  );
}

function ManagementGrantsField({
  availableGrants,
  managementGrants,
  setManagementGrants,
  isAdmin,
}: Pick<
  ExternalAgentFieldsProps,
  "availableGrants" | "managementGrants" | "setManagementGrants" | "isAdmin"
>) {
  const { t } = useTranslation();
  const hasBaseGrant = managementGrants.some((grant) => availableGrants.includes(grant));
  const onChange = (grant: ExternalAgentManagementGrant, checked: boolean) => {
    const next = checked
      ? [...managementGrants, grant]
      : managementGrants.filter((value) => value !== grant);
    setManagementGrants(validManagementSelection(next, availableGrants));
  };
  const row = (option: GrantOption) => (
    <ManagementGrantRow
      key={option.grant}
      option={option}
      checked={managementGrants.includes(option.grant)}
      disabled={!canSelectManagementGrant(option.grant, availableGrants, managementGrants)}
      unavailable={BASE_GRANTS.includes(option) && !availableGrants.includes(option.grant)}
      onChange={(checked) => onChange(option.grant, checked)}
    />
  );

  return (
    <fieldset
      className="space-y-2 rounded-md border p-2"
      data-testid="api-tokens-management-grant-list"
    >
      <legend className="px-1 text-xs font-medium">{t("account:managementActions")}</legend>
      <div className="space-y-1">{BASE_GRANTS.map(row)}</div>
      {isAdmin && managementGrants.includes("agent_profiles") && (
        <p className="text-xs text-muted-foreground" data-testid="api-tokens-global-profile-note">
          {t("account:managementGlobalProfileAuthority")}
        </p>
      )}
      <div className="space-y-1 border-t pt-2">{OPT_IN_GRANTS.map(row)}</div>
      {!hasBaseGrant && (
        <SettingsFieldError data-testid="api-tokens-management-error">
          {t("account:managementGrantRequired")}
        </SettingsFieldError>
      )}
    </fieldset>
  );
}

function WorkspaceChoiceList({
  workspaceIDs,
  setWorkspaceIDs,
  workspaces,
}: Pick<ExternalAgentFieldsProps, "workspaceIDs" | "setWorkspaceIDs" | "workspaces">) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1" data-testid="api-tokens-workspace-selection">
      <p className="text-xs text-muted-foreground">
        {t("account:selectedWorkspaceCount", { count: workspaceIDs.length })}
      </p>
      <div className="space-y-1 rounded-md border p-1">
        {workspaces.map((workspace) => (
          <label
            key={workspace.id}
            htmlFor={`api-tokens-workspace-${workspace.id}`}
            className="flex min-h-7 cursor-pointer items-center gap-2 rounded-md px-2 py-1 text-sm hover:bg-muted/50 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <Checkbox
              id={`api-tokens-workspace-${workspace.id}`}
              checked={workspaceIDs.includes(workspace.id)}
              onCheckedChange={(value) =>
                setWorkspaceIDs(
                  value === true
                    ? [...workspaceIDs, workspace.id]
                    : workspaceIDs.filter((id) => id !== workspace.id),
                )
              }
              data-testid={`api-tokens-workspace-option-${workspace.id}`}
              aria-label={workspace.name}
            />
            <span className="min-w-0 truncate">{workspace.name}</span>
          </label>
        ))}
      </div>
      {workspaceIDs.length === 0 && (
        <SettingsFieldError data-testid="api-tokens-workspace-error">
          {t("account:workspaceSelectionEmpty")}
        </SettingsFieldError>
      )}
    </div>
  );
}

function WorkspaceAccessField({
  workspaceScopeMode,
  setWorkspaceScopeMode,
  workspaceIDs,
  setWorkspaceIDs,
  workspaces,
}: Pick<
  ExternalAgentFieldsProps,
  "workspaceScopeMode" | "setWorkspaceScopeMode" | "workspaceIDs" | "setWorkspaceIDs" | "workspaces"
>) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-1">
      <SettingsFieldLabel htmlFor="api-tokens-workspace-mode">
        {t("account:workspaceAccess")}
      </SettingsFieldLabel>
      <Select
        value={workspaceScopeMode}
        onValueChange={(value) => setWorkspaceScopeMode(value as WorkspaceScopeMode)}
      >
        <SelectTrigger id="api-tokens-workspace-mode" data-testid="api-tokens-workspace-mode">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="selected" className="cursor-pointer">
            {t("account:workspaceScopeSelected")}
          </SelectItem>
          <SelectItem value="all_accessible" className="cursor-pointer">
            {t("account:workspaceAllAccessible")}
          </SelectItem>
        </SelectContent>
      </Select>
      {workspaceScopeMode === "all_accessible" ? (
        <p className="text-xs text-muted-foreground" data-testid="api-tokens-all-workspaces-note">
          {t("account:workspaceAllAccessibleDescription")}
        </p>
      ) : (
        <WorkspaceChoiceList
          workspaceIDs={workspaceIDs}
          setWorkspaceIDs={setWorkspaceIDs}
          workspaces={workspaces}
        />
      )}
      <p className="text-xs text-muted-foreground">{t("account:externalAgentPermissionNotice")}</p>
    </div>
  );
}

function AccessField({
  access,
  setAccess,
}: Pick<ExternalAgentFieldsProps, "access" | "setAccess">) {
  const { t } = useTranslation();
  return (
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
          <SelectItem value="manage" className="cursor-pointer">
            {t("account:accessManage")}
          </SelectItem>
        </SelectContent>
      </Select>
    </div>
  );
}

function ExternalAgentFields(props: ExternalAgentFieldsProps) {
  const { t } = useTranslation();
  const { access, managementGrants, workspaceScopeMode, workspaces, isAdmin } = props;
  const canManageAccountWithoutWorkspace =
    workspaceScopeMode === "all_accessible" &&
    access === "manage" &&
    (managementGrants.includes("workspaces") ||
      (isAdmin && managementGrants.includes("agent_profiles")));
  const canSubmitTasks =
    access !== "read" && (access !== "manage" || managementGrants.includes("tasks"));

  return (
    <>
      <WorkspaceAccessField {...props} />
      <AccessField access={access} setAccess={props.setAccess} />
      {access === "manage" && <ManagementGrantsField {...props} />}
      {canSubmitTasks && (
        <p className="text-xs text-muted-foreground" data-testid="api-tokens-automation-notice">
          {t("account:externalAgentAutomationNotice")}
        </p>
      )}
      {workspaces.length === 0 && !canManageAccountWithoutWorkspace && (
        <p className="text-xs text-destructive" data-testid="api-tokens-no-workspaces">
          {t("account:noWorkspacesAvailable")}
        </p>
      )}
    </>
  );
}

const EXPIRATION_OPTIONS: Array<{ value: TokenExpirationChoice; labelKey: string }> = [
  { value: "7", labelKey: "account:expirationPreset7" },
  { value: "30", labelKey: "account:expirationPreset30" },
  { value: "90", labelKey: "account:expirationPreset90" },
  { value: "custom", labelKey: "account:expirationCustomDays" },
  { value: "none", labelKey: "account:expirationNone" },
];

function ExpirationField({
  expiration,
  setExpiration,
  customDays,
  setCustomDays,
}: Pick<MintTokenFormProps, "expiration" | "setExpiration" | "customDays" | "setCustomDays">) {
  const { t } = useTranslation();
  const resolved = resolveTokenExpiration(expiration, customDays);
  const customInvalid = expiration === "custom" && !resolved.valid;
  const feedbackId = "api-tokens-expiration-days-feedback";
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <SettingsFieldLabel htmlFor="api-tokens-expiration">
        {t("account:expiration")}
      </SettingsFieldLabel>
      <Select
        value={expiration}
        onValueChange={(value) => setExpiration(value as TokenExpirationChoice)}
      >
        <SelectTrigger
          id="api-tokens-expiration"
          data-testid="api-tokens-expiration"
          className="w-full min-w-0"
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {EXPIRATION_OPTIONS.map((option) => (
            <SelectItem
              key={option.value}
              value={option.value}
              data-testid={`api-tokens-expiration-option-${option.value}`}
              className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            >
              {t(option.labelKey)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {expiration === "custom" && (
        <div className="flex min-w-0 flex-col gap-1 pt-1">
          <SettingsFieldLabel htmlFor="api-tokens-expiration-days">
            {t("account:expirationDays")}
          </SettingsFieldLabel>
          <Input
            id="api-tokens-expiration-days"
            data-testid="api-tokens-expiration-days"
            type="text"
            inputMode="numeric"
            autoComplete="off"
            value={customDays}
            aria-invalid={customInvalid}
            aria-describedby={feedbackId}
            className="w-full max-w-40"
            onChange={(event) => setCustomDays(event.target.value)}
          />
          {customInvalid ? (
            <SettingsFieldError id={feedbackId} data-testid="api-tokens-expiration-error">
              {t("account:expirationDaysInvalid")}
            </SettingsFieldError>
          ) : (
            <p id={feedbackId} className="text-xs text-muted-foreground">
              {t("account:expirationDaysHelp")}
            </p>
          )}
        </div>
      )}
      {resolved.valid && (
        <p className="text-xs text-muted-foreground" data-testid="api-tokens-expiration-summary">
          {resolved.days === null
            ? t("account:expirationUntilRevoked")
            : t("account:estimatedExpiry", {
                date: formatDateTime(estimatedExpiration(resolved.days)),
              })}
        </p>
      )}
    </div>
  );
}

export function MintTokenFormBody(props: MintTokenFormProps) {
  const { name, setName, tokenType, setTokenType } = props;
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
            onChange={(event) => setName(event.target.value)}
          />
        </div>
        <ExpirationField
          expiration={props.expiration}
          setExpiration={props.setExpiration}
          customDays={props.customDays}
          setCustomDays={props.setCustomDays}
        />
        {external && <ExternalAgentFields {...props} />}
      </div>
    </>
  );
}
