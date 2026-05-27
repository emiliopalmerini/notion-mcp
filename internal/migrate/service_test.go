package migrate

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/emiliopalmerini/modron/internal/projects"
	"github.com/emiliopalmerini/modron/internal/tasks"
)

type projectRepo struct {
	query *projects.QueryResult
	last  projects.CreateParams
}

func (r *projectRepo) Query(context.Context, projects.Filter) (*projects.QueryResult, error) {
	return r.query, nil
}

func (r *projectRepo) Get(context.Context, string) (*projects.Project, error) {
	return nil, nil
}

func (r *projectRepo) Create(_ context.Context, p projects.CreateParams) (*projects.Project, error) {
	r.last = p
	return &projects.Project{ID: "alpha", Name: p.Name, Status: p.Status}, nil
}

type taskRepo struct {
	query *tasks.QueryResult
	last  tasks.CreateParams
}

func (r *taskRepo) Query(context.Context, tasks.Filter) (*tasks.QueryResult, error) {
	return r.query, nil
}

func (r *taskRepo) Get(context.Context, string) (*tasks.Task, error) {
	return nil, nil
}

func (r *taskRepo) Create(_ context.Context, p tasks.CreateParams) (*tasks.Task, error) {
	r.last = p
	return &tasks.Task{ID: "todoist-task", Name: p.Name, Status: p.Status}, nil
}

func (r *taskRepo) Update(context.Context, tasks.UpdateParams) (*tasks.Task, error) {
	return nil, nil
}

func (r *taskRepo) Complete(context.Context, string) error {
	return nil
}

func TestBuildPlanMapsStatusesAndProjectIDs(t *testing.T) {
	legacyProjects := &projectRepo{query: &projects.QueryResult{Projects: []projects.Project{
		{ID: "notion-project", URL: "https://notion.so/p", Name: "Alpha Project", Status: "In Progress", Tags: []string{"tech/dev/go"}},
	}}}
	legacyTasks := &taskRepo{query: &tasks.QueryResult{Tasks: []tasks.Task{
		{ID: "notion-task", URL: "https://notion.so/t", Name: "Task", Status: "Done", ProjectIDs: []string{"notion-project"}},
	}}}
	service := NewService(legacyProjects, legacyTasks, &projectRepo{}, &taskRepo{})

	plan, err := service.BuildPlan(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := plan.Projects[0].ProjectID; got != "alpha-project" {
		t.Fatalf("expected alpha-project, got %s", got)
	}
	if got := plan.Projects[0].Status; got != "In Progress" {
		t.Fatalf("expected project status In Progress, got %s", got)
	}
	if got := plan.Tasks[0].Status; got != "done" {
		t.Fatalf("expected done, got %s", got)
	}
	if got := plan.Tasks[0].ProjectID; got != "alpha-project" {
		t.Fatalf("expected task project id alpha-project, got %s", got)
	}
}

func TestApplyPassesProvenance(t *testing.T) {
	projectsRepo := &projectRepo{}
	tasksRepo := &taskRepo{}
	service := NewService(&projectRepo{}, &taskRepo{}, projectsRepo, tasksRepo)
	service.statePath = filepath.Join(t.TempDir(), "migration.json")
	plan := &Plan{
		Projects: []ProjectPlan{{SourceID: "notion-project", SourceURL: "https://notion.so/p", Name: "Alpha", Status: "Planning", ProjectID: "alpha"}},
		Tasks:    []TaskPlan{{SourceID: "notion-task", SourceURL: "https://notion.so/t", Name: "Task", Status: "open", ProjectID: "alpha"}},
	}

	if _, err := service.Apply(context.Background(), plan); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if projectsRepo.last.SourceID != "notion-project" {
		t.Fatalf("expected project provenance, got %+v", projectsRepo.last)
	}
	if projectsRepo.last.Status != "Planning" {
		t.Fatalf("expected project status, got %+v", projectsRepo.last)
	}
	if tasksRepo.last.SourceID != "notion-task" {
		t.Fatalf("expected task provenance, got %+v", tasksRepo.last)
	}

	applied, err := service.Apply(context.Background(), plan)
	if err != nil {
		t.Fatalf("unexpected second apply error: %v", err)
	}
	if applied.Projects[0].Action != "skipped" || applied.Tasks[0].Action != "skipped" {
		t.Fatalf("expected second apply to skip imported items, got %+v", applied)
	}
}
