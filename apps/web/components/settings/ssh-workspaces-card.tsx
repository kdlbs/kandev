"use client";

import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { flexRender, getCoreRowModel, useReactTable, type ColumnDef } from "@tanstack/react-table";
import { Button } from "@kandev/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kandev/ui/table";
import { sshWorkspaceKey, useSSHWorkspaces } from "@/hooks/domains/settings/use-ssh-workspaces";
import type { SSHWorkspace, SSHWorkspaceScan } from "@/lib/types/http-ssh";
import { formatBytes } from "@/lib/utils/format-bytes";
import { WorkspaceName, WorkspaceOwner } from "./ssh-workspace-row";
import { SettingsGroup } from "./settings-group";
import { settingsActionClassName } from "./settings-control";
import { SSHWorkspaceRemoveDialog } from "./ssh-workspace-remove-dialog";

export function SSHWorkspacesCard({
  executorId,
  executorName,
}: {
  executorId: string;
  executorName: string;
}) {
  const { t } = useTranslation();
  const { data, loading, failed, connectionChanged, removing, results, scan, remove } =
    useSSHWorkspaces(executorId);
  const [selected, setSelected] = useState<SSHWorkspace | null>(null);
  return (
    <SettingsGroup
      title={t("executors:sshWorkspaces_title")}
      description={t("executors:sshWorkspaces_description")}
      data-testid="ssh-workspaces-card"
      action={
        <Button
          variant="outline"
          disabled={loading || removing !== null}
          onClick={() => void scan()}
          className={settingsActionClassName("w-full cursor-pointer md:w-auto")}
          data-testid="ssh-workspaces-scan"
        >
          {t("executors:sshWorkspaces_scan")}
        </Button>
      }
    >
      <WorkspaceStatus
        data={data}
        loading={loading}
        failed={failed}
        connectionChanged={connectionChanged}
        removing={removing}
      />
      {data && (
        <>
          {data.roots
            .filter((root) => root.error)
            .map((root) => (
              <p key={root.path} className="break-all py-2 text-sm text-destructive">
                {t("executors:sshWorkspaces_rootFailed", { path: root.path })}
              </p>
            ))}
          {data.workspaces.length === 0 ? (
            <p className="py-3 text-sm">{t("executors:sshWorkspaces_empty")}</p>
          ) : (
            <WorkspaceList
              rows={data.workspaces}
              disabled={loading || failed || connectionChanged || removing !== null}
              onRemove={setSelected}
              results={results}
            />
          )}
        </>
      )}
      {selected && (
        <SSHWorkspaceRemoveDialog
          row={selected}
          executorName={executorName}
          onClose={() => setSelected(null)}
          onConfirm={(acknowledged) => {
            setSelected(null);
            void remove(selected, acknowledged);
          }}
        />
      )}
    </SettingsGroup>
  );
}

function WorkspaceStatus({
  data,
  loading,
  failed,
  connectionChanged,
  removing,
}: Pick<
  ReturnType<typeof useSSHWorkspaces>,
  "data" | "loading" | "failed" | "connectionChanged" | "removing"
>) {
  const { t } = useTranslation();
  let content;
  if (loading) content = t("executors:sshWorkspaces_scanning");
  else if (removing !== null) content = t("executors:sshWorkspaces_removing");
  else if (connectionChanged) content = t("executors:sshWorkspaces_connectionChanged");
  else if (failed)
    content = t(data ? "executors:sshWorkspaces_outdated" : "executors:sshWorkspaces_failed");
  else if (data) content = <WorkspaceSummary data={data} />;
  else content = t("executors:sshWorkspaces_initial");
  return (
    <div role="status" className="py-3 text-sm text-muted-foreground">
      {content}
    </div>
  );
}

function WorkspaceSummary({ data }: { data: SSHWorkspaceScan }) {
  const { t, i18n } = useTranslation();
  const size = formatBytes(data.workspaces.reduce((sum, row) => sum + (row.size_bytes ?? 0), 0));
  return (
    <>
      <time dateTime={data.scanned_at}>
        {new Date(data.scanned_at).toLocaleString(i18n.language)}
      </time>
      <span className="ml-2">
        {t("executors:sshWorkspaces_summary", { count: data.workspaces.length, size })}
      </span>
    </>
  );
}

function WorkspaceList({ rows, ...actions }: { rows: SSHWorkspace[] } & WorkspaceActions) {
  const { t } = useTranslation();
  const sorted = useMemo(
    () => [...rows].sort((a, b) => (b.size_bytes ?? -1) - (a.size_bytes ?? -1)),
    [rows],
  );
  const size = (row: SSHWorkspace) =>
    row.size_bytes === null
      ? t("executors:sshWorkspaces_unavailable")
      : formatBytes(row.size_bytes);
  const columns: ColumnDef<SSHWorkspace>[] = [
    {
      id: "directory",
      header: t("executors:sshWorkspaces_directory"),
      cell: ({ row }) => <WorkspaceName row={row.original} />,
    },
    {
      id: "task",
      header: t("executors:sshWorkspaces_task"),
      cell: ({ row }) => <WorkspaceOwner row={row.original} />,
    },
    {
      id: "size",
      header: t("executors:sshWorkspaces_size"),
      cell: ({ row }) => size(row.original),
    },
    {
      id: "actions",
      header: t("executors:sshWorkspaces_actions"),
      cell: ({ row }) => <WorkspaceAction row={row.original} {...actions} />,
    },
  ];
  const table = useReactTable({ data: sorted, columns, getCoreRowModel: getCoreRowModel() });
  return (
    <>
      <div className="hidden md:block" data-testid="ssh-workspaces-list">
        <Table className="table-fixed">
          <TableHeader>
            {table.getHeaderGroups().map((group) => (
              <TableRow key={group.id}>
                {group.headers.map((header) => (
                  <TableHead key={header.id}>
                    {flexRender(header.column.columnDef.header, header.getContext())}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {table.getRowModel().rows.map((row) => (
              <TableRow key={row.id} data-testid="ssh-workspace-row">
                {row.getVisibleCells().map((cell) => (
                  <TableCell key={cell.id} className="whitespace-normal align-top">
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <div className="divide-y md:hidden" data-testid="ssh-workspaces-list">
        {sorted.map((row) => (
          <div
            key={`${row.root}/${row.removal_id || row.name}`}
            className="space-y-3 py-4"
            data-testid="ssh-workspace-row"
          >
            <WorkspaceName row={row} />
            <WorkspaceOwner row={row} />
            <p className="text-sm">
              {t("executors:sshWorkspaces_size")}: {size(row)}
            </p>
            <WorkspaceAction row={row} {...actions} />
          </div>
        ))}
      </div>
    </>
  );
}

type WorkspaceActions = {
  disabled: boolean;
  results: Record<string, string>;
  onRemove: (row: SSHWorkspace) => void;
};

function WorkspaceAction({
  row,
  disabled,
  results,
  onRemove,
}: { row: SSHWorkspace } & WorkspaceActions) {
  const { t } = useTranslation();
  const reason = results[sshWorkspaceKey(row)];
  return (
    <div className="space-y-2">
      {row.state !== "active" && (
        <Button
          variant="outline"
          disabled={disabled}
          onClick={() => onRemove(row)}
          className={settingsActionClassName("cursor-pointer max-md:w-full")}
          data-testid="ssh-workspace-remove"
        >
          {t("executors:sshWorkspaces_remove")}
        </Button>
      )}
      {reason && (
        <p role="status" className="text-sm [overflow-wrap:anywhere]">
          {t(`executors:sshWorkspaces_reasons_${reason}`, {
            defaultValue: t("executors:sshWorkspaces_reasons_failed"),
          })}
        </p>
      )}
    </div>
  );
}
