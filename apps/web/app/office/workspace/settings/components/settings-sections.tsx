"use client";

import { IconUpload, IconDeviceFloppy } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Switch } from "@kandev/ui/switch";
import { useTranslation } from "react-i18next";
import type { ChangeEvent, ReactNode, RefObject } from "react";
import Image from "@/components/routing/app-image";
import { SettingsRow } from "@/components/settings/settings-group";

function SettingCard({ children }: { children: ReactNode }) {
  return <div className="rounded-lg border border-border p-4 space-y-4">{children}</div>;
}

function ToggleRow({
  id,
  label,
  description,
  checked,
  onCheckedChange,
}: {
  id: string;
  label: string;
  description?: string;
  checked: boolean;
  onCheckedChange: (value: boolean) => void;
}) {
  return (
    <SettingsRow
      label={label}
      description={description}
      controlId={id}
      touchTarget="switch"
      control={
        <Switch
          id={id}
          checked={checked}
          onCheckedChange={onCheckedChange}
          className="cursor-pointer"
        />
      }
    />
  );
}

export function AppearanceSection({
  name,
  description,
  logoPreview,
  initial,
  fileInputRef,
  onNameChange,
  onDescriptionChange,
  onLogoChange,
}: {
  name: string;
  description: string;
  logoPreview: string | null;
  initial: string;
  fileInputRef: RefObject<HTMLInputElement | null>;
  onNameChange: (value: string) => void;
  onDescriptionChange: (value: string) => void;
  onLogoChange: (event: ChangeEvent<HTMLInputElement>) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingCard>
      <div className="flex items-center gap-4">
        <div className="h-14 w-14 rounded-xl bg-primary text-primary-foreground flex items-center justify-center text-lg font-semibold shrink-0 overflow-hidden">
          {logoPreview ? (
            <Image
              src={logoPreview}
              alt={t("office:logo")}
              width={56}
              height={56}
              className="h-full w-full object-cover"
              unoptimized
            />
          ) : (
            initial
          )}
        </div>
        <div className="flex-1 min-w-0">
          <p className="text-sm text-muted-foreground mb-2">{t("office:logo")}</p>
          <Button
            variant="outline"
            size="sm"
            className="cursor-pointer"
            onClick={() => fileInputRef.current?.click()}
          >
            <IconUpload className="h-3.5 w-3.5 mr-1.5" />
            {t("office:uploadLogo")}
          </Button>
          <input
            ref={fileInputRef}
            type="file"
            accept="image/*"
            onChange={onLogoChange}
            className="hidden"
          />
        </div>
      </div>
      <div>
        <label className="text-sm text-muted-foreground">{t("office:name")}</label>
        <Input
          value={name}
          onChange={(event) => onNameChange(event.target.value)}
          placeholder={t("office:workspaceName")}
          className="mt-1"
        />
      </div>
      <div>
        <label className="text-sm text-muted-foreground">{t("office:description")}</label>
        <Input
          value={description}
          onChange={(event) => onDescriptionChange(event.target.value)}
          placeholder={t("office:optionalDescription")}
          className="mt-1"
        />
      </div>
    </SettingCard>
  );
}

export function PermissionsSection({
  approvalNewAgents,
  approvalTaskCompletion,
  approvalSkillChanges,
  dirty,
  saving,
  onApprovalNewAgentsChange,
  onApprovalTaskCompletionChange,
  onApprovalSkillChangesChange,
  onSave,
}: {
  approvalNewAgents: boolean;
  approvalTaskCompletion: boolean;
  approvalSkillChanges: boolean;
  dirty: boolean;
  saving: boolean;
  onApprovalNewAgentsChange: (value: boolean) => void;
  onApprovalTaskCompletionChange: (value: boolean) => void;
  onApprovalSkillChangesChange: (value: boolean) => void;
  onSave: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingCard>
      <ToggleRow
        id="office-approval-new-agents"
        label={t("office:requireApprovalForNewAgents")}
        description={t("office:newAgentHiresMustBeApproved")}
        checked={approvalNewAgents}
        onCheckedChange={onApprovalNewAgentsChange}
      />
      <ToggleRow
        id="office-approval-task-completion"
        label={t("office:requireApprovalForTaskCompletion")}
        description={t("office:tasksMustBeReviewedBeforeThey")}
        checked={approvalTaskCompletion}
        onCheckedChange={onApprovalTaskCompletionChange}
      />
      <ToggleRow
        id="office-approval-skill-changes"
        label={t("office:requireApprovalForSkillChanges")}
        description={t("office:agentCreatedSkillsMustBeApproved")}
        checked={approvalSkillChanges}
        onCheckedChange={onApprovalSkillChangesChange}
      />
      {dirty && (
        <div className="flex justify-end pt-2">
          <Button size="sm" onClick={onSave} disabled={saving} className="cursor-pointer">
            <IconDeviceFloppy className="h-4 w-4 mr-1.5" />
            {saving ? t("office:saving") : t("common:save")}
          </Button>
        </div>
      )}
    </SettingCard>
  );
}

export function RecoverySection({
  lookbackHours,
  dirty,
  saving,
  onLookbackChange,
  onSave,
}: {
  lookbackHours: number;
  dirty: boolean;
  saving: boolean;
  onLookbackChange: (value: number) => void;
  onSave: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingCard>
      <SettingsRow
        label={t("office:recoveryLookbackWindow")}
        description={t("office:howFarBackToLookFor")}
        controlId="office-recovery-lookback-hours"
        control={
          <div className="flex items-center gap-2">
            <Input
              id="office-recovery-lookback-hours"
              type="number"
              min={1}
              max={720}
              value={lookbackHours}
              onChange={(event) => {
                const value = parseInt(event.target.value, 10);
                if (!isNaN(value)) onLookbackChange(value);
              }}
              className="w-20 text-right"
            />
            <span className="text-sm text-muted-foreground">{t("office:hours")}</span>
          </div>
        }
      />
      {dirty && (
        <div className="flex justify-end pt-2">
          <Button size="sm" onClick={onSave} disabled={saving} className="cursor-pointer">
            <IconDeviceFloppy className="h-4 w-4 mr-1.5" />
            {saving ? t("office:saving") : t("common:save")}
          </Button>
        </div>
      )}
    </SettingCard>
  );
}
