package migrate

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func NewCommand(service *Service) *cobra.Command {
	root := &cobra.Command{
		Use:   "migrate",
		Short: "Migrate legacy workflow data",
	}
	root.AddCommand(newNotionCmd(service))
	return root
}

func newNotionCmd(service *Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "notion",
		Short: "Migrate Notion Projects and Tasks to Obsidian and Todoist",
	}
	cmd.AddCommand(newDryRunCmd(service), newApplyCmd(service))
	return cmd
}

func newDryRunCmd(service *Service) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "dry-run",
		Short: "Build a migration plan without writing new data",
		RunE: func(cmd *cobra.Command, _ []string) error {
			plan, err := service.BuildPlan(cmd.Context())
			if err != nil {
				return err
			}
			if output != "" {
				return writePlanFile(output, plan)
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(plan)
		},
	}
	cmd.Flags().StringVar(&output, "output", "", "Write plan JSON to file")
	return cmd
}

func newApplyCmd(service *Service) *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use:   "apply --input <plan.json>",
		Short: "Apply a migration plan",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if input == "" {
				return fmt.Errorf("--input is required")
			}
			plan, err := readPlanFile(input)
			if err != nil {
				return err
			}
			applied, err := service.Apply(cmd.Context(), plan)
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(applied)
		},
	}
	cmd.Flags().StringVar(&input, "input", "", "Migration plan JSON from dry-run")
	return cmd
}

func writePlanFile(path string, plan *Plan) error {
	data, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func readPlanFile(path string) (*Plan, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var plan Plan
	if err := json.Unmarshal(data, &plan); err != nil {
		return nil, err
	}
	return &plan, nil
}
