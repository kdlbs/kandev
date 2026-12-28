"use client";

import { useCallback, useLayoutEffect, useState } from "react";
import {
  clampScale,
  DEFAULT_SCALE,
  SCALE_STEP,
  MIN_SCALE,
  MAX_SCALE,
  calculateMermaidFitScale,
  getElementContentWidth,
  measureHorizontalScrollbarHeight,
  scrollbarFrameAllowance,
} from "./mermaid-utils";

/** Measures the page's horizontal scrollbar height after mount, before the first paint. */
export function useHorizontalScrollbarHeight(): number {
  const [height, setHeight] = useState(0);
  useLayoutEffect(() => {
    setHeight(measureHorizontalScrollbarHeight());
  }, []);
  return height;
}

/** Extra frame height for a chat diagram at its fit scale, when that scale still overflows. */
export function useMermaidFrameAllowance(
  svgSize: { w: number; h: number } | null,
  fitScale: number,
  viewportWidth: number,
): number {
  const scrollbarHeight = useHorizontalScrollbarHeight();
  if (!svgSize) return 0;
  return scrollbarFrameAllowance({
    drawingWidth: svgSize.w,
    scale: fitScale,
    viewportWidth,
    scrollbarHeight,
  });
}

export function useMermaidViewportWidth(scrollRegionElement: HTMLElement | null): number {
  const [viewportWidth, setViewportWidth] = useState(0);

  const measureViewport = useCallback(() => {
    if (!scrollRegionElement) return;
    if (window.getComputedStyle(scrollRegionElement).display === "none") return;
    setViewportWidth(getElementContentWidth(scrollRegionElement));
  }, [scrollRegionElement]);

  useLayoutEffect(() => {
    measureViewport();
    if (!scrollRegionElement) return;

    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", measureViewport);
      return () => window.removeEventListener("resize", measureViewport);
    }

    const observer = new ResizeObserver(measureViewport);
    observer.observe(scrollRegionElement);
    return () => observer.disconnect();
  }, [measureViewport, scrollRegionElement]);

  return viewportWidth;
}

export function useMermaidScale(svgSize: { w: number; h: number } | null, viewportWidth: number) {
  const [scale, setScale] = useState(DEFAULT_SCALE);
  const [manualScale, setManualScale] = useState(false);
  const fitScale = svgSize
    ? calculateMermaidFitScale({ viewportWidth, svgWidth: svgSize.w })
    : DEFAULT_SCALE;

  useLayoutEffect(() => {
    if (!manualScale) {
      setScale(fitScale);
    }
  }, [fitScale, manualScale]);

  const zoomBy = useCallback((factor: number) => {
    setManualScale(true);
    setScale((current) => clampScale(current * factor));
  }, []);
  const zoomIn = useCallback(() => {
    setManualScale(true);
    setScale((s) => Math.min(s + SCALE_STEP, MAX_SCALE));
  }, []);
  const zoomOut = useCallback(() => {
    setManualScale(true);
    setScale((s) => Math.max(s - SCALE_STEP, MIN_SCALE));
  }, []);
  const zoomReset = useCallback(() => {
    setManualScale(false);
    setScale(fitScale);
  }, [fitScale]);
  const resetAutoScale = useCallback(() => setManualScale(false), []);

  return { scale, fitScale, zoomBy, zoomIn, zoomOut, zoomReset, resetAutoScale };
}
