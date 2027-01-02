package providers

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// OS name constants used for runtime.GOOS comparisons.
const (
	osDarwin  = "darwin"
	osLinux   = "linux"
	osWindows = "windows"
)

type SystemProvider struct {
	assets systemAssets
}

func NewSystemProvider() *SystemProvider {
	return &SystemProvider{}
}

func (p *SystemProvider) Available() bool {
	// Suppress OS-level notifications during e2e runs so Playwright sessions
	// don't pop osascript / notify-send / powershell toasts on the developer's
	// machine every time a session transitions to WAITING_FOR_INPUT. The
	// frontend WS handler still fires through the Local provider (and is
	// captured by the e2e Notification stub) so tests retain visibility.
	if os.Getenv("KANDEV_E2E_MOCK") == "true" {
		return false
	}
	switch runtime.GOOS {
	case osDarwin:
		return true
	case osWindows:
		_, err := exec.LookPath("powershell.exe")
		return err == nil
	case osLinux:
		if isWSL() {
			_, err := exec.LookPath("powershell.exe")
			return err == nil
		}
		if _, err := exec.LookPath("notify-send"); err == nil {
			return true
		}
		if _, err := exec.LookPath("zenity"); err == nil {
			return true
		}
		return false
	default:
		return false
	}
}

func (p *SystemProvider) Validate(config map[string]interface{}) error {
	_, err := parseSystemConfig(config)
	return err
}

func (p *SystemProvider) Send(ctx context.Context, message Message) error {
	// Defense-in-depth match for the e2e gate in Available(): if a System
	// provider was pre-seeded into the DB before KANDEV_E2E_MOCK was set,
	// still skip the shell-out so tests stay quiet.
	if os.Getenv("KANDEV_E2E_MOCK") == "true" {
		return nil
	}
	cfg, err := parseSystemConfig(message.Config)
	if err != nil {
		return err
	}
	title, body := localizedSystemMessage(cfg, message)
	if err := p.sendNotification(ctx, cfg, title, body); err != nil {
		return err
	}
	if cfg.SoundEnabled {
		_ = p.playSound(ctx, cfg)
	}
	return nil
}

type systemConfig struct {
	SoundEnabled bool
	SoundFile    string
	AppName      string
	IconPath     string
	Locale       string
	TimeoutMS    int
}

func parseSystemConfig(raw map[string]interface{}) (systemConfig, error) {
	cfg := systemConfig{
		SoundEnabled: false,
		SoundFile:    "",
		AppName:      "Kandev",
		IconPath:     "",
		Locale:       systemNotificationLocale(),
		TimeoutMS:    10000,
	}
	if raw == nil {
		return cfg, nil
	}
	if err := applySystemConfigFields(&cfg, raw); err != nil {
		return cfg, err
	}
	if cfg.TimeoutMS <= 0 {
		cfg.TimeoutMS = 10000
	}
	return cfg, nil
}

func applySystemConfigFields(cfg *systemConfig, raw map[string]interface{}) error {
	if err := parseSoundEnabled(cfg, raw); err != nil {
		return err
	}
	if err := parseSoundFile(cfg, raw); err != nil {
		return err
	}
	if err := parseAppName(cfg, raw); err != nil {
		return err
	}
	if err := parseIconPath(cfg, raw); err != nil {
		return err
	}
	if err := parseLocale(cfg, raw); err != nil {
		return err
	}
	return parseTimeoutMS(cfg, raw)
}

func parseLocale(cfg *systemConfig, raw map[string]interface{}) error {
	value, ok := raw["locale"]
	if !ok {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("locale must be a string")
	}
	if locale := strings.TrimSpace(text); locale != "" {
		cfg.Locale = locale
	}
	return nil
}

func parseSoundEnabled(cfg *systemConfig, raw map[string]interface{}) error {
	value, ok := raw["sound_enabled"]
	if !ok {
		return nil
	}
	enabled, ok := value.(bool)
	if !ok {
		return fmt.Errorf("sound_enabled must be a boolean")
	}
	cfg.SoundEnabled = enabled
	return nil
}

func parseSoundFile(cfg *systemConfig, raw map[string]interface{}) error {
	value, ok := raw["sound_file"]
	if !ok {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("sound_file must be a string")
	}
	cfg.SoundFile = strings.TrimSpace(text)
	return nil
}

func parseAppName(cfg *systemConfig, raw map[string]interface{}) error {
	value, ok := raw["app_name"]
	if !ok {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("app_name must be a string")
	}
	if trimmed := strings.TrimSpace(text); trimmed != "" {
		cfg.AppName = trimmed
	}
	return nil
}

func parseIconPath(cfg *systemConfig, raw map[string]interface{}) error {
	value, ok := raw["icon_path"]
	if !ok {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("icon_path must be a string")
	}
	cfg.IconPath = strings.TrimSpace(text)
	return nil
}

func parseTimeoutMS(cfg *systemConfig, raw map[string]interface{}) error {
	value, ok := raw["timeout_ms"]
	if !ok {
		return nil
	}
	switch v := value.(type) {
	case float64:
		cfg.TimeoutMS = int(v)
	case int:
		cfg.TimeoutMS = v
	case int64:
		cfg.TimeoutMS = int(v)
	case string:
		if strings.TrimSpace(v) != "" {
			parsed, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return fmt.Errorf("timeout_ms must be a number")
			}
			cfg.TimeoutMS = parsed
		}
	default:
		return fmt.Errorf("timeout_ms must be a number")
	}
	return nil
}

func (p *SystemProvider) sendNotification(ctx context.Context, cfg systemConfig, title, body string) error {
	if cfg.IconPath == "" {
		if iconPath, err := p.assets.ensureIcon(); err == nil {
			cfg.IconPath = iconPath
		}
	}
	switch runtime.GOOS {
	case osDarwin:
		return p.sendDarwinNotification(ctx, cfg, title, body)
	case osLinux:
		if isWSL() {
			return p.sendWindowsNotification(ctx, cfg, title, body)
		}
		return p.sendLinuxNotification(ctx, cfg, title, body)
	case osWindows:
		return p.sendWindowsNotification(ctx, cfg, title, body)
	default:
		return fmt.Errorf("system notifications not supported on %s", runtime.GOOS)
	}
}

func systemNotificationLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return "en"
}

func localizedSystemMessage(cfg systemConfig, message Message) (string, string) {
	if len(message.RuntimeUpdates) < 2 {
		return message.Title, message.Body
	}
	count := len(message.RuntimeUpdates)
	switch systemMessageLanguage(cfg.Locale) {
	case "pt":
		return fmt.Sprintf("%d atualizações de runtime de agentes disponíveis", count), "Reveja as versões de runtime em Definições > Agentes."
	case "zh-cn":
		return fmt.Sprintf("有 %d 个代理运行时更新可用", count), "请在“设置”>“代理”中查看运行时版本。"
	case "zh-hk":
		return fmt.Sprintf("有 %d 個代理執行環境更新可用", count), "請前往「設定」>「代理」查看執行環境版本。"
	case "zh-tw":
		return fmt.Sprintf("有 %d 個代理執行環境更新可用", count), "請前往「設定」>「代理」檢視執行環境版本。"
	case "ja":
		return fmt.Sprintf("エージェントランタイムの更新が%d件あります", count), "設定 > エージェントでランタイムのバージョンを確認してください。"
	case "ko":
		return fmt.Sprintf("에이전트 런타임 업데이트 %d개를 사용할 수 있습니다", count), "설정 > 에이전트에서 런타임 버전을 확인하세요."
	case "fr":
		return fmt.Sprintf("%d mises à jour de l'environnement d'exécution des agents disponibles", count), "Consultez les versions dans Paramètres > Agents."
	case "ru":
		return fmt.Sprintf("Обновления сред выполнения агентов (%d)", count), "Посмотрите новые версии в разделе «Настройки → Агенты»."
	default:
		return message.Title, message.Body
	}
}

func systemMessageLanguage(locale string) string {
	value := strings.ToLower(strings.TrimSpace(locale))
	value = strings.SplitN(value, ".", 2)[0]
	value = strings.SplitN(value, "@", 2)[0]
	value = strings.ReplaceAll(value, "_", "-")
	switch {
	case strings.HasPrefix(value, "pt"):
		return "pt"
	case value == "zh",
		strings.HasPrefix(value, "zh-cn"),
		strings.HasPrefix(value, "zh-sg"),
		strings.HasPrefix(value, "zh-hans"):
		return "zh-cn"
	case strings.HasPrefix(value, "zh-hk"),
		strings.HasPrefix(value, "zh-mo"),
		strings.HasPrefix(value, "zh-hant-hk"),
		strings.HasPrefix(value, "zh-hant-mo"):
		return "zh-hk"
	case strings.HasPrefix(value, "zh-tw"), strings.HasPrefix(value, "zh-hant"):
		return "zh-tw"
	case strings.HasPrefix(value, "ja"):
		return "ja"
	case strings.HasPrefix(value, "ko"):
		return "ko"
	case strings.HasPrefix(value, "fr"):
		return "fr"
	case value == "ru", strings.HasPrefix(value, "ru-"):
		return "ru"
	default:
		return "en"
	}
}

func (p *SystemProvider) sendDarwinNotification(ctx context.Context, cfg systemConfig, title, body string) error {
	if _, err := exec.LookPath("terminal-notifier"); err == nil {
		args := []string{"-title", title, "-message", body, "-group", "kandev"}
		if cfg.IconPath != "" {
			args = append(args, "-contentImage", cfg.IconPath)
		}
		return runCommand(ctx, "terminal-notifier", args...)
	}
	return runCommand(ctx, "osascript", osascriptNotifyArgs(title, body)...)
}

func (p *SystemProvider) sendWindowsNotification(ctx context.Context, cfg systemConfig, title, body string) error {
	scriptPath, err := p.assets.ensureScript()
	if err != nil {
		return err
	}
	path := scriptPath
	iconPath := cfg.IconPath
	if isWSL() {
		if converted, err := wslPathToWindows(scriptPath); err == nil {
			path = converted
		}
		if iconPath != "" {
			if converted, err := wslPathToWindows(iconPath); err == nil {
				iconPath = converted
			}
		}
	}
	args := []string{
		"-NoProfile",
		"-ExecutionPolicy",
		"Bypass",
		"-File",
		path,
		"-Title",
		title,
		"-Message",
		body,
		"-AppName",
		cfg.AppName,
		"-TimeoutMs",
		strconv.Itoa(cfg.TimeoutMS),
	}
	if iconPath != "" {
		args = append(args, "-IconPath", iconPath)
	}
	return runCommand(ctx, "powershell.exe", args...)
}

func (p *SystemProvider) sendLinuxNotification(ctx context.Context, cfg systemConfig, title, body string) error {
	if _, err := exec.LookPath("notify-send"); err == nil {
		args := []string{"-t", strconv.Itoa(cfg.TimeoutMS)}
		if cfg.IconPath != "" {
			args = append(args, "-i", cfg.IconPath)
		}
		args = append(args, "--", title, body)
		return runCommand(ctx, "notify-send", args...)
	}
	if _, err := exec.LookPath("zenity"); err == nil {
		message := strings.TrimSpace(fmt.Sprintf("%s\n%s", title, body))
		args := []string{"--notification", "--text", message}
		if cfg.IconPath != "" {
			args = append(args, "--window-icon="+cfg.IconPath)
		}
		return runCommand(ctx, "zenity", args...)
	}
	return fmt.Errorf("notify-send or zenity is required for system notifications")
}

func (p *SystemProvider) playSound(ctx context.Context, cfg systemConfig) error {
	switch runtime.GOOS {
	case osDarwin:
		soundPath := cfg.SoundFile
		if soundPath == "" {
			soundPath = "/System/Library/Sounds/Glass.aiff"
		}
		return runCommand(ctx, "afplay", soundPath)
	case osLinux:
		if isWSL() {
			return p.playWindowsSound(ctx, cfg)
		}
		if cfg.SoundFile != "" {
			if _, err := exec.LookPath("paplay"); err == nil {
				return runCommand(ctx, "paplay", cfg.SoundFile)
			}
			if _, err := exec.LookPath("aplay"); err == nil {
				return runCommand(ctx, "aplay", cfg.SoundFile)
			}
		}
		return runCommand(ctx, "sh", "-c", "printf '\\a'")
	case osWindows:
		return p.playWindowsSound(ctx, cfg)
	default:
		return nil
	}
}

func (p *SystemProvider) playWindowsSound(ctx context.Context, cfg systemConfig) error {
	if cfg.SoundFile != "" {
		soundPath := cfg.SoundFile
		if isWSL() {
			if converted, err := wslPathToWindows(soundPath); err == nil {
				soundPath = converted
			}
		}
		script := fmt.Sprintf(`(New-Object Media.SoundPlayer "%s").PlaySync()`, escapePowerShell(soundPath))
		return runCommand(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-c", script)
	}
	return runCommand(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-c", "[console]::beep(800,200)")
}

// osascriptNotifyArgs builds the osascript argument vector for a macOS
// notification. Title and body are passed as run-handler arguments (item 1/2 of
// argv) rather than interpolated into the AppleScript source. osascript treats
// everything after the trailing `-e` script fragment as arguments to `run`, so
// attacker-controlled title/body text is delivered as opaque string data and
// can never break out of a string literal to execute as AppleScript (e.g.
// `do shell script`). This closes the AppleScript-injection RCE that arose when
// untrusted external-integration issue titles were interpolated and escaped by
// quote-replacement alone (a trailing backslash defeated that escaping).
//
// The `--` terminates osascript option parsing before the positional title/body.
// Without it a title of e.g. "-e" would be consumed as another script-fragment
// flag, turning the following body into AppleScript source and reopening the
// injection; the terminator guarantees untrusted text always lands in argv.
func osascriptNotifyArgs(title, body string) []string {
	return []string{
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
		"-e", "end run",
		"--", title, body,
	}
}

// escapePowerShell neutralizes PowerShell double-quoted-string metacharacters
// so an operator-supplied sound path cannot inject code into the `-c` script.
// Inside a double-quoted string PowerShell treats the backtick as the escape
// character and expands `$(...)` sub-expressions and `$var` references, so all
// three must be neutralized. Order matters: the backtick is doubled first,
// otherwise the escapes added for `$` and `"` would themselves be corrupted.
func escapePowerShell(value string) string {
	value = strings.ReplaceAll(value, "`", "``")
	value = strings.ReplaceAll(value, "$", "`$")
	value = strings.ReplaceAll(value, `"`, "`\"")
	return value
}

func runCommand(ctx context.Context, name string, args ...string) error {
	timeout := 5 * time.Second
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Run()
}

func isWSL() bool {
	if runtime.GOOS != osLinux {
		return false
	}
	if os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "" {
		return true
	}
	data, err := os.ReadFile("/proc/version")
	if err != nil {
		return false
	}
	lower := strings.ToLower(string(data))
	return strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl")
}

func wslPathToWindows(path string) (string, error) {
	cmd := exec.Command("wslpath", "-w", path)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
