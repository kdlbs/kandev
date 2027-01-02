"use client";

import { useCallback, useId } from "react";
import { Label } from "@kandev/ui/label";
import { Input } from "@kandev/ui/input";
import { Switch } from "@kandev/ui/switch";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import { SettingsFieldError } from "@/components/settings/settings-error";
import {
  LabelMultiSelect,
  PriorityMultiSelect,
  ProjectMultiSelect,
  StateMultiSelect,
  useTeamsAndStates,
} from "./linear-issue-watch-fields";
import {
  ASSIGNED_ANY,
  CREATOR_ANY,
  type FormState,
  type LinearPriority,
  creatorPlaceholder,
  userOptionLabel,
} from "./linear-issue-watch-form";
import type { LinearProject, LinearTeam, LinearUser } from "@/lib/types/linear";

// The filter half of the watcher dialog — the "which issues match?" block.
// Split out of linear-issue-watch-dialog.tsx so that file stays under the
// 600-line ceiling once every string routes through `t()`.

export type SelectFieldItem = { id: string; label: string; icon?: React.ReactNode };

export function SelectField(props: {
  label: string;
  description?: string;
  value: string;
  onChange: (v: string) => void;
  placeholder: string;
  items: SelectFieldItem[];
  disabled?: boolean;
  error?: string;
}) {
  const id = useId();
  const errorId = `${id}-error`;
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{props.label}</Label>
      {props.description && <p className="text-xs text-muted-foreground">{props.description}</p>}
      <Select
        value={props.value || undefined}
        onValueChange={props.onChange}
        disabled={props.disabled}
      >
        <SelectTrigger
          id={id}
          className="cursor-pointer"
          aria-invalid={Boolean(props.error)}
          aria-describedby={props.error ? errorId : undefined}
        >
          <SelectValue placeholder={props.placeholder} />
        </SelectTrigger>
        <SelectContent>
          {props.items.map((item) => (
            <SelectItem key={item.id} value={item.id}>
              {item.icon ? (
                <span className="flex items-center gap-1.5">
                  <span>{item.label}</span>
                  {item.icon}
                </span>
              ) : (
                item.label
              )}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {props.error && <SettingsFieldError id={errorId}>{props.error}</SettingsFieldError>}
    </div>
  );
}

type FormSetter = React.Dispatch<React.SetStateAction<FormState>>;

export function FilterFields({
  form,
  setForm,
  filterError,
}: {
  form: FormState;
  setForm: FormSetter;
  filterError?: string;
}) {
  const {
    teams,
    states,
    labels,
    users,
    projects,
    loadingStates,
    loadingLabels,
    loadingUsers,
    loadingProjects,
  } = useTeamsAndStates(form.workspaceId, form.teamKey);
  return (
    <>
      <TeamRow form={form} setForm={setForm} teams={teams} />
      <AssigneeAndCreatorRow
        form={form}
        setForm={setForm}
        users={users}
        loadingUsers={loadingUsers}
      />
      <FilterMultiSelects
        form={form}
        setForm={setForm}
        states={states}
        labels={labels}
        loadingStates={loadingStates}
        loadingLabels={loadingLabels}
      />
      <ProjectRow
        form={form}
        setForm={setForm}
        projects={projects}
        loadingProjects={loadingProjects}
      />
      <EstimateRow form={form} setForm={setForm} />
      <QueryField form={form} setForm={setForm} error={filterError} />
      <RequireBlockersDoneField form={form} setForm={setForm} />
    </>
  );
}

function FilterMultiSelects({
  form,
  setForm,
  states,
  labels,
  loadingStates,
  loadingLabels,
}: {
  form: FormState;
  setForm: FormSetter;
  states: ReturnType<typeof useTeamsAndStates>["states"];
  labels: ReturnType<typeof useTeamsAndStates>["labels"];
  loadingStates: boolean;
  loadingLabels: boolean;
}) {
  const { t } = useTranslation();
  const toggleState = useCallback(
    (id: string) =>
      setForm((p) => ({
        ...p,
        stateIds: p.stateIds.includes(id)
          ? p.stateIds.filter((s) => s !== id)
          : [...p.stateIds, id],
      })),
    [setForm],
  );
  const toggleLabel = useCallback(
    (id: string) =>
      setForm((p) => ({
        ...p,
        labelIds: p.labelIds.includes(id)
          ? p.labelIds.filter((l) => l !== id)
          : [...p.labelIds, id],
      })),
    [setForm],
  );
  const togglePriority = useCallback(
    (priority: LinearPriority) =>
      setForm((p) => ({
        ...p,
        priorities: p.priorities.includes(priority)
          ? p.priorities.filter((x) => x !== priority)
          : [...p.priorities, priority],
      })),
    [setForm],
  );

  return (
    <>
      <div className="space-y-1.5">
        <Label>{t("linear:priority")}</Label>
        <p className="text-xs text-muted-foreground">{t("linear:priorityHelp")}</p>
        <PriorityMultiSelect selected={form.priorities} onToggle={togglePriority} />
      </div>
      <div className="space-y-1.5">
        <Label>{t("linear:states")}</Label>
        <p className="text-xs text-muted-foreground">
          {form.teamKey ? t("linear:statesHelp") : t("linear:statesHelpNoTeam")}
        </p>
        <StateMultiSelect
          states={states}
          loading={loadingStates}
          selected={form.stateIds}
          onToggle={toggleState}
          disabled={!form.teamKey}
        />
      </div>
      <div className="space-y-1.5">
        <Label>{t("linear:labels")}</Label>
        <p className="text-xs text-muted-foreground">
          {form.teamKey ? t("linear:labelsHelp") : t("linear:labelsHelpNoTeam")}
        </p>
        <LabelMultiSelect
          labels={labels}
          loading={loadingLabels}
          selected={form.labelIds}
          onToggle={toggleLabel}
          disabled={!form.teamKey}
        />
      </div>
    </>
  );
}

function ProjectRow({
  form,
  setForm,
  projects,
  loadingProjects,
}: {
  form: FormState;
  setForm: FormSetter;
  projects: LinearProject[];
  loadingProjects: boolean;
}) {
  const { t } = useTranslation();
  const toggleProject = useCallback(
    (id: string) =>
      setForm((p) => ({
        ...p,
        projectIds: p.projectIds.includes(id)
          ? p.projectIds.filter((x) => x !== id)
          : [...p.projectIds, id],
      })),
    [setForm],
  );
  return (
    <div className="space-y-1.5">
      <Label>{t("linear:projects")}</Label>
      <p className="text-xs text-muted-foreground">
        {form.teamKey ? t("linear:projectsHelp") : t("linear:projectsHelpNoTeam")}
      </p>
      <ProjectMultiSelect
        projects={projects}
        loading={loadingProjects}
        selected={form.projectIds}
        onToggle={toggleProject}
        disabled={!form.teamKey && form.projectIds.length === 0}
      />
    </div>
  );
}

function TeamRow({
  form,
  setForm,
  teams,
}: {
  form: FormState;
  setForm: FormSetter;
  teams: LinearTeam[];
}) {
  const { t } = useTranslation();
  return (
    <SelectField
      label={t("linear:team")}
      description={t("linear:teamHelp")}
      value={form.teamKey}
      onChange={(v) =>
        setForm((p) => ({
          ...p,
          teamKey: v,
          stateIds: [],
          labelIds: [],
          projectIds: [],
          creatorId: "",
        }))
      }
      placeholder={t("linear:anyTeam")}
      // Team names and keys come from the Linear API — user data, never
      // translated, so they travel as a plain `label`.
      items={teams.map((team) => ({ id: team.key, label: `${team.name} (${team.key})` }))}
    />
  );
}

function AssigneeAndCreatorRow({
  form,
  setForm,
  users,
  loadingUsers,
}: {
  form: FormState;
  setForm: FormSetter;
  users: LinearUser[];
  loadingUsers: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-2 gap-4">
      <SelectField
        label={t("linear:assignee")}
        description={t("linear:assigneeHelp")}
        value={form.assigned || ASSIGNED_ANY}
        onChange={(v) => setForm((p) => ({ ...p, assigned: v === ASSIGNED_ANY ? "" : v }))}
        placeholder={t("linear:any")}
        // `id` values are sentinels the filter payload is built from — "me" and
        // "unassigned" are sent to the backend verbatim and must never be
        // translated. Only the labels are copy.
        items={[
          { id: ASSIGNED_ANY, label: t("linear:any") },
          { id: "me", label: t("linear:me") },
          { id: "unassigned", label: t("linear:unassigned") },
        ]}
      />
      <SelectField
        label={t("linear:creator")}
        description={t("linear:creatorHelp")}
        value={form.creatorId || CREATOR_ANY}
        onChange={(v) => setForm((p) => ({ ...p, creatorId: v === CREATOR_ANY ? "" : v }))}
        placeholder={creatorPlaceholder(t, form.teamKey, loadingUsers)}
        items={[
          { id: CREATOR_ANY, label: t("linear:any") },
          ...users.map((u) => ({ id: u.id, label: userOptionLabel(u) })),
        ]}
        disabled={!form.teamKey || loadingUsers}
      />
    </div>
  );
}

function EstimateRow({ form, setForm }: { form: FormState; setForm: FormSetter }) {
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-2 gap-4">
      <div className="space-y-1.5">
        <Label>{t("linear:estimateMin")}</Label>
        <p className="text-xs text-muted-foreground">{t("linear:estimateMinHelp")}</p>
        <Input
          type="number"
          value={form.estimateMin}
          onChange={(e) => setForm((p) => ({ ...p, estimateMin: e.target.value }))}
          min={0}
          step="0.5"
          placeholder={t("linear:estimateMinPlaceholder")}
        />
      </div>
      <div className="space-y-1.5">
        <Label>{t("linear:estimateMax")}</Label>
        <p className="text-xs text-muted-foreground">{t("linear:estimateMaxHelp")}</p>
        <Input
          type="number"
          value={form.estimateMax}
          onChange={(e) => setForm((p) => ({ ...p, estimateMax: e.target.value }))}
          min={0}
          step="0.5"
          placeholder={t("linear:estimateMaxPlaceholder")}
        />
      </div>
    </div>
  );
}

function QueryField({
  form,
  setForm,
  error,
}: {
  form: FormState;
  setForm: FormSetter;
  error?: string;
}) {
  const { t } = useTranslation();
  const errorId = useId();
  return (
    <div className="space-y-1.5">
      <Label>{t("linear:query")}</Label>
      <p className="text-xs text-muted-foreground">{t("linear:queryHelp")}</p>
      <Input
        value={form.query}
        onChange={(e) => setForm((p) => ({ ...p, query: e.target.value }))}
        placeholder={t("linear:queryPlaceholder")}
        aria-invalid={Boolean(error)}
        aria-describedby={error ? errorId : undefined}
      />
      {error && <SettingsFieldError id={errorId}>{error}</SettingsFieldError>}
    </div>
  );
}

// Not a match condition: it holds back matched issues until Linear reports
// every blocker as completed, so it survives a team change.
function RequireBlockersDoneField({ form, setForm }: { form: FormState; setForm: FormSetter }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center justify-between gap-4">
      <div className="space-y-1.5">
        <Label htmlFor="linear-watch-require-blockers-done">
          {t("linear:requireBlockersDone")}
        </Label>
        <p className="text-xs text-muted-foreground">{t("linear:requireBlockersDoneHelp")}</p>
      </div>
      <Switch
        id="linear-watch-require-blockers-done"
        data-testid="linear-watch-require-blockers-done"
        checked={form.requireBlockersDone}
        onCheckedChange={(v) => setForm((p) => ({ ...p, requireBlockersDone: v }))}
        className="shrink-0 cursor-pointer [@media(pointer:coarse)]:after:-inset-y-[15px]"
      />
    </div>
  );
}
