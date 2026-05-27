package briefing_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emiliopalmerini/modron/internal/blackhole"
	"github.com/emiliopalmerini/modron/internal/briefing"
	"github.com/emiliopalmerini/modron/internal/projects"
	"github.com/emiliopalmerini/modron/internal/shared/vault"
	"github.com/emiliopalmerini/modron/internal/tasks"
)

type taskRepo struct {
	results map[string]*tasks.QueryResult
	filters []tasks.Filter
}

func (r *taskRepo) Query(_ context.Context, f tasks.Filter) (*tasks.QueryResult, error) {
	r.filters = append(r.filters, f)
	if result := r.results[f.Status+"|"+f.DueAfter+"|"+f.DueBefore]; result != nil {
		return result, nil
	}
	if result := r.results[f.Status+"||"]; result != nil {
		return result, nil
	}
	return &tasks.QueryResult{}, nil
}

func (r *taskRepo) Get(context.Context, string) (*tasks.Task, error) {
	return nil, nil
}

func (r *taskRepo) Create(context.Context, tasks.CreateParams) (*tasks.Task, error) {
	return nil, nil
}

func (r *taskRepo) Update(context.Context, tasks.UpdateParams) (*tasks.Task, error) {
	return nil, nil
}

func (r *taskRepo) Complete(context.Context, string) error {
	return nil
}

type projectRepo struct {
	result *projects.QueryResult
}

func (r *projectRepo) Query(context.Context, projects.Filter) (*projects.QueryResult, error) {
	if r.result == nil {
		return &projects.QueryResult{}, nil
	}
	return r.result, nil
}

func (r *projectRepo) Get(context.Context, string) (*projects.Project, error) {
	return nil, nil
}

func (r *projectRepo) Create(context.Context, projects.CreateParams) (*projects.Project, error) {
	return nil, nil
}

type blackholeRepo struct {
	result *blackhole.QueryResult
}

func (r *blackholeRepo) Query(context.Context, blackhole.Filter) (*blackhole.QueryResult, error) {
	return r.result, nil
}

func (r *blackholeRepo) Create(context.Context, blackhole.CreateParams) (*blackhole.Entry, error) {
	return nil, nil
}

func (r *blackholeRepo) MarkProcessed(context.Context, string) (*blackhole.Entry, error) {
	return nil, nil
}

func runCmd(t *testing.T, svc *briefing.Service, args ...string) (string, error) {
	t.Helper()
	cmd := briefing.NewCommand(svc)
	out := &bytes.Buffer{}
	errBuf := &bytes.Buffer{}
	cmd.SetOut(out)
	cmd.SetErr(errBuf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String() + errBuf.String(), err
}

func testVault(t *testing.T) *vault.Client {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Templates"), 0o755); err != nil {
		t.Fatalf("creating templates dir: %v", err)
	}
	daily := "---\naliases:\n- journal\ntags:\n- life/journal/daily\n---\n# {{YYYY-MM-DD}}\n\n## Suggested Focus\n\n1.\n"
	weekly := "---\naliases: []\ntags:\n- life/journal/weekly\n---\n# Week {{date}}\n\n## Focus\n\n1.\n"
	if err := os.WriteFile(filepath.Join(root, "Templates", "daily-notes-template.md"), []byte(daily), 0o644); err != nil {
		t.Fatalf("writing daily template: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "Templates", "weekly-note-template.md"), []byte(weekly), 0o644); err != nil {
		t.Fatalf("writing weekly template: %v", err)
	}
	return vault.NewClient(root)
}

func TestDayStartCreatesDailyStubFromVaultTemplate(t *testing.T) {
	taskRepo := &taskRepo{results: map[string]*tasks.QueryResult{
		"open||2026-05-26": {Tasks: []tasks.Task{{ID: "overdue", Name: "Overdue", Status: "open", Due: "2026-05-25"}}},
		"open||":           {Tasks: []tasks.Task{{ID: "open", Name: "Open", Status: "open"}}},
	}}
	vaultClient := testVault(t)
	svc := briefing.NewService(taskRepo, &projectRepo{
		result: &projects.QueryResult{Projects: []projects.Project{{ID: "p1", Name: "Project"}}},
	}, &blackholeRepo{}, vaultClient)

	out, err := runCmd(t, svc, "day-start", "--date", "2026-05-26", "--output", "json")
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}

	path := filepath.Join(vaultClient.Root, "Daily Notes", "2026-05-26.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected daily stub at %s: %v", path, err)
	}
	if !strings.Contains(string(data), "# 2026-05-26") {
		t.Fatalf("expected rendered daily template, got:\n%s", string(data))
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("expected json output: %v\n%s", err, out)
	}
	if payload["workflow"] != "day-start" {
		t.Fatalf("unexpected workflow: %v", payload["workflow"])
	}
	projectItems, ok := payload["projects"].([]any)
	if !ok || len(projectItems) != 1 {
		t.Fatalf("expected one project in briefing payload, got: %#v", payload["projects"])
	}
}

func TestPlanWeekCreatesWeeklyStubFromVaultTemplate(t *testing.T) {
	vaultClient := testVault(t)
	svc := briefing.NewService(&taskRepo{results: map[string]*tasks.QueryResult{}}, &projectRepo{
		result: &projects.QueryResult{Projects: []projects.Project{{ID: "p1", Name: "Project"}}},
	}, &blackholeRepo{}, vaultClient)

	out, err := runCmd(t, svc, "plan-week", "--week", "2026-W22")
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}

	path := filepath.Join(vaultClient.Root, "Daily Notes", "2026-W22.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected weekly stub at %s: %v", path, err)
	}
	if !strings.Contains(string(data), "# Week 2026-05-25") {
		t.Fatalf("expected rendered weekly template, got:\n%s", string(data))
	}
	if !strings.Contains(out, "Journal note created") {
		t.Fatalf("expected text output to mention created journal, got:\n%s", out)
	}
}
