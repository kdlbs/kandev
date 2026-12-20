import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import type { Message } from "@/lib/types/http";
import { kandevToolStemOf, type ToolCallMetadata } from "../types";
import { isBackgroundTool, activityStatus } from "@/hooks/chat-activity";

export function useActivityLabel(message: Message | undefined) {
  const { t } = useTranslation();
  if (!message) return t("task:working");
  const meta = message.metadata as ToolCallMetadata | undefined;
  const payload = meta?.normalized;
  if (message.type === "tool_execute")
    return commandLabel(message, payload?.shell_exec?.description, t);
  if (message.type === "tool_read")
    return fileLabel(t("chat:activityRead"), payload?.read_file?.file_path);
  if (message.type === "tool_edit")
    return fileLabel(t("chat:activityEdit"), payload?.modify_file?.file_path);
  if (message.type === "tool_search") return t("task:searching");
  return genericLabel(message, meta, t);
}

function fileLabel(label: string, path?: string) {
  return [label, path?.split("/").pop()].join(" ").trim();
}
function commandLabel(message: Message, description: string | undefined, t: TFunction) {
  const title = description?.split("\n")[0];
  if (!isBackgroundTool(message)) {
    if (title) return title;
    const shell = (message.metadata as ToolCallMetadata | undefined)?.normalized?.shell_exec;
    const program = shell?.command?.trim().match(/^[a-zA-Z][\w.-]*(?=\s|$)/)?.[0];
    return [t("chat:activityCommand"), program].join(" ").trim();
  }
  if (activityStatus(message) === "complete") return t("chat:activityLaunched");
  return title || t("chat:activityBackground");
}
function genericLabel(message: Message, meta: ToolCallMetadata | undefined, t: TFunction) {
  const stem = kandevToolStemOf(message);
  if (stem === "edit_task_plan" || stem === "update_task_plan") return t("chat:activityPlan");
  if (stem) return stem.replaceAll("_", " ");
  const name = meta?.title || meta?.tool_name;
  return name && !/[\r\n]/.test(name) ? name : t("task:toolCall");
}
