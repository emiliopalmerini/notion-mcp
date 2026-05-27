package projects

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func NewCommand(repo Repository) *cobra.Command {
	root := &cobra.Command{
		Use:   "projects",
		Short: "Query and create Obsidian projects",
	}
	root.AddCommand(newQueryCmd(repo), newGetCmd(repo), newCreateCmd(repo))
	return root
}

func newQueryCmd(repo Repository) *cobra.Command {
	var (
		f      Filter
		output string
	)
	cmd := &cobra.Command{
		Use:   "query",
		Short: "Query projects from the Obsidian vault",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := validateStatus(f.Status); err != nil {
				return err
			}
			result, err := repo.Query(cmd.Context(), f)
			if err != nil {
				return fmt.Errorf("Query failed: %w", err)
			}
			return writeQueryResult(cmd, result, output)
		},
	}
	cmd.Flags().StringVar(&f.Status, "status", "", "Filter by status: "+strings.Join(ValidStatuses, ", "))
	cmd.Flags().StringVar(&f.Tag, "tag", "", "Filter by vault tag")
	cmd.Flags().StringVar(&f.Name, "name", "", "Filter by name (contains match)")
	cmd.Flags().StringVar(&f.SortBy, "sort-by", "", "Property to sort by (default: name)")
	cmd.Flags().StringVar(&f.SortDir, "sort-direction", "", "Sort direction: ascending or descending (default: ascending)")
	cmd.Flags().IntVar(&f.PageSize, "page-size", 0, "Number of results (1-100, default 50)")
	cmd.Flags().StringVar(&f.StartCursor, "start-cursor", "", "Pagination cursor from previous query")
	cmd.Flags().StringVar(&output, "output", "text", "Output format: text or json")
	return cmd
}

func newGetCmd(repo Repository) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "get <project_id>",
		Short: "Get an Obsidian project by project_id",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, err := repo.Get(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("Get failed: %w", err)
			}
			return writeProject(cmd, project, output)
		},
	}
	cmd.Flags().StringVar(&output, "output", "text", "Output format: text or json")
	return cmd
}

func newCreateCmd(repo Repository) *cobra.Command {
	var p CreateParams
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new project note in Obsidian",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if p.Status == "" {
				p.Status = "Planning"
			}
			if err := validateStatus(p.Status); err != nil {
				return err
			}
			project, err := repo.Create(cmd.Context(), p)
			if err != nil {
				return fmt.Errorf("Create failed: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created project: **%s**\nID: %s\nURL: %s\n", project.Name, project.ID, project.URL)
			return nil
		},
	}
	cmd.Flags().StringVar(&p.Name, "name", "", "Project name")
	cmd.Flags().StringVar(&p.Status, "status", "", "Project status: "+strings.Join(ValidStatuses, ", ")+" (default: Planning)")
	cmd.Flags().StringVar(&p.Tag, "tag", "", "Project vault tag")
	cmd.Flags().StringVar(&p.Tags, "tags", "", "Comma-separated vault tags")
	cmd.Flags().StringVar(&p.Summary, "summary", "", "Brief project description")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func writeProject(cmd *cobra.Command, project *Project, output string) error {
	switch output {
	case "json":
		return json.NewEncoder(cmd.OutOrStdout()).Encode(project)
	default:
		fmt.Fprintf(cmd.OutOrStdout(), "**%s** [%s]\nPath: %s\n", project.Name, project.ID, project.Path)
		if project.Status != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "Status: %s\n", project.Status)
		}
		if project.URL != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "URL: %s\n", project.URL)
		}
		if len(project.Tags) > 0 {
			fmt.Fprintf(cmd.OutOrStdout(), "Tags: %s\n", strings.Join(project.Tags, ", "))
		}
		return nil
	}
}

func writeQueryResult(cmd *cobra.Command, r *QueryResult, output string) error {
	switch output {
	case "json":
		payload := map[string]any{
			"results":     r.Projects,
			"has_more":    r.HasMore,
			"next_cursor": r.NextCursor,
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(payload)
	default:
		fmt.Fprint(cmd.OutOrStdout(), formatQueryResult(r))
		return nil
	}
}

func formatQueryResult(r *QueryResult) string {
	if len(r.Projects) == 0 {
		return "No projects found.\n"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Found %d project(s):\n\n", len(r.Projects))
	for _, p := range r.Projects {
		fmt.Fprintf(&sb, "- **%s** [%s]", p.Name, p.ID)
		if p.Status != "" {
			fmt.Fprintf(&sb, " - Status: %s", p.Status)
		}
		if len(p.Tags) > 0 {
			fmt.Fprintf(&sb, " - Tags: %s", strings.Join(p.Tags, ", "))
		}
		sb.WriteString("\n")
	}
	if r.HasMore {
		fmt.Fprintf(&sb, "\n_More results available. Use start_cursor: `%s`_\n", r.NextCursor)
	}
	return sb.String()
}

func validateStatus(value string) error {
	if value == "" || isValid(value, ValidStatuses) {
		return nil
	}
	return fmt.Errorf("invalid status %q; valid values: %s", value, strings.Join(ValidStatuses, ", "))
}

func isValid(value string, valid []string) bool {
	for _, v := range valid {
		if v == value {
			return true
		}
	}
	return false
}
