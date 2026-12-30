import { TaskCreateBuiltinPackages } from "./task-create-builtin-packages";
import { TaskCreateAdvancedSettings } from "@/components/task-create-dialog-advanced-settings";
import { TaskEditDialogDependencies } from "@/components/task-edit-dialog-dependencies";
import { MCPSelectionSaveFeedback } from "@/components/mcp/mcp-selection-save-feedback";
import type { DialogFormBodyProps } from "@/components/task-create-dialog-types";

export function TaskCreateDialogAdvancedOptions(props: DialogFormBodyProps) {
  return (
    <>
      <TaskCreateAdvancedSettings
        isCreateMode={props.isCreateMode}
        isEditMode={props.isEditMode}
        isTaskStarted={props.isTaskStarted}
        blockedBy={props.isEditMode ? props.editDependencies.draftIds : props.fs.blockedBy}
        onBlockedByChange={
          props.isEditMode ? props.editDependencies.setDraftIds : props.fs.setBlockedBy
        }
        parentTaskId={props.parentTaskId}
        selectedParentTaskId={props.fs.selectedParentTaskId}
        onSelectedParentTaskIdChange={props.fs.setSelectedParentTaskId}
        relatedTaskIds={props.fs.relatedTaskIds ?? []}
        onRelatedTaskIdsChange={props.fs.setRelatedTaskIds}
        contextStepId={props.defaultStepId}
        taskId={props.taskId}
        priority={props.fs.priority}
        onPriorityChange={props.fs.setPriority}
        initialWorkspaceLayout={props.fs.initialWorkspaceLayout ?? "repository"}
        onInitialWorkspaceLayoutChange={props.fs.setInitialWorkspaceLayout ?? (() => undefined)}
        initialWorkspaceLayoutMode={props.initialWorkspaceLayoutMode}
        dependenciesDisabled={
          props.isCreatingSession ||
          props.isCreatingTask ||
          (props.isEditMode && !props.editDependencies.ready)
        }
        workflowAgentOverrideRows={props.workflowAgentOverrideRows}
        workflowAgentOverrideOptions={props.workflowAgentOverrideOptions}
        workflowAgentOverridesLoading={props.workflowAgentOverridesLoading}
        workflowAgentOverridesInvalid={props.workflowAgentOverridesInvalid}
        workflowAgentOverridesError={props.workflowAgentOverridesError}
        onWorkflowAgentOverrideChange={props.onWorkflowAgentOverrideChange}
        onResetWorkflowAgentOverrides={props.onResetWorkflowAgentOverrides}
        onRetryWorkflowAgentOverrides={props.onRetryWorkflowAgentOverrides}
        builtinPackages={
          props.isCreateMode && props.workspaceId && props.fs.setBuiltinMCPPreferences ? (
            <TaskCreateBuiltinPackages
              key={props.workspaceId}
              workspaceId={props.workspaceId}
              draft={props.fs.builtinMCPPreferences}
              onChange={props.fs.setBuiltinMCPPreferences}
            />
          ) : null
        }
        mcpDefinitions={props.mcpDefinitions}
        mcpDefinitionsLoading={props.mcpDefinitionsLoading}
        mcpSelectionIds={props.fs.mcpServerIds}
        onMcpSelectionIdsChange={(ids) => {
          props.fs.setMcpServerIds(ids);
          props.fs.setMcpServerIdsDirty(true);
        }}
        mcpInheritedSelections={props.mcpInheritedSelections}
        mobileOpen={props.mobileOptionsOpen}
        onMobileOpenChange={props.onMobileOptionsOpenChange}
      />
      {props.mcpSelectionRecovery && <MCPSelectionSaveFeedback {...props.mcpSelectionRecovery} />}
      {props.isEditMode && (
        <TaskEditDialogDependencies
          state={props.editDependencies}
          disabled={props.isCreatingSession || props.isCreatingTask}
        />
      )}
    </>
  );
}
