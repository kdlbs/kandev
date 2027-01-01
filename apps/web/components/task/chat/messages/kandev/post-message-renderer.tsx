"use client";

import { IconMessage } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { KandevRow } from "./shared";
import type { KandevRenderer } from "./types";

// The posted Markdown renders as its own agent message, so this row shows
// only that the tool ran and never repeats the content.
export const PostMessageRenderer: KandevRenderer = ({ status }) => {
  const { t } = useTranslation();
  return (
    <KandevRow
      Icon={IconMessage}
      title={t("task:postMessageTool")}
      status={status}
      hasExpandableContent={false}
    />
  );
};
