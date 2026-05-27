package briefing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/emiliopalmerini/modron/internal/blackhole"
	"github.com/emiliopalmerini/modron/internal/projects"
	"github.com/emiliopalmerini/modron/internal/shared/vault"
	"github.com/emiliopalmerini/modron/internal/tasks"
)

const (
	dateLayout       = "2006-01-02"
	dailyNoteDir     = "Daily Notes"
	dailyTemplate    = "Templates/daily-notes-template.md"
	weeklyTemplate   = "Templates/weekly-note-template.md"
	maxBriefingItems = 100
)

type Service struct {
	tasks     tasks.Repository
	projects  projects.Repository
	blackhole blackhole.Repository
	vault     *vault.Client
	now       func() time.Time
}

func NewService(tasksRepo tasks.Repository, projectsRepo projects.Repository, blackholeRepo blackhole.Repository, vaultClient *vault.Client) *Service {
	return &Service{
		tasks:     tasksRepo,
		projects:  projectsRepo,
		blackhole: blackholeRepo,
		vault:     vaultClient,
		now:       time.Now,
	}
}

func (s *Service) DayStart(ctx context.Context, date string) (*DailyBriefing, error) {
	day, err := s.resolveDate(date)
	if err != nil {
		return nil, err
	}
	date = day.Format(dateLayout)
	journal, err := s.ensureDailyJournal(date)
	if err != nil {
		return nil, err
	}
	overdue, err := s.queryTasks(ctx, tasks.Filter{Status: "open", DueBefore: date, PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	open, err := s.queryTasks(ctx, tasks.Filter{Status: "open", PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	projects, err := s.queryProjects(ctx)
	if err != nil {
		return nil, err
	}
	return &DailyBriefing{
		Workflow:  "day-start",
		Date:      date,
		Journal:   journal,
		Projects:  projects,
		Overdue:   overdue,
		OpenTasks: open,
	}, nil
}

func (s *Service) DayEnd(ctx context.Context, date string) (*DailyBriefing, error) {
	day, err := s.resolveDate(date)
	if err != nil {
		return nil, err
	}
	date = day.Format(dateLayout)
	journal, err := s.ensureDailyJournal(date)
	if err != nil {
		return nil, err
	}
	completed, err := s.queryTasks(ctx, tasks.Filter{Status: "done", DueAfter: date, DueBefore: date, PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	open, err := s.queryTasks(ctx, tasks.Filter{Status: "open", PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	projects, err := s.queryProjects(ctx)
	if err != nil {
		return nil, err
	}
	return &DailyBriefing{
		Workflow:  "day-end",
		Date:      date,
		Journal:   journal,
		Projects:  projects,
		Completed: completed,
		OpenTasks: open,
	}, nil
}

func (s *Service) PlanWeek(ctx context.Context, week string) (*WeeklyBriefing, error) {
	r, err := s.resolveWeek(week)
	if err != nil {
		return nil, err
	}
	journal, err := s.ensureWeeklyJournal(r)
	if err != nil {
		return nil, err
	}
	projectsResult, err := s.projects.Query(ctx, projects.Filter{PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	open, err := s.queryTasks(ctx, tasks.Filter{Status: "open", PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	return &WeeklyBriefing{
		Workflow:  "plan-week",
		Week:      r.ID,
		WeekStart: r.Start.Format(dateLayout),
		WeekEnd:   r.End.Format(dateLayout),
		Journal:   journal,
		Projects:  projectsResult.Projects,
		OpenTasks: open,
	}, nil
}

func (s *Service) ReviewWeek(ctx context.Context, week string) (*WeeklyBriefing, error) {
	r, err := s.resolveWeek(week)
	if err != nil {
		return nil, err
	}
	journal, err := s.ensureWeeklyJournal(r)
	if err != nil {
		return nil, err
	}
	completed, err := s.queryTasks(ctx, tasks.Filter{
		Status:    "done",
		DueAfter:  r.Start.Format(dateLayout),
		DueBefore: r.End.Format(dateLayout),
		PageSize:  maxBriefingItems,
	})
	if err != nil {
		return nil, err
	}
	projectsResult, err := s.projects.Query(ctx, projects.Filter{PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	processed := false
	inbox, err := s.blackhole.Query(ctx, blackhole.Filter{Processed: &processed, PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	dailyPaths := s.existingDailyNotes(r)
	return &WeeklyBriefing{
		Workflow:        "review-week",
		Week:            r.ID,
		WeekStart:       r.Start.Format(dateLayout),
		WeekEnd:         r.End.Format(dateLayout),
		Journal:         journal,
		Projects:        projectsResult.Projects,
		Completed:       completed,
		BlackholeInbox:  inbox.Entries,
		DailyNotePaths:  dailyPaths,
		DailyNotesFound: len(dailyPaths),
	}, nil
}

func (s *Service) queryTasks(ctx context.Context, filter tasks.Filter) ([]tasks.Task, error) {
	result, err := s.tasks.Query(ctx, filter)
	if err != nil {
		return nil, err
	}
	return result.Tasks, nil
}

func (s *Service) queryProjects(ctx context.Context) ([]projects.Project, error) {
	result, err := s.projects.Query(ctx, projects.Filter{PageSize: maxBriefingItems})
	if err != nil {
		return nil, err
	}
	return result.Projects, nil
}

func (s *Service) resolveDate(value string) (time.Time, error) {
	if value == "" {
		return s.now().In(time.Local), nil
	}
	day, err := time.Parse(dateLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("date must use YYYY-MM-DD: %w", err)
	}
	return day, nil
}

func (s *Service) resolveWeek(value string) (weekRange, error) {
	var start time.Time
	if value == "" {
		now := s.now().In(time.Local)
		weekday := int(now.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start = midnight(now).AddDate(0, 0, 1-weekday)
		year, week := start.ISOWeek()
		value = fmt.Sprintf("%04d-W%02d", year, week)
	} else {
		parsed, err := parseISOWeek(value)
		if err != nil {
			return weekRange{}, err
		}
		start = parsed
	}
	return weekRange{
		ID:    value,
		Start: start,
		End:   start.AddDate(0, 0, 6),
	}, nil
}

func (s *Service) ensureDailyJournal(date string) (JournalNote, error) {
	relativePath := filepath.Join(dailyNoteDir, date+".md")
	return s.ensureJournal(relativePath, dailyTemplate, map[string]string{
		"{{YYYY-MM-DD}}": date,
		"{{date}}":       date,
		"{{name}}":       date,
		"{{title}}":      date,
	})
}

func (s *Service) ensureWeeklyJournal(r weekRange) (JournalNote, error) {
	relativePath := filepath.Join(dailyNoteDir, r.ID+".md")
	return s.ensureJournal(relativePath, weeklyTemplate, map[string]string{
		"{{YYYY-MM-DD}}": r.Start.Format(dateLayout),
		"{{date}}":       r.Start.Format(dateLayout),
		"{{name}}":       r.ID,
		"{{title}}":      r.ID,
	})
}

func (s *Service) ensureJournal(relativePath, templatePath string, replacements map[string]string) (JournalNote, error) {
	fullPath := filepath.Join(s.vault.Root, relativePath)
	note := JournalNote{Path: fullPath, Template: filepath.Join(s.vault.Root, templatePath)}
	if _, err := os.Stat(fullPath); err == nil {
		return note, nil
	} else if !os.IsNotExist(err) {
		return JournalNote{}, err
	}
	template, err := os.ReadFile(note.Template)
	if err != nil {
		return JournalNote{}, fmt.Errorf("read template %s: %w", note.Template, err)
	}
	content := string(template)
	for marker, value := range replacements {
		content = strings.ReplaceAll(content, marker, value)
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return JournalNote{}, err
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		return JournalNote{}, err
	}
	note.Created = true
	return note, nil
}

func (s *Service) existingDailyNotes(r weekRange) []string {
	paths := make([]string, 0, 7)
	for i := 0; i < 7; i++ {
		relativePath := filepath.Join(dailyNoteDir, r.Start.AddDate(0, 0, i).Format(dateLayout)+".md")
		fullPath := filepath.Join(s.vault.Root, relativePath)
		if _, err := os.Stat(fullPath); err == nil {
			paths = append(paths, fullPath)
		}
	}
	return paths
}

func parseISOWeek(value string) (time.Time, error) {
	parts := strings.Split(value, "-W")
	if len(parts) != 2 {
		return time.Time{}, fmt.Errorf("week must use YYYY-Www")
	}
	year, err := parseFixedInt(parts[0], 4, "year")
	if err != nil {
		return time.Time{}, err
	}
	week, err := parseFixedInt(parts[1], 2, "week")
	if err != nil {
		return time.Time{}, err
	}
	if week < 1 || week > 53 {
		return time.Time{}, fmt.Errorf("week must be between 01 and 53")
	}
	jan4 := time.Date(year, 1, 4, 0, 0, 0, 0, time.Local)
	weekday := int(jan4.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	start := jan4.AddDate(0, 0, 1-weekday+(week-1)*7)
	if y, w := start.ISOWeek(); y != year || w != week {
		return time.Time{}, fmt.Errorf("week %s is not a valid ISO week", value)
	}
	return start, nil
}

func parseFixedInt(value string, width int, name string) (int, error) {
	if len(value) != width {
		return 0, fmt.Errorf("%s must have %d digits", name, width)
	}
	var out int
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%s must be numeric", name)
		}
		out = out*10 + int(r-'0')
	}
	return out, nil
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
