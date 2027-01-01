"use client";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { IconChevronRight } from "@tabler/icons-react";
import type { SSHPreflight, SSHRoute } from "@/lib/types/http-ssh-connections";
import { settingsActionClassName } from "../settings-control";
import { connectionEndpoint } from "./connection-presentation";
import { diagnosticIssue, type SSHHop, type SSHRemedy } from "./diagnostic-presentation";
export type RemedyAction = (remedy: SSHRemedy, hop?: SSHHop) => void;
export function DiagnosticIssues({
  checks,
  route,
  onRemedy,
}: {
  checks: SSHPreflight["checks"];
  route: SSHRoute;
  onRemedy?: RemedyAction;
}) {
  const { t } = useTranslation();
  const issues = checks.map((check) => diagnosticIssue(check.code, check.hop));
  return (
    <div className="w-full space-y-4">
      {(["bastion", "destination", undefined] as const).map((hop) => {
        const group = issues.filter((issue) => issue.hop === hop);
        if (!group.length) return null;
        const target = hop ? route[hop] : undefined;
        return (
          <section key={hop ?? "unknown"} className="overflow-hidden rounded-lg border bg-card">
            {hop && (
              <header className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b bg-muted/30 px-4 py-2.5">
                <h4 className="text-sm font-semibold">{t(`settings:sshManager.${hop}`)}</h4>
                {target?.host && (
                  <span className="min-w-0 text-xs text-muted-foreground [overflow-wrap:anywhere]">
                    {connectionEndpoint(target)}
                  </span>
                )}
              </header>
            )}
            <ul className="divide-y divide-border/60 px-4">
              {group.map((issue, index) => (
                <DiagnosticRow key={`${issue.code}:${index}`} issue={issue} onRemedy={onRemedy} />
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}

const issueTitles = {
  ssh_target_required: "ui.connectionDetails",
  ssh_identity_required: "identity",
  ssh_trust_required: "experience.serverTrust",
  ssh_host_key_changed: "experience.serverTrust",
  ssh_bastion_not_ready: "bastion",
  ssh_authentication_rejected: "experience.sshAccess",
  ssh_agent_unavailable: "ui.agentIdentity",
  ssh_agent_empty: "ui.agentIdentity",
  ssh_key_file_unavailable: "ui.fileIdentity",
  ssh_managed_key_unavailable: "ui.managedIdentity",
} as const;

const remedyLabels = {
  edit: "remedyEdit",
  access: "remedyAccess",
  identity: "remedyIdentity",
  trust: "reviewServer",
};

function DiagnosticRow({
  issue,
  onRemedy,
}: {
  issue: ReturnType<typeof diagnosticIssue>;
  onRemedy?: RemedyAction;
}) {
  const { t } = useTranslation();
  const { remedy } = issue;
  const title = issueTitles[issue.code as keyof typeof issueTitles];
  const message = t(
    issue.code === "ssh_trust_required"
      ? "settings:sshManager.ui.states.untrusted"
      : `settings:sshManager.errors.${issue.code}`,
  );
  return (
    <li className="grid items-start gap-3 py-3 md:grid-cols-[minmax(0,1fr)_auto]">
      <div className="min-w-0 space-y-1">
        <h5 className="text-sm font-semibold">
          {title ? t(`settings:sshManager.${title}`) : message}
        </h5>
        {title && <p className="max-w-prose text-sm text-muted-foreground">{message}</p>}
        {remedy === "trust" && (
          <p className="max-w-prose text-sm text-muted-foreground">
            {t("settings:sshManager.experience.trustRemedyHelp")}
          </p>
        )}
      </div>
      {remedy && onRemedy && (
        <Button
          variant="outline"
          className={settingsActionClassName("max-md:w-full")}
          onClick={() => onRemedy(remedy, issue.hop)}
        >
          {t(`settings:sshManager.experience.${remedyLabels[remedy]}`)}
        </Button>
      )}
      {issue.technicalCode && (
        <details className="group/technical -mt-2 md:col-start-1 text-xs text-muted-foreground">
          <summary className="flex min-h-7 w-fit cursor-pointer list-none items-center gap-1.5 rounded-sm focus-visible:outline-2 focus-visible:outline-ring max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 [&::-webkit-details-marker]:hidden">
            <IconChevronRight
              aria-hidden
              className="size-3.5 shrink-0 rtl:rotate-180 group-open/technical:rotate-90 motion-safe:transition-transform"
            />
            {t("settings:sshManager.experience.technicalDetails")}
          </summary>
          <code className="mt-1 block break-all">{issue.technicalCode}</code>
        </details>
      )}
    </li>
  );
}
