package vault

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Client struct {
	Root string
}

type Note struct {
	Path        string
	Properties  map[string]any
	Body        string
	RawMarkdown string
}

func NewClient(root string) *Client {
	if root == "" {
		root = "~/Documents/bag_of_holding"
	}
	return &Client{Root: ExpandPath(root)}
}

func ExpandPath(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	return path
}

func (c *Client) ReadNote(path string) (*Note, error) {
	fullPath := path
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(c.Root, path)
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, err
	}
	props, body := ParseFrontmatter(string(data))
	return &Note{Path: fullPath, Properties: props, Body: body, RawMarkdown: string(data)}, nil
}

func (c *Client) WriteNote(relativePath string, properties map[string]any, body string) error {
	fullPath := filepath.Join(c.Root, relativePath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return err
	}
	content := RenderFrontmatter(properties) + strings.TrimLeft(body, "\n")
	return os.WriteFile(fullPath, []byte(content), 0o644)
}

func (c *Client) RootMarkdownFiles() ([]string, error) {
	entries, err := os.ReadDir(c.Root)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		paths = append(paths, entry.Name())
	}
	sort.Strings(paths)
	return paths, nil
}

func ParseFrontmatter(content string) (map[string]any, string) {
	props := map[string]any{}
	if !strings.HasPrefix(content, "---\n") {
		return props, content
	}

	end := strings.Index(content[4:], "\n---")
	if end == -1 {
		return props, content
	}
	frontmatter := content[4 : 4+end]
	body := content[4+end+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")

	scanner := bufio.NewScanner(strings.NewReader(frontmatter))
	var currentKey string
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") && currentKey != "" {
			items, _ := props[currentKey].([]string)
			props[currentKey] = append(items, unquote(strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))))
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		currentKey = key
		switch {
		case value == "[]":
			props[key] = []string{}
		case value == "":
			props[key] = []string{}
		default:
			props[key] = unquote(value)
		}
	}
	return props, body
}

func RenderFrontmatter(properties map[string]any) string {
	keys := make([]string, 0, len(properties))
	for key := range properties {
		keys = append(keys, key)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		return frontmatterOrder(keys[i]) < frontmatterOrder(keys[j])
	})

	var sb strings.Builder
	sb.WriteString("---\n")
	for _, key := range keys {
		value := properties[key]
		switch v := value.(type) {
		case []string:
			if len(v) == 0 {
				fmt.Fprintf(&sb, "%s: []\n", key)
				continue
			}
			fmt.Fprintf(&sb, "%s:\n", key)
			for _, item := range v {
				fmt.Fprintf(&sb, "- %s\n", item)
			}
		case string:
			if v != "" {
				fmt.Fprintf(&sb, "%s: %s\n", key, v)
			}
		}
	}
	sb.WriteString("---\n")
	return sb.String()
}

func StringProperty(props map[string]any, key string) string {
	if value, ok := props[key].(string); ok {
		return value
	}
	return ""
}

func StringListProperty(props map[string]any, key string) []string {
	if value, ok := props[key].([]string); ok {
		return value
	}
	if value, ok := props[key].(string); ok && value != "" {
		return []string{value}
	}
	return nil
}

func Slug(value string) string {
	var sb strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ':
			if !lastDash && sb.Len() > 0 {
				sb.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(sb.String(), "-")
}

func HasString(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

func AddUnique(values []string, additions ...string) []string {
	for _, addition := range additions {
		if addition == "" || HasString(values, addition) {
			continue
		}
		values = append(values, addition)
	}
	return values
}

func frontmatterOrder(key string) int {
	switch key {
	case "aliases":
		return 0
	case "tags":
		return 1
	case "project_start":
		return 2
	case "project_end":
		return 3
	case "launch_date":
		return 4
	default:
		return 100
	}
}

func unquote(value string) string {
	return strings.Trim(value, "\"")
}
