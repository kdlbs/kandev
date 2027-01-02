"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { IconAlertCircle, IconChevronRight } from "@tabler/icons-react";

import { SETTINGS_TARGET_DISCLOSURE_OPEN_EVENT } from "@/lib/settings-discovery/target";
import { cn } from "@/lib/utils";
import { SettingsSaveDirtyScope } from "./settings-save-provider";
import { useSettingsTargetRegistration } from "./settings-target-provider";
import { SETTINGS_TYPOGRAPHY } from "./settings-typography";
import { UnsavedChangesBadge } from "./unsaved-indicator";

type RowPublisher = {
  summary: (summary: string) => void;
  dirty: (isDirty: boolean) => void;
};

const RowContext = createContext<RowPublisher | null>(null);

/** Lets an editor inside a row publish the value shown while the row is closed. */
export function useDisclosureSummary(summary: string | undefined) {
  const publish = useContext(RowContext)?.summary;
  useEffect(() => {
    if (summary !== undefined) publish?.(summary);
  }, [publish, summary]);
}

/** Lets an editor saved with the page mark its row as unsaved. */
export function useDisclosureDirty(isDirty: boolean) {
  const publish = useContext(RowContext)?.dirty;
  useEffect(() => publish?.(isDirty), [publish, isDirty]);
}

/** Strips card chrome from an editor that a row already frames and names. */
const UNFRAMED_EDITOR =
  "[&_[data-slot=card]]:border-0 [&_[data-slot=card]]:bg-transparent [&_[data-slot=card]]:py-0 [&_[data-slot=card]]:shadow-none [&_[data-slot=card]]:ring-0 [&_[data-slot=card-content]]:px-0 [&_[data-slot=card-header]]:hidden";

type SettingsDisclosureRowProps = {
  label: ReactNode;
  description?: ReactNode;
  summary?: ReactNode;
  isDirty?: boolean;
  hasError?: boolean;
  /** Opens the row each time it changes to a new non-zero value. */
  revealToken?: number;
  discoveryTargetId?: string;
  testId?: string;
  /** A control beside the disclosure toggle, such as a switch. */
  control?: ReactNode;
  children: ReactNode;
};

/**
 * A setting that is rarely changed. Its editor stays mounted while closed, so
 * drafts and save contributors survive.
 */
export function SettingsDisclosureRow({
  label,
  description,
  summary,
  isDirty = false,
  hasError = false,
  revealToken = 0,
  discoveryTargetId,
  testId,
  control,
  children,
}: SettingsDisclosureRowProps) {
  const [open, setOpen] = useState(false);
  const [published, setPublished] = useState("");
  const [publishedDirty, setPublishedDirty] = useState(false);
  const publisher = useMemo(() => ({ summary: setPublished, dirty: setPublishedDirty }), []);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const contentId = useId();
  const register = useSettingsTargetRegistration(discoveryTargetId);
  const setRoot = useCallback(
    (element: HTMLDivElement | null) => {
      rootRef.current = element;
      register(element);
    },
    [register],
  );

  useEffect(() => {
    if (revealToken) setOpen(true);
  }, [revealToken]);

  useEffect(() => {
    const root = rootRef.current;
    const reveal = () => setOpen(true);
    root?.addEventListener(SETTINGS_TARGET_DISCLOSURE_OPEN_EVENT, reveal);
    return () => root?.removeEventListener(SETTINGS_TARGET_DISCLOSURE_OPEN_EVENT, reveal);
  }, []);

  return (
    <SettingsSaveDirtyScope>
      {(nestedIsDirty) => {
        const dirty = isDirty || publishedDirty || nestedIsDirty;
        return (
          <div ref={setRoot} data-testid={testId} data-settings-dirty={dirty}>
            <div className="flex min-h-11 items-center gap-3">
              <button
                type="button"
                aria-expanded={open}
                aria-controls={contentId}
                onClick={() => setOpen((value) => !value)}
                className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-3 rounded-md py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span className="min-w-0 flex-1">
                  <span className={cn("block", SETTINGS_TYPOGRAPHY.fieldLabel)}>{label}</span>
                  {description && (
                    <span className={cn("block", SETTINGS_TYPOGRAPHY.fieldDescription)}>
                      {description}
                    </span>
                  )}
                </span>
                {dirty && <UnsavedChangesBadge />}
                {hasError && (
                  <IconAlertCircle
                    className="size-4 shrink-0 text-destructive"
                    aria-hidden="true"
                  />
                )}
                <span
                  className={cn(
                    "flex max-w-[50%] min-w-0 shrink-0 items-center gap-2 truncate text-right",
                    SETTINGS_TYPOGRAPHY.meta,
                  )}
                >
                  {summary ?? published}
                </span>
                <IconChevronRight
                  aria-hidden="true"
                  className={cn(
                    "size-4 shrink-0 text-muted-foreground transition-transform",
                    open && "rotate-90",
                  )}
                />
              </button>
              {control && <div className="flex shrink-0 items-center">{control}</div>}
            </div>
            <div id={contentId} hidden={!open} className={cn("min-w-0 pb-3", UNFRAMED_EDITOR)}>
              <RowContext.Provider value={publisher}>{children}</RowContext.Provider>
            </div>
          </div>
        );
      }}
    </SettingsSaveDirtyScope>
  );
}
