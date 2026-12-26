package core

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
)

func TestCheckLaunchRefusesWhatWouldRunInAMissingProject(t *testing.T) {
	t.Parallel()

	gone := filepath.Join(t.TempDir(), "moved-away")
	cases := map[string]struct {
		root, workDir string
		refused       bool
	}{
		"blank workdir":              {root: gone, workDir: " ", refused: true},
		"workdir built from project": {root: gone, workDir: "{{project.root}}/sub", refused: true},
		"workdir of its own":         {root: gone, workDir: "/", refused: false},
		"project present":            {root: t.TempDir(), refused: false},
		"no project root":            {root: "", refused: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfg := config.Model{}
			cfg.Launcher.Definitions = []config.LauncherDefinition{{Action: LaunchActionNvim, WorkDir: tc.workDir}}
			err := Services{Config: cfg, ProjectRoot: tc.root}.CheckLaunch(LaunchActionNvim)
			if (err != nil) != tc.refused {
				t.Fatalf("CheckLaunch: got %v, want refused %v", err, tc.refused)
			}
			if err != nil && !strings.Contains(err.Error(), gone) {
				t.Errorf("the reason does not name the project path: %v", err)
			}
		})
	}
	if err := (Services{}).CheckLaunch(LaunchActionNvim); err == nil {
		t.Error("a launcher with no definition may start")
	}
}
