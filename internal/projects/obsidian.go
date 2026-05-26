package projects

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/modron/internal/shared/vault"
)

const (
	projectTag = "kind/project"
	indexPath  = "Indexes/Projects.md"
)

type ObsidianRepository struct {
	vault *vault.Client
}

func NewObsidianRepository(vaultClient *vault.Client) *ObsidianRepository {
	return &ObsidianRepository{vault: vaultClient}
}

func (r *ObsidianRepository) Query(_ context.Context, f Filter) (*QueryResult, error) {
	all, err := r.loadProjects()
	if err != nil {
		return nil, err
	}

	filtered := make([]Project, 0, len(all))
	for _, project := range all {
		if f.Name != "" && !strings.Contains(strings.ToLower(project.Name), strings.ToLower(f.Name)) {
			continue
		}
		if f.Tag != "" && !vault.HasString(project.Tags, f.Tag) {
			continue
		}
		if f.DateStartAfter != "" && project.DatesStart < f.DateStartAfter {
			continue
		}
		if f.DateStartBefore != "" && project.DatesStart > f.DateStartBefore {
			continue
		}
		if f.HasLaunchDate && project.LaunchDate == "" {
			continue
		}
		filtered = append(filtered, project)
	}

	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Name < filtered[j].Name })
	return paginate(filtered, f), nil
}

func (r *ObsidianRepository) Get(_ context.Context, id string) (*Project, error) {
	projects, err := r.loadProjects()
	if err != nil {
		return nil, err
	}
	for _, project := range projects {
		if project.ID == id {
			return &project, nil
		}
	}
	return nil, fmt.Errorf("project %q not found", id)
}

func (r *ObsidianRepository) Create(_ context.Context, p CreateParams) (*Project, error) {
	existing, err := r.loadProjects()
	if err != nil {
		return nil, err
	}

	baseID := vault.Slug(p.Name)
	if baseID == "" {
		return nil, fmt.Errorf("project name does not contain a usable slug")
	}
	id := nextAvailableID(baseID, existing)
	filename := nextAvailableFilename(r.vault.Root, p.Name)
	relativePath := filename + ".md"

	tags := splitCSV(p.Tags)
	if p.Tag != "" {
		tags = vault.AddUnique(tags, p.Tag)
	}
	tags = vault.AddUnique(tags, projectTag)

	properties := map[string]any{
		"aliases": []string{p.Name},
		"tags":    tags,
	}
	if p.DatesStart != "" {
		properties["project_start"] = p.DatesStart
	}
	if p.DatesEnd != "" {
		properties["project_end"] = p.DatesEnd
	}
	if p.LaunchDate != "" {
		properties["launch_date"] = p.LaunchDate
	}

	body := renderProjectBody(p.Name, p.Summary, modronBlock{
		ProjectID:      id,
		SourceNotionID: p.SourceID,
		SourceURL:      p.SourceURL,
	})
	if err := r.vault.WriteNote(relativePath, properties, body); err != nil {
		return nil, err
	}
	if err := r.refreshIndex(); err != nil {
		return nil, err
	}

	project := Project{
		ID:           id,
		Path:         relativePath,
		URL:          filepath.Join(r.vault.Root, relativePath),
		Name:         p.Name,
		Tags:         tags,
		Summary:      p.Summary,
		DatesStart:   p.DatesStart,
		DatesEnd:     p.DatesEnd,
		LaunchDate:   p.LaunchDate,
		LegacyNotion: p.SourceID,
	}
	return &project, nil
}

func (r *ObsidianRepository) loadProjects() ([]Project, error) {
	files, err := r.vault.RootMarkdownFiles()
	if err != nil {
		return nil, err
	}
	projects := make([]Project, 0)
	for _, file := range files {
		note, err := r.vault.ReadNote(file)
		if err != nil {
			return nil, err
		}
		project, ok := noteToProject(r.vault.Root, file, note)
		if ok {
			projects = append(projects, project)
		}
	}
	return projects, nil
}

func (r *ObsidianRepository) refreshIndex() error {
	projects, err := r.loadProjects()
	if err != nil {
		return err
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].Name < projects[j].Name })

	properties := map[string]any{
		"aliases": []string{"Projects"},
		"tags":    []string{"kind/index"},
	}
	var body strings.Builder
	body.WriteString("# Projects\n\n")
	body.WriteString("## Links\n\n")
	for _, project := range projects {
		name := strings.TrimSuffix(filepath.Base(project.Path), ".md")
		fmt.Fprintf(&body, "- [[%s]]\n", name)
	}
	return r.vault.WriteNote(indexPath, properties, body.String())
}

func noteToProject(root, path string, note *vault.Note) (Project, bool) {
	props := note.Properties
	modron := parseModronBlock(note.Body)
	id := modron.ProjectID
	tags := vault.StringListProperty(props, "tags")
	if id == "" && !vault.HasString(tags, projectTag) {
		return Project{}, false
	}
	if id == "" {
		id = vault.Slug(strings.TrimSuffix(filepath.Base(path), ".md"))
	}
	name := firstAlias(props)
	if name == "" {
		name = firstHeading(note.Body)
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".md")
	}
	return Project{
		ID:           id,
		Path:         path,
		URL:          filepath.Join(root, path),
		Name:         name,
		Tags:         tags,
		Summary:      firstSectionText(note.Body, "Obiettivo"),
		DatesStart:   vault.StringProperty(props, "project_start"),
		DatesEnd:     vault.StringProperty(props, "project_end"),
		LaunchDate:   vault.StringProperty(props, "launch_date"),
		LegacyNotion: modron.SourceNotionID,
	}, true
}

func paginate(projects []Project, f Filter) *QueryResult {
	pageSize := f.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 50
	}
	offset := 0
	if f.StartCursor != "" {
		parsed, err := strconv.Atoi(f.StartCursor)
		if err == nil && parsed > 0 {
			offset = parsed
		}
	}
	if offset > len(projects) {
		offset = len(projects)
	}
	end := offset + pageSize
	if end > len(projects) {
		end = len(projects)
	}
	result := &QueryResult{Projects: projects[offset:end]}
	if end < len(projects) {
		result.HasMore = true
		result.NextCursor = strconv.Itoa(end)
	}
	return result
}

func nextAvailableID(base string, existing []Project) string {
	used := make(map[string]bool, len(existing))
	for _, project := range existing {
		used[project.ID] = true
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !used[candidate] {
			return candidate
		}
	}
}

func nextAvailableFilename(root, name string) string {
	base := sanitizeFilename(name)
	if base == "" {
		base = "Project"
	}
	if _, err := os.Stat(filepath.Join(root, base+".md")); os.IsNotExist(err) {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s %d", base, i)
		if _, err := os.Stat(filepath.Join(root, candidate+".md")); os.IsNotExist(err) {
			return candidate
		}
	}
}

func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "", "?", "", "\"", "", "<", "", ">", "", "|", "-")
	return strings.TrimSpace(replacer.Replace(name))
}

func renderProjectBody(name, summary string, modron modronBlock) string {
	var body strings.Builder
	fmt.Fprintf(&body, "# %s\n\n", name)
	body.WriteString("## Obiettivo\n\n")
	if summary != "" {
		body.WriteString(summary)
		body.WriteString("\n")
	}
	body.WriteString("\n## Roadmap\n\n")
	body.WriteString("\n## Risorse\n\n")
	body.WriteString("\n## Log\n")
	body.WriteString("\n")
	body.WriteString(renderModronBlock(modron))
	return body.String()
}

type modronBlock struct {
	ProjectID      string
	SourceNotionID string
	SourceURL      string
}

func renderModronBlock(modron modronBlock) string {
	var body strings.Builder
	body.WriteString("```modron\n")
	fmt.Fprintf(&body, "project_id: %s\n", modron.ProjectID)
	if modron.SourceNotionID != "" {
		fmt.Fprintf(&body, "source_notion_id: %s\n", modron.SourceNotionID)
	}
	if modron.SourceURL != "" {
		fmt.Fprintf(&body, "source_notion_url: %s\n", modron.SourceURL)
	}
	body.WriteString("```\n")
	return body.String()
}

func parseModronBlock(body string) modronBlock {
	modron := modronBlock{}
	start := strings.LastIndex(body, "```modron")
	if start == -1 {
		return modron
	}
	block := body[start+len("```modron"):]
	end := strings.Index(block, "```")
	if end == -1 {
		return modron
	}
	for _, line := range strings.Split(block[:end], "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "project_id":
			modron.ProjectID = value
		case "source_notion_id":
			modron.SourceNotionID = value
		case "source_notion_url":
			modron.SourceURL = value
		}
	}
	return modron
}

func splitCSV(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			values = vault.AddUnique(values, part)
		}
	}
	return values
}

func firstAlias(props map[string]any) string {
	aliases := vault.StringListProperty(props, "aliases")
	if len(aliases) > 0 {
		return aliases[0]
	}
	return ""
}

func firstHeading(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

func firstSectionText(body, heading string) string {
	marker := "## " + heading
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != marker {
			continue
		}
		for _, candidate := range lines[i+1:] {
			candidate = strings.TrimSpace(candidate)
			if strings.HasPrefix(candidate, "## ") {
				return ""
			}
			if candidate != "" {
				return candidate
			}
		}
	}
	return ""
}
