package tasks

import (
	"strings"
	"testing"
)

func TestMetadataDescriptionIncludesProjectAndSource(t *testing.T) {
	got := metadataDescription("existing", "playerdbs", "notion-task", "https://notion.so/notion-task")
	for _, want := range []string{
		"existing",
		"modron_project_id: playerdbs",
		"modron_source_notion_id: notion-task",
		"modron_source_notion_url: https://notion.so/notion-task",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in description:\n%s", want, got)
		}
	}
}

func TestCompletionRangeNormalizesDateOnlyBounds(t *testing.T) {
	since, until := completionRange(Filter{DueAfter: "2026-05-01", DueBefore: "2026-05-10"})
	if since != "2026-05-01T00:00:00Z" {
		t.Fatalf("unexpected since: %s", since)
	}
	if until != "2026-05-10T23:59:59Z" {
		t.Fatalf("unexpected until: %s", until)
	}
}
