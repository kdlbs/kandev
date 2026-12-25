import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { MCPAttachmentHistory } from "@/lib/state/slices/session-runtime/types";
import { mcpPolicyExclusions } from "./mcp-explorer-view-model";

export function McpPolicyNotice({ history }: { history?: MCPAttachmentHistory }) {
  const { t } = useTranslation();
  const exclusions = mcpPolicyExclusions(history);
  if (!exclusions.length) return null;

  return (
    <div
      role="note"
      data-testid="mcp-policy-notice"
      className="flex min-w-0 items-start gap-2 px-3 py-2 text-xs"
    >
      <IconAlertTriangle
        aria-hidden="true"
        className="size-4 shrink-0 text-amber-600 dark:text-amber-400"
      />
      <div className="min-w-0 wrap-anywhere">
        <p className="font-medium">{t("task:mcpPolicyHint")}</p>
        <ul className="max-h-[20dvh] overflow-y-auto overscroll-contain text-muted-foreground">
          {exclusions.map(({ name, reason }, index) => (
            <li key={name ?? index}>
              {reason === "transport_policy"
                ? t("task:mcpBlockedTransport")
                : t("task:mcpBlockedName")}
              {" · "}
              <bdi className="font-medium text-foreground">
                {name ?? t("task:mcpStatusUnknown")}
              </bdi>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
