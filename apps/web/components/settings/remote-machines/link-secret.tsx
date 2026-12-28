"use client";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { CopyValue } from "@/components/copy-value";
import { getRemoteMachineLinkSecret } from "@/lib/api/domains/remote-machines-api";
import { linkSecretErrorKey } from "@/lib/remote-machines/presentation";
import { SettingsErrorText } from "../settings-typography";

/**
 * Requests a link's secret on demand. The secret lives only in the state of
 * the component that calls this, so mount it only while the link is active.
 */
export function useLinkSecret(linkId: string) {
  const [secret, setSecret] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [errorKey, setErrorKey] = useState<string | null>(null);

  const show = async () => {
    setLoading(true);
    setErrorKey(null);
    try {
      setSecret((await getRemoteMachineLinkSecret(linkId)).secret);
    } catch (error) {
      setErrorKey(linkSecretErrorKey(error));
    } finally {
      setLoading(false);
    }
  };
  const toggle = () => (secret === null ? void show() : setSecret(null));
  return { secret, loading, errorKey, toggle };
}

export function LinkSecretValue({
  secret,
  errorKey,
}: {
  secret: string | null;
  errorKey: string | null;
}) {
  const { t } = useTranslation();
  if (errorKey) return <SettingsErrorText>{t(errorKey)}</SettingsErrorText>;
  if (secret === null) return null;
  return (
    <div className="space-y-2 text-sm">
      <p className="font-medium">{t("executors:remoteMachinesSecret")}</p>
      <CopyValue
        value={secret}
        label={t("executors:remoteMachinesCopySecret")}
        testId="remote-machine-link-secret"
      />
    </div>
  );
}
