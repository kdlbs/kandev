"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { IconPlus, IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { CardContent } from "@kandev/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsSection } from "@/components/settings/settings-section";
import { SettingsPromptEditor } from "@/components/settings/settings-prompt-editor";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { useToast } from "@/components/toast-provider";
import { useGitLabActionPresets } from "@/hooks/domains/gitlab/use-gitlab-action-presets";
import type { GitLabActionPreset, GitLabActionPresets } from "@/lib/types/gitlab";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { QuickActionRow, type QuickActionIconChoice } from "@/components/settings/quick-action-row";
import { iconForIntegrationPreset } from "@/components/integrations/integration-preset-icons";

function actionPromptPlaceholders(t: TFunction) {
  return [
    {
      key: "url",
      description: t("gitlab:placeholderActionUrl"),
      example: "https://gitlab.com/org/repo/-/merge_requests/42",
      executor_types: [],
    },
    {
      key: "title",
      description: t("gitlab:placeholderActionTitle"),
      example: "Fix login page crash",
      executor_types: [],
    },
  ];
}

// `label` is PERSISTED to workspace settings as part of `GitLabActionPreset`, and
// the row below is immediately editable, so it must stay locale-neutral: a preset
// seeded in one locale and saved unedited would keep that locale's text forever.
// Same contract as `newPreset` in components/github/action-presets-section.tsx.
function newPreset(): GitLabActionPreset {
  // i18n-exempt: persisted, editable preset label. See the comment above.
  return {
    id: `preset_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 7)}`,
    label: "New action",
    hint: "",
    icon: "sparkle",
    prompt_template: "",
  };
}

const GITLAB_ICON_CHOICES: readonly QuickActionIconChoice[] = [
  { key: "eye", icon: iconForIntegrationPreset("eye"), labelKey: "gitlab:presetIconEye" },
  {
    key: "message",
    icon: iconForIntegrationPreset("message"),
    labelKey: "gitlab:presetIconMessage",
  },
  { key: "tool", icon: iconForIntegrationPreset("tool"), labelKey: "gitlab:presetIconTool" },
  { key: "code", icon: iconForIntegrationPreset("code"), labelKey: "gitlab:presetIconCode" },
  { key: "search", icon: iconForIntegrationPreset("search"), labelKey: "gitlab:presetIconSearch" },
  { key: "bug", icon: iconForIntegrationPreset("bug"), labelKey: "gitlab:presetIconBug" },
  {
    key: "sparkle",
    icon: iconForIntegrationPreset("sparkle"),
    labelKey: "gitlab:presetIconSparkle",
  },
  { key: "check", icon: iconForIntegrationPreset("check"), labelKey: "gitlab:presetIconCheck" },
];

function PresetList({
  presets,
  baseline,
  onChange,
  addLabel,
}: {
  presets: GitLabActionPreset[];
  baseline: GitLabActionPreset[];
  onChange: (next: GitLabActionPreset[]) => void;
  addLabel: string;
}) {
  const { t } = useTranslation();
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const placeholders = useMemo(() => actionPromptPlaceholders(t), [t]);
  const patch = (index: number, change: Partial<GitLabActionPreset>) =>
    onChange(
      presets.map((preset, current) => (current === index ? { ...preset, ...change } : preset)),
    );
  const add = () => {
    const created = newPreset();
    onChange([...presets, created]);
    setExpandedId(created.id);
  };
  return (
    <div className="space-y-2">
      {presets.map((preset, index) => (
        <QuickActionRow
          key={preset.id}
          preset={preset}
          baseline={baseline.find((candidate) => candidate.id === preset.id)}
          expanded={expandedId === preset.id}
          onToggle={() => setExpandedId((id) => (id === preset.id ? null : preset.id))}
          onPatch={(change) => patch(index, change)}
          onRemove={() => onChange(presets.filter((_, current) => current !== index))}
          iconChoices={GITLAB_ICON_CHOICES}
          labels={{
            icon: t("gitlab:icon"),
            label: t("gitlab:label"),
            labelAria: t("gitlab:actionLabel", { index: index + 1 }),
            hint: t("gitlab:hint"),
            hintAria: t("gitlab:actionHint", { index: index + 1 }),
            hintPlaceholder: t("gitlab:shortHint"),
            editPrompt: t("gitlab:editPrompt"),
            hidePrompt: t("gitlab:hidePrompt"),
            remove: t("gitlab:remove", { label: preset.label }),
          }}
          prompt={
            <div className="px-2 pb-2">
              <SettingsPromptEditor
                ariaLabel={t("gitlab:actionPrompt", { index: index + 1 })}
                value={preset.prompt_template}
                onChange={(value) => patch(index, { prompt_template: value })}
                placeholders={placeholders}
                promptReferences
                testId={`gitlab-action-prompt-editor-${preset.id}`}
              />
            </div>
          }
        />
      ))}
      <Button
        type="button"
        variant="outline"
        className={settingsActionClassName("w-full cursor-pointer sm:w-auto")}
        onClick={add}
      >
        <IconPlus className="h-4 w-4" />
        {addLabel}
      </Button>
    </div>
  );
}

function usePresetDrafts(presets: GitLabActionPresets | null | undefined) {
  const [mr, setMR] = useState<GitLabActionPreset[]>([]);
  const [issue, setIssue] = useState<GitLabActionPreset[]>([]);
  const [baseline, setBaseline] = useState({ mr, issue });
  const dirty = useMemo(
    () => JSON.stringify({ mr, issue }) !== JSON.stringify(baseline),
    [baseline, issue, mr],
  );
  useEffect(() => {
    if (!presets || dirty) return;
    setMR(presets.mr);
    setIssue(presets.issue);
    setBaseline({ mr: presets.mr, issue: presets.issue });
  }, [dirty, presets]);
  return { mr, issue, setMR, setIssue, baseline, setBaseline, dirty };
}

function quickActionInvalidFields(
  presets: GitLabActionPreset[],
  kind: "mr" | "issue",
  t: TFunction,
) {
  return presets.flatMap((preset) => {
    const fields: Array<{ elementId: string; message: string }> = [];
    if (!preset.label.trim()) {
      fields.push({
        elementId: `quick-action-label-${preset.id}`,
        message: t("gitlab:everyQuickActionNeedsALabel"),
      });
    }
    if (!preset.prompt_template.trim()) {
      fields.push({
        elementId: `${kind}-action-prompt-editor-${preset.id}`,
        message: t("gitlab:everyQuickActionNeedsALabel"),
      });
    }
    return fields;
  });
}

export function validActionPresets(presets: GitLabActionPreset[]): boolean {
  return presets.every(
    (preset) => Boolean(preset.label.trim()) && Boolean(preset.prompt_template.trim()),
  );
}

function ResetQuickActionsButton({ loading, onClick }: { loading: boolean; onClick: () => void }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      className={settingsActionClassName("cursor-pointer")}
      disabled={loading}
      aria-label={t("gitlab:resetQuickActionsToDefaults")}
      onClick={onClick}
    >
      <IconRefresh className="h-4 w-4" /> {t("common:reset")}
    </Button>
  );
}

export function GitLabActionPresetsSection({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const { presets, loading, update, reset } = useGitLabActionPresets(workspaceId);
  const drafts = usePresetDrafts(presets);
  const { toast } = useToast();
  const save = useCallback(async () => {
    try {
      const result = await update({ mr: drafts.mr, issue: drafts.issue });
      if (result) drafts.setBaseline({ mr: result.mr, issue: result.issue });
      toast({ description: t("gitlab:gitlabQuickActionsSaved"), variant: "success" });
    } catch (error) {
      toast({
        description: error instanceof Error ? error.message : t("gitlab:failedToSaveQuickActions"),
        variant: "error",
      });
      throw error;
    }
  }, [drafts, t, toast, update]);
  const discard = useCallback(() => {
    drafts.setMR(drafts.baseline.mr);
    drafts.setIssue(drafts.baseline.issue);
  }, [drafts]);
  const valid = validActionPresets(drafts.mr) && validActionPresets(drafts.issue);
  const invalidFields = [
    ...(!validActionPresets(drafts.mr) ? quickActionInvalidFields(drafts.mr, "mr", t) : []),
    ...(!validActionPresets(drafts.issue)
      ? quickActionInvalidFields(drafts.issue, "issue", t)
      : []),
  ];
  useSettingsSaveContributor({
    id: `gitlab-action-presets:${workspaceId}`,
    revision: JSON.stringify([drafts.mr, drafts.issue]),
    isDirty: drafts.dirty,
    canSave: !loading && valid,
    invalidReason: valid ? undefined : t("gitlab:everyQuickActionNeedsALabel"),
    invalidFields,
    save,
    discard,
  });
  const resetDefaults = async () => {
    try {
      const result = await reset();
      if (result) {
        drafts.setMR(result.mr);
        drafts.setIssue(result.issue);
        drafts.setBaseline({ mr: result.mr, issue: result.issue });
      }
      toast({ description: t("gitlab:gitlabQuickActionsReset"), variant: "success" });
    } catch (error) {
      toast({
        description: error instanceof Error ? error.message : t("gitlab:failedToResetQuickActions"),
        variant: "error",
      });
    }
  };
  return (
    <SettingsSection
      framed={false}
      title={t("gitlab:quickActions")}
      description={t("gitlab:taskPromptsShownOnTheGitlab")}
      action={<ResetQuickActionsButton loading={loading} onClick={() => void resetDefaults()} />}
    >
      <SettingsCard isDirty={drafts.dirty}>
        <CardContent className="pt-4">
          <Tabs defaultValue="mr">
            <TabsList className="w-full sm:w-auto">
              <TabsTrigger value="mr" className="flex-1 cursor-pointer sm:flex-none">
                {t("gitlab:mergeRequests")}
              </TabsTrigger>
              <TabsTrigger value="issue" className="flex-1 cursor-pointer sm:flex-none">
                {t("gitlab:issues")}
              </TabsTrigger>
            </TabsList>
            <TabsContent value="mr">
              <PresetList
                presets={drafts.mr}
                baseline={drafts.baseline.mr}
                onChange={drafts.setMR}
                addLabel={t("gitlab:addMrAction")}
              />
            </TabsContent>
            <TabsContent value="issue">
              <PresetList
                presets={drafts.issue}
                baseline={drafts.baseline.issue}
                onChange={drafts.setIssue}
                addLabel={t("gitlab:addIssueAction")}
              />
            </TabsContent>
          </Tabs>
        </CardContent>
      </SettingsCard>
    </SettingsSection>
  );
}
