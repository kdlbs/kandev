import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { PolicyExclusion } from "./mcp-explorer-view-model";

export function McpPolicyBadge({ active, id }: { active: boolean; id: string }) {
  const { t } = useTranslation();
  return (
    <>
      {active && (
        <span
          aria-hidden="true"
          data-testid="mcp-policy-badge"
          className="absolute right-0 bottom-0 rounded-full bg-background max-md:right-1 max-md:bottom-1 [@media(pointer:coarse)]:right-1 [@media(pointer:coarse)]:bottom-1 text-amber-600 dark:text-amber-400 [&_svg]:size-3.5"
        >
          <IconAlertTriangle stroke={2.5} />
        </span>
      )}
      <span className="sr-only" role="status" id={id}>
        {active && t("task:mcpPolicyHint")}
      </span>
    </>
  );
}

export function McpPolicyNotice({ exclusions }: { exclusions: PolicyExclusion[] }) {
  const { t } = useTranslation();
  if (!exclusions.length) return null;

  return (
    <div
      role="note"
      data-testid="mcp-policy-notice"
      className="mb-3 flex max-h-[25dvh] min-w-0 shrink-0 items-start gap-2 overflow-y-auto overscroll-contain rounded-md border border-amber-500/30 bg-amber-500/5 px-3 py-2"
    >
      <IconAlertTriangle
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
      />
      <div className="min-w-0 wrap-anywhere">
        <p className="font-medium">{t("task:mcpPolicyHint")}</p>
        <ul className="text-muted-foreground">
          {exclusions.map(({ name, reason }, index) => (
            <li key={name ?? index}>
              {reason === "executor_transport_policy"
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
