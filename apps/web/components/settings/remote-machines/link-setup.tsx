"use client";
import { useTranslation } from "react-i18next";
import type { RemoteMachineLinkSetup } from "@/lib/types/http-remote-machines";
import { CopyValue } from "@/components/copy-value";

/** The server-rendered, shell-quoted command that enrolls a machine. */
export function LinkSetupCommand({ setup }: { setup: RemoteMachineLinkSetup }) {
  const { t } = useTranslation();
  return (
    <CopyValue
      value={setup.command}
      label={t("executors:remoteMachinesCopyCommand")}
      testId="remote-machine-link-command"
    />
  );
}

/** Direct helper downloads with their digests and the matching connect command. */
export function LinkSetupDownloads({ setup }: { setup: RemoteMachineLinkSetup }) {
  const { t } = useTranslation();
  if (setup.helpers.length === 0) return null;
  return (
    <details className="rounded-md border border-border p-3 text-sm">
      <summary className="cursor-pointer">
        {t("executors:remoteMachinesDownloads", { count: setup.helpers.length })}
      </summary>
      <ul className="mt-3 space-y-3">
        {setup.helpers.map((helper) => (
          <li key={helper.platform} className="space-y-1">
            <a className="font-medium underline" href={helper.url} download>
              {helper.platform}
            </a>
            <p className="break-all font-mono text-xs text-muted-foreground">
              {t("executors:remoteMachinesDigest", { digest: helper.sha256 })}
            </p>
          </li>
        ))}
      </ul>
      <p className="mt-3 mb-2">{t("executors:remoteMachinesRunHelper")}</p>
      <CopyValue
        value={setup.connect_command}
        label={t("executors:remoteMachinesCopyCommand")}
        testId="remote-machine-connect-command"
      />
    </details>
  );
}
