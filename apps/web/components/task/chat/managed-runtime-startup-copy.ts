import type { useTranslation } from "react-i18next";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";

export type ManagedRuntimeStartupMetadata = {
  startup_reason?: string;
  startup_attempts?: number;
  startup_npm_code?: string;
};

type Translate = ReturnType<typeof useTranslation>["t"];
const NPM_TITLE_KEY = "chat:managedRuntimeNpmTitle";

export function managedRuntimeStartupCopy(
  metadata: ManagedRuntimeStartupMetadata | undefined,
  t: Translate,
) {
  const attempts = Number.isInteger(metadata?.startup_attempts)
    ? Math.max(0, metadata?.startup_attempts ?? 0)
    : 0;
  // i18n-exempt: these are stable backend reason codes, not user-facing copy.
  switch (metadata?.startup_reason) {
    case "npm_transient":
      if (attempts > 1)
        return {
          title: t(NPM_TITLE_KEY),
          summary: t("chat:managedRuntimeStartupTransientBody", { attempts }),
        };
      break;
    case "early_exit":
      if (attempts > 1)
        return {
          title: t("chat:managedRuntimeStartupEarlyExitTitle"),
          summary: t("chat:managedRuntimeStartupEarlyExitBody", { attempts }),
        };
      break;
    case "cleanup_failed":
      return {
        title: t("chat:managedRuntimeStartupCleanupTitle"),
        summary: t("chat:managedRuntimeStartupCleanupBody"),
      };
    case "permanent_npm_error":
      return {
        title: t(NPM_TITLE_KEY),
        summary: t("chat:managedRuntimeStartupPermanentBody"),
      };
  }

  return {
    title: t("chat:managedRuntimeStartupTitle"),
    summary:
      attempts > 1
        ? t("chat:managedRuntimeStartupRetryBody", { attempts })
        : t("chat:managedRuntimeStartupFirstAttemptBody"),
  };
}

/** One short reason for the compact recovery notice; longer guidance stays in details. */
export function managedRuntimeNoticeStartupCopy(
  metadata: ManagedRuntimeStartupMetadata | undefined,
  t: Translate,
) {
  const attempts = Number.isInteger(metadata?.startup_attempts)
    ? Math.max(0, metadata?.startup_attempts ?? 0)
    : 0;
  // i18n-exempt: these are stable backend reason codes, not user-facing copy.
  switch (metadata?.startup_reason) {
    case "npm_transient":
      if (attempts > 1)
        return {
          title: t(NPM_TITLE_KEY),
          summary: t("chat:managedRuntimeStartupTransientBody", { attempts }),
        };
      break;
    case "early_exit":
      if (attempts > 1)
        return {
          title: t("chat:managedRuntimeStartupEarlyExitTitle"),
          summary: t("chat:managedRuntimeStartupEarlyExitShortBody", { attempts }),
        };
      break;
    case "cleanup_failed":
      return {
        title: t("chat:managedRuntimeStartupCleanupTitle"),
        summary: t("chat:managedRuntimeStartupCleanupShortBody"),
      };
    case "permanent_npm_error":
      return {
        title: t(NPM_TITLE_KEY),
        summary: t("chat:managedRuntimeStartupPermanentShortBody"),
      };
  }
  return {
    title: t("chat:managedRuntimeStartupTitle"),
    summary:
      attempts > 1
        ? t("chat:managedRuntimeStartupRetryShortBody", { attempts })
        : t("chat:managedRuntimeStartupFirstAttemptShortBody"),
  };
}

export function managedRuntimeNoticeCopy(
  model: ActiveSessionRecovery,
  t: Translate,
): { title: string; summary: string; showSummary: boolean } | null {
  switch (model.kind) {
    case "managed_runtime_npm_resolution":
      return {
        title: t(NPM_TITLE_KEY),
        summary: t("chat:managedRuntimeNpmBody"),
        showSummary: true,
      };
    case "managed_runtime_npm_policy":
      return {
        title: t("chat:managedRuntimeNpmPolicyTitle"),
        summary: t("chat:managedRuntimeNpmPolicyReason"),
        showSummary: true,
      };
    case "managed_runtime_startup":
      return {
        ...managedRuntimeNoticeStartupCopy(
          {
            startup_reason: model.metadata?.startup_reason ?? model.error?.startupReason,
            startup_attempts: model.metadata?.startup_attempts ?? model.error?.startupAttempts,
            startup_npm_code: model.metadata?.startup_npm_code ?? model.error?.startupNpmCode,
          },
          t,
        ),
        showSummary: true,
      };
    default:
      return null;
  }
}
