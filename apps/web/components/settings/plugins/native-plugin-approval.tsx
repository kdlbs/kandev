"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type { PluginRecord } from "@/lib/types/plugins";

export function NativePluginApproval({
  plugin,
  busy,
  onApprove,
}: {
  plugin: PluginRecord;
  busy: boolean;
  onApprove: (reviewed: PluginRecord) => Promise<void>;
}) {
  const { t } = useTranslation();

  if (!plugin.package_sha256 || !plugin.agent_tool_policy_version) {
    return <p className="text-sm">{t("plugins:nativeReceiptMissing")}</p>;
  }
  return (
    <div className="grid min-w-0 gap-2 rounded-md border p-3">
      <p className="text-sm">{t("plugins:nativeApprovalWarning")}</p>
      <code className="break-all text-xs">
        {t("plugins:nativePackageDigest", { digest: plugin.package_sha256 })}
      </code>
      <div className="flex flex-wrap gap-2">
        <Button disabled={busy} className="max-md:min-h-11" onClick={() => void onApprove(plugin)}>
          {t("plugins:nativeApprovePackage")}
        </Button>
      </div>
    </div>
  );
}
