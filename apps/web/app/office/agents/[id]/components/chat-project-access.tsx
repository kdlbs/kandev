"use client";

import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import { useTranslation } from "react-i18next";
import type { useChatProjectAccess } from "@/hooks/domains/office/use-chat-project-access";

type Props = {
  access: ReturnType<typeof useChatProjectAccess>;
  saving: boolean;
};

export function ChatProjectAccess({ access, saving }: Props) {
  const { t } = useTranslation();
  const { projects, selected, toggle, failed } = access;
  if (projects.length === 0) return null;

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-sm">{t("office:chatProjectAccess")}</CardTitle>
        <p className="text-xs text-muted-foreground">{t("office:chatProjectAccessDescription")}</p>
      </CardHeader>
      <CardContent className="space-y-3">
        {failed && (
          <p role="alert" className="text-sm text-destructive">
            {t("office:chatProjectAccessLoadFailed")}
          </p>
        )}
        {projects.map((project) => (
          <div key={project.id} className="flex items-center justify-between gap-4">
            <Label
              htmlFor={"chat-project-" + project.id}
              className="flex-1 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            >
              {project.name}
            </Label>
            <Switch
              id={"chat-project-" + project.id}
              checked={selected?.includes(project.id) ?? false}
              disabled={!selected || saving}
              onCheckedChange={(enabled) => toggle(project.id, enabled)}
            />
          </div>
        ))}
      </CardContent>
    </Card>
  );
}
