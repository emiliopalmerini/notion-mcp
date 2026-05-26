package projects_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/emiliopalmerini/modron/internal/projects"
)

type mockRepo struct {
	queryResult   *projects.QueryResult
	queryErr      error
	getProject    *projects.Project
	getErr        error
	createProject *projects.Project
	createErr     error
	lastFilter    projects.Filter
	lastCreate    projects.CreateParams
}

func (m *mockRepo) Query(_ context.Context, f projects.Filter) (*projects.QueryResult, error) {
	m.lastFilter = f
	return m.queryResult, m.queryErr
}

func (m *mockRepo) Get(_ context.Context, _ string) (*projects.Project, error) {
	return m.getProject, m.getErr
}

func (m *mockRepo) Create(_ context.Context, p projects.CreateParams) (*projects.Project, error) {
	m.lastCreate = p
	return m.createProject, m.createErr
}

func runCmd(t *testing.T, repo projects.Repository, args ...string) (string, string, error) {
	t.Helper()
	cmd := projects.NewCommand(repo)
	out := &bytes.Buffer{}
	errBuf := &bytes.Buffer{}
	cmd.SetOut(out)
	cmd.SetErr(errBuf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errBuf.String(), err
}

func TestProjectsQuery_RejectsLegacyStatus(t *testing.T) {
	mock := &mockRepo{}
	_, errOut, err := runCmd(t, mock, "query", "--status", "In Progress")
	if err == nil {
		t.Fatal("expected error for legacy status")
	}
	if !strings.Contains(errOut+err.Error(), "status is no longer tracked") {
		t.Errorf("expected status deprecation in error output, got: %s / %v", errOut, err)
	}
}

func TestProjectsQuery_PassesFilter(t *testing.T) {
	mock := &mockRepo{
		queryResult: &projects.QueryResult{
			Projects: []projects.Project{{ID: "p1", Name: "Alpha", Tags: []string{"tech/dev/go"}}},
		},
	}
	_, _, err := runCmd(t, mock, "query",
		"--tag", "tech/dev/go",
		"--has-launch-date",
		"--date-start-after", "2026-01-01",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.lastFilter.Tag != "tech/dev/go" {
		t.Errorf("filter mismatch: %+v", mock.lastFilter)
	}
	if !mock.lastFilter.HasLaunchDate {
		t.Error("expected HasLaunchDate true")
	}
	if mock.lastFilter.DateStartAfter != "2026-01-01" {
		t.Errorf("expected date-start-after '2026-01-01', got '%s'", mock.lastFilter.DateStartAfter)
	}
}

func TestProjectsGet_JSONOutput(t *testing.T) {
	mock := &mockRepo{
		getProject: &projects.Project{ID: "alpha", Path: "Alpha.md", Name: "Alpha"},
	}
	out, _, err := runCmd(t, mock, "get", "alpha", "--output", "json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "Alpha.md") {
		t.Errorf("expected JSON output to contain path, got: %s", out)
	}
}

func TestProjectsCreate_Success(t *testing.T) {
	mock := &mockRepo{
		createProject: &projects.Project{ID: "new-proj", Path: "New Proj.md", Name: "New Proj"},
	}
	out, _, err := runCmd(t, mock, "create", "--name", "New Proj", "--tag", "tech/dev/go")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.lastCreate.Name != "New Proj" {
		t.Errorf("expected name 'New Proj', got '%s'", mock.lastCreate.Name)
	}
	if !strings.Contains(out, "new-proj") {
		t.Errorf("expected output to contain new ID, got: %s", out)
	}
}

func TestProjectsCreate_RejectsLegacyStatus(t *testing.T) {
	mock := &mockRepo{}
	_, _, err := runCmd(t, mock, "create", "--name", "X", "--status", "Planning")
	if err == nil {
		t.Fatal("expected error when status flag is set")
	}
}

func TestProjectsCreate_RequiresName(t *testing.T) {
	mock := &mockRepo{}
	_, _, err := runCmd(t, mock, "create")
	if err == nil {
		t.Fatal("expected error when name flag missing")
	}
}
