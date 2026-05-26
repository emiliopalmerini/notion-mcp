package migrate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/emiliopalmerini/modron/internal/projects"
	"github.com/emiliopalmerini/modron/internal/shared/vault"
	"github.com/emiliopalmerini/modron/internal/tasks"
)

type Service struct {
	legacyProjects projects.Repository
	legacyTasks    tasks.Repository
	projects       projects.Repository
	tasks          tasks.Repository
	statePath      string
}

func NewService(legacyProjects projects.Repository, legacyTasks tasks.Repository, projectsRepo projects.Repository, tasksRepo tasks.Repository) *Service {
	return &Service{
		legacyProjects: legacyProjects,
		legacyTasks:    legacyTasks,
		projects:       projectsRepo,
		tasks:          tasksRepo,
		statePath:      defaultStatePath(),
	}
}

func (s *Service) BuildPlan(ctx context.Context) (*Plan, error) {
	legacyProjects, err := s.legacyProjects.Query(ctx, projects.Filter{PageSize: 100})
	if err != nil {
		return nil, fmt.Errorf("querying Notion projects: %w", err)
	}
	legacyTasks, err := s.legacyTasks.Query(ctx, tasks.Filter{PageSize: 100})
	if err != nil {
		return nil, fmt.Errorf("querying Notion tasks: %w", err)
	}

	plan := &Plan{}
	projectIDsBySource := make(map[string]string)
	for _, project := range legacyProjects.Projects {
		projectID := vault.Slug(project.Name)
		if projectID == "" {
			projectID = project.ID
		}
		projectIDsBySource[project.ID] = projectID
		plan.Projects = append(plan.Projects, ProjectPlan{
			SourceID:   project.ID,
			SourceURL:  project.URL,
			ProjectID:  projectID,
			Name:       project.Name,
			Tags:       project.Tags,
			Summary:    project.Summary,
			DatesStart: project.DatesStart,
			DatesEnd:   project.DatesEnd,
			LaunchDate: project.LaunchDate,
			Action:     "create",
		})
	}

	for _, task := range legacyTasks.Tasks {
		status, warning := migrateTaskStatus(task.Status)
		if warning != "" {
			plan.Warnings = append(plan.Warnings, warning)
		}
		projectID := ""
		if len(task.ProjectIDs) > 0 {
			projectID = projectIDsBySource[task.ProjectIDs[0]]
			if projectID == "" {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("task %s references unknown project %s", task.ID, task.ProjectIDs[0]))
			}
		}
		if len(task.IsBlocking) > 0 || len(task.BlockedBy) > 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("task %s blocking relations are not migrated", task.ID))
		}
		plan.Tasks = append(plan.Tasks, TaskPlan{
			SourceID:  task.ID,
			SourceURL: task.URL,
			Name:      task.Name,
			Due:       task.Due,
			Status:    status,
			ProjectID: projectID,
			Action:    "create",
		})
	}

	return plan, nil
}

func (s *Service) Apply(ctx context.Context, plan *Plan) (*Plan, error) {
	manifest, err := s.loadManifest()
	if err != nil {
		return nil, err
	}
	applied := &Plan{Warnings: append([]string{}, plan.Warnings...)}
	for _, project := range plan.Projects {
		if targetID := manifest.Projects[project.SourceID]; targetID != "" {
			project.ProjectID = targetID
			project.Action = "skipped"
			applied.Projects = append(applied.Projects, project)
			continue
		}
		created, err := s.projects.Create(ctx, projects.CreateParams{
			Name:       project.Name,
			Tags:       strings.Join(project.Tags, ","),
			Summary:    project.Summary,
			DatesStart: project.DatesStart,
			DatesEnd:   project.DatesEnd,
			LaunchDate: project.LaunchDate,
			SourceID:   project.SourceID,
			SourceURL:  project.SourceURL,
		})
		if err != nil {
			return nil, fmt.Errorf("creating project %s: %w", project.Name, err)
		}
		project.ProjectID = created.ID
		project.Action = "created"
		manifest.Projects[project.SourceID] = created.ID
		applied.Projects = append(applied.Projects, project)
	}

	for _, task := range plan.Tasks {
		if targetID := manifest.Tasks[task.SourceID]; targetID != "" {
			task.TaskID = targetID
			task.Action = "skipped"
			applied.Tasks = append(applied.Tasks, task)
			continue
		}
		created, err := s.tasks.Create(ctx, tasks.CreateParams{
			Name:      task.Name,
			Due:       task.Due,
			Status:    task.Status,
			ProjectID: task.ProjectID,
			SourceID:  task.SourceID,
			SourceURL: task.SourceURL,
		})
		if err != nil {
			return nil, fmt.Errorf("creating task %s: %w", task.Name, err)
		}
		task.TaskID = created.ID
		task.Action = "created"
		manifest.Tasks[task.SourceID] = created.ID
		applied.Tasks = append(applied.Tasks, task)
	}
	if err := s.writeManifest(manifest); err != nil {
		return nil, err
	}
	return applied, nil
}

type manifest struct {
	Projects map[string]string `json:"projects"`
	Tasks    map[string]string `json:"tasks"`
}

func (s *Service) loadManifest() (*manifest, error) {
	m := &manifest{Projects: map[string]string{}, Tasks: map[string]string{}}
	if s.statePath == "" {
		return m, nil
	}
	data, err := os.ReadFile(s.statePath)
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, err
	}
	if m.Projects == nil {
		m.Projects = map[string]string{}
	}
	if m.Tasks == nil {
		m.Tasks = map[string]string{}
	}
	return m, nil
}

func (s *Service) writeManifest(m *manifest) error {
	if s.statePath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.statePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.statePath, append(data, '\n'), 0o644)
}

func defaultStatePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state", "modron", "notion-migration.json")
}

func migrateTaskStatus(status string) (string, string) {
	switch status {
	case "Done", "Archived":
		return "done", ""
	case "Not Started", "In progress", "":
		return "open", ""
	default:
		return "open", fmt.Sprintf("task status %q mapped to open", status)
	}
}
