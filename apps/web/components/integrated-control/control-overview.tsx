import { useIntegratedControl } from "./integrated-control-provider";
import { ControlAttentionList } from "./control-attention-list";
import { ControlKpis, ControlStatusStrip } from "./control-summary-head";
import { ControlTaskBoard } from "./control-task-board";
import { useControlSignals } from "./use-control-signals";

function useWorkspaceNames() {
  const control = useIntegratedControl();
  return Object.fromEntries(
    (control?.data?.workspaces ?? []).map((workspace) => [workspace.id, workspace.name]),
  );
}

/**
 * The summary head: state sentence, figures, and the tasks that need a person.
 * A selected workspace keeps only its own attention rows; the sentence and
 * figures describe every visible workspace and are not shown for one.
 */
export function ControlOverview({ workspaceId }: { workspaceId?: string }) {
  const names = useWorkspaceNames();
  const signals = useControlSignals({ workspaceId });
  return (
    <div className="space-y-5" data-testid="control-overview">
      {!workspaceId && <ControlStatusStrip signals={signals} />}
      {!workspaceId && <ControlKpis signals={signals} names={names} />}
      <ControlAttentionList items={signals.attention} names={names} />
    </div>
  );
}

/** Every unarchived task of the visible workspaces, ranked by what needs a person. */
export function ControlActivityBoard({ workspaceId }: { workspaceId?: string }) {
  const names = useWorkspaceNames();
  const signals = useControlSignals({ workspaceId });
  return <ControlTaskBoard signals={signals} names={names} />;
}
