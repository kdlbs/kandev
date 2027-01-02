package routingerr

import (
	"regexp"
	"strings"
)

type rule struct {
	id         string
	pattern    *regexp.Regexp
	code       Code
	confidence Confidence
	// rawText matches the raw diagnostic instead of the sanitized excerpt. It is
	// only for bounded signatures whose distinguishing text the sanitizer masks;
	// the stored/displayed excerpt remains sanitized.
	rawText              bool
	ignoreMarkdownFences bool
}

// RuleOpenCodeCapacityAdmission is the bounded OpenCode capacity signature.
// Its relative reset hint is derived by Classify from this exact rule only,
// and capacity continuation on that provider requires this rule rather than a
// broad capacity phrase.
const RuleOpenCodeCapacityAdmission = "opencode.capacity.admission_refused.v1"

const ruleOpenCodeGoUsageLimit = "opencode.acp.go_usage_limit.v1"

const openCodeAdmissionRefusedSignature = `(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?` +
	`upstream\s+request\s+failed:\s*\[ttft_admission_refused\]\s+the\s+cell\s+is\s+at\s+capacity\b`

// openCodeAdmissionRefusedLinePattern is the same signature used for rule
// matching, so the reset hint can be read from the exact line that matched.
var openCodeAdmissionRefusedLinePattern = regexp.MustCompile(openCodeAdmissionRefusedSignature)

// Provider rules match provider error signatures, never a bare topic word.
// Every error channel these rules read can also carry an agent's own words
// (a turn that ends in error reports its final text), and agents routinely
// quote and explain the errors they read; a rule that fires on "rate limit"
// or "quota" anywhere would suspend a healthy account because its agent wrote
// about another one.
const (
	// genericRateLimitSignature accepts the rate-limit wording shared by the
	// AI-SDK based adapters: "AI_APICallError: Rate limit exceeded. Please
	// try again later", "Rate limit exceeded: free-models-per-min",
	// "rate_limit_exceeded", and "429 Too Many Requests". Human-readable
	// phrases must start an error line so quoted agent prose cannot trigger them.
	genericRateLimitSignature = `(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?(?:rate\s+limited:\s*)?` +
		`(?:rate[\s_-]?limit(?:ed)?\b[\s:]*(?:exceeded|reached)\b|` +
		`(?:HTTP\s+)?429\s+Too\s+Many\s+Requests\b|too\s+many\s+requests\b|rate_limit_(?:exceeded|error)\b)`
	// codexRetryExhaustedRateLimitSignature recognizes Codex's terminal message
	// after its own retry budget has seen an HTTP 429.
	codexRetryExhaustedRateLimitSignature = `(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?` +
		`exceeded\s+retry\s+limit,\s*last\s+status:\s*429\s+too\s+many\s+requests\b`
	// genericQuotaSignature is exhausted-quota wording such as OpenAI's
	// "insufficient_quota" and "You exceeded your current quota". These
	// signatures also start an error line, not a quote in agent prose.
	genericQuotaSignature = `(?im)^\s*(?:AI_APICallError:[^\n]*\b(?:insufficient_quota|quota[\s_-]+(?:exceeded|exhausted|reached)|` +
		`exceeded\s+(?:your\s+)?(?:current\s+)?quota|out\s+of\s+quota|resource_exhausted)\b|` +
		`(?:(?:Error|Internal\s+error|API\s+Error):\s*)?(?:insufficient_quota\b|quota[\s_-]+(?:exceeded|exhausted|reached)\b|` +
		`exceeded\s+(?:your\s+)?(?:current\s+)?quota\b|out\s+of\s+quota\b|resource_exhausted\b))`
	// claudeRateLimitSignature is the Anthropic API rate-limit error as Claude
	// Code reports it ("API Error: 429 {...rate_limit_error...}", "API Error:
	// Request rejected (429)"), its second-person rate-limit notice, and a
	// "Rate limit exceeded" error line. The bare phrase counts only when it
	// opens a line: a Claude prompt error can carry the agent's final prose,
	// and prose quotes other providers' "Rate limit exceeded" mid-sentence.
	claudeRateLimitSignature = `(?im)^\s*(?:(?:Internal\s+error|API\s+Error|Error):\s*|HTTP\s+)?` +
		`(?:API\s+Error:\s*)?(?:429\b|Request\s+rejected\s+\(429\)|rate_limit_error\b|` +
		`429\s+Too\s+Many\s+Requests\b|you(?:['’]ve|\s+have)?\s+hit\s+(?:your|the)\s+rate[\s_-]?limit\b|` +
		`rate[\s_-]?limit(?:ed)?\b[\s:]*(?:exceeded|reached)\b)`
	// claudeSubscriptionSignature is a missing or lapsed plan requirement, not
	// any mention of a subscription. Recognize these forms only at line start.
	claudeSubscriptionSignature = `(?im)^\s*(?:(?:Error|Internal\s+error|API\s+Error):\s*)?` +
		`(?:(?:Claude\s+Code\s+)?requires?\s+(?:an?\s+)?(?:active\s+)?(?:paid\s+)?claude\s+` +
		`(?:(?:pro|max|team|enterprise)\s+(?:or\s+(?:pro|max|team|enterprise)\s+)?)?subscription\b|` +
		`(?:your\s+)?subscription\s+(?:has\s+)?(?:expired|is\s+required|required|is\s+inactive|is\s+not\s+active|not\s+active)\b|` +
		`no\s+active\s+subscription\b)`
)

var providerRules = map[string][]rule{
	providerClaudeACP: {
		mustRule("claude.stderr.quota.v1", `(?im)^\s*(?:(?:Error|Internal\s+error|API\s+Error):\s*)?(?:anthropic_quota_exceeded\b|(?:your\s+)?credit\s+balance\s+is\s+too\s+low\b|insufficient\s+credits\b)`, CodeQuotaLimited, ConfHigh),
		mustRule(ruleClaudeSessionLimit, `(?im)^\s*(?:(?:Internal\s+error|Error):\s*)?(?:you['’]ve|you\s+have)\s+hit\s+your\s+session\s+limit\b`, CodeQuotaLimited, ConfHigh),
		mustRule(ruleClaudeWeeklyLimit, `(?im)^\s*(?:(?:Internal\s+error|Error):\s*)?(?:you['’]ve|you\s+have)\s+hit\s+your\s+weekly\s+limit\b`, CodeQuotaLimited, ConfHigh),
		// Only the five-hour wording names a renewal period, so Classify's
		// clock-only reset inference is scoped to this exact rule. The
		// generic usage notice keeps the existing backoff behavior.
		mustRuleOutsideMarkdownFences(
			ruleClaudeFiveHourLimit,
			`(?im)^[ \t]*(?:(?:Internal[ \t]+error|Error|API[ \t]+Error):[ \t]*)?`+
				`(?:you['’]ve|you[ \t]+have)[ \t]+hit[ \t]+your[ \t]+(?:5[- ]hour|five[- ]hour)[ \t]+limit\b`,
			CodeQuotaLimited, ConfHigh,
		),
		mustRuleOutsideMarkdownFences(
			ruleClaudeUsageLimit,
			`(?im)^[ \t]*(?:(?:Internal[ \t]+error|Error|API[ \t]+Error):[ \t]*)?`+
				`(?:you['’]ve|you[ \t]+have)[ \t]+hit[ \t]+your[ \t]+usage[ \t]+limit\b`,
			CodeQuotaLimited, ConfHigh,
		),
		mustRule("claude.stderr.rate.v1", claudeRateLimitSignature, CodeRateLimited, ConfHigh),
		// A proxy can reject every account credential before it sends a request
		// upstream. This is a hard credential condition; a retry or a switch
		// back to the same proxy cannot repair it. Require proxy_error plus the
		// proxy's explicit credential/entitlement wording to avoid treating
		// ordinary Anthropic auth messages as proxy failures.
		mustRule("claude.proxy.credentials_refused.v1", `(?i)\bproxy_error\b[^\n]{0,512}\b(?:credentials?\s+(?:were\s+)?refused|oauth\s+entitlement)\b`, CodeMissingCredentials, ConfHigh),
		mustRule("claude.stderr.auth.v1", `(?i)not authenticated|please log in|run `+"`"+`claude`+"`"+` to authenticate`, CodeAuthRequired, ConfHigh),
		mustRule("claude.stderr.subscription.v1", claudeSubscriptionSignature, CodeSubscriptionRequired, ConfMedium),
		mustRule("claude.stderr.model.v1", `(?i)model.*not found|unknown model`, CodeModelUnavailable, ConfHigh),
		mustRule("claude.stderr.notinstalled.v1", `(?i)command not found|no such file`, CodeProviderNotConfigured, ConfMedium),
	},
	"codex-acp": {
		mustRule(
			"codex.stderr.quota.v1",
			`(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?(?:insufficient_quota\b|quota_exceeded\b|usagelimitexceeded\b|(?:you['’]ve|you have)\s+hit\s+your\s+usage\s+limit\b)|`+
				`(?im)^\s*\{[^\n]*"codexErrorInfo"\s*:\s*"usageLimitExceeded"`,
			CodeQuotaLimited, ConfHigh,
		),
		mustRuleOutsideMarkdownFences(
			ruleCodexOutOfCredits,
			`(?im)^[ \t]*(?:(?:AI_APICallError|Error|Internal[ \t]+error|API[ \t]+Error):[ \t]*)?`+
				`(?:your[ \t]+)?workspace[ \t]+is[ \t]+out[ \t]+of[ \t]+credits\b`,
			CodeQuotaLimited, ConfHigh,
		),
		mustRule("codex.stderr.rate.retry_exhausted.v1", codexRetryExhaustedRateLimitSignature, CodeRateLimited, ConfHigh),
		mustRule("codex.stderr.rate.v1", `(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?(?:rate_limit_exceeded\b|too\s+many\s+requests\b)`, CodeRateLimited, ConfHigh),
		mustRule("codex.stderr.auth.v1", `(?i)invalid api key|incorrect api key|missing api key`, CodeMissingCredentials, ConfHigh),
		mustRule("codex.stderr.model.v1", `(?i)model_not_found`, CodeModelUnavailable, ConfHigh),
	},
	providerOpenCodeACP: {
		mustRuleOutsideMarkdownFences(ruleOpenCodeUsageLimit, `(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?(?:OpenCode[ \t]+Go[ \t]+)?\b(?:\d+[- ]hour(?:s)?|daily|weekly|monthly)\s+usage\s+limit\s+reached\b`, CodeQuotaLimited, ConfHigh),
		// OpenCode Go reports its subscription limit through the ACP prompt
		// error without a reset time. A correlated period usage-limit notice,
		// when present, matches the rule above first and keeps its reset hint.
		mustRuleOutsideMarkdownFences(
			ruleOpenCodeGoUsageLimit,
			`(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?go\s+usage\s+limit\s+exceeded\b|`+
				`(?im)^[ \t]*Internal[ \t]+error:[ \t]*invalid_request_error:[ \t]*Your[ \t]+OpenCode[ \t]+Go[ \t]+limit[ \t]+is[ \t]+used[ \t]+up\.[ \t]*Use[ \t]+balance[ \t]+is[ \t]+on,[ \t]+but[ \t]+your[ \t]+balance[ \t]+is[ \t]+empty\b`,
			CodeQuotaLimited, ConfHigh,
		),
		// Explicit credit exhaustion takes precedence over generic payment wording.
		mustRuleOutsideMarkdownFences(ruleOpenCodeCredit, `(?im)^\s*(?:AI_APICallError:[^\n]*\b(?:credit\s+limit\s+reached|out\s+of\s+credits?|insufficient\s+credits?|insufficient\s+balance)\b|Internal[ \t]+error:[ \t]*Dev[ \t]+Plan[ \t]+credit[ \t]+limit[ \t]+reached\b|(?:(?:Error|Internal\s+error|API\s+Error):\s*)?\b(?:credit\s+limit\s+reached|out\s+of\s+credits?|insufficient\s+credits?|insufficient\s+balance)\b)`, CodeQuotaLimited, ConfHigh),
		mustRule("opencode.stderr.subscription.v1", `(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?payment\s+required\b`, CodeSubscriptionRequired, ConfHigh),
		mustRule("opencode.stderr.quota.v1", genericQuotaSignature, CodeQuotaLimited, ConfMedium),
		// Keep these provider-scoped signatures on one diagnostic line and
		// exclude fenced assistant examples from candidate detection.
		mustRuleOutsideMarkdownFences(
			"opencode.stderr.free_usage_unlabelled.v1",
			`(?im)^[ \t]*free[ \t]+usage[ \t]+limit[ \t]+reached\b`, CodeQuotaLimited, ConfHigh,
		),
		mustRuleOutsideMarkdownFences(
			"opencode.stderr.free_usage_prefixed.v1",
			`(?im)^[ \t]*(?:AI_APICallError|Error|Internal[ \t]+error|API[ \t]+Error):[ \t]*free[ \t]+usage[ \t]+limit[ \t]+reached\b`,
			CodeQuotaLimited, ConfHigh,
		),
		// OpenCode's upstream admission refusal is temporary capacity pressure,
		// not a quota or generic runtime error. The bracketed token and the full
		// opening line are required so bare capacity prose or a quoted example
		// cannot suspend a healthy account.
		mustRule(RuleOpenCodeCapacityAdmission, openCodeAdmissionRefusedSignature, CodeModelCapacity, ConfHigh),
		// OpenRouter daily notices state their cadence in reason tokens that the
		// shared sanitizer redacts. Match the raw diagnostic, but keep this
		// signature after credit/subscription/quota rules in the existing order.
		mustRawRule("opencode.rate.free_models_per_day.v1", `(?im)^\s*(?:AI_APICallError:\s*)?rate\s+limit\s+exceeded:\s*free-models-per-day\b`, CodeRateLimited, ConfHigh),
		mustRawRule("opencode.rate.model_per_day.v1", `(?im)^\s*(?:AI_APICallError:\s*)?rate\s+limit\s+exceeded:\s*limit_rpd/\S+`, CodeRateLimited, ConfHigh),
		// OpenCode Zen's retry-later line states no daily/minute cadence. Keep it
		// a generic rate limit and do not derive a reset from "try again later".
		mustRule("opencode.rate.try_later.v1", `(?im)^\s*(?:AI_APICallError:\s*)?(?:Error\s+from\s+provider\s+\([^)\n]{1,64}\):\s*)?rate\s+limit\s+exceeded\.?\s+please\s+try\s+again\s+later\b`, CodeRateLimited, ConfHigh),
		mustRule("opencode.stderr.rate.v1", genericRateLimitSignature, CodeRateLimited, ConfHigh),
		mustRule("opencode.stderr.auth.v1", `(?i)unauthorized|invalid token`, CodeAuthRequired, ConfHigh),
	},
	providerDevinACP: {
		// Devin's free plan rejects a prompt with this exact notice. It is a
		// temporary per-plan rate limit that names its reset clock, not an
		// exhausted quota or a generic runtime failure, so the transient class
		// lets the scheduler retry the same profile once the clock passes.
		mustRuleOutsideMarkdownFences(
			ruleDevinFreeModelRateLimit,
			`(?im)^[ \t]*(?:(?:AI_APICallError|Error|Internal[ \t]+error|API[ \t]+Error):[ \t]*)?`+
				`reached[ \t]+free[ \t]+model[ \t]+rate[ \t]+limit\b`,
			CodeRateLimited, ConfHigh,
		),
	},
	"copilot-acp": {
		mustRule("copilot.stderr.subscription.v1", `(?im)^\s*(?:(?:AI_APICallError|Error|Internal\s+error|API\s+Error):\s*)?(?:(?:the\s+)?user\s+is\s+not\s+entitled\b|subscription\s+required\b|copilot\s+is\s+disabled\b)`, CodeSubscriptionRequired, ConfHigh),
		mustRule("copilot.stderr.auth.v1", `(?i)please.*sign in|gh auth login`, CodeAuthRequired, ConfHigh),
		mustRule("copilot.stderr.rate.v1", genericRateLimitSignature, CodeRateLimited, ConfHigh),
	},
	"amp-acp": {
		mustRule("amp.stderr.auth.v1", `(?i)unauthorized|invalid token`, CodeAuthRequired, ConfHigh),
		mustRule("amp.stderr.rate.v1", genericRateLimitSignature, CodeRateLimited, ConfHigh),
		mustRule("amp.stderr.quota.v1", genericQuotaSignature, CodeQuotaLimited, ConfMedium),
	},
	// Antigravity's structured classifier emits these exact normalized
	// prefixes. Matching them lets the existing Kanban and Office consumers
	// recover the same category from the message without re-reading private
	// native evidence.
	providerAntigravityACP: {
		mustRule("antigravity.native.auth.v1", antigravityMessageRule(AntigravityAuthMessage), CodeAuthRequired, ConfHigh),
		mustRule("antigravity.native.subscription.v1", antigravityMessageRule(AntigravitySubscriptionMessage), CodeSubscriptionRequired, ConfHigh),
		mustRule("antigravity.native.model_access.v1", antigravityMessageRule(AntigravityModelAccessMessage), CodeModelUnavailable, ConfHigh),
		mustRule("antigravity.native.quota.v1", antigravityMessageRule(AntigravityQuotaMessage), CodeQuotaLimited, ConfHigh),
		mustRule("antigravity.native.throttle.v1", antigravityMessageRule(AntigravityThrottleMessage), CodeRateLimited, ConfHigh),
		mustRule("antigravity.native.provider_overloaded.v1", antigravityMessageRule(AntigravityProviderOverloadedMessage), CodeProviderOverloaded, ConfHigh),
		mustRule("antigravity.native.provider_failure.v1", antigravityMessageRule(AntigravityProviderMessage), CodeProviderUnavailable, ConfHigh),
		mustRule("antigravity.native.unknown.v1", antigravityMessageRule(AntigravityUnknownMessage), CodeUnknownProvider, ConfMedium),
		mustRule("antigravity.outcome.unverified.v1", antigravityMessageRule(AntigravityOutcomeUnverifiedMessage), CodeAgentRuntime, ConfHigh),
	},
}

func antigravityMessageRule(message string) string {
	return `(?im)^\s*(?:(?:Internal\s+error|API\s+Error|Error):\s*)?` +
		regexp.QuoteMeta(message) + `\b`
}

func mustRule(id, pat string, code Code, conf Confidence) rule {
	return rule{id: id, pattern: regexp.MustCompile(pat), code: code, confidence: conf}
}

// mustRuleOutsideMarkdownFences creates a rule that ignores fenced examples.
func mustRuleOutsideMarkdownFences(id, pat string, code Code, conf Confidence) rule {
	r := mustRule(id, pat, code, conf)
	r.ignoreMarkdownFences = true
	return r
}

func mustRawRule(id, pat string, code Code, conf Confidence) rule {
	return rule{id: id, pattern: regexp.MustCompile(pat), code: code, confidence: conf, rawText: true}
}

// HasProviderRules reports whether providerID is a rules catalogue key (an
// agent ID such as "opencode-acp"). Diagnostics can carry a different
// provider identity, e.g. OpenCode's model-provider ID "opencode-go", which
// must not be used for rule lookup.
func HasProviderRules(providerID string) bool {
	_, ok := providerRules[providerID]
	return ok
}

func matchProviderRules(providerID, excerpt, rawText string) (*Error, bool) {
	rules, ok := providerRules[providerID]
	if !ok || (excerpt == "" && rawText == "") {
		return nil, false
	}
	for _, r := range rules {
		text := excerpt
		if r.rawText {
			text = rawText
		}
		if r.ignoreMarkdownFences {
			text = withoutMarkdownFencedCode(text)
		}
		if text != "" && r.pattern.MatchString(text) {
			return &Error{
				Code:           r.code,
				Confidence:     r.confidence,
				ClassifierRule: r.id,
			}, true
		}
	}
	return nil, false
}

// providerRuleMatchedLine returns the first raw diagnostic line that matches
// the named provider rule after applying the same sanitization and fence
// filtering as classification. Text-derived reset hints for a rule that
// rejects fenced examples must not be read from an unrelated line.
func providerRuleMatchedLine(providerID, ruleID, rawText string) (string, bool) {
	rules, ok := providerRules[providerID]
	if !ok {
		return "", false
	}
	for _, r := range rules {
		if r.id != ruleID {
			continue
		}
		text := rawText
		if r.ignoreMarkdownFences {
			text = withoutMarkdownFencedCode(text)
		}
		for _, line := range strings.Split(text, "\n") {
			matchText := Sanitize(line)
			if r.rawText {
				matchText = line
			}
			if r.pattern.MatchString(matchText) {
				return line, true
			}
		}
		return "", false
	}
	return "", false
}

// ruleUsesScopedTextReset reports whether text-derived reset hints for rule
// must come only from its matched diagnostic line. The session, weekly, and
// Codex usage-limit rules retain their whole-diagnostic compatibility. The
// Devin free-model rule is scoped like the five-hour and usage-limit rules.
func ruleUsesScopedTextReset(rule string) bool {
	switch rule {
	case ruleClaudeFiveHourLimit, ruleClaudeUsageLimit, ruleCodexOutOfCredits, ruleDevinFreeModelRateLimit:
		return true
	default:
		return false
	}
}

// withoutMarkdownFencedCode blanks fenced examples and preserves diagnostic lines.
func withoutMarkdownFencedCode(text string) string {
	lines := strings.Split(text, "\n")
	var fenceMarker byte
	fenceLength := 0
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		marker := byte(0)
		length := 0
		if len(line)-len(trimmed) <= 3 && len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			marker = trimmed[0]
			for length < len(trimmed) && trimmed[length] == marker {
				length++
			}
			if length < 3 {
				marker = 0
			}
		}
		if fenceMarker == 0 {
			if marker != 0 {
				fenceMarker = marker
				fenceLength = length
				lines[i] = ""
			}
			continue
		}
		lines[i] = ""
		if marker == fenceMarker && length >= fenceLength && strings.TrimSpace(trimmed[length:]) == "" {
			fenceMarker = 0
			fenceLength = 0
		}
	}
	return strings.Join(lines, "\n")
}
