package tasks

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/emiliopalmerini/modron/internal/shared/todoist"
)

const projectLabelPrefix = "project_"

type TodoistRepository struct {
	client *todoist.Client
}

func NewTodoistRepository(client *todoist.Client) *TodoistRepository {
	return &TodoistRepository{client: client}
}

func (r *TodoistRepository) Query(ctx context.Context, f Filter) (*QueryResult, error) {
	status, err := normalizeStatus(f.Status)
	if err != nil {
		return nil, err
	}

	var all []Task
	if status == "" || status == "open" {
		active, err := r.client.GetTasks(ctx, todoist.TaskQueryParams{Limit: 100})
		if err != nil {
			return nil, err
		}
		for _, task := range active.Results {
			all = append(all, todoistTaskToTask(task, "open"))
		}
	}
	if status == "" || status == "done" {
		since, until := completionRange(f)
		completed, err := r.client.GetCompletedByCompletionDate(ctx, todoist.CompletedQueryParams{
			Since: since,
			Until: until,
			Limit: 100,
		})
		if err != nil {
			return nil, err
		}
		for _, task := range completed.Items {
			all = append(all, todoistTaskToTask(task, "done"))
		}
	}

	filtered := filterTasks(all, f)
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Due == filtered[j].Due {
			return filtered[i].Name < filtered[j].Name
		}
		if filtered[i].Due == "" {
			return false
		}
		if filtered[j].Due == "" {
			return true
		}
		return filtered[i].Due < filtered[j].Due
	})
	return paginateTasks(filtered, f), nil
}

func completionRange(f Filter) (string, string) {
	now := time.Now().UTC()
	since := normalizeDateTime(f.DueAfter, false)
	if since == "" {
		since = now.AddDate(0, 0, -90).Format(time.RFC3339)
	}
	until := normalizeDateTime(f.DueBefore, true)
	if until == "" {
		until = now.Format(time.RFC3339)
	}
	return since, until
}

func normalizeDateTime(value string, endOfDay bool) string {
	if value == "" {
		return ""
	}
	if strings.Contains(value, "T") {
		return value
	}
	if endOfDay {
		return value + "T23:59:59Z"
	}
	return value + "T00:00:00Z"
}

func (r *TodoistRepository) Get(ctx context.Context, id string) (*Task, error) {
	task, err := r.client.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	mapped := todoistTaskToTask(*task, "open")
	return &mapped, nil
}

func (r *TodoistRepository) Create(ctx context.Context, p CreateParams) (*Task, error) {
	status, err := normalizeStatus(p.Status)
	if err != nil {
		return nil, err
	}
	if status == "" {
		status = "open"
	}
	req := todoist.TaskRequest{
		Content:     p.Name,
		DueDate:     p.Due,
		ParentID:    p.ParentTaskID,
		Labels:      labelsForProject(p.ProjectID),
		Description: metadataDescription("", p.ProjectID, p.SourceID, p.SourceURL),
	}
	created, err := r.client.CreateTask(ctx, req)
	if err != nil {
		return nil, err
	}
	if status == "done" {
		if err := r.client.CloseTask(ctx, created.ID); err != nil {
			return nil, err
		}
	}
	mapped := todoistTaskToTask(*created, status)
	return &mapped, nil
}

func (r *TodoistRepository) Update(ctx context.Context, p UpdateParams) (*Task, error) {
	req := todoist.TaskRequest{
		Content:     p.Name,
		Description: metadataDescription(p.Description, p.ProjectID, "", ""),
		DueDate:     p.Due,
		ParentID:    p.ParentTaskID,
		Labels:      labelsForProject(p.ProjectID),
	}
	updated, err := r.client.UpdateTask(ctx, p.ID, req)
	if err != nil {
		return nil, err
	}
	status := "open"
	if p.Status != "" {
		status, err = normalizeStatus(p.Status)
		if err != nil {
			return nil, err
		}
		if status == "done" {
			if err := r.client.CloseTask(ctx, p.ID); err != nil {
				return nil, err
			}
		}
	}
	mapped := todoistTaskToTask(*updated, status)
	return &mapped, nil
}

func (r *TodoistRepository) Complete(ctx context.Context, id string) error {
	return r.client.CloseTask(ctx, id)
}

func todoistTaskToTask(t todoist.Task, status string) Task {
	due := ""
	if t.Due != nil {
		due = t.Due.Date
	}
	return Task{
		ID:          t.ID,
		URL:         t.URL,
		Name:        t.Content,
		Status:      status,
		Due:         due,
		Description: t.Description,
		Labels:      t.Labels,
		CompletedAt: t.CompletedAt,
		ProjectIDs:  projectIDsFromLabels(t.Labels),
		ParentTask:  oneIfSet(t.ParentID),
	}
}

func filterTasks(tasks []Task, f Filter) []Task {
	filtered := make([]Task, 0, len(tasks))
	label := projectLabel(f.ProjectID)
	for _, task := range tasks {
		if f.Name != "" && !strings.Contains(strings.ToLower(task.Name), strings.ToLower(f.Name)) {
			continue
		}
		if f.ProjectID != "" && !hasLabel(task.Labels, label) {
			continue
		}
		if f.DueAfter != "" && task.Due != "" && task.Due < f.DueAfter {
			continue
		}
		if f.DueBefore != "" && task.Due != "" && task.Due > f.DueBefore {
			continue
		}
		filtered = append(filtered, task)
	}
	return filtered
}

func paginateTasks(tasks []Task, f Filter) *QueryResult {
	pageSize := f.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 50
	}
	offset := 0
	if f.StartCursor != "" {
		parsed, err := strconv.Atoi(f.StartCursor)
		if err == nil && parsed > 0 {
			offset = parsed
		}
	}
	if offset > len(tasks) {
		offset = len(tasks)
	}
	end := offset + pageSize
	if end > len(tasks) {
		end = len(tasks)
	}
	result := &QueryResult{Tasks: tasks[offset:end]}
	if end < len(tasks) {
		result.HasMore = true
		result.NextCursor = strconv.Itoa(end)
	}
	return result
}

func normalizeStatus(status string) (string, error) {
	switch status {
	case "", "open", "done":
		return status, nil
	case "Not Started":
		return "open", nil
	case "Done":
		return "done", nil
	case "In progress", "Archived":
		return "", fmt.Errorf("status %q is no longer supported; use open or done", status)
	default:
		return "", fmt.Errorf("invalid status %q; valid options: open, done", status)
	}
}

func labelsForProject(projectID string) []string {
	if projectID == "" {
		return nil
	}
	return []string{projectLabel(projectID)}
}

func projectLabel(projectID string) string {
	if projectID == "" {
		return ""
	}
	return projectLabelPrefix + projectID
}

func metadataDescription(description, projectID, sourceID, sourceURL string) string {
	if projectID == "" && sourceID == "" && sourceURL == "" {
		return description
	}
	footerParts := make([]string, 0, 3)
	if projectID != "" {
		footerParts = append(footerParts, "modron_project_id: "+projectID)
	}
	if sourceID != "" {
		footerParts = append(footerParts, "modron_source_notion_id: "+sourceID)
	}
	if sourceURL != "" {
		footerParts = append(footerParts, "modron_source_notion_url: "+sourceURL)
	}
	footer := strings.Join(footerParts, "\n")
	if description == "" {
		return footer
	}
	if strings.Contains(description, footer) {
		return description
	}
	return strings.TrimSpace(description) + "\n\n" + footer
}

func projectIDsFromLabels(labels []string) []string {
	ids := make([]string, 0)
	for _, label := range labels {
		if strings.HasPrefix(label, projectLabelPrefix) {
			ids = append(ids, strings.TrimPrefix(label, projectLabelPrefix))
		}
	}
	return ids
}

func hasLabel(labels []string, wanted string) bool {
	for _, label := range labels {
		if label == wanted {
			return true
		}
	}
	return false
}

func oneIfSet(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
