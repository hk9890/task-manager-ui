package core

import (
	"errors"
	"log/slog"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/launcher"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
)

// Services is the intentionally small container an interface runs on.
//
// Allowed dependencies:
//   - Repository (all issue reads/writes)
//   - config model (runtime preferences)
//
// It intentionally excludes orchestration/control-plane, SQL, caching and
// pub/sub. The one watch is the store's own change signal, which an interface
// takes from Repo when Repo is a repository.ChangeWatcher. Agents is the host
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
	// front. Nil turns that off: no poll, no board glyph, no agent
	// window, and the Agents tab says there is no agent host.
	// Like StoreCatalog it is injected after construction, so a test that
	// builds services never runs the real host, which starts real agents.
	Agents agent.Host
	// AgentSessions is the directory where the agent conversations of each
	// store are kept. Empty keeps none: a test points it at a temp dir.
	AgentSessions string
	// Logger is the optional root runtime logger. It must NOT carry a
	// "component" attribute; the interface derives its component loggers
	// (component=board, component=search, …) via logging.WithComponent.
	Logger *slog.Logger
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
