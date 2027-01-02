"use client";

import { CardContent } from "@kandev/ui/card";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsPageHeader } from "@/components/settings/settings-typography";
import {
  SettingsSaveDirtyScope,
  useSettingsSaveContributor,
  type SettingsSaveRevision,
} from "@/components/settings/settings-save-provider";

type SettingsPageTemplateProps = {
  title: string;
  description?: string;
  /**
   * Replaces the default title/description block. For a page that is a *section*
   * of a larger one rather than a page in its own right — the workspace Secrets
   * tab, which heads itself like its five sibling tabs instead of like a
   * top-level settings page. `title` is still required: it names the save
   * contributor.
   */
  header?: React.ReactNode;
  isDirty: boolean;
  cardIsDirty?: boolean;
  saveStatus: "idle" | "loading" | "success" | "error";
  onSave: () => Promise<unknown> | void;
  saveId?: string;
  saveRevision?: SettingsSaveRevision;
  canSave?: boolean;
  invalidReason?: string;
  invalidFields?: { elementId: string; message: string }[];
  onDiscard?: () => void;
  showSaveButton?: boolean;
  showPageChrome?: boolean;
  contentFrame?: "card" | "none";
  children: React.ReactNode;
  deleteSection?: React.ReactNode;
};

export function SettingsPageTemplate({
  title,
  description,
  header,
  isDirty,
  cardIsDirty = isDirty,
  onSave,
  saveId,
  saveRevision = 0,
  canSave = true,
  invalidReason,
  invalidFields,
  onDiscard,
  showSaveButton = true,
  showPageChrome = true,
  contentFrame = "card",
  children,
  deleteSection,
}: SettingsPageTemplateProps) {
  useSettingsSaveContributor({
    id: saveId ?? `settings-page:${title}`,
    revision: saveRevision,
    isDirty: showSaveButton && isDirty,
    canSave,
    invalidReason,
    invalidFields,
    save: async () => {
      await onSave();
    },
    discard: onDiscard ?? (() => undefined),
  });

  return (
    <div className="space-y-8">
      {showPageChrome && (header ?? <SettingsPageHeader title={title} description={description} />)}

      <SettingsSaveDirtyScope>
        {(nestedIsDirty) =>
          contentFrame === "none" ? (
            <div className="min-w-0" data-settings-page-content="true">
              {children}
            </div>
          ) : (
            <SettingsCard isDirty={cardIsDirty || nestedIsDirty}>
              <CardContent>{children}</CardContent>
            </SettingsCard>
          )
        }
      </SettingsSaveDirtyScope>

      {deleteSection}
    </div>
  );
}
