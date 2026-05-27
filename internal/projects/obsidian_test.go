package projects

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emiliopalmerini/modron/internal/shared/vault"
)

func TestObsidianRepository_CreateWritesModronFooter(t *testing.T) {
	root := t.TempDir()
	repo := NewObsidianRepository(vault.NewClient(root))

	project, err := repo.Create(context.Background(), CreateParams{
		Name:      "PlayerDBs",
		Status:    "In Progress",
		Tag:       "tech/dev/go",
		Summary:   "Tool per gestire database di giocatori.",
		SourceID:  "notion-project-id",
		SourceURL: "https://notion.so/notion-project-id",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(root, project.Path))
	if err != nil {
		t.Fatalf("reading note: %v", err)
	}
	content := string(data)
	if strings.Contains(content, "project_id:") && strings.Contains(strings.Split(content, "---")[1], "project_id:") {
		t.Fatalf("project_id should not be in frontmatter:\n%s", content)
	}
	if !strings.Contains(strings.Split(content, "---")[1], "status: In Progress") {
		t.Fatalf("expected project status in frontmatter:\n%s", content)
	}
	if !strings.Contains(content, "```modron\nproject_id: playerdbs\nsource_notion_id: notion-project-id") {
		t.Fatalf("expected fenced modron footer, got:\n%s", content)
	}

	loaded, err := repo.Get(context.Background(), "playerdbs")
	if err != nil {
		t.Fatalf("getting project: %v", err)
	}
	if loaded.LegacyNotion != "notion-project-id" {
		t.Errorf("expected legacy notion id, got %q", loaded.LegacyNotion)
	}
	if loaded.Status != "In Progress" {
		t.Errorf("expected status In Progress, got %q", loaded.Status)
	}
}

func TestParseModronBlock(t *testing.T) {
	got := parseModronBlock("# X\n\n```modron\nproject_id: alpha\nsource_notion_id: n1\n```\n")
	if got.ProjectID != "alpha" || got.SourceNotionID != "n1" {
		t.Fatalf("unexpected block: %+v", got)
	}
}
