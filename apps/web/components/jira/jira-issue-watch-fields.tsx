"use client";

import { useId, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { IconInfoCircle } from "@tabler/icons-react";
import { Label } from "@kandev/ui/label";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { SettingsFieldError } from "@/components/settings/settings-error";
import { SettingsPromptEditor } from "@/components/settings/settings-prompt-editor";
import { jiraIssueWatchPlaceholders } from "./jira-issue-watch-placeholders";

export type WatchSelectItem = { id: string; label: string; icon?: React.ReactNode };

export function WatchSelectField(props: {
  label: string;
  description?: string;
  value: string;
  onChange: (v: string) => void;
  placeholder: string;
  items: WatchSelectItem[];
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

function PlaceholdersHelp() {
  const { t } = useTranslation();
  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>
          <IconInfoCircle className="h-3.5 w-3.5 text-muted-foreground/50 hover:text-muted-foreground cursor-help shrink-0" />
        </TooltipTrigger>
        <TooltipContent className="max-w-xs" align="start">
          <p className="text-xs font-medium mb-1">{t("jira:availablePlaceholders")}</p>
          <ul className="text-xs space-y-0.5">
            {jiraIssueWatchPlaceholders(t).map((p) => (
              <li key={p.key}>
                <code className="text-[10px] bg-white/15 px-1 rounded">{`{{${p.key}}}`}</code>{" "}
                <span className="opacity-70">{p.description}</span>
              </li>
            ))}
          </ul>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}

export function WatchPromptField({
  value,
  onChange,
  error,
}: {
  value: string;
  onChange: (v: string) => void;
  error?: string;
}) {
  const { t } = useTranslation();
  const errorId = useId();
  const placeholders = useMemo(() => jiraIssueWatchPlaceholders(t), [t]);
  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-1.5">
        <Label>{t("jira:taskPrompt")}</Label>
        <PlaceholdersHelp />
      </div>
      <div role="group" aria-describedby={error ? errorId : undefined}>
        <SettingsPromptEditor
          value={value}
          onChange={onChange}
          placeholders={placeholders}
          promptReferences
          ariaLabel={t("jira:taskPrompt")}
          testId="jira-issue-watch-prompt-editor"
          help={
            <p className="text-xs text-muted-foreground">
              {t("jira:promptFieldHelp", { token: "{{" })}
            </p>
          }
        />
      </div>
      {error && <SettingsFieldError id={errorId}>{error}</SettingsFieldError>}
    </div>
  );
}
