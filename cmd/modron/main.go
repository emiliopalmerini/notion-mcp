package main

import (
	"fmt"
	"os"

	"github.com/emiliopalmerini/modron/internal/blackhole"
	"github.com/emiliopalmerini/modron/internal/briefing"
	"github.com/emiliopalmerini/modron/internal/migrate"
	"github.com/emiliopalmerini/modron/internal/projects"
	"github.com/emiliopalmerini/modron/internal/shared/notion"
	"github.com/emiliopalmerini/modron/internal/shared/todoist"
	"github.com/emiliopalmerini/modron/internal/shared/vault"
	"github.com/emiliopalmerini/modron/internal/tasks"
	"github.com/spf13/cobra"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run() error {
	notionClient := notion.NewClient(os.Getenv("NOTION_TOKEN"))
	todoistClient := todoist.NewClient(os.Getenv("TODOIST_API_TOKEN"))
	vaultClient := vault.NewClient(os.Getenv("MODRON_VAULT_PATH"))

	root := &cobra.Command{
		Use:           "modron",
		Short:         "Deterministic CLI for personal workflow stores",
		SilenceUsage:  true,
		SilenceErrors: false,
	}

	root.AddCommand(
		tasks.NewCommand(tasks.NewTodoistRepository(todoistClient)),
		projects.NewCommand(projects.NewObsidianRepository(vaultClient)),
		blackhole.NewCommand(blackhole.NewNotionRepository(notionClient)),
		briefing.NewCommand(briefing.NewService(
			tasks.NewTodoistRepository(todoistClient),
			projects.NewObsidianRepository(vaultClient),
			blackhole.NewNotionRepository(notionClient),
			vaultClient,
		)),
		migrate.NewCommand(migrate.NewService(
			projects.NewNotionRepository(notionClient),
			tasks.NewNotionRepository(notionClient),
			projects.NewObsidianRepository(vaultClient),
			tasks.NewTodoistRepository(todoistClient),
		)),
	)

	return root.Execute()
}
