import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import type { Message, MessageType } from "@/lib/types/http";
import { kandevToolStemOf, type ToolCallMetadata } from "../types";
import { isBackgroundTool, activityStatus } from "@/hooks/chat-activity";
import { firstMeaningfulLine } from "./thinking-message";

export function useActivityLabel(message: Message | undefined, separateDetail = false) {
  const { t } = useTranslation();
  if (!message) return t("task:working");
  const meta = message.metadata as ToolCallMetadata | undefined;
  const labelers: Partial<Record<MessageType, (item: Message) => string>> = {
    thinking: (item) =>
      firstMeaningfulLine(
        (item.metadata as { thinking?: string } | undefined)?.thinking || item.content,
      ) || t("task:thinking"),
    tool_execute: (item) => {
      const payload = (item.metadata as ToolCallMetadata | undefined)?.normalized;
      if (separateDetail && !payload?.shell_exec?.description) return t("chat:activityCommand");
      return commandLabel(item, payload?.shell_exec?.description, t);
    },
    tool_read: (item) => {
      const payload = (item.metadata as ToolCallMetadata | undefined)?.normalized;
      return separateDetail
        ? t("chat:activityRead")
        : fileLabel(t("chat:activityRead"), payload?.read_file?.file_path);
    },
    tool_edit: (item) => {
      const payload = (item.metadata as ToolCallMetadata | undefined)?.normalized;
      return separateDetail
        ? t("chat:activityEdit")
        : fileLabel(t("chat:activityEdit"), payload?.modify_file?.file_path);
    },
    tool_search: () => t("task:searching"),
  };
  return labelers[message.type]?.(message) ?? genericLabel(message, meta, t);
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

// Limit live previews to simple invocations. Shell bodies stay in the command inspector.
export function commandPreview(command?: string) {
  const text = command?.trim() ?? "";
  const program = text.match(/^[a-zA-Z][\w.-]*(?=\s|$)/)?.[0];
  if (/^(?:pnpm|npm|yarn|bun) (?:run )?[\w:-]+$/.test(text)) return text;
  if (/^git (?:status|diff|log|show)(?: --(?:short|stat|oneline))?$/.test(text)) return text;
  return program;
}

export function activityDetail(message?: Message) {
  const meta = message?.metadata as ToolCallMetadata | undefined;
  const data = meta?.normalized;
  if (message?.type === "tool_execute") {
    const shell = data?.shell_exec;
    return shell && !shell.description ? commandPreview(shell.command) : undefined;
  }
  const target = targetDetail(data);
  if (target || message?.type !== "tool_call") return target;
  const name = meta?.tool_name;
  return name && /^[\w.-]{1,80}$/.test(name) ? name : undefined;
}
function targetDetail(data: ToolCallMetadata["normalized"]) {
  const value = data?.read_file?.file_path ?? data?.modify_file?.file_path;
  if (value && !/[\r\n]/.test(value)) return value.split(/[\\/]/).pop();
  const query = data?.code_search?.query ?? data?.code_search?.pattern;
  return query && /^[\w./* -]{1,80}$/.test(query) ? query : undefined;
}

export function summaryAction(t: TFunction, kind: string) {
  switch (kind) {
    case "tool_read":
      return t("chat:activityRead");
    case "tool_edit":
      return t("chat:activityEdit");
    case "tool_search":
      return t("task:searching");
    case "tool_execute":
      return t("chat:activityCommand");
    default:
      return t("task:working");
  }
}

export function activitySummary(t: TFunction, kind: MessageType | undefined, count: number) {
  switch (kind) {
    case "tool_execute":
      return t("chat:activityCommands", { count });
    case "tool_read":
      return t("chat:activityReads", { count });
    case "tool_edit":
      return t("chat:activityEdits", { count });
    case "tool_search":
      return t("chat:activitySearches", { count });
    default:
      return t("chat:turnGroupToolCalls", { count });
  }
}
