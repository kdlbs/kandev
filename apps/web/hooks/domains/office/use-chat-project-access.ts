import { useEffect, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import {
  agentChatPath,
  readChatProjectAccess,
  setChatProjectAccess,
} from "@/lib/api/domains/office-agent-chat";
import { selectOfficeProjects } from "@/lib/state/slices/office/selectors";
import type { AgentProfile } from "@/lib/state/slices/office/types";
import { hasScope, SCOPE } from "@/lib/types/team-access";

function withAccess(ids: string[], id: string, enabled: boolean) {
  return enabled ? [...ids, id] : ids.filter((item) => item !== id);
}

export function useChatProjectAccess(agent: AgentProfile) {
  const scopes = useAppStore(
    (s) => s.workspaces.items.find((w) => w.id === agent.workspaceId)?.scopes,
  );
  const canManage = hasScope(scopes, SCOPE.workspaceManage);
  const projects = useAppStore(selectOfficeProjects).filter(
    (project) =>
      canManage && project.workspaceId === agent.workspaceId && project.status !== "archived",
  );
  const path = agentChatPath(agent.workspaceId, agent.id) + "/project-access";
  const [saved, setSaved] = useState<string[]>([]);
  const [selected, setSelected] = useState<string[]>();
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!canManage) return;
    const controller = new AbortController();
    readChatProjectAccess(path, controller.signal)
      .then(({ project_ids }) => {
        if (controller.signal.aborted) return;
        setSaved(project_ids);
        setSelected(project_ids);
        setFailed(false);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [canManage, path]);

  const changes = projects.filter(
    ({ id }) => selected && selected.includes(id) !== saved.includes(id),
  );
  function toggle(id: string, enabled: boolean) {
    setSelected((ids) => ids && withAccess(ids, id, enabled));
  }

  async function save() {
    for (const { id } of changes) {
      const enabled = !saved.includes(id);
      await setChatProjectAccess(path, id, enabled);
      setSaved((ids) => withAccess(ids, id, enabled));
    }
  }

  return { projects, selected, failed, toggle, dirty: changes.length > 0, save };
}
