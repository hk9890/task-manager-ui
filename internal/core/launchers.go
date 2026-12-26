package core

import (
	"errors"
	"os"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/launcher"
)

// The launcher action names an interface can actually start, one per launch
// keybinding. The key handlers name these constants rather than their own
// string literals, so the list below and the keys that reach it cannot drift
// apart.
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

// ProjectRootMissing reports whether the active store's project path does not
// stat. Resolution checks the store directory, never the project path the
// registry records for it, so a store whose project was moved or deleted still
// opens and reads fine — only a launch that runs there fails.
//
// An empty root is not missing: services built without one have no path to
// check, and refusing every launch there would be a false alarm.
func ProjectRootMissing(root string) bool {
	if root == "" {
		return false
	}
	_, err := os.Stat(root)
	return err != nil
}

// CheckLaunch says why the launcher of action may not start, nil when it may:
// no definition has the action, or it would run in a project path that is
// gone. Failing at exec time would blame the launcher; the store is what is
// wrong.
//
// A launcher runs in the project path when its workdir is blank, which falls
// back to the project root, or is built from it. One with an explicit workdir
// of its own is unaffected by a missing project and stays available.
func (s Services) CheckLaunch(action string) error {
	for _, definition := range s.Config.Launcher.Definitions {
		if definition.Action != action {
			continue
		}
		workDir := strings.TrimSpace(definition.WorkDir)
		runsInProject := workDir == "" || strings.Contains(workDir, launcher.ProjectRootPlaceholder)
		if runsInProject && ProjectRootMissing(s.ProjectRoot) {
			return errors.New("project path not accessible: " + s.ProjectRoot)
		}
		return nil
	}
	return errors.New("it is not configured")
}
