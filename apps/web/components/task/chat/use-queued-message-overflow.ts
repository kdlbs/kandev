import {
  type Dispatch,
  type RefCallback,
  type RefObject,
  type SetStateAction,
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

type QueuedMessageOverflow = {
  /** Row whose `data-expanded` attribute selects the opened layout. */
  rowRef: RefObject<HTMLDivElement | null>;
  previewRef: RefCallback<HTMLDivElement>;
  disclosureButtonRef: RefCallback<HTMLButtonElement>;
  canExpand: boolean;
};

/**
 * Measures the collapsed preview at the width available without its optional disclosure. An opened
 * row lays its text out differently, so it is measured in the collapsed layout too. It keeps its
 * height meanwhile, because a shorter list would lose its scroll position.
 */
function collapsedPreviewOverflows(
  row: HTMLDivElement | null,
  preview: HTMLDivElement,
  disclosure: HTMLButtonElement | null,
): boolean {
  const opened = row?.dataset.expanded === "true" ? row : null;
  const previousHeight = opened?.style.height ?? "";
  const previousDisplay = disclosure?.style.display ?? "";
  try {
    if (opened) {
      opened.style.height = `${opened.offsetHeight}px`;
      opened.dataset.expanded = "false";
    }
    if (disclosure) disclosure.style.display = "none";
    return preview.scrollHeight > preview.clientHeight;
  } finally {
    if (disclosure) disclosure.style.display = previousDisplay;
    if (opened) {
      opened.dataset.expanded = "true";
      opened.style.height = previousHeight;
    }
  }
}

/** Offers the disclosure only while the collapsed queue preview clips its content. */
export function useQueuedMessageOverflow(
  visible: string,
  expanded: boolean,
  setExpanded: Dispatch<SetStateAction<boolean>>,
): QueuedMessageOverflow {
  const [previewElement, setPreviewElement] = useState<HTMLDivElement | null>(null);
  const [canExpand, setCanExpand] = useState(false);
  const previewIdentityRef = useRef<HTMLDivElement | null>(null);
  const disclosureIdentityRef = useRef<HTMLButtonElement | null>(null);
  const rowRef = useRef<HTMLDivElement>(null);
  const generationRef = useRef(0);
  const wasExpandedRef = useRef(expanded);

  const previewRef = useCallback<RefCallback<HTMLDivElement>>((element) => {
    previewIdentityRef.current = element;
    setPreviewElement(element);
  }, []);
  const disclosureButtonRef = useCallback<RefCallback<HTMLButtonElement>>((element) => {
    disclosureIdentityRef.current = element;
  }, []);

  useLayoutEffect(() => {
    const generation = generationRef.current + 1;
    generationRef.current = generation;
    const preview = previewElement;
    const isCurrent = () =>
      generationRef.current === generation && previewIdentityRef.current === preview;

    if (!preview || visible.length === 0) {
      setCanExpand(false);
      setExpanded(false);
      return () => {
        if (generationRef.current === generation) generationRef.current += 1;
      };
    }

    const measure = () => {
      if (!isCurrent()) return;
      const overflows = collapsedPreviewOverflows(
        rowRef.current,
        preview,
        disclosureIdentityRef.current,
      );
      if (!isCurrent()) return;
      setCanExpand(overflows);
      if (!overflows) setExpanded(false);
    };

    const handleWindowResize = () => measure();
    const visualViewport = window.visualViewport;
    const handleAsyncContent = () => measure();
    const fonts = document.fonts;

    preview.addEventListener("load", handleAsyncContent, true);
    fonts?.addEventListener("loadingdone", handleAsyncContent);
    if (fonts && fonts.status !== "loaded") {
      void fonts.ready.then(handleAsyncContent);
    }

    measure();
    window.addEventListener("resize", handleWindowResize);
    visualViewport?.addEventListener("resize", handleWindowResize);

    const ResizeObserverConstructor = window.ResizeObserver;
    const observer =
      typeof ResizeObserverConstructor === "function"
        ? new ResizeObserverConstructor((entries) => {
            if (!isCurrent() || !entries.some((entry) => entry.target === preview)) return;
            measure();
          })
        : null;
    observer?.observe(preview);

    return () => {
      if (generationRef.current === generation) generationRef.current += 1;
      window.removeEventListener("resize", handleWindowResize);
      visualViewport?.removeEventListener("resize", handleWindowResize);
      preview.removeEventListener("load", handleAsyncContent, true);
      fonts?.removeEventListener("loadingdone", handleAsyncContent);
      observer?.disconnect();
    };
  }, [expanded, previewElement, setExpanded, visible]);

  useLayoutEffect(() => {
    // The list gets much shorter when a long message closes, which can leave the row out of view.
    if (wasExpandedRef.current && !expanded) rowRef.current?.scrollIntoView?.({ block: "nearest" });
    wasExpandedRef.current = expanded;
  }, [expanded]);

  return { rowRef, previewRef, disclosureButtonRef, canExpand };
}
