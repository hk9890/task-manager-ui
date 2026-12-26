package core

import (
	"errors"
	"fmt"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/theme"
)

// ReadUIConfig is what the config file holds now. s.Config can be older: the
// other interface of the process, another process and the operator change the
// file too.
func (s Services) ReadUIConfig() (config.UI, error) {
	if s.ConfigPath == "" {
		return s.Config.UI, nil
	}
	result, err := config.LoadWithOptions(config.LoadOptions{Path: s.ConfigPath})
	return result.Config.UI, err
}

// WriteUIConfig writes one value of the ui section to the config file: the key
// is "theme" or "glyphs", and value a name that internal/theme knows. It
// writes also when s.Config has the value already, because the file can hold
// another one. It leaves s.Config as it is: the caller takes the new value over
// once it applied it.
func (s Services) WriteUIConfig(key, value string) error {
	var err error
	switch key {
	case "theme":
		err = theme.ValidateName(value)
	case "glyphs":
		err = theme.ValidateGlyphSet(value)
	default:
		err = fmt.Errorf("no ui setting has the name %q", key)
	}
	if err != nil {
		return err
	}
	if s.ConfigPath == "" {
		return errors.New("no config file to write to")
	}
	return config.Set(s.ConfigPath, "ui", key, value)
}
