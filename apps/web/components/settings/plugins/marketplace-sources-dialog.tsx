"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconTrash } from "@tabler/icons-react";
import { toast } from "@/lib/toast/sonner";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { Input } from "@kandev/ui/input";
import { Switch } from "@kandev/ui/switch";
import { Badge } from "@kandev/ui/badge";
import {
  addMarketplaceSource,
  deleteMarketplaceSource,
  updateMarketplaceSource,
} from "@/lib/api/domains/marketplace-api";
import type { MarketplaceSource } from "@/lib/types/plugins";
import { controlSizingClassName } from "@kandev/ui/control-sizing";

type MarketplaceSourcesDialogProps = {
  open: boolean;
  sources: MarketplaceSource[];
  onOpenChange: (open: boolean) => void;
  onChanged: () => void;
};

/**
 * Manage marketplace sources: the built-in kandev source (toggle only) plus
 * operator-added team/corporate registries (add / toggle / delete). Every
 * mutation calls onChanged so the catalog re-fetches.
 */
export function MarketplaceSourcesDialog({
  open,
  sources,
  onOpenChange,
  onChanged,
}: MarketplaceSourcesDialogProps) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid="marketplace-sources-dialog"
        data-layout="contained"
        className="max-h-[calc(100dvh-2rem)] max-w-[calc(100vw-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] overflow-hidden"
      >
        <DialogHeader>
          <DialogTitle>{t("plugins:marketplaceSources")}</DialogTitle>
          <DialogDescription>
            {/* `index.json` is the document name a source must serve. */}
            {t("plugins:marketplaceSourcesDescription", { document: "index.json" })}
          </DialogDescription>
        </DialogHeader>

        <div
          data-testid="marketplace-sources-list"
          className="min-h-0 min-w-0 space-y-2 overflow-x-hidden overflow-y-auto overscroll-contain"
        >
          {sources.map((source) => (
            <SourceItem key={source.id} source={source} onChanged={onChanged} />
          ))}
        </div>

        <AddSourceForm onChanged={onChanged} />
      </DialogContent>
    </Dialog>
  );
}

function SourceItem({ source, onChanged }: { source: MarketplaceSource; onChanged: () => void }) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const [approval, setApproval] = useState<{ url: string; revision: string } | null>(null);

  const toggle = async (enabled: boolean, revision?: string) => {
    setBusy(true);
    try {
      await updateMarketplaceSource(source.id, revision ? { enabled, revision } : { enabled });
      setApproval(null);
      onChanged();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("plugins:failedToUpdateSource"));
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    try {
      await deleteMarketplaceSource(source.id);
      onChanged();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("plugins:failedToRemoveSource"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      data-testid={`marketplace-source-${source.id}`}
      className="grid gap-3 rounded-md border border-border/60 p-3"
    >
      <div className="flex items-center justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="text-sm font-medium truncate">{source.name}</span>
            {source.builtin && (
              <Badge variant="outline" className="text-[10px]">
                {t("plugins:sourceOfficial")}
              </Badge>
            )}
            {source.healthy === false && (
              <Badge variant="destructive" className="text-[10px]">
                {t("plugins:sourceUnreachable")}
              </Badge>
            )}
          </div>
          <span className="text-xs text-muted-foreground truncate block">{source.url}</span>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          {source.approval_required ? (
            <Button
              type="button"
              variant="outline"
              disabled={busy || !source.revision}
              onClick={() => {
                if (source.revision) setApproval({ url: source.url, revision: source.revision });
              }}
            >
              {t("plugins:marketplaceReviewSourceApproval")}
            </Button>
          ) : (
            <Switch
              checked={source.enabled}
              disabled={busy}
              onCheckedChange={(enabled) => void toggle(enabled)}
            />
          )}
          {!source.builtin && (
            <Button
              variant="ghost"
              size="icon"
              disabled={busy}
              onClick={remove}
              className={controlSizingClassName("icon", "cursor-pointer")}
              aria-label={t("plugins:removeSource", { name: source.name })}
            >
              <IconTrash className="h-4 w-4" />
            </Button>
          )}
        </div>
      </div>
      {approval && (
        <SourceApprovalDetails
          url={approval.url}
          busy={busy}
          onCancel={() => setApproval(null)}
          onConfirm={() => void toggle(true, approval.revision)}
        />
      )}
    </div>
  );
}

function SourceApprovalDetails({
  url,
  busy,
  onCancel,
  onConfirm,
}: {
  url: string;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid min-w-0 gap-2 rounded-md border p-3">
      <p className="text-sm">{t("plugins:marketplaceSourceApprovalWarning")}</p>
      <code className="break-all text-xs">{url}</code>
      <div className="flex flex-wrap gap-2">
        <Button type="button" disabled={busy} onClick={onConfirm}>
          {t("plugins:marketplaceApproveSource")}
        </Button>
        <Button type="button" variant="outline" disabled={busy} onClick={onCancel}>
          {t("common:cancel")}
        </Button>
      </div>
    </div>
  );
}

function AddSourceForm({ onChanged }: { onChanged: () => void }) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    if (!url.trim()) return;
    setBusy(true);
    try {
      await addMarketplaceSource(name.trim(), url.trim());
      setName("");
      setUrl("");
      onChanged();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("plugins:failedToAddSource"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      data-testid="marketplace-add-source-form"
      className="space-y-2 border-t border-border/60 pt-3"
    >
      <Input
        placeholder={t("plugins:sourceNamePlaceholder")}
        value={name}
        onChange={(e) => setName(e.target.value)}
        className={controlSizingClassName("standard")}
        data-testid="marketplace-add-source-name"
      />
      <div className="flex items-center gap-2">
        <Input
          placeholder={t("plugins:sourceUrlPlaceholder")}
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          className={controlSizingClassName("standard")}
          data-testid="marketplace-add-source-url"
        />
        <Button
          disabled={busy || !url.trim()}
          onClick={submit}
          className={controlSizingClassName("standard", "cursor-pointer shrink-0")}
          data-testid="marketplace-add-source-submit"
        >
          {t("plugins:add")}
        </Button>
      </div>
    </div>
  );
}
