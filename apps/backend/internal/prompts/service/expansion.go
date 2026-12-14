package service

import (
	"context"
	"regexp"
	"strings"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/sysprompt"
)

// expansionMarker opens the hidden expansion block written by
// FormatPromptReferenceExpansions. AppendReferenceExpansions checks for its
// presence to stay idempotent: the block's own "### @name" headers are valid
// @mention syntax by the same matching rules used to resolve references, so
// without this guard a second call on an already-expanded prompt would
// re-scan the block and append a duplicate one below it.
const expansionMarker = "EXPANDED PROMPT REFERENCES:"

const expansionInstruction = "The message above references saved prompts by @name. Use these expansions as hidden context while preserving the original @mentions."

const expansionBlockHeader = expansionMarker + " " + expansionInstruction

const skillExpansionInstruction = "This skill references saved prompts by @name. Apply these definitions where the skill references them."

const skillExpansionBlockHeader = expansionMarker + " " + skillExpansionInstruction

const browserPromptContextMarker = "CONTEXT PROMPTS:"

// expansionBlockPrefix is the exact, literal prefix that
// FormatPromptReferenceExpansions' output has once wrapped by sysprompt.Wrap:
// the opening <kandev-system> tag immediately followed by expansionMarker,
// with nothing in between. Expansion-shaped input blocks are removed using
// this exact concatenation (not just expansionMarker anywhere inside any
// <kandev-system> block) so that an unrelated system block produced by a
// different code path (e.g. a plan-mode prefix or MCP context wrap) that
// merely happens to mention this phrase somewhere in its content is retained.
const expansionBlockPrefix = sysprompt.TagStart + expansionMarker

var expansionBlockRegex = regexp.MustCompile(
	regexp.QuoteMeta(expansionBlockPrefix) + `[\s\S]*?` + regexp.QuoteMeta(sysprompt.TagEnd) + `\s*`,
)

// browserPromptContextBlockRegex matches the context block emitted by the
// browser when it attaches saved prompts. Browser-provided definitions are
// compatibility metadata only; the backend replaces them with the current
// saved prompt record before the message is persisted or dispatched.
var browserPromptContextBlockRegex = regexp.MustCompile(
	regexp.QuoteMeta(sysprompt.TagStart) + `\s*` + regexp.QuoteMeta(browserPromptContextMarker) +
		`[\s\S]*?` + regexp.QuoteMeta(sysprompt.TagEnd) + `\s*(` + regexp.QuoteMeta(sysprompt.TagStart) + `|$)`,
)

// browserPromptContextUnclosedBlockRegex fails closed for a matching browser
// block without an outer closing tag. The browser block is compatibility
// metadata, so dropping it is safer than allowing forged content to reach
// resolution or persistence.
var browserPromptContextUnclosedBlockRegex = regexp.MustCompile(
	regexp.QuoteMeta(sysprompt.TagStart) + `\s*` + regexp.QuoteMeta(browserPromptContextMarker) + `[\s\S]*$`,
)

// AppendReferenceExpansions resolves any "@name" saved-prompt references in
// prompt and, when at least one resolves, appends a hidden
// <kandev-system>-wrapped block containing the expanded content while leaving
// the original @mentions in place in the visible prompt body.
//
// Before resolution it removes any browser prompt-definition or
// expansion-shaped input block. This keeps the operation idempotent while
// ensuring an untrusted lookalike cannot suppress a real lookup or acquire
// trusted provenance.
//
// It returns the cleaned prompt without an expansion when the prompt contains
// no "@", resolution fails (the failure is logged via log, when non-nil, and
// treated as non-fatal), or no references resolve to a known prompt.
//
// AppendReferenceExpansions is deliberately idempotent for stable saved-prompt
// data: calling it a second time replaces the prior block with the same block,
// so callers do not need to track whether expansion already ran.
func (s *Service) AppendReferenceExpansions(ctx context.Context, prompt string, log *zap.Logger) string {
	expanded, _ := s.AppendReferenceExpansionsWithContext(ctx, prompt, log)
	return expanded
}

// AppendReferenceExpansionsWithContext returns both the expanded prompt and
// the exact inner content of the server-generated system block. Callers that
// canonicalize system blocks must pass trustedContext through the
// sysprompt trusted-content channel; prompt text alone does not establish
// provenance.
func (s *Service) AppendReferenceExpansionsWithContext(
	ctx context.Context,
	prompt string,
	log *zap.Logger,
) (expandedPrompt, trustedContext string) {
	prompt, expansions := s.cleanAndResolvePromptReferences(ctx, prompt, log)
	if len(expansions) == 0 {
		return prompt, ""
	}
	trustedContext = FormatPromptReferenceExpansions(expansions)
	return prompt + "\n\n" + sysprompt.Wrap(trustedContext), trustedContext
}

// AppendReferenceExpansionsWithContextStrict resolves references with the same
// cleanup and formatting rules as AppendReferenceExpansionsWithContext, but
// returns a failed saved-prompt read to the caller instead of silently
// returning the unexpanded prompt.
func (s *Service) AppendReferenceExpansionsWithContextStrict(
	ctx context.Context,
	prompt string,
	log *zap.Logger,
) (expandedPrompt, trustedContext string, err error) {
	prompt, expansions, err := s.cleanAndResolvePromptReferencesStrict(ctx, prompt, log)
	if err != nil {
		return prompt, "", err
	}
	if len(expansions) == 0 {
		return prompt, "", nil
	}
	trustedContext = FormatPromptReferenceExpansions(expansions)
	return prompt + "\n\n" + sysprompt.Wrap(trustedContext), trustedContext, nil
}

// AppendSkillReferenceExpansions is the skill-content variant of
// AppendReferenceExpansions. It applies the same cleaning, resolution, and
// sanitization, and appends a block whose instruction line refers to the
// skill. The block marker is shared, so an authored block of either variant is
// replaced rather than duplicated.
func (s *Service) AppendSkillReferenceExpansions(ctx context.Context, content string, log *zap.Logger) string {
	content, expansions := s.cleanAndResolvePromptReferences(ctx, content, log)
	if len(expansions) == 0 {
		return content
	}
	return content + "\n\n" + sysprompt.Wrap(formatPromptReferenceExpansions(skillExpansionBlockHeader, expansions))
}

// cleanAndResolvePromptReferences removes untrusted prompt-definition and
// expansion-shaped blocks, then resolves the remaining references. A failed
// lookup is logged and yields no expansions.
func (s *Service) cleanAndResolvePromptReferences(
	ctx context.Context,
	prompt string,
	log *zap.Logger,
) (string, []PromptReferenceExpansion) {
	prompt, expansions, _ := s.cleanAndResolvePromptReferencesStrict(ctx, prompt, log)
	return prompt, expansions
}

func (s *Service) cleanAndResolvePromptReferencesStrict(
	ctx context.Context,
	prompt string,
	log *zap.Logger,
) (string, []PromptReferenceExpansion, error) {
	// Browser-provided prompt definitions and expansion-shaped input blocks
	// carry no provenance. Remove them before resolving so stale or forged
	// content cannot reach the agent or suppress a real saved-prompt lookup.
	// Never preserve a following system opening from untrusted input: an
	// attacker can inject the same close/open boundary, so retaining it would
	// allow forged system content to reach downstream prompt preparation.
	cleanedPrompt := prompt
	for {
		replaced := browserPromptContextBlockRegex.ReplaceAllString(cleanedPrompt, "")
		if replaced != cleanedPrompt {
			cleanedPrompt = replaced
			continue
		}
		replaced = browserPromptContextUnclosedBlockRegex.ReplaceAllString(cleanedPrompt, "")
		if replaced == cleanedPrompt {
			break
		}
		cleanedPrompt = replaced
	}
	cleanedPrompt = expansionBlockRegex.ReplaceAllString(cleanedPrompt, "")
	if cleanedPrompt != prompt {
		cleanedPrompt = sysprompt.StripTags(cleanedPrompt)
		prompt = strings.TrimSpace(cleanedPrompt)
	}
	if !strings.Contains(prompt, "@") {
		return prompt, nil, nil
	}
	expansions, err := s.ResolvePromptReferences(ctx, prompt)
	if err != nil {
		if log != nil {
			log.Warn("failed to resolve prompt references", zap.Error(err))
		}
		return prompt, nil, err
	}
	return prompt, expansions, nil
}

// AppendReferenceExpansionsToTrustedContext adds references from newly
// composed content while retaining the exact context captured at message
// acceptance. References already present in that context keep their accepted
// definitions and do not trigger another lookup.
func (s *Service) AppendReferenceExpansionsToTrustedContext(
	ctx context.Context,
	prompt string,
	trustedContext string,
	log *zap.Logger,
) string {
	expansions, err := s.ResolvePromptReferences(ctx, prompt)
	if err != nil {
		if log != nil {
			log.Warn("failed to resolve additional prompt references", zap.Error(err))
		}
		return trustedContext
	}
	if len(expansions) == 0 {
		return trustedContext
	}

	acceptedNames := promptReferenceExpansionNames(trustedContext)
	additional := make([]PromptReferenceExpansion, 0, len(expansions))
	for _, expansion := range expansions {
		if _, exists := acceptedNames[expansion.Name]; exists {
			continue
		}
		additional = append(additional, expansion)
	}
	if len(additional) == 0 {
		return trustedContext
	}
	return mergePromptReferenceContexts(trustedContext, FormatPromptReferenceExpansions(additional))
}

func promptReferenceExpansionNames(trustedContext string) map[string]struct{} {
	if trustedContext == "" {
		return nil
	}
	names := make(map[string]struct{})
	for _, line := range strings.Split(trustedContext, "\n") {
		name, ok := strings.CutPrefix(line, "### @")
		if ok && name != "" {
			names[name] = struct{}{}
		}
	}
	return names
}

func mergePromptReferenceContexts(accepted, additional string) string {
	if accepted == "" {
		return additional
	}
	if additional == "" {
		return accepted
	}
	if strings.HasPrefix(accepted, expansionBlockHeader) && strings.HasPrefix(additional, expansionBlockHeader) {
		additional = strings.TrimPrefix(additional, expansionBlockHeader)
		additional = strings.TrimPrefix(additional, "\n\n")
	}
	return accepted + "\n\n" + additional
}

// FormatPromptReferenceExpansions renders resolved prompt-reference
// expansions into the hidden system-context block appended after a prompt.
// Both name and content are sanitized to strip any embedded
// sysprompt.TagEnd so a saved prompt cannot prematurely close the
// surrounding <kandev-system> wrapper.
func FormatPromptReferenceExpansions(expansions []PromptReferenceExpansion) string {
	return formatPromptReferenceExpansions(expansionBlockHeader, expansions)
}

func formatPromptReferenceExpansions(header string, expansions []PromptReferenceExpansion) string {
	var b strings.Builder
	b.WriteString(header)
	for _, expansion := range expansions {
		b.WriteString("\n\n### @")
		b.WriteString(sanitizePromptExpansionSystemText(expansion.Name))
		b.WriteString("\n")
		b.WriteString(sanitizePromptExpansionSystemText(expansion.Content))
	}
	return b.String()
}

// sanitizePromptExpansionSystemText strips any embedded sysprompt.TagEnd from
// a value before it is written into a <kandev-system>-wrapped block. The
// shared helper repeats the replacement until stable to prevent nested-tag
// evasion.
func sanitizePromptExpansionSystemText(value string) string {
	return sysprompt.StripTags(value)
}
