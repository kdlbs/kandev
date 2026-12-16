import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkspaceResourceManagement } from "./use-workspace-resource-management";
import { useToast } from "@/components/toast-provider";
import { SettingsSaveCancelledError } from "@/components/settings/settings-save-provider";
import type { MCPDefinitionInput, MCPServerDefinition } from "@/lib/types/http-mcp";
import type { useMCPWorkspaceSettings } from "./use-mcp-workspace-settings";
import type { MCPRegistrationResult } from "./use-mcp-registration-completion";

/** Keeps the existing definition editor and shared Save lifecycle together. */
export function useMCPDefinitionEditor(
  workspaceId: string,
  data: ReturnType<typeof useMCPWorkspaceSettings>,
  setView: (view: "configured" | "marketplace") => void,
) {
  const access = useWorkspaceResourceManagement(workspaceId);
  const canManage = access.canCreate;
  const addDisabled = !canManage || data.registration.uncertain || data.registration.pending;
  const { t } = useTranslation();
  const { toast } = useToast();
  const [editor, setEditor] = useState<MCPServerDefinition | null | undefined>(undefined);
  const closeEditor = () => setEditor(undefined);
  const openEditor = (server: MCPServerDefinition | null) => {
    if (!server && !canManage) return;
    data.registration.dismiss();
    setEditor(server);
  };
  const finishRegistration = (result: MCPRegistrationResult) => {
    if (result.status === "ignored") return;
    closeEditor();
    setView("configured");
  };
  const saveDefinition = async (payload: MCPDefinitionInput, server?: MCPServerDefinition) => {
    if (server ? !access.canManage(server) : !canManage)
      throw new Error(t("settings:mcpReadOnlyDescription"));
    if (server) {
      await data.update(server.id, { ...payload, expected_revision: server.revision });
      closeEditor();
      toast({ title: t("settings:mcpSaved"), variant: "success" });
      return;
    }
    const result = await data.create(payload);
    finishRegistration(result);
    if (result.status !== "saved") throw new SettingsSaveCancelledError();
  };
  return {
    canManage,
    canManageDefinition: access.canManage,
    addDisabled,
    editor,
    openEditor,
    closeEditor,
    finishRegistration,
    saveDefinition,
  };
}
