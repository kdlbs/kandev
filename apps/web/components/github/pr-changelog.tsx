"use client";

import { useCallback, useId } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowLeft } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { EntryCategory } from "@/components/release-notes/entry-category";
import { Input } from "@kandev/ui/input";
import { ScrollArea } from "@kandev/ui/scroll-area";
import type {
  PRChangelogFragment,
  PRChangelogView,
} from "@/lib/api/domains/github-pr-changelog-api";
import { usePRChangelog } from "@/hooks/domains/github/use-pr-changelog";
import type { TaskPR } from "@/lib/types/github";

function ChangelogFields({
  fragment,
  update,
}: {
  fragment: PRChangelogFragment;
  update: (fragment: PRChangelogFragment) => void;
}) {
  const { t } = useTranslation("github");
  const media = fragment.media;
  function setMedia(key: "url" | "alt", value: string) {
    const next = { url: media?.url ?? "", alt: media?.alt ?? "", [key]: value };
    update({ ...fragment, media: next.url || next.alt ? next : undefined });
  }
  return (
    <>
      <p className="text-muted-foreground">{t("prChangelogPublic")}</p>
      <label className="block space-y-1">
        <span>{t("prChangelogCategory")}</span>
        <select
          className={controlSizingClassName(
            "standard",
            "block w-full rounded-md border bg-background px-2",
          )}
          value={fragment.category ?? ""}
          onChange={(event) => {
            const category = event.target.value;
            update({
              ...fragment,
              category: category === "warning" || category === "breaking" ? category : undefined,
            });
          }}
        >
          <option value="">{t("prChangelogOrdinary")}</option>
          <option value="warning">{t("system:changelogWarning")}</option>
          <option value="breaking">{t("system:changelogBreaking")}</option>
        </select>
      </label>
      <label className="block space-y-1">
        <span>{t("prChangelogSummary")}</span>
        <Input
          required
          value={fragment.summary ?? ""}
          onChange={(event) => update({ ...fragment, summary: event.target.value })}
        />
      </label>
      <label className="block space-y-1">
        <span>{t("prChangelogMediaURL")}</span>
        <Input
          type="url"
          required={!!media?.alt}
          value={media?.url ?? ""}
          onChange={(event) => setMedia("url", event.target.value)}
        />
      </label>
      {media && (
        <label className="block space-y-1">
          <span>{t("prChangelogMediaAlt")}</span>
          <Input
            required
            value={media.alt}
            onChange={(event) => setMedia("alt", event.target.value)}
          />
        </label>
      )}
    </>
  );
}

function ChangelogNotes({ view }: { view: PRChangelogView }) {
  const { t } = useTranslation("github");
  if (!view.fragment) return view.invalid ? null : <p>{t("prChangelogEmpty")}</p>;
  return (
    <section className="space-y-2">
      <EntryCategory category={view.fragment.category}>{view.fragment.summary}</EntryCategory>
      {view.fragment.media && (
        <img
          className="max-h-64 max-w-full rounded-md object-contain"
          src={view.fragment.media.url}
          alt={view.fragment.media.alt}
          referrerPolicy="no-referrer"
        />
      )}
    </section>
  );
}

type ChangelogState = ReturnType<typeof usePRChangelog>;

function ChangelogLoadState({ state }: { state: ChangelogState }) {
  const { t } = useTranslation("github");
  if (state.busy) return <p role="status">{t("prChangelogLoading")}</p>;
  if (state.error === "disabled") return <p role="status">{t("prChangelogDisabled")}</p>;
  return (
    <div className="space-y-2">
      <p role="alert">{t("prChangelogLoadFailed")}</p>
      <Button variant="outline" onClick={state.refresh}>
        {t("prChangelogRetry")}
      </Button>
    </div>
  );
}

function ChangelogStatus({ state, view }: { state: ChangelogState; view: PRChangelogView }) {
  const { t } = useTranslation("github");
  const { error, busy } = state;
  return (
    <>
      {view.invalid && <p role="alert">{t("prChangelogInvalid", { path: view.path })}</p>}
      {state.needsRefresh && (
        <p role="alert">{t(error === "save" ? "prChangelogSaveFailed" : "prChangelogConflict")}</p>
      )}
      {error === "invalid" && <p role="alert">{t("prChangelogInvalidDraft")}</p>}
      {error === "load" && <p role="alert">{t("prChangelogLoadFailed")}</p>}
      {(state.needsRefresh || error === "load") && (
        <Button type="button" variant="outline" disabled={busy} onClick={state.refresh}>
          {t("prChangelogRefresh")}
        </Button>
      )}
    </>
  );
}

function ChangelogBody({ state }: { state: ChangelogState }) {
  const { t } = useTranslation("github");
  const { view, draft } = state;
  if (!view) return <ChangelogLoadState state={state} />;
  return (
    <>
      <ChangelogStatus state={state} view={view} />
      {draft ? (
        <ChangelogEditor state={state} view={view} fragment={draft.fragment} />
      ) : (
        <>
          <ChangelogNotes view={view} />
          {view.writable ? (
            <Button variant="outline" onClick={state.edit}>
              {t(view.fragment || view.invalid ? "prChangelogEdit" : "prChangelogAdd")}
            </Button>
          ) : (
            <p className="text-muted-foreground">
              {t(view.read_only_git ? "prChangelogGit" : "prChangelogReadOnly", {
                path: view.path,
              })}
            </p>
          )}
        </>
      )}
    </>
  );
}

function ChangelogEditor({
  state,
  view,
  fragment,
}: {
  state: ChangelogState;
  view: PRChangelogView;
  fragment: PRChangelogFragment;
}) {
  const { t } = useTranslation("github");
  const disabled = !view.writable || state.needsRefresh || state.busy;
  const empty = !fragment.summary?.trim();
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        void state.save(fragment);
      }}
    >
      <fieldset disabled={state.busy} className="min-w-0 space-y-4">
        <ChangelogFields fragment={fragment} update={state.update} />
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={disabled || empty}>
            {t("prChangelogSave")}
          </Button>
          <Button type="button" variant="outline" onClick={state.cancel}>
            {t("prChangelogCancel")}
          </Button>
          {(view.fragment || view.invalid) && (
            <Button
              type="button"
              variant="ghost"
              disabled={disabled}
              onClick={() => void state.save(null)}
            >
              {t("prChangelogRemove")}
            </Button>
          )}
        </div>
      </fieldset>
    </form>
  );
}

export function PRChangelog({
  workspaceId,
  taskPR,
  onBack,
}: {
  workspaceId: string;
  taskPR: TaskPR;
  onBack: () => void;
}) {
  const { t } = useTranslation("github");
  const title = useId();
  const focusTitle = useCallback((element: HTMLHeadingElement | null) => element?.focus(), []);
  const state = usePRChangelog(workspaceId, taskPR);
  return (
    <section
      aria-labelledby={title}
      className="flex h-full min-h-0 flex-col"
      data-testid="pr-changelog-pane"
    >
      <header className="flex shrink-0 items-center gap-2 border-b px-3 py-2">
        <Button variant="ghost" onClick={onBack}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t("prChangelogBack")}
        </Button>
        <h2 id={title} ref={focusTitle} tabIndex={-1} className="text-sm font-medium">
          {t("prChangelogTitle")}
        </h2>
      </header>
      <ScrollArea className="min-h-0 flex-1" viewportProps={{ className: "overscroll-contain" }}>
        <div
          className="box-border w-0 min-w-full max-w-full space-y-4 p-4 pb-[max(1rem,env(safe-area-inset-bottom))] text-sm"
          aria-busy={state.busy}
        >
          <ChangelogBody state={state} />
        </div>
      </ScrollArea>
    </section>
  );
}
