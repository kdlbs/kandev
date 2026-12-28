import type { PluginComposerSlotProps, PluginRegistry } from "../src/index";

type PluginComponent<Props> = (props: Props) => null;

const TaskCreateActions: PluginComponent<{ slotProps?: PluginComposerSlotProps }> = ({
  slotProps,
}) => {
  slotProps?.registerTaskCreatedHandler?.((task) => {
    const taskId: string = task.id;
    const workspaceId: string = task.workspace_id;
    void taskId;
    void workspaceId;
  });
  return null;
};

declare const registry: PluginRegistry;
registry.registerComponent("task-create-input-actions", TaskCreateActions);

const ChatActions: PluginComponent<{ slotProps?: PluginComposerSlotProps }> = ({ slotProps }) => {
  void slotProps?.composer.interrupt?.(new AbortController().signal);
  return null;
};
registry.registerComponent("chat-input-actions", ChatActions);

declare const host: import("../src/index").PluginHostApi;
if (host.api.supportsCostEstimates) void host.api.fetch("cost-estimates");
