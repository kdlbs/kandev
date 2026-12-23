"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { Combobox } from "@/components/combobox";
import { useAssignablePeople } from "@/hooks/domains/users/use-assignable-people";
import {
  listUnitMembers,
  type OrgUnit,
  type UnitMember,
  type UnitMemberAccess,
  type UnitManagedMembership,
} from "@/lib/api/domains/org-units-api";
import { ASSIGNABLE_WORKSPACE_ROLES } from "@/lib/types/team-access";
import { formatDateTime } from "@/lib/i18n/formats";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import {
  SettingsErrorText,
  SettingsFieldDescription,
} from "@/components/settings/settings-typography";

type Props = {
  unit: OrgUnit | null;
  busy: boolean;
  onClose: () => void;
  onAdd: (unitId: string, userId: string, role: string) => Promise<boolean>;
  onRemove: (unitId: string, userId: string) => Promise<boolean>;
};

const MANAGED_STATUS_KEYS: Record<string, string> = {
  active: "settings:ssoMemberStatusActive",
  expired: "settings:ssoMemberStatusExpired",
  revoked: "settings:ssoMemberStatusRevoked",
};

function accessFromMembers(members: UnitMember[]): UnitMemberAccess[] {
  return members.map((member) => ({
    user_id: member.user_id,
    manual: { role: member.role, added_by: member.added_by, created_at: member.created_at ?? "" },
    managed: [],
    effective_role: member.role,
    effective_source: "manual",
  }));
}

function latestManagedDeadline(rows: UnitMemberAccess[]): number | null {
  let earliest: number | null = null;
  for (const row of rows) {
    for (const managed of row.managed) {
      if (managed.status !== "active" || !managed.valid_until) continue;
      const time = Date.parse(managed.valid_until);
      if (Number.isNaN(time)) continue;
      if (earliest === null || time < earliest) earliest = time;
    }
  }
  return earliest;
}

function useUnitMemberAccess(unit: OrgUnit | null, busy: boolean) {
  const { t } = useTranslation();
  const [members, setMembers] = useState<UnitMember[]>([]);
  const [access, setAccess] = useState<UnitMemberAccess[]>([]);
  const [error, setError] = useState<string | null>(null);
  const generationRef = useRef(0);
  const reload = useCallback(async () => {
    if (!unit) return;
    const generation = ++generationRef.current;
    try {
      const res = await listUnitMembers(unit.id);
      if (generation !== generationRef.current) return;
      const nextMembers = res.members ?? [];
      setMembers(nextMembers);
      setAccess(res.member_access?.length ? res.member_access : accessFromMembers(nextMembers));
      setError(null);
    } catch {
      if (generation !== generationRef.current) return;
      setError(t("settings:ssoMembersLoadFailed"));
      setMembers([]);
      setAccess([]);
    }
  }, [t, unit]);
  useEffect(() => {
    void reload();
    const onFocus = () => void reload();
    const onVisible = () => {
      if (document.visibilityState === "visible") void reload();
    };
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [reload, busy]);
  const deadline = useMemo(() => latestManagedDeadline(access), [access]);
  useEffect(() => {
    if (deadline === null) return;
    const delay = Math.max(0, Math.min(deadline - Date.now() + 50, 2_147_000_000));
    const timer = window.setTimeout(() => void reload(), delay);
    return () => window.clearTimeout(timer);
  }, [deadline, reload]);
  return { members, access, error, reload };
}

export function UnitMembersDialog({ unit, busy, onClose, onAdd, onRemove }: Props) {
  const { t } = useTranslation();
  const { members, access, error, reload } = useUnitMemberAccess(unit, busy);
  const { people, nameFor } = useAssignablePeople(undefined, { enabled: Boolean(unit) });
  const [userId, setUserId] = useState("");
  const [role, setRole] = useState<string>("collaborator");
  if (!unit) return null;
  const rows = access.length ? access : accessFromMembers(members);
  const roleLabels: Record<string, string> = {
    owner: t("workspaces:teamAccess.roleOwner"),
    maintainer: t("workspaces:teamAccess.roleMaintainer"),
    collaborator: t("workspaces:teamAccess.roleCollaborator"),
    viewer: t("workspaces:teamAccess.roleViewer"),
  };
  const roleLabel = (value: string) => roleLabels[value] ?? value;
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent data-testid="unit-members-dialog" className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("settings:unitMembersTitle", { unit: unit.name })}</DialogTitle>
          <DialogDescription>{t("settings:unitMembersDescription")}</DialogDescription>
        </DialogHeader>
        {error && <SettingsErrorText role="alert">{error}</SettingsErrorText>}
        <div className="flex flex-col gap-2">
          {rows.length === 0 && (
            <p className="text-muted-foreground text-sm">{t("settings:unitNoMembers")}</p>
          )}
          {rows.map((row) => (
            <UnitMemberRow
              key={row.user_id}
              unit={unit}
              row={row}
              busy={busy}
              roleLabel={roleLabel}
              nameFor={nameFor}
              onAdd={onAdd}
              onRemove={onRemove}
              reload={reload}
            />
          ))}
        </div>
        <SettingsFieldDescription>{t("settings:ssoManagedReadOnlyHelp")}</SettingsFieldDescription>
        <AddMemberControls
          unit={unit}
          busy={busy}
          userId={userId}
          role={role}
          setUserId={setUserId}
          setRole={setRole}
          roleLabel={roleLabel}
          people={people}
          onAdd={onAdd}
          reload={reload}
        />
      </DialogContent>
    </Dialog>
  );
}

function UnitMemberRow({
  unit,
  row,
  busy,
  roleLabel,
  nameFor,
  onAdd,
  onRemove,
  reload,
}: {
  unit: OrgUnit;
  row: UnitMemberAccess;
  busy: boolean;
  roleLabel: (value: string) => string;
  nameFor: (userId: string) => string;
  onAdd: Props["onAdd"];
  onRemove: Props["onRemove"];
  reload: () => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <div data-testid="unit-member-row" className="flex flex-col gap-2 rounded-md border px-3 py-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="min-w-0 break-all text-sm font-medium">{nameFor(row.user_id)}</span>
        <span data-testid="unit-member-effective" className="text-xs text-muted-foreground">
          {t("settings:ssoEffectiveRole")}:{" "}
          {row.effective_role ? roleLabel(row.effective_role) : t("settings:ssoNoRole")}
        </span>
      </div>
      {row.manual && (
        <div data-testid="unit-member-manual" className="flex flex-wrap items-center gap-2 text-xs">
          <span className="text-muted-foreground">{t("settings:ssoManualSource")}</span>
          <select
            aria-label={t("settings:ssoManualRoleFor", { account: nameFor(row.user_id) })}
            data-testid="unit-member-manual-role"
            className="min-h-11 rounded-md border border-input bg-background px-2 text-sm"
            value={row.manual.role}
            disabled={busy}
            onChange={(event) => {
              void onAdd(unit.id, row.user_id, event.target.value).then((ok) => {
                if (ok) void reload();
              });
            }}
          >
            {ASSIGNABLE_WORKSPACE_ROLES.map((value) => (
              <option key={value} value={value}>
                {roleLabel(value)}
              </option>
            ))}
          </select>
          <Button
            size="icon"
            variant="ghost"
            className="size-11 cursor-pointer"
            disabled={busy}
            aria-label={t("settings:unitRemoveMember")}
            data-testid="unit-member-manual-remove"
            onClick={() => {
              void onRemove(unit.id, row.user_id).then((ok) => {
                if (ok) void reload();
              });
            }}
          >
            <IconTrash className="size-4" />
          </Button>
        </div>
      )}
      {row.managed.map((managed) => (
        <ManagedMembershipTag
          key={`${managed.binding_id}-${managed.link_id}-${managed.rule_id}`}
          managed={managed}
          roleLabel={roleLabel}
        />
      ))}
    </div>
  );
}

function ManagedMembershipTag({
  managed,
  roleLabel,
}: {
  managed: UnitManagedMembership;
  roleLabel: (value: string) => string;
}) {
  const { t } = useTranslation();
  const format = (value: string) =>
    formatDateTime(value, { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" });
  return (
    <div
      data-testid="unit-member-managed"
      className="flex flex-wrap items-center gap-2 rounded bg-muted/40 px-2 py-1.5 text-xs"
    >
      <span className="font-medium">{managed.provider_id}</span>
      <span>{roleLabel(managed.role)}</span>
      <span className="text-muted-foreground">
        {t(MANAGED_STATUS_KEYS[managed.status] ?? "settings:ssoMemberStatusRevoked")}
      </span>
      {managed.valid_until && (
        <span className="text-muted-foreground">
          {managed.status === "expired" ? t("settings:ssoExpiredAt") : t("settings:ssoEndsAt")}{" "}
          <time dateTime={managed.valid_until}>{format(managed.valid_until)}</time>
        </span>
      )}
      {managed.verified_at && (
        <span className="text-muted-foreground">
          {t("settings:ssoLastSignIn")}{" "}
          <time dateTime={managed.verified_at}>{format(managed.verified_at)}</time>
        </span>
      )}
    </div>
  );
}

function AddMemberControls({
  unit,
  busy,
  userId,
  role,
  setUserId,
  setRole,
  roleLabel,
  people,
  onAdd,
  reload,
}: {
  unit: OrgUnit;
  busy: boolean;
  userId: string;
  role: string;
  setUserId: (value: string) => void;
  setRole: (value: string) => void;
  roleLabel: (value: string) => string;
  people: Array<{ id: string; name: string }>;
  onAdd: Props["onAdd"];
  reload: () => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 sm:grid-cols-[minmax(0,1fr)_10rem_auto]">
      <Combobox
        options={people.map((p) => ({ value: p.id, label: p.name }))}
        value={userId}
        onValueChange={setUserId}
        placeholder={t("settings:unitPickPerson")}
        searchPlaceholder={t("task:searchPeople")}
        emptyMessage={t("task:noPeopleFound")}
        triggerClassName={settingsControlClassName("col-span-2 min-w-0 sm:col-span-1")}
        testId="unit-member-picker"
      />
      <Combobox
        options={ASSIGNABLE_WORKSPACE_ROLES.map((value) => ({ value, label: roleLabel(value) }))}
        value={role}
        onValueChange={setRole}
        showSearch={false}
        triggerClassName={settingsControlClassName("min-w-0")}
        testId="unit-role-picker"
      />
      <Button
        className={settingsActionClassName("min-h-11")}
        disabled={busy || !userId}
        onClick={() => {
          void onAdd(unit.id, userId, role).then((ok) => {
            if (ok) {
              setUserId("");
              void reload();
            }
          });
        }}
      >
        {t("settings:unitAddMember")}
      </Button>
    </div>
  );
}
