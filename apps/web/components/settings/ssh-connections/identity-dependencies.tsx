"use client";

import { useTranslation } from "react-i18next";
import { IconChevronRight, IconCpu, IconServer, IconTerminal2 } from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import { useSearchParams } from "@/lib/routing/client-router";
import { linkToTask } from "@/lib/links";
import { sshConnectionSettingsPath } from "@/lib/settings/ssh-connection-settings-routes";
import type { SSHIdentityDependency } from "@/lib/types/http-ssh-connections";
import { SettingsGroup } from "../settings-group";

const icons = { connection: IconServer, executor: IconCpu, runtime: IconTerminal2 };

function dependencyLink(dependency: SSHIdentityDependency, query: URLSearchParams) {
  if (dependency.kind === "connection")
    return sshConnectionSettingsPath(query, { tab: "connections", id: dependency.id, new: null });
  if (dependency.kind === "executor" && dependency.label)
    return `/settings/executors/ssh/${encodeURIComponent(dependency.id)}`;
  if (dependency.kind === "runtime" && dependency.task_id)
    return linkToTask(dependency.task_id, { sessionId: dependency.id });
  return null;
}

export function IdentityDependencies({ dependencies }: { dependencies: SSHIdentityDependency[] }) {
  const { t } = useTranslation();
  const query = useSearchParams();
  if (!dependencies.length) return null;
  return (
    <SettingsGroup
      title={t("settings:sshManager.dependencies.title")}
      description={t("settings:sshManager.dependencies.help")}
      aria-label={t("settings:sshManager.dependencies.title")}
    >
      <ul className="divide-y divide-border/70">
        {dependencies.map((dependency) => {
          const label = t(`settings:sshManager.dependencies.${dependency.kind}`, {
            name: dependency.label || t("settings:sshManager.recordUnavailable"),
          });
          const href = dependencyLink(dependency, new URLSearchParams(query.toString()));
          const Icon = icons[dependency.kind];
          const content = (
            <>
              <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{label}</span>
            </>
          );
          return (
            <li key={`${dependency.kind}:${dependency.id}`}>
              {href ? (
                <Link
                  href={href}
                  className="-mx-2 flex min-h-11 items-center gap-3 rounded-md px-2 py-2 text-sm hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring"
                >
                  {content}
                  <IconChevronRight
                    className="size-4 shrink-0 text-muted-foreground rtl:rotate-180"
                    aria-hidden
                  />
                </Link>
              ) : (
                <div className="flex min-h-11 items-center gap-3 py-2 text-sm text-muted-foreground">
                  {content}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </SettingsGroup>
  );
}
