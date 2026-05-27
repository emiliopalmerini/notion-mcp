package projects

const DatabaseID = "30a7cc4a-ef13-81fd-8b36-fe632b889b70"

var (
	ValidStatuses = []string{"Planning", "In Progress", "Paused", "Backlog", "Done", "Canceled"}
)

type Project struct {
	ID           string
	URL          string
	Path         string
	Name         string
	Status       string
	Tags         []string
	Summary      string
	TaskIDs      []string
	IsBlocking   []string
	BlockedBy    []string
	LegacyNotion string
}

type Filter struct {
	Status      string
	Tag         string
	Name        string
	SortBy      string
	SortDir     string
	PageSize    int
	StartCursor string
}

type CreateParams struct {
	Name      string
	Status    string
	Tag       string
	Tags      string
	Summary   string
	SourceID  string
	SourceURL string
}
