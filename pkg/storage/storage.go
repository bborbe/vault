// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package storage

import (
	"context"

	"github.com/bborbe/vault/pkg/config"
	"github.com/bborbe/vault/pkg/domain"
)

// Config holds the configuration for storage paths.
type Config struct {
	TasksDir      string
	GoalsDir      string
	ThemesDir     string
	ObjectivesDir string
	VisionDir     string
	DailyDir      string
	TopicsDir     string
	Excludes      []string
}

// NewConfigFromVault creates a Config from a Vault.
func NewConfigFromVault(vault *config.Vault) *Config {
	return &Config{
		TasksDir:      vault.GetTasksDir(),
		GoalsDir:      vault.GetGoalsDir(),
		ThemesDir:     vault.GetThemesDir(),
		ObjectivesDir: vault.GetObjectivesDir(),
		VisionDir:     vault.GetVisionDir(),
		DailyDir:      vault.GetDailyDir(),
		TopicsDir:     vault.GetTopicsDir(),
		Excludes:      vault.GetExcludes(),
	}
}

// DefaultConfig returns the default storage configuration.
func DefaultConfig() *Config {
	return &Config{
		TasksDir:      "Tasks",
		GoalsDir:      "Goals",
		ThemesDir:     "21 Themes",
		ObjectivesDir: "22 Objectives",
		VisionDir:     "20 Vision",
		DailyDir:      "Daily Notes",
		TopicsDir:     "23 Topics",
	}
}

//counterfeiter:generate -o ../../mocks/task-storage.go --fake-name TaskStorage . TaskStorage
type TaskStorage interface {
	WriteTask(ctx context.Context, vaultPath string, task *domain.Task) error
	// WriteTaskInPlace writes the task at its existing FilePath without moving an
	// archived page back to the live folder. Maintenance writes (identifier
	// backfill) use it so they never reopen archived pages.
	WriteTaskInPlace(ctx context.Context, vaultPath string, task *domain.Task) error
	FindTaskByName(ctx context.Context, vaultPath string, name string) (*domain.Task, error)
	// ListTasks returns every task in the vault's configured tasks_dir. An
	// unreadable task file is skipped (logged at debug level) so a listing still
	// succeeds — see ListTasksStrict for the caller that must not lose a file.
	ListTasks(ctx context.Context, vaultPath string) ([]*domain.Task, error)
	// ListTasksStrict returns every task in the vault's configured tasks_dir and
	// fails on an unreadable task file instead of skipping it. A caller that must
	// not silently describe a smaller set uses this; the error names the offending
	// file. A caller that wants to report the readable set and name the skipped
	// files uses ListTasksTolerant.
	ListTasksStrict(ctx context.Context, vaultPath string) ([]*domain.Task, error)
	// ListTasksTolerant returns every task in the vault's configured tasks_dir and
	// names the files it skipped because they could not be read or parsed. A walk
	// error (a missing or unreadable directory) is returned rather than reported as
	// an empty set. Unlike ListTasks the skipped names are returned to the caller,
	// not logged; unlike ListTasksStrict a single unreadable file does not abort the
	// listing.
	ListTasksTolerant(ctx context.Context, vaultPath string) ([]*domain.Task, []string, error)
}

//counterfeiter:generate -o ../../mocks/goal-storage.go --fake-name GoalStorage . GoalStorage
type GoalStorage interface {
	WriteGoal(ctx context.Context, goal *domain.Goal) error
	FindGoalByName(ctx context.Context, vaultPath string, name string) (*domain.Goal, error)
}

//counterfeiter:generate -o ../../mocks/theme-storage.go --fake-name ThemeStorage . ThemeStorage
type ThemeStorage interface {
	WriteTheme(ctx context.Context, theme *domain.Theme) error
	FindThemeByName(ctx context.Context, vaultPath string, name string) (*domain.Theme, error)
}

//counterfeiter:generate -o ../../mocks/objective-storage.go --fake-name ObjectiveStorage . ObjectiveStorage
type ObjectiveStorage interface {
	WriteObjective(ctx context.Context, objective *domain.Objective) error
	FindObjectiveByName(
		ctx context.Context,
		vaultPath string,
		name string,
	) (*domain.Objective, error)
}

//counterfeiter:generate -o ../../mocks/vision-storage.go --fake-name VisionStorage . VisionStorage
type VisionStorage interface {
	WriteVision(ctx context.Context, vision *domain.Vision) error
	FindVisionByName(ctx context.Context, vaultPath string, name string) (*domain.Vision, error)
}

//counterfeiter:generate -o ../../mocks/topic-storage.go --fake-name TopicStorage . TopicStorage
type TopicStorage interface {
	WriteTopic(ctx context.Context, topic *domain.Topic) error
	FindTopicByName(ctx context.Context, vaultPath string, name string) (*domain.Topic, error)
	// ListTopics returns every topic page in the vault's configured topics
	// directory. An unreadable or unparseable topic file is skipped with a warning,
	// mirroring ListPages; a missing directory returns an empty list, and a
	// directory-walk failure is returned.
	ListTopics(ctx context.Context, vaultPath string) ([]*domain.Topic, error)
}

//counterfeiter:generate -o ../../mocks/daily-note-storage.go --fake-name DailyNoteStorage . DailyNoteStorage
type DailyNoteStorage interface {
	ReadDailyNote(ctx context.Context, vaultPath string, date string) (string, error)
	WriteDailyNote(ctx context.Context, vaultPath string, date string, content string) error
}

//counterfeiter:generate -o ../../mocks/page-storage.go --fake-name PageStorage . PageStorage
type PageStorage interface {
	ListPages(ctx context.Context, vaultPath string, pagesDir string) ([]*domain.Page, error)
	// ListArchivedPages returns every page under <pagesDir>/archive/** (recursively).
	// A missing archive directory returns an empty list and no error. An
	// unreadable page is skipped with the same warning cap as ListPages.
	ListArchivedPages(ctx context.Context, vaultPath string, pagesDir string) ([]*domain.Page, error)
	// ReadPage returns a single page from a specific directory in the vault.
	// Unlike ListPages it reads only the named file, and it fails when that file
	// is missing or unparseable rather than skipping it.
	//
	// name must be a bare page base name without the .md extension — the same
	// value ListPages reports in Page.Name.
	ReadPage(
		ctx context.Context,
		vaultPath string,
		pagesDir string,
		name string,
	) (*domain.Page, error)
}

//counterfeiter:generate -o ../../mocks/decision-storage.go --fake-name DecisionStorage . DecisionStorage
type DecisionStorage interface {
	ListDecisions(ctx context.Context, vaultPath string) ([]*domain.Decision, error)
	FindDecisionByName(ctx context.Context, vaultPath string, name string) (*domain.Decision, error)
	WriteDecision(ctx context.Context, decision *domain.Decision) error
}

//counterfeiter:generate -o ../../mocks/storage.go --fake-name Storage . Storage
type Storage interface {
	TaskStorage
	GoalStorage
	ThemeStorage
	ObjectiveStorage
	VisionStorage
	TopicStorage
	DailyNoteStorage
	PageStorage
	DecisionStorage
	// Legacy methods — used by storage tests, not by ops.
	// Keep on composed interface for backward compat; not on narrow interfaces.
	ReadTask(ctx context.Context, vaultPath string, taskID domain.TaskID) (*domain.Task, error)
	ListTasks(ctx context.Context, vaultPath string) ([]*domain.Task, error)
	ReadGoal(ctx context.Context, vaultPath string, goalID domain.GoalID) (*domain.Goal, error)
	ReadTheme(ctx context.Context, vaultPath string, themeID domain.ThemeID) (*domain.Theme, error)
	ReadObjective(
		ctx context.Context,
		vaultPath string,
		objectiveID domain.ObjectiveID,
	) (*domain.Objective, error)
	ReadVision(
		ctx context.Context,
		vaultPath string,
		visionID domain.VisionID,
	) (*domain.Vision, error)
}

// NewStorage creates a new markdown storage instance with custom configuration.
func NewStorage(storageConfig *Config) Storage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	base := &baseStorage{config: storageConfig}
	return &markdownStorage{
		taskStorage:      &taskStorage{baseStorage: base},
		goalStorage:      &goalStorage{baseStorage: base},
		dailyNoteStorage: &dailyNoteStorage{baseStorage: base},
		pageStorage:      &pageStorage{baseStorage: base},
		decisionStorage:  &decisionStorage{baseStorage: base},
		themeStorage:     &themeStorage{baseStorage: base},
		objectiveStorage: &objectiveStorage{baseStorage: base},
		visionStorage:    &visionStorage{baseStorage: base},
		topicStorage:     &topicStorage{baseStorage: base},
	}
}

type markdownStorage struct {
	*taskStorage
	*goalStorage
	*dailyNoteStorage
	*pageStorage
	*decisionStorage
	*themeStorage
	*objectiveStorage
	*visionStorage
	*topicStorage
}

// NewTaskStorage creates a storage for task operations only.
func NewTaskStorage(storageConfig *Config) TaskStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &taskStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewGoalStorage creates a storage for goal operations only.
func NewGoalStorage(storageConfig *Config) GoalStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &goalStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewThemeStorage creates a storage for theme operations only.
func NewThemeStorage(storageConfig *Config) ThemeStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &themeStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewObjectiveStorage creates a storage for objective operations only.
func NewObjectiveStorage(storageConfig *Config) ObjectiveStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &objectiveStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewVisionStorage creates a storage for vision operations only.
func NewVisionStorage(storageConfig *Config) VisionStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &visionStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewTopicStorage creates a storage for topic operations only.
func NewTopicStorage(storageConfig *Config) TopicStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &topicStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewDailyNoteStorage creates a storage for daily note operations only.
func NewDailyNoteStorage(storageConfig *Config) DailyNoteStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &dailyNoteStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewPageStorage creates a storage for page operations only.
func NewPageStorage(storageConfig *Config) PageStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &pageStorage{baseStorage: &baseStorage{config: storageConfig}}
}

// NewDecisionStorage creates a storage for decision operations only.
func NewDecisionStorage(storageConfig *Config) DecisionStorage {
	if storageConfig == nil {
		storageConfig = DefaultConfig()
	}
	return &decisionStorage{baseStorage: &baseStorage{config: storageConfig}}
}
