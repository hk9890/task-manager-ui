package core

import (
	"errors"

	"github.com/hk9890/task-manager-ui/internal/config"
)

// WriteUIConfig writes each value that differs from the one in use to the
// config file. It leaves s.Config as it is: the caller takes the new values
// over once it applied them.
func (s Services) WriteUIConfig(theme, glyphs string) error {
	if s.ConfigPath == "" {
		return errors.New("no config file to write to")
	}
	if theme != s.Config.UI.Theme {
		if err := config.Set(s.ConfigPath, "ui", "theme", theme); err != nil {
			return err
		}
	}
	if glyphs != s.Config.UI.Glyphs {
		return config.Set(s.ConfigPath, "ui", "glyphs", glyphs)
	}
	return nil
}
