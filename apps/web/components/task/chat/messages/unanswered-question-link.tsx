import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";

export function UnansweredQuestionLink({
  messageId,
  onScrollToMessage,
}: {
  messageId: string;
  onScrollToMessage: (messageId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="mt-1 text-xs" data-testid="unanswered-question-link">
      <p className="text-foreground">{t("chat:emptyTurnUnansweredQuestion")}</p>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="mt-2 min-h-11 cursor-pointer md:min-h-0"
        onClick={() => onScrollToMessage(messageId)}
      >
        {t("chat:emptyTurnShowQuestion")}
      </Button>
    </div>
  );
}
