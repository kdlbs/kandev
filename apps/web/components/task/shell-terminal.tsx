"use client";

import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import type { Terminal } from "@xterm/xterm";
import type { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { useAppStore } from "@/components/state-provider";
import { useTheme } from "@/components/theme/app-theme";
import type { ResolvedTheme } from "@/components/theme/app-theme";
import { getTerminalTheme } from "@/lib/theme/terminal-theme";
import { createTerminal } from "@/lib/terminal/create-terminal";
import { useTerminalLinkHandler } from "@/hooks/use-terminal-link-handler";
import { buildTerminalFontFamily } from "@/lib/terminal/terminal-font";
import { clearBufferReader, exposeBufferReader } from "./terminal-buffer-reader";
import { useTerminalFontLoad } from "./use-terminal-font-load";
import { useTerminalFontOptions } from "./use-terminal-font-options";
import { useTerminalTheme } from "./use-terminal-theme";
import { useTerminalSearch } from "./use-terminal-search";
import { TerminalSearchBar } from "./terminal-search-bar";
import { usePanelSearch } from "@/hooks/use-panel-search";
import { suppressIOSKeyboardAssists } from "@/lib/terminal/suppress-ios-keyboard-assists";
import { useTranslation } from "react-i18next";
import { TerminalJumpToLatest } from "./terminal-jump-to-latest";

type ShellTerminalProps = {
  processOutput?: string;
  processOutputStart?: number;
  processId?: string | null;
  isStopping?: boolean;
};

type TerminalRefs = {
  terminalRef: RefObject<HTMLDivElement | null>;
  xtermRef: RefObject<Terminal | null>;
  fitAddonRef: RefObject<FitAddon | null>;
  lastOutputPositionRef: RefObject<number>;
  outputRef: RefObject<string>;
  outputStartRef: RefObject<number>;
  processIdRef: RefObject<string | null | undefined>;
};

type TerminalInitOptions = TerminalRefs & {
  processId: string | null | undefined;
  fontFamily: string;
  fontSize?: number;
  linkHandler?: (event: MouseEvent, uri: string) => void;
  resolvedTheme: ResolvedTheme;
  onReady: () => void;
};

function useTerminalInit({
  terminalRef,
  xtermRef,
  fitAddonRef,
  lastOutputPositionRef,
  outputRef,
  outputStartRef,
  processIdRef,
  processId,
  fontFamily,
  fontSize,
  linkHandler,
  resolvedTheme,
  onReady,
}: TerminalInitOptions) {
  const optionsRef = useRef({ fontFamily, fontSize, linkHandler, resolvedTheme });
  optionsRef.current = { fontFamily, fontSize, linkHandler, resolvedTheme };

  useEffect(() => {
    const container = terminalRef.current;
    if (!container || xtermRef.current) return;

    const options = optionsRef.current;
    const { terminal, fitAddon } = createTerminal(container, {
      cursorBlink: false,
      disableStdin: true,
      convertEol: true,
      fontSize: options.fontSize ?? 12,
      fontFamily: options.fontFamily,
      linkHandler: options.linkHandler,
      theme: getTerminalTheme(container, options.resolvedTheme),
    });
    suppressIOSKeyboardAssists(container);
    exposeBufferReader(container, terminal);
    fitAddon.fit();
    xtermRef.current = terminal;
    fitAddonRef.current = fitAddon;
    processIdRef.current = processId ?? null;
    if (outputRef.current) {
      terminal.write(outputRef.current);
      lastOutputPositionRef.current = outputStartRef.current + outputRef.current.length;
    }
    onReady();

    const initialFitTimeout = setTimeout(() => fitAddon.fit(), 100);
    const resizeObserver = new ResizeObserver(() => fitAddon.fit());
    resizeObserver.observe(container);
    const intersectionObserver = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          requestAnimationFrame(() => fitAddonRef.current?.fit());
        }
      },
      { threshold: 0.1 },
    );
    intersectionObserver.observe(container);

    return () => {
      clearTimeout(initialFitTimeout);
      resizeObserver.disconnect();
      intersectionObserver.disconnect();
      clearBufferReader(container);
      terminal.dispose();
      xtermRef.current = null;
      fitAddonRef.current = null;
    };
  }, [
    terminalRef,
    xtermRef,
    fitAddonRef,
    lastOutputPositionRef,
    outputRef,
    outputStartRef,
    processIdRef,
    onReady,
  ]);
}

type ReadOnlyOutputSyncOptions = Pick<
  TerminalRefs,
  "xtermRef" | "lastOutputPositionRef" | "outputRef" | "outputStartRef" | "processIdRef"
> & {
  processOutput: string | undefined;
  processOutputStart: number;
  processId: string | null | undefined;
};

function resetOutput(
  terminal: Terminal,
  output: string,
  start: number,
  positionRef: RefObject<number>,
) {
  // xterm queues writes, so the reset must travel in the stream to follow pending output.
  terminal.write(`\x1bc${output}`);
  positionRef.current = start + output.length;
}

function useReadOnlyOutputSync({
  xtermRef,
  lastOutputPositionRef,
  outputRef,
  outputStartRef,
  processIdRef,
  processOutput,
  processOutputStart,
  processId,
}: ReadOnlyOutputSyncOptions) {
  outputRef.current = processOutput ?? "";
  outputStartRef.current = processOutputStart;

  useEffect(() => {
    const terminal = xtermRef.current;
    if (!terminal) return;

    const currentProcessId = processId ?? null;
    if (processIdRef.current === undefined) {
      processIdRef.current = currentProcessId;
      return;
    }
    if (processIdRef.current !== currentProcessId) {
      processIdRef.current = currentProcessId;
      resetOutput(terminal, outputRef.current, outputStartRef.current, lastOutputPositionRef);
      return;
    }

    const output = outputRef.current;
    const start = outputStartRef.current;
    const end = start + output.length;
    const lastPosition = lastOutputPositionRef.current;
    if (end < lastPosition || lastPosition < start) {
      resetOutput(terminal, output, start, lastOutputPositionRef);
      return;
    }
    if (lastPosition < end) {
      terminal.write(output.slice(lastPosition - start));
      lastOutputPositionRef.current = end;
    }
  }, [
    processId,
    processOutput,
    processOutputStart,
    xtermRef,
    outputRef,
    outputStartRef,
    processIdRef,
    lastOutputPositionRef,
  ]);
}

export function ShellTerminal({
  processOutput,
  processOutputStart = 0,
  processId,
  isStopping = false,
}: ShellTerminalProps) {
  const { t } = useTranslation();
  const { resolvedTheme } = useTheme();
  const terminalRef = useRef<HTMLDivElement>(null);
  const xtermRef = useRef<Terminal | null>(null);
  const fitAddonRef = useRef<FitAddon | null>(null);
  const lastOutputPositionRef = useRef(0);
  const outputRef = useRef(processOutput ?? "");
  const outputStartRef = useRef(processOutputStart);
  const processIdRef = useRef<string | null | undefined>(undefined);
  const [isTerminalReady, setIsTerminalReady] = useState(false);
  const [terminal, setTerminal] = useState<Terminal | null>(null);

  const terminalFontFamily = useAppStore((state) => state.userSettings.terminalFontFamily);
  const terminalFontSize = useAppStore((state) => state.userSettings.terminalFontSize);
  const terminalFontFamilyStack = buildTerminalFontFamily(terminalFontFamily);
  const usesDeliveredTerminalFont = terminalFontFamilyStack.includes('"NerdFontTerminalGlyphs"');
  const linkHandler = useTerminalLinkHandler();
  const onTerminalReady = useCallback(() => {
    setTerminal(xtermRef.current);
    setIsTerminalReady(true);
  }, []);
  const refs: TerminalRefs = {
    terminalRef,
    xtermRef,
    fitAddonRef,
    lastOutputPositionRef,
    outputRef,
    outputStartRef,
    processIdRef,
  };

  useReadOnlyOutputSync({
    ...refs,
    processOutput,
    processOutputStart,
    processId,
  });
  useTerminalInit({
    ...refs,
    processId,
    fontFamily: terminalFontFamilyStack,
    fontSize: terminalFontSize ?? undefined,
    linkHandler,
    resolvedTheme,
    onReady: onTerminalReady,
  });
  const fitTerminal = useCallback(() => fitAddonRef.current?.fit(), []);
  useTerminalFontOptions(
    xtermRef,
    terminalFontFamilyStack,
    terminalFontSize ?? undefined,
    12,
    fitTerminal,
  );
  useTerminalFontLoad(xtermRef, fitTerminal);
  useTerminalTheme({
    terminalRef: xtermRef,
    containerRef: terminalRef,
    isTerminalReady,
    resolvedTheme,
  });

  const search = useTerminalSearch({ xtermRef, isTerminalReady });
  const containerRef = useRef<HTMLDivElement>(null);
  usePanelSearch({
    containerRef,
    isOpen: search.isOpen,
    onOpen: search.open,
    onClose: search.close,
  });

  return (
    <div
      ref={containerRef}
      tabIndex={-1}
      data-panel-kind="terminal"
      data-process-id={processId ?? undefined}
      data-terminal-font-delivery={usesDeliveredTerminalFont ? "true" : undefined}
      className="h-full w-full bg-transparent relative outline-none"
    >
      <div className="p-1 pb-2 absolute inset-0">
        <div ref={terminalRef} className="h-full w-full" />
      </div>
      {isStopping && (
        <div className="absolute right-3 top-2 text-xs text-muted-foreground">
          {t("task:stopping")}
        </div>
      )}
      <TerminalSearchBar search={search} />
      <TerminalJumpToLatest terminal={terminal} enabled={!search.isOpen} />
    </div>
  );
}
