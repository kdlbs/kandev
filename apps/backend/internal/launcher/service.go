package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
)

type serviceArgs struct {
	Action      string
	System      bool
	RunAs       string
	Shell       string
	ShellSet    bool
	Port        int
	HomeDir     string
	NoBootStart bool
	Follow      bool
	Lines       int
	Intent      string
	DryRun      bool
	ShowHelp    bool
	Startup     *config.Config
}

const (
	actionInstall               = "install"
	actionUninstall             = "uninstall"
	actionRestart               = "restart"
	actionConfig                = "config"
	actionLogs                  = "logs"
	actionStatus                = "status"
	actionStop                  = "stop"
	actionRun                   = "run"
	actionSelfUpdate            = "self-update"
	flagHelp                    = "--help"
	goosLinux                   = "linux"
	goosDarwin                  = "darwin"
	managedMarker               = "managed by kandev"
	serviceUnitName             = "kandev.service"
	defaultServiceLogLevel      = "info"
	defaultServiceLogLines      = 200
	maxServiceLogLines          = 1000000
	defaultSystemServiceHomeDir = "/var/lib/kandev"
)

const serviceHelp = `kandev service — install kandev as an OS-managed service

Usage:
  kandev service install [--system] [--run-as <user>] [--port <port>] [--home-dir <path>] [--shell <bash|zsh|path|none>] [--no-boot-start]
  kandev service uninstall [--system]
  kandev service start|stop|restart|status [--system]
  kandev service logs [-f|--follow] [--system] [--lines N|-n N]
  kandev service config [--system]

  --lines N, --lines=N, or -n N selects 0 to 1000000 lines (default 200).
  Use -n 0 --follow to follow only new output. On macOS the count is per log file.
`

var (
	executeServiceCommand = defaultRunCommand
	servicePrintln        = func(message string) { fmt.Println(message) }
)

func runService(argv []string, build BuildInfo) int {
	args, err := parseServiceArgs(argv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 2
	}
	if args.ShowHelp {
		fmt.Print(serviceHelp)
		return 0
	}
	if err := prepareServiceShellArgs(&args, runtime.GOOS); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 2
	}
	if args.Action == actionRun {
		if err := runNativeServiceShell(args); err != nil {
			fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
			return 1
		}
		return 0
	}
	if args.Action == actionConfig {
		printServiceConfig(args)
		return 0
	}
	if args.Action == actionSelfUpdate {
		if err := runNativeSelfUpdate(args); err != nil {
			fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
			return 1
		}
		return 0
	}
	if args.Action == actionInstall {
		startupConfig, err := loadServiceBootstrapConfig(args)
		if err != nil {
			fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
			return 1
		}
		args.Startup = startupConfig
		port, err := resolvePortsForConfig(Options{BackendPort: args.Port}, startupConfig)
		if err != nil {
			fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
			return 2
		}
		args.Port = port
	}
	switch runtime.GOOS {
	case goosLinux:
		return runLinuxService(args, build)
	case goosDarwin:
		return runLaunchdService(args, build)
	default:
		fmt.Fprintf(os.Stderr, "[kandev] service is not supported on %s\n", runtime.GOOS)
		return 1
	}
}

func parseServiceArgs(argv []string) (serviceArgs, error) {
	if len(argv) == 0 || argv[0] == flagHelp || argv[0] == "-h" {
		return serviceArgs{Action: actionInstall, ShowHelp: true}, nil
	}
	action := argv[0]
	if !validServiceAction(action) {
		return serviceArgs{}, ParseError{Message: fmt.Sprintf("unknown service action %q", action)}
	}
	out := serviceArgs{Action: action, Lines: defaultServiceLogLines}
	for i := 1; i < len(argv); i++ {
		next, err := parseServiceFlag(argv, i, action, &out)
		if err != nil {
			return out, err
		}
		i = next
	}
	if out.RunAs != "" && (action != actionInstall || !out.System) {
		return out, ParseError{Message: "--run-as is valid only for kandev service install --system"}
	}
	if action == actionSelfUpdate && !out.ShowHelp && out.Intent == "" {
		return out, ParseError{Message: "kandev service self-update requires --intent <path>"}
	}
	return out, nil
}

func validServiceAction(action string) bool {
	switch action {
	case actionInstall, actionUninstall, string(CommandStart), actionStop, actionRestart, actionStatus, actionLogs, actionConfig, actionRun,
		actionSelfUpdate:
		return true
	default:
		return false
	}
}

func parseServiceFlag(argv []string, i int, action string, out *serviceArgs) (int, error) {
	arg := argv[i]
	switch {
	case arg == flagHelp || arg == "-h":
		out.ShowHelp = true
	case arg == "--system":
		out.System = true
	case arg == "--run-as":
		if action != actionInstall {
			return i, ParseError{Message: "--run-as is valid only for kandev service install --system"}
		}
		value, err := takeValue(argv, i, "--run-as")
		if err != nil {
			return i, err
		}
		out.RunAs = value
		return i + 1, nil
	case strings.HasPrefix(arg, "--run-as="):
		if action != actionInstall {
			return i, ParseError{Message: "--run-as is valid only for kandev service install --system"}
		}
		out.RunAs = strings.TrimPrefix(arg, "--run-as=")
		if out.RunAs == "" {
			return i, ParseError{Message: "--run-as requires a value"}
		}
	case arg == "--no-boot-start":
		out.NoBootStart = true
	case arg == "-f" || arg == "--follow":
		out.Follow = true
	case arg == "--lines" || arg == "-n":
		if action != actionLogs {
			return i, ParseError{Message: "--lines is valid only for kandev service logs"}
		}
		value, err := takeValue(argv, i, arg)
		if err != nil {
			return i, err
		}
		return i + 1, parseServiceLogLines(value, out)
	case strings.HasPrefix(arg, "--lines="):
		if action != actionLogs {
			return i, ParseError{Message: "--lines is valid only for kandev service logs"}
		}
		return i, parseServiceLogLines(strings.TrimPrefix(arg, "--lines="), out)
	case arg == "--dry-run" && action == actionSelfUpdate:
		out.DryRun = true
	case arg == "--intent" && action == actionSelfUpdate:
		value, err := takeValue(argv, i, "--intent")
		if err != nil {
			return i, err
		}
		out.Intent = value
		return i + 1, nil
	case strings.HasPrefix(arg, "--intent=") && action == actionSelfUpdate:
		out.Intent = strings.TrimPrefix(arg, "--intent=")
		if out.Intent == "" {
			return i, ParseError{Message: "--intent requires a value"}
		}
	case arg == "--port":
		return parseServicePort(argv, i, out)
	case strings.HasPrefix(arg, "--port="):
		return i, parseServicePortValue(strings.TrimPrefix(arg, "--port="), out)
	case arg == "--home-dir":
		return parseServiceHomeDir(argv, i, out)
	case strings.HasPrefix(arg, "--home-dir="):
		out.HomeDir = expandHome(strings.TrimPrefix(arg, "--home-dir="))
	case arg == "--shell":
		if action != actionInstall && action != actionRun {
			return i, ParseError{Message: "--shell is valid only for kandev service install"}
		}
		value, err := takeValue(argv, i, "--shell")
		if err != nil {
			return i, err
		}
		out.Shell = value
		out.ShellSet = true
		return i + 1, nil
	case strings.HasPrefix(arg, "--shell="):
		if action != actionInstall && action != actionRun {
			return i, ParseError{Message: "--shell is valid only for kandev service install"}
		}
		value := strings.TrimPrefix(arg, "--shell=")
		if value == "" {
			return i, ParseError{Message: "--shell requires a value"}
		}
		out.Shell = value
		out.ShellSet = true
	default:
		return i, ParseError{Message: fmt.Sprintf("unknown flag %q for kandev service %s", arg, action)}
	}
	return i, nil
}

func parseServiceLogLines(value string, out *serviceArgs) error {
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return ParseError{Message: "--lines must be a decimal integer between 0 and 1000000"}
		}
	}
	lines, err := strconv.ParseUint(value, 10, 64)
	if value == "" || err != nil || lines > maxServiceLogLines {
		return ParseError{Message: "--lines must be a decimal integer between 0 and 1000000"}
	}
	out.Lines = int(lines)
	return nil
}

func parseServicePort(argv []string, i int, out *serviceArgs) (int, error) {
	v, err := takeValue(argv, i, "--port")
	if err != nil {
		return i, err
	}
	if err := parseServicePortValue(v, out); err != nil {
		return i, err
	}
	return i + 1, nil
}

func parseServicePortValue(value string, out *serviceArgs) error {
	port, err := parsePort(value, "--port")
	if err != nil {
		return err
	}
	out.Port = port
	return nil
}

func parseServiceHomeDir(argv []string, i int, out *serviceArgs) (int, error) {
	v, err := takeValue(argv, i, "--home-dir")
	if err != nil {
		return i, err
	}
	out.HomeDir = expandHome(v)
	return i + 1, nil
}

func runLinuxService(args serviceArgs, build BuildInfo) int {
	unitPath := linuxUnitPath(args.System)
	switch args.Action {
	case actionInstall:
		return installSystemd(args, build, unitPath)
	case actionUninstall:
		_ = runCommand("systemctl", append(systemctlScope(args.System), "disable", "--now", serviceUnitName)...)
		_ = os.Remove(unitPath)
		_ = runCommand("systemctl", append(systemctlScope(args.System), "daemon-reload")...)
		return 0
	case string(CommandStart), actionStop, actionRestart, actionStatus:
		if err := runCommand("systemctl", append(systemctlScope(args.System), args.Action, serviceUnitName)...); err != nil {
			return 1
		}
		return 0
	case actionLogs:
		if err := runCommand("journalctl", buildJournalArgs(args)...); err != nil {
			return 1
		}
		return 0
	}
	return 1
}

func buildJournalArgs(args serviceArgs) []string {
	journalArgs := []string{"-n", strconv.Itoa(args.Lines), "--no-pager"}
	if args.System {
		journalArgs = append([]string{"-u", serviceUnitName}, journalArgs...)
	} else {
		journalArgs = append([]string{"--user-unit", serviceUnitName}, journalArgs...)
	}
	if args.Follow {
		journalArgs = journalArgs[:len(journalArgs)-1]
		journalArgs = append(journalArgs, "-f")
	}
	return journalArgs
}

func installSystemd(args serviceArgs, build BuildInfo, unitPath string) int {
	if args.ShellSet {
		fmt.Fprintln(os.Stderr, "[kandev] --shell is supported only for macOS user services")
		return 1
	}
	self, err := executablePath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	homeDir, homeSource := resolveServiceHome(args)
	logDir := filepath.Join(homeDir, "logs")
	bundleDir := serviceBundleDir(self)
	systemUser, err := resolveAndValidateSystemIdentity(args, unitPath, nativeServiceManagerSystemd, homeDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	input := nativeServiceUnitInput{
		Executable:        self,
		HomeDir:           homeDir,
		LogDir:            logDir,
		Port:              args.Port,
		System:            args.System,
		SystemUser:        systemUser,
		NoBootStart:       args.NoBootStart,
		BundleDir:         bundleDir,
		Version:           serviceVersion(build.Version),
		PathPrefixes:      serviceNodeToolBinDirs(),
		ConfigFile:        configFileForChild(args.Startup),
		HomeDirFromConfig: homeSource == config.SourceConfiguration,
		ConfigHomeFile:    args.Startup != nil && args.Startup.Source.HomeFile,
		LogLevel:          serviceLogLevel(args.Startup),
	}
	metadata := buildNativeServiceMetadata(nativeServiceManagerSystemd, args, input, unitPath)
	prepared, err := prepareNativeServiceMetadata(metadata)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	defer func() { _ = prepared.Close() }()
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	unit := renderSystemdUnit(input)
	if err := backupUnmanagedServiceFile(unitPath); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := prepared.Commit(); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := prepared.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := runCommand("systemctl", append(systemctlScope(args.System), "daemon-reload")...); err != nil {
		return 1
	}
	if args.NoBootStart {
		if err := runCommand("systemctl", append(systemctlScope(args.System), string(CommandStart), serviceUnitName)...); err != nil {
			return 1
		}
		servicePrintln("[kandev] service installed and started (boot-start disabled)")
		return 0
	}
	if err := runCommand("systemctl", append(systemctlScope(args.System), "enable", "--now", serviceUnitName)...); err != nil {
		return 1
	}
	servicePrintln("[kandev] service enabled and started")
	return 0
}

func runLaunchdService(args serviceArgs, build BuildInfo) int {
	plistPath := launchdPlistPath(args.System)
	target := "gui/" + fmt.Sprint(os.Getuid()) + "/com.kdlbs.kandev"
	domain := "gui/" + fmt.Sprint(os.Getuid())
	if args.System {
		target = "system/com.kdlbs.kandev"
		domain = "system"
	}
	switch args.Action {
	case actionInstall:
		return installLaunchd(args, build, plistPath, target, domain)
	case "uninstall":
		_ = runCommand("launchctl", "bootout", target)
		_ = os.Remove(plistPath)
		return 0
	case "start":
		if err := runCommand("launchctl", "kickstart", target); err != nil {
			return runCommandExit("launchctl", "bootstrap", domain, plistPath)
		}
		return 0
	case "stop":
		_ = runCommand("launchctl", "bootout", target)
		return 0
	case actionRestart:
		if err := runCommand("launchctl", "kickstart", "-k", target); err != nil {
			_ = runCommand("launchctl", "bootout", target)
			return runCommandExit("launchctl", "bootstrap", domain, plistPath)
		}
		return 0
	case "status":
		return runCommandExit("launchctl", "print", target)
	case "logs":
		logDir := filepath.Join(serviceHomeDir(args), "logs")
		tailArgs := []string{"-n", strconv.Itoa(args.Lines), filepath.Join(logDir, "service.out"), filepath.Join(logDir, "service.err")}
		if args.Follow {
			tailArgs = append([]string{"-f"}, tailArgs...)
		}
		return runCommandExit("tail", tailArgs...)
	}
	return 1
}

func installLaunchd(args serviceArgs, build BuildInfo, plistPath, target, domain string) int {
	self, err := executablePath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	homeDir, homeSource := resolveServiceHome(args)
	shellPath, err := selectManagedLaunchdShell(args, plistPath, homeDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	logDir := filepath.Join(homeDir, "logs")
	bundleDir := serviceBundleDir(self)
	systemUser, err := resolveAndValidateSystemIdentity(args, plistPath, nativeServiceManagerLaunchd, homeDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	input := nativeServiceUnitInput{
		Executable:        self,
		HomeDir:           homeDir,
		LogDir:            logDir,
		Port:              args.Port,
		System:            args.System,
		SystemUser:        systemUser,
		NoBootStart:       args.NoBootStart,
		BundleDir:         bundleDir,
		Version:           serviceVersion(build.Version),
		PathPrefixes:      serviceNodeToolBinDirs(),
		ConfigFile:        configFileForChild(args.Startup),
		HomeDirFromConfig: homeSource == config.SourceConfiguration,
		ConfigHomeFile:    args.Startup != nil && args.Startup.Source.HomeFile,
		LogLevel:          serviceLogLevel(args.Startup),
		Shell:             shellPath,
	}
	metadata := buildNativeServiceMetadata(nativeServiceManagerLaunchd, args, input, plistPath)
	prepared, err := prepareNativeServiceMetadata(metadata)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	defer func() { _ = prepared.Close() }()
	if args.System {
		if err := prepared.EnsureHomeDirectory("logs", 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
			return 1
		}
	} else if err := os.MkdirAll(logDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	plist := renderLaunchdPlist(input)
	if err := backupUnmanagedServiceFile(plistPath); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := prepared.Commit(); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := prepared.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := reloadLaunchdService(target, domain, plistPath); err != nil {
		return 1
	}
	_ = runCommand("launchctl", "enable", target)
	if args.NoBootStart {
		if err := runCommand("launchctl", "kickstart", target); err != nil {
			return 1
		}
		servicePrintln("[kandev] service loaded and started (boot-start disabled)")
		return 0
	}
	servicePrintln("[kandev] service loaded, enabled, and started")
	return 0
}

type nativeServiceUnitInput struct {
	Executable        string
	HomeDir           string
	LogDir            string
	Port              int
	System            bool
	SystemUser        string
	NoBootStart       bool
	BundleDir         string
	Version           string
	PathPrefixes      []string
	ConfigFile        string
	HomeDirFromConfig bool
	ConfigHomeFile    bool
	LogLevel          string
	Shell             string
}

const (
	systemdServicePath = "/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin:/home/linuxbrew/.linuxbrew/bin:%h/.local/bin:%h/.bun/bin:%h/.opencode/bin:%h/.npm-global/bin"
	// launchd has no home-directory specifier; withLocalAgentPath adds the runtime user's bin directory.
	launchdServicePath = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
)

func serviceNodeToolBinDirs() []string {
	var dirs []string
	addPath := func(value string) {
		dir, ok := serviceNodeToolBinDir(value)
		if !ok {
			return
		}
		dirs = append(dirs, dir)
	}
	addPath(os.Getenv("npm_node_execpath"))
	for _, name := range []string{"node", "npm", "npx"} {
		if resolved, err := exec.LookPath(name); err == nil {
			addPath(resolved)
		}
	}
	return cleanServicePathDirs(dirs)
}

func serviceNodeToolBinDir(value string) (string, bool) {
	if value == "" {
		return "", false
	}
	dir := filepath.Dir(value)
	if fnmMultishellToolDir(dir) {
		target, err := filepath.EvalSymlinks(value)
		if err != nil {
			return "", false
		}
		dir = filepath.Dir(target)
	}
	if transientNodeToolDir(dir) {
		return "", false
	}
	return dir, true
}

func transientNodeToolDir(dir string) bool {
	clean := filepath.Clean(dir)
	separator := string(filepath.Separator)
	return strings.Contains(clean, separator+".npm"+separator+"_npx"+separator) ||
		fnmMultishellToolDir(clean) ||
		strings.Contains(clean, separator+"node_modules"+separator+".bin")
}

func fnmMultishellToolDir(dir string) bool {
	separator := string(filepath.Separator)
	return strings.Contains(filepath.Clean(dir), separator+"fnm_multishells"+separator)
}

func servicePathWithPrefixes(base string, prefixes []string) string {
	baseParts := strings.Split(base, ":")
	seen := make(map[string]struct{}, len(baseParts)+len(prefixes))
	for _, part := range baseParts {
		seen[part] = struct{}{}
	}
	out := make([]string, 0, len(prefixes)+len(baseParts))
	for _, dir := range cleanServicePathDirs(prefixes) {
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		out = append(out, dir)
	}
	out = append(out, baseParts...)
	return strings.Join(out, ":")
}

func cleanServicePathDirs(dirs []string) []string {
	seen := make(map[string]struct{}, len(dirs))
	out := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if dir == "" || strings.ContainsAny(dir, ":%\n\r") || strings.ContainsRune(dir, 0) {
			continue
		}
		clean := filepath.Clean(dir)
		if !filepath.IsAbs(clean) {
			continue
		}
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func renderSystemdUnit(input nativeServiceUnitInput) string {
	pathValue := servicePathWithPrefixes(systemdServicePath, input.PathPrefixes)
	env := []string{
		serviceEnvLineAllowSpecifiers("PATH", pathValue),
		serviceEnvLine("KANDEV_RUNNING_AS_SERVICE", "true"),
		serviceEnvLine("KANDEV_SERVICE_MODE", nativeServiceMode(input.System)),
		serviceEnvLine("KANDEV_SERVICE_MANAGER", nativeServiceManagerSystemd),
		serviceEnvLine("KANDEV_INSTALL_KIND", nativeInstallKind(input.Executable, input.BundleDir)),
		serviceEnvLine("KANDEV_SERVICE_METADATA", nativeServiceMetadataPath(input.HomeDir)),
	}
	if !input.HomeDirFromConfig {
		env = append([]string{serviceEnvLine("KANDEV_HOME_DIR", input.HomeDir)}, env...)
	}
	if input.LogLevel != "" || input.ConfigFile == "" {
		level := input.LogLevel
		if level == "" {
			level = defaultServiceLogLevel
		}
		env = append([]string{serviceEnvLine("KANDEV_LOG_LEVEL", level)}, env...)
	}
	if input.ConfigFile != "" {
		env = append(env, serviceEnvLine(config.InternalConfigFileEnv, input.ConfigFile))
		if input.ConfigHomeFile {
			env = append(env, serviceEnvLine(config.InternalConfigHomeFileEnv, "1"))
		}
	}
	if input.Port != 0 {
		env = append(env, serviceEnvLine("KANDEV_SERVER_PORT", fmt.Sprint(input.Port)))
	}
	if input.BundleDir != "" {
		env = append(env, serviceEnvLine("KANDEV_BUNDLE_DIR", input.BundleDir))
	}
	if input.Version != "" {
		env = append(env, serviceEnvLine("KANDEV_VERSION", input.Version))
	}
	userLine := ""
	wantedBy := "default.target"
	if input.System {
		wantedBy = "multi-user.target"
		if input.SystemUser != "" {
			userLine = "User=" + input.SystemUser + "\n"
		}
	}
	return "# managed by kandev — regenerated by `kandev service install`\n" +
		"[Unit]\nDescription=Kandev autonomous agent platform\nAfter=network-online.target\nWants=network-online.target\n\n" +
		"[Service]\nType=simple\nExecStart=" + quoteForUnit(input.Executable) + " --headless\n" +
		userLine + strings.Join(env, "\n") + "\nRestart=on-failure\nRestartSec=5s\nKillMode=process\nTimeoutStopSec=30s\n\n" +
		"[Install]\nWantedBy=" + wantedBy + "\n"
}

func renderLaunchdPlist(input nativeServiceUnitInput) string {
	pathValue := servicePathWithPrefixes(launchdServicePath, input.PathPrefixes)
	envEntries := [][2]string{
		{"PATH", pathValue},
		{"KANDEV_RUNNING_AS_SERVICE", "true"},
		{"KANDEV_SERVICE_MODE", nativeServiceMode(input.System)},
		{"KANDEV_SERVICE_MANAGER", nativeServiceManagerLaunchd},
		{"KANDEV_INSTALL_KIND", nativeInstallKind(input.Executable, input.BundleDir)},
		{"KANDEV_SERVICE_METADATA", nativeServiceMetadataPath(input.HomeDir)},
	}
	if !input.HomeDirFromConfig {
		envEntries = append([][2]string{{"KANDEV_HOME_DIR", input.HomeDir}}, envEntries...)
	}
	if input.LogLevel != "" || input.ConfigFile == "" {
		level := input.LogLevel
		if level == "" {
			level = defaultServiceLogLevel
		}
		envEntries = append([][2]string{{"KANDEV_LOG_LEVEL", level}}, envEntries...)
	}
	if input.ConfigFile != "" {
		envEntries = append(envEntries, [2]string{config.InternalConfigFileEnv, input.ConfigFile})
		if input.ConfigHomeFile {
			envEntries = append(envEntries, [2]string{config.InternalConfigHomeFileEnv, "1"})
		}
	}
	if input.Port != 0 {
		envEntries = append(envEntries, [2]string{"KANDEV_SERVER_PORT", fmt.Sprint(input.Port)})
	}
	if input.BundleDir != "" {
		envEntries = append(envEntries, [2]string{"KANDEV_BUNDLE_DIR", input.BundleDir})
	}
	if input.Version != "" {
		envEntries = append(envEntries, [2]string{"KANDEV_VERSION", input.Version})
	}
	var envXML strings.Builder
	for _, entry := range envEntries {
		envXML.WriteString("      <key>" + escapeXML(entry[0]) + "</key>\n      <string>" + escapeXML(entry[1]) + "</string>\n")
	}
	userBlock := ""
	if input.System && input.SystemUser != "" {
		userBlock = "  <key>UserName</key>\n  <string>" + escapeXML(input.SystemUser) + "</string>\n"
	}
	programArguments := []string{input.Executable, "--headless"}
	if input.Shell != "" {
		programArguments = []string{input.Executable, "service", actionRun, "--shell", input.Shell}
	}
	var programXML strings.Builder
	for _, argument := range programArguments {
		programXML.WriteString("    <string>" + escapeXML(argument) + "</string>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!-- managed by kandev — regenerated by ` + "`kandev service install`" + ` -->
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.kdlbs.kandev</string>
  <key>ProgramArguments</key>
  <array>
` + programXML.String() + `  </array>
  <key>EnvironmentVariables</key>
  <dict>
` + envXML.String() + `  </dict>
` + userBlock + `  <key>RunAtLoad</key>
  ` + plistBool(!input.NoBootStart) + `
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>` + escapeXML(filepath.Join(input.LogDir, "service.out")) + `</string>
  <key>StandardErrorPath</key>
  <string>` + escapeXML(filepath.Join(input.LogDir, "service.err")) + `</string>
  <key>WorkingDirectory</key>
  <string>` + escapeXML(input.HomeDir) + `</string>
</dict>
</plist>
`
}

func plistBool(value bool) string {
	if value {
		return "<true/>"
	}
	return "<false/>"
}

func serviceEnvLine(key, value string) string {
	return "Environment=" + quoteForUnitValue(key+"="+value, false, true)
}

func serviceEnvLineAllowSpecifiers(key, value string) string {
	return "Environment=" + quoteForUnitValue(key+"="+value, false, false)
}

func quoteForUnit(value string) string {
	return quoteForUnitValue(value, true, true)
}

func quoteForUnitValue(value string, escapeDollars, escapeSystemdSpecifiers bool) string {
	chars := " \\\"$"
	if escapeSystemdSpecifiers {
		chars += "%"
	}
	if !strings.ContainsAny(value, chars) {
		return value
	}
	replacements := []string{"\\", "\\\\", "\"", "\\\""}
	// Only command lines expand dollars; Environment assignments keep them literal.
	if escapeDollars {
		replacements = append(replacements, "$", "$$")
	}
	if escapeSystemdSpecifiers {
		replacements = append(replacements, "%", "%%")
	}
	escaped := strings.NewReplacer(replacements...).Replace(value)
	return `"` + escaped + `"`
}

func serviceBundleDir(executable string) string {
	if v := os.Getenv("KANDEV_BUNDLE_DIR"); v != "" {
		return v
	}
	return filepath.Dir(filepath.Dir(executable))
}

func serviceVersion(buildVersion string) string {
	if v := os.Getenv("KANDEV_VERSION"); v != "" {
		return v
	}
	return buildVersion
}

func backupUnmanagedServiceFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(string(data), managedMarker) {
		return nil
	}
	backupPath := path + ".bak"
	if err := os.WriteFile(backupPath, data, info.Mode().Perm()); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[kandev] WARNING: existing unmanaged service file backed up to %s\n", backupPath)
	return nil
}

func escapeXML(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return replacer.Replace(value)
}

func linuxUnitPath(system bool) string {
	if system {
		return "/etc/systemd/system/kandev.service"
	}
	return filepath.Join(mustHomeDir(), ".config", "systemd", "user", serviceUnitName)
}

func launchdPlistPath(system bool) string {
	if system {
		return "/Library/LaunchDaemons/com.kdlbs.kandev.plist"
	}
	return filepath.Join(mustHomeDir(), "Library", "LaunchAgents", "com.kdlbs.kandev.plist")
}

func systemctlScope(system bool) []string {
	if system {
		return nil
	}
	return []string{"--user"}
}

func serviceHomeDir(args serviceArgs) string {
	dir, _ := resolveServiceHome(args)
	return dir
}

func resolveServiceHome(args serviceArgs) (string, config.SettingSource) {
	if strings.TrimSpace(args.HomeDir) != "" {
		return args.HomeDir, config.SourceFlag
	}
	if args.Startup != nil {
		source := args.Startup.SourceFor("homeDir")
		switch source {
		case config.SourceConfiguration, config.SourceEnvironment, config.SourceProfile:
			return args.Startup.ResolvedHomeDir(), source
		}
	}
	if raw := strings.TrimSpace(os.Getenv("KANDEV_HOME_DIR")); raw != "" {
		return expandHome(raw), config.SourceEnvironment
	}
	if args.System {
		return defaultSystemServiceHomeDir, config.SourceDefault
	}
	return resolveHomeDir(), config.SourceDefault
}

func serviceLogLevel(cfg *config.Config) string {
	if cfg == nil {
		return defaultServiceLogLevel
	}
	if cfg.Source.FilePath != "" && cfg.SourceFor("logging.level") == config.SourceConfiguration {
		return ""
	}
	if cfg.Logging.Level != "" {
		return cfg.Logging.Level
	}
	return defaultServiceLogLevel
}

func printServiceConfig(args serviceArgs) {
	fmt.Println("manager:", runtime.GOOS)
	fmt.Println("mode:", map[bool]string{true: "system", false: "user"}[args.System])
	fmt.Println("home:", serviceHomeDir(args))
	if runtime.GOOS == goosLinux {
		fmt.Println("unit:", linuxUnitPath(args.System))
	}
	if runtime.GOOS == goosDarwin {
		fmt.Println("plist:", launchdPlistPath(args.System))
	}
}

func expandHome(path string) string {
	if path == "~" {
		return mustHomeDir()
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(mustHomeDir(), strings.TrimPrefix(path, "~/"))
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

func mustHomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

func runCommand(name string, args ...string) error {
	return executeServiceCommand(name, args...)
}

func defaultRunCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

func runCommandExit(name string, args ...string) int {
	if err := runCommand(name, args...); err != nil {
		return 1
	}
	return 0
}
