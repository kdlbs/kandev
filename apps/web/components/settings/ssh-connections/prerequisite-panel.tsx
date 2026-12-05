"use client";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronRight } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import type { SSHRoute, SSHPreflight } from "@/lib/types/http-ssh-connections";
import type { SSHManager } from "@/hooks/domains/settings/use-ssh-connections";
import { cn } from "@/lib/utils";
import { settingsActionClassName } from "../settings-control";
import { AccessStatus, SSH_REVEAL_CLASS } from "./access-primitives";
import { DiagnosticIssues, type RemedyAction } from "./diagnostic-issues";
const setupHeadingId = "ssh-setup-checks-heading";

export function focusSetupChecks() {
  const heading = document.getElementById(setupHeadingId);
  const details = heading?.closest("details");
  if (details) details.open = true;
  heading?.focus();
}

export function PrerequisitePanel({
  route,
  manager,
  onRemedy,
  focusOnOpen,
}: {
  route: SSHRoute;
  manager: SSHManager;
  onRemedy?: RemedyAction;
  focusOnOpen?: boolean;
}) {
  const { t } = useTranslation();
  const [report, setReport] = useState<{
    stamp: string;
    state: "pending" | "failed" | "done";
    result?: SSHPreflight;
  }>();
  const active = useRef(true);
  const currentStamp = useRef(route.stamp);
  currentStamp.current = route.stamp;
  const pending = useRef(false);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
    };
  }, []);
  useEffect(() => {
    if (focusOnOpen) focusSetupChecks();
  }, [focusOnOpen]);
  const check = async () => {
    if (pending.current || manager.busy) return;
    pending.current = true;
    const stamp = route.stamp;
    setReport({ stamp, state: "pending" });
    try {
      const result = await manager.preflight(route);
      if (result.stamp !== stamp) throw new Error("Setup check route changed");
      if (active.current && currentStamp.current === stamp) {
        setReport({ stamp, state: "done", result });
      }
    } catch {
      if (active.current && currentStamp.current === stamp) setReport({ stamp, state: "failed" });
    } finally {
      pending.current = false;
    }
  };
  const current = report?.stamp === route.stamp ? report : undefined;
  return (
    <details className="group/local-checks">
      <LocalChecksSummary />
      <div className="space-y-3 pb-2">
        <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
          <p className="max-w-prose text-sm text-muted-foreground">
            {t("settings:sshManager.experience.setupScope")}
          </p>
          <Button
            variant="outline"
            className={settingsActionClassName("max-md:w-full aria-disabled:opacity-50")}
            aria-disabled={manager.busy || current?.state === "pending"}
            onClick={() => void check()}
          >
            {t("settings:sshManager.preflight")}
          </Button>
        </div>
        {current?.state === "pending" && (
          <AccessStatus pending title={t("settings:sshManager.experience.pending.preflight")} />
        )}
        {current?.state === "failed" && (
          <AccessStatus tone="error" title={t("settings:sshManager.experience.failed.preflight")}>
            {t("settings:sshManager.errors.ssh_operation_failed")}
          </AccessStatus>
        )}
        {current?.result && (
          <div className={cn("space-y-4", SSH_REVEAL_CLASS)}>
            <AccessStatus
              tone={current.result.checks.length ? "warning" : "neutral"}
              title={
                current.result.checks.length
                  ? t("settings:sshManager.experience.issueCount", {
                      count: current.result.checks.length,
                    })
                  : t("settings:sshManager.experience.noSetupIssues")
              }
            />
            {current.result.checks.length > 0 && (
              <DiagnosticIssues checks={current.result.checks} route={route} onRemedy={onRemedy} />
            )}
          </div>
        )}
      </div>
    </details>
  );
}

function LocalChecksSummary() {
  const { t } = useTranslation();
  return (
    <summary
      id={setupHeadingId}
      className="flex min-h-11 cursor-pointer list-none items-center gap-2 text-sm font-medium [&::-webkit-details-marker]:hidden"
    >
      <IconChevronRight
        aria-hidden
        className="size-4 shrink-0 rtl:rotate-180 group-open/local-checks:rotate-90 motion-safe:transition-transform"
      />
      {t("settings:sshManager.experience.localChecks")}
    </summary>
  );
}
