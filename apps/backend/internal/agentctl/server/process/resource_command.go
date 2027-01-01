package process

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/kandev/kandev/internal/common/securityutil"
)

const (
	commandMask = "***"
	// A longer command is cut before masking, at a word boundary.
	maxResourceCommandInput = 8 << 10

	secretWords = `(?:pass(?:word|wd|phrase)?|pwd|secret|token|api[-_]?key|access[-_]?key|private[-_]?key|credentials?|auth|cookie)`
	secretFlag  = `--?[a-z0-9_-]*` + secretWords + `[a-z0-9_-]*`
	shellValue  = `(?:"[^"]*"|'[^']*'|\S+)`
)

var secretFlagName = regexp.MustCompile(`(?i)^` + secretFlag + `$`)

type commandMaskRule struct {
	pattern *regexp.Regexp
	replace string
}

// These cover forms the shared credential rules do not know. A command line is
// free text, so masking is best effort and prefers hiding too much.
var commandMaskRules = []commandMaskRule{
	{regexp.MustCompile(`(?i)((?:^|\s)` + secretFlag + `)(\s+|=)` + shellValue), "$1$2" + commandMask},
	{regexp.MustCompile(`(\s(?:-u|--user|--proxy-user))(\s+|=|)(?:"[^"]*:[^"]*"|'[^']*:[^']*'|[^\s"']+:\S+)`), "$1$2" + commandMask},
	{regexp.MustCompile(`(\b(?:mysql|mariadb)[a-z-]*\b[^|;&]*?\s-p)` + shellValue), "$1" + commandMask},
	{regexp.MustCompile(`(\bsshpass\s+-p\s*)` + shellValue), "$1" + commandMask},
	{regexp.MustCompile(`(\bredis-cli\b[^|;&]*?\s-a\s+)` + shellValue), "$1" + commandMask},
	{regexp.MustCompile(`(?i)(\b[a-z0-9_]*(?:pass|pwd|key|auth|credentials?|dsn)[a-z0-9_]*=)` + shellValue), "$1" + commandMask},
	{regexp.MustCompile(`(?i)(\b(?:cookie|[a-z0-9-]*(?:auth|key)[a-z0-9-]*):\s*)[^"'\r\n]+`), "$1" + commandMask},
	{regexp.MustCompile(`(://[^\s?#"']*)[?#][^\s"']*`), "$1?" + commandMask},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_.-]+`), commandMask},
}

var (
	commandWord = regexp.MustCompile(`[^\s"'=:,;|&()<>@]+`)
	homePath    = regexp.MustCompile(`(?:/home|/Users)/[^/\s"']+|(?i:[a-z]:\\Users\\)[^\\\s"']+`)
)

// resourceCommand is the command line shown in the usage details.
func resourceCommand(args []string) string {
	text, isScript := shellCommandScript(args)
	if !isScript {
		text = strings.Join(maskSecretArgs(args), " ")
	}
	if len(text) > maxResourceCommandInput {
		text = text[:maxResourceCommandInput]
		text = text[:max(0, strings.LastIndexAny(text, " \t\n"))]
	}
	for _, rule := range commandMaskRules {
		text = rule.pattern.ReplaceAllString(text, rule.replace)
	}
	text = securityutil.SanitizeCredentialsUnbounded(text)
	text = commandWord.ReplaceAllStringFunc(text, maskOpaqueWord)
	text = homePath.ReplaceAllString(text, "~")
	return truncateCommand(strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " "))
}

// resourceProgram names the executable from argv[0] alone, so a path that contains
// spaces still yields its file name.
func resourceProgram(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return resourceCommand([]string{programBase(args[0])})
}

// resourceArguments is the masked command line without its executable.
func resourceArguments(args []string) string {
	if len(args) < 2 {
		return ""
	}
	return resourceCommand(args[1:])
}

var windowsExecutable = regexp.MustCompile(`^(?:[A-Za-z]:|\\\\)`)

// programBase keeps the text after the last separator. Backslashes separate
// only for Windows-style paths, where they are not legal in a POSIX file name.
func programBase(executable string) string {
	separators := "/"
	if windowsExecutable.MatchString(executable) {
		separators = `/\`
	}
	return executable[strings.LastIndexAny(executable, separators)+1:]
}

// maskSecretArgs hides whole arguments while their boundaries are still known.
func maskSecretArgs(args []string) []string {
	masked := make([]string, len(args))
	for i, arg := range args {
		name, _, assigned := strings.Cut(arg, "=")
		switch {
		case i > 0 && secretFlagName.MatchString(args[i-1]):
			masked[i] = commandMask
		case assigned && secretFlagName.MatchString(name):
			masked[i] = name + "=" + commandMask
		default:
			masked[i] = arg
		}
	}
	return masked
}

func isPathOrFlag(word string) bool {
	return strings.ContainsAny(word, `.\`) || strings.HasPrefix(word, "-") ||
		strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~")
}

// maskOpaqueWord hides words that look like generated keys. Paths, flags and
// file names stay readable.
func maskOpaqueWord(word string) string {
	var lower, upper, digits int
	for _, r := range word {
		switch {
		case unicode.IsLower(r):
			lower++
		case unicode.IsUpper(r):
			upper++
		case unicode.IsDigit(r):
			digits++
		}
	}
	if isPathOrFlag(word) || digits < 2 || lower+upper == 0 {
		return word
	}
	if strings.Contains(word, "/") {
		// Base64 has slashes too, but mixes cases.
		if len(word) >= 32 && lower > 0 && upper > 0 {
			return commandMask
		}
		return word
	}
	if len(word) >= 20 {
		return commandMask
	}
	return word
}
