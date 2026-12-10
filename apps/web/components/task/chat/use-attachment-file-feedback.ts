import { useCallback } from "react";
import { useOptionalToast } from "@/components/toast-provider";
import { formatBytes } from "@/lib/utils/format-bytes";
import { MAX_FILES, MAX_FILE_SIZE, MAX_TOTAL_SIZE } from "./file-attachment";
import { useTranslation } from "react-i18next";

type AttachmentError = { title: string; description: string };
type ReportAttachmentError = (error: AttachmentError) => void;

function useReportAttachmentError(report?: ReportAttachmentError): ReportAttachmentError {
  const toast = useOptionalToast()?.toast;
  return useCallback(
    (error: AttachmentError) => {
      if (report) report(error);
      else toast?.({ ...error, variant: "error" });
    },
    [report, toast],
  );
}

export function useAttachmentCountFeedback(report?: ReportAttachmentError) {
  const { t } = useTranslation();
  const reportError = useReportAttachmentError(report);

  return useCallback(() => {
    reportError({
      title: t("task:attachmentLimitReached"),
      description: t("task:youCanAttachUpToFiles", { maxFiles: MAX_FILES }),
    });
  }, [reportError, t]);
}

export function useAttachmentTotalSizeFeedback(report?: ReportAttachmentError) {
  const { t } = useTranslation();
  const reportError = useReportAttachmentError(report);

  return useCallback(() => {
    reportError({
      title: t("task:attachmentLimitReached"),
      description: t("task:attachmentsCanTotalUpTo", { bytes: formatBytes(MAX_TOTAL_SIZE) }),
    });
  }, [reportError, t]);
}

export function useAttachmentFileFeedback(report?: ReportAttachmentError) {
  const { t } = useTranslation();
  const reportError = useReportAttachmentError(report);

  return useCallback(
    (file: File): boolean => {
      if (file.size <= MAX_FILE_SIZE) return false;

      reportError({
        title: t("task:attachmentIsTooLarge"),
        description: t("task:isTheMaximumFileSizeIs", {
          name: file.name,
          size: formatBytes(file.size),
          maxSize: formatBytes(MAX_FILE_SIZE),
        }),
      });
      return true;
    },
    [reportError, t],
  );
}

export function useUnreadablePastedImageFeedback(report?: ReportAttachmentError) {
  const { t } = useTranslation();
  const reportError = useReportAttachmentError(report);

  return useCallback(() => {
    reportError({
      title: t("task:pastedImageCouldnTBeAttached"),
      description: t("task:theBrowserDidnTProvideImage"),
    });
  }, [reportError, t]);
}
