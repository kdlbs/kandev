package routingerr

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RuleRelativeQuotaNotice identifies a whole quota notice with a relative reset.
const RuleRelativeQuotaNotice = "provider.quota_notice.v1"

const (
	quotaNoticeStatus   = "usage limit reached"
	quotaNoticeSentence = "you have reached your current quota for this period."
	quotaNoticeReset    = "your limit will reset in"
	quotaResetUnit      = `(days?|hours?|hrs?|minutes?|mins?)`
	quotaResetTerm      = `[0-9]{1,3}\s*` + quotaResetUnit + `\b`
	quotaResetTerms     = quotaResetTerm + `(?:\s*,?\s*` + quotaResetTerm + `){0,2}`
)

var (
	quotaNoticeBody = strings.ReplaceAll(regexp.QuoteMeta(quotaNoticeSentence), " ", `\s+`) + `\s*` +
		strings.ReplaceAll(quotaNoticeReset, " ", `\s+`) + `\b`
	quotaNoticeOpening = `(?i)^\s*(?:(?:ai_apicallerror|api\s+error|internal\s+error|error):\s*)?` +
		`(?:` + strings.ReplaceAll(quotaNoticeStatus, " ", `\s+`) + `[.!]?\s*)?` + quotaNoticeBody
	quotaNoticeMention        = regexp.MustCompile(`(?i)\b` + quotaNoticeBody)
	quotaNoticeOpeningPattern = regexp.MustCompile(quotaNoticeOpening)
	relativeQuotaNoticeRule   = mustRule(RuleRelativeQuotaNotice, quotaNoticeOpening+`\s+(`+quotaResetTerms+`)[.!]?\s*$`, CodeQuotaLimited, ConfHigh)
	quotaResetTermsPattern    = regexp.MustCompile(`(?i)^` + quotaResetTerms)
	quotaResetTermPattern     = regexp.MustCompile(`(?i)([0-9]{1,3})\s*` + quotaResetUnit + `\b`)
	quotaResetPartialTerm     = regexp.MustCompile(`^\d{1,3}\s*([a-z]*)$`)
)

// ContainsRelativeQuotaNotice reserves the notice for turn-level observation,
// including when an assistant quotes it after other text.
func ContainsRelativeQuotaNotice(text string) bool {
	return quotaNoticeMention.MatchString(text)
}

// IsRelativeQuotaNoticePrefix reports whether more assistant text could
// complete the notice. The adapter holds only this part of the text stream.
func IsRelativeQuotaNoticePrefix(text string) bool {
	if relativeQuotaNoticeRule.pattern.MatchString(text) {
		return true
	}
	if opening := quotaNoticeOpeningPattern.FindStringIndex(text); opening != nil {
		return isQuotaResetPrefix(strings.TrimSpace(text[opening[1]:]))
	}
	return isQuotaNoticeOpeningPrefix(strings.ToLower(strings.Join(strings.Fields(text), " ")))
}

func isQuotaNoticeOpeningPrefix(text string) bool {
	for _, label := range []string{"error:", "ai_apicallerror:", "api error:", "internal error:"} {
		if strings.HasPrefix(label, text) {
			return true
		}
		if rest, found := strings.CutPrefix(text, label); found {
			text = strings.TrimSpace(rest)
			break
		}
	}
	if strings.HasPrefix(quotaNoticeStatus, text) {
		return true
	}
	if rest, found := strings.CutPrefix(text, quotaNoticeStatus); found {
		text = strings.TrimSpace(strings.TrimLeft(rest, ".!"))
	}
	if strings.HasPrefix(quotaNoticeSentence, text) {
		return true
	}
	rest, found := strings.CutPrefix(text, quotaNoticeSentence)
	return found && strings.HasPrefix(quotaNoticeReset, strings.TrimSpace(rest))
}

func isQuotaResetPrefix(text string) bool {
	if complete := quotaResetTermsPattern.FindStringIndex(text); complete != nil {
		text = strings.TrimSpace(text[complete[1]:])
		text = strings.TrimSpace(strings.TrimPrefix(text, ","))
	}
	if text == "" {
		return true
	}
	term := quotaResetPartialTerm.FindStringSubmatch(strings.ToLower(text))
	if term == nil {
		return false
	}
	for _, unit := range []string{"days", "hours", "hrs", "minutes", "mins"} {
		if strings.HasPrefix(unit, term[1]) {
			return true
		}
	}
	return false
}

func parseRelativeQuotaResetAt(text string, now time.Time) *time.Time {
	notice := relativeQuotaNoticeRule.pattern.FindStringSubmatch(text)
	if notice == nil {
		return nil
	}
	var duration time.Duration
	for _, term := range quotaResetTermPattern.FindAllStringSubmatch(notice[1], -1) {
		value, _ := strconv.Atoi(term[1])
		switch strings.ToLower(term[2][:1]) {
		case "d":
			duration += time.Duration(value) * 24 * time.Hour
		case "h":
			duration += time.Duration(value) * time.Hour
		default:
			duration += time.Duration(value) * time.Minute
		}
	}
	if duration <= 0 {
		return nil
	}
	reset := now.Add(duration)
	return &reset
}
