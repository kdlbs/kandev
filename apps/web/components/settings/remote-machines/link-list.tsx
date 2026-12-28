"use client";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "../settings-control";
import { SettingsGroup } from "../settings-group";
import type { RemoteMachineLink } from "@/lib/types/http-remote-machines";
import { LinkSecretValue, useLinkSecret } from "./link-secret";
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
    <div className="space-y-2 p-4" data-testid={`remote-machine-link-${link.id}`}>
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
      {active ? (
        <ActiveLinkDetails link={link} busy={busy} onClose={onClose} />
      ) : (
        <MachineCount count={link.machine_count} />
      )}
    </div>
  );
}

function MachineCount({ count }: { count: number }) {
  const { t } = useTranslation();
  return (
    <span className="text-xs text-muted-foreground">
      {t("executors:remoteMachinesMachineCount", { count })}
    </span>
  );
}

/** Mounted only while the link is active, so a shown secret ends with it. */
function ActiveLinkDetails({
  link,
  busy,
  onClose,
}: {
  link: RemoteMachineLink;
  busy: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const { secret, loading, errorKey, toggle } = useLinkSecret(link.id);
  return (
    <>
      {link.setup && (
        <>
          <LinkSetupCommand setup={link.setup} />
          <LinkSetupDownloads setup={link.setup} />
        </>
      )}
      <LinkSecretValue secret={secret} errorKey={errorKey} />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <MachineCount count={link.machine_count} />
        <div className="flex flex-wrap gap-2 max-md:w-full">
          <Button
            variant="outline"
            disabled={loading}
            aria-busy={loading}
            className={settingsActionClassName("cursor-pointer max-md:w-full")}
            onClick={toggle}
          >
            {t(
              secret === null
                ? "executors:remoteMachinesShowSecret"
                : "executors:remoteMachinesHideSecret",
            )}
          </Button>
          <Button
            variant="outline"
            disabled={busy}
            className={settingsActionClassName("cursor-pointer max-md:w-full")}
            onClick={onClose}
          >
            {t("executors:remoteMachinesCloseLink")}
          </Button>
        </div>
      </div>
    </>
  );
}
