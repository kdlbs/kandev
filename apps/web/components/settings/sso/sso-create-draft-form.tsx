"use client";

import { SettingsFieldError } from "@/components/settings/settings-error";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { SettingsNativeSelect } from "@/components/settings/settings-native-select";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import type { SsoDraftPayload } from "@/lib/api/domains/auth-api";
import { SettingsField, SettingsFieldDescription } from "@/components/settings/settings-typography";
import { splitGroupList } from "./sso-policy-utils";

type Props = {
  busy: boolean;
  onCancel?: () => void;
  onCreate: (payload: SsoDraftPayload) => Promise<{ ok: boolean; error?: unknown }>;
};

type DraftFields = {
  password: string;
  pluginId: string;
  providerId: string;
  issuer: string;
  authorizationEndpoint: string;
  clientId: string;
  groupClaim: string;
  clientSecretRef: string;
  scopeKind: string;
  orgId: string;
  admissionDomains: string;
  admissionGroups: string;
};

const INITIAL: DraftFields = {
  password: "",
  pluginId: "",
  providerId: "",
  issuer: "",
  authorizationEndpoint: "",
  clientId: "",
  groupClaim: "groups",
  clientSecretRef: "",
  scopeKind: "instance",
  orgId: "",
  admissionDomains: "",
  admissionGroups: "",
};

export function SsoCreateDraftForm({ busy, onCreate, onCancel }: Props) {
  const { t } = useTranslation();
  const [fields, setFields] = useState<DraftFields>(INITIAL);
  const [error, setError] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<string | null>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const submit = async () => {
    setError(null);
    setFieldError(null);
    const missing = missingDraftField(fields);
    if (missing) {
      setFieldError(t("settings:ssoDraftRequired"));
      focusFormField(formRef.current, missing);
      return;
    }
    const domains = splitGroupList(fields.admissionDomains);
    const groups = splitGroupList(fields.admissionGroups);
    if (domains.length + groups.length === 0) {
      setFieldError(t("settings:ssoErrorAdmissionRequired"));
      focusFormField(formRef.current, "sso-draft-admission-domains");
      return;
    }
    const result = await onCreate(draftPayload(fields, domains, groups));
    setFields((current) => ({ ...current, password: "" }));
    if (!result.ok) {
      setError(t("settings:ssoActionFailed"));
      return;
    }
    setFields(INITIAL);
  };
  return (
    <form
      ref={formRef}
      data-testid="sso-draft-form"
      className="flex flex-col gap-3 rounded-md border border-border p-4"
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      <div>
        <h3 className="text-sm font-medium">{t("settings:ssoCreateDraft")}</h3>
        <SettingsFieldDescription>
          {t("settings:ssoCreateDraftDescription")}
        </SettingsFieldDescription>
      </div>
      <DraftFieldsGrid
        fields={fields}
        onChange={(key, value) => setFields((current) => ({ ...current, [key]: value }))}
      />
      {fieldError && (
        <SettingsFieldError role="alert" data-testid="sso-draft-error">
          {fieldError}
        </SettingsFieldError>
      )}
      {error && (
        <SettingsFieldError role="alert" data-testid="sso-draft-submit-error">
          {error}
        </SettingsFieldError>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" disabled={busy} data-testid="sso-draft-submit">
          {t("settings:ssoCreateDraft")}
        </Button>
        {onCancel && (
          <Button
            type="button"
            variant="ghost"
            disabled={busy}
            onClick={onCancel}
            data-testid="sso-draft-cancel"
          >
            {t("common:cancel")}
          </Button>
        )}
      </div>
    </form>
  );
}

function missingDraftField(fields: DraftFields): string | null {
  const required: Array<[keyof DraftFields, string]> = [
    ["password", "sso-draft-password"],
    ["pluginId", "sso-draft-plugin-id"],
    ["providerId", "sso-draft-provider-id"],
    ["issuer", "sso-draft-issuer"],
    ["authorizationEndpoint", "sso-draft-endpoint"],
    ["clientId", "sso-draft-client-id"],
    ["groupClaim", "sso-draft-group-claim"],
    ["clientSecretRef", "sso-draft-secret-ref"],
  ];
  return required.find(([key]) => !fields[key].trim())?.[1] ?? null;
}

function focusFormField(form: HTMLFormElement | null, id: string) {
  form?.querySelector<HTMLElement>(`#${id}`)?.focus();
}

function draftPayload(fields: DraftFields, domains: string[], groups: string[]): SsoDraftPayload {
  return {
    password: fields.password,
    plugin_id: fields.pluginId.trim(),
    provider_id: fields.providerId.trim(),
    issuer: fields.issuer.trim(),
    authorization_endpoint: fields.authorizationEndpoint.trim(),
    client_id: fields.clientId.trim(),
    group_claim: fields.groupClaim.trim(),
    client_secret_ref: fields.clientSecretRef.trim(),
    scope_kind: fields.scopeKind,
    org_id: fields.scopeKind === "organization" ? fields.orgId.trim() : "",
    admission_domains: domains,
    admission_groups: groups,
    role_rules: [],
  };
}

function DraftFieldsGrid({
  fields,
  onChange,
}: {
  fields: DraftFields;
  onChange: (key: keyof DraftFields, value: string) => void;
}) {
  const { t } = useTranslation();
  const bind = (key: keyof DraftFields) => (value: string) => onChange(key, value);
  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
      <DraftInput
        id="sso-draft-plugin-id"
        label={t("settings:ssoPluginId")}
        value={fields.pluginId}
        onChange={bind("pluginId")}
      />
      <DraftInput
        id="sso-draft-provider-id"
        label={t("settings:ssoProviderId")}
        value={fields.providerId}
        onChange={bind("providerId")}
      />
      <DraftInput
        id="sso-draft-issuer"
        label={t("settings:ssoIssuer")}
        value={fields.issuer}
        onChange={bind("issuer")}
      />
      <DraftInput
        id="sso-draft-endpoint"
        label={t("settings:ssoAuthorizationEndpoint")}
        value={fields.authorizationEndpoint}
        onChange={bind("authorizationEndpoint")}
      />
      <DraftInput
        id="sso-draft-client-id"
        label={t("settings:ssoClientId")}
        value={fields.clientId}
        onChange={bind("clientId")}
      />
      <DraftInput
        id="sso-draft-group-claim"
        label={t("settings:ssoGroupClaim")}
        value={fields.groupClaim}
        onChange={bind("groupClaim")}
      />
      <DraftInput
        id="sso-draft-secret-ref"
        label={t("settings:ssoSecretRef")}
        value={fields.clientSecretRef}
        onChange={bind("clientSecretRef")}
      />
      <SettingsField
        label={t("settings:ssoScopeKind")}
        labelProps={{ htmlFor: "sso-draft-scope-kind" }}
      >
        <SettingsNativeSelect
          id="sso-draft-scope-kind"
          value={fields.scopeKind}
          onChange={(event) => onChange("scopeKind", event.target.value)}
          data-testid="sso-draft-scope-kind"
        >
          <option value="instance">{t("settings:ssoScopeInstance")}</option>
          <option value="organization">{t("settings:ssoScopeOrganization")}</option>
        </SettingsNativeSelect>
      </SettingsField>
      {fields.scopeKind === "organization" && (
        <DraftInput
          id="sso-draft-org-id"
          label={t("settings:ssoOrgId")}
          value={fields.orgId}
          onChange={bind("orgId")}
        />
      )}
      <DraftInput
        id="sso-draft-admission-domains"
        label={t("settings:ssoAdmissionDomains")}
        value={fields.admissionDomains}
        onChange={bind("admissionDomains")}
        placeholder={t("settings:ssoDomainExample")}
      />
      <DraftInput
        id="sso-draft-admission-groups"
        label={t("settings:ssoAdmissionGroups")}
        value={fields.admissionGroups}
        onChange={bind("admissionGroups")}
        placeholder={t("settings:ssoCommaSeparatedPlaceholder")}
      />
      <DraftInput
        id="sso-draft-password"
        type="password"
        label={t("settings:ssoConfirmPassword")}
        value={fields.password}
        onChange={bind("password")}
      />
    </div>
  );
}

function DraftInput({
  id,
  label,
  value,
  onChange,
  placeholder,
  type = "text",
}: {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  type?: string;
}) {
  return (
    <SettingsField label={label} labelProps={{ htmlFor: id }}>
      <Input
        id={id}
        type={type}
        autoComplete={type === "password" ? "current-password" : "off"}
        value={value}
        placeholder={placeholder}
        onChange={(event) => onChange(event.target.value)}
        data-testid={id}
      />
    </SettingsField>
  );
}
