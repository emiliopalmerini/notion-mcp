package tasks

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func NewCommand(repo Repository) *cobra.Command {
	root := &cobra.Command{
		Use:   "tasks",
		Short: "Query and create Todoist tasks",
	}
	root.AddCommand(newQueryCmd(repo), newGetCmd(repo), newCreateCmd(repo), newUpdateCmd(repo), newCompleteCmd(repo))
	return root
}

func newQueryCmd(repo Repository) *cobra.Command {
	var (
		f      Filter
		output string
	)
	cmd := &cobra.Command{
		Use:   "query",
		Short: "Query tasks from Todoist",
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := normalizeStatus(f.Status)
			if err != nil {
				return err
			}
			f.Status = status
			result, err := repo.Query(cmd.Context(), f)
			if err != nil {
				return fmt.Errorf("Query failed: %w", err)
			}
			return writeQueryResult(cmd, result, output)
		},
	}
	cmd.Flags().StringVar(&f.Status, "status", "", "Filter by status: "+strings.Join(ValidStatuses, ", "))
	cmd.Flags().StringVar(&f.Name, "name", "", "Filter by name (contains match)")
	cmd.Flags().StringVar(&f.DueBefore, "due-before", "", "Filter tasks due on or before this date (ISO-8601)")
	cmd.Flags().StringVar(&f.DueAfter, "due-after", "", "Filter tasks due on or after this date (ISO-8601)")
	cmd.Flags().StringVar(&f.ProjectID, "project-id", "", "Filter by Obsidian project_id")
	cmd.Flags().StringVar(&f.SortBy, "sort-by", "", "Property to sort by (default: Due)")
	cmd.Flags().StringVar(&f.SortDir, "sort-direction", "", "Sort direction: ascending or descending (default: ascending)")
	cmd.Flags().IntVar(&f.PageSize, "page-size", 0, "Number of results (1-100, default 50)")
	cmd.Flags().StringVar(&f.StartCursor, "start-cursor", "", "Pagination cursor from previous query")
	cmd.Flags().StringVar(&output, "output", "text", "Output format: text or json")
	return cmd
}

func newGetCmd(repo Repository) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "get <task_id>",
		Short: "Get a Todoist task by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			task, err := repo.Get(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("Get failed: %w", err)
			}
			return writeTask(cmd, task, output)
		},
	}
	cmd.Flags().StringVar(&output, "output", "text", "Output format: text or json")
	return cmd
}

func newCreateCmd(repo Repository) *cobra.Command {
	var p CreateParams
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new task in Todoist",
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := normalizeStatus(p.Status)
			if err != nil {
				return err
			}
			p.Status = status
			task, err := repo.Create(cmd.Context(), p)
			if err != nil {
				return fmt.Errorf("Create failed: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created task: **%s**\nID: %s\nURL: %s\n", task.Name, task.ID, task.URL)
			return nil
		},
	}
	cmd.Flags().StringVar(&p.Name, "name", "", "Task name")
	cmd.Flags().StringVar(&p.Due, "due", "", "Due date (ISO-8601)")
	cmd.Flags().StringVar(&p.Status, "status", "", "Initial status: open or done (default: open)")
	cmd.Flags().StringVar(&p.ProjectID, "project-id", "", "Obsidian project_id")
	cmd.Flags().StringVar(&p.ParentTaskID, "parent-task-id", "", "Parent Todoist task ID")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newUpdateCmd(repo Repository) *cobra.Command {
	var p UpdateParams
	cmd := &cobra.Command{
		Use:   "update <task_id>",
		Short: "Update a Todoist task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p.ID = args[0]
			status, err := normalizeStatus(p.Status)
			if err != nil {
				return err
			}
			p.Status = status
			task, err := repo.Update(cmd.Context(), p)
			if err != nil {
				return fmt.Errorf("Update failed: %w", err)
			}
			return writeTask(cmd, task, "text")
		},
	}
	cmd.Flags().StringVar(&p.Name, "name", "", "Task name")
	cmd.Flags().StringVar(&p.Due, "due", "", "Due date (ISO-8601)")
	cmd.Flags().StringVar(&p.Status, "status", "", "Task status: open or done")
	cmd.Flags().StringVar(&p.ProjectID, "project-id", "", "Obsidian project_id")
	cmd.Flags().StringVar(&p.ParentTaskID, "parent-task-id", "", "Parent Todoist task ID")
	cmd.Flags().StringVar(&p.Description, "description", "", "Task description")
	return cmd
}

func newCompleteCmd(repo Repository) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "complete <task_id>",
		Short: "Mark a Todoist task complete",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := repo.Complete(cmd.Context(), args[0]); err != nil {
				return fmt.Errorf("Complete failed: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Completed task: %s\n", args[0])
			return nil
		},
	}
	return cmd
}

func writeQueryResult(cmd *cobra.Command, r *QueryResult, output string) error {
	switch output {
	case "json":
		payload := map[string]any{
			"results":     r.Tasks,
			"has_more":    r.HasMore,
			"next_cursor": r.NextCursor,
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(payload)
	default:
		fmt.Fprint(cmd.OutOrStdout(), formatQueryResult(r))
		return nil
	}
}

func writeTask(cmd *cobra.Command, task *Task, output string) error {
	switch output {
	case "json":
		return json.NewEncoder(cmd.OutOrStdout()).Encode(task)
	default:
		fmt.Fprintf(cmd.OutOrStdout(), "**%s** [%s] — Status: %s", task.Name, task.ID, task.Status)
		if task.Due != "" {
			fmt.Fprintf(cmd.OutOrStdout(), ", Due: %s", task.Due)
		}
		fmt.Fprintln(cmd.OutOrStdout())
		if task.URL != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "URL: %s\n", task.URL)
		}
		return nil
	}
}

func formatQueryResult(r *QueryResult) string {
	if len(r.Tasks) == 0 {
		return "No tasks found.\n"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Found %d task(s):\n\n", len(r.Tasks))
	for _, t := range r.Tasks {
		fmt.Fprintf(&sb, "- **%s** [%s] — Status: %s", t.Name, t.ID, t.Status)
		if t.Due != "" {
			fmt.Fprintf(&sb, ", Due: %s", t.Due)
		}
		sb.WriteString("\n")
	}
	if r.HasMore {
		fmt.Fprintf(&sb, "\n_More results available. Use start_cursor: `%s`_\n", r.NextCursor)
	}
	return sb.String()
}
