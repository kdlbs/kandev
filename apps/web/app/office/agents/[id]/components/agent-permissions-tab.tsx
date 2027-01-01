"use client";

import { useState, useCallback } from "react";
import { useChatProjectAccess } from "@/hooks/domains/office/use-chat-project-access";
import { ChatProjectAccess } from "./chat-project-access";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Switch } from "@kandev/ui/switch";
import { Label } from "@kandev/ui/label";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { toast } from "@/lib/toast/sonner";
import { useAppStore } from "@/components/state-provider";
import { updateAgentProfile } from "@/lib/api/domains/office-api";
import type { AgentProfile } from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";

type AgentPermissionsTabProps = {
  agent: AgentProfile;
};

export function AgentPermissionsTab({ agent }: AgentPermissionsTabProps) {
  const { t } = useTranslation();
  const meta = useAppStore((s) => s.office.meta);
  const updateStore = useAppStore((s) => s.updateOfficeAgentProfile);

  const permDefs = meta?.permissions ?? [];
  const roleDefaults = meta?.permissionDefaults?.[agent.role] ?? {};

  const [perms, setPerms] = useState<Record<string, unknown>>(
    () => (agent.permissions as Record<string, unknown>) ?? {},
  );
  const projectAccess = useChatProjectAccess(agent);
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);

  const updatePerm = useCallback((key: string, value: unknown) => {
    setPerms((prev) => {
      const next = { ...prev, [key]: value };
      if (value === undefined) delete next[key];
      return next;
    });
    setDirty(true);
  }, []);

  async function handleSave() {
    setSaving(true);
    try {
      if (dirty) {
        await updateAgentProfile(agent.id, {
          permissions: perms,
        } as Partial<AgentProfile>);
        updateStore(agent.workspaceId, agent.id, { permissions: perms });
        setDirty(false);
      }
      await projectAccess.save();
      toast.success(t("office:permissionsUpdated"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("office:failedToSave"));
    } finally {
      setSaving(false);
    }
  }

  const isDefault = (key: string) => {
    const current = perms[key];
    const def = roleDefaults[key];
    if (current === undefined) return true;
    return current === def;
  };

  return (
    <div className="space-y-4 mt-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-sm">{t("office:permissions")}</CardTitle>
          <p className="text-xs text-muted-foreground">
            {t("office:controlWhatThisAgentIsAllowed")}
          </p>
        </CardHeader>
        <CardContent>
          <fieldset disabled={saving} className="space-y-4">
            {permDefs.map((def) => (
              <PermissionRow
                key={def.key}
                permKey={def.key}
                label={def.type === "task_update" ? t("office:taskUpdateLabel") : def.label}
                description={
                  def.type === "task_update" ? t("office:taskUpdateDescription") : def.description
                }
                type={def.type}
                value={perms[def.key] ?? roleDefaults[def.key]}
                isDefault={isDefault(def.key)}
                onChange={(v) => updatePerm(def.key, v)}
              />
            ))}
          </fieldset>
        </CardContent>
      </Card>
      <ChatProjectAccess access={projectAccess} saving={saving} />
      {(dirty || projectAccess.dirty) && (
        <div className="flex justify-end">
          <Button
            onClick={handleSave}
            disabled={saving}
            className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            {saving ? t("office:saving") : t("office:savePermissions")}
          </Button>
        </div>
      )}
    </div>
  );
}

function PermissionRow({
  permKey,
  label,
  description,
  type,
  value,
  isDefault,
  onChange,
}: {
  permKey: string;
  label: string;
  description: string;
  type: string;
  value: unknown;
  isDefault: boolean;
  onChange: (v: unknown) => void;
}) {
  const { t } = useTranslation();
  let control;
  if (type === "task_update") {
    control = (
      <Select
        value={value === undefined ? "inherit" : String(value)}
        onValueChange={(selected) =>
          onChange(selected === "inherit" ? undefined : selected === "true")
        }
      >
        <SelectTrigger id={permKey} aria-labelledby={`${permKey}-label`} className="max-w-[50%]">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem
            value="false"
            className="max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]"
          >
            {t("office:taskUpdateOff")}
          </SelectItem>
          <SelectItem
            value="inherit"
            className="max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]"
          >
            {t("office:taskUpdateStatusOnly")}
          </SelectItem>
          <SelectItem
            value="true"
            className="max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]"
          >
            {t("office:taskUpdateProperties")}
          </SelectItem>
        </SelectContent>
      </Select>
    );
  } else if (type === "int") {
    control = (
      <Input
        id={permKey}
        type="number"
        min={0}
        max={10}
        className="w-20"
        value={typeof value === "number" ? value : 1}
        onChange={(e) => onChange(Number(e.target.value))}
      />
    );
  } else {
    control = (
      <Switch
        id={permKey}
        checked={Boolean(value)}
        onCheckedChange={(checked) => onChange(checked)}
        className="cursor-pointer"
      />
    );
  }
  return (
    <div className="flex items-center justify-between gap-4">
      <div className="flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <Label id={`${permKey}-label`} htmlFor={permKey}>
            {label}
          </Label>
          {isDefault && <Badge variant="outline">{t("office:roleDefault")}</Badge>}
        </div>
        <p className="text-xs text-muted-foreground mt-0.5">{description}</p>
      </div>
      {control}
    </div>
  );
}
