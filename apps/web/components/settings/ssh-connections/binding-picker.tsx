"use client";
import { connectionTestDescription } from "./connection-test-result";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "../settings-control";
import { useTranslation } from "react-i18next";
import type { useSSHConnections } from "@/hooks/domains/settings/use-ssh-connections";
import { ConnectionPicker } from "./picker";
import { connectionEndpoint, connectionState } from "./connection-presentation";

export function BindingPicker({
  selected,
  manager,
  busy,
  onChange,
}: {
  selected: string;
  manager: ReturnType<typeof useSSHConnections>;
  busy: boolean;
  onChange: (id: string) => void;
}) {
  const { t, i18n } = useTranslation();
  return (
    <ConnectionPicker
      id="managed-executor-connection"
      label={t("settings:sshManager.binding.connection")}
      value={selected}
      disabled={busy || manager.busy}
      onChange={onChange}
      options={[
        { value: "", label: t("settings:sshManager.selectConnection") },
        ...(selected &&
        manager.loaded &&
        !manager.routes.some((item) => item.destination.id === selected)
          ? [{ value: selected, label: t("settings:unavailable"), disabled: true }]
          : []),
        ...manager.routes
          .toSorted(
            (a, b) =>
              Number(b.destination.verified_route === b.stamp) -
              Number(a.destination.verified_route === a.stamp),
          )
          .map((item) => ({
            value: item.destination.id,
            label: item.destination.name,
            description: [
              connectionEndpoint(item.destination),
              connectionTestDescription(item, t, i18n?.language),
            ]
              .filter(Boolean)
              .join(" · "),
            reason: t(`settings:sshManager.ui.states.${connectionState(item, manager.identities)}`),
          })),
      ]}
    />
  );
}

export function BindingCollectionState({
  manager,
  disabled,
  onNew,
}: {
  manager: ReturnType<typeof useSSHConnections>;
  disabled: boolean;
  onNew: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Button
        type="button"
        variant={manager.loaded && !manager.routes.length ? "default" : "outline"}
        className={settingsActionClassName("max-md:w-full")}
        disabled={disabled}
        onClick={onNew}
      >
        {t("settings:sshManager.newConnection")}
      </Button>
      {manager.loaded && !manager.routes.length && (
        <p className="text-sm text-muted-foreground">{t("settings:sshManager.emptyConnections")}</p>
      )}
      {!manager.loaded && manager.error && (
        <Button
          type="button"
          variant="outline"
          onClick={() => void manager.reload().catch(() => undefined)}
        >
          {t("settings:retryDestinations")}
        </Button>
      )}
    </>
  );
}
