import type { TFunction } from "i18next";
import { orgSecretLabel } from "@/lib/secrets-metadata";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { SecretListItem } from "@/lib/types/http-secrets";

const EMPTY_SECRET = "__mcp_no_secret__";
const OPTION_CLASS = "max-md:min-h-11 [@media(any-pointer:coarse)]:min-h-11";

export function MCPSecretSelect({
  id,
  value,
  items,
  loading,
  failed = false,
  onChange,
}: {
  id: string;
  value: string;
  items: SecretListItem[];
  loading: boolean;
  failed?: boolean;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  const selected = items.find((item) => item.id === value);
  const none = t("executors:none");
  const missing = t("executors:missingSecretReference");
  const hasPolicy = hasSecretPolicy(selected);
  const selectedLabel = selected?.name ?? (value ? missing : none);
  return (
    <div className="min-w-0 space-y-1">
      {failed && (
        <p role="alert" className="text-xs text-destructive">
          {t("settings:orgSecretLoadFailed")}
        </p>
      )}
      {loading && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("settings:loadingSecrets")}
        </p>
      )}
      <Select
        value={value || EMPTY_SECRET}
        onValueChange={(next) => onChange(next === EMPTY_SECRET ? "" : next)}
      >
        <SelectTrigger
          id={id}
          disabled={loading || failed}
          aria-describedby={hasPolicy ? `${id}-policy` : undefined}
          className={controlSizingClassName(
            "standard",
            "min-w-0 w-full cursor-pointer *:data-[slot=select-value]:min-w-0",
          )}
        >
          <SelectValue>
            <span className="min-w-0 truncate" title={selectedLabel}>
              {selectedLabel}
            </span>
          </SelectValue>
        </SelectTrigger>
        <SelectContent position="popper" className="max-w-[calc(100vw-2rem)]">
          <SelectItem value={EMPTY_SECRET} className={OPTION_CLASS}>
            {none}
          </SelectItem>
          {value && !selected && (
            <SelectItem value={value} className={OPTION_CLASS}>
              {missing}
            </SelectItem>
          )}
          {items.map((item) => (
            <SelectItem
              key={item.id}
              value={item.id}
              description={metadata(t, item)}
              className={OPTION_CLASS}
            >
              <span className="min-w-0 whitespace-normal wrap-anywhere">{item.name}</span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {hasPolicy && selected && (
        <p id={`${id}-policy`} className="text-xs text-muted-foreground wrap-anywhere">
          {metadata(t, selected)}
        </p>
      )}
    </div>
  );
}

function metadata(t: TFunction, item: SecretListItem) {
  if (item.owner_kind === "org") return orgSecretLabel(t, item);
  if (item.owner_kind === "workspace") {
    const policy =
      item.use_policy === "collaborators"
        ? t("settings:sharedSecretOwnerAndCollaborators")
        : t("settings:sharedSecretOwnerOnly");
    return `${t("settings:sharedSecretBadge")} / ${policy}`;
  }
  return item.scope === "workspace"
    ? t("workspaces:workspaceSecretScope")
    : t("workspaces:globalSecretScope");
}

function hasSecretPolicy(item?: SecretListItem) {
  return Boolean(item && (item.owner_kind === "workspace" || item.owner_kind === "org"));
}
