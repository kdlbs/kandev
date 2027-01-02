import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { settingsSelectTriggerClassName } from "@/components/settings/settings-control";
import { cn } from "@kandev/ui/lib/utils";
import type { BuiltinMCPDescriptor } from "@/lib/types/builtin-mcp";
import type { BuiltinMCPEditor } from "./builtin-package-detail";
import { builtinPackageChoice } from "./builtin-package-choice";
import { BuiltinPackageSwitch } from "./builtin-package-switch";

type Props = { editor: BuiltinMCPEditor; item: BuiltinMCPDescriptor };

export function TaskPackageSwitch({
  editor,
  item,
  compact = false,
}: Props & { compact?: boolean }) {
  const { t } = useTranslation();
  const state = builtinPackageChoice(editor.view, editor.draft, "tasks", item.id);
  const blocked = editor.view!.policy.packages[item.id] === "blocked";
  return (
    <BuiltinPackageSwitch
      label={t(compact ? item.label_key : "settings:builtinMcp.taskChoice")}
      hideLabel={compact}
      checked={state.enabled}
      disabled={!editor.view!.can_edit || editor.pending || blocked}
      onCheckedChange={(checked) => editor.setChoice(item.id, checked ? "on" : "off")}
      testId={`builtin-mcp-choice-${item.id}`}
      dirty={state.dirty}
      describedBy={
        blocked
          ? `builtin-mcp-source-${item.id} builtin-mcp-blocked-${item.id}`
          : `builtin-mcp-source-${item.id}`
      }
    />
  );
}

export function TaskPackageInheritance({ editor, item }: Props) {
  const { t } = useTranslation();
  const state = builtinPackageChoice(editor.view, editor.draft, "tasks", item.id);
  const sourceId = `builtin-mcp-source-${item.id}`;
  const defaultValue = t(
    state.inheritedEnabled ? "settings:builtinMcp.choices.on" : "settings:builtinMcp.choices.off",
  );
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <p id={sourceId} data-testid={sourceId} className="text-xs text-muted-foreground">
        {state.inherited
          ? t("settings:builtinMcp.inheritedValue", { value: defaultValue })
          : t("settings:builtinMcp.overrideValue", {
              value: t(
                state.choice === "on"
                  ? "settings:builtinMcp.choices.on"
                  : "settings:builtinMcp.choices.off",
              ),
              default: defaultValue,
            })}
      </p>
      {!state.inherited && (
        <Button
          type="button"
          variant="link"
          className={controlSizingClassName("standard", "px-0 text-xs")}
          data-testid={`builtin-mcp-inherit-${item.id}`}
          disabled={!editor.view!.can_edit || editor.pending}
          onClick={(event) => {
            const group = event.currentTarget.closest<HTMLElement>('[role="group"]');
            const control = group?.querySelector<HTMLButtonElement>(
              '[role="switch"]:not(:disabled)',
            );
            (control ?? group)?.focus({ preventScroll: true });
            editor.setChoice(item.id, "inherit");
          }}
        >
          {t("settings:builtinMcp.useInherited")}
        </Button>
      )}
    </div>
  );
}

export function TaskPackageControls({ editor, item }: Props) {
  const { t } = useTranslation();
  const state = builtinPackageChoice(editor.view, editor.draft, "tasks", item.id);
  const blocked = editor.view!.policy.packages[item.id] === "blocked";
  return (
    <>
      <TaskPackageSwitch editor={editor} item={item} />
      <TaskPackageInheritance editor={editor} item={item} />
      <p
        id={`builtin-mcp-blocked-${item.id}`}
        className="text-xs text-muted-foreground"
        data-testid="builtin-mcp-effective"
      >
        {t(state.enabled ? "settings:builtinMcp.effectiveOn" : "settings:builtinMcp.effectiveOff")}{" "}
        {blocked && t("settings:builtinMcp.blocked")}
      </p>
    </>
  );
}

function workspacePolicyValue(choice: string, configuration: boolean) {
  if (choice === "blocked") return "blocked";
  if (choice === "default" && !configuration) return "default";
  return "available";
}

const WORKSPACE_POLICY_OPTIONS = [
  { value: "blocked", labelKey: "settings:builtinMcp.choices.blocked" },
  { value: "available", labelKey: "settings:builtinMcp.choices.available" },
  { value: "default", labelKey: "settings:builtinMcp.choices.default" },
] as const;

export function WorkspacePackageControls({ editor, item }: Props) {
  const { t } = useTranslation();
  const state = builtinPackageChoice(editor.view, editor.draft, "workspaces", item.id);
  const configuration = item.id === "configuration";
  const options = configuration
    ? WORKSPACE_POLICY_OPTIONS.filter((option) => option.value !== "default")
    : WORKSPACE_POLICY_OPTIONS;
  const disabled = !editor.view!.can_edit || editor.pending;
  return (
    <Select
      value={workspacePolicyValue(state.choice, configuration)}
      onValueChange={(next) =>
        editor.setChoice(item.id, next as "blocked" | "available" | "default")
      }
      disabled={disabled}
    >
      <SelectTrigger
        aria-label={t(item.label_key)}
        data-testid={`builtin-mcp-choice-${item.id}`}
        data-settings-dirty={state.dirty}
        className={cn(settingsSelectTriggerClassName, "w-full cursor-pointer md:w-56")}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map((option) => (
          <SelectItem key={option.value} value={option.value} className="cursor-pointer">
            {t(option.labelKey)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
