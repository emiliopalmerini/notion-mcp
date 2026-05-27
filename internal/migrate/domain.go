package migrate

type Plan struct {
	Projects []ProjectPlan `json:"projects"`
	Tasks    []TaskPlan    `json:"tasks"`
	Warnings []string      `json:"warnings"`
}

type ProjectPlan struct {
	SourceID  string   `json:"source_id"`
	SourceURL string   `json:"source_url"`
	ProjectID string   `json:"project_id"`
	Name      string   `json:"name"`
	Status    string   `json:"status"`
	Tags      []string `json:"tags"`
	Summary   string   `json:"summary"`
	Action    string   `json:"action"`
}

type TaskPlan struct {
	SourceID     string `json:"source_id"`
	SourceURL    string `json:"source_url"`
	TaskID       string `json:"task_id,omitempty"`
	Name         string `json:"name"`
	Due          string `json:"due"`
	Status       string `json:"status"`
	ProjectID    string `json:"project_id"`
	ParentTaskID string `json:"parent_task_id,omitempty"`
	Action       string `json:"action"`
}
