// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ops_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/vault/mocks"
	"github.com/bborbe/vault/pkg/domain"
	"github.com/bborbe/vault/pkg/ops"
	"github.com/bborbe/vault/pkg/storage"
)

const listFieldBody = "# Body\n\nbody line\n"

func newListFieldVault() (string, *storage.Config) {
	vaultPath, err := os.MkdirTemp("", "vault-list-field-*")
	Expect(err).To(BeNil())

	cfg := &storage.Config{
		TasksDir:      "24 Tasks",
		GoalsDir:      "23 Goals",
		TopicsDir:     "25 Topics",
		ThemesDir:     "21 Themes",
		ObjectivesDir: "22 Objectives",
		VisionDir:     "20 Vision",
	}
	for _, dir := range []string{
		cfg.TasksDir, cfg.GoalsDir, cfg.TopicsDir,
		cfg.ThemesDir, cfg.ObjectivesDir, cfg.VisionDir,
	} {
		Expect(os.MkdirAll(filepath.Join(vaultPath, dir), 0755)).To(Succeed())
	}
	return vaultPath, cfg
}

func listFieldFixture(pageType, extraFrontmatter string) string {
	return "---\npage_type: " + pageType + "\nstatus: in_progress\n" +
		extraFrontmatter + "---\n" + listFieldBody
}

func listFieldBodyOf(content string) string {
	rest := strings.TrimPrefix(content, "---\n")
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		return ""
	}
	return rest[idx+len("\n---\n"):]
}

func assertListFieldBodyUnchanged(filePath string, before []byte) {
	after, err := os.ReadFile(filePath)
	Expect(err).To(BeNil())
	Expect(listFieldBodyOf(string(before))).To(Equal(listFieldBody))
	Expect(listFieldBodyOf(string(after))).To(Equal(listFieldBodyOf(string(before))))
}

type listFieldEntity struct {
	noun     string
	dir      string
	pageType string
	add      func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error
	remove   func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error
	read     func(
		ctx context.Context,
		cfg *storage.Config,
		vaultPath, field string,
	) ([]string, map[string]any, error)
}

var listFieldEntitySpecs = map[string]listFieldEntity{
	"task": {
		noun:     "task",
		dir:      "24 Tasks",
		pageType: "task",
		add: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewTaskListAddOperation(storage.NewTaskStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		remove: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewTaskListRemoveOperation(storage.NewTaskStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		read: func(
			ctx context.Context, cfg *storage.Config, vaultPath, field string,
		) ([]string, map[string]any, error) {
			t, err := storage.NewTaskStorage(cfg).FindTaskByName(ctx, vaultPath, "Alpha")
			if err != nil {
				return nil, nil, err
			}
			return taskListFieldValues(t, field), t.RawMap(), nil
		},
	},
	"goal": {
		noun:     "goal",
		dir:      "23 Goals",
		pageType: "goal",
		add: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewGoalListAddOperation(storage.NewGoalStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		remove: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewGoalListRemoveOperation(storage.NewGoalStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		read: func(
			ctx context.Context, cfg *storage.Config, vaultPath, field string,
		) ([]string, map[string]any, error) {
			g, err := storage.NewGoalStorage(cfg).FindGoalByName(ctx, vaultPath, "Alpha")
			if err != nil {
				return nil, nil, err
			}
			return goalListFieldValues(g, field), g.RawMap(), nil
		},
	},
	"topic": {
		noun:     "topic",
		dir:      "25 Topics",
		pageType: "topic",
		add: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewTopicListAddOperation(storage.NewTopicStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		remove: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewTopicListRemoveOperation(storage.NewTopicStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		read: func(
			ctx context.Context, cfg *storage.Config, vaultPath, field string,
		) ([]string, map[string]any, error) {
			t, err := storage.NewTopicStorage(cfg).FindTopicByName(ctx, vaultPath, "Alpha")
			if err != nil {
				return nil, nil, err
			}
			return topicListFieldValues(t, field), t.RawMap(), nil
		},
	},
	"objective": {
		noun:     "objective",
		dir:      "22 Objectives",
		pageType: "objective",
		add: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewObjectiveListAddOperation(storage.NewObjectiveStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		remove: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewObjectiveListRemoveOperation(storage.NewObjectiveStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		read: func(
			ctx context.Context, cfg *storage.Config, vaultPath, field string,
		) ([]string, map[string]any, error) {
			o, err := storage.NewObjectiveStorage(cfg).
				FindObjectiveByName(ctx, vaultPath, "Alpha")
			if err != nil {
				return nil, nil, err
			}
			return objectiveListFieldValues(o, field), o.RawMap(), nil
		},
	},
	"theme": {
		noun:     "theme",
		dir:      "21 Themes",
		pageType: "theme",
		add: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewThemeListAddOperation(storage.NewThemeStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		remove: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewThemeListRemoveOperation(storage.NewThemeStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		read: func(
			ctx context.Context, cfg *storage.Config, vaultPath, field string,
		) ([]string, map[string]any, error) {
			t, err := storage.NewThemeStorage(cfg).FindThemeByName(ctx, vaultPath, "Alpha")
			if err != nil {
				return nil, nil, err
			}
			return themeListFieldValues(t, field), t.RawMap(), nil
		},
	},
	"vision": {
		noun:     "vision",
		dir:      "20 Vision",
		pageType: "vision",
		add: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewVisionListAddOperation(storage.NewVisionStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		remove: func(ctx context.Context, cfg *storage.Config, vaultPath, field, value string) error {
			return ops.NewVisionListRemoveOperation(storage.NewVisionStorage(cfg)).
				Execute(ctx, vaultPath, "Alpha", field, value)
		},
		read: func(
			ctx context.Context, cfg *storage.Config, vaultPath, field string,
		) ([]string, map[string]any, error) {
			v, err := storage.NewVisionStorage(cfg).FindVisionByName(ctx, vaultPath, "Alpha")
			if err != nil {
				return nil, nil, err
			}
			return visionListFieldValues(v, field), v.RawMap(), nil
		},
	},
}

func taskListFieldValues(t *domain.Task, field string) []string {
	switch field {
	case "goals":
		return t.Goals()
	case "tags":
		return t.Tags()
	case "blocked_by":
		return t.BlockedBy()
	case "themes":
		return t.Themes()
	case "objectives":
		return t.Objectives()
	case "topics":
		return t.Topics()
	default:
		return nil
	}
}

func goalListFieldValues(g *domain.Goal, field string) []string {
	switch field {
	case "tags":
		return g.Tags()
	case "blocked_by":
		return g.BlockedBy()
	case "topics":
		return g.Topics()
	case "themes":
		return g.Themes()
	case "objectives":
		return g.Objectives()
	default:
		return nil
	}
}

func topicListFieldValues(t *domain.Topic, field string) []string {
	switch field {
	case "tags":
		return t.Tags()
	case "themes":
		return t.Themes()
	default:
		return nil
	}
}

func objectiveListFieldValues(o *domain.Objective, field string) []string {
	switch field {
	case "tags":
		return o.Tags()
	case "themes":
		return o.Themes()
	default:
		return nil
	}
}

func themeListFieldValues(t *domain.Theme, field string) []string {
	if field == "tags" {
		return t.Tags()
	}
	return nil
}

func visionListFieldValues(v *domain.Vision, field string) []string {
	if field == "tags" {
		return v.Tags()
	}
	return nil
}

var _ = Describe("List field add and remove", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	DescribeTable("List field add and remove writes the file",
		func(
			page listFieldEntity,
			field, value, extraFrontmatter string,
			removeOnly bool,
		) {
			vaultPath, cfg := newListFieldVault()
			defer func() { _ = os.RemoveAll(vaultPath) }()

			filePath := filepath.Join(vaultPath, page.dir, "Alpha.md")
			fixture := listFieldFixture(page.pageType, extraFrontmatter)
			Expect(os.WriteFile(filePath, []byte(fixture), 0600)).To(Succeed())
			before, err := os.ReadFile(filePath)
			Expect(err).To(BeNil())

			if !removeOnly {
				Expect(page.add(ctx, cfg, vaultPath, field, value)).To(Succeed())
				values, raw, err := page.read(ctx, cfg, vaultPath, field)
				Expect(err).To(BeNil())
				Expect(values).To(ContainElement(value))
				Expect(raw).To(HaveKey(field))
				assertListFieldBodyUnchanged(filePath, before)
			}

			Expect(page.remove(ctx, cfg, vaultPath, field, value)).To(Succeed())
			values, raw, err := page.read(ctx, cfg, vaultPath, field)
			Expect(err).To(BeNil())
			Expect(values).To(BeEmpty())
			Expect(raw).NotTo(HaveKey(field))
			assertListFieldBodyUnchanged(filePath, before)
		},
		Entry("List field task goals add and remove",
			listFieldEntitySpecs["task"], "goals", "[[Added]]", "", false),
		Entry("List field task tags add and remove",
			listFieldEntitySpecs["task"], "tags", "[[Added]]", "", false),
		Entry("List field task blocked_by add and remove",
			listFieldEntitySpecs["task"], "blocked_by", "[[Added]]", "", false),
		Entry("List field task themes add and remove",
			listFieldEntitySpecs["task"], "themes", "[[Added]]", "", false),
		Entry("List field task objectives add and remove",
			listFieldEntitySpecs["task"], "objectives", "[[Added]]", "", false),
		Entry("List field task topics remove",
			listFieldEntitySpecs["task"], "topics", "[[T]]", "topics:\n  - \"[[T]]\"\n", true),
		Entry("List field goal tags add and remove",
			listFieldEntitySpecs["goal"], "tags", "[[Added]]", "", false),
		Entry("List field goal blocked_by add and remove",
			listFieldEntitySpecs["goal"], "blocked_by", "[[Added]]", "", false),
		Entry("List field goal topics add and remove",
			listFieldEntitySpecs["goal"], "topics", "[[Added]]", "", false),
		Entry("List field goal themes add and remove",
			listFieldEntitySpecs["goal"], "themes", "[[Added]]", "", false),
		Entry("List field goal objectives add and remove",
			listFieldEntitySpecs["goal"], "objectives", "[[Added]]", "", false),
		Entry("List field topic tags add and remove",
			listFieldEntitySpecs["topic"], "tags", "[[Added]]", "", false),
		Entry("List field topic themes add and remove",
			listFieldEntitySpecs["topic"], "themes", "[[Added]]", "", false),
		Entry("List field objective tags add and remove",
			listFieldEntitySpecs["objective"], "tags", "[[Added]]", "", false),
		Entry("List field objective themes add and remove",
			listFieldEntitySpecs["objective"], "themes", "[[Added]]", "", false),
		Entry("List field theme tags add and remove",
			listFieldEntitySpecs["theme"], "tags", "[[Added]]", "", false),
		Entry("List field vision tags add and remove",
			listFieldEntitySpecs["vision"], "tags", "[[Added]]", "", false),
	)
})

var _ = Describe("List field task topics add refused", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("List field task topics add refused leaves the file byte-identical", func() {
		vaultPath, cfg := newListFieldVault()
		defer func() { _ = os.RemoveAll(vaultPath) }()

		filePath := filepath.Join(vaultPath, listFieldEntitySpecs["task"].dir, "Alpha.md")
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture("task", "")),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())

		err = ops.NewTaskListAddOperation(storage.NewTaskStorage(cfg)).
			Execute(ctx, vaultPath, "Alpha", "topics", "[[T]]")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("a topic contains goals, not tasks"))
		Expect(err.Error()).To(ContainSubstring("link the goal to the topic"))

		after, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))
	})
})

var _ = Describe("List field task topics set refused", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("List field task topics set refused leaves the file byte-identical", func() {
		vaultPath, cfg := newListFieldVault()
		defer func() { _ = os.RemoveAll(vaultPath) }()

		filePath := filepath.Join(vaultPath, listFieldEntitySpecs["task"].dir, "Alpha.md")
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture("task", "")),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())

		setOp := ops.NewFrontmatterSetOperation(
			storage.NewTaskStorage(cfg),
			libtime.NewCurrentDateTime(),
			&mocks.EscalationPublisher{},
			"personal",
			cfg.TasksDir,
			&mocks.OpenPullRequestLister{},
			"",
		)

		err = setOp.Execute(ctx, vaultPath, "Alpha", "topics", "[[T]]", "", "", "", false)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("a topic contains goals, not tasks"))
		Expect(err.Error()).To(ContainSubstring("link the goal to the topic"))
		after, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))

		err = setOp.Execute(ctx, vaultPath, "Alpha", "topics", "[[T]]", "", "", "", true)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("a topic contains goals, not tasks"))
		Expect(err.Error()).To(ContainSubstring("link the goal to the topic"))
		after, err = os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))

		Expect(setOp.Execute(
			ctx, vaultPath, "Alpha", "topics", "", "", "", "", false,
		)).To(Succeed())
		task, err := storage.NewTaskStorage(cfg).FindTaskByName(ctx, vaultPath, "Alpha")
		Expect(err).To(BeNil())
		Expect(task.Topics()).To(BeEmpty())
	})
})

var _ = Describe("List field allowed fields error", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	type allowedCase struct {
		page    listFieldEntity
		mode    string
		allowed []string
	}

	run := func(c allowedCase) {
		vaultPath, cfg := newListFieldVault()
		defer func() { _ = os.RemoveAll(vaultPath) }()

		filePath := filepath.Join(vaultPath, c.page.dir, "Alpha.md")
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture(c.page.pageType, "")),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())

		if c.mode == "add" {
			err = c.page.add(ctx, cfg, vaultPath, "something_bogus", "[[X]]")
		} else {
			err = c.page.remove(ctx, cfg, vaultPath, "something_bogus", "[[X]]")
		}
		Expect(err).To(HaveOccurred())
		msg := err.Error()
		Expect(msg).To(ContainSubstring("unknown field"))
		Expect(msg).To(ContainSubstring("something_bogus"))
		for _, field := range c.allowed {
			Expect(msg).To(ContainSubstring(field))
		}
		expectedList := fmt.Sprintf(
			"(allowed list fields for %s %s: %s)",
			c.page.noun,
			c.mode,
			strings.Join(c.allowed, ", "),
		)
		Expect(msg).To(ContainSubstring(expectedList))
		if c.page.noun == "task" && c.mode == "add" {
			Expect(msg).NotTo(ContainSubstring("objectives, topics"))
		}
		if c.page.noun == "task" && c.mode == "remove" {
			Expect(msg).To(ContainSubstring("objectives, topics"))
		}

		after, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))
	}

	taskAdd := []string{"goals", "tags", "blocked_by", "themes", "objectives"}
	taskRemove := []string{"goals", "tags", "blocked_by", "themes", "objectives", "topics"}
	goalFields := []string{"tags", "blocked_by", "topics", "themes", "objectives"}
	shortFields := []string{"tags", "themes"}

	DescribeTable("List field allowed fields error names the allowed fields",
		func(c allowedCase) {
			run(c)
		},
		Entry("List field allowed fields task add",
			allowedCase{listFieldEntitySpecs["task"], "add", taskAdd}),
		Entry("List field allowed fields task remove",
			allowedCase{listFieldEntitySpecs["task"], "remove", taskRemove}),
		Entry("List field allowed fields goal add",
			allowedCase{listFieldEntitySpecs["goal"], "add", goalFields}),
		Entry("List field allowed fields goal remove",
			allowedCase{listFieldEntitySpecs["goal"], "remove", goalFields}),
		Entry("List field allowed fields topic add",
			allowedCase{listFieldEntitySpecs["topic"], "add", shortFields}),
		Entry("List field allowed fields topic remove",
			allowedCase{listFieldEntitySpecs["topic"], "remove", shortFields}),
		Entry("List field allowed fields objective add",
			allowedCase{listFieldEntitySpecs["objective"], "add", shortFields}),
		Entry("List field allowed fields objective remove",
			allowedCase{listFieldEntitySpecs["objective"], "remove", shortFields}),
		Entry("List field allowed fields theme add",
			allowedCase{listFieldEntitySpecs["theme"], "add", []string{"tags"}}),
		Entry("List field allowed fields theme remove",
			allowedCase{listFieldEntitySpecs["theme"], "remove", []string{"tags"}}),
		Entry("List field allowed fields vision add",
			allowedCase{listFieldEntitySpecs["vision"], "add", []string{"tags"}}),
		Entry("List field allowed fields vision remove",
			allowedCase{listFieldEntitySpecs["vision"], "remove", []string{"tags"}}),
	)
})

var _ = Describe("List field add duplicate and remove missing", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("List field add duplicate and remove missing leave the file byte-identical", func() {
		vaultPath, cfg := newListFieldVault()
		defer func() { _ = os.RemoveAll(vaultPath) }()

		filePath := filepath.Join(vaultPath, listFieldEntitySpecs["task"].dir, "Alpha.md")
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture("task", "themes:\n  - \"[[A]]\"\n")),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())

		err = listFieldEntitySpecs["task"].add(ctx, cfg, vaultPath, "themes", "[[A]]")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("already exists"))
		after, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))

		err = listFieldEntitySpecs["task"].remove(ctx, cfg, vaultPath, "themes", "[[B]]")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("not found"))
		after, err = os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))
	})
})

type listFieldSetSpec struct {
	noun     string
	dir      string
	pageType string
	field    string
	set      func(
		ctx context.Context,
		cfg *storage.Config,
		vaultPath, key, value string,
		force bool,
	) error
}

func listFieldTaskSet(
	ctx context.Context, cfg *storage.Config, vaultPath, key, value string, force bool,
) error {
	return ops.NewFrontmatterSetOperation(
		storage.NewTaskStorage(cfg),
		libtime.NewCurrentDateTime(),
		&mocks.EscalationPublisher{},
		"personal",
		cfg.TasksDir,
		&mocks.OpenPullRequestLister{},
		"",
	).Execute(ctx, vaultPath, "Alpha", key, value, "", "", "", force)
}

func listFieldGoalSet(
	ctx context.Context, cfg *storage.Config, vaultPath, key, value string, _ bool,
) error {
	return ops.NewGoalSetOperation(
		storage.NewGoalStorage(cfg), libtime.NewCurrentDateTime(),
		"",
	).Execute(ctx, vaultPath, "Alpha", key, value, "", "", "")
}

func listFieldTopicSet(
	ctx context.Context, cfg *storage.Config, vaultPath, key, value string, _ bool,
) error {
	return ops.NewTopicSetOperation(
		storage.NewTopicStorage(cfg), libtime.NewCurrentDateTime(),
		"",
	).Execute(ctx, vaultPath, "Alpha", key, value, "", "", "")
}

func listFieldObjectiveSet(
	ctx context.Context, cfg *storage.Config, vaultPath, key, value string, _ bool,
) error {
	return ops.NewObjectiveSetOperation(
		storage.NewObjectiveStorage(cfg),
	).Execute(ctx, vaultPath, "Alpha", key, value, "", "", "")
}

func newListFieldSetSpecs() map[string]listFieldSetSpec {
	return map[string]listFieldSetSpec{
		"task:themes": {
			noun: "task", dir: "24 Tasks", pageType: "task", field: "themes",
			set: listFieldTaskSet,
		},
		"task:objectives": {
			noun: "task", dir: "24 Tasks", pageType: "task", field: "objectives",
			set: listFieldTaskSet,
		},
		"goal:themes": {
			noun: "goal", dir: "23 Goals", pageType: "goal", field: "themes",
			set: listFieldGoalSet,
		},
		"goal:objectives": {
			noun: "goal", dir: "23 Goals", pageType: "goal", field: "objectives",
			set: listFieldGoalSet,
		},
		"goal:topics": {
			noun: "goal", dir: "23 Goals", pageType: "goal", field: "topics",
			set: listFieldGoalSet,
		},
		"topic:themes": {
			noun: "topic", dir: "25 Topics", pageType: "topic", field: "themes",
			set: listFieldTopicSet,
		},
		"objective:themes": {
			noun: "objective", dir: "22 Objectives", pageType: "objective", field: "themes",
			set: listFieldObjectiveSet,
		},
	}
}

func listFieldSetTableArgs(
	label string,
	body func(listFieldSetSpec),
	specs map[string]listFieldSetSpec,
) []any {
	order := []string{
		"task:themes", "task:objectives",
		"goal:themes", "goal:objectives", "goal:topics",
		"topic:themes", "objective:themes",
	}
	args := make([]any, 0, len(order)+1)
	args = append(args, body)
	for _, key := range order {
		args = append(args, Entry(label+" "+key, specs[key]))
	}
	return args
}

var _ = Describe("List field set refuses a populated list", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	DescribeTable("List field set refuses a populated list and leaves the file byte-identical",
		listFieldSetTableArgs(
			"List field set refuses populated",
			func(spec listFieldSetSpec) {
				vaultPath, cfg := newListFieldVault()
				defer func() { _ = os.RemoveAll(vaultPath) }()

				filePath := filepath.Join(vaultPath, spec.dir, "Alpha.md")
				extra := fmt.Sprintf("%s:\n  - \"[[A]]\"\n  - \"[[B]]\"\n", spec.field)
				Expect(os.WriteFile(
					filePath,
					[]byte(listFieldFixture(spec.pageType, extra)),
					0600,
				)).To(Succeed())
				before, err := os.ReadFile(filePath)
				Expect(err).To(BeNil())

				err = spec.set(ctx, cfg, vaultPath, spec.field, "[[C]]", false)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("add"))
				Expect(err.Error()).To(ContainSubstring("remove"))

				after, err := os.ReadFile(filePath)
				Expect(err).To(BeNil())
				Expect(after).To(Equal(before))
			},
			newListFieldSetSpecs(),
		)...,
	)

	It("List field set refusal is not bypassed by force", func() {
		vaultPath, cfg := newListFieldVault()
		defer func() { _ = os.RemoveAll(vaultPath) }()

		spec := newListFieldSetSpecs()["task:themes"]
		filePath := filepath.Join(vaultPath, spec.dir, "Alpha.md")
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture("task", "themes:\n  - \"[[A]]\"\n  - \"[[B]]\"\n")),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())

		err = spec.set(ctx, cfg, vaultPath, "themes", "[[C]]", true)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("add"))
		Expect(err.Error()).To(ContainSubstring("remove"))

		after, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))

		taskSpec := newListFieldSetSpecs()["task:themes"]
		err = taskSpec.set(ctx, cfg, vaultPath, "topics", "[[T]]", true)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("a topic contains goals, not tasks"))
		Expect(err.Error()).To(ContainSubstring("link the goal to the topic"))
		after, err = os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(after).To(Equal(before))
	})
})

var _ = Describe("List field set on absent or empty field", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	run := func(spec listFieldSetSpec, empty bool) {
		vaultPath, cfg := newListFieldVault()
		defer func() { _ = os.RemoveAll(vaultPath) }()

		extra := ""
		if empty {
			extra = spec.field + ": \"\"\n"
		}
		filePath := filepath.Join(vaultPath, spec.dir, "Alpha.md")
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture(spec.pageType, extra)),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())

		Expect(spec.set(ctx, cfg, vaultPath, spec.field, "[[New]]", false)).To(Succeed())

		values, raw, err := listFieldEntitySpecs[spec.noun].read(
			ctx, cfg, vaultPath, spec.field,
		)
		Expect(err).To(BeNil())
		Expect(raw[spec.field]).To(Equal("[[New]]"))
		Expect(values).To(Equal([]string{"[[New]]"}))
		Expect(raw["page_type"]).To(Equal(spec.pageType))
		Expect(raw["status"]).To(Equal("in_progress"))
		assertListFieldBodyUnchanged(filePath, before)

		Expect(spec.set(ctx, cfg, vaultPath, spec.field, "", false)).To(Succeed())
		values, _, err = listFieldEntitySpecs[spec.noun].read(ctx, cfg, vaultPath, spec.field)
		Expect(err).To(BeNil())
		Expect(values).To(BeEmpty())
		assertListFieldBodyUnchanged(filePath, before)
	}

	DescribeTable("List field set on an absent field succeeds",
		listFieldSetTableArgs(
			"List field set on absent field",
			func(spec listFieldSetSpec) {
				run(spec, false)
			},
			newListFieldSetSpecs(),
		)...,
	)

	DescribeTable("List field set on an empty field succeeds",
		listFieldSetTableArgs(
			"List field set on empty field",
			func(spec listFieldSetSpec) {
				run(spec, true)
			},
			newListFieldSetSpecs(),
		)...,
	)
})

var _ = Describe("List field set on a custom key beside populated themes", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	DescribeTable("List field set on a non-list custom key is not refused by populated themes",
		func(noun, pageType, dir, key string, set func(
			context.Context, *storage.Config, string, string, string, bool,
		) error) {
			vaultPath, cfg := newListFieldVault()
			defer func() { _ = os.RemoveAll(vaultPath) }()

			filePath := filepath.Join(vaultPath, dir, "Alpha.md")
			Expect(os.WriteFile(
				filePath,
				[]byte(listFieldFixture(pageType, "themes:\n  - \"[[A]]\"\n")),
				0600,
			)).To(Succeed())

			Expect(set(ctx, cfg, vaultPath, key, "[[New]]", false)).To(Succeed())

			_, raw, err := listFieldEntitySpecs[noun].read(ctx, cfg, vaultPath, key)
			Expect(err).To(BeNil())
			Expect(raw[key]).To(Equal("[[New]]"))
			themes, _, err := listFieldEntitySpecs[noun].read(ctx, cfg, vaultPath, "themes")
			Expect(err).To(BeNil())
			Expect(themes).To(Equal([]string{"[[A]]"}))

			Expect(set(ctx, cfg, vaultPath, "themes", "[[B]]", false)).To(HaveOccurred())
		},
		Entry("List field custom key on topic beside populated themes",
			"topic", "topic", "25 Topics", "objectives", listFieldTopicSet),
		Entry("List field custom key on objective beside populated themes",
			"objective", "objective", "22 Objectives", "topics", listFieldObjectiveSet),
	)
})

var _ = Describe("List field blocked_by and tags goals contracts", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	DescribeTable("List field blocked_by set on an absent field is still refused",
		func(spec listFieldSetSpec) {
			vaultPath, cfg := newListFieldVault()
			defer func() { _ = os.RemoveAll(vaultPath) }()

			filePath := filepath.Join(vaultPath, spec.dir, "Alpha.md")
			Expect(os.WriteFile(
				filePath,
				[]byte(listFieldFixture(spec.pageType, "")),
				0600,
			)).To(Succeed())
			before, err := os.ReadFile(filePath)
			Expect(err).To(BeNil())

			err = spec.set(ctx, cfg, vaultPath, "blocked_by", "[[B]]", false)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("blocked_by"))

			after, err := os.ReadFile(filePath)
			Expect(err).To(BeNil())
			Expect(after).To(Equal(before))
		},
		Entry("List field blocked_by task set refused",
			newListFieldSetSpecs()["task:themes"]),
		Entry("List field blocked_by goal set refused",
			newListFieldSetSpecs()["goal:themes"]),
	)

	DescribeTable("List field tags and goals set keeps comma-split coercion",
		func(spec listFieldSetSpec, field, value string, want []string) {
			vaultPath, cfg := newListFieldVault()
			defer func() { _ = os.RemoveAll(vaultPath) }()

			filePath := filepath.Join(vaultPath, spec.dir, "Alpha.md")
			Expect(os.WriteFile(
				filePath,
				[]byte(listFieldFixture(spec.pageType, "")),
				0600,
			)).To(Succeed())

			Expect(spec.set(ctx, cfg, vaultPath, field, value, false)).To(Succeed())
			values, _, err := listFieldEntitySpecs[spec.noun].read(ctx, cfg, vaultPath, field)
			Expect(err).To(BeNil())
			Expect(values).To(Equal(want))
		},
		Entry("List field task tags comma-split set",
			newListFieldSetSpecs()["task:themes"], "tags", "a,b", []string{"a", "b"}),
		Entry("List field task goals comma-split set",
			newListFieldSetSpecs()["task:themes"], "goals", "g1,g2", []string{"g1", "g2"}),
		Entry("List field goal tags comma-split set",
			newListFieldSetSpecs()["goal:themes"], "tags", "a,b", []string{"a", "b"}),
	)
})

var _ = Describe("List field plain single value", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	type plainCase struct {
		spec  listFieldSetSpec
		plain string
	}

	plainCases := func() []struct {
		label string
		c     plainCase
	} {
		specs := newListFieldSetSpecs()
		return []struct {
			label string
			c     plainCase
		}{
			{"task themes", plainCase{specs["task:themes"], "PlainTheme"}},
			{"goal objectives", plainCase{specs["goal:objectives"], "PlainObjective"}},
			{"goal topics", plainCase{specs["goal:topics"], "PlainTopic"}},
		}
	}

	writePlain := func(c plainCase) (string, *storage.Config, string, []byte) {
		vaultPath, cfg := newListFieldVault()
		filePath := filepath.Join(vaultPath, c.spec.dir, "Alpha.md")
		extra := c.spec.field + ": " + c.plain + "\n"
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture(c.spec.pageType, extra)),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())
		return vaultPath, cfg, filePath, before
	}

	It("List field plain single value add keeps it and appends", func() {
		for _, tc := range plainCases() {
			vaultPath, cfg, filePath, before := writePlain(tc.c)
			page := listFieldEntitySpecs[tc.c.spec.noun]
			Expect(page.add(ctx, cfg, vaultPath, tc.c.spec.field, "[[New]]")).To(Succeed())

			values, raw, err := page.read(ctx, cfg, vaultPath, tc.c.spec.field)
			Expect(err).To(BeNil())
			Expect(values).To(Equal([]string{tc.c.plain, "[[New]]"}))
			Expect(raw[tc.c.spec.field]).To(BeAssignableToTypeOf([]any{}))
			Expect(raw[tc.c.spec.field]).To(HaveLen(2))
			assertListFieldBodyUnchanged(filePath, before)
			_ = os.RemoveAll(vaultPath)
		}
	})

	It("List field plain single value remove deletes the key", func() {
		for _, tc := range plainCases() {
			vaultPath, cfg, filePath, before := writePlain(tc.c)
			page := listFieldEntitySpecs[tc.c.spec.noun]
			Expect(page.remove(ctx, cfg, vaultPath, tc.c.spec.field, tc.c.plain)).To(Succeed())

			_, raw, err := page.read(ctx, cfg, vaultPath, tc.c.spec.field)
			Expect(err).To(BeNil())
			Expect(raw).NotTo(HaveKey(tc.c.spec.field))
			assertListFieldBodyUnchanged(filePath, before)
			_ = os.RemoveAll(vaultPath)
		}
	})

	It("List field plain single value remove another reports not found", func() {
		for _, tc := range plainCases() {
			vaultPath, cfg, filePath, before := writePlain(tc.c)
			page := listFieldEntitySpecs[tc.c.spec.noun]
			err := page.remove(ctx, cfg, vaultPath, tc.c.spec.field, "[[Other]]")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("not found"))
			after, err := os.ReadFile(filePath)
			Expect(err).To(BeNil())
			Expect(after).To(Equal(before))
			_ = os.RemoveAll(vaultPath)
		}
	})

	It("List field plain single value set refuses a non-empty value", func() {
		for _, tc := range plainCases() {
			vaultPath, cfg, filePath, before := writePlain(tc.c)
			err := tc.c.spec.set(ctx, cfg, vaultPath, tc.c.spec.field, "[[New]]", false)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("add"))
			Expect(err.Error()).To(ContainSubstring("remove"))
			after, err := os.ReadFile(filePath)
			Expect(err).To(BeNil())
			Expect(after).To(Equal(before))
			_ = os.RemoveAll(vaultPath)
		}
	})

	It("List field plain single value set empty clears the field", func() {
		for _, tc := range plainCases() {
			vaultPath, cfg, filePath, before := writePlain(tc.c)
			Expect(tc.c.spec.set(
				ctx, cfg, vaultPath, tc.c.spec.field, "", false,
			)).To(Succeed())
			values, _, err := listFieldEntitySpecs[tc.c.spec.noun].read(
				ctx, cfg, vaultPath, tc.c.spec.field,
			)
			Expect(err).To(BeNil())
			Expect(values).To(BeEmpty())
			assertListFieldBodyUnchanged(filePath, before)
			_ = os.RemoveAll(vaultPath)
		}
	})
})

var _ = Describe("List field empty cleanup", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("List field removing the last entry deletes the key and keeps other keys and body", func() {
		vaultPath, cfg := newListFieldVault()
		defer func() { _ = os.RemoveAll(vaultPath) }()

		extra := "themes:\n  - \"[[A]]\"\n  - \"[[B]]\"\npriority: 1\n"
		filePath := filepath.Join(vaultPath, "24 Tasks", "Alpha.md")
		Expect(os.WriteFile(
			filePath,
			[]byte(listFieldFixture("task", extra)),
			0600,
		)).To(Succeed())
		before, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())

		page := listFieldEntitySpecs["task"]
		Expect(page.remove(ctx, cfg, vaultPath, "themes", "[[A]]")).To(Succeed())
		values, raw, err := page.read(ctx, cfg, vaultPath, "themes")
		Expect(err).To(BeNil())
		Expect(values).To(Equal([]string{"[[B]]"}))
		Expect(raw).To(HaveKey("themes"))
		Expect(raw["priority"]).To(Equal(1))

		Expect(page.remove(ctx, cfg, vaultPath, "themes", "[[B]]")).To(Succeed())
		values, raw, err = page.read(ctx, cfg, vaultPath, "themes")
		Expect(err).To(BeNil())
		Expect(values).To(BeEmpty())
		Expect(raw).NotTo(HaveKey("themes"))
		Expect(raw["priority"]).To(Equal(1))
		Expect(raw["page_type"]).To(Equal("task"))
		Expect(raw["status"]).To(Equal("in_progress"))

		after, err := os.ReadFile(filePath)
		Expect(err).To(BeNil())
		Expect(string(after)).NotTo(ContainSubstring("themes"))
		assertListFieldBodyUnchanged(filePath, before)
	})
})
