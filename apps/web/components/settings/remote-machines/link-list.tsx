"use client";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "../settings-control";
import { SettingsGroup } from "../settings-group";
import type { RemoteMachineLink } from "@/lib/types/http-remote-machines";
import { LinkSetupCommand, LinkSetupDownloads } from "./link-setup";

type LinkListProps = {
  links: readonly RemoteMachineLink[];
  workspaceNames: Record<string, string>;
  busyId: string | null;
  onClose: (link: RemoteMachineLink) => void;
};

export function RemoteMachineLinkList({ links, workspaceNames, busyId, onClose }: LinkListProps) {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("executors:remoteMachinesLinks")} contentClassName="divide-y">
      {links.length === 0 && (
        <p className="p-4 text-sm text-muted-foreground">{t("executors:remoteMachinesNoLinks")}</p>
      )}
      {links.map((link) => (
        <LinkRow
          key={link.id}
          link={link}
          workspaceName={workspaceNames[link.workspace_id] ?? link.workspace_id}
          busy={busyId === link.id}
          onClose={() => onClose(link)}
        />
      ))}
    </SettingsGroup>
  );
}

function LinkRow({
  link,
  workspaceName,
  busy,
  onClose,
}: {
  link: RemoteMachineLink;
  workspaceName: string;
  busy: boolean;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const active = link.state === "active";
  const expires = new Date(link.expires_at).toLocaleString(i18n.language);
  return (
    <div className="space-y-2 p-4" data-testid={`remote-machine-link-${link.code}`}>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
        <span className="font-medium">{link.label}</span>
        <span className="text-muted-foreground">
          {t("executors:remoteMachinesLinkWorkspace", { name: workspaceName })}
        </span>
        {active && (
          <span className="text-muted-foreground">
            {t("executors:remoteMachinesLinkExpires", { time: expires })}
          </span>
        )}
        <Badge variant={active ? "default" : "outline"} data-testid="remote-machine-link-state">
          {t(`executors:remoteMachinesLinkState_${link.state}`)}
        </Badge>
      </div>
      {active && link.setup && (
        <>
          <LinkSetupCommand setup={link.setup} />
          <LinkSetupDownloads setup={link.setup} />
        </>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs text-muted-foreground">
          {t("executors:remoteMachinesMachineCount", { count: link.machine_count })}
        </span>
        {active && (
          <Button
            variant="outline"
            disabled={busy}
            className={settingsActionClassName("cursor-pointer max-md:w-full")}
            onClick={onClose}
          >
            {t("executors:remoteMachinesCloseLink")}
          </Button>
        )}
      </div>
    </div>
  );
}
