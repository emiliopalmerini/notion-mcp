package tasks

import "context"

type QueryResult struct {
	Tasks      []Task
	HasMore    bool
	NextCursor string
}

type Repository interface {
	Query(ctx context.Context, filter Filter) (*QueryResult, error)
	Get(ctx context.Context, id string) (*Task, error)
	Create(ctx context.Context, params CreateParams) (*Task, error)
	Update(ctx context.Context, params UpdateParams) (*Task, error)
	Complete(ctx context.Context, id string) error
}
