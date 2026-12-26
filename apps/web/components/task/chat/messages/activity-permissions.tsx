import type { Message } from "@/lib/types/http";
import { permissionPresentationFromMetadata } from "@/lib/permissions/presentation";
import { PermissionRequestMessage } from "./permission-request-message";
import { PermissionUnavailableFeedback } from "./permission-unavailable-feedback";
import type { RenderItem } from "@/hooks/use-processed-messages";
import type { ToolCallMetadata } from "../types";

export function separateActivityPermissions(
  item: RenderItem,
  permissions: Map<string, Message>,
  children?: Map<string, Message[]>,
) {
  if (!permissions.size && !children?.size) return;
  const requests = new Map<string, Message>();
  const filtered = new Map<string, Message[]>();
  function collect(message: Message) {
    const id = (message.metadata as ToolCallMetadata | undefined)?.tool_call_id;
    if (message.type === "permission_request") {
      addRequest(requests, id ?? message.id, message);
    } else if (message.type === "tool_call" && id) {
      addRequest(requests, id, permissions.get(id));
    }
  }
  function visit(message: Message) {
    collect(message);
    const id = (message.metadata as ToolCallMetadata | undefined)?.tool_call_id;
    if (!id) return;
    const history = children?.get(id);
    if (!history) return;
    history.forEach(collect);
    const retained = history.filter((child) => child.type !== "permission_request");
    if (retained.length !== history.length) filtered.set(id, retained);
  }
  if (item.type === "turn_group" && !item.activityChip) item.messages.forEach(visit);
  if (item.type === "message" && item.message.type === "tool_call") visit(item.message);
  if (!requests.size) return;
  const remaining = new Map(permissions);
  for (const id of requests.keys()) remaining.delete(id);
  const controls = Array.from(requests.values(), (request) => {
    const presentation = permissionPresentationFromMetadata(request.metadata);
    if (
      presentation === "unavailable" ||
      !request.metadata?.request_id ||
      request.metadata.status === "expired"
    )
      return <PermissionUnavailableFeedback key={request.id} />;
    return <PermissionRequestMessage key={request.id} comment={request} />;
  });
  return {
    remaining,
    controls,
    children: filtered.size ? new Map([...(children ?? []), ...filtered]) : children,
  };
}

function addRequest(requests: Map<string, Message>, id: string, request?: Message) {
  if (!request) return;
  const status = request.metadata?.status;
  const presentation = permissionPresentationFromMetadata(request.metadata);
  if (presentation === "automatic") return;
  if (!status || status === "pending" || status === "expired" || presentation === "unavailable")
    requests.set(id, request);
}
