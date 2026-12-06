package app

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/launcher"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
)

// Services is the intentionally small root app container.
//
// Allowed dependencies:
//   - Repository (all issue reads/writes)
//   - config model (runtime preferences)
//
// This shell intentionally excludes orchestration/control-plane, SQL,
// caching and pub/sub. The one watch it holds is the store's own change
// signal, which it takes from Repo when Repo is a repository.ChangeWatcher.
// Launcher integration stays shell-owned so browse/detail modes can emit intent
// while launch execution stays centralized and reusable. Agents is the host
// of the project's coding agents, not orchestration: each call on it is
// bounded, none outlives its context and the host sets its own timeout on
// top. The steps inside a call (the harness wait, the session lookup, the
// prompt, the focus) belong to the host, not to the core.
type Services struct {
	Repo     repository.Repository
	Launcher launcher.Service
	Config   config.Model
	// ConfigPath is the config file Config was loaded from, or would be loaded
	// from when it exists: the configuration screen writes a change there.
	// Empty when the caller resolved none, and a change is then refused.
	ConfigPath string
	// StoreCatalog lists the central task-manager stores on this machine for
	// the store picker. Like Logger it is injected after construction, because
	// which catalog implementation to use is a backend choice and cmd/ owns
	// backend selection. A nil catalog reports as an error on the picker
	// rather than panicking.
	StoreCatalog storecatalog.Catalog
	// ActiveStorePath is the store directory Repo reads, used to mark the
	// active row in the picker. Empty when the caller did not resolve one.
	ActiveStorePath string
	// StoreName is what the menu bar calls the active store, on the button that
	// opens the store picker. Empty leaves that button labelled `stores`.
	StoreName string
	// ProjectRoot is the project the active store tracks: what Launcher
	// interpolates as {{project.root}}.
	ProjectRoot string
	// ProcessRunner is the runner Launcher was built with. ForStore rebuilds
	// the launcher for another project root and reuses it, so a test that
	// injects a fake keeps it across a store switch.
	ProcessRunner launcher.ProcessRunner
	// Agents lists the live agents of the project and brings one to the
	// front. Nil turns that off: no poll, no board glyph, no agent dialog
	// and no Ask, and the Agents tab says there is no agent host.
	// Like StoreCatalog it is injected after construction, so a test that
	// builds services never runs the real host, which starts real agents.
	Agents agent.Host
	// AgentSessions is the directory where the agent conversations of each
	// store are kept. Empty keeps none: a test points it at a temp dir.
	AgentSessions string
	// Logger is the optional root runtime logger. It must NOT carry a
	// "component" attribute; NewModelWithOptions derives per-mode loggers
	// (component=board, component=search, …) via logging.WithComponent. When
	// nil, each mode falls back to slog.Default().
	Logger *slog.Logger
}

// The launcher action names the shell can actually start, one per launch
// keybinding. The key handlers in model.go
// name these constants rather than their own string literals, so the list below
// and the keys that reach it cannot drift apart.
const (
	LaunchActionNvim         = "nvim"
	LaunchActionOpencode     = "opencode"
	LaunchActionShellCommand = "shell-command"
)

// LaunchableActions is that set as a list. The keybinding action set is fixed
// (see internal/config), so a definition with any other action name is
// configured but unreachable.
var LaunchableActions = []string{
	LaunchActionNvim,
	LaunchActionOpencode,
	LaunchActionShellCommand,
}

// LauncherDefinitions converts the configured launcher definitions into the
// launcher package's own type. Exported so --check-config validates exactly the
// definition set an interactive start builds.
func LauncherDefinitions(cfg config.Model) []launcher.Definition {
	definitions := make([]launcher.Definition, 0, len(cfg.Launcher.Definitions))
	for _, definition := range cfg.Launcher.Definitions {
		definitions = append(definitions, launcher.Definition{
			Action:  definition.Action,
			Command: definition.Command,
			Args:    append([]string(nil), definition.Args...),
			Env:     append([]string(nil), definition.Env...),
			WorkDir: definition.WorkDir,
		})
	}
	return definitions
}

// ValidateLauncherDefinitions reports whether the configured launcher
// definitions would be accepted by an interactive start.
func ValidateLauncherDefinitions(cfg config.Model) error {
	return launcher.ValidateDefinitions(LauncherDefinitions(cfg))
}

// UnlaunchableActions returns the configured launcher actions no keybinding can
// start, in config order. Startup warns about each one rather than leaving the
// operator with a definition that validates and then never runs.
func UnlaunchableActions(cfg config.Model) []string {
	launchable := make(map[string]struct{}, len(LaunchableActions))
	for _, action := range LaunchableActions {
		launchable[action] = struct{}{}
	}

	var unreachable []string
	for _, definition := range cfg.Launcher.Definitions {
		action := strings.TrimSpace(definition.Action)
		if action == "" {
			continue
		}
		if _, ok := launchable[action]; !ok {
			unreachable = append(unreachable, action)
		}
	}
	return unreachable
}

// NewServices constructs the minimal app services container.
func NewServices(repo repository.Repository, cfg config.Model, projectRoot string) (Services, error) {
	if repo == nil {
		return Services{}, errors.New("repo is required")
	}

	runner := launcher.NewExecProcessRunner()
	launcherService, err := launcher.NewService(LauncherDefinitions(cfg), projectRoot, runner)
	if err != nil {
		return Services{}, err
	}

	return Services{
		Repo:          repo,
		Launcher:      launcherService,
		Config:        cfg,
		ProjectRoot:   projectRoot,
		ProcessRunner: runner,
	}, nil
}

// ForStore returns a copy of s bound to another store. The repository and the
// launcher that interpolates the store's project root are rebuilt; everything
// that is not a property of the store — config, logger, catalog, the revier
// client — carries over.
func (s Services) ForStore(opened storecatalog.Opened) (Services, error) {
	if opened.Repo == nil {
		return Services{}, errors.New("repo is required")
	}

	launcherService, err := launcher.NewService(LauncherDefinitions(s.Config), opened.ProjectPath, s.ProcessRunner)
	if err != nil {
		return Services{}, err
	}

	next := s
	next.Repo = opened.Repo
	next.Launcher = launcherService
	next.ProjectRoot = opened.ProjectPath
	next.ActiveStorePath = opened.StorePath
	next.StoreName = opened.Name
	return next, nil
}

// NewServicesWithLauncher constructs services with an injected launcher seam.
func NewServicesWithLauncher(repo repository.Repository, cfg config.Model, launcherService launcher.Service) (Services, error) {
	if repo == nil {
		return Services{}, errors.New("repo is required")
	}
	if launcherService == nil {
		return Services{}, errors.New("launcher service is required")
	}

	return Services{
		Repo:          repo,
		Launcher:      launcherService,
		Config:        cfg,
		ProcessRunner: launcher.NewExecProcessRunner(),
	}, nil
}
