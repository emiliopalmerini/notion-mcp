package briefing

import (
	"time"

	"github.com/emiliopalmerini/modron/internal/blackhole"
	"github.com/emiliopalmerini/modron/internal/projects"
	"github.com/emiliopalmerini/modron/internal/tasks"
)

type JournalNote struct {
	Path     string `json:"path"`
	Created  bool   `json:"created"`
	Template string `json:"template"`
}

type DailyBriefing struct {
	Workflow  string             `json:"workflow"`
	Date      string             `json:"date"`
	Journal   JournalNote        `json:"journal"`
	Projects  []projects.Project `json:"projects,omitempty"`
	Overdue   []tasks.Task       `json:"overdue,omitempty"`
	OpenTasks []tasks.Task       `json:"open_tasks,omitempty"`
	Completed []tasks.Task       `json:"completed,omitempty"`
}

type WeeklyBriefing struct {
	Workflow        string             `json:"workflow"`
	Week            string             `json:"week"`
	WeekStart       string             `json:"week_start"`
	WeekEnd         string             `json:"week_end"`
	Journal         JournalNote        `json:"journal"`
	Projects        []projects.Project `json:"projects,omitempty"`
	OpenTasks       []tasks.Task       `json:"open_tasks,omitempty"`
	Completed       []tasks.Task       `json:"completed,omitempty"`
	BlackholeInbox  []blackhole.Entry  `json:"blackhole_inbox,omitempty"`
	DailyNotePaths  []string           `json:"daily_note_paths,omitempty"`
	DailyNotesFound int                `json:"daily_notes_found"`
}

type weekRange struct {
	ID    string
	Start time.Time
	End   time.Time
}
