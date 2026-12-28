"use client";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import type { SSHRoute } from "@/lib/types/http-ssh-connections";
import { currentConnectionTest } from "./connection-presentation";

export function connectionTestDescription(route: SSHRoute, t: TFunction, language?: string) {
  const result = currentConnectionTest(route);
  if (!result) return "";
  const outcome = result.code
    ? t(`settings:sshManager.errors.${result.code}`, {
        defaultValue: t("settings:sshManager.errors.ssh_operation_failed"),
      })
    : t("settings:sshManager.ready");
  return [
    result.hop && t(`settings:sshManager.${result.hop}`),
    outcome,
    new Date(result.at).toLocaleString(language),
  ]
    .filter(Boolean)
    .join(" · ");
}

export function ConnectionTestTime({ route }: { route: SSHRoute }) {
  const { i18n } = useTranslation();
  const result = currentConnectionTest(route);
  if (!result) return null;
  return (
    <time dateTime={result.at} className="block text-xs text-muted-foreground">
      {new Date(result.at).toLocaleString(i18n?.language)}
    </time>
  );
}
