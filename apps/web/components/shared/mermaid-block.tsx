"use client";

import {
  useMemo,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useCallback,
  type ReactNode,
} from "react";
import { useTheme } from "@/components/theme/app-theme";
import { IconZoomIn, IconZoomOut, IconCode } from "@tabler/icons-react";
import {
  getSvgDimensions,
  sanitizeMermaidCode,
  cleanupMermaidOrphans,
  reportMermaidRenderFailure,
  selectMermaidSource,
  type MermaidSourceSelection,
} from "./mermaid-utils";
import { bindMermaidFrameResize } from "./mermaid-frame-resize";
import { bindMermaidPinch } from "./mermaid-pinch";
import {
  useMermaidFrameAllowance,
  useMermaidScale,
  useMermaidViewportWidth,
} from "./mermaid-block-hooks";
import { useToast } from "@/components/toast-provider";
import { showMermaidErrorToast } from "./mermaid-error-toast";
import { useTranslation } from "react-i18next";

type MermaidAPI = typeof import("mermaid").default;

function mermaidConfig(darkMode: boolean): import("mermaid").MermaidConfig {
  return {
    startOnLoad: false,
    securityLevel: "loose",
    theme: "base",
    themeVariables: {
      darkMode,
      fontFamily: "system-ui, sans-serif",
      fontSize: "16px",
      background: darkMode ? "#1c1c1e" : "#ffffff",
      primaryColor: darkMode ? "#18343e" : "#ecf9fc",
      primaryBorderColor: darkMode ? "#4595a9" : "#4793a5",
      primaryTextColor: darkMode ? "#e1f6fc" : "#163a46",
      lineColor: darkMode ? "#9baec0" : "#526579",
      edgeLabelBackground: darkMode ? "#1c1c1e" : "#ffffff",
      secondaryColor: darkMode ? "#273646" : "#eaf1fa",
      tertiaryColor: darkMode ? "#222830" : "#f5f8fc",
      doneTaskBkgColor: darkMode ? "#273646" : "#eaf1fa",
    },
    themeCSS: ".node rect.basic { rx: 8px; ry: 8px; }",
  };
}

let mermaidPromise: Promise<MermaidAPI> | null = null;
let mermaidIdCounter = 0;

function getMermaid(): Promise<MermaidAPI> {
  if (!mermaidPromise) {
    mermaidPromise = import("mermaid").then((m) => m.default);
  }
  return mermaidPromise;
}

/**
 * Streaming-aware debounce window. Chat messages stream in chunk by chunk and
 * each intermediate prefix of a mermaid block is almost always invalid
 * (`subgraph` without `end`, `loop` without `end`, etc). Waiting until the
 * code prop has been stable for this long collapses the streaming chunks into
 * a single render attempt so we don't toast on every partial parse error.
 */
const RENDER_DEBOUNCE_MS = 300;

type MermaidBlockProps = {
  code: string;
  /** Owning task when this diagram belongs to a task-bound surface. */
  taskId?: string | null;
  /** Render recovered trailing content through the owning Markdown context. */
  renderFollowingMarkdown?: (source: string) => ReactNode;
};

type RenderedSource = MermaidSourceSelection & {
  inputCode: string;
  taskId: string | null;
};

type ToastFn = ReturnType<typeof useToast>["toast"];
type MermaidRenderPolicy = { errorTitle: string; allowRecovery: boolean };

function sameSvgSize(
  a: { w: number; h: number } | null,
  b: { w: number; h: number } | null,
): boolean {
  return a?.w === b?.w && a?.h === b?.h;
}

/**
 * Debounced mermaid render. Owns the timer, the in-flight cancellation flag,
 * and the toast-suppression rule (no toast while a previously-rendered svg is
 * still visible). Returns the rendered svg and the last error so the caller
 * can decide what to show.
 */
function useMermaidRender(
  code: string,
  resolvedTheme: string | undefined,
  toast: ToastFn,
  taskId: string | null,
  { errorTitle, allowRecovery }: MermaidRenderPolicy,
) {
  const [svg, setSvg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [renderedSource, setRenderedSource] = useState<RenderedSource | null>(null);
  // Synchronous mirror of `svg` so the render closure can decide whether to
  // toast without re-running the debounce effect on every successful render.
  const svgRef = useRef<string | null>(null);

  useEffect(() => {
    if (!code.trim()) {
      // Source went blank (e.g. a streaming chunk emptied this block) — drop
      // the previous diagram so we don't keep the stale SVG on screen.
      svgRef.current = null;
      setSvg(null);
      setError(null);
      setRenderedSource(null);
      return;
    }

    let cancelled = false;
    let sanitizedCode = sanitizeMermaidCode(code);

    const timer = setTimeout(() => {
      const id = `mermaid-md-${++mermaidIdCounter}`;
      getMermaid()
        .then(async (mermaid) => {
          const selection = allowRecovery
            ? await selectMermaidSource(code, async (source) => {
                return Boolean(await mermaid.parse(source, { suppressErrors: true }));
              })
            : { diagramSource: code };
          if (cancelled) return null;
          mermaid.initialize(mermaidConfig(resolvedTheme === "dark"));
          sanitizedCode = sanitizeMermaidCode(selection.diagramSource);
          const rendered = await mermaid.render(id, sanitizedCode);
          return { rendered, selection };
        })
        .then((result) => {
          cleanupMermaidOrphans(id);
          if (cancelled || !result) return;
          svgRef.current = result.rendered.svg;
          setSvg(result.rendered.svg);
          setRenderedSource({
            inputCode: code,
            taskId,
            ...result.selection,
          });
          setError(null);
        })
        .catch((err: Error) => {
          cleanupMermaidOrphans(id);
          if (cancelled) return;
          reportMermaidRenderFailure(err, code, sanitizedCode);
          setError(err.message);
          // Suppress the toast when a previously-rendered SVG is still on
          // screen — the error banner is also suppressed in that case, so a
          // toast here would surface a failure the user never sees in the UI.
          if (svgRef.current === null) {
            showMermaidErrorToast(toast, taskId, err.message, errorTitle);
          }
        });
    }, RENDER_DEBOUNCE_MS);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [allowRecovery, code, errorTitle, resolvedTheme, taskId, toast]);

  const currentSource =
    renderedSource?.inputCode === code && renderedSource.taskId === taskId ? renderedSource : null;
  return {
    svg,
    error,
    diagramSource: currentSource?.diagramSource ?? code,
    followingMarkdown: currentSource?.followingMarkdown,
  };
}

function diagramStyles(svgSize: { w: number; h: number } | null, scale: number) {
  // Wrapper clips to scaled dimensions; container keeps intrinsic size so transform works
  const wrapperStyle: React.CSSProperties = svgSize
    ? { width: svgSize.w * scale, height: svgSize.h * scale, overflow: "hidden" }
    : {};
  const containerStyle: React.CSSProperties = {
    transformOrigin: "top left",
    transform: `scale(${scale})`,
    ...(svgSize ? { width: svgSize.w, height: svgSize.h } : {}),
  };

  return { wrapperStyle, containerStyle };
}

function MermaidFrameGrip({ viewport }: { viewport: HTMLElement }) {
  const { t } = useTranslation();
  const ref = useRef<HTMLDivElement>(null);
  const resetRef = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (ref.current && resetRef.current)
      return bindMermaidFrameResize(ref.current, viewport, resetRef.current);
  }, [viewport]);
  return (
    <>
      <div
        ref={ref}
        role="separator"
        aria-orientation="horizontal"
        aria-label={t("editors:diagramHeight")}
        tabIndex={0}
        className="mermaid-frame-grip"
      />
      <button ref={resetRef} type="button" className="mermaid-frame-reset" hidden>
        {t("common:reset")}
      </button>
    </>
  );
}

export function MermaidBlock({ code, taskId, renderFollowingMarkdown }: MermaidBlockProps) {
  const { t } = useTranslation();
  const containerRef = useRef<HTMLDivElement>(null);
  const svgSizeRef = useRef<{ w: number; h: number } | null>(null);
  const [svgSize, setSvgSize] = useState<{ w: number; h: number } | null>(null);
  const [scrollRegionElement, setScrollRegionElement] = useState<HTMLDivElement | null>(null);
  const [showCode, setShowCode] = useState(false);
  const { resolvedTheme } = useTheme();
  const { toast } = useToast();
  const { svg, error, diagramSource, followingMarkdown } = useMermaidRender(
    code,
    resolvedTheme,
    toast,
    taskId ?? null,
    {
      errorTitle: t("common:failedToRenderDiagram"),
      allowRecovery: renderFollowingMarkdown !== undefined,
    },
  );
  // A fresh innerHTML object would replace the SVG on every streamed text update.
  const svgMarkup = useMemo(() => ({ __html: svg ?? "" }), [svg]);
  const viewportWidth = useMermaidViewportWidth(scrollRegionElement);
  const { scale, fitScale, zoomBy, zoomIn, zoomOut, zoomReset, resetAutoScale } = useMermaidScale(
    svgSize,
    viewportWidth,
  );
  const frameAllowance = useMermaidFrameAllowance(svgSize, fitScale, viewportWidth);

  useLayoutEffect(() => {
    if (scrollRegionElement && svg && !showCode)
      return bindMermaidPinch(scrollRegionElement, zoomBy);
  }, [scrollRegionElement, svg, showCode, zoomBy]);

  // Read intrinsic SVG dimensions once the rendered markup is in the DOM so
  // the zoom transform scales the correct box. Runs after every successful
  // render (svg state change).
  useLayoutEffect(() => {
    if (svg && containerRef.current) {
      const nextSize = getSvgDimensions(containerRef.current);
      if (!sameSvgSize(svgSizeRef.current, nextSize)) {
        svgSizeRef.current = nextSize;
        setSvgSize(nextSize);
        resetAutoScale();
      }
      return;
    }
    // svg reset back to null — drop the stale footprint so the wrapper
    // doesn't reserve space for a diagram that's no longer rendered.
    if (svgSizeRef.current !== null) {
      svgSizeRef.current = null;
      setSvgSize(null);
      resetAutoScale();
    }
  }, [svg, resetAutoScale]);

  const toggleCode = useCallback(() => setShowCode((v) => !v), []);

  // Surface the error only when we have no previously-rendered svg to fall
  // back to. Once a successful render lands, that svg stays visible even if a
  // later code change fails to parse — better than flashing a red banner over
  // a diagram that was working a moment ago.
  if (error !== null && svg === null) {
    return (
      <div className="my-3 rounded-md border border-destructive/30 bg-destructive/5 p-3">
        <p className="text-xs text-destructive mb-2">{t("common:failedToRenderDiagram")}</p>
        <pre className="text-xs whitespace-pre-wrap font-mono text-muted-foreground">{code}</pre>
      </div>
    );
  }

  const { wrapperStyle, containerStyle } = diagramStyles(svgSize, scale);

  return (
    <>
      <div className="mermaid-block group/mermaid relative my-3 block w-full max-w-full min-w-0 rounded-md border border-border/50 bg-muted/20">
        <div
          ref={setScrollRegionElement}
          className="mermaid-scroll-region w-full overflow-auto p-3"
          style={{
            display: showCode ? "none" : undefined,
            height: svgSize
              ? `var(--mermaid-frame-height, calc(${svgSize.h * fitScale + frameAllowance}px + 1.5rem))`
              : undefined,
          }}
        >
          <div className="mx-auto" style={wrapperStyle}>
            <div ref={containerRef} style={containerStyle} dangerouslySetInnerHTML={svgMarkup} />
          </div>
        </div>
        {svg && !showCode && scrollRegionElement && (
          <MermaidFrameGrip viewport={scrollRegionElement} />
        )}
        {showCode && (
          <pre className="m-0 p-3 text-xs leading-relaxed whitespace-pre-wrap font-mono text-muted-foreground bg-transparent">
            <code>{diagramSource}</code>
          </pre>
        )}
        <MermaidToolbar
          showCode={showCode}
          scale={scale}
          onZoomIn={zoomIn}
          onZoomOut={zoomOut}
          onReset={zoomReset}
          onToggleCode={toggleCode}
        />
      </div>
      {renderFollowingMarkdown && followingMarkdown !== undefined
        ? renderFollowingMarkdown(followingMarkdown)
        : null}
    </>
  );
}

type MermaidToolbarProps = {
  showCode?: boolean;
  scale?: number;
  onZoomIn?: () => void;
  onZoomOut?: () => void;
  onReset?: () => void;
  onToggleCode: () => void;
};

function MermaidToolbar({
  showCode,
  scale,
  onZoomIn,
  onZoomOut,
  onReset,
  onToggleCode,
}: MermaidToolbarProps) {
  const { t } = useTranslation();
  return (
    <div className="absolute top-1.5 right-1.5 flex items-center gap-1 px-1.5 py-0.5 rounded-md bg-background/80 border border-border/50 backdrop-blur-sm opacity-0 group-hover/mermaid:opacity-100 transition-opacity z-10">
      {!showCode && onZoomOut && onReset && onZoomIn && scale != null && (
        <>
          <button
            type="button"
            onClick={onZoomOut}
            className="p-0.5 text-muted-foreground hover:text-foreground cursor-pointer"
          >
            <IconZoomOut className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onReset}
            className="text-[10px] text-muted-foreground hover:text-foreground tabular-nums w-[4.5ch] text-center cursor-pointer"
          >
            {Math.round(scale * 100)}%
          </button>
          <button
            type="button"
            onClick={onZoomIn}
            className="p-0.5 text-muted-foreground hover:text-foreground cursor-pointer"
          >
            <IconZoomIn className="h-3.5 w-3.5" />
          </button>
          <div className="w-px h-3.5 bg-border/50 mx-0.5" />
        </>
      )}
      <button
        type="button"
        onClick={onToggleCode}
        className="p-0.5 text-muted-foreground hover:text-foreground cursor-pointer"
        title={showCode ? t("common:showDiagram") : t("common:showCode")}
      >
        <IconCode className="h-3.5 w-3.5" />
      </button>
    </div>
  );
}
