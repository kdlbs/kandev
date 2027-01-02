//revive:disable:file-length-limit // Static checker tokenizer, parser, and safety rules share one coherent unit.
package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

const (
	maxRecipeSourceBytes = 64 << 10
	maxCheckDiagnostics  = 20
	maxDiagnosticMessage = 300
	recipeConfigSuffix   = ".config"
	viewFileName         = "view.tsx"

	phaseRecipe   = "recipe"
	phaseCompiler = "compiler"
	phaseType     = "type"
	phaseSyntax   = "syntax"
	phaseOK       = "ok"

	outcomeOK          = "ok"
	outcomeFailed      = "failed"
	outcomeUnavailable = "unavailable"
	outcomeError       = "error"
	outcomeCanceled    = "canceled"
)

var (
	// ErrInvalidPluginID means the caller passed an id the manifest rules reject.
	ErrInvalidPluginID = errors.New("invalid plugin id")
)

// RecipeChecker compiles a recipe view against its host contract and emits
// one self-contained plugin bundle. It never executes view code.
type RecipeChecker struct {
	compiler recipeCompiler
	sem      chan struct{}
	log      *logger.Logger
}

type recipeCompiler interface {
	Compile(ctx context.Context, files map[string][]byte) (tscompiler.Result, error)
}

// NewRecipeChecker returns a checker that serializes compiler runs.
func NewRecipeChecker(compiler recipeCompiler) *RecipeChecker {
	return &RecipeChecker{compiler: compiler, sem: make(chan struct{}, 1), log: logger.Default()}
}

// CheckResult is the outcome of one recipe check.
type CheckResult struct {
	OK              bool              `json:"ok"`
	Diagnostics     []CheckDiagnostic `json:"diagnostics,omitempty"`
	Module          []byte            `json:"module,omitempty"`
	Digest          string            `json:"digest,omitempty"`
	CompilerVersion string            `json:"compilerVersion"`
	RecipeVersion   string            `json:"recipeVersion"`
	Data            string            `json:"data,omitempty"`
}

// CheckDiagnostic is one problem found while checking a view.
type CheckDiagnostic struct {
	Phase     string `json:"phase"`
	File      string `json:"file,omitempty"`
	Line      int    `json:"line,omitempty"`
	Column    int    `json:"column,omitempty"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

// Check compiles one view for pluginID with the named recipe. Compiler
// failures are diagnostics; cancellation and unexpected failures are returned
// as errors.
func (c *RecipeChecker) Check(ctx context.Context, pluginID, recipe string, source []byte) (result CheckResult, err error) {
	started := time.Now()
	phase, outcome := phaseRecipe, outcomeError
	defer func() {
		c.log.Info("plugin view check",
			zap.String("phase", phase),
			zap.Duration("duration", time.Since(started)),
			zap.String("outcome", outcome))
	}()
	if err := ctx.Err(); err != nil {
		outcome = outcomeCanceled
		return CheckResult{}, err
	}
	if !validRecipePluginID(pluginID) {
		return CheckResult{}, ErrInvalidPluginID
	}
	spec, err := lookupRecipe(recipe)
	if err != nil {
		return CheckResult{}, err
	}
	result = CheckResult{CompilerVersion: tscompiler.Version, RecipeVersion: spec.version}
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		outcome = outcomeCanceled
		return CheckResult{}, ctx.Err()
	}
	result, phase, outcome, err = c.checkLocked(ctx, pluginID, spec, source)
	return result, err
}

func (c *RecipeChecker) checkLocked(ctx context.Context, pluginID string, spec recipeSpec, source []byte) (CheckResult, string, string, error) {
	result := CheckResult{CompilerVersion: tscompiler.Version, RecipeVersion: spec.version}
	if diags := sourceRuleDiagnostics(source); len(diags) > 0 {
		result.Diagnostics = diags
		return result, phaseRecipe, outcomeFailed, nil
	}
	compiled, err := c.compiler.Compile(ctx, map[string][]byte{
		"env.d.ts":   cardRecipeEnvDTS,
		"card.d.ts":  cardRecipeDTS,
		viewFileName: source,
	})
	if err != nil {
		diag, ok := compilerErrorDiagnostic(err)
		if !ok {
			return result, phaseCompiler, outcomeError, err
		}
		result.Diagnostics = []CheckDiagnostic{diag}
		return result, diag.Phase, outcomeUnavailable, nil
	}
	if !compiled.OK {
		result.Diagnostics = compileDiagnostics(compiled.Log)
		return result, result.Diagnostics[0].Phase, outcomeFailed, nil
	}
	module, diags := buildRecipeModule(pluginID, compiled.Output["view.js"])
	if len(diags) > 0 {
		result.Diagnostics = diags
		return result, phaseRecipe, outcomeFailed, nil
	}
	result.OK = true
	result.Module = module
	result.Digest = sha256Hex(module)
	result.Data = cardAbilitiesFromJS(compiled.Output["view.js"])
	return result, phaseOK, outcomeOK, nil
}

func compilerErrorDiagnostic(err error) (CheckDiagnostic, bool) {
	diag := CheckDiagnostic{Phase: phaseCompiler, Retryable: true}
	switch {
	case errors.Is(err, tscompiler.ErrUnsupportedPlatform):
		diag.Code, diag.Message, diag.Retryable = "compiler_unsupported", "This platform cannot run the plugin checker", false
	case errors.Is(err, tscompiler.ErrUnavailable):
		diag.Code, diag.Message = "compiler_unavailable", "The plugin checker could not be downloaded"
	case errors.Is(err, tscompiler.ErrIntegrity):
		diag.Code, diag.Message = "compiler_integrity", "The plugin checker download was corrupt"
	case errors.Is(err, tscompiler.ErrTimeout):
		diag.Code, diag.Message = "timeout", "The plugin check took too long"
	case errors.Is(err, tscompiler.ErrResourceLimit):
		diag.Code, diag.Message = "resource_limit", "The plugin check used too much memory or output"
	default:
		return CheckDiagnostic{}, false
	}
	return diag, true
}

var tsErrorLine = regexp.MustCompile(`^([^\s(]+)\((\d+),(\d+)\): error (TS\d+): (.*)$`)

const (
	emptyListNeverHint = ` Give empty lists a type, e.g. useSaved<Item[]>("items", []).`
	noStylePropHint    = ` Components take no style or className; use Stack, Row, Card, Columns, and Badge for layout.`
	noRegexSyntaxHint  = ` Do not use regex literals, stray backslashes outside strings, or literal \n escapes in edits; parse text with string methods like text.split("\n") and trim().`
	implicitAnyHint    = ` Add an explicit type to the parameter, e.g. (value: string) => ...`
	jsxUnclosedHint    = ` Check matching JSX tags; pass complete source when reordering JSX blocks.`
)

func withDiagnosticHints(code, message string) string {
	if (code == "TS2339" || code == "TS2345") && (strings.Contains(message, "type 'never'") || strings.Contains(message, "never[]")) {
		return message + emptyListNeverHint
	}
	if code == "TS2322" && (strings.Contains(message, "{ style:") || strings.Contains(message, " style:") || strings.Contains(message, "{ className:") || strings.Contains(message, " className:")) {
		return message + noStylePropHint
	}
	if code == "TS1127" {
		return message + noRegexSyntaxHint
	}
	if code == "TS7006" {
		return message + implicitAnyHint
	}
	if code == "TS17008" {
		return message + jsxUnclosedHint
	}
	return message
}

func compileDiagnostics(log string) []CheckDiagnostic {
	var diags []CheckDiagnostic
	for _, raw := range strings.Split(log, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		match := tsErrorLine.FindStringSubmatch(line)
		if match == nil || match[1] != viewFileName {
			continue
		}
		lineNo, _ := strconv.Atoi(match[2])
		colNo, _ := strconv.Atoi(match[3])
		phase := phaseType
		if strings.HasPrefix(match[4], "TS1") {
			phase = phaseSyntax
		}
		diags = append(diags, CheckDiagnostic{
			Phase: phase, File: viewFileName, Line: lineNo, Column: colNo,
			Code: match[4], Message: truncateMessage(withDiagnosticHints(match[4], match[5])),
		})
	}
	if len(diags) == 0 {
		return []CheckDiagnostic{{
			Phase: phaseType, File: viewFileName, Line: 1, Column: 1,
			Code: "type_error", Message: "The view could not be type checked",
		}}
	}
	return capDiagnostics(diags)
}

func recipeSourceDiag(code, message string, line, column int) CheckDiagnostic {
	return CheckDiagnostic{Phase: phaseRecipe, File: viewFileName, Line: line, Column: column, Code: code, Message: message}
}

var anyTypePattern = regexp.MustCompile(`(?m)(?::|\bas\b|[<|&(,=])\s*any\b|\bany\s*\[\s*\]|\bany\s*[|&]`)

func sourceRuleDiagnostics(source []byte) []CheckDiagnostic {
	if len(source) > maxRecipeSourceBytes {
		return []CheckDiagnostic{recipeSourceDiag("source_too_large", "Source is larger than 64 KiB", 1, 1)}
	}
	if !utf8.Valid(source) {
		return []CheckDiagnostic{recipeSourceDiag("invalid_utf8", "Source must be valid UTF-8", 1, 1)}
	}
	text := string(source)
	var diags []CheckDiagnostic
	if idx := strings.Index(text, "///"); idx >= 0 {
		line, col := lineColumn(text, idx)
		diags = append(diags, recipeSourceDiag("forbidden_directive", "Reference directives are not allowed", line, col))
	}
	for _, marker := range []string{"@jsx", "@ts-"} {
		if idx := strings.Index(text, marker); idx >= 0 {
			line, col := lineColumn(text, idx)
			diags = append(diags, recipeSourceDiag("forbidden_comment", "Compiler comments are not allowed", line, col))
			break
		}
	}
	if loc := anyTypePattern.FindStringIndex(stripSourceNoise(text)); loc != nil {
		line, col := lineColumn(text, loc[0])
		diags = append(diags, recipeSourceDiag("forbidden_any", "Do not use the any type", line, col))
	}
	return capDiagnostics(diags)
}

func validRecipePluginID(id string) bool {
	return recipePluginIDPattern.MatchString(id) && !strings.HasSuffix(id, recipeConfigSuffix)
}

var recipePluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func capDiagnostics(diags []CheckDiagnostic) []CheckDiagnostic {
	for i := range diags {
		diags[i].Message = truncateMessage(diags[i].Message)
	}
	if len(diags) > maxCheckDiagnostics {
		diags = diags[:maxCheckDiagnostics]
	}
	return diags
}

func truncateMessage(message string) string {
	runes := []rune(message)
	if len(runes) <= maxDiagnosticMessage {
		return message
	}
	return string(runes[:maxDiagnosticMessage-3]) + "..."
}

func lineColumn(text string, offset int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	line, column := 1, 1
	for i := 0; i < offset; i++ {
		if text[i] == '\n' {
			line, column = line+1, 1
		} else {
			column++
		}
	}
	return line, column
}

// sourceNoiseStripper blanks comments, strings and template text while
// keeping byte offsets and newlines intact, so type patterns only match code.
type sourceNoiseStripper struct {
	src string
	out []byte
	pos int
}

func stripSourceNoise(src string) string {
	s := &sourceNoiseStripper{src: src, out: []byte(src)}
	s.scan(false)
	return string(s.out)
}

func (s *sourceNoiseStripper) blank(from, to int) {
	if from < 0 {
		from = 0
	}
	if to > len(s.out) {
		to = len(s.out)
	}
	for i := from; i < to; i++ {
		if s.out[i] != '\n' && s.out[i] != '\r' {
			s.out[i] = ' '
		}
	}
}

func (s *sourceNoiseStripper) scan(stopAtBrace bool) {
	depth := 0
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		if stopAtBrace && c == '}' && depth == 0 {
			s.blank(s.pos, s.pos+1)
			s.pos++
			return
		}
		switch c {
		case '/':
			if !s.blankComment() {
				s.pos++
			}
		case '\'', '"':
			s.blankQuoted(c)
		case '`':
			s.blankTemplate()
		case '{':
			depth++
			s.pos++
		case '}':
			if depth > 0 {
				depth--
			}
			s.pos++
		default:
			s.pos++
		}
	}
}

func (s *sourceNoiseStripper) blankComment() bool {
	rest := s.src[s.pos:]
	if strings.HasPrefix(rest, "//") {
		end := strings.IndexByte(rest, '\n')
		if end < 0 {
			end = len(s.src)
		} else {
			end += s.pos
		}
		s.blank(s.pos, end)
		s.pos = end
		return true
	}
	if strings.HasPrefix(rest, "/*") {
		end := strings.Index(rest[2:], "*/")
		if end < 0 {
			end = len(s.src)
		} else {
			end += s.pos + 4
		}
		s.blank(s.pos, end)
		s.pos = end
		return true
	}
	return false
}

func (s *sourceNoiseStripper) blankQuoted(quote byte) {
	start := s.pos
	s.pos++
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		if c == '\\' {
			s.pos += 2
			continue
		}
		s.pos++
		if c == quote || c == '\n' {
			break
		}
	}
	s.blank(start, s.pos)
}

func (s *sourceNoiseStripper) blankTemplate() {
	s.blank(s.pos, s.pos+1)
	s.pos++
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == '\\':
			s.blank(s.pos, s.pos+2)
			s.pos += 2
		case c == '`':
			s.blank(s.pos, s.pos+1)
			s.pos++
			return
		case c == '$' && strings.HasPrefix(s.src[s.pos:], "${"):
			s.blank(s.pos, s.pos+2)
			s.pos += 2
			s.scan(true)
		default:
			s.blank(s.pos, s.pos+1)
			s.pos++
		}
	}
}

type jsTokenKind uint8

const (
	jsIdentifier jsTokenKind = iota
	jsString
	jsTemplate
	jsNumber
	jsPunctuation
)

type jsToken struct {
	kind   jsTokenKind
	text   string
	offset int
}

func (t jsToken) isPunct(punct string) bool {
	return t.kind == jsPunctuation && t.text == punct
}

type jsTokenError struct {
	code    string
	message string
	offset  int
}

func (e *jsTokenError) Error() string { return e.message }

type jsTokenizer struct {
	src    string
	pos    int
	tokens []jsToken
}

func tokenizeJS(src string) ([]jsToken, error) {
	t := &jsTokenizer{src: src}
	if err := t.scan(false, 0); err != nil {
		return nil, err
	}
	return t.tokens, nil
}

var controlFlowParenKeywords = map[string]bool{
	"if": true, "while": true, "for": true, "with": true, "catch": true, "switch": true,
}

var slashUnsafeKeywords = map[string]bool{
	// ECMAScript reserved words and future reserved words.
	"await": true, "break": true, "case": true, "catch": true, "class": true, "const": true,
	"continue": true, "debugger": true, "default": true, "delete": true, "do": true, "else": true,
	"enum": true, "export": true, "extends": true, "finally": true, "for": true, "function": true,
	"if": true, "import": true, "in": true, "instanceof": true, "new": true, "return": true,
	"super": true, "switch": true, "throw": true, "try": true, "typeof": true, "var": true,
	"void": true, "while": true, "with": true, "yield": true,
	// ECMAScript and TypeScript contextual keywords.
	"as": true, "assert": true, "async": true, "from": true, "get": true, "let": true,
	"meta": true, "of": true, "out": true, "satisfies": true, "set": true, "static": true,
	"target": true, "using": true, "accessor": true,
	"abstract": true, "declare": true, "implements": true, "infer": true, "interface": true,
	"is": true, "keyof": true, "module": true, "namespace": true, "override": true,
	"package": true, "private": true, "protected": true, "public": true, "readonly": true,
	"require": true, "type": true, "unique": true,
}

type jsScanState struct {
	hasPrev           bool
	prev              jsToken
	hasPrevPrev       bool
	prevPrev          jsToken
	sawNewline        bool
	prevClosesControl bool
	parenStack        []bool
}

func (s *jsScanState) record(tok jsToken, closesControl bool) {
	s.prevPrev = s.prev
	s.hasPrevPrev = s.hasPrev
	s.prev = tok
	s.hasPrev = true
	s.sawNewline = false
	s.prevClosesControl = closesControl
}

func (s *jsScanState) isControlFlowParen() bool {
	if !s.hasPrev || s.prev.kind != jsIdentifier {
		return false
	}
	if controlFlowParenKeywords[s.prev.text] {
		return true
	}
	return s.prev.text == "await" && s.hasPrevPrev && s.prevPrev.kind == jsIdentifier && s.prevPrev.text == "for"
}

func (s *jsScanState) allowsDivision(src string, pos int) bool {
	if !s.hasPrev || s.sawNewline {
		return false
	}
	if strings.HasPrefix(src[pos:], "//") || strings.HasPrefix(src[pos:], "/*") {
		return false
	}
	switch s.prev.kind {
	case jsNumber:
		return true
	case jsIdentifier:
		return !slashUnsafeKeywords[s.prev.text]
	case jsPunctuation:
		if s.prev.text == "]" {
			return true
		}
		if s.prev.text == ")" {
			return !s.prevClosesControl
		}
		return false
	default:
		return false
	}
}

func (t *jsTokenizer) scan(inTemplate bool, braceDepth int) error {
	var state jsScanState
	for t.pos < len(t.src) {
		r, width := utf8.DecodeRuneInString(t.src[t.pos:])
		if isJSSpaceRune(r) {
			if isJSLineTerminator(r) {
				state.sawNewline = true
			}
			t.pos += width
			continue
		}
		c := t.src[t.pos]
		if c == '/' {
			if state.allowsDivision(t.src, t.pos) {
				t.add(jsPunctuation, "/", 1)
				state.record(t.tokens[len(t.tokens)-1], false)
				continue
			}
			return &jsTokenError{code: "forbidden_slash", message: `The view cannot use regex literals, comments, or / outside safe division; parse text with string methods like text.split("\n") and trim().`, offset: t.pos}
		}
		if inTemplate && braceDepth == 0 && c == '}' {
			t.pos++
			return nil
		}
		if err := t.scanOne(c, r, width, &braceDepth, &state); err != nil {
			return err
		}
	}
	if inTemplate {
		return &jsTokenError{code: "invalid_view", message: "The view contains unfinished template text", offset: t.pos}
	}
	return nil
}

//nolint:cyclop // Tokenizer dispatches each JS lexical delimiter in one flat switch.
func (t *jsTokenizer) scanOne(c byte, r rune, width int, braceDepth *int, state *jsScanState) error {
	switch {
	case c == '{':
		*braceDepth++
		t.add(jsPunctuation, "{", 1)
		state.record(t.tokens[len(t.tokens)-1], false)
	case c == '}':
		*braceDepth--
		t.add(jsPunctuation, "}", 1)
		state.record(t.tokens[len(t.tokens)-1], false)
	case c == '(':
		state.parenStack = append(state.parenStack, state.isControlFlowParen())
		t.add(jsPunctuation, "(", 1)
		state.record(t.tokens[len(t.tokens)-1], false)
	case c == ')':
		closesControl := true
		if n := len(state.parenStack); n > 0 {
			closesControl = state.parenStack[n-1]
			state.parenStack = state.parenStack[:n-1]
		}
		t.add(jsPunctuation, ")", 1)
		state.record(t.tokens[len(t.tokens)-1], closesControl)
	case c == '`':
		if err := t.scanTemplate(); err != nil {
			return err
		}
		state.record(jsToken{kind: jsTemplate}, false)
	case c == '\'' || c == '"':
		if err := t.scanString(c); err != nil {
			return err
		}
		state.record(t.tokens[len(t.tokens)-1], false)
	case isJSIdentStartRune(r) || (c == '\\' && strings.HasPrefix(t.src[t.pos:], `\u`)):
		t.scanIdentifier()
		state.record(t.tokens[len(t.tokens)-1], false)
	case c >= '0' && c <= '9':
		t.scanNumber()
		state.record(t.tokens[len(t.tokens)-1], false)
	default:
		t.add(jsPunctuation, t.src[t.pos:t.pos+width], width)
		state.record(t.tokens[len(t.tokens)-1], false)
	}
	return nil
}

func isJSLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029'
}

func isJSSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\f' || r == '\v' || r == '\ufeff' ||
		isJSLineTerminator(r) || unicode.Is(unicode.Zs, r)
}

func (t *jsTokenizer) add(kind jsTokenKind, text string, width int) {
	t.tokens = append(t.tokens, jsToken{kind: kind, text: text, offset: t.pos})
	t.pos += width
}

func (t *jsTokenizer) scanNumber() {
	start := t.pos
	for t.pos < len(t.src) && isJSNumberPart(t.src[t.pos]) {
		t.pos++
	}
	t.tokens = append(t.tokens, jsToken{kind: jsNumber, text: t.src[start:t.pos], offset: start})
}

func (t *jsTokenizer) scanIdentifier() {
	start := t.pos
	var name strings.Builder
	for t.pos < len(t.src) {
		if t.src[t.pos] == '\\' && strings.HasPrefix(t.src[t.pos:], `\u`) {
			decoded, width := decodeJSEscape(t.src[t.pos:])
			name.WriteString(decoded)
			t.pos += width
			continue
		}
		r, width := utf8.DecodeRuneInString(t.src[t.pos:])
		if r == utf8.RuneError && width == 1 || !isJSIdentPartRune(r) {
			break
		}
		name.WriteRune(r)
		t.pos += width
	}
	t.tokens = append(t.tokens, jsToken{kind: jsIdentifier, text: name.String(), offset: start})
}

func (t *jsTokenizer) scanString(quote byte) error {
	start := t.pos
	t.pos++
	var value strings.Builder
	for t.pos < len(t.src) {
		c := t.src[t.pos]
		if c == quote {
			t.pos++
			t.tokens = append(t.tokens, jsToken{kind: jsString, text: value.String(), offset: start})
			return nil
		}
		if c == '\n' || c == '\r' {
			break
		}
		if c == '\\' {
			decoded, width := decodeJSEscape(t.src[t.pos:])
			value.WriteString(decoded)
			t.pos += width
			continue
		}
		value.WriteByte(c)
		t.pos++
	}
	return &jsTokenError{code: "invalid_view", message: "The view contains unfinished text", offset: start}
}

func (t *jsTokenizer) scanTemplate() error {
	start := t.pos
	t.pos++
	chunk := strings.Builder{}
	chunkOffset := t.pos
	flush := func() {
		if chunk.Len() > 0 {
			t.tokens = append(t.tokens, jsToken{kind: jsTemplate, text: chunk.String(), offset: chunkOffset})
			chunk.Reset()
		}
	}
	for t.pos < len(t.src) {
		c := t.src[t.pos]
		switch {
		case c == '`':
			flush()
			t.pos++
			return nil
		case c == '\\':
			decoded, width := decodeJSEscape(t.src[t.pos:])
			chunk.WriteString(decoded)
			t.pos += width
		case c == '$' && strings.HasPrefix(t.src[t.pos:], "${"):
			flush()
			t.pos += 2
			if err := t.scan(true, 0); err != nil {
				return err
			}
			chunkOffset = t.pos
		default:
			chunk.WriteByte(c)
			t.pos++
		}
	}
	return &jsTokenError{code: "invalid_view", message: "The view contains unfinished template text", offset: start}
}

func isJSIdentStartRune(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

func isJSIdentPartRune(r rune) bool {
	return isJSIdentStartRune(r) || unicode.IsDigit(r) ||
		unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Pc, r)
}

func isJSNumberPart(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '.' || c == '_'
}

var simpleJSEscapes = map[byte]string{
	'n': "\n", 'r': "\r", 't': "\t", 'b': "\b", 'f': "\f", 'v': "\v", '0': "\x00", '\n': "",
}

func decodeJSEscape(src string) (string, int) {
	if len(src) < 2 || src[0] != '\\' {
		return src[0:1], 1
	}
	if value, ok := simpleJSEscapes[src[1]]; ok {
		return value, 2
	}
	switch src[1] {
	case 'x':
		if len(src) >= 4 {
			if value, err := strconv.ParseUint(src[2:4], 16, 8); err == nil {
				return string(rune(value)), 4
			}
		}
	case 'u':
		return decodeUnicodeEscape(src)
	}
	return src[1:2], 2
}

func decodeUnicodeEscape(src string) (string, int) {
	if len(src) >= 3 && src[2] == '{' {
		end := strings.IndexByte(src[3:], '}')
		if end >= 0 {
			if value, err := strconv.ParseUint(src[3:3+end], 16, 32); err == nil {
				return string(rune(value)), 4 + end
			}
		}
		return "u", 2
	}
	if len(src) >= 6 {
		if value, err := strconv.ParseUint(src[2:6], 16, 32); err == nil {
			return string(rune(value)), 6
		}
	}
	return "u", 2
}

var reservedViewNames = map[string]bool{
	"host": true, "React": true, "registry": true, "openChat": true, "statusResource": true,
	"StatusFrame": true, "Card": true, "CardHeader": true, "CardTitle": true, "CardContent": true,
	"Badge": true, "Action": true, "Button": true, "Row": true, "TasksFrame": true, "TaskList": true,
	"TaskRow": true, "Columns": true, "Column": true, "tasksResource": true, "openTask": true,
	"Stack": true, "Form": true, "Input": true, "Textarea": true, "Checkbox": true, "Select": true,
	"Progress": true, "EmptyState": true, "ListItem": true, "Chart": true, "Table": true, "Tabs": true, "Markdown": true, "FilePicker": true, "Switch": true, "ConfirmButton": true, "CopyButton": true, "useState": true, "useSaved": true,
	"useInterval": true, "useNow": true, "useDownload": true,
	"useWorkflows": true, "useCreateTask": true, "useMoveTask": true, "useSendToChat": true, "SaveState": true, "TaskAction": true,
}

func validViewFunctionName(name string) bool {
	return name != "" && name[0] >= 'A' && name[0] <= 'Z' && !reservedViewNames[name]
}

var forbiddenViewNames = map[string]bool{
	"import": true, "require": true, "eval": true, "Function": true,
	"globalThis": true, "window": true, "document": true,
	"constructor": true, "prototype": true, "__proto__": true, "this": true,
}

var literalColourPattern = regexp.MustCompile(`(?i)^(#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})|rgba?\(|hsla?\(|oklch\()`)

var jsIdentifierPattern = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

func buildRecipeModule(pluginID string, viewJS []byte) ([]byte, []CheckDiagnostic) {
	tokens, err := tokenizeJS(string(viewJS))
	if err != nil {
		return nil, []CheckDiagnostic{tokenErrorDiagnostic(err)}
	}
	diags, exportOffset, name := viewStructureDiagnostics(tokens)
	if len(diags) > 0 {
		return nil, diags
	}
	body, ok := stripDefaultExportAt(string(viewJS), exportOffset)
	if !ok {
		return nil, []CheckDiagnostic{recipeStructureDiag("top_level_code", "The view must be one export default function with optional top-level types, pure consts, or helper functions")}
	}
	bindings := recipeTaskHookBindings(tokens)
	idJSON, _ := json.Marshal(pluginID)
	pathJSON, _ := json.Marshal("/plugins/" + pluginID)
	module := fmt.Sprintf(cardModuleTemplate, idJSON, bindings, indentBlock(body, "    "), pathJSON, name)
	return []byte(module), nil
}

const cardModuleTemplate = `/* eslint-disable no-unused-vars */
window.registerKandevPlugin(%s, {
  initialize(registry, host) {
    const React = host.React;
    const { Card, CardHeader, CardTitle, CardContent, Badge, Action, Button, TaskList, TaskRow, Columns, Column, Form, Input, Textarea, Checkbox, Select, Progress, EmptyState, ListItem, Chart, Table, Tabs, Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;
    const isActionRow = (children) => {
      const items = React.Children.toArray(children);
      return items.length > 0 && items.every((child) => React.isValidElement(child) && (child.type === Button || child.type === Action || child.type === ConfirmButton || child.type === CopyButton));
    };
    const Row = (props) => React.createElement("div", { className: "flex min-w-0 flex-wrap items-center " + (isActionRow(props.children) ? "justify-start" : "justify-between") + " gap-x-3 gap-y-2" }, props.children);
    const Stack = (props) => React.createElement("div", { className: "flex min-w-0 flex-col gap-3" }, props.children);
    const useState = React.useState;
    const useSaved = host.cardV1.useSaved;
    const useInterval = host.cardV1.useInterval;
    const useNow = host.cardV1.useNow;
    const useDownload = host.cardV1.useDownload;
    const useWorkflows = host.cardV1.useWorkflows;
    const openChat = () => host.dataV1.openChat();
    const statusResource = host.dataV1.selectedAgent();
    const StatusFrame = (props) => React.createElement(host.ui.StatusFrame, { ...props, resource: statusResource, onStart: openChat });
%s
%s
    registry.registerRoute(%s, function PluginView() {
      return React.createElement(%s, { openChat });
    });
  },
}, import.meta.url);
`

func recipeTaskHookBindings(tokens []jsToken) string {
	var bindings []string
	if jsTokensContainIdentifier(tokens, "TasksFrame") {
		bindings = append(bindings,
			"    const tasksResource = host.dataV1.openTasks();",
			"    const openTask = (id) => host.dataV1.openTask(id);",
			"    const TasksFrame = (props) => React.createElement(host.ui.TasksFrame, { ...props, resource: tasksResource, onOpenTask: openTask, onStart: openChat });",
		)
	}
	for _, hook := range []string{"useCreateTask", "useMoveTask", "useSendToChat"} {
		if jsTokensContainIdentifier(tokens, hook) {
			bindings = append(bindings, "    const "+hook+" = host.cardV1."+hook+";")
		}
	}
	return strings.Join(bindings, "\n")
}

func jsTokensContainIdentifier(tokens []jsToken, name string) bool {
	for _, token := range tokens {
		if token.kind == jsIdentifier && token.text == name {
			return true
		}
	}
	return false
}

func tokenErrorDiagnostic(err error) CheckDiagnostic {
	var tokenErr *jsTokenError
	if errors.As(err, &tokenErr) {
		return recipeStructureDiag(tokenErr.code, tokenErr.message)
	}
	return recipeStructureDiag("invalid_view", "The view could not be read")
}

func recipeStructureDiag(code, message string) CheckDiagnostic {
	return CheckDiagnostic{Phase: phaseRecipe, File: viewFileName, Code: code, Message: message}
}

func viewStructureDiagnostics(tokens []jsToken) ([]CheckDiagnostic, int, string) {
	var diags []CheckDiagnostic
	exportIdx, name, reservedHelpers, shaped := parseTopLevelView(tokens)
	exportOffset := -1
	if !shaped || !jsIdentifierPattern.MatchString(name) {
		diags = append(diags, recipeStructureDiag("top_level_code", "The view must be one export default function with optional top-level types, pure consts, or helper functions"))
	} else {
		exportOffset = tokens[exportIdx].offset
		if !validViewFunctionName(name) {
			diags = append(diags, recipeStructureDiag("reserved_name", "Use a function name that starts with a capital letter and is not a host name"))
		}
	}
	for _, helper := range reservedHelpers {
		diags = append(diags, recipeStructureDiag("reserved_name", fmt.Sprintf("The helper name %q conflicts with a host name", helper)))
	}
	seen := map[string]bool{}
	for _, tok := range tokens {
		if tok.kind == jsIdentifier && forbiddenViewNames[tok.text] && !seen[tok.text] {
			seen[tok.text] = true
			diags = append(diags, recipeStructureDiag("forbidden_identifier", fmt.Sprintf("The name %q cannot be used in a view", tok.text)))
		}
		if (tok.kind == jsString || tok.kind == jsTemplate) && isLiteralColour(tok.text) {
			diags = append(diags, recipeStructureDiag("literal_color", "Use theme colours instead of fixed colours"))
		}
	}
	return capDiagnostics(diags), exportOffset, name
}

func isReservedHelperName(name string) bool {
	return reservedViewNames[name] || name == "PluginView"
}

//nolint:cyclop,gocognit // Single pass validates top-level exports, helpers, and pure bindings.
func parseTopLevelView(tokens []jsToken) (exportIdx int, viewName string, reservedHelpers []string, ok bool) {
	foundDefault := false
	for i := 0; i < len(tokens); {
		switch {
		case isName(tokens[i], "export"):
			if foundDefault || i+6 >= len(tokens) || !isName(tokens[i+1], "default") ||
				!isName(tokens[i+2], "function") || tokens[i+3].kind != jsIdentifier || !tokens[i+4].isPunct("(") {
				return 0, "", nil, false
			}
			paramsEnd := matchDelimiter(tokens, i+4, "(", ")")
			if paramsEnd < 0 || paramsEnd+1 >= len(tokens) || !tokens[paramsEnd+1].isPunct("{") {
				return 0, "", nil, false
			}
			bodyClose := matchDelimiter(tokens, paramsEnd+1, "{", "}")
			if bodyClose < 0 {
				return 0, "", nil, false
			}
			exportIdx = i
			viewName = tokens[i+3].text
			foundDefault = true
			i = bodyClose + 1
		case isName(tokens[i], "function"):
			if i+4 >= len(tokens) || tokens[i+1].kind != jsIdentifier || !tokens[i+2].isPunct("(") {
				return 0, "", nil, false
			}
			if isReservedHelperName(tokens[i+1].text) {
				reservedHelpers = append(reservedHelpers, tokens[i+1].text)
			}
			paramsEnd := matchDelimiter(tokens, i+2, "(", ")")
			if paramsEnd < 0 || paramsEnd+1 >= len(tokens) || !tokens[paramsEnd+1].isPunct("{") {
				return 0, "", nil, false
			}
			bodyClose := matchDelimiter(tokens, paramsEnd+1, "{", "}")
			if bodyClose < 0 {
				return 0, "", nil, false
			}
			i = bodyClose + 1
		case isName(tokens[i], "const"):
			if i+4 >= len(tokens) || tokens[i+1].kind != jsIdentifier || !tokens[i+2].isPunct("=") {
				return 0, "", nil, false
			}
			if isReservedHelperName(tokens[i+1].text) {
				reservedHelpers = append(reservedHelpers, tokens[i+1].text)
			}
			semi, pure := parsePureConstInitializer(tokens, i+3)
			if !pure || semi >= len(tokens) || !tokens[semi].isPunct(";") {
				return 0, "", nil, false
			}
			i = semi + 1
		default:
			return 0, "", nil, false
		}
	}
	if !foundDefault {
		return 0, "", nil, false
	}
	return exportIdx, viewName, reservedHelpers, true
}

func isArrowTokenPair(tokens []jsToken, idx int) bool {
	return idx+1 < len(tokens) && tokens[idx].isPunct("=") && tokens[idx+1].isPunct(">")
}

//nolint:cyclop // Matches balanced delimiters for arrow expression bodies without a full AST.
func parseArrowBody(tokens []jsToken, start int) (int, bool) {
	if start >= len(tokens) {
		return -1, false
	}
	if tokens[start].isPunct("{") {
		bodyClose := matchDelimiter(tokens, start, "{", "}")
		if bodyClose < 0 || bodyClose+1 >= len(tokens) || !tokens[bodyClose+1].isPunct(";") {
			return -1, false
		}
		return bodyClose + 1, true
	}
	parenDepth, bracketDepth, braceDepth := 0, 0, 0
	for i := start; i < len(tokens); i++ {
		tok := tokens[i]
		if parenDepth == 0 && bracketDepth == 0 && braceDepth == 0 {
			if tok.isPunct(";") {
				if i == start {
					return -1, false
				}
				return i, true
			}
			if tok.isPunct(",") {
				return -1, false
			}
		}
		switch {
		case tok.isPunct("("):
			parenDepth++
		case tok.isPunct(")"):
			if parenDepth == 0 {
				return -1, false
			}
			parenDepth--
		case tok.isPunct("["):
			bracketDepth++
		case tok.isPunct("]"):
			if bracketDepth == 0 {
				return -1, false
			}
			bracketDepth--
		case tok.isPunct("{"):
			braceDepth++
		case tok.isPunct("}"):
			if braceDepth == 0 {
				return -1, false
			}
			braceDepth--
		}
	}
	return -1, false
}

//nolint:cyclop // Accepts function expressions, arrows, and pure data initializers in one pass.
func parsePureConstInitializer(tokens []jsToken, start int) (int, bool) {
	if start >= len(tokens) {
		return -1, false
	}
	// Non-invoked function expression: function [name](...) { ... };
	if isName(tokens[start], "function") {
		p := start + 1
		if p < len(tokens) && tokens[p].kind == jsIdentifier {
			p++
		}
		if p >= len(tokens) || !tokens[p].isPunct("(") {
			return -1, false
		}
		paramsEnd := matchDelimiter(tokens, p, "(", ")")
		if paramsEnd < 0 || paramsEnd+1 >= len(tokens) || !tokens[paramsEnd+1].isPunct("{") {
			return -1, false
		}
		bodyClose := matchDelimiter(tokens, paramsEnd+1, "{", "}")
		if bodyClose < 0 || bodyClose+1 >= len(tokens) || !tokens[bodyClose+1].isPunct(";") {
			return -1, false
		}
		return bodyClose + 1, true
	}
	// Non-invoked arrow function: (...) => ...;
	if tokens[start].isPunct("(") {
		paramsEnd := matchDelimiter(tokens, start, "(", ")")
		if paramsEnd >= 0 && isArrowTokenPair(tokens, paramsEnd+1) {
			return parseArrowBody(tokens, paramsEnd+3)
		}
		return -1, false
	}
	// Non-invoked single-param arrow function: x => ...;
	if tokens[start].kind == jsIdentifier && isArrowTokenPair(tokens, start+1) {
		return parseArrowBody(tokens, start+3)
	}
	// Pure data literal (numbers, strings, booleans, null, undefined, arrays, plain objects).
	next, ok := parsePureDataExpr(tokens, start)
	if !ok || next >= len(tokens) || !tokens[next].isPunct(";") {
		return -1, false
	}
	return next, true
}

//nolint:cyclop // Recognizes each allowed pure JSON-like literal token form.
func parsePureDataExpr(tokens []jsToken, start int) (int, bool) {
	if start >= len(tokens) {
		return -1, false
	}
	tok := tokens[start]
	switch {
	case tok.kind == jsNumber || tok.kind == jsString:
		return start + 1, true
	case tok.kind == jsIdentifier && (tok.text == "true" || tok.text == "false" || tok.text == nullJSONValue || tok.text == "undefined"):
		return start + 1, true
	case (tok.isPunct("-") || tok.isPunct("+")) && start+1 < len(tokens) && tokens[start+1].kind == jsNumber:
		return start + 2, true
	case tok.isPunct("["):
		return parsePureArray(tokens, start)
	case tok.isPunct("{"):
		return parsePureObject(tokens, start)
	default:
		return -1, false
	}
}

func parsePureArray(tokens []jsToken, start int) (int, bool) {
	i := start + 1
	for i < len(tokens) {
		if tokens[i].isPunct("]") {
			return i + 1, true
		}
		next, ok := parsePureDataExpr(tokens, i)
		if !ok || next >= len(tokens) {
			return -1, false
		}
		i = next
		if tokens[i].isPunct(",") {
			i++
			continue
		}
		if tokens[i].isPunct("]") {
			return i + 1, true
		}
		return -1, false
	}
	return -1, false
}

func parsePureObject(tokens []jsToken, start int) (int, bool) {
	i := start + 1
	for i < len(tokens) {
		if tokens[i].isPunct("}") {
			return i + 1, true
		}
		key := tokens[i]
		if key.kind != jsIdentifier && key.kind != jsString && key.kind != jsNumber {
			return -1, false
		}
		if i+1 >= len(tokens) || !tokens[i+1].isPunct(":") {
			return -1, false
		}
		next, ok := parsePureDataExpr(tokens, i+2)
		if !ok || next >= len(tokens) {
			return -1, false
		}
		i = next
		if tokens[i].isPunct(",") {
			i++
			continue
		}
		if tokens[i].isPunct("}") {
			return i + 1, true
		}
		return -1, false
	}
	return -1, false
}

func isName(token jsToken, name string) bool {
	return token.kind == jsIdentifier && token.text == name
}

func matchDelimiter(tokens []jsToken, start int, open, close string) int {
	depth := 0
	for i := start; i < len(tokens); i++ {
		if tokens[i].isPunct(open) {
			depth++
		} else if tokens[i].isPunct(close) {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isLiteralColour(value string) bool {
	return literalColourPattern.MatchString(strings.TrimSpace(value))
}

func stripDefaultExportAt(viewJS string, exportOffset int) (string, bool) {
	if exportOffset < 0 || exportOffset > len(viewJS) {
		return "", false
	}
	prefix := viewJS[:exportOffset]
	rest, ok := strings.CutPrefix(viewJS[exportOffset:], "export")
	if !ok {
		return "", false
	}
	rest = strings.TrimLeft(rest, " \t\r\n")
	rest, ok = strings.CutPrefix(rest, "default")
	if !ok {
		return "", false
	}
	rest = strings.TrimLeft(rest, " \t\r\n")
	if !strings.HasPrefix(rest, "function") {
		return "", false
	}
	return strings.TrimSpace(prefix + rest), true
}

func indentBlock(block, prefix string) string {
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}
