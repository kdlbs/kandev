import { patchSides } from "@/lib/diff/patch-lines";
import { EDITOR_FONT_FAMILY, EDITOR_FONT_SIZE } from "@/lib/theme/editor-theme";

/** Resolve original/modified content from diff fields. */
export function resolveDiffContent(fields: {
  oldContent?: string;
  newContent?: string;
  diff?: string;
}): { original: string; modified: string } {
  if (fields.oldContent || fields.newContent) {
    return { original: fields.oldContent ?? "", modified: fields.newContent ?? "" };
  }
  if (fields.diff) return patchSides(fields.diff);
  return { original: "", modified: "" };
}

type DiffEditorOptionsArgs = {
  compact: boolean;
  wordWrap: boolean;
  modifiedReadOnly: boolean;
  onRevert?: ((filePath: string) => void) | undefined;
  globalViewMode: string;
  foldUnchanged: boolean;
  lineHeight: number;
};

/** Build the Monaco DiffEditor options object. */
export function buildDiffEditorOptions(args: DiffEditorOptionsArgs) {
  const {
    compact,
    wordWrap,
    modifiedReadOnly,
    onRevert,
    globalViewMode,
    foldUnchanged,
    lineHeight,
  } = args;
  return {
    fontSize: compact ? 11 : EDITOR_FONT_SIZE,
    fontFamily: EDITOR_FONT_FAMILY,
    lineHeight,
    minimap: { enabled: false },
    wordWrap: wordWrap ? ("on" as const) : ("off" as const),
    readOnly: modifiedReadOnly,
    originalEditable: false,
    renderMarginRevertIcon: !compact && !!onRevert,
    contextmenu: false,
    renderSideBySide: globalViewMode === "split",
    scrollBeyondLastLine: false,
    smoothScrolling: true,
    automaticLayout: true,
    renderOverviewRuler: false,
    hideUnchangedRegions: {
      enabled: foldUnchanged,
      contextLineCount: 3,
      minimumLineCount: 3,
      revealLineCount: 20,
    },
    folding: !compact,
    lineNumbers: compact ? ("off" as const) : ("on" as const),
    glyphMargin: false,
    lineDecorationsWidth: 10,
    scrollbar: {
      verticalScrollbarSize: 8,
      horizontalScrollbarSize: 8,
      alwaysConsumeMouseWheel: false,
    },
    padding: { top: 2 },
  };
}
