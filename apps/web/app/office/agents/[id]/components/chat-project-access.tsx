"use client";

import { useEffect, useState } from "react";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import { useTranslation } from "react-i18next";
import { hasScope, SCOPE } from "@/lib/types/team-access";
import { useAppStore } from "@/components/state-provider";
import { fetchJson } from "@/lib/api/client";
import { agentChatPath } from "@/lib/api/domains/office-agent-chat";
import { selectOfficeProjects } from "@/lib/state/slices/office/selectors";
import type { AgentProfile } from "@/lib/state/slices/office/types";
import { toast } from "@/lib/toast/sonner";

export function ChatProjectAccess({ agent }: { agent: AgentProfile }) {
  const { t } = useTranslation();
  const projects = useAppStore(selectOfficeProjects).filter(
    (project) => project.workspaceId === agent.workspaceId && project.status !== "archived",
  );
  const scopes = useAppStore(
    (s) => s.workspaces.items.find((w) => w.id === agent.workspaceId)?.scopes,
  );
  const canManage = hasScope(scopes, SCOPE.workspaceManage);
  const path = agentChatPath(agent.workspaceId, agent.id) + "/project-access";
  const [granted, setGranted] = useState<string[]>();
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!canManage) return;
    const controller = new AbortController();
    fetchJson<{ project_ids: string[] }>(path, { init: { signal: controller.signal } })
      .then(({ project_ids }) => {
        if (!controller.signal.aborted) setGranted(project_ids);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [canManage, path]);

  if (!canManage || projects.length === 0) return null;

  async function setAccess(id: string, enabled: boolean) {
    setPending(true);
    try {
      await fetchJson<void>(path + "/" + encodeURIComponent(id), {
        init: { method: "PUT", body: JSON.stringify({ enabled }) },
      });
      setGranted((previous) =>
        enabled ? [...(previous ?? []), id] : (previous ?? []).filter((item) => item !== id),
      );
      toast.success(t("office:permissionsUpdated"));
    } catch {
      toast.error(t("office:failedToSave"));
    } finally {
      setPending(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-sm">{t("office:chatProjectAccess")}</CardTitle>
        <p className="text-xs text-muted-foreground">{t("office:chatProjectAccessDescription")}</p>
      </CardHeader>
      <CardContent className="space-y-3">
        {failed && (
          <p role="alert" className="text-sm text-destructive">
            {t("office:chatProjectAccessLoadFailed")}
          </p>
        )}
        {projects.map((project) => (
          <div key={project.id} className="flex items-center justify-between gap-4">
            <Label htmlFor={"chat-project-" + project.id}>{project.name}</Label>
            <Switch
              id={"chat-project-" + project.id}
              checked={granted?.includes(project.id) ?? false}
              disabled={!granted || pending}
              onCheckedChange={(enabled) => void setAccess(project.id, enabled)}
            />
          </div>
        ))}
      </CardContent>
    </Card>
  );
}
