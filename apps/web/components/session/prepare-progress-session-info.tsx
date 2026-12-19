import { IconFolder, IconGitBranch } from "@tabler/icons-react";
import { Trans } from "react-i18next";
import { useAppStore } from "@/components/state-provider";

function InfoLine({ icon, children }: { icon: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="text-muted-foreground/70 flex items-center gap-2 text-xs">
      <div className="flex-shrink-0">{icon}</div>
      <span>{children}</span>
    </div>
  );
}

function Mono({ children }: { children: React.ReactNode }) {
  return <code className="text-muted-foreground font-mono text-[11px]">{children}</code>;
}

export function SessionInfo({ sessionId }: { sessionId: string }) {
  const session = useAppStore((state) => state.taskSessions.items[sessionId]);
  if (!session) return null;

  const { worktree_id, worktree_path, worktree_branch, base_branch } = session;
  const isWorktree = Boolean(worktree_id);
  if (!worktree_path && !worktree_branch) return null;

  return (
    <div className="border-muted mt-2 space-y-1 border-t pt-2">
      {isWorktree && worktree_path && (
        <InfoLine icon={<IconFolder className="h-3 w-3" />}>
          <Trans i18nKey="task:isolatedWorktreeAt" values={{ path: worktree_path }}>
            Isolated worktree at <Mono>{worktree_path}</Mono>
          </Trans>
        </InfoLine>
      )}
      {!isWorktree && worktree_path && (
        <InfoLine icon={<IconFolder className="h-3 w-3" />}>
          <Trans i18nKey="task:workingIn" values={{ path: worktree_path }}>
            Working in <Mono>{worktree_path}</Mono>
          </Trans>
        </InfoLine>
      )}
      {worktree_branch && (
        <InfoLine icon={<IconGitBranch className="h-3 w-3" />}>
          {base_branch ? (
            <Trans
              i18nKey="task:branchBasedOn"
              values={{ branch: worktree_branch, base: base_branch }}
            >
              Branch <Mono>{worktree_branch}</Mono>, based on <Mono>{base_branch}</Mono>
            </Trans>
          ) : (
            <Trans i18nKey="task:onBranch" values={{ branch: worktree_branch }}>
              On branch <Mono>{worktree_branch}</Mono>
            </Trans>
          )}
        </InfoLine>
      )}
    </div>
  );
}
