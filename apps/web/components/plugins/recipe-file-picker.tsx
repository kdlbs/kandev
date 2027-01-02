"use client";

import { useContext, useEffect, useRef, useState, type ChangeEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button as ButtonPrimitive } from "@kandev/ui/button";
import { cn } from "@kandev/ui/utils";
import { RecipeButtonScope } from "./recipe-control-context";
import { useTouchTargets } from "./use-touch-targets";

export const ALLOWED_IMPORT_EXTENSIONS = [".csv", ".json", ".txt", ".md"] as const;
export type CardFileExtension = (typeof ALLOWED_IMPORT_EXTENSIONS)[number];

export const MAX_IMPORT_BYTES = 256 * 1024;
const MAX_IMPORT_FILENAME_BYTES = 200;
const DEFAULT_IMPORT_FILENAME = "file";
const INVISIBLE_OR_CONTROL_CHARS =
  /[\u0000-\u001f\u007f\u061c\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g;

export type ImportedCardFile = {
  readonly name: string;
  readonly text: string;
  readonly size: number;
};

export type FilePickerProps = {
  label: string;
  accept?: readonly CardFileExtension[];
  disabled?: boolean;
  onFile: (file: ImportedCardFile) => void;
  onError?: (message: string) => void;
};

const ALLOWED_EXTENSION_SET = new Set<string>(ALLOWED_IMPORT_EXTENSIONS);

function truncateUtf8(value: string, maxBytes: number): string {
  const encoder = new TextEncoder();
  if (encoder.encode(value).byteLength <= maxBytes) return value;
  let result = "";
  let bytes = 0;
  for (const char of value) {
    const charBytes = encoder.encode(char).byteLength;
    if (bytes + charBytes > maxBytes) break;
    result += char;
    bytes += charBytes;
  }
  return result;
}

export function resolveAcceptedExtensions(
  accept?: readonly string[],
): readonly CardFileExtension[] {
  if (accept === undefined) return ALLOWED_IMPORT_EXTENSIONS;
  const seen = new Set<CardFileExtension>();
  const resolved: CardFileExtension[] = [];
  for (const raw of accept) {
    if (typeof raw !== "string") continue;
    const normalized = raw.trim().toLowerCase();
    if (ALLOWED_EXTENSION_SET.has(normalized)) {
      const ext = normalized as CardFileExtension;
      if (!seen.has(ext)) {
        seen.add(ext);
        resolved.push(ext);
      }
    }
  }
  return resolved;
}

export function sanitizeImportFilename(rawName: string): string {
  const base = rawName.split(/[\\/]/).pop() ?? "";
  const cleaned = base
    .replace(INVISIBLE_OR_CONTROL_CHARS, "")
    .replace(/\s+/g, " ")
    .replace(/^[.\s]+|[.\s]+$/g, "");
  if (!cleaned) return DEFAULT_IMPORT_FILENAME;
  const truncated = truncateUtf8(cleaned, MAX_IMPORT_FILENAME_BYTES).replace(
    /^[.\s]+|[.\s]+$/g,
    "",
  );
  return truncated || DEFAULT_IMPORT_FILENAME;
}

function hasAllowedExtension(name: string, allowed: readonly CardFileExtension[]): boolean {
  const lastDot = name.lastIndexOf(".");
  if (lastDot <= 0) return false;
  const ext = name.slice(lastDot).toLowerCase();
  return allowed.includes(ext as CardFileExtension);
}

/** Picks a local text, CSV, JSON, or Markdown file in the browser without uploading it. */
export function FilePicker({ label, accept, disabled, onFile, onError }: FilePickerProps) {
  const { t } = useTranslation();
  const scope = useContext(RecipeButtonScope);
  const touchTargets = useTouchTargets();
  const inputRef = useRef<HTMLInputElement>(null);
  const mountedRef = useRef(true);
  const [localError, setLocalError] = useState("");

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const acceptedExtensions = resolveAcceptedExtensions(accept);
  const isDisabled = Boolean(disabled) || acceptedExtensions.length === 0;

  let defaultSize: "default" | "sm" | "xs" = "default";
  if (scope === "list-item") defaultSize = "xs";
  else if (scope === "task-row") defaultSize = "sm";

  function reportError(message: string) {
    if (onError) {
      setLocalError("");
      onError(message);
    } else {
      setLocalError(message);
    }
  }

  function handleClick() {
    if (isDisabled) return;
    inputRef.current?.click();
  }

  async function handleChange(event: ChangeEvent<HTMLInputElement>) {
    const input = event.currentTarget;
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;

    const safeName = sanitizeImportFilename(file.name);
    if (!hasAllowedExtension(safeName, acceptedExtensions)) {
      reportError(t("plugins:chatCardImportTypeNotAllowed"));
      return;
    }
    if (file.size > MAX_IMPORT_BYTES) {
      reportError(t("plugins:chatCardImportTooLarge"));
      return;
    }

    try {
      const text = await file.text();
      if (!mountedRef.current) return;
      if (new TextEncoder().encode(text).byteLength > MAX_IMPORT_BYTES) {
        reportError(t("plugins:chatCardImportTooLarge"));
        return;
      }
      setLocalError("");
      onFile({ name: safeName, text, size: file.size });
    } catch {
      if (!mountedRef.current) return;
      reportError(t("plugins:chatCardImportReadError"));
    }
  }

  return (
    <div className="flex min-w-0 flex-col items-start gap-1">
      <input
        ref={inputRef}
        type="file"
        accept={acceptedExtensions.join(",")}
        disabled={isDisabled}
        onChange={(event) => void handleChange(event)}
        tabIndex={-1}
        aria-hidden="true"
        data-testid="recipe-file-picker-input"
        className="sr-only"
      />
      <ButtonPrimitive
        type="button"
        variant="outline"
        size={defaultSize}
        disabled={isDisabled}
        onClick={handleClick}
        className={cn("max-w-full", touchTargets && "control-face min-h-11")}
      >
        {label}
      </ButtonPrimitive>
      {localError ? (
        <p role="alert" className="min-w-0 break-words text-xs text-destructive">
          {localError}
        </p>
      ) : null}
    </div>
  );
}
