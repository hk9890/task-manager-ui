package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const configRelativePath = "taskmgr-ui/config.yaml"

// intentNamePattern is the name of an intent: one word, since the agent
// window runs it as the slash command /<name>.
var intentNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// AgentWindowCommands are the slash commands the agent window has itself: no
// intent may take one of their names.
var AgentWindowCommands = []string{"new", "sessions", "focus", "close"}

type LoadOptions struct {
	Path            string
	RequireExplicit bool
}

// Result contains resolved runtime configuration and any non-fatal warnings.
type Result struct {
	Config              Model
	ResolvedKeyBindings ResolvedKeyBindings
	Path                string
	Warnings            []string
}

// Load resolves the config path via os.UserConfigDir, reads an optional
// taskmgr-ui/config.yaml file, merges file-backed values over defaults, and returns
// any non-fatal parse warnings.
func Load() (Result, error) {
	return LoadWithOptions(LoadOptions{})
}

// LoadWithOptions loads runtime config using optional caller-provided path
// overrides and explicit-path requirements.
func LoadWithOptions(opts LoadOptions) (Result, error) {
	path, err := resolveConfigPath(opts.Path)
	if err != nil {
		return Result{}, err
	}

	result := Result{Config: Default(), Path: path}

	data, warnings, err := readConfigFile(path, opts.RequireExplicit)
	if err != nil {
		return Result{}, err
	}
	result.Warnings = append(result.Warnings, warnings...)

	override, warnings, err := decodeOverride(data)
	if err != nil {
		return Result{}, fmt.Errorf("load config %q: %w", path, err)
	}
	result.Warnings = append(result.Warnings, warnings...)
	result.Config = merge(result.Config, override)
	resolved, err := validateResolved(result.Config)
	if err != nil {
		return Result{}, fmt.Errorf("load config %q: %w", path, err)
	}
	result.ResolvedKeyBindings = resolved
	return result, nil
}

func resolveConfigPath(override string) (string, error) {
	if strings.TrimSpace(override) != "" {
		return override, nil
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve config dir: %w", err)
	}

	return filepath.Join(configDir, configRelativePath), nil
}

type overrideModel struct {
	Launcher    *overrideLauncher   `yaml:"launcher"`
	Agent       *overrideAgent      `yaml:"agent"`
	KeyBindings *KeyBindingOverride `yaml:"keybindings"`
	UI          *overrideUI         `yaml:"ui"`
}

type overrideLauncher struct {
	Definitions []overrideLauncherDefinition `yaml:"definitions"`
}

type overrideLauncherDefinition struct {
	Action  string   `yaml:"action"`
	Command *string  `yaml:"command"`
	Args    []string `yaml:"args"`
	Env     []string `yaml:"env"`
	WorkDir *string  `yaml:"workdir"`
}

type overrideAgent struct {
	Intents []overrideIntent `yaml:"intents"`
}

type overrideIntent struct {
	Name   string  `yaml:"name"`
	Prompt *string `yaml:"prompt"`
}

type overrideUI struct {
	ShowModeSwitcherHelp *bool   `yaml:"show_mode_switcher_help"`
	Theme                *string `yaml:"theme"`
	Glyphs               *string `yaml:"glyphs"`
}

func readConfigFile(path string, requireExists bool) ([]byte, []string, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			if requireExists {
				return nil, nil, fmt.Errorf("config path %q does not exist", path)
			}
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("stat config %q: %w", path, err)
	}
	if info.IsDir() {
		return nil, nil, fmt.Errorf("config path %q is a directory, expected a file", path)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("config path %q is not a regular file", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read config %q: %w", path, err)
	}
	return data, nil, nil
}

func decodeOverride(data []byte) (overrideModel, []string, error) {
	root, err := rootNode(string(data))
	if err != nil {
		return overrideModel{}, nil, fmt.Errorf("decode yaml: %w", err)
	}
	if root == nil {
		return overrideModel{}, nil, nil
	}

	warnings := collectUnknownWarnings(root, nil)

	var override overrideModel
	if err := root.Decode(&override); err != nil {
		return overrideModel{}, warnings, fmt.Errorf("decode config values: %w", err)
	}
	override = sanitizeOverride(override)
	if err := validateOverride(override); err != nil {
		return overrideModel{}, warnings, err
	}
	return override, warnings, nil
}

func sanitizeOverride(override overrideModel) overrideModel {
	if override.KeyBindings == nil {
		return override
	}
	if override.KeyBindings.Shell != nil {
		override.KeyBindings.Shell = filterBindingOverrideMap(override.KeyBindings.Shell, allowedActionsForContext(ShellContext))
	}
	if override.KeyBindings.Board != nil {
		override.KeyBindings.Board = filterBindingOverrideMap(override.KeyBindings.Board, allowedActionsForContext(BoardContext))
	}
	if override.KeyBindings.Detail != nil {
		override.KeyBindings.Detail = filterBindingOverrideMap(override.KeyBindings.Detail, allowedActionsForContext(DetailContext))
	}
	if override.KeyBindings.Modal != nil {
		override.KeyBindings.Modal = filterBindingOverrideMap(override.KeyBindings.Modal, allowedActionsForContext(ModalContext))
	}
	return override
}

func filterBindingOverrideMap(input map[string][]string, allowed map[string]struct{}) map[string][]string {
	filtered := make(map[string][]string, len(input))
	for action, keys := range input {
		if _, ok := allowed[action]; !ok {
			continue
		}
		filtered[action] = cloneStringSlice(keys)
	}
	return filtered
}

func validateOverride(override overrideModel) error {
	if override.Agent != nil {
		seen := make(map[string]struct{}, len(override.Agent.Intents))
		for i, intent := range override.Agent.Intents {
			name := strings.TrimSpace(intent.Name)
			if name == "" {
				return fmt.Errorf("agent.intents[%d].name is required", i)
			}
			if _, exists := seen[name]; exists {
				return fmt.Errorf("agent.intents contains duplicate name %q", name)
			}
			if !intentNamePattern.MatchString(name) {
				return fmt.Errorf("agent.intents[%d].name %q must be one word of a-z, 0-9 and -: "+
					"the agent window runs it as the command /%s", i, name, name)
			}
			if slices.Contains(AgentWindowCommands, name) {
				return fmt.Errorf("agent.intents[%d].name %q is a command of the agent window itself; "+
					"pick another name", i, name)
			}
			seen[name] = struct{}{}
		}
	}
	if override.Launcher == nil {
		return nil
	}

	seen := make(map[string]struct{}, len(override.Launcher.Definitions))
	for i, definition := range override.Launcher.Definitions {
		action := strings.TrimSpace(definition.Action)
		if action == "" {
			return fmt.Errorf("launcher.definitions[%d].action is required", i)
		}
		if _, exists := seen[action]; exists {
			return fmt.Errorf("launcher.definitions contains duplicate action %q", action)
		}
		seen[action] = struct{}{}
	}

	return nil
}

// removedAgentAction is the action of the built-in agent launcher, which the
// agent intents replaced. An override of it that only set some fields kept
// the built-in command and has none now.
const removedAgentAction = "agent"

func validateResolved(cfg Model) (ResolvedKeyBindings, error) {
	seen := make(map[string]struct{}, len(cfg.Launcher.Definitions))
	for i, definition := range cfg.Launcher.Definitions {
		action := strings.TrimSpace(definition.Action)
		if action == "" {
			return ResolvedKeyBindings{}, fmt.Errorf("launcher.definitions[%d].action is required", i)
		}
		if strings.TrimSpace(definition.Command) == "" && action == removedAgentAction {
			return ResolvedKeyBindings{}, fmt.Errorf("launcher.definitions[%d].command is required for action %q: "+
				"the built-in agent launcher was removed; delete this override and set the agent prompts in agent.intents", i, action)
		}
		if strings.TrimSpace(definition.Command) == "" {
			return ResolvedKeyBindings{}, fmt.Errorf("launcher.definitions[%d].command is required for action %q", i, action)
		}
		if _, exists := seen[action]; exists {
			return ResolvedKeyBindings{}, fmt.Errorf("launcher.definitions contains duplicate action %q", action)
		}
		seen[action] = struct{}{}
	}

	// revier submits a prompt as one line, so a line break would send the
	// rest as a second prompt.
	for i, intent := range cfg.Agent.Intents {
		prompt := strings.TrimSpace(intent.Prompt)
		if prompt == "" {
			return ResolvedKeyBindings{}, fmt.Errorf("agent.intents[%d].prompt is required for intent %q", i, intent.Name)
		}
		if strings.ContainsAny(prompt, "\r\n") {
			return ResolvedKeyBindings{}, fmt.Errorf("agent.intents[%d].prompt for intent %q must be one line", i, intent.Name)
		}
	}

	resolved, err := ResolveKeyBindings(cfg.KeyBindings)
	if err != nil {
		return ResolvedKeyBindings{}, err
	}

	return resolved, nil
}

func merge(base Model, override overrideModel) Model {
	merged := base

	if override.Launcher != nil && len(override.Launcher.Definitions) > 0 {
		merged.Launcher.Definitions = mergeLauncherDefinitions(merged.Launcher.Definitions, override.Launcher.Definitions)
	}
	if override.Agent != nil && len(override.Agent.Intents) > 0 {
		merged.Agent.Intents = mergeIntents(merged.Agent.Intents, override.Agent.Intents)
	}
	merged.KeyBindings = MergeKeyBindings(merged.KeyBindings, override.KeyBindings)

	if override.UI != nil {
		if override.UI.ShowModeSwitcherHelp != nil {
			merged.UI.ShowModeSwitcherHelp = *override.UI.ShowModeSwitcherHelp
		}
		if override.UI.Theme != nil {
			merged.UI.Theme = *override.UI.Theme
		}
		if override.UI.Glyphs != nil {
			merged.UI.Glyphs = *override.UI.Glyphs
		}
	}

	return merged
}

func mergeLauncherDefinitions(base []LauncherDefinition, overrides []overrideLauncherDefinition) []LauncherDefinition {
	merged := make([]LauncherDefinition, 0, len(base)+len(overrides))
	indexByAction := make(map[string]int, len(base)+len(overrides))

	for _, definition := range base {
		copied := LauncherDefinition{
			Action:  definition.Action,
			Command: definition.Command,
			Args:    cloneStringSlice(definition.Args),
			Env:     cloneStringSlice(definition.Env),
			WorkDir: definition.WorkDir,
		}
		indexByAction[copied.Action] = len(merged)
		merged = append(merged, copied)
	}

	for _, override := range overrides {
		action := strings.TrimSpace(override.Action)
		definition := LauncherDefinition{Action: action}
		if idx, exists := indexByAction[action]; exists {
			definition = merged[idx]
		}

		if override.Command != nil {
			definition.Command = *override.Command
		}
		if override.Args != nil {
			definition.Args = cloneStringSlice(override.Args)
		}
		if override.Env != nil {
			definition.Env = cloneStringSlice(override.Env)
		}
		if override.WorkDir != nil {
			definition.WorkDir = *override.WorkDir
		}

		if idx, exists := indexByAction[action]; exists {
			merged[idx] = definition
			continue
		}

		indexByAction[action] = len(merged)
		merged = append(merged, definition)
	}

	return merged
}

// mergeIntents replaces the prompt of an intent the override names, and
// appends an intent it adds.
func mergeIntents(base []Intent, overrides []overrideIntent) []Intent {
	merged := append([]Intent(nil), base...)
	for _, override := range overrides {
		name := strings.TrimSpace(override.Name)
		idx := slices.IndexFunc(merged, func(intent Intent) bool { return intent.Name == name })
		if idx < 0 {
			merged = append(merged, Intent{Name: name})
			idx = len(merged) - 1
		}
		if override.Prompt != nil {
			merged[idx].Prompt = *override.Prompt
		}
	}
	return merged
}

var allowedMappingKeys = map[string]map[string]struct{}{
	"": {
		"launcher":    {},
		"agent":       {},
		"keybindings": {},
		"ui":          {},
	},
	"launcher": {
		"definitions": {},
	},
	"agent": {
		"intents": {},
	},
	"ui": {
		"show_mode_switcher_help": {},
		"theme":                   {},
		"glyphs":                  {},
	},
	"keybindings": {
		"shell":  {},
		"board":  {},
		"detail": {},
		"modal":  {},
	},
	"keybindings.shell":  allowedActionsForContext(ShellContext),
	"keybindings.board":  allowedActionsForContext(BoardContext),
	"keybindings.detail": allowedActionsForContext(DetailContext),
	"keybindings.modal":  allowedActionsForContext(ModalContext),
}

var allowedSequenceMappingKeys = map[string]map[string]struct{}{
	"agent.intents": {
		"name":   {},
		"prompt": {},
	},
	"launcher.definitions": {
		"action":  {},
		"command": {},
		"args":    {},
		"env":     {},
		"workdir": {},
	},
}

func collectUnknownWarnings(node *yaml.Node, path []string) []string {
	if node == nil {
		return nil
	}

	switch node.Kind {
	case yaml.MappingNode:
		return collectMappingWarnings(node, path)
	case yaml.SequenceNode:
		return collectSequenceWarnings(node, path)
	default:
		return nil
	}
}

func collectMappingWarnings(node *yaml.Node, path []string) []string {
	allowed := allowedMappingKeys[strings.Join(path, ".")]
	var warnings []string
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]
		key := keyNode.Value
		if _, ok := allowed[key]; !ok {
			warnings = append(warnings, fmt.Sprintf("unknown config key %q ignored", joinPath(append(path, key))))
			continue
		}
		warnings = append(warnings, collectUnknownWarnings(valueNode, append(path, key))...)
	}
	return warnings
}

func collectSequenceWarnings(node *yaml.Node, path []string) []string {
	joined := strings.Join(path, ".")
	if allowed, ok := allowedSequenceMappingKeys[joined]; ok {
		var warnings []string
		for idx, item := range node.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			for i := 0; i+1 < len(item.Content); i += 2 {
				key := item.Content[i].Value
				if _, exists := allowed[key]; !exists {
					warnings = append(warnings, fmt.Sprintf("unknown config key %q ignored", joinPath(append(path, fmt.Sprintf("[%d]", idx), key))))
				}
			}
		}
		return warnings
	}

	var warnings []string
	for _, item := range node.Content {
		warnings = append(warnings, collectUnknownWarnings(item, path)...)
	}
	return warnings
}

func joinPath(path []string) string {
	if len(path) == 0 {
		return ""
	}
	joined := path[0]
	for _, part := range path[1:] {
		if strings.HasPrefix(part, "[") {
			joined += part
			continue
		}
		joined += "." + part
	}
	return joined
}
