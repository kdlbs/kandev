"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconBuilding, IconPlayerPause, IconPlayerPlay, IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Badge } from "@kandev/ui/badge";
import { Card, CardContent } from "@kandev/ui/card";
import { useOrganizations } from "@/hooks/domains/org/use-organizations";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { Org } from "@/lib/types/org";
import { SettingsGroup } from "@/components/settings/settings-group";
import { CreateOrgCard } from "./create-org-card";
import { DeleteOrgDialog } from "./delete-org-dialog";
import { OrgAdminDialog } from "./org-admin-dialog";

type OrgRowProps = {
  org: Org;
  busy: boolean;
  isCurrentOrg: boolean;
  onSuspend: (id: string) => void;
  onResume: (id: string) => void;
  onDelete: (org: Org) => void;
  onAddAdmin: (org: Org) => void;
};

function OrgIdentity({ org, mobile = false }: { org: Org; mobile?: boolean }) {
  return (
    <>
      <IconBuilding className="text-muted-foreground size-5 shrink-0" aria-hidden />
      <div className="min-w-0 flex-1">
        <p className={mobile ? "break-words font-medium" : "truncate font-medium"}>{org.name}</p>
        <p
          className={
            mobile
              ? "text-muted-foreground break-all font-mono text-xs"
              : "text-muted-foreground truncate font-mono text-xs"
          }
        >
          {org.slug}
        </p>
      </div>
    </>
  );
}

function OrgBadges({ org }: { org: Org }) {
  const { t } = useTranslation();
  const suspended = org.status === "suspended";
  return (
    <>
      {org.is_default ? <Badge variant="outline">{t("orgs:defaultBadge")}</Badge> : null}
      <Badge variant={suspended ? "destructive" : "secondary"}>
        {suspended ? t("orgs:statusSuspended") : t("orgs:statusActive")}
      </Badge>
    </>
  );
}

function OrgActions({
  org,
  busy,
  isCurrentOrg,
  onSuspend,
  onResume,
  onDelete,
  onAddAdmin,
  mobile = false,
}: OrgRowProps & { mobile?: boolean }) {
  const { t } = useTranslation();
  const suspended = org.status === "suspended";
  const cannotSuspend = isCurrentOrg && !suspended;
  const actionClassName = mobile
    ? "min-h-11 w-full cursor-pointer justify-start"
    : "cursor-pointer";

  return (
    <>
      <Button
        variant="ghost"
        size={mobile ? "default" : "sm"}
        className={actionClassName}
        disabled={busy}
        onClick={() => onAddAdmin(org)}
      >
        {t("orgs:addAdmin")}
      </Button>
      <Button
        variant="ghost"
        size={mobile ? "default" : "sm"}
        className={actionClassName}
        disabled={busy || cannotSuspend}
        onClick={() => (suspended ? onResume(org.id) : onSuspend(org.id))}
      >
        {suspended ? (
          <IconPlayerPlay className="size-4" aria-hidden />
        ) : (
          <IconPlayerPause className="size-4" aria-hidden />
        )}
        {suspended ? t("orgs:resume") : t("orgs:suspend")}
      </Button>
      <Button
        variant="ghost"
        size={mobile ? "default" : "icon"}
        className={mobile ? `${actionClassName} text-destructive` : actionClassName}
        disabled={busy || org.is_default || isCurrentOrg}
        aria-label={t("orgs:delete")}
        onClick={() => onDelete(org)}
      >
        <IconTrash className="size-4" aria-hidden />
        {mobile ? t("orgs:delete") : null}
      </Button>
      {isCurrentOrg ? (
        <p
          className="text-muted-foreground w-full text-xs leading-5 break-words"
          data-testid="organization-self-action-reason"
        >
          {t("orgs:selfActionReason")}
        </p>
      ) : null}
    </>
  );
}

function OrgRow(props: OrgRowProps) {
  const { org } = props;
  const { isMobile } = useResponsiveBreakpoint();

  if (isMobile) {
    return (
      <Card data-testid="organization-row">
        <CardContent className="space-y-4 py-4">
          <div className="flex min-w-0 items-start gap-3">
            <OrgIdentity org={org} mobile />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <OrgBadges org={org} />
          </div>
          <div className="grid gap-2">
            <OrgActions {...props} mobile />
          </div>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card data-testid="organization-row">
      <CardContent className="flex flex-wrap items-center gap-3 py-4">
        <OrgIdentity org={org} />
        <OrgBadges org={org} />
        <OrgActions {...props} />
      </CardContent>
    </Card>
  );
}

/**
 * The instance operator's organization list.
 *
 * Operator is an administration tier, not a visibility one: nothing on this
 * page reads any organization's workspaces, tasks or secrets.
 */
export function OrganizationsPage() {
  const { t } = useTranslation();
  const orgs = useOrganizations();
  const [deleting, setDeleting] = useState<Org | null>(null);
  const [adminFor, setAdminFor] = useState<Org | null>(null);

  if (orgs.isOperator === null) return null;
  if (!orgs.isOperator) {
    return (
      <Card>
        <CardContent className="text-muted-foreground py-10 text-center text-sm">
          {t("orgs:operatorOnly")}
        </CardContent>
      </Card>
    );
  }

  return (
    // The route shell already renders the page title and description, so this
    // page starts at its content.
    <div className="space-y-6">
      <SettingsGroup
        title={t("orgs:boundaryTitle")}
        description={t("orgs:boundaryDescription")}
        contentClassName="space-y-4 divide-y-0"
      >
        <CreateOrgCard busy={orgs.busy} onCreate={orgs.create} />

        <div className="grid gap-3">
          {orgs.orgs.map((org) => (
            <OrgRow
              key={org.id}
              org={org}
              busy={orgs.busy}
              isCurrentOrg={orgs.currentOrg?.id === org.id}
              onSuspend={orgs.suspend}
              onResume={orgs.resume}
              onDelete={setDeleting}
              onAddAdmin={setAdminFor}
            />
          ))}
        </div>
      </SettingsGroup>

      <DeleteOrgDialog
        org={deleting}
        busy={orgs.busy}
        onClose={() => setDeleting(null)}
        onConfirm={(org) => orgs.remove(org.id, org.slug, () => setDeleting(null))}
      />
      <OrgAdminDialog
        org={adminFor}
        busy={orgs.busy}
        onClose={() => setAdminFor(null)}
        onCreate={(org, admin) => orgs.addAdmin(org.id, admin, () => setAdminFor(null))}
      />
    </div>
  );
}
