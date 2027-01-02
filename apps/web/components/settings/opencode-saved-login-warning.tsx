import { IconAlertTriangle } from "@tabler/icons-react";
import { Trans, useTranslation } from "react-i18next";

// i18n-exempt: OpenCode environment variable identifiers stay literal.
const OPENCODE_API_KEY_NAME = "OPENCODE_API_KEY";
// i18n-exempt: OpenCode environment variable identifiers stay literal.
const XDG_DATA_HOME_NAME = "XDG_DATA_HOME";

export function OpenCodeSavedLoginWarning({
  agentName,
  overriddenEnvKey,
}: {
  agentName: string;
  overriddenEnvKey: string | undefined;
}) {
  const { t } = useTranslation();
  if (agentName !== "opencode-acp" || overriddenEnvKey !== OPENCODE_API_KEY_NAME) return null;

  return (
    <aside
      role="status"
      data-testid="opencode-saved-login-warning"
      className="flex min-w-0 items-start gap-2 rounded-md border border-amber-500/40 bg-amber-500/5 p-3"
    >
      <IconAlertTriangle
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-amber-700 dark:text-amber-300"
      />
      <div className="min-w-0 space-y-0.5">
        <p className="text-sm font-medium">{t("agents:opencodeSavedLoginWarningTitle")}</p>
        <p className="break-words text-sm text-muted-foreground">
          <Trans
            i18nKey="agents:opencodeSavedLoginWarningDescription"
            values={{ apiKey: OPENCODE_API_KEY_NAME, dataHome: XDG_DATA_HOME_NAME }}
          >
            <code className="text-xs" />
            <code className="text-xs" />
          </Trans>
        </p>
      </div>
    </aside>
  );
}
