"use client";

import { useContext, useEffect, useRef, useState, type ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconCopy } from "@tabler/icons-react";
import { Button as ButtonPrimitive } from "@kandev/ui/button";
import { cn } from "@kandev/ui/utils";
import { useCardUserGestureGate } from "@/lib/plugins/card-user-gesture";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { RecipeButtonScope } from "./recipe-control-context";
import { useTouchTargets } from "./use-touch-targets";

export const MAX_COPY_BYTES = 128 * 1024;
export const COPIED_RESET_MS = 2000;

export type CopyButtonProps = {
  label: string;
  text: string;
  copiedLabel?: string;
  variant?: ComponentProps<typeof ButtonPrimitive>["variant"];
  disabled?: boolean;
};

/** Copies plain text to the clipboard only inside a trusted user click. */
export function CopyButton({ label, text, copiedLabel, variant, disabled }: CopyButtonProps) {
  const { t } = useTranslation();
  const gestureGate = useCardUserGestureGate();
  const scope = useContext(RecipeButtonScope);
  const touchTargets = useTouchTargets();
  const mountedRef = useRef(true);
  const inFlightRef = useRef(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
  }, []);

  let defaultVariant: NonNullable<ComponentProps<typeof ButtonPrimitive>["variant"]> = "outline";
  let defaultSize: NonNullable<ComponentProps<typeof ButtonPrimitive>["size"]> = "default";
  if (scope === "list-item") {
    defaultVariant = "ghost";
    defaultSize = "xs";
  } else if (scope === "task-row") {
    defaultVariant = "outline";
    defaultSize = "sm";
  }

  const resolvedCopiedLabel = copiedLabel ?? t("plugins:chatCardCopied");

  async function handleClick() {
    if (disabled || inFlightRef.current) return;
    if (!gestureGate.consume()) {
      setCopied(false);
      setError(t("plugins:chatCardTaskClickRequired"));
      return;
    }
    if (typeof text !== "string") {
      setCopied(false);
      setError(t("plugins:chatCardCopyFailed"));
      return;
    }
    if (new TextEncoder().encode(text).byteLength > MAX_COPY_BYTES) {
      setCopied(false);
      setError(t("plugins:chatCardCopyTooLarge"));
      return;
    }

    inFlightRef.current = true;
    setError("");
    try {
      const ok = await copyToClipboard(text);
      if (!mountedRef.current) return;
      if (!ok) {
        setCopied(false);
        setError(t("plugins:chatCardCopyFailed"));
        return;
      }
      setCopied(true);
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
      }
      timerRef.current = setTimeout(() => {
        timerRef.current = null;
        if (mountedRef.current) {
          setCopied(false);
        }
      }, COPIED_RESET_MS);
    } finally {
      inFlightRef.current = false;
    }
  }

  return (
    <div className="inline-flex min-w-0 max-w-full flex-col items-start gap-1">
      <ButtonPrimitive
        type="button"
        variant={variant ?? defaultVariant}
        size={defaultSize}
        disabled={disabled}
        onClick={() => void handleClick()}
        className={cn("max-w-full", touchTargets && "control-face min-h-11")}
      >
        {copied ? (
          <IconCheck className="size-3.5 shrink-0" aria-hidden="true" />
        ) : (
          <IconCopy className="size-3.5 shrink-0" aria-hidden="true" />
        )}
        <span className="truncate">{copied ? resolvedCopiedLabel : label}</span>
      </ButtonPrimitive>
      <span aria-live="polite" className="sr-only">
        {copied ? resolvedCopiedLabel : ""}
      </span>
      {error ? (
        <p role="alert" className="min-w-0 break-words text-xs text-destructive">
          {error}
        </p>
      ) : null}
    </div>
  );
}
