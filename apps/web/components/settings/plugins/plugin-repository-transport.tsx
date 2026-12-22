"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { Switch } from "@kandev/ui/switch";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { useAppStore } from "@/components/state-provider";
import { setPluginAllowInsecureHTTP } from "@/lib/api/domains/plugins-api";
import type { PluginRecord } from "@/lib/types/plugins";

export function PluginRepositoryTransport({ plugin }: { plugin: PluginRecord }) {
  const { t } = useTranslation();
  const upsertPlugin = useAppStore((state) => state.upsertPlugin);
  const [saving, setSaving] = useState(false);
  const [failed, setFailed] = useState(false);
  const [allowInsecureHTTP, setAllowInsecureHTTP] = useState(plugin.allow_insecure_http === true);
  useEffect(() => {
    setAllowInsecureHTTP(plugin.allow_insecure_http === true);
  }, [plugin.allow_insecure_http]);
  useEffect(() => {
    setFailed(false);
  }, [plugin.id]);

  const handleChange = async (checked: boolean) => {
    setSaving(true);
    setFailed(false);
    try {
      const updated = await setPluginAllowInsecureHTTP(plugin.id, checked);
      setAllowInsecureHTTP(updated.allow_insecure_http === true);
      upsertPlugin(updated);
    } catch {
      setFailed(true);
    } finally {
      setSaving(false);
    }
  };

  return (
    <SettingsGroup
      title={t("plugins:repositoryTransportTitle")}
      description={t("plugins:repositoryTransportDescription")}
      data-testid="plugin-repository-transport-card"
      contentClassName="divide-y-0"
    >
      <SettingsRow
        label={<span className="text-sm">{t("plugins:allowInsecureHTTP")}</span>}
        description={t("plugins:allowInsecureHTTPDescription")}
        controlId={`plugin-allow-insecure-http-${plugin.id}`}
        touchTarget="switch"
        className="flex-row items-center gap-4"
        controlWrapperClassName="max-md:w-auto"
        control={
          <Switch
            id={`plugin-allow-insecure-http-${plugin.id}`}
            data-testid="plugin-allow-insecure-http"
            checked={allowInsecureHTTP}
            disabled={saving}
            onCheckedChange={(checked) => void handleChange(checked)}
            className="cursor-pointer"
          />
        }
      />
      <div
        role="note"
        data-testid="plugin-insecure-http-warning"
        className="flex items-start gap-2 pb-3 pt-1 text-sm text-amber-700 dark:text-amber-400"
      >
        <IconAlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
        <p>
          {allowInsecureHTTP
            ? t("plugins:insecureHTTPEnabledWarning")
            : t("plugins:insecureHTTPWarning")}
        </p>
      </div>
      {failed && (
        <p role="alert" className="pb-3 text-sm text-destructive">
          {t("plugins:insecureHTTPUpdateFailed")}
        </p>
      )}
    </SettingsGroup>
  );
}
