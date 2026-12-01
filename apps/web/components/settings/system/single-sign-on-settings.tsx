import { useState, type FormEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader } from "@kandev/ui/card";
import { Input } from "@kandev/ui/input";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import {
  ssoProviderKey,
  useSsoProviderSettings,
} from "@/hooks/domains/settings/use-sso-provider-settings";
import {
  replaceSsoPins,
  saveSsoProvider,
  type SsoPins,
  type SsoProviderPolicy,
  type SsoRole,
} from "@/lib/api/domains/auth-api";
import type { Org } from "@/lib/types/org";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { confirmSsoProviderLoss } from "@/lib/utils/confirm-sso-provider-loss";
import { LocalLoginSection } from "./local-login-settings";

export function SingleSignOnSettings() {
  const enabled = useAppStore((s) => s.auth.mode === "enabled");
  return (
    <div className="grid min-w-0 gap-4">
      {enabled && <LocalLoginSection />}
      <ProviderSettings />
    </div>
  );
}

function ProviderSettings() {
  const { t } = useTranslation();
  const { result, update, retry } = useSsoProviderSettings(useFeature("multiTenancy"));

  if (!result) return <p role="status">{t("common:loading")}</p>;
  if (result === "error") {
    return (
      <div role="alert" className="space-y-2">
        <p>{t("auth:ssoSettingsLoadFailed")}</p>
        <Button variant="outline" onClick={retry}>
          {t("plugins:retry")}
        </Button>
      </div>
    );
  }
  if (result.providers.length === 0) return <p>{t("auth:ssoSettingsNoProviders")}</p>;
  return (
    <div className="grid min-w-0 gap-4">
      {result.providers.map((policy) => (
        <ProviderCard
          key={`${ssoProviderKey(policy)}:${policy.revision}`}
          organizationTargets={result.organizationTargets}
          policy={policy}
          onSaved={update}
        />
      ))}
    </div>
  );
}

function ProviderCard({
  policy,
  organizationTargets,
  onSaved,
}: {
  policy: SsoProviderPolicy;
  organizationTargets?: Org[];
  onSaved: (policy: SsoProviderPolicy) => void;
}) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState(policy);
  const [domains, setDomains] = useState(policy.allowed_domains?.join(", ") ?? "");
  const [editingPins, setEditingPins] = useState(false);
  const save = usePolicyMutation(onSaved);
  const approved = policy.revision > 0;
  const update = (patch: Partial<SsoProviderPolicy>) =>
    setDraft((value) => ({ ...value, ...patch }));
  const submit = (event: FormEvent) => {
    event.preventDefault();
    void save.run((confirmed) =>
      saveSsoProvider(
        {
          ...draft,
          allowed_domains: domains
            .split(",")
            .map((domain) => domain.trim())
            .filter(Boolean),
        },
        confirmed,
      ),
    );
  };
  return (
    <Card className="min-w-0" aria-label={ssoProviderKey(policy)}>
      <CardHeader>
        <h2 className="font-heading text-sm font-medium">
          {policy.display_name || ssoProviderKey(policy)}
        </h2>
        <p className="break-all font-mono text-sm text-muted-foreground">
          {ssoProviderKey(policy)}
        </p>
      </CardHeader>
      <CardContent className="space-y-4">
        <RedirectURI uri={policy.redirect_uri} />
        <form onSubmit={submit} className="space-y-4">
          <fieldset disabled={save.pending || editingPins} className="grid gap-3">
            <Field label={t("auth:ssoSettingsButtonLabel")}>
              <Input
                value={draft.display_name}
                onChange={(event) => update({ display_name: event.target.value })}
                maxLength={256}
              />
            </Field>
            <PinFields pins={draft} onChange={update} readOnly={approved} />
            <Field label={t("auth:ssoSettingsDomains")}>
              <Input value={domains} onChange={(event) => setDomains(event.target.value)} />
            </Field>
            <RoleFields draft={draft} update={update} />
            <TenantFields draft={draft} update={update} choices={organizationTargets} />
            <Check
              label={t("auth:ssoSettingsEnabled")}
              checked={draft.enabled}
              onChange={(value) => update({ enabled: value })}
            />
            <Check
              label={t("auth:ssoSettingsSyncRole")}
              checked={draft.sync_role}
              onChange={(value) => update({ sync_role: value })}
            />
            <Check
              label={t("auth:ssoSettingsTrustEmail")}
              checked={draft.trust_unverified_email}
              onChange={(value) => update({ trust_unverified_email: value })}
            />
            <Button className="justify-self-start" type="submit">
              {t("common:save")}
            </Button>
          </fieldset>
        </form>
        {save.error && <p role="alert">{save.error}</p>}
        {approved && !editingPins && (
          <Button
            type="button"
            variant="outline"
            disabled={save.pending}
            onClick={() => setEditingPins(true)}
          >
            {t("auth:ssoSettingsReplacePins")}
          </Button>
        )}
        {editingPins && (
          <RepinForm policy={policy} onSaved={onSaved} onCancel={() => setEditingPins(false)} />
        )}
      </CardContent>
    </Card>
  );
}

function RedirectURI({ uri }: { uri: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex flex-wrap items-end gap-2">
      <Field label={t("auth:ssoSettingsRedirectUri")}>
        <output className="block break-all font-mono text-sm">
          {uri || t("settings:notConfigured")}
        </output>
      </Field>
      {uri && (
        <Button
          type="button"
          variant="outline"
          onClick={async () => setCopied(await copyToClipboard(uri))}
        >
          {copied ? t("agents:copied") : t("common:copy")}
        </Button>
      )}
    </div>
  );
}

function TenantFields({
  draft,
  update,
  choices,
}: {
  draft: SsoProviderPolicy;
  update: (patch: Partial<SsoProviderPolicy>) => void;
  choices?: Org[];
}) {
  const { t } = useTranslation();
  const authDisabled = useAppStore((s) => s.auth.mode === "disabled");
  if (choices) {
    return (
      <OrganizationTarget
        choices={choices}
        value={draft.org_id}
        onChange={(orgID) => update({ org_id: orgID, setup_default_org: false })}
      />
    );
  }
  if (!authDisabled && !draft.setup_default_org) return null;
  return (
    <Check
      label={t("auth:ssoSettingsSetupDefaultOrg")}
      checked={draft.setup_default_org}
      onChange={(value) => update({ setup_default_org: value })}
    />
  );
}

function OrganizationTarget({
  choices,
  value,
  onChange,
}: {
  choices: Org[];
  value: string;
  onChange: (id: string) => void;
}) {
  const { t } = useTranslation();
  const unavailable = value && !choices.some((org) => org.id === value);
  return (
    <Field label={t("orgs:navOrganizations")}>
      <select
        required
        className="h-9 w-full rounded-md border bg-background px-2"
        value={value}
        onChange={(event) => onChange(event.target.value)}
      >
        <option value="">{t("settings:notConfigured")}</option>
        {unavailable && (
          <option value={value} disabled>
            {value}
          </option>
        )}
        {choices.map((org) => (
          <option key={org.id} value={org.id}>
            {org.name}
          </option>
        ))}
      </select>
    </Field>
  );
}

function usePolicyMutation(onSaved: (value: SsoProviderPolicy) => void) {
  const { t } = useTranslation();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function run(mutate: (confirmed?: true) => Promise<SsoProviderPolicy>) {
    setPending(true);
    setError(null);
    try {
      const saved = await confirmSsoProviderLoss(mutate);
      if (saved) onSaved(saved);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : t("auth:ssoSettingsSaveFailed"));
    } finally {
      setPending(false);
    }
  }
  return { pending, error, run };
}

function RepinForm({
  policy,
  onSaved,
  onCancel,
}: {
  policy: SsoProviderPolicy;
  onSaved: (policy: SsoProviderPolicy) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [pins, setPins] = useState<SsoPins>({
    issuer: policy.issuer,
    authorization_endpoint: policy.authorization_endpoint,
  });
  const [confirmed, setConfirmed] = useState(false);
  const save = usePolicyMutation(onSaved);
  const changed =
    pins.issuer !== policy.issuer || pins.authorization_endpoint !== policy.authorization_endpoint;
  return (
    <form
      className="grid gap-3 rounded-md border p-3"
      onSubmit={(event) => {
        event.preventDefault();
        if (confirmed && changed && !save.pending)
          void save.run(() => replaceSsoPins(policy, pins));
      }}
    >
      <PinFields pins={pins} onChange={(patch) => setPins((value) => ({ ...value, ...patch }))} />
      <p className="text-sm text-muted-foreground">{t("auth:providerLossWarning")}</p>
      <Check
        label={t("auth:ssoSettingsConfirmRemoval")}
        checked={confirmed}
        onChange={setConfirmed}
      />
      {save.error && <p role="alert">{save.error}</p>}
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          variant="destructive"
          disabled={!confirmed || !changed || save.pending}
        >
          {t("auth:ssoSettingsReplacePins")}
        </Button>
        <Button type="button" variant="outline" disabled={save.pending} onClick={onCancel}>
          {t("common:cancel")}
        </Button>
      </div>
    </form>
  );
}

function PinFields({
  pins,
  onChange,
  readOnly = false,
}: {
  pins: SsoPins;
  onChange: (patch: Partial<SsoPins>) => void;
  readOnly?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid min-w-0 gap-3 sm:grid-cols-2">
      <Field label={t("auth:ssoSettingsIssuer")}>
        <Input
          type="url"
          required
          value={pins.issuer}
          readOnly={readOnly}
          onChange={(event) => onChange({ issuer: event.target.value })}
        />
      </Field>
      <Field label={t("auth:ssoSettingsEndpoint")}>
        <Input
          type="url"
          required
          value={pins.authorization_endpoint}
          readOnly={readOnly}
          onChange={(event) => onChange({ authorization_endpoint: event.target.value })}
        />
      </Field>
    </div>
  );
}

function RoleFields({
  draft,
  update,
}: {
  draft: SsoProviderPolicy;
  update: (patch: Partial<SsoProviderPolicy>) => void;
}) {
  const { t } = useTranslation();
  const rules = draft.role_rules ?? [];
  return (
    <div className="grid min-w-0 gap-3">
      <Field label={t("auth:ssoSettingsDefaultRole")}>
        <select
          className="h-9 w-full rounded-md border bg-background px-2"
          value={draft.default_role}
          onChange={(event) =>
            update({ default_role: event.target.value as SsoProviderPolicy["default_role"] })
          }
        >
          <option value="member">{t("auth:ssoSettingsMember")}</option>
          <option value="guest">{t("auth:ssoSettingsGuest")}</option>
          <option value="deny">{t("auth:ssoSettingsDeny")}</option>
        </select>
      </Field>
      {rules.map((rule, index) => (
        <div key={index} className="grid min-w-0 gap-2 sm:grid-cols-[1fr_auto_auto] sm:items-end">
          <Field label={t("auth:ssoSettingsGroup")}>
            <Input
              required
              value={rule.group}
              onChange={(event) =>
                update({
                  role_rules: rules.map((item, i) =>
                    i === index ? { ...item, group: event.target.value } : item,
                  ),
                })
              }
            />
          </Field>
          <Field label={t("auth:ssoSettingsRole")}>
            <select
              className="h-9 w-full rounded-md border bg-background px-2"
              value={rule.role}
              onChange={(event) =>
                update({
                  role_rules: rules.map((item, i) =>
                    i === index ? { ...item, role: event.target.value as SsoRole } : item,
                  ),
                })
              }
            >
              <option value="admin">{t("auth:ssoSettingsAdmin")}</option>
              <option value="member">{t("auth:ssoSettingsMember")}</option>
              <option value="guest">{t("auth:ssoSettingsGuest")}</option>
            </select>
          </Field>
          <Button
            type="button"
            variant="ghost"
            onClick={() => update({ role_rules: rules.filter((_, i) => i !== index) })}
          >
            {t("settings:remove")}
          </Button>
        </div>
      ))}
      {rules.some((rule) => rule.role === "admin") && (
        <p role="alert" className="text-sm text-destructive">
          {t("auth:ssoSettingsAdminWarning")}
        </p>
      )}
      <Button
        type="button"
        variant="outline"
        className="justify-self-start"
        onClick={() => update({ role_rules: [...rules, { group: "", role: "member" }] })}
      >
        {t("auth:ssoSettingsAddRule")}
      </Button>
    </div>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="grid min-w-0 gap-1 text-sm font-medium">
      {label}
      {children}
    </label>
  );
}

function Check({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (value: boolean) => void;
}) {
  return (
    <label className="flex min-h-9 items-center gap-2 text-sm">
      <input
        type="checkbox"
        checked={checked}
        onChange={(event) => onChange(event.target.checked)}
      />
      {label}
    </label>
  );
}
