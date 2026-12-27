import type { ReactNode } from "react";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Textarea } from "@kandev/ui/textarea";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import { coerceCatchUpMax } from "../../lib/catch-up-max";
import type { DraftState } from "./routine-detail-types";

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="space-y-1.5">
      <Label>{label}</Label>
      {children}
    </div>
  );
}

export function DetailGeneralCard({
  draft,
  update,
  agents,
}: {
  draft: DraftState;
  update: (patch: Partial<DraftState>) => void;
  agents: Array<{ id: string; name: string }>;
}) {
  const { t } = useTranslation();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-sm font-medium">{t("office:general")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <BasicGeneralFields draft={draft} update={update} />
        <StatusAndAssigneeFields draft={draft} update={update} agents={agents} />
      </CardContent>
    </Card>
  );
}

function BasicGeneralFields({
  draft,
  update,
}: {
  draft: DraftState;
  update: (patch: Partial<DraftState>) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Field label={t("office:name")}>
        <Input
          value={draft.name}
          onChange={(e) => update({ name: e.target.value })}
          aria-label={t("office:name")}
        />
      </Field>
      <Field label={t("office:description")}>
        <Textarea
          rows={2}
          value={draft.description}
          onChange={(e) => update({ description: e.target.value })}
          aria-label={t("office:description")}
        />
      </Field>
    </>
  );
}

function StatusAndAssigneeFields({
  draft,
  update,
  agents,
}: {
  draft: DraftState;
  update: (patch: Partial<DraftState>) => void;
  agents: Array<{ id: string; name: string }>;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <Field label={t("common:status")}>
        <Select
          value={draft.status ?? ""}
          onValueChange={(v) => update({ status: v as DraftState["status"] })}
        >
          <SelectTrigger className="cursor-pointer" aria-label={t("common:status")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="active" className="cursor-pointer">
              {t("office:routineStatusActive")}
            </SelectItem>
            <SelectItem value="paused" className="cursor-pointer">
              {t("office:routineStatusPaused")}
            </SelectItem>
            <SelectItem value="archived" className="cursor-pointer">
              {t("office:routineStatusArchived")}
            </SelectItem>
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("office:assignee")}>
        <Select
          value={draft.assigneeAgentProfileId}
          onValueChange={(v) => update({ assigneeAgentProfileId: v })}
        >
          <SelectTrigger className="cursor-pointer" aria-label={t("office:assignee")}>
            <SelectValue placeholder={t("office:unassigned")} />
          </SelectTrigger>
          <SelectContent>
            {agents.map((a) => (
              <SelectItem key={a.id} value={a.id} className="cursor-pointer">
                {a.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
    </div>
  );
}

export function DetailRunBehaviorCard({
  draft,
  update,
}: {
  draft: DraftState;
  update: (patch: Partial<DraftState>) => void;
}) {
  const { t } = useTranslation();
  return (
    <Card data-testid="routine-run-behavior">
      <CardHeader>
        <CardTitle className="text-sm font-medium">{t("office:routineRunBehavior")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <PolicyFields draft={draft} update={update} />
        {draft.catchUpPolicy === "summarize_missed" && (
          <Field label={t("office:catchUpMax")}>
            <Input
              type="number"
              min={1}
              value={draft.catchUpMax}
              onChange={(e) => update({ catchUpMax: e.target.value })}
              onBlur={(e) => update({ catchUpMax: String(coerceCatchUpMax(e.target.value)) })}
              aria-label={t("office:catchUpMax")}
            />
          </Field>
        )}
      </CardContent>
    </Card>
  );
}

function PolicyFields({
  draft,
  update,
}: {
  draft: DraftState;
  update: (patch: Partial<DraftState>) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <Field label={t("office:routineIfRunActive")}>
        <Select
          value={draft.concurrencyPolicy}
          onValueChange={(v) => update({ concurrencyPolicy: v })}
        >
          <SelectTrigger className="cursor-pointer" aria-label={t("office:concurrencyPolicy")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="skip_if_active" className="cursor-pointer">
              {t("office:skipIfActive")}
            </SelectItem>
            <SelectItem value="coalesce_if_active" className="cursor-pointer">
              {t("office:coalesceIfActive")}
            </SelectItem>
            <SelectItem value="always_create" className="cursor-pointer">
              {t("office:alwaysCreate")}
            </SelectItem>
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("office:routineIfRunMissed")}>
        <Select value={draft.catchUpPolicy} onValueChange={(v) => update({ catchUpPolicy: v })}>
          <SelectTrigger
            data-testid="routine-catch-up-policy"
            className="w-full cursor-pointer"
            aria-label={t("office:catchUpPolicy")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="summarize_missed" className="cursor-pointer">
              {t("office:summarizeMissed")}
            </SelectItem>
            <SelectItem value="skip_missed" className="cursor-pointer">
              {t("office:skipMissed")}
            </SelectItem>
          </SelectContent>
        </Select>
      </Field>
    </div>
  );
}
