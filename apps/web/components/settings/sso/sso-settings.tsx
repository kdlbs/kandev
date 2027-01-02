"use client";

import { SettingsFieldError } from "@/components/settings/settings-error";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconExternalLink, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useSsoSettings } from "@/hooks/domains/auth/use-sso-settings";
import { listSsoBindings, type SsoBinding } from "@/lib/api/domains/auth-api";
import { listUnits, type OrgUnit } from "@/lib/api/domains/org-units-api";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { SettingsGroup } from "@/components/settings/settings-group";
import { SsoCreateDraftForm } from "./sso-create-draft-form";
import { SsoPolicyEditor } from "./sso-policy-editor";

export function SsoSettings() {
  const mode = useAppStore((state) => state.auth.mode);
  const authenticated = useAppStore((state) => state.auth.authenticated);
  const ssoAdmin = useAppStore((state) => state.auth.sso?.admin === true);
  const allowed = mode === "enabled" && authenticated && ssoAdmin;
  return (
    <div className="flex w-full min-w-0 max-w-5xl flex-col gap-4" data-testid="sso-settings-page">
      {allowed ? <SsoSettingsBody /> : <SsoAccessDenied />}
    </div>
  );
}

function SsoAccessDenied() {
  const { t } = useTranslation();
  return (
    <SettingsGroup
      title={t("settings:ssoAccessDeniedTitle")}
      description={t("settings:ssoAccessDeniedDescription")}
    >
      <div data-testid="sso-access-denied" role="alert" className="text-sm">
        <p>{t("settings:ssoAccessDeniedDescription")}</p>
        <Button variant="outline" asChild className="mt-3">
          <a href="/settings">{t("settings:ssoBackToSettings")}</a>
        </Button>
      </div>
    </SettingsGroup>
  );
}

function useSsoPageData() {
  const sso = useSsoSettings();
  const [units, setUnits] = useState<OrgUnit[]>([]);
  const [unitsError, setUnitsError] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [showCreate, setShowCreate] = useState(false);
  const selected = useMemo(() => {
    if (sso.bindings.length === 0) return null;
    return sso.bindings.find((binding) => binding.id === selectedId) ?? sso.bindings[0]!;
  }, [selectedId, sso.bindings]);
  useEffect(() => {
    if (sso.bindings.length > 0 && !sso.bindings.some((binding) => binding.id === selectedId)) {
      setSelectedId(sso.bindings[0]!.id);
    }
  }, [selectedId, sso.bindings]);
  const selectedBindingId = selected?.id ?? "";
  const selectedOrgId = selected?.org_id ?? "";
  useEffect(() => {
    let cancelled = false;
    setUnitsError(false);
    if (!selectedBindingId) {
      setUnits([]);
      return () => {
        cancelled = true;
      };
    }
    listUnits(selectedOrgId || undefined)
      .then((response) => {
        if (!cancelled) {
          setUnits((response.units ?? []).filter((unit) => unit.kind === "standard"));
        }
      })
      .catch(() => {
        if (!cancelled) {
          setUnitsError(true);
          setUnits([]);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [selectedBindingId, selectedOrgId]);
  const scopedUnits = useMemo(() => {
    if (!selected?.org_id) return units;
    return units.filter((unit) => unit.org_id === selected.org_id);
  }, [selected, units]);
  const reloadBinding = useCallback(async (bindingId: string): Promise<SsoBinding | null> => {
    try {
      const response = await listSsoBindings();
      return (response.bindings ?? []).find((binding) => binding.id === bindingId) ?? null;
    } catch {
      return null;
    }
  }, []);
  return {
    sso,
    selected,
    scopedUnits,
    unitsError,
    showCreate,
    setShowCreate,
    setSelectedId,
    reloadBinding,
  };
}

function SsoSettingsBody() {
  const { t } = useTranslation();
  const data = useSsoPageData();
  const { sso } = data;
  return (
    <>
      <SettingsPageHeader
        title={t("settings:navSingleSignOn")}
        description={t("settings:ssoPageDescription")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button asChild variant="ghost" className="w-fit">
              <a
                data-testid="sso-setup-guide"
                href="https://kandev.ai/docs/authentication#single-sign-on"
                target="_blank"
                rel="noopener noreferrer"
              >
                {t("settings:ssoSetupGuide")}
                <IconExternalLink aria-hidden />
              </a>
            </Button>
            {sso.bindings.length > 0 && !data.showCreate && !sso.loadError && (
              <Button
                variant="outline"
                disabled={sso.busy}
                onClick={() => data.setShowCreate(true)}
                data-testid="sso-create-draft-toggle"
              >
                <IconPlus aria-hidden />
                {t("settings:ssoCreateDraft")}
              </Button>
            )}
          </div>
        }
      />
      <SsoSettingsContent data={data} />
    </>
  );
}

function SsoSettingsContent({ data }: { data: ReturnType<typeof useSsoPageData> }) {
  const { t } = useTranslation();
  const { sso } = data;
  if (sso.loading && sso.bindings.length === 0) {
    return (
      <p role="status" className="text-sm text-muted-foreground" data-testid="sso-settings-loading">
        {t("common:loading")}
      </p>
    );
  }
  if (sso.loadError) {
    return (
      <div className="flex flex-col gap-3" data-testid="sso-settings-error">
        <SettingsFieldError role="alert">{t("settings:ssoLoadError")}</SettingsFieldError>
        <Button
          variant="outline"
          className="w-fit cursor-pointer"
          onClick={() => void sso.reload()}
          data-testid="sso-settings-retry"
        >
          {t("settings:ssoRetry")}
        </Button>
      </div>
    );
  }
  return (
    <div className="flex min-w-0 flex-col gap-3" data-testid="sso-settings-body">
      <DraftCreationSection data={data} />
      {data.unitsError && (
        <p className="text-xs text-muted-foreground">{t("settings:ssoUnitsLoadFailed")}</p>
      )}
      {data.selected && (
        <div hidden={data.showCreate}>
          <SsoPolicyEditor
            key={data.selected.id}
            binding={data.selected}
            units={data.scopedUnits}
            busy={sso.busy || sso.linkBusy}
            onSave={sso.savePolicy}
            onReapprove={sso.reapprove}
            onCheckRecovery={sso.checkRecovery}
            loadLinks={sso.loadLinks}
            onRevokeLink={sso.revokeLink}
            onClearGrants={sso.clearLinkGrants}
            onRetire={sso.retireBinding}
            onReloadBinding={data.reloadBinding}
          />
        </div>
      )}
    </div>
  );
}

function BindingTabs({
  bindings,
  selectedId,
  onSelect,
}: {
  bindings: SsoBinding[];
  selectedId: string | null;
  onSelect: (id: string) => void;
}) {
  const { t } = useTranslation();
  if (bindings.length <= 1) return null;
  return (
    <div
      role="tablist"
      aria-label={t("settings:ssoBindings")}
      className="flex min-w-0 flex-wrap gap-1"
    >
      {bindings.map((binding) => (
        <Button
          key={binding.id}
          role="tab"
          aria-selected={selectedId === binding.id}
          variant={selectedId === binding.id ? "secondary" : "ghost"}
          onClick={() => onSelect(binding.id)}
          data-testid={`sso-binding-tab-${binding.id}`}
        >
          {binding.provider_id}
        </Button>
      ))}
    </div>
  );
}

function DraftCreationSection({ data }: { data: ReturnType<typeof useSsoPageData> }) {
  const { t } = useTranslation();
  const { sso } = data;
  const visible = sso.bindings.length === 0 || data.showCreate;
  return (
    <>
      {!visible && (
        <BindingTabs
          bindings={sso.bindings}
          selectedId={data.selected?.id ?? null}
          onSelect={data.setSelectedId}
        />
      )}
      {sso.bindings.length === 0 && (
        <p className="text-sm text-muted-foreground" data-testid="sso-empty-state">
          {t("settings:ssoEmptyState")}
        </p>
      )}
      {visible && (
        <SsoCreateDraftForm
          onCancel={sso.bindings.length ? () => data.setShowCreate(false) : undefined}
          busy={sso.busy}
          onCreate={async (payload) => {
            const result = await sso.createDraft(payload);
            if (result.ok) {
              data.setSelectedId(result.binding.id);
              data.setShowCreate(false);
            }
            return result;
          }}
        />
      )}
    </>
  );
}
