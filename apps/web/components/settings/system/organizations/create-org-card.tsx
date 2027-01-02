"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { SettingsField } from "@/components/settings/settings-field";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

type CreateOrgCardProps = {
  busy: boolean;
  onCreate: (name: string, onDone: () => void) => void;
};

export function CreateOrgCard({ busy, onCreate }: CreateOrgCardProps) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  return (
    <div className="space-y-3 py-2">
      <div className="space-y-1">
        <p className="text-sm font-medium text-foreground">{t("orgs:createTitle")}</p>
        <p className="text-sm text-muted-foreground">{t("orgs:createDescription")}</p>
      </div>
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          if (name.trim()) onCreate(name.trim(), () => setName(""));
        }}
      >
        <SettingsField
          className="min-w-56 flex-1"
          label={t("orgs:nameLabel")}
          labelProps={{ htmlFor: "new-org-name" }}
        >
          <Input
            id="new-org-name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder={t("orgs:namePlaceholder")}
            className={settingsControlClassName("w-full")}
          />
        </SettingsField>
        <Button
          type="submit"
          className={settingsActionClassName("cursor-pointer")}
          disabled={busy || !name.trim()}
        >
          <IconPlus className="size-4" aria-hidden />
          {t("orgs:create")}
        </Button>
      </form>
    </div>
  );
}
