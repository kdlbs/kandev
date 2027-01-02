"use client";

import { useId, type Dispatch, type SetStateAction } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Label } from "@kandev/ui/label";
import { Textarea } from "@kandev/ui/textarea";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { SettingsFieldError } from "@/components/settings/settings-error";

export const REVIEW_QUERY_TEMPLATES = {
  meAndTeams: "type:pr state:open review-requested:@me -is:draft",
  me: "type:pr state:open user-review-requested:@me -is:draft",
} as const;

export function ReviewWatchQueryField<T extends { customQuery: string }>({
  form,
  setForm,
  error,
}: {
  form: T;
  setForm: Dispatch<SetStateAction<T>>;
  error?: string;
}) {
  const { t } = useTranslation();
  const errorId = useId();
  const queryId = useId();
  const current = form.customQuery.trim();
  const isMeAndTeams = current === REVIEW_QUERY_TEMPLATES.meAndTeams;
  const isMe = current === REVIEW_QUERY_TEMPLATES.me;

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between">
        <Label htmlFor={queryId}>{t("github:searchQuery")}</Label>
        <div className="flex items-center gap-1.5">
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  type="button"
                  variant={isMeAndTeams ? "default" : "secondary"}
                  size="sm"
                  className="h-6 px-2 text-xs cursor-pointer"
                  onClick={() =>
                    setForm((prev) => ({
                      ...prev,
                      customQuery: REVIEW_QUERY_TEMPLATES.meAndTeams,
                    }))
                  }
                >
                  {t("github:meMyTeams")}
                </Button>
              </TooltipTrigger>
              <TooltipContent className="max-w-xs text-xs">
                {t("github:prsWhereYouOrAnyOf")}
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  type="button"
                  variant={isMe ? "default" : "secondary"}
                  size="sm"
                  className="h-6 px-2 text-xs cursor-pointer"
                  onClick={() =>
                    setForm((prev) => ({ ...prev, customQuery: REVIEW_QUERY_TEMPLATES.me }))
                  }
                >
                  {t("github:me")}
                </Button>
              </TooltipTrigger>
              <TooltipContent className="max-w-xs text-xs">
                {t("github:onlyPrsWhereYouAreExplicitly")}
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
      </div>
      <Textarea
        id={queryId}
        value={form.customQuery}
        onChange={(e) => setForm((prev) => ({ ...prev, customQuery: e.target.value }))}
        placeholder={t("github:queryExample", { query: "type:pr state:open review-requested:@me" })}
        rows={1}
        className="font-mono text-xs resize-y"
        aria-invalid={Boolean(error)}
        aria-describedby={error ? errorId : undefined}
      />
      <p className="text-xs text-muted-foreground">
        {t("github:githubSearchQuerySupportsFullGithub")}
      </p>
      {error && <SettingsFieldError id={errorId}>{error}</SettingsFieldError>}
    </div>
  );
}
