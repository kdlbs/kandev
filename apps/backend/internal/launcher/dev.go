package launcher

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
)

var (
	waitForURLFn   = waitForURLReady
	openBrowserFn  = openBrowser
	startProcessFn = startProcess
)

// runDev launches the dev stack: backend via `make -C apps/backend dev` (so a
// Settings-triggered restart rebuilds from source) plus the Vite dev server.
// All dev state lives under <repoRoot>/.kandev-dev/ so `make dev` never
// mutates the user's production ~/.kandev.
func runDev(ctx context.Context, opts Options, build BuildInfo) int {
	cfg, code := devLaunchConfigFor(opts)
	if code != 0 {
		return code
	}
	if err := backupProductionDBIfNeeded(ctx, cfg.dbPath); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	logStartup("dev mode: using local repo", build.Version, cfg.ports, cfg.dbPath, cfg.logLevel, cfg.endpoints.bindHosts...)

	ignoreBrokenPipeSignal()
	setLauncherShutdownDebug(cfg.debug || os.Getenv("KANDEV_SHUTDOWN_DEBUG") == "1")
	supervisor := newSupervisorFn()
	attachSignalsFn(supervisor)

	healthToken, err := newHealthToken()
	if err != nil {
		supervisor.shutdown("health token failure")
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	env := backendEnvForConfig(cfg.ports, cfg.logLevel, resolveConsoleLogLevel(opts), opts.Debug, healthToken, cfg.extra, cfg.startup)
	env = upsertEnv(env, backendPIDFileEnv, filepath.Join(devKandevHome(cfg.repoRoot), "supervisor", "backend.pid"))
	backend, dumpLogs, err := launchBackendFn(backendLaunchConfig{
		Command:    "make",
		Args:       []string{"-C", "apps/backend", "dev"},
		CWD:        cfg.repoRoot,
		Env:        env,
		Quiet:      false,
		Ports:      cfg.ports,
		Mode:       "dev",
		HomeDir:    cfg.homeDir,
		Supervisor: supervisor,
	})
	if err != nil {
		supervisor.shutdown("backend launch failure")
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}

	fmt.Println("[kandev] starting backend...")
	readyURL, err := waitForHealthFn(ctx, cfg.endpoints, backend, healthTimeoutForConfig(healthTimeoutDevMS, cfg.startup), healthToken, dumpLogs)
	if err != nil {
		supervisor.shutdown("backend health failure")
		fmt.Fprintln(os.Stderr, formatStartupFailure(err, cfg.endpoints, cfg.startup, backendLogPathForDevConfig(cfg), startupFailureStoppedBackend(err)))
		return 1
	}
	if readyURL != "" {
		cfg.ports.BackendURL = readyURL
	}
	if err := waitForReadyFn(ctx, cfg.ports.BackendURL, backend); err != nil {
		supervisor.shutdown("backend readiness failure")
		dumpLogs()
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	fmt.Printf("[kandev] backend ready at %s\n", cfg.ports.BackendURL)
	return runDevWeb(ctx, opts, cfg, supervisor, backend)
}

func runDevWeb(ctx context.Context, opts Options, cfg devLaunchConfig, supervisor *processSupervisor, backend *restartableBackend) int {
	webURL := fmt.Sprintf("http://localhost:%d", cfg.ports.WebPort)
	fmt.Println("[kandev] starting web...")
	webProc, err := launchWebChild(cfg.repoRoot, cfg.ports, supervisor)
	if err != nil {
		supervisor.shutdown("web launch failure")
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}
	if err := waitForURLFn(ctx, webURL, webProc, healthTimeoutForConfig(healthTimeoutDevMS, cfg.startup)); err != nil {
		supervisor.shutdown("web readiness failure")
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 1
	}

	if !shouldOpenBrowser(opts, cfg.startup) {
		fmt.Printf("[kandev] ready (headless) at %s\n", cfg.ports.BackendURL)
		return waitForAppExit(supervisor, backend, webProc)
	}
	fmt.Println("[kandev] open: " + cfg.ports.BackendURL)
	openBrowserFn(cfg.ports.BackendURL)
	return waitForAppExit(supervisor, backend, webProc)
}

type devLaunchConfig struct {
	repoRoot  string
	ports     portConfig
	dbPath    string
	extra     []string
	logLevel  string
	debug     bool
	homeDir   string
	startup   *config.Config
	endpoints backendEndpointSet
}

// devLaunchConfigFor resolves everything runDev needs before any process is
// spawned: repo root, dev ports, and the dev backend env. It returns a
// nonzero exit code (having printed the error) when any step fails.
func devLaunchConfigFor(opts Options, configs ...*config.Config) (devLaunchConfig, int) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return devLaunchConfig{}, 2
	}
	repoRoot, err := findRepoRoot(cwd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return devLaunchConfig{}, 2
	}
	startupConfig, exitCode := devStartupConfig(repoRoot, configs...)
	if exitCode != 0 {
		return devLaunchConfig{}, exitCode
	}
	backendPort, err := resolvePorts(opts, startupConfig)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return devLaunchConfig{}, 2
	}
	webPort, err := resolveWebPort(opts, startupConfig)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return devLaunchConfig{}, 2
	}
	ports, err := pickDevPorts(backendPort, backendPortSource(opts), webPort, webPortSource(opts), true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return devLaunchConfig{}, 1
	}
	endpoints, err := resolveBackendEndpoints(startupConfig, ports.BackendPort)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return devLaunchConfig{}, 1
	}
	ports.BackendURL = endpoints.accessURL
	database := resolveDevDatabaseTarget(repoRoot, startupConfig)
	if err := validateDevDatabaseTarget(repoRoot, database); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return devLaunchConfig{}, 1
	}
	database, err = normalizeDevDatabaseTarget(database)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] unable to normalize dev database target: "+err.Error())
		return devLaunchConfig{}, 1
	}
	return devLaunchConfig{
		repoRoot:  repoRoot,
		ports:     ports,
		dbPath:    database.path,
		extra:     database.extra,
		logLevel:  resolveLogLevelForConfig(opts, startupConfig),
		debug:     opts.Debug,
		homeDir:   database.homeDir,
		startup:   startupConfig,
		endpoints: endpoints,
	}, 0
}

func devStartupConfig(repoRoot string, configs ...*config.Config) (*config.Config, int) {
	if len(configs) > 0 {
		return configs[0], 0
	}
	// Load dev defaults with the same selector that the child receives.
	if os.Getenv("KANDEV_E2E_MOCK") == "" {
		if err := os.Setenv("KANDEV_DEBUG_DEV_MODE", "true"); err != nil {
			fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
			return nil, 1
		}
	}
	startupConfig, err := loadDevBootstrapConfig(repoRoot)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return nil, 1
	}
	return startupConfig, 0
}

func loadDevBootstrapConfig(repoRoot string) (*config.Config, error) {
	// Temporarily remove ambient KANDEV_HOME_DIR so a working-directory or
	// system YAML homeDir is not silently overridden by the parent process's
	// homeDir (which in dev mode is the parent backend's value, not an
	// explicit instruction). This must happen before the fast-path check
	// below because devStartupConfig sets KANDEV_DEBUG_DEV_MODE=true before
	// calling us.
	prevHome, homePresent := os.LookupEnv("KANDEV_HOME_DIR")
	if homePresent {
		if err := os.Unsetenv("KANDEV_HOME_DIR"); err != nil {
			return nil, err
		}
		defer func() {
			_ = os.Setenv("KANDEV_HOME_DIR", prevHome) // best effort restore
		}()
	}

	if os.Getenv("KANDEV_E2E_MOCK") != "" || os.Getenv("KANDEV_DEBUG_DEV_MODE") != "" {
		return loadBootstrapConfigWithHome(devKandevHome(repoRoot))
	}

	const selector = "KANDEV_DEBUG_DEV_MODE"
	prevMode, modePresent := os.LookupEnv(selector)
	if err := os.Setenv(selector, "true"); err != nil {
		return nil, err
	}
	cfg, err := loadBootstrapConfigWithHome(devKandevHome(repoRoot))
	if modePresent {
		if restoreErr := os.Setenv(selector, prevMode); err == nil {
			err = restoreErr
		}
	} else if restoreErr := os.Unsetenv(selector); err == nil {
		err = restoreErr
	}
	if homePresent {
		if restoreErr := os.Setenv("KANDEV_HOME_DIR", prevHome); err == nil {
			err = restoreErr
		}
	}
	return cfg, err
}

// backupProductionDBIfNeeded snapshots the resolved DB before dev mode runs
// against it, unless it already lives under a .kandev-dev segment.
func backupProductionDBIfNeeded(ctx context.Context, dbPath string) error {
	if !isProductionDb(dbPath) {
		return nil
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	backupPath, err := backupProductionDb(ctx, dbPath, userHomeDir(), time.Now())
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		// Abort rather than continue: the backup exists precisely to protect
		// the production db before dev mode touches it. Proceeding on failure
		// would remove the safety guarantee that justified the guard.
		return fmt.Errorf("failed to back up production db (%v); aborting dev startup", err)
	}
	if backupPath != "" {
		fmt.Printf("[kandev] backed up production db → %s\n", filepath.Base(backupPath))
	}
	return nil
}

// launchWebChild starts the Vite dev server under the supervisor, joining the
// same process group so Ctrl-C terminates the whole tree.
func launchWebChild(repoRoot string, ports portConfig, supervisor *processSupervisor) (*managedProcess, error) {
	webCmd, webArgs := webCommand()
	webEnv, err := buildWebEnv(ports, true)
	if err != nil {
		return nil, err
	}
	webProc, _, err := startProcessFn(webCmd, webArgs, repoRoot, webEnv, false, "web", supervisor)
	if err != nil {
		return nil, err
	}
	return webProc, nil
}
