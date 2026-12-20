package noctask

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrNotFound = errors.New("task not found")

type Store interface {
	List(ctx context.Context) ([]Task, error)
	Get(ctx context.Context, id int64) (Task, error)
	Summary(ctx context.Context) (Summary, error)
	ListAssignees(ctx context.Context) ([]AssigneeOption, error)
	Create(ctx context.Context, input Input, createdBy *int64) (Task, error)
	Update(ctx context.Context, id int64, input Input) (Task, error)
	Move(ctx context.Context, id int64, input MoveInput) (Task, error)
	Delete(ctx context.Context, id int64) error
}

type MySQLStore struct {
	db    *sql.DB
	nowFn func() time.Time
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{
		db:    db,
		nowFn: func() time.Time { return time.Now().UTC() },
	}
}

const taskSelect = `
	SELECT t.id, t.title, COALESCE(t.description, ''), t.status, t.priority, t.category,
	       t.device_id, COALESCE(d.name, ''), t.subject_name,
	       t.assignee_id, COALESCE(ua.name, ''),
	       t.created_by, COALESCE(uc.name, ''),
	       t.due_at, COALESCE(t.resolution_note, ''), t.completed_at,
	       t.position, t.created_at, t.updated_at
	FROM noc_tasks t
	LEFT JOIN rtrwnet_devices d ON d.id = t.device_id
	LEFT JOIN users ua ON ua.id = t.assignee_id
	LEFT JOIN users uc ON uc.id = t.created_by`

func (s *MySQLStore) List(ctx context.Context) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx,
		taskSelect+`
		 ORDER BY FIELD(t.status, 'backlog', 'todo', 'in_progress', 'done'),
		          t.position ASC,
		          FIELD(t.priority, 'critical', 'high', 'medium', 'low'),
		          t.id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list noc tasks: %w", err)
	}
	defer rows.Close()

	now := s.nowFn().UTC()
	items := make([]Task, 0)
	for rows.Next() {
		item, err := scanTask(rows, now)
		if err != nil {
			return nil, fmt.Errorf("scan noc task: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate noc tasks: %w", err)
	}
	return items, nil
}

func (s *MySQLStore) Get(ctx context.Context, id int64) (Task, error) {
	row := s.db.QueryRowContext(ctx, taskSelect+` WHERE t.id = ?`, id)
	item, err := scanTask(row, s.nowFn().UTC())
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	if err != nil {
		return Task{}, fmt.Errorf("get noc task %d: %w", id, err)
	}
	return item, nil
}

func (s *MySQLStore) Summary(ctx context.Context) (Summary, error) {
	now := s.nowFn().UTC()
	var sum Summary
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*),
		        COALESCE(SUM(CASE WHEN status = 'backlog' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status = 'todo' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status = 'in_progress' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status = 'done' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status <> 'done' AND due_at IS NOT NULL AND due_at < ? THEN 1 ELSE 0 END), 0)
		 FROM noc_tasks`,
		now,
	).Scan(&sum.Total, &sum.Backlog, &sum.Todo, &sum.InProgress, &sum.Done, &sum.Overdue)
	if err != nil {
		return Summary{}, fmt.Errorf("summarize noc tasks: %w", err)
	}
	sum.Active = sum.Backlog + sum.Todo + sum.InProgress
	return sum, nil
}

func (s *MySQLStore) ListAssignees(ctx context.Context) ([]AssigneeOption, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.name, COALESCE(r.name, '')
		 FROM users u
		 LEFT JOIN roles r ON r.id = u.role_id
		 WHERE u.is_active = 1
		 ORDER BY u.name ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list task assignees: %w", err)
	}
	defer rows.Close()

	out := make([]AssigneeOption, 0)
	for rows.Next() {
		var opt AssigneeOption
		if err := rows.Scan(&opt.ID, &opt.Name, &opt.RoleName); err != nil {
			return nil, fmt.Errorf("scan task assignee: %w", err)
		}
		out = append(out, opt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task assignees: %w", err)
	}
	return out, nil
}

func (s *MySQLStore) Create(ctx context.Context, input Input, createdBy *int64) (Task, error) {
	input.Normalize()
	if err := input.Validate(); err != nil {
		return Task{}, err
	}

	var maxPos sql.NullInt64
	_ = s.db.QueryRowContext(ctx, `SELECT MAX(position) FROM noc_tasks WHERE status = ?`, string(input.Status)).Scan(&maxPos)
	nextPos := 0
	if maxPos.Valid {
		nextPos = int(maxPos.Int64) + 1
	}

	var completedAt any
	if input.Status == StatusDone {
		completedAt = s.nowFn().UTC()
	}

	result, err := s.db.ExecContext(ctx,
		`INSERT INTO noc_tasks (
			title, description, status, priority, category,
			device_id, subject_name, assignee_id, created_by,
			due_at, resolution_note, completed_at, position
		) VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)`,
		input.Title, input.Description, string(input.Status), string(input.Priority), string(input.Category),
		nullInt64Ptr(input.DeviceID), input.SubjectName, nullInt64Ptr(input.AssigneeID), nullInt64Ptr(createdBy),
		nullTimePtr(input.DueAt), input.ResolutionNote, completedAt, nextPos,
	)
	if err != nil {
		return Task{}, fmt.Errorf("create noc task: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Task{}, fmt.Errorf("read created noc task id: %w", err)
	}
	return s.Get(ctx, id)
}

func (s *MySQLStore) Update(ctx context.Context, id int64, input Input) (Task, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return Task{}, err
	}

	input.Normalize()
	if err := input.Validate(); err != nil {
		return Task{}, err
	}

	var completedAt any
	switch {
	case input.Status == StatusDone && existing.CompletedAt != nil:
		completedAt = existing.CompletedAt.UTC()
	case input.Status == StatusDone:
		completedAt = s.nowFn().UTC()
	default:
		completedAt = nil
	}

	if _, err := s.db.ExecContext(ctx,
		`UPDATE noc_tasks
		 SET title = ?, description = NULLIF(?, ''), status = ?, priority = ?, category = ?,
		     device_id = ?, subject_name = ?, assignee_id = ?, due_at = ?,
		     resolution_note = NULLIF(?, ''), completed_at = ?
		 WHERE id = ?`,
		input.Title, input.Description, string(input.Status), string(input.Priority), string(input.Category),
		nullInt64Ptr(input.DeviceID), input.SubjectName, nullInt64Ptr(input.AssigneeID), nullTimePtr(input.DueAt),
		input.ResolutionNote, completedAt, id,
	); err != nil {
		return Task{}, fmt.Errorf("update noc task %d: %w", id, err)
	}
	return s.Get(ctx, id)
}

func (s *MySQLStore) Move(ctx context.Context, id int64, input MoveInput) (Task, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return Task{}, err
	}
	if !input.Status.Valid() {
		return Task{}, &ValidationError{Fields: map[string]string{
			"status": "Status harus backlog, todo, in_progress, atau done.",
		}}
	}

	pos := existing.Position
	if input.Position != nil && *input.Position >= 0 {
		pos = *input.Position
	} else if input.Status != existing.Status {
		var maxPos sql.NullInt64
		_ = s.db.QueryRowContext(ctx, `SELECT MAX(position) FROM noc_tasks WHERE status = ?`, string(input.Status)).Scan(&maxPos)
		if maxPos.Valid {
			pos = int(maxPos.Int64) + 1
		} else {
			pos = 0
		}
	}

	note := existing.ResolutionNote
	if input.ResolutionNote != nil {
		note = strings.TrimSpace(*input.ResolutionNote)
	}

	var completedAt any
	switch {
	case input.Status == StatusDone && existing.CompletedAt != nil:
		completedAt = existing.CompletedAt.UTC()
	case input.Status == StatusDone:
		completedAt = s.nowFn().UTC()
	default:
		completedAt = nil
	}

	if _, err := s.db.ExecContext(ctx,
		`UPDATE noc_tasks
		 SET status = ?, position = ?, resolution_note = NULLIF(?, ''), completed_at = ?
		 WHERE id = ?`,
		string(input.Status), pos, note, completedAt, id,
	); err != nil {
		return Task{}, fmt.Errorf("move noc task %d: %w", id, err)
	}
	return s.Get(ctx, id)
}

func (s *MySQLStore) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM noc_tasks WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete noc task %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted task count: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanTask(s scanner, now time.Time) (Task, error) {
	var (
		item        Task
		status      string
		priority    string
		category    string
		deviceID    sql.NullInt64
		assigneeID  sql.NullInt64
		createdBy   sql.NullInt64
		dueAt       sql.NullTime
		completedAt sql.NullTime
	)
	err := s.Scan(
		&item.ID, &item.Title, &item.Description, &status, &priority, &category,
		&deviceID, &item.DeviceName, &item.SubjectName,
		&assigneeID, &item.AssigneeName,
		&createdBy, &item.CreatorName,
		&dueAt, &item.ResolutionNote, &completedAt,
		&item.Position, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return Task{}, err
	}
	item.Status = Status(status)
	item.Priority = Priority(priority)
	item.Category = Category(category)
	if deviceID.Valid {
		v := deviceID.Int64
		item.DeviceID = &v
	}
	if assigneeID.Valid {
		v := assigneeID.Int64
		item.AssigneeID = &v
	}
	if createdBy.Valid {
		v := createdBy.Int64
		item.CreatedBy = &v
	}
	if dueAt.Valid {
		t := dueAt.Time.UTC()
		item.DueAt = &t
	}
	if completedAt.Valid {
		t := completedAt.Time.UTC()
		item.CompletedAt = &t
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	item.Overdue = IsOverdue(item.Status, item.DueAt, now)
	return item, nil
}

func nullInt64Ptr(v *int64) any {
	if v == nil || *v <= 0 {
		return nil
	}
	return *v
}

func nullTimePtr(v *time.Time) any {
	if v == nil || v.IsZero() {
		return nil
	}
	return v.UTC()
}
