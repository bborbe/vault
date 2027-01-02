// Copyright (c) 2025 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops

import (
	"context"
	"fmt"
	"strings"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
	"github.com/google/uuid"

	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/storage"
)

// FrontmatterEntity is implemented by all refactored entity types (Goal, Theme, Objective, Vision, Task).
type FrontmatterEntity interface {
	GetField(key string) string
	SetField(ctx context.Context, key, value string) error
	ClearField(key string)
	Keys() []string
}

// EntityGetOperation retrieves a single frontmatter field value from an entity.
//
//counterfeiter:generate -o ../../mocks/entity-get-operation.go --fake-name EntityGetOperation . EntityGetOperation
type EntityGetOperation interface {
	Execute(ctx context.Context, vaultPath, entityName, key string) (string, error)
}

type entityGetOperation struct {
	findFn     func(ctx context.Context, vaultPath, name string) (FrontmatterEntity, error)
	entityType string
}

// Execute retrieves the value of a frontmatter field from the named entity.
func (o *entityGetOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key string,
) (string, error) {
	entity, err := o.findFn(ctx, vaultPath, entityName)
	if err != nil {
		return "", errors.Wrap(ctx, err, fmt.Sprintf("find %s", o.entityType))
	}
	return entity.GetField(key), nil
}

// NewGoalGetOperation creates an EntityGetOperation for goals.
func NewGoalGetOperation(goalStorage storage.GoalStorage) EntityGetOperation {
	return &entityGetOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (FrontmatterEntity, error) {
			return goalStorage.FindGoalByName(ctx, vaultPath, name)
		},
		entityType: "goal",
	}
}

// NewThemeGetOperation creates an EntityGetOperation for themes.
func NewThemeGetOperation(themeStorage storage.ThemeStorage) EntityGetOperation {
	return &entityGetOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (FrontmatterEntity, error) {
			return themeStorage.FindThemeByName(ctx, vaultPath, name)
		},
		entityType: "theme",
	}
}

// NewObjectiveGetOperation creates an EntityGetOperation for objectives.
func NewObjectiveGetOperation(objectiveStorage storage.ObjectiveStorage) EntityGetOperation {
	return &entityGetOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (FrontmatterEntity, error) {
			return objectiveStorage.FindObjectiveByName(ctx, vaultPath, name)
		},
		entityType: "objective",
	}
}

// NewVisionGetOperation creates an EntityGetOperation for visions.
func NewVisionGetOperation(visionStorage storage.VisionStorage) EntityGetOperation {
	return &entityGetOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (FrontmatterEntity, error) {
			return visionStorage.FindVisionByName(ctx, vaultPath, name)
		},
		entityType: "vision",
	}
}

// NewTopicGetOperation creates an EntityGetOperation for topics.
func NewTopicGetOperation(topicStorage storage.TopicStorage) EntityGetOperation {
	return &entityGetOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (FrontmatterEntity, error) {
			return topicStorage.FindTopicByName(ctx, vaultPath, name)
		},
		entityType: "topic",
	}
}

// EntitySetOperation sets a single frontmatter field value on an entity.
//
//counterfeiter:generate -o ../../mocks/entity-set-operation.go --fake-name EntitySetOperation . EntitySetOperation
type EntitySetOperation interface {
	Execute(
		ctx context.Context,
		vaultPath, entityName, key, value, reason, gateSuccessor, actor string,
	) error
}

type goalSetOperation struct {
	goalStorage     storage.GoalStorage
	currentDateTime libtime.CurrentDateTime
	sessionHost     domain.SessionHost
}

// Execute sets the value of a frontmatter field on the named goal.
func (o *goalSetOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value, reason, gateSuccessor, actor string,
) error {
	goal, err := o.goalStorage.FindGoalByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find goal")
	}

	// Read the owner before any mutation: the append below must record the id
	// that SetField is about to overwrite.
	previous := goal.ClaudeSessionID()

	// Refuse a non-empty blocked_by before anything is mutated — see
	// blockedBySetRefusal. Nothing below runs on this path, so the goal file
	// stays byte-identical.
	if err := blockedBySetRefusal(ctx, "goal", entityName, key, value); err != nil {
		return err
	}

	// Refuse replacing a populated themes, objectives or topics list with a
	// scalar before any mutation.
	if err := populatedListSetRefusal(
		ctx, "goal", entityName, key, value, goalListFieldCurrent(goal, key),
	); err != nil {
		return err
	}

	// Refuse a direct provenance write before anything is mutated — see
	// flagProvenanceSetRefusal. Nothing below runs on this path, so the goal file
	// stays byte-identical.
	if err := flagProvenanceSetRefusal(ctx, "goal", entityName, key); err != nil {
		return err
	}

	// Refuse a direct todo -> planning move before anything is mutated — see
	// goalTodoPlanningSetRefusal. Nothing below runs on this path, so the goal
	// file stays byte-identical.
	if err := goalTodoPlanningSetRefusal(ctx, goal, entityName, key, value); err != nil {
		return err
	}

	// One-step close-out: when this invocation sets a close-out goal status,
	// persist reason and successor first so both land in a single WriteGoal.
	if err := writeGoalCloseOutFieldsIfCloseOut(ctx, goal, key, value, reason, gateSuccessor); err != nil {
		return err
	}

	// The displaced owner must be appended before SetField overwrites it, so the
	// single WriteGoal below persists the new id and the recorded outgoing id
	// together.
	if displacesSessionOwner(key, previous, value) {
		goal.AppendMetricsSession(domain.MetricsSession{
			SessionID: previous,
			StartedAt: libtime.DateOrDateTime(o.currentDateTime.Now().Time()),
		})
	}

	// Flag provenance is composed onto the same map as the flag itself, so the
	// single WriteGoal below persists all three keys together and no reader can
	// observe a flag without its writer. The refusal for a blank actor leaves the
	// file byte-identical because it runs before any mutation. The status
	// promotion is composed onto the same map too, so it lands in that same write.
	if key == "flag" {
		if err := writeFlagProvenance(
			ctx, &goal.FrontmatterMap,
			value, actor, "goal", entityName, o.currentDateTime,
		); err != nil {
			return err
		}
		promoteStatusOnFlag(&goal.FrontmatterMap, value)
	}

	if err := goal.SetField(ctx, key, value); err != nil {
		if key == "status" && strings.Contains(err.Error(), "missing close-out field(s)") {
			err = errors.Errorf(
				ctx,
				"%s\nTry: vault-cli goal set \"%s\" status %s --reason \"<text>\" --gate-successor \"<successor|none>\"",
				err.Error(),
				entityName,
				value,
			)
		}
		return errors.Wrap(ctx, err, fmt.Sprintf("set field %q", key))
	}
	stampSessionHost(&goal.FrontmatterMap, key, previous, o.sessionHost)
	if err := o.goalStorage.WriteGoal(ctx, goal); err != nil {
		return errors.Wrap(ctx, err, "write goal")
	}
	return nil
}

// displacesSessionOwner reports whether a claude_session_id write replaces a
// real owner and therefore must append the outgoing id to metrics_sessions.
//
// The exit and close paths resolve a session by matching claude_session_id or
// any metrics_sessions entry, so a displaced owner has to stay on the page or it
// can never be resolved again. It returns true only when all hold:
//
//   - the key is claude_session_id;
//   - the stored value is non-empty;
//   - the new value is non-empty — blanking the stamp dismisses a dead pointer
//     rather than recording a take-over (this deliberately differs from the task
//     path, where set "" records the id being cleared);
//   - the stored value parses as a uuid;
//   - the stored value differs from the new one.
//
// The uuid clause exists because a non-uuid stored value is a session display
// name, and the only writer that replaces one is vault-ui's name -> uuid resolve,
// which rewrites the same session under its real id; recording that would be a
// bogus take-over. The accepted cost: a take-over from a page stamped with
// another session's display name records nothing, because that stamp names no
// resolvable session.
func displacesSessionOwner(key, previous, value string) bool {
	if key != "claude_session_id" || previous == "" || value == "" || previous == value {
		return false
	}
	if _, err := uuid.Parse(previous); err != nil {
		return false
	}
	return true
}

// NewGoalSetOperation creates an EntitySetOperation for goals.
func NewGoalSetOperation(
	goalStorage storage.GoalStorage,
	currentDateTime libtime.CurrentDateTime,
	sessionHost domain.SessionHost,
) EntitySetOperation {
	return &goalSetOperation{
		goalStorage:     goalStorage,
		currentDateTime: currentDateTime,
		sessionHost:     sessionHost,
	}
}

// writeGoalCloseOutFieldsIfCloseOut writes the one-step close-out fields when
// the target goal status is a close-out (aborted or completed), returning the
// first write error. Fields are written only when provided; non-close-out
// targets never receive them.
//
// A close-out also writes the terminal phase (phase: done) in the same
// in-memory mutation as the close-out fields, so the caller's single WriteGoal
// persists status, phase and fields together. It does nothing for a non-status
// key or a non-terminal status value: the function is called for every
// `goal set`, and only a status write may move the phase.
func writeGoalCloseOutFieldsIfCloseOut(
	ctx context.Context,
	goal *domain.Goal,
	key, value, reason, gateSuccessor string,
) error {
	if key != "status" {
		return nil
	}
	target := domain.GoalStatus(value)
	if target != domain.GoalStatusAborted && target != domain.GoalStatusCompleted {
		return nil
	}
	if reason != "" {
		if err := goal.SetField(ctx, "aborted_reason", reason); err != nil {
			return errors.Wrap(ctx, err, "set aborted_reason")
		}
	}
	if gateSuccessor != "" {
		if err := goal.SetField(ctx, "gate_successor", gateSuccessor); err != nil {
			return errors.Wrap(ctx, err, "set gate_successor")
		}
	}
	goal.SetPhase(domain.GoalPhaseDone.Ptr())
	return nil
}

type themeSetOperation struct {
	themeStorage storage.ThemeStorage
}

// Execute sets the value of a frontmatter field on the named theme.
func (o *themeSetOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value, reason, gateSuccessor, _ string,
) error {
	theme, err := o.themeStorage.FindThemeByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find theme")
	}
	if err := theme.SetField(ctx, key, value); err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("set field %q", key))
	}
	if err := o.themeStorage.WriteTheme(ctx, theme); err != nil {
		return errors.Wrap(ctx, err, "write theme")
	}
	return nil
}

// NewThemeSetOperation creates an EntitySetOperation for themes.
func NewThemeSetOperation(themeStorage storage.ThemeStorage) EntitySetOperation {
	return &themeSetOperation{themeStorage: themeStorage}
}

type objectiveSetOperation struct {
	objectiveStorage storage.ObjectiveStorage
}

// Execute sets the value of a frontmatter field on the named objective.
func (o *objectiveSetOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value, reason, gateSuccessor, _ string,
) error {
	objective, err := o.objectiveStorage.FindObjectiveByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find objective")
	}
	// Refuse replacing a populated themes list with a scalar before any mutation.
	// Only themes is an objective list field, so any other key (a custom key
	// named objectives or topics included) passes with a nil current value.
	if key == "themes" {
		if err := populatedListSetRefusal(
			ctx, "objective", entityName, key, value, objective.Themes(),
		); err != nil {
			return err
		}
	}
	if err := objective.SetField(ctx, key, value); err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("set field %q", key))
	}
	if err := o.objectiveStorage.WriteObjective(ctx, objective); err != nil {
		return errors.Wrap(ctx, err, "write objective")
	}
	return nil
}

// NewObjectiveSetOperation creates an EntitySetOperation for objectives.
func NewObjectiveSetOperation(objectiveStorage storage.ObjectiveStorage) EntitySetOperation {
	return &objectiveSetOperation{objectiveStorage: objectiveStorage}
}

type visionSetOperation struct {
	visionStorage storage.VisionStorage
}

// Execute sets the value of a frontmatter field on the named vision.
func (o *visionSetOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value, reason, gateSuccessor, _ string,
) error {
	vision, err := o.visionStorage.FindVisionByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find vision")
	}
	if err := vision.SetField(ctx, key, value); err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("set field %q", key))
	}
	if err := o.visionStorage.WriteVision(ctx, vision); err != nil {
		return errors.Wrap(ctx, err, "write vision")
	}
	return nil
}

// NewVisionSetOperation creates an EntitySetOperation for visions.
func NewVisionSetOperation(visionStorage storage.VisionStorage) EntitySetOperation {
	return &visionSetOperation{visionStorage: visionStorage}
}

type topicSetOperation struct {
	topicStorage    storage.TopicStorage
	currentDateTime libtime.CurrentDateTime
	sessionHost     domain.SessionHost
}

// Execute sets the value of a frontmatter field on the named topic.
//
// reason and gateSuccessor are part of the frozen EntitySetOperation signature but
// carry no meaning for topics: there is no blocked_by list contract and no close-out
// status, so neither is consulted here. actor is consulted only for the "flag"
// key, where it is recorded as flag_set_by.
func (o *topicSetOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value, reason, gateSuccessor, actor string,
) error {
	topic, err := o.topicStorage.FindTopicByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find topic")
	}

	// Refuse a direct provenance write before anything is mutated — see
	// flagProvenanceSetRefusal. Nothing below runs on this path, so the topic
	// file stays byte-identical.
	if err := flagProvenanceSetRefusal(ctx, "topic", entityName, key); err != nil {
		return err
	}

	// Refuse replacing a populated themes list with a scalar before any mutation.
	// Only themes is a topic list field, so any other key (a custom key named
	// objectives or topics included) passes with a nil current value.
	if key == "themes" {
		if err := populatedListSetRefusal(
			ctx, "topic", entityName, key, value, topic.Themes(),
		); err != nil {
			return err
		}
	}

	// Read the owner before any mutation: the append below must record the id
	// that SetField is about to overwrite. TopicFrontmatter has no dedicated
	// accessor, so this is the same raw read persistTopicSessionID uses.
	previous := topic.GetField("claude_session_id")

	// Refuse a direct todo -> planning move before anything is mutated — see
	// topicTodoPlanningSetRefusal. Nothing below runs on this path, so the topic
	// file stays byte-identical.
	if err := topicTodoPlanningSetRefusal(ctx, topic, entityName, key, value); err != nil {
		return err
	}

	// The displaced owner must be appended before SetField overwrites it, so the
	// single WriteTopic below persists the new id and the recorded outgoing id
	// together.
	if displacesSessionOwner(key, previous, value) {
		topic.AppendMetricsSession(domain.MetricsSession{
			SessionID: previous,
			StartedAt: libtime.DateOrDateTime(o.currentDateTime.Now().Time()),
		})
	}

	// Flag provenance is composed onto the same map as the flag itself, so the
	// single WriteTopic below persists all three keys together. A blank actor
	// is refused before any mutation, leaving the file byte-identical.
	if key == "flag" {
		if err := writeFlagProvenance(
			ctx, &topic.FrontmatterMap,
			value, actor, "topic", entityName, o.currentDateTime,
		); err != nil {
			return err
		}
	}

	if err := topic.SetField(ctx, key, value); err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("set field %q", key))
	}
	stampSessionHost(&topic.FrontmatterMap, key, previous, o.sessionHost)
	if err := o.topicStorage.WriteTopic(ctx, topic); err != nil {
		return errors.Wrap(ctx, err, "write topic")
	}
	return nil
}

// NewTopicSetOperation creates an EntitySetOperation for topics.
func NewTopicSetOperation(
	topicStorage storage.TopicStorage,
	currentDateTime libtime.CurrentDateTime,
	sessionHost domain.SessionHost,
) EntitySetOperation {
	return &topicSetOperation{
		topicStorage:    topicStorage,
		currentDateTime: currentDateTime,
		sessionHost:     sessionHost,
	}
}

// goalTodoPlanningSetRefusal returns an error when a `goal set` invocation would
// move a goal out of the operator's approval inbox by setting the phase to
// planning.
//
// "todo" is the operator's approval inbox. Leaving it is the operator's approval
// and is performed by `vault-cli goal approve`, which records approved_by and
// approved_at in the same write. `goal set <name> phase planning` writes the
// field and nothing else, leaving the row at planning with no evidence that
// anyone approved it. The refusal closes that route.
//
// The guard is deliberately one (field, value, current-phase) combination: key
// "phase", the canonical value "planning", and a current phase of "todo". A goal
// with no phase key is exempt — an absent phase does not mean todo. Every other
// target phase, every non-phase key and every unknown phase value keep their
// existing behaviour; an unknown value is still rejected by setPhaseField.
//
// Nothing is written on the refusal path: the check runs before any mutation, so
// the file on disk is byte-identical.
func goalTodoPlanningSetRefusal(
	ctx context.Context,
	goal *domain.Goal,
	goalName, key, value string,
) error {
	if key != "phase" {
		return nil
	}
	if domain.GoalPhase(value) != domain.GoalPhasePlanning {
		return nil
	}
	current := goal.Phase()
	if current == nil || *current != domain.GoalPhaseTodo {
		return nil
	}
	return errors.Errorf(
		ctx,
		"refusing to set phase %q on goal %q: the goal is at phase %q, the operator's approval inbox. Leaving it is the operator's approval and is performed by `vault-cli goal approve %q`, which records approved_by and approved_at in the same write",
		domain.GoalPhasePlanning,
		goalName,
		string(domain.GoalPhaseTodo),
		goalName,
	)
}

// topicTodoPlanningSetRefusal is the topic arm of goalTodoPlanningSetRefusal:
// the same single (field, value, current-phase) triple, the same exemption for a
// missing phase key, and the same byte-identical refusal path.
func topicTodoPlanningSetRefusal(
	ctx context.Context,
	topic *domain.Topic,
	topicName, key, value string,
) error {
	if key != "phase" {
		return nil
	}
	if domain.TopicPhase(value) != domain.TopicPhasePlanning {
		return nil
	}
	current := topic.Phase()
	if current == nil || *current != domain.TopicPhaseTodo {
		return nil
	}
	return errors.Errorf(
		ctx,
		"refusing to set phase %q on topic %q: the topic is at phase %q, the operator's approval inbox. Leaving it is the operator's approval and is performed by `vault-cli topic approve %q`, which records approved_by and approved_at in the same write",
		domain.TopicPhasePlanning,
		topicName,
		string(domain.TopicPhaseTodo),
		topicName,
	)
}

// EntityClearOperation clears a single frontmatter field value on an entity.
//
//counterfeiter:generate -o ../../mocks/entity-clear-operation.go --fake-name EntityClearOperation . EntityClearOperation
type EntityClearOperation interface {
	Execute(ctx context.Context, vaultPath, entityName, key string) error
}

type goalClearOperation struct {
	goalStorage storage.GoalStorage
}

// Execute clears the value of a frontmatter field on the named goal.
func (o *goalClearOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key string,
) error {
	goal, err := o.goalStorage.FindGoalByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find goal")
	}
	goal.ClearField(key)
	if err := o.goalStorage.WriteGoal(ctx, goal); err != nil {
		return errors.Wrap(ctx, err, "write goal")
	}
	return nil
}

// NewGoalClearOperation creates an EntityClearOperation for goals.
func NewGoalClearOperation(goalStorage storage.GoalStorage) EntityClearOperation {
	return &goalClearOperation{goalStorage: goalStorage}
}

type themeClearOperation struct {
	themeStorage storage.ThemeStorage
}

// Execute clears the value of a frontmatter field on the named theme.
func (o *themeClearOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key string,
) error {
	theme, err := o.themeStorage.FindThemeByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find theme")
	}
	theme.ClearField(key)
	if err := o.themeStorage.WriteTheme(ctx, theme); err != nil {
		return errors.Wrap(ctx, err, "write theme")
	}
	return nil
}

// NewThemeClearOperation creates an EntityClearOperation for themes.
func NewThemeClearOperation(themeStorage storage.ThemeStorage) EntityClearOperation {
	return &themeClearOperation{themeStorage: themeStorage}
}

type objectiveClearOperation struct {
	objectiveStorage storage.ObjectiveStorage
}

// Execute clears the value of a frontmatter field on the named objective.
func (o *objectiveClearOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key string,
) error {
	objective, err := o.objectiveStorage.FindObjectiveByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find objective")
	}
	objective.ClearField(key)
	if err := o.objectiveStorage.WriteObjective(ctx, objective); err != nil {
		return errors.Wrap(ctx, err, "write objective")
	}
	return nil
}

// NewObjectiveClearOperation creates an EntityClearOperation for objectives.
func NewObjectiveClearOperation(objectiveStorage storage.ObjectiveStorage) EntityClearOperation {
	return &objectiveClearOperation{objectiveStorage: objectiveStorage}
}

type visionClearOperation struct {
	visionStorage storage.VisionStorage
}

// Execute clears the value of a frontmatter field on the named vision.
func (o *visionClearOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key string,
) error {
	vision, err := o.visionStorage.FindVisionByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find vision")
	}
	vision.ClearField(key)
	if err := o.visionStorage.WriteVision(ctx, vision); err != nil {
		return errors.Wrap(ctx, err, "write vision")
	}
	return nil
}

// NewVisionClearOperation creates an EntityClearOperation for visions.
func NewVisionClearOperation(visionStorage storage.VisionStorage) EntityClearOperation {
	return &visionClearOperation{visionStorage: visionStorage}
}

type topicClearOperation struct {
	topicStorage storage.TopicStorage
}

// Execute clears the value of a frontmatter field on the named topic.
func (o *topicClearOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key string,
) error {
	topic, err := o.topicStorage.FindTopicByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find topic")
	}
	topic.ClearField(key)
	if err := o.topicStorage.WriteTopic(ctx, topic); err != nil {
		return errors.Wrap(ctx, err, "write topic")
	}
	return nil
}

// NewTopicClearOperation creates an EntityClearOperation for topics.
func NewTopicClearOperation(topicStorage storage.TopicStorage) EntityClearOperation {
	return &topicClearOperation{topicStorage: topicStorage}
}

// EntityListAddOperation appends a value to a list frontmatter field on an entity.
//
//counterfeiter:generate -o ../../mocks/entity-list-add-operation.go --fake-name EntityListAddOperation . EntityListAddOperation
type EntityListAddOperation interface {
	Execute(ctx context.Context, vaultPath, entityName, field, value string) error
}

// EntityListRemoveOperation removes a value from a list frontmatter field on an entity.
//
//counterfeiter:generate -o ../../mocks/entity-list-remove-operation.go --fake-name EntityListRemoveOperation . EntityListRemoveOperation
type EntityListRemoveOperation interface {
	Execute(ctx context.Context, vaultPath, entityName, field, value string) error
}

// knownGoalScalarFields are goal fields that hold a scalar (not a list).
var knownGoalScalarFields = map[string]bool{
	"status": true, "page_type": true, "theme": true, "priority": true,
	"assignee": true, "start_date": true, "target_date": true,
	"completed": true, "defer_date": true, "flag": true, "running": true,
}

type goalTagsListOperation struct {
	goalStorage storage.GoalStorage
	mode        string // "add" or "remove"
}

func (o *goalTagsListOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value string,
) error {
	goal, err := o.goalStorage.FindGoalByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find goal")
	}
	if knownGoalScalarFields[key] {
		return errors.Errorf(ctx, "not a list field: %q", key)
	}
	if !listFieldAllowed("goal", o.mode, key) {
		return unknownListFieldError(ctx, "goal", o.mode, key)
	}

	if key == "blocked_by" {
		if err := blockedByAppendRefusal(ctx, "goal", entityName, goal.Get("blocked_by")); err != nil {
			return err
		}
	}

	updated, err := applyListMutation(ctx, goalListFieldCurrent(goal, key), value, o.mode)
	if err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("%s field %q", o.mode, key))
	}

	setGoalListField(goal, key, updated)
	if err := o.goalStorage.WriteGoal(ctx, goal); err != nil {
		return errors.Wrap(ctx, err, "write goal")
	}
	return nil
}

// goalListFieldCurrent reads the named list field from the goal.
func goalListFieldCurrent(goal *domain.Goal, key string) []string {
	switch key {
	case "tags":
		return goal.Tags()
	case "blocked_by":
		return goal.BlockedBy()
	case "topics":
		return goal.Topics()
	case "themes":
		return goal.Themes()
	case "objectives":
		return goal.Objectives()
	default:
		return nil
	}
}

// setGoalListField writes the named list field on the goal.
func setGoalListField(goal *domain.Goal, key string, values []string) {
	switch key {
	case "tags":
		goal.SetTags(values)
	case "blocked_by":
		goal.SetBlockedBy(values)
	case "topics":
		goal.SetTopics(values)
	case "themes":
		goal.SetThemes(values)
	case "objectives":
		goal.SetObjectives(values)
	}
}

// NewGoalListAddOperation creates an EntityListAddOperation for goals.
func NewGoalListAddOperation(goalStorage storage.GoalStorage) EntityListAddOperation {
	return &goalTagsListOperation{goalStorage: goalStorage, mode: "add"}
}

// NewGoalListRemoveOperation creates an EntityListRemoveOperation for goals.
func NewGoalListRemoveOperation(goalStorage storage.GoalStorage) EntityListRemoveOperation {
	return &goalTagsListOperation{goalStorage: goalStorage, mode: "remove"}
}

// knownThemeScalarFields are theme fields that hold a scalar (not a list).
var knownThemeScalarFields = map[string]bool{
	"status": true, "page_type": true, "priority": true,
	"assignee": true, "start_date": true, "target_date": true,
}

type themeTagsListOperation struct {
	themeStorage storage.ThemeStorage
	mode         string
}

//nolint:dupl // each entity has its own storage interface and typed accessors.
func (o *themeTagsListOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value string,
) error {
	theme, err := o.themeStorage.FindThemeByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find theme")
	}
	if knownThemeScalarFields[key] {
		return errors.Errorf(ctx, "not a list field: %q", key)
	}
	if !listFieldAllowed("theme", o.mode, key) {
		return unknownListFieldError(ctx, "theme", o.mode, key)
	}
	current := theme.Tags()
	updated, err := applyListMutation(ctx, current, value, o.mode)
	if err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("%s field %q", o.mode, key))
	}
	theme.SetTags(updated)
	if err := o.themeStorage.WriteTheme(ctx, theme); err != nil {
		return errors.Wrap(ctx, err, "write theme")
	}
	return nil
}

// NewThemeListAddOperation creates an EntityListAddOperation for themes.
func NewThemeListAddOperation(themeStorage storage.ThemeStorage) EntityListAddOperation {
	return &themeTagsListOperation{themeStorage: themeStorage, mode: "add"}
}

// NewThemeListRemoveOperation creates an EntityListRemoveOperation for themes.
func NewThemeListRemoveOperation(themeStorage storage.ThemeStorage) EntityListRemoveOperation {
	return &themeTagsListOperation{themeStorage: themeStorage, mode: "remove"}
}

// knownObjectiveScalarFields are objective fields that hold a scalar (not a list).
var knownObjectiveScalarFields = map[string]bool{
	"status": true, "page_type": true, "priority": true,
	"assignee": true, "start_date": true, "target_date": true, "completed": true,
}

type objectiveTagsListOperation struct {
	objectiveStorage storage.ObjectiveStorage
	mode             string
}

//nolint:dupl // each entity has its own storage interface and typed accessors.
func (o *objectiveTagsListOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value string,
) error {
	objective, err := o.objectiveStorage.FindObjectiveByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find objective")
	}
	if knownObjectiveScalarFields[key] {
		return errors.Errorf(ctx, "not a list field: %q", key)
	}
	if !listFieldAllowed("objective", o.mode, key) {
		return unknownListFieldError(ctx, "objective", o.mode, key)
	}
	current := objective.Tags()
	if key == "themes" {
		current = objective.Themes()
	}
	updated, err := applyListMutation(ctx, current, value, o.mode)
	if err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("%s field %q", o.mode, key))
	}
	if key == "themes" {
		objective.SetThemes(updated)
	} else {
		objective.SetTags(updated)
	}
	if err := o.objectiveStorage.WriteObjective(ctx, objective); err != nil {
		return errors.Wrap(ctx, err, "write objective")
	}
	return nil
}

// NewObjectiveListAddOperation creates an EntityListAddOperation for objectives.
func NewObjectiveListAddOperation(
	objectiveStorage storage.ObjectiveStorage,
) EntityListAddOperation {
	return &objectiveTagsListOperation{objectiveStorage: objectiveStorage, mode: "add"}
}

// NewObjectiveListRemoveOperation creates an EntityListRemoveOperation for objectives.
func NewObjectiveListRemoveOperation(
	objectiveStorage storage.ObjectiveStorage,
) EntityListRemoveOperation {
	return &objectiveTagsListOperation{objectiveStorage: objectiveStorage, mode: "remove"}
}

// knownVisionScalarFields are vision fields that hold a scalar (not a list).
var knownVisionScalarFields = map[string]bool{
	"status": true, "page_type": true, "priority": true, "assignee": true,
}

type visionTagsListOperation struct {
	visionStorage storage.VisionStorage
	mode          string
}

//nolint:dupl // each entity has its own storage interface and typed accessors.
func (o *visionTagsListOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value string,
) error {
	vision, err := o.visionStorage.FindVisionByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find vision")
	}
	if knownVisionScalarFields[key] {
		return errors.Errorf(ctx, "not a list field: %q", key)
	}
	if !listFieldAllowed("vision", o.mode, key) {
		return unknownListFieldError(ctx, "vision", o.mode, key)
	}
	current := vision.Tags()
	updated, err := applyListMutation(ctx, current, value, o.mode)
	if err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("%s field %q", o.mode, key))
	}
	vision.SetTags(updated)
	if err := o.visionStorage.WriteVision(ctx, vision); err != nil {
		return errors.Wrap(ctx, err, "write vision")
	}
	return nil
}

// NewVisionListAddOperation creates an EntityListAddOperation for visions.
func NewVisionListAddOperation(visionStorage storage.VisionStorage) EntityListAddOperation {
	return &visionTagsListOperation{visionStorage: visionStorage, mode: "add"}
}

// NewVisionListRemoveOperation creates an EntityListRemoveOperation for visions.
func NewVisionListRemoveOperation(visionStorage storage.VisionStorage) EntityListRemoveOperation {
	return &visionTagsListOperation{visionStorage: visionStorage, mode: "remove"}
}

// knownTopicScalarFields are topic fields that hold a scalar (not a list).
var knownTopicScalarFields = map[string]bool{
	"status": true, "page_type": true, "phase": true,
	"assignee": true, "defer_date": true, "claude_session_id": true, "claude_session_host": true,
	"flag": true, "running": true,
}

type topicTagsListOperation struct {
	topicStorage storage.TopicStorage
	mode         string
}

// Execute applies the list operation (add or remove) to the named field on the topic.
//
//nolint:dupl // each entity has its own storage interface and typed accessors.
func (o *topicTagsListOperation) Execute(
	ctx context.Context,
	vaultPath, entityName, key, value string,
) error {
	topic, err := o.topicStorage.FindTopicByName(ctx, vaultPath, entityName)
	if err != nil {
		return errors.Wrap(ctx, err, "find topic")
	}
	if knownTopicScalarFields[key] {
		return errors.Errorf(ctx, "not a list field: %q", key)
	}
	if !listFieldAllowed("topic", o.mode, key) {
		return unknownListFieldError(ctx, "topic", o.mode, key)
	}
	current := topic.Tags()
	if key == "themes" {
		current = topic.Themes()
	}
	updated, err := applyListMutation(ctx, current, value, o.mode)
	if err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("%s field %q", o.mode, key))
	}
	if key == "themes" {
		topic.SetThemes(updated)
	} else {
		topic.SetTags(updated)
	}
	if err := o.topicStorage.WriteTopic(ctx, topic); err != nil {
		return errors.Wrap(ctx, err, "write topic")
	}
	return nil
}

// NewTopicListAddOperation creates an EntityListAddOperation for topics.
func NewTopicListAddOperation(topicStorage storage.TopicStorage) EntityListAddOperation {
	return &topicTagsListOperation{topicStorage: topicStorage, mode: "add"}
}

// NewTopicListRemoveOperation creates an EntityListRemoveOperation for topics.
func NewTopicListRemoveOperation(topicStorage storage.TopicStorage) EntityListRemoveOperation {
	return &topicTagsListOperation{topicStorage: topicStorage, mode: "remove"}
}

// NewTaskListAddOperation creates an EntityListAddOperation for tasks.
func NewTaskListAddOperation(taskStorage storage.TaskStorage) EntityListAddOperation {
	return &taskListOperation{
		taskStorage: taskStorage,
		mode:        "add",
	}
}

// NewTaskListRemoveOperation creates an EntityListRemoveOperation for tasks.
func NewTaskListRemoveOperation(taskStorage storage.TaskStorage) EntityListRemoveOperation {
	return &taskListOperation{
		taskStorage: taskStorage,
		mode:        "remove",
	}
}

// taskListOperation implements list add/remove for Task entities using typed accessors.
// It avoids the reflection-based fieldByYAMLTag approach since Task no longer has YAML tags.
type taskListOperation struct {
	taskStorage storage.TaskStorage
	mode        string // "add" or "remove"
}

// knownTaskScalarFields are task fields that hold a scalar (not a list).
var knownTaskScalarFields = map[string]bool{
	"status": true, "page_type": true, "priority": true, "assignee": true,
	"defer_date": true, "planned_date": true, "due_date": true,
	"phase": true, "claude_session_id": true, "claude_session_host": true, "recurring": true,
	"last_completed": true, "last_completed_date": true, "completed_date": true,
	"created_date": true, "task_identifier": true, "flag": true, "running": true,
}

// Execute applies the list operation (add or remove) to the named field on the task.
func (o *taskListOperation) Execute(
	ctx context.Context,
	vaultPath, taskName, key, value string,
) error {
	task, err := o.taskStorage.FindTaskByName(ctx, vaultPath, taskName)
	if err != nil {
		return errors.Wrap(ctx, err, "find task")
	}

	if err := metricsSessionsWriteRefusal(ctx, taskName, key); err != nil {
		return err
	}

	if knownTaskScalarFields[key] {
		return errors.Errorf(ctx, "not a list field: %q", key)
	}
	if o.mode == "add" {
		if err := taskTopicsAddRefusal(ctx, taskName, key); err != nil {
			return err
		}
	}
	if !listFieldAllowed("task", o.mode, key) {
		return unknownListFieldError(ctx, "task", o.mode, key)
	}

	if key == "blocked_by" {
		if err := blockedByAppendRefusal(ctx, "task", taskName, task.Get("blocked_by")); err != nil {
			return err
		}
	}

	updated, err := applyListMutation(ctx, taskListFieldCurrent(task, key), value, o.mode)
	if err != nil {
		return errors.Wrap(ctx, err, fmt.Sprintf("%s field %q", o.mode, key))
	}

	setTaskListField(task, key, updated)
	if err := o.taskStorage.WriteTask(ctx, vaultPath, task); err != nil {
		return errors.Wrap(ctx, err, "write task")
	}
	return nil
}

// taskListFieldCurrent reads the named list field from the task.
func taskListFieldCurrent(task *domain.Task, key string) []string {
	switch key {
	case "goals":
		return task.Goals()
	case "tags":
		return task.Tags()
	case "blocked_by":
		return task.BlockedBy()
	case "themes":
		return task.Themes()
	case "objectives":
		return task.Objectives()
	case "topics":
		return task.Topics()
	default:
		return nil
	}
}

// setTaskListField writes the named list field on the task.
func setTaskListField(task *domain.Task, key string, values []string) {
	switch key {
	case "goals":
		task.SetGoals(values)
	case "tags":
		task.SetTags(values)
	case "blocked_by":
		task.SetBlockedBy(values)
	case "themes":
		task.SetThemes(values)
	case "objectives":
		task.SetObjectives(values)
	case "topics":
		task.SetTopics(values)
	}
}

// applyListMutation adds or removes a value from a string slice.
// For mode "add": appends value; returns error if already present.
// For mode "remove": filters out value; returns error if not found.
func applyListMutation(
	ctx context.Context,
	current []string,
	value, mode string,
) ([]string, error) {
	switch mode {
	case "add":
		for _, v := range current {
			if v == value {
				return nil, errors.Errorf(ctx, "value %q already exists in list", value)
			}
		}
		return append(current, value), nil
	case "remove":
		result := make([]string, 0, len(current))
		found := false
		for _, v := range current {
			if v == value {
				found = true
				continue
			}
			result = append(result, v)
		}
		if !found {
			return nil, errors.Errorf(ctx, "value %q not found in list", value)
		}
		return result, nil
	default:
		return current, nil
	}
}

// EntityShowResult is the structured result from EntityShowOperation.
type EntityShowResult struct {
	Name       string            `json:"name"`
	FilePath   string            `json:"file_path"`
	Vault      string            `json:"vault"`
	Fields     map[string]string `json:"fields"`
	FieldOrder []string          `json:"field_order,omitempty"`
	Content    string            `json:"content"`
}

// EntityShowOperation returns full detail for a single entity.
//
//counterfeiter:generate -o ../../mocks/entity-show-operation.go --fake-name EntityShowOperation . EntityShowOperation
type EntityShowOperation interface {
	Execute(ctx context.Context, vaultPath, vaultName, entityName string) (EntityShowResult, error)
}

type entityShowOperation struct {
	findFn     func(ctx context.Context, vaultPath, name string) (any, error)
	entityType string
}

// Execute finds an entity by name and returns its full detail.
func (o *entityShowOperation) Execute(
	ctx context.Context,
	vaultPath, vaultName, entityName string,
) (EntityShowResult, error) {
	entity, err := o.findFn(ctx, vaultPath, entityName)
	if err != nil {
		return EntityShowResult{}, errors.Wrap(ctx, err, fmt.Sprintf("find %s", o.entityType))
	}

	fields := make(map[string]string)
	var fieldOrder []string
	var nameVal, filePathVal, contentVal string

	switch e := entity.(type) {
	case *domain.Goal:
		nameVal = e.Name
		filePathVal = e.FilePath
		contentVal = string(e.Content)
		for _, k := range e.Keys() {
			fields[k] = e.GetField(k)
			fieldOrder = append(fieldOrder, k)
		}
	case *domain.Theme:
		nameVal = e.Name
		filePathVal = e.FilePath
		contentVal = string(e.Content)
		for _, k := range e.Keys() {
			fields[k] = e.GetField(k)
			fieldOrder = append(fieldOrder, k)
		}
	case *domain.Objective:
		nameVal = e.Name
		filePathVal = e.FilePath
		contentVal = string(e.Content)
		for _, k := range e.Keys() {
			fields[k] = e.GetField(k)
			fieldOrder = append(fieldOrder, k)
		}
	case *domain.Vision:
		nameVal = e.Name
		filePathVal = e.FilePath
		contentVal = string(e.Content)
		for _, k := range e.Keys() {
			fields[k] = e.GetField(k)
			fieldOrder = append(fieldOrder, k)
		}
	case *domain.Topic:
		nameVal = e.Name
		filePathVal = e.FilePath
		contentVal = string(e.Content)
		for _, k := range e.Keys() {
			fields[k] = e.GetField(k)
			fieldOrder = append(fieldOrder, k)
		}
	default:
		return EntityShowResult{}, errors.Errorf(ctx, "unsupported entity type %T", entity)
	}

	return EntityShowResult{
		Name:       nameVal,
		FilePath:   filePathVal,
		Vault:      vaultName,
		Fields:     fields,
		FieldOrder: fieldOrder,
		Content:    contentVal,
	}, nil
}

// NewGoalShowOperation creates an EntityShowOperation for goals.
func NewGoalShowOperation(goalStorage storage.GoalStorage) EntityShowOperation {
	return &entityShowOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (any, error) {
			return goalStorage.FindGoalByName(ctx, vaultPath, name)
		},
		entityType: "goal",
	}
}

// NewThemeShowOperation creates an EntityShowOperation for themes.
func NewThemeShowOperation(themeStorage storage.ThemeStorage) EntityShowOperation {
	return &entityShowOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (any, error) {
			return themeStorage.FindThemeByName(ctx, vaultPath, name)
		},
		entityType: "theme",
	}
}

// NewObjectiveShowOperation creates an EntityShowOperation for objectives.
func NewObjectiveShowOperation(objectiveStorage storage.ObjectiveStorage) EntityShowOperation {
	return &entityShowOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (any, error) {
			return objectiveStorage.FindObjectiveByName(ctx, vaultPath, name)
		},
		entityType: "objective",
	}
}

// NewVisionShowOperation creates an EntityShowOperation for visions.
func NewVisionShowOperation(visionStorage storage.VisionStorage) EntityShowOperation {
	return &entityShowOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (any, error) {
			return visionStorage.FindVisionByName(ctx, vaultPath, name)
		},
		entityType: "vision",
	}
}

// NewTopicShowOperation creates an EntityShowOperation for topics.
func NewTopicShowOperation(topicStorage storage.TopicStorage) EntityShowOperation {
	return &entityShowOperation{
		findFn: func(ctx context.Context, vaultPath, name string) (any, error) {
			return topicStorage.FindTopicByName(ctx, vaultPath, name)
		},
		entityType: "topic",
	}
}
