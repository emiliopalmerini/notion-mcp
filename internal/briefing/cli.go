package briefing

import (
	"encoding/json"
	"fmt"

	"github.com/emiliopalmerini/modron/internal/projects"
	"github.com/emiliopalmerini/modron/internal/tasks"
	"github.com/spf13/cobra"
)

func NewCommand(service *Service) *cobra.Command {
	root := &cobra.Command{
		Use:   "briefing",
		Short: "Prepare workflow briefing context and journal stubs",
	}
	root.AddCommand(
		newDayStartCmd(service),
		newDayEndCmd(service),
		newPlanWeekCmd(service),
		newReviewWeekCmd(service),
	)
	return root
}

func newDayStartCmd(service *Service) *cobra.Command {
	var date, output string
	cmd := &cobra.Command{
		Use:   "day-start",
		Short: "Prepare the day-start briefing",
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := service.DayStart(cmd.Context(), date)
			if err != nil {
				return fmt.Errorf("Day start briefing failed: %w", err)
			}
			return writeDailyBriefing(cmd, result, output)
		},
	}
	addDailyFlags(cmd, &date, &output)
	return cmd
}

func newDayEndCmd(service *Service) *cobra.Command {
	var date, output string
	cmd := &cobra.Command{
		Use:   "day-end",
		Short: "Prepare the day-end briefing",
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := service.DayEnd(cmd.Context(), date)
			if err != nil {
				return fmt.Errorf("Day end briefing failed: %w", err)
			}
			return writeDailyBriefing(cmd, result, output)
		},
	}
	addDailyFlags(cmd, &date, &output)
	return cmd
}

func newPlanWeekCmd(service *Service) *cobra.Command {
	var week, output string
	cmd := &cobra.Command{
		Use:   "plan-week",
		Short: "Prepare the weekly planning briefing",
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := service.PlanWeek(cmd.Context(), week)
			if err != nil {
				return fmt.Errorf("Plan week briefing failed: %w", err)
			}
			return writeWeeklyBriefing(cmd, result, output)
		},
	}
	addWeeklyFlags(cmd, &week, &output)
	return cmd
}

func newReviewWeekCmd(service *Service) *cobra.Command {
	var week, output string
	cmd := &cobra.Command{
		Use:   "review-week",
		Short: "Prepare the weekly review briefing",
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := service.ReviewWeek(cmd.Context(), week)
			if err != nil {
				return fmt.Errorf("Review week briefing failed: %w", err)
			}
			return writeWeeklyBriefing(cmd, result, output)
		},
	}
	addWeeklyFlags(cmd, &week, &output)
	return cmd
}

func addDailyFlags(cmd *cobra.Command, date, output *string) {
	cmd.Flags().StringVar(date, "date", "", "Briefing date in YYYY-MM-DD format (default: today)")
	cmd.Flags().StringVar(output, "output", "text", "Output format: text or json")
}

func addWeeklyFlags(cmd *cobra.Command, week, output *string) {
	cmd.Flags().StringVar(week, "week", "", "ISO week in YYYY-Www format (default: current week)")
	cmd.Flags().StringVar(output, "output", "text", "Output format: text or json")
}

func writeDailyBriefing(cmd *cobra.Command, result *DailyBriefing, output string) error {
	if output == "json" {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "## %s - %s\n\n", result.Workflow, result.Date)
	writeJournal(cmd, result.Journal)
	if len(result.Projects) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Projects (%d)\n", len(result.Projects))
		writeProjects(cmd, result.Projects)
	}
	if len(result.Overdue) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Overdue (%d)\n", len(result.Overdue))
		writeTasks(cmd, result.Overdue)
	}
	if len(result.Completed) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Completed (%d)\n", len(result.Completed))
		writeTasks(cmd, result.Completed)
	}
	if len(result.OpenTasks) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Open Tasks (%d)\n", len(result.OpenTasks))
		writeTasks(cmd, result.OpenTasks)
	}
	return nil
}

func writeWeeklyBriefing(cmd *cobra.Command, result *WeeklyBriefing, output string) error {
	if output == "json" {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "## %s - %s\n\n", result.Workflow, result.Week)
	fmt.Fprintf(cmd.OutOrStdout(), "Week: %s to %s\n", result.WeekStart, result.WeekEnd)
	writeJournal(cmd, result.Journal)
	if len(result.Projects) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Projects (%d)\n", len(result.Projects))
		writeProjects(cmd, result.Projects)
	}
	if len(result.OpenTasks) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Open Tasks (%d)\n", len(result.OpenTasks))
		writeTasks(cmd, result.OpenTasks)
	}
	if len(result.Completed) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Completed (%d)\n", len(result.Completed))
		writeTasks(cmd, result.Completed)
	}
	if len(result.BlackholeInbox) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n### Blackhole Inbox (%d)\n", len(result.BlackholeInbox))
		for _, entry := range result.BlackholeInbox {
			fmt.Fprintf(cmd.OutOrStdout(), "- %s [%s]\n", entry.Name, entry.ID)
		}
	}
	if result.Workflow == "review-week" {
		fmt.Fprintf(cmd.OutOrStdout(), "\nDaily notes found: %d/7\n", result.DailyNotesFound)
	}
	return nil
}

func writeJournal(cmd *cobra.Command, journal JournalNote) {
	if journal.Created {
		fmt.Fprintf(cmd.OutOrStdout(), "Journal note created: %s\n", journal.Path)
		return
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Journal note exists: %s\n", journal.Path)
}

func writeProjects(cmd *cobra.Command, items []projects.Project) {
	for _, project := range items {
		fmt.Fprintf(cmd.OutOrStdout(), "- %s [%s]", project.Name, project.ID)
		if project.Status != "" {
			fmt.Fprintf(cmd.OutOrStdout(), ", Status: %s", project.Status)
		}
		if project.Path != "" {
			fmt.Fprintf(cmd.OutOrStdout(), ", Path: %s", project.Path)
		}
		fmt.Fprintln(cmd.OutOrStdout())
	}
}

func writeTasks(cmd *cobra.Command, items []tasks.Task) {
	for _, task := range items {
		fmt.Fprintf(cmd.OutOrStdout(), "- %s [%s]", task.Name, task.ID)
		if due := task.Due; due != "" {
			fmt.Fprintf(cmd.OutOrStdout(), ", Due: %s", due)
		}
		fmt.Fprintln(cmd.OutOrStdout())
	}
}
