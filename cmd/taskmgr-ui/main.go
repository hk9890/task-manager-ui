// Command taskmgr-ui is the terminal and web UI for browsing task-manager
// issues.
//
// This package owns what comes before an interface: flag parsing, config
// resolution, logging setup, repository backend selection, and which interface
// runs. Everything after the Bubble Tea program starts belongs to internal/app,
// and the web server to internal/web.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/hk9890/task-manager/sdk/tasks"
	"go.yaml.in/yaml/v3"

	"github.com/hk9890/task-manager-ui/internal/agent/revier"
	"github.com/hk9890/task-manager-ui/internal/app"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/logging"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/repository/filestorage"
	"github.com/hk9890/task-manager-ui/internal/repository/nostore"
	repositorytaskmgr "github.com/hk9890/task-manager-ui/internal/repository/taskmgr"
	storecatalogtaskmgr "github.com/hk9890/task-manager-ui/internal/storecatalog/taskmgr"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
	appversion "github.com/hk9890/task-manager-ui/internal/version"
	"github.com/hk9890/task-manager-ui/internal/web"
)

var configLoad = func(opts config.LoadOptions) (config.Result, error) {
	return config.LoadWithOptions(opts)
}

// backend is what startServices needs from a resolved repository: the
// repository itself, the project root launchers interpolate, the store
// directory the picker marks as active, and the name the header shows. The
// memory backend leaves storePath and storeName empty — a JSONL fixture is not
// a store in the registry.
type backend struct {
	repo        repository.Repository
	projectRoot string
	storePath   string
	storeName   string
	// createDir is the directory the picker may create a store for. It is set
	// only when nothing resolved for the working directory.
	createDir string
}

type startupOptions struct {
	projectRoot string
	storeName   string // central store to open by registry name; empty means resolve from projectRoot
	link        string // taskmgr link to open; it names the store, so storeName and projectRoot pick none
	debug       bool
	autoRefresh bool
	logManager  *logging.Manager
	repoFlag    string // "taskmgr" (default) or "memory"
	repoFile    string // resolved path; source of truth for --repo memory, ignored by taskmgr
	configPath  string // resolved config file; the configuration screen writes a change there
	// colorProfile is the terminal's colour profile; the configuration screen
	// applies a theme on it again.
	colorProfile colorprofile.Profile
	ui           string    // uiTUI, uiWeb or uiBoth
	port         int       // port of the web interface
	stdout       io.Writer // where the address of the web interface is printed
}

// The interfaces that --ui names.
const (
	uiTUI  = "tui"
	uiWeb  = "web"
	uiBoth = "both"
)

// buildRepository selects and opens the repository backend for startServices.
// Neither backend needs shutdown work: the memory backend is a loaded value, and
// the taskmgr backend's store holds no handle to release.
//
// It also returns the project root to interpolate into launchers. For taskmgr
// that is the store's own project path, not opts.projectRoot: a central store is
// resolved from a registry entry whose project path is the registered root, and
// even a local store resolves by walking up, so both differ from the working
// directory when the app is started from a subdirectory. The memory backend has
// no store to ask, so it keeps the working directory.
func buildRepository(opts startupOptions) (backend, error) {
	switch opts.repoFlag {
	case "memory":
		loaded, err := filestorage.Load(opts.repoFile)
		if err != nil {
			return backend{}, fmt.Errorf("failed to load memory repository from %q: %w", opts.repoFile, err)
		}
		return backend{repo: loaded, projectRoot: opts.projectRoot}, nil

	default: // "taskmgr" (default) or unset
		// Resolve, not Open: Open performs local discovery only, so a project
		// whose store was promoted with `taskmgr store move --central` reports
		// ErrNoStore. Resolve walks up for a local .tasks first and falls back to
		// the central registry, matching what the taskmgr CLI does.
		store, info, err := repositorytaskmgr.Resolve(tasks.ResolveOptions{
			WorkDir:   opts.projectRoot,
			StoreName: opts.storeName,
		})
		if err != nil {
			if opts.storeName != "" {
				return backend{}, fmt.Errorf("failed to open central task-manager store %q: %w", opts.storeName, err)
			}
			return backend{}, fmt.Errorf("failed to open task-manager store for %q: %w", opts.projectRoot, err)
		}
		return taskmgrBackend(store, info, opts), nil
	}
}

// taskmgrBackend is the backend of a resolved task-manager store. Its project
// root is the store's own project path, not the working directory.
func taskmgrBackend(store *tasks.Store, info tasks.ResolveInfo, opts startupOptions) backend {
	if opts.logManager != nil {
		startup := opts.logManager.Component("startup")
		startup.Info("resolved task-manager store",
			"kind", info.Kind.String(),
			"store_path", info.StorePath,
			"project_path", info.ProjectPath,
		)
		// Resolution checks the store directory, never the project path the
		// registry records for it, so an entry left behind by a project that
		// was moved or deleted still opens: the board reads fine while every
		// launcher without an explicit work_dir execs somewhere that is gone.
		// Warn rather than substitute the working directory — running an
		// editor in a directory the operator did not name is worse than a
		// launch that fails and says why.
		if _, statErr := os.Stat(info.ProjectPath); statErr != nil {
			startup.Warn("resolved store's project path is not accessible; launchers without an explicit work_dir will fail",
				"project_path", info.ProjectPath,
				"error", statErr.Error(),
			)
		}
	}
	return backend{
		repo:        repositorytaskmgr.New(store, repositorytaskmgr.WithAuthor(resolveAuthor())),
		projectRoot: info.ProjectPath,
		storePath:   info.StorePath,
		storeName:   storecatalogtaskmgr.StoreName(info),
	}
}

// openLink opens the store a taskmgr link names, from no working directory,
// and says which surface the app opens on it. A link that does not parse or
// names no store it can open is not an error: it returns the no-store
// repository and the app shows why on its startup-error screen, because the
// window a link handler opens closes with the process, and stderr with it.
func openLink(opts startupOptions) (backend, core.Startup) {
	none := backend{repo: nostore.New(), projectRoot: opts.projectRoot}
	fail := func(err error) (backend, core.Startup) {
		if opts.logManager != nil {
			opts.logManager.Component("startup").Error("cannot open the link", "link", opts.link, "error", err.Error())
		}
		text := err.Error()
		if errors.Is(err, tasks.ErrStoreNotRegistered) {
			text += "\n\n'taskmgr store list' shows the registered stores."
		}
		return none, core.Startup{LinkError: text}
	}

	l, err := tasks.ParseLink(opts.link)
	if err != nil {
		return fail(err)
	}
	store, info, err := repositorytaskmgr.ResolveLink(l)
	if err != nil {
		return fail(err)
	}
	start := core.Startup{}
	switch l.Kind {
	case tasks.LinkIssue:
		start.OpenIssue = l.ID
	case tasks.LinkQuery:
		start.OpenQuery = &domain.SearchIssuesQuery{
			// An expression of white space only selects every issue, as no
			// expression does, and joined to another one it would not parse.
			Expr:          strings.TrimSpace(l.Expr),
			IncludeClosed: l.IncludeClosed,
			Sort:          string(l.Sort),
			Reverse:       l.Reverse,
			Limit:         l.Limit,
		}
	}
	return taskmgrBackend(store, info, opts), start
}

// resolveStartupStore opens the store the app starts on. When there is none to
// open — nothing resolves for the working directory, or --store-name names no
// registered store — it returns the no-store repository and the reason instead
// of an error, and the app starts on the store picker. Every other failure is
// still an error: a store that exists but cannot be read is not a store the
// operator can pick around.
func resolveStartupStore(opts startupOptions) (backend, string, error) {
	selected, err := buildRepository(opts)
	if err == nil {
		return selected, "", nil
	}

	none := backend{repo: nostore.New(), projectRoot: opts.projectRoot}
	var reason string
	switch {
	case errors.Is(err, tasks.ErrStoreNotRegistered):
		// The working directory may have a store of its own, so offering to
		// create one there could only collide with it.
		reason = fmt.Sprintf("No central store is registered as %q", opts.storeName)
	case errors.Is(err, tasks.ErrNoStore):
		reason = fmt.Sprintf("No task-manager store for %s", opts.projectRoot)
		none.createDir = opts.projectRoot
	default:
		return backend{}, "", err
	}

	if opts.logManager != nil {
		opts.logManager.Component("startup").Info("no task-manager store resolved; starting on the store picker",
			"reason", reason,
			"cwd", opts.projectRoot,
			"store_name", opts.storeName,
		)
	}
	return none, reason, nil
}

var startInteractive = func(cfg config.Model, opts startupOptions) error {
	services, start, err := startServices(cfg, opts)
	if err != nil {
		return err
	}
	switch opts.ui {
	case uiWeb:
		return runWeb(services, start, opts)
	case uiBoth:
		return runBoth(services, start, opts)
	}
	program, stop, err := newTUI(services, start, opts, nil)
	if err != nil {
		return err
	}
	defer stop()
	return runTUI(program)
}

// startServices resolves the store the app starts on and builds the services
// over it. It runs no interface, and says what an interface opens on.
func startServices(cfg config.Model, opts startupOptions) (core.Services, core.Startup, error) {
	var selected backend
	var start core.Startup
	if opts.link != "" {
		selected, start = openLink(opts)
	} else {
		var err error
		selected, start.UnresolvedStore, err = resolveStartupStore(opts)
		if err != nil {
			return core.Services{}, core.Startup{}, err
		}
		start.StorelessDir = selected.createDir
	}

	services, err := core.NewServices(selected.repo, cfg, selected.projectRoot)
	if err != nil {
		return core.Services{}, core.Startup{}, fmt.Errorf("failed to initialize services: %w", err)
	}
	if opts.logManager != nil {
		services.Logger = opts.logManager.Logger()
	}
	// The catalog is machine-wide and independent of the repository backend: it
	// answers which stores exist, not what is inside the one now open.
	services.StoreCatalog = storecatalogtaskmgr.New(resolveAuthor())
	services.Agents = revier.NewHost()
	if stateDir, err := logging.AppStateDir(); err == nil {
		services.AgentSessions = filepath.Join(stateDir, "sessions")
	}
	services.ActiveStorePath = selected.storePath
	services.StoreName = selected.storeName
	services.ConfigPath = opts.configPath

	return services, start, nil
}

// newTUI builds the terminal interface. webURL gives the address of the web
// interface that runs beside it, nil for none. stop abandons the repository
// reads still in flight; call it once the program ended.
func newTUI(services core.Services, start core.Startup, opts startupOptions, webURL func() string) (program *tea.Program, stop context.CancelFunc, err error) {
	ctx, cancel := context.WithCancel(context.Background())
	model, err := app.NewModelWithOptions(services, app.RuntimeOptions{
		Startup:            start,
		DisableAutoRefresh: !opts.autoRefresh,
		ColorProfile:       opts.colorProfile,
		WebURL:             webURL,
		Ctx:                ctx,
	})
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("failed to initialize app model: %w", err)
	}
	return tea.NewProgram(model), cancel, nil
}

// runTUI runs the terminal interface until the operator quits.
func runTUI(program *tea.Program) error {
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("taskmgr-ui failed: %w", err)
	}
	return nil
}

type cliOptions struct {
	help        bool
	showVersion bool
	configPath  string
	cwdPath     string
	printConfig bool
	checkConfig bool
	debug       bool
	noAuto      bool
	repo        string // "taskmgr" (default) or "memory"
	repoFile    string // path to JSONL file; required for --repo memory, ignored by taskmgr
	storeName   string // central store registry name; taskmgr backend only
	link        string // the taskmgr link given as the one positional argument
	ui          string // uiTUI (default), uiWeb or uiBoth
	port        int    // port of the web interface; 0 takes a free one
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, configLoad, startInteractive))
}

func run(args []string, stdout, stderr io.Writer, load func(config.LoadOptions) (config.Result, error), start func(config.Model, startupOptions) error) int {
	return runWithLogger(args, stdout, stderr, load, start, logging.New)
}

func runWithLogger(args []string, stdout, stderr io.Writer, load func(config.LoadOptions) (config.Result, error), start func(config.Model, startupOptions) error, newLogger func(logging.Options) *logging.Manager) int {
	opts, code, ok := parseCLI(args, stderr)
	if !ok {
		return code
	}

	if opts.help {
		printUsage(stdout)
		return 0
	}

	if opts.showVersion {
		_, _ = fmt.Fprintf(stdout, "taskmgr-ui %s (commit %s, built %s)\n", appversion.Version, appversion.Commit, appversion.Date)
		return 0
	}

	startCWD, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to resolve process start cwd: %v\n", err)
		return 1
	}

	resolvedCWD, err := resolveAndValidateCWD(startCWD, opts.cwdPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to resolve --cwd: %v\n", err)
		return 1
	}

	var logManager *logging.Manager
	if newLogger != nil {
		logManager = newLogger(logging.Options{
			Debug:        opts.debug,
			Stderr:       stderr,
			ProjectRoot:  resolvedCWD,
			BuildVersion: appversion.Version,
		})
		if logManager != nil {
			defer func() {
				_ = logManager.Close()
			}()
		}
	}

	resolvedConfigPath := resolveAgainstStartCWD(startCWD, opts.configPath)
	var startupLogger *slog.Logger
	if logManager != nil {
		startupLogger = logManager.Component("startup")
	}

	loadOpts := config.LoadOptions{Path: resolvedConfigPath, RequireExplicit: opts.configPath != ""}
	configResult, err := load(loadOpts)
	if err != nil {
		if startupLogger != nil {
			startupLogger.Error("failed to load config", "error", err.Error(), "path", resolvedConfigPath)
		} else {
			_, _ = fmt.Fprintf(stderr, "failed to load config: %v\n", err)
		}
		return 1
	}

	for _, warning := range configResult.Warnings {
		if startupLogger != nil {
			startupLogger.Warn("config warning", "warning", warning)
		} else {
			_, _ = fmt.Fprintf(stderr, "taskmgr-ui config warning: %s\n", warning)
		}
	}

	// A definition no keybinding can start validates cleanly and then never
	// runs, so name it rather than leaving the operator to discover the silence.
	for _, action := range core.UnlaunchableActions(configResult.Config) {
		warning := fmt.Sprintf(
			"launcher action %q cannot be launched: no keybinding starts it (launchable actions: %s)",
			action, strings.Join(core.LaunchableActions, ", "),
		)
		if startupLogger != nil {
			startupLogger.Warn("config warning", "warning", warning)
		} else {
			_, _ = fmt.Fprintf(stderr, "taskmgr-ui config warning: %s\n", warning)
		}
	}

	// Validate the launcher definitions here, not only inside the interactive
	// start: --check-config is the documented way to check a config, and it
	// must reject exactly what start rejects.
	if err := core.ValidateLauncherDefinitions(configResult.Config); err != nil {
		if startupLogger != nil {
			startupLogger.Error("invalid launcher configuration", "error", err.Error())
		} else {
			_, _ = fmt.Fprintf(stderr, "invalid launcher configuration: %v\n", err)
		}
		return 1
	}

	// The theme and the glyph set are checked here for the same reason, and
	// applied here because every surface draws with them from its first frame.
	// The program reads the terminal's colour profile again when it starts and
	// reports it to the app (tea.ColorProfileMsg), which applies a change.
	colorProfile := colorprofile.Detect(os.Stdout, os.Environ())
	if err := styles.Apply(configResult.Config.UI.Theme, configResult.Config.UI.Glyphs, colorProfile); err != nil {
		if startupLogger != nil {
			startupLogger.Error("invalid ui configuration", "error", err.Error())
		} else {
			_, _ = fmt.Fprintf(stderr, "invalid ui configuration: %v\n", err)
		}
		return 1
	}

	autoRefresh := !opts.noAuto

	// Resolve --repo-file: only --repo=memory consumes it (the JSONL source of
	// truth); taskmgr ignores it. Relative paths resolve against the start cwd.
	resolvedRepoFile := opts.repoFile
	if opts.repo == "memory" {
		resolvedRepoFile = resolveAgainstStartCWD(startCWD, resolvedRepoFile)
	}

	if startupLogger != nil {
		startupLogger.Info("resolved config path", "path", configResult.Path)
		startupLogger.Info("resolved cwd", "cwd", resolvedCWD)
		startupLogger.Info("auto-refresh", "enabled", autoRefresh)
		startupLogger.Info("repo backend", "repo", opts.repo, "repo_file", resolvedRepoFile, "store_name", opts.storeName)
	}

	if opts.printConfig {
		encoded, err := yaml.Marshal(configResult.Config)
		if err != nil {
			if startupLogger != nil {
				startupLogger.Error("failed to encode resolved config", "error", err.Error())
			} else {
				_, _ = fmt.Fprintf(stderr, "failed to encode resolved config: %v\n", err)
			}
			return 1
		}
		_, _ = fmt.Fprintf(stdout, "# source: %s\n", configResult.Path)
		_, _ = stdout.Write(encoded)
		return 0
	}

	if opts.checkConfig {
		_, _ = fmt.Fprintln(stdout, "config OK")
		return 0
	}

	// Suppress stderr writes for the duration of the interactive session.
	// tea.NewProgram (called inside start) owns the alt-screen TTY; any slog
	// write to os.Stderr during this window corrupts the rendered frame.
	// All log records still reach the persistent JSON file.
	// Suppression is lifted after start() returns so post-exit error messages
	// reach the terminal normally.
	// Note: --debug does NOT re-enable stderr during interactive mode; debug
	// output belongs in the file only. Users can tail -f the persistent log.
	// --ui=web draws no screen, so its warnings stay on stderr.
	if logManager != nil && opts.ui != uiWeb {
		logManager.SetStderrSuppressed(true)
	}
	startErr := start(configResult.Config, startupOptions{
		projectRoot:  resolvedCWD,
		storeName:    opts.storeName,
		link:         opts.link,
		debug:        opts.debug,
		autoRefresh:  autoRefresh,
		logManager:   logManager,
		repoFlag:     opts.repo,
		repoFile:     resolvedRepoFile,
		configPath:   configResult.Path,
		colorProfile: colorProfile,
		ui:           opts.ui,
		port:         opts.port,
		stdout:       stdout,
	})
	if logManager != nil {
		logManager.SetStderrSuppressed(false)
	}
	if startErr != nil {
		if startupLogger != nil {
			startupLogger.Error("interactive startup failed", "error", startErr.Error())
		} else {
			_, _ = fmt.Fprintln(stderr, startErr.Error())
		}
		return 1
	}

	return 0
}

// resolveAuthor determines the identity recorded as the creator of new issues
// and the author of comments for the task-manager backend. It prefers $USER
// ($USERNAME on Windows) and falls back to a stable default.
func resolveAuthor() string {
	for _, env := range []string{"USER", "USERNAME"} {
		if u := strings.TrimSpace(os.Getenv(env)); u != "" {
			return u
		}
	}
	return "taskmgr-ui"
}

func parseCLI(args []string, stderr io.Writer) (cliOptions, int, bool) {
	var opts cliOptions

	fs := flag.NewFlagSet("taskmgr-ui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		printUsage(stderr)
	}

	fs.BoolVar(&opts.help, "h", false, "show help")
	fs.BoolVar(&opts.help, "help", false, "show help")
	fs.BoolVar(&opts.showVersion, "v", false, "show version")
	fs.BoolVar(&opts.showVersion, "version", false, "show version")
	fs.StringVar(&opts.configPath, "c", "", "path to config file")
	fs.StringVar(&opts.configPath, "config", "", "path to config file")
	fs.StringVar(&opts.cwdPath, "cwd", "", "target project directory")
	fs.BoolVar(&opts.printConfig, "print-config", false, "print resolved config")
	fs.BoolVar(&opts.checkConfig, "check-config", false, "validate resolved config")
	fs.BoolVar(&opts.debug, "d", false, "enable debug diagnostics")
	fs.BoolVar(&opts.debug, "debug", false, "enable debug diagnostics")
	fs.BoolVar(&opts.noAuto, "no-auto-refresh", false, "disable periodic auto-refresh")
	fs.StringVar(&opts.repo, "repo", "taskmgr", "repository backend: taskmgr (default) or memory")
	fs.StringVar(&opts.repoFile, "repo-file", "", "path to JSONL repository file (required for --repo=memory; ignored by --repo=taskmgr)")
	fs.StringVar(&opts.storeName, "store-name", "", "open the central task-manager store registered under this name")

	fs.StringVar(&opts.ui, "ui", uiTUI, "interface: tui (default), web or both")
	fs.IntVar(&opts.port, "port", web.DefaultPort, "port of the web interface")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return cliOptions{help: true}, 0, true
		}
		return cliOptions{}, 2, false
	}

	// The flag package stops at the first argument that is no flag, so the
	// flags after the link are parsed in a second pass.
	opts.link = fs.Arg(0)
	if rest := fs.Args(); len(rest) > 1 {
		if err := fs.Parse(rest[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return cliOptions{help: true}, 0, true
			}
			return cliOptions{}, 2, false
		}
		if fs.NArg() > 0 {
			_, _ = fmt.Fprintf(stderr, "unexpected arguments: %v\n", fs.Args())
			fs.Usage()
			return cliOptions{}, 2, false
		}
	}

	// Validate --repo value.
	switch opts.repo {
	case "taskmgr", "memory":
		// valid
	default:
		_, _ = fmt.Fprintf(stderr, "--repo must be taskmgr or memory, got %q\n", opts.repo)
		fs.Usage()
		return cliOptions{}, 2, false
	}

	switch opts.ui {
	case uiTUI, uiWeb, uiBoth:
	default:
		_, _ = fmt.Fprintf(stderr, "--ui must be tui, web or both, got %q\n", opts.ui)
		fs.Usage()
		return cliOptions{}, 2, false
	}

	portGiven := false
	fs.Visit(func(f *flag.Flag) { portGiven = portGiven || f.Name == "port" })
	if portGiven && opts.ui == uiTUI {
		_, _ = fmt.Fprintln(stderr, "--port is the port of the web interface: it needs --ui=web or --ui=both")
		fs.Usage()
		return cliOptions{}, 2, false
	}
	if opts.port < 0 || opts.port > 65535 {
		_, _ = fmt.Fprintf(stderr, "--port must be from 0 to 65535, got %d\n", opts.port)
		fs.Usage()
		return cliOptions{}, 2, false
	}

	// --repo=memory requires --repo-file.
	if opts.repo == "memory" && strings.TrimSpace(opts.repoFile) == "" {
		_, _ = fmt.Fprintln(stderr, "--repo=memory requires --repo-file <path>")
		fs.Usage()
		return cliOptions{}, 2, false
	}

	// --store-name names a task-manager store, so it is meaningless for the
	// memory backend. Rejecting it beats silently ignoring it: the flag is how
	// the caller says which issues they expect to see.
	opts.storeName = strings.TrimSpace(opts.storeName)
	if opts.repo == "memory" && opts.storeName != "" {
		_, _ = fmt.Fprintln(stderr, "--store-name is not valid with --repo=memory")
		fs.Usage()
		return cliOptions{}, 2, false
	}

	// A link names its store. Another way to name one could only disagree.
	if opts.link != "" && (opts.repo == "memory" || opts.storeName != "") {
		_, _ = fmt.Fprintln(stderr, "a link names its store: it is not valid with --store-name or --repo=memory")
		fs.Usage()
		return cliOptions{}, 2, false
	}

	return opts, 0, true
}

func resolveAgainstStartCWD(startCWD, path string) string {
	if strings.TrimSpace(path) == "" || filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(startCWD, path)
}

func resolveAndValidateCWD(startCWD, cwdOverride string) (string, error) {
	resolved := startCWD
	if strings.TrimSpace(cwdOverride) != "" {
		resolved = resolveAgainstStartCWD(startCWD, cwdOverride)
	}

	info, err := os.Stat(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("path %q does not exist", resolved)
		}
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("path %q is not a directory", resolved)
	}

	// Probe for read access. os.Open on a directory succeeds only when the
	// caller has at minimum read+execute permission, catching EACCES before the
	// repository encounters it with a confusing error.
	f, err := os.Open(resolved)
	if err != nil {
		return "", fmt.Errorf("path %q is not accessible: %w", resolved, err)
	}
	_ = f.Close()

	return resolved, nil
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: taskmgr-ui [options] [link]")
	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "A taskmgr link opens its store from any directory, on the issue or the query it")
	_, _ = fmt.Fprintln(w, "names: taskmgr://<store>/issue/<id> or taskmgr://<store>/query?q=<expression>.")
	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "Options:")
	_, _ = fmt.Fprintln(w, "  -h, --help                 Show help")
	_, _ = fmt.Fprintln(w, "  -v, --version              Show version")
	_, _ = fmt.Fprintln(w, "  -c, --config <path>        Use explicit config file")
	_, _ = fmt.Fprintln(w, "      --cwd <path>           Target project directory")
	_, _ = fmt.Fprintln(w, "      --ui <interface>       Interface: tui|web|both (default: tui). web prints the")
	_, _ = fmt.Fprintln(w, "                             address of a page for a browser on this machine. The web")
	_, _ = fmt.Fprintln(w, "                             interface is not complete: it shows the board, read-only.")
	_, _ = fmt.Fprintf(w, "      --port <port>          Port of the web interface (default: %d; 0: a free one).\n", web.DefaultPort)
	_, _ = fmt.Fprintln(w, "                             Needs --ui=web or --ui=both.")
	_, _ = fmt.Fprintln(w, "  -d, --debug                Enable debug diagnostics")
	_, _ = fmt.Fprintln(w, "      --no-auto-refresh      Disable automatic refresh triggers")
	_, _ = fmt.Fprintln(w, "      --print-config         Print resolved config YAML")
	_, _ = fmt.Fprintln(w, "      --check-config         Validate config and exit")
	_, _ = fmt.Fprintln(w, "      --repo <backend>       Repository backend: taskmgr|memory (default: taskmgr)")
	_, _ = fmt.Fprintln(w, "      --repo-file <path>     JSONL repository file; required when --repo=memory")
	_, _ = fmt.Fprintln(w, "                             (the file is the source of truth). Ignored by taskmgr.")
	_, _ = fmt.Fprintln(w, "      --store-name <name>    Open the central task-manager store registered under")
	_, _ = fmt.Fprintln(w, "                             this name, ignoring --cwd. Not valid with --repo=memory.")
}
