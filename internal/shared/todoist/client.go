package todoist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const BaseURL = "https://api.todoist.com/api/v1"

type Client struct {
	token      string
	httpClient *http.Client
	baseURL    string
}

func NewClient(token string) *Client {
	return &Client{
		token:      token,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    BaseURL,
	}
}

func (c *Client) WithBaseURL(baseURL string) *Client {
	c.baseURL = strings.TrimRight(baseURL, "/")
	return c
}

func (c *Client) GetTasks(ctx context.Context, params TaskQueryParams) (*TaskListResponse, error) {
	values := url.Values{}
	addQuery(values, "label", params.Label)
	addQuery(values, "project_id", params.ProjectID)
	addQuery(values, "ids", params.IDs)
	addQuery(values, "cursor", params.Cursor)
	addIntQuery(values, "limit", params.Limit)

	var result TaskListResponse
	if err := c.doJSON(ctx, http.MethodGet, "/tasks", values, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetCompletedByCompletionDate(ctx context.Context, params CompletedQueryParams) (*CompletedTaskListResponse, error) {
	values := url.Values{}
	addQuery(values, "since", params.Since)
	addQuery(values, "until", params.Until)
	addQuery(values, "filter_query", params.FilterQuery)
	addQuery(values, "cursor", params.Cursor)
	addIntQuery(values, "limit", params.Limit)

	var result CompletedTaskListResponse
	if err := c.doJSON(ctx, http.MethodGet, "/tasks/completed/by_completion_date", values, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetTask(ctx context.Context, id string) (*Task, error) {
	var result Task
	if err := c.doJSON(ctx, http.MethodGet, "/tasks/"+url.PathEscape(id), nil, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) CreateTask(ctx context.Context, req TaskRequest) (*Task, error) {
	var result Task
	if err := c.doJSON(ctx, http.MethodPost, "/tasks", nil, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) UpdateTask(ctx context.Context, id string, req TaskRequest) (*Task, error) {
	var result Task
	if err := c.doJSON(ctx, http.MethodPost, "/tasks/"+url.PathEscape(id), nil, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) CloseTask(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodPost, "/tasks/"+url.PathEscape(id)+"/close", nil, nil, nil)
}

func (c *Client) ReopenTask(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodPost, "/tasks/"+url.PathEscape(id)+"/reopen", nil, nil, nil)
}

func (c *Client) doJSON(ctx context.Context, method, path string, values url.Values, body any, out any) error {
	if c.token == "" {
		return fmt.Errorf("TODOIST_API_TOKEN environment variable is required")
	}

	endpoint := c.baseURL + path
	if len(values) > 0 {
		endpoint += "?" + values.Encode()
	}

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding request body: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("executing request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response body: %w", err)
	}
	if resp.StatusCode >= 400 {
		return &APIError{StatusCode: resp.StatusCode, Message: string(respBody)}
	}
	if out == nil || len(respBody) == 0 || string(respBody) == "null" {
		return nil
	}
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}
	return nil
}

type TaskQueryParams struct {
	Label     string
	ProjectID string
	IDs       string
	Cursor    string
	Limit     int
}

type CompletedQueryParams struct {
	Since       string
	Until       string
	FilterQuery string
	Cursor      string
	Limit       int
}

type TaskListResponse struct {
	Results    []Task  `json:"results"`
	NextCursor *string `json:"next_cursor"`
}

type CompletedTaskListResponse struct {
	Items      []Task  `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type TaskRequest struct {
	Content     string   `json:"content,omitempty"`
	Description string   `json:"description,omitempty"`
	DueDate     string   `json:"due_date,omitempty"`
	ProjectID   string   `json:"project_id,omitempty"`
	ParentID    string   `json:"parent_id,omitempty"`
	Labels      []string `json:"labels,omitempty"`
}

type Task struct {
	ID          string   `json:"id"`
	Content     string   `json:"content"`
	Description string   `json:"description"`
	ProjectID   string   `json:"project_id"`
	ParentID    string   `json:"parent_id"`
	Labels      []string `json:"labels"`
	Due         *Due     `json:"due"`
	CompletedAt string   `json:"completed_at"`
	URL         string   `json:"url"`
}

type Due struct {
	Date        string `json:"date"`
	String      string `json:"string"`
	IsRecurring bool   `json:"is_recurring"`
	Lang        string `json:"lang"`
}

type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("todoist API error (%d): %s", e.StatusCode, e.Message)
}

func addQuery(values url.Values, key, value string) {
	if value != "" {
		values.Set(key, value)
	}
}

func addIntQuery(values url.Values, key string, value int) {
	if value > 0 {
		values.Set(key, fmt.Sprintf("%d", value))
	}
}
