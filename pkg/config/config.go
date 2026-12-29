// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package config

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/bborbe/errors"
	"gopkg.in/yaml.v3"
)

// Config represents the vault-cli configuration.
type Config struct {
	CurrentUser  string           `yaml:"current_user"`
	DefaultVault string           `yaml:"default_vault"`
	Vaults       map[string]Vault `yaml:"vaults"`
	Notification Notification     `yaml:"notification,omitempty"`
}

// Notification carries the optional escalation-publish settings. An empty
// Brokers value means vault-cli publishes nothing and opens no broker
// connection, which is what keeps the tool usable as a standalone local binary.
type Notification struct {
	Brokers     string `yaml:"brokers,omitempty"      json:"brokers,omitempty"`
	TopicPrefix string `yaml:"topic_prefix,omitempty" json:"topic_prefix,omitempty"`
}

// ArchiveConfig is the optional per-vault archive setting. An absent
// Archive field (nil) means archiving is off.
type ArchiveConfig struct {
	Enabled   bool `yaml:"enabled"              json:"enabled"`
	AfterDays int  `yaml:"after_days,omitempty" json:"after_days,omitempty"`
}

// LogConfig is the optional per-vault log setting. An absent Log field
// (nil) means every log move is off.
type LogConfig struct {
	Move *LogMoveConfig `yaml:"move,omitempty" json:"move,omitempty"`
}

// LogMoveConfig switches the log move operation on per page type.
type LogMoveConfig struct {
	Topics bool `yaml:"topics,omitempty" json:"topics,omitempty"`
	Goals  bool `yaml:"goals,omitempty"  json:"goals,omitempty"`
	Tasks  bool `yaml:"tasks,omitempty"  json:"tasks,omitempty"`
}

// Vault represents a single vault configuration.
type Vault struct {
	Path          string `yaml:"path"                           json:"path"`
	Name          string `yaml:"name"                           json:"name"`
	TasksDir      string `yaml:"tasks_dir,omitempty"            json:"tasks_dir,omitempty"`
	GoalsDir      string `yaml:"goals_dir,omitempty"            json:"goals_dir,omitempty"`
	ThemesDir     string `yaml:"themes_dir,omitempty"           json:"themes_dir,omitempty"`
	ObjectivesDir string `yaml:"objectives_dir,omitempty"       json:"objectives_dir,omitempty"`
	VisionDir     string `yaml:"vision_dir,omitempty"           json:"vision_dir,omitempty"`
	DailyDir      string `yaml:"daily_dir,omitempty"            json:"daily_dir,omitempty"`
	KnowledgeDir  string `yaml:"knowledge_dir,omitempty"        json:"knowledge_dir,omitempty"`
	TopicsDir     string `yaml:"topics_dir,omitempty"           json:"topics_dir,omitempty"`
	ClaudeScript  string `yaml:"claude_script,omitempty"        json:"claude_script,omitempty"`
	// WorkerLauncher is the launcher a worker session of this vault opens on.
	// Empty means "derive from claude_script" via GetWorkerLauncher.
	WorkerLauncher string `yaml:"worker_launcher,omitempty"      json:"worker_launcher,omitempty"`
	// ManagerLauncher is the launcher a manager session of this vault opens on.
	// Empty means "derive from claude_script" via GetManagerLauncher.
	ManagerLauncher   string   `yaml:"manager_launcher,omitempty"     json:"manager_launcher,omitempty"`
	SessionProjectDir string   `yaml:"session_project_dir,omitempty"  json:"session_project_dir,omitempty"`
	WorkOnCommand     string   `yaml:"work_on_command,omitempty"      json:"work_on_command,omitempty"`
	WorkOnGoalCommand string   `yaml:"work_on_goal_command,omitempty" json:"work_on_goal_command,omitempty"`
	TaskTemplate      string   `yaml:"task_template,omitempty"        json:"task_template,omitempty"`
	GoalTemplate      string   `yaml:"goal_template,omitempty"        json:"goal_template,omitempty"`
	ThemeTemplate     string   `yaml:"theme_template,omitempty"       json:"theme_template,omitempty"`
	ObjectiveTemplate string   `yaml:"objective_template,omitempty"   json:"objective_template,omitempty"`
	VisionTemplate    string   `yaml:"vision_template,omitempty"      json:"vision_template,omitempty"`
	Excludes          []string `yaml:"excludes,omitempty"             json:"excludes,omitempty"`
	// Baseline is the vault-relative path of the vault's hand-authored baseline
	// file. Empty means the vault has no baseline: `rollup weekly` then prints
	// exactly what it printed before the baseline feature existed.
	Baseline string `yaml:"baseline,omitempty"             json:"baseline,omitempty"`
	// A2ADefaultCluster is the cluster NAME (nukedev, not k8s:nukedev) that an
	// A2A spawn for this vault falls back to when the task carries no explicit
	// target. Empty means the vault names no default: the consumer keeps its own
	// fallback behaviour. The value is validated when written and never when
	// read, so a hand-edited config carrying a malformed value still lists.
	A2ADefaultCluster string `yaml:"a2a_default_cluster,omitempty"  json:"a2a_default_cluster,omitempty"`
	// Archive is the optional archive setting. Absent (nil) means archiving is
	// off and nothing is moved.
	Archive *ArchiveConfig `yaml:"archive,omitempty"              json:"archive,omitempty"`
	// Log is the optional log setting. Absent (nil) means every log move is off.
	Log *LogConfig `yaml:"log,omitempty"                  json:"log,omitempty"`
}

// GetTasksDir returns the tasks directory, defaulting to "Tasks" if not set.
func (v *Vault) GetTasksDir() string {
	if v.TasksDir != "" {
		return v.TasksDir
	}
	return "Tasks"
}

// GetGoalsDir returns the goals directory, defaulting to "Goals" if not set.
func (v *Vault) GetGoalsDir() string {
	if v.GoalsDir != "" {
		return v.GoalsDir
	}
	return "Goals"
}

// GetThemesDir returns the themes directory, defaulting to "21 Themes" if not set.
func (v *Vault) GetThemesDir() string {
	if v.ThemesDir != "" {
		return v.ThemesDir
	}
	return "21 Themes"
}

// GetObjectivesDir returns the objectives directory, defaulting to "22 Objectives" if not set.
func (v *Vault) GetObjectivesDir() string {
	if v.ObjectivesDir != "" {
		return v.ObjectivesDir
	}
	return "22 Objectives"
}

// GetVisionDir returns the vision directory, defaulting to "20 Vision" if not set.
func (v *Vault) GetVisionDir() string {
	if v.VisionDir != "" {
		return v.VisionDir
	}
	return "20 Vision"
}

// GetDailyDir returns the daily notes directory, defaulting to "Daily Notes" if not set.
func (v *Vault) GetDailyDir() string {
	if v.DailyDir != "" {
		return v.DailyDir
	}
	return "Daily Notes"
}

// GetKnowledgeDir returns the knowledge base directory, defaulting to "50 Knowledge Base" if not set.
func (v *Vault) GetKnowledgeDir() string {
	if v.KnowledgeDir != "" {
		return v.KnowledgeDir
	}
	return "50 Knowledge Base"
}

// GetTopicsDir returns the topics directory, defaulting to "23 Topics" if not set.
func (v *Vault) GetTopicsDir() string {
	if v.TopicsDir != "" {
		return v.TopicsDir
	}
	return "23 Topics"
}

// GetLogMoveTopics reports whether the move is switched on for topic pages.
func (v *Vault) GetLogMoveTopics() bool {
	if v.Log == nil || v.Log.Move == nil {
		return false
	}
	return v.Log.Move.Topics
}

// GetLogMoveGoals reports whether the move is switched on for goal pages.
func (v *Vault) GetLogMoveGoals() bool {
	if v.Log == nil || v.Log.Move == nil {
		return false
	}
	return v.Log.Move.Goals
}

// GetLogMoveTasks reports whether the move is switched on for task pages.
func (v *Vault) GetLogMoveTasks() bool {
	if v.Log == nil || v.Log.Move == nil {
		return false
	}
	return v.Log.Move.Tasks
}

// GetExcludes returns the list of excluded directory prefixes.
func (v *Vault) GetExcludes() []string {
	return v.Excludes
}

// GetSessionProjectDir returns the session project directory override, or empty string if not set.
func (v *Vault) GetSessionProjectDir() string {
	return v.SessionProjectDir
}

// GetWorkOnCommand returns the Claude slash command for starting work-on sessions,
// defaulting to /vault-cli:work-on-task if not configured.
func (v *Vault) GetWorkOnCommand() string {
	if v.WorkOnCommand != "" {
		return v.WorkOnCommand
	}
	return "/vault-cli:work-on-task"
}

// GetWorkOnGoalCommand returns the Claude slash command for starting goal work-on
// sessions, defaulting to /vault-cli:work-on-goal if not configured.
func (v *Vault) GetWorkOnGoalCommand() string {
	if v.WorkOnGoalCommand != "" {
		return v.WorkOnGoalCommand
	}
	return "/vault-cli:work-on-goal"
}

// GetTaskTemplate returns the resolved absolute path to the task template, or empty string if not set.
func (v *Vault) GetTaskTemplate() string {
	return v.TaskTemplate
}

// GetGoalTemplate returns the resolved absolute path to the goal template, or empty string if not set.
func (v *Vault) GetGoalTemplate() string {
	return v.GoalTemplate
}

// GetThemeTemplate returns the resolved absolute path to the theme template, or empty string if not set.
func (v *Vault) GetThemeTemplate() string {
	return v.ThemeTemplate
}

// GetObjectiveTemplate returns the resolved absolute path to the objective template, or empty string if not set.
func (v *Vault) GetObjectiveTemplate() string {
	return v.ObjectiveTemplate
}

// GetVisionTemplate returns the resolved absolute path to the vision template, or empty string if not set.
func (v *Vault) GetVisionTemplate() string {
	return v.VisionTemplate
}

// GetClaudeScript returns the claude script to use for sessions, defaulting to "claude" if not set.
func (v *Vault) GetClaudeScript() string {
	if v.ClaudeScript != "" {
		return v.ClaudeScript
	}
	return "claude"
}

// GetWorkerLauncher returns the launcher a worker session of this vault opens
// on. An explicitly configured WorkerLauncher wins; otherwise the value is
// derived from the raw ClaudeScript by swapping its role suffix for -deepseek.
//
// This accessor touches the filesystem: a derived candidate is returned only
// when it exists. That check is what stops it inventing a launcher from a
// script outside the cc-* convention — `claude.sh` would otherwise derive
// `claude.sh-deepseek`, which names nothing and would be exec'd literally. When
// the candidate does not exist, or ClaudeScript is empty, it returns "" and the
// caller keeps its own fallback.
func (v *Vault) GetWorkerLauncher() string {
	return v.resolveRoleLauncher(v.WorkerLauncher, "-deepseek", "-claude")
}

// GetManagerLauncher returns the launcher a manager session of this vault opens
// on. An explicitly configured ManagerLauncher wins; otherwise the value is
// derived from the raw ClaudeScript by swapping its role suffix for -claude.
//
// Like GetWorkerLauncher this accessor touches the filesystem: a derived
// candidate is returned only when it exists, so a script outside the cc-*
// convention never produces a fabricated path. When the candidate does not
// exist, or ClaudeScript is empty, it returns "" and the caller keeps its own
// fallback.
func (v *Vault) GetManagerLauncher() string {
	return v.resolveRoleLauncher(v.ManagerLauncher, "-claude", "-deepseek")
}

// resolveRoleLauncher returns explicit when set, expanding a bare name beside
// the configured claude_script's directory so a consumer receives a path it can
// exec. Otherwise it derives the sibling of claude_script whose role suffix is
// roleSuffix, returning "" unless that file exists on disk.
func (v *Vault) resolveRoleLauncher(explicit, roleSuffix, stripSuffix string) string {
	if explicit != "" {
		if strings.Contains(explicit, "/") {
			return explicit
		}
		return filepath.Join(filepath.Dir(v.ClaudeScript), explicit)
	}
	if v.ClaudeScript == "" {
		return ""
	}
	dir, base := filepath.Split(v.ClaudeScript)
	base = strings.TrimSuffix(base, stripSuffix)
	if !strings.HasSuffix(base, roleSuffix) {
		base += roleSuffix
	}
	candidate := filepath.Join(dir, base)
	if _, err := os.Stat(candidate); err != nil {
		return ""
	}
	return candidate
}

// FindConfigDir returns the config directory for the given tool, applying
// XDG-first priority. If ~/.config/<toolName>/ exists it is returned.
// Otherwise, if the legacy ~/.<toolName>/ directory exists, it is returned.
// When neither exists, the XDG path ~/.config/<toolName>/ is returned as the
// default for new installs. FindConfigDir never creates directories and never
// writes to the filesystem; it only checks directory existence via os.Stat.
func FindConfigDir(ctx context.Context, toolName string) (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", errors.Wrap(ctx, err, "get home directory")
	}
	xdgDir := filepath.Join(homeDir, ".config", toolName)
	if info, statErr := os.Stat(xdgDir); statErr == nil && info.IsDir() {
		return xdgDir, nil
	}
	legacyDir := filepath.Join(homeDir, "."+toolName)
	if info, statErr := os.Stat(legacyDir); statErr == nil && info.IsDir() {
		return legacyDir, nil
	}
	return xdgDir, nil
}

//counterfeiter:generate -o ../../mocks/config-loader.go --fake-name Loader . Loader
type Loader interface {
	Load(ctx context.Context) (*Config, error)
	GetVaultPath(ctx context.Context, vaultName string) (string, error)
	GetVault(ctx context.Context, vaultName string) (*Vault, error)
	GetAllVaults(ctx context.Context) ([]*Vault, error)
	GetCurrentUser(ctx context.Context) (string, error)
}

// NewLoader creates a new config loader.
func NewLoader(configPath string) Loader {
	return &configLoader{
		configPath: configPath,
	}
}

type configLoader struct {
	configPath string
}

// resolveConfigPath returns the config file path: the explicit configPath when
// given, otherwise <FindConfigDir(ctx, "vault-cli")>/config.yaml. It never
// creates a directory and never writes.
func resolveConfigPath(ctx context.Context, configPath string) (string, error) {
	if configPath != "" {
		return configPath, nil
	}
	dir, err := FindConfigDir(ctx, "vault-cli")
	if err != nil {
		return "", errors.Wrap(ctx, err, "find config dir")
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// Load reads the configuration from file or returns default config.
func (c *configLoader) Load(ctx context.Context) (*Config, error) {
	// If config path is empty, use default location
	configPath, err := resolveConfigPath(ctx, c.configPath)
	if err != nil {
		return nil, err
	}

	// If config file doesn't exist, return default config
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return c.getDefaultConfig(ctx)
	}

	// Read config file
	data, err := os.ReadFile(configPath) //#nosec G304 -- user-controlled config path
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "read config file %s", configPath)
	}

	// Parse YAML
	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, errors.Wrap(ctx, err, "parse config yaml")
	}

	config.DefaultVault = strings.ToLower(config.DefaultVault)
	normalized := make(map[string]Vault, len(config.Vaults))
	for key, vault := range config.Vaults {
		vault.Name = strings.ToLower(vault.Name)
		normalized[strings.ToLower(key)] = vault
	}
	config.Vaults = normalized

	for key, vault := range config.Vaults {
		if vault.Archive != nil && vault.Archive.Enabled && vault.Archive.AfterDays < 1 {
			return nil, errors.Errorf(
				ctx,
				"vault %s: archive.after_days must be at least 1 when archive is enabled",
				key,
			)
		}
	}

	return &config, nil
}

// expandHome expands a leading ~ in p to the current user's home directory.
// A path without a leading ~ is returned unchanged.
func expandHome(ctx context.Context, p string) (string, error) {
	if len(p) == 0 || p[0] != '~' {
		return p, nil
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", errors.Wrap(ctx, err, "get home directory")
	}
	return filepath.Join(homeDir, p[1:]), nil
}

// isPathLike reports whether arg names a filesystem path rather than a vault
// registry name. A plain name such as "personal" is not path-like.
func isPathLike(arg string) bool {
	if arg == "." || arg == ".." || arg == "~" {
		return true
	}
	return strings.ContainsAny(arg, `/\`)
}

// resolvePathForCompare returns a cleaned absolute path for comparison,
// resolving symlinks when the path exists. When the path does not exist it
// falls back to the cleaned form so an unknown path still reaches the
// not-found error instead of aborting.
func resolvePathForCompare(p string) string {
	cleaned := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(resolved)
	}
	return cleaned
}

// findVaultByPath returns the single registered vault whose configured Path
// names the given filesystem path. It fails when no vault matches and when
// more than one does.
func findVaultByPath(ctx context.Context, config *Config, arg string) (*Vault, error) {
	expandedArg, err := expandHome(ctx, arg)
	if err != nil {
		return nil, err
	}
	absArg, err := filepath.Abs(expandedArg)
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "resolve vault path %s", arg)
	}
	argPath := resolvePathForCompare(absArg)

	matches := make([]*Vault, 0, 1)
	for key := range config.Vaults {
		vault := config.Vaults[key]
		expanded, err := expandHome(ctx, vault.Path)
		if err != nil {
			return nil, err
		}
		absVaultPath, err := filepath.Abs(expanded)
		if err != nil {
			return nil, errors.Wrapf(ctx, err, "resolve vault path %s", vault.Path)
		}
		if strings.EqualFold(argPath, resolvePathForCompare(absVaultPath)) {
			v := vault
			matches = append(matches, &v)
		}
	}

	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return nil, errors.Errorf(ctx, "vault not found: %s", arg)
	default:
		names := make([]string, 0, len(matches))
		for _, match := range matches {
			names = append(names, match.Name)
		}
		return nil, errors.Errorf(
			ctx,
			"vault path %s is ambiguous: matches %s",
			arg,
			strings.Join(names, ", "),
		)
	}
}

// expandVaultPaths expands home directory references and resolves template paths in a vault copy.
// It does not mutate the input vault.
func expandVaultPaths(ctx context.Context, vault *Vault) (*Vault, error) {
	result := *vault

	path, err := expandHome(ctx, result.Path)
	if err != nil {
		return nil, err
	}
	result.Path = path

	sessionProjectDir, err := expandHome(ctx, result.SessionProjectDir)
	if err != nil {
		return nil, err
	}
	result.SessionProjectDir = sessionProjectDir

	templateFields := []*string{
		&result.TaskTemplate,
		&result.GoalTemplate,
		&result.ThemeTemplate,
		&result.ObjectiveTemplate,
		&result.VisionTemplate,
	}
	for _, f := range templateFields {
		resolved, err := resolveTemplatePath(ctx, *f, result.Path)
		if err != nil {
			return nil, errors.Wrap(ctx, err, "resolve template path")
		}
		*f = resolved
	}

	return &result, nil
}

// GetVault returns the vault configuration for a given vault name or the default vault.
func (c *configLoader) GetVault(ctx context.Context, vaultName string) (*Vault, error) {
	config, err := c.Load(ctx)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "load config")
	}

	// If no vault name specified, use default
	if vaultName == "" {
		vaultName = config.DefaultVault
	}

	var vault *Vault
	if isPathLike(vaultName) {
		vault, err = findVaultByPath(ctx, config, vaultName)
		if err != nil {
			return nil, err
		}
	} else {
		// Look up by registry name
		found, ok := config.Vaults[strings.ToLower(vaultName)]
		if !ok {
			return nil, errors.Errorf(ctx, "vault not found: %s", vaultName)
		}
		vault = &found
	}

	return expandVaultPaths(ctx, vault)
}

// GetAllVaults returns all configured vaults with expanded paths.
func (c *configLoader) GetAllVaults(ctx context.Context) ([]*Vault, error) {
	config, err := c.Load(ctx)
	if err != nil {
		return nil, errors.Wrap(ctx, err, "load config")
	}

	vaults := make([]*Vault, 0, len(config.Vaults))
	for _, vault := range config.Vaults {
		v := vault // Create a copy to avoid pointer issues
		expanded, err := expandVaultPaths(ctx, &v)
		if err != nil {
			return nil, errors.Wrap(ctx, err, "expand vault paths")
		}
		vaults = append(vaults, expanded)
	}

	return vaults, nil
}

// GetVaultPath returns the path for a given vault name or the default vault.
func (c *configLoader) GetVaultPath(ctx context.Context, vaultName string) (string, error) {
	vault, err := c.GetVault(ctx, vaultName)
	if err != nil {
		return "", err
	}
	return vault.Path, nil
}

// GetCurrentUser returns the current user from config.
func (c *configLoader) GetCurrentUser(ctx context.Context) (string, error) {
	config, err := c.Load(ctx)
	if err != nil {
		return "", errors.Wrap(ctx, err, "load config")
	}
	if config.CurrentUser == "" {
		return "", errors.Errorf(ctx, "current_user not configured")
	}
	return config.CurrentUser, nil
}

// resolveTemplatePath resolves a template field value to an absolute path.
// Returns empty string if value is empty.
// Expands a leading ~ to the user home directory.
// Joins a relative path against vaultPath (already an absolute path).
// Returns an absolute path unchanged.
func resolveTemplatePath(ctx context.Context, value, vaultPath string) (string, error) {
	if value == "" {
		return "", nil
	}
	if len(value) > 0 && value[0] == '~' {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", errors.Wrap(ctx, err, "get home directory")
		}
		return filepath.Join(homeDir, value[1:]), nil
	}
	if filepath.IsAbs(value) {
		return value, nil
	}
	return filepath.Join(vaultPath, value), nil
}

// getDefaultConfig returns a default configuration.
func (c *configLoader) getDefaultConfig(ctx context.Context) (*Config, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, errors.Wrap(ctx, err, "get home directory")
	}

	return &Config{
		DefaultVault: "main",
		Vaults: map[string]Vault{
			"main": {
				Name: "main",
				Path: filepath.Join(homeDir, "Documents", "vault"),
			},
		},
	}, nil
}
