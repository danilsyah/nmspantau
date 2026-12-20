// Package noctask stores and manages NOC operational tasks shown on the Kanban
// board and task list.
package noctask

import (
	"fmt"
	"strings"
	"time"
)

type Status string

const (
	StatusBacklog    Status = "backlog"
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
)

func (s Status) Valid() bool {
	switch s {
	case StatusBacklog, StatusTodo, StatusInProgress, StatusDone:
		return true
	default:
		return false
	}
}

type Priority string

const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

func (p Priority) Valid() bool {
	switch p {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityCritical:
		return true
	default:
		return false
	}
}

type Category string

const (
	CategoryOutage       Category = "outage"
	CategoryOptical      Category = "optical"
	CategoryMaintenance  Category = "maintenance"
	CategoryInstallation Category = "installation"
	CategoryOther        Category = "other"
)

func (c Category) Valid() bool {
	switch c {
	case CategoryOutage, CategoryOptical, CategoryMaintenance, CategoryInstallation, CategoryOther:
		return true
	default:
		return false
	}
}

type Task struct {
	ID             int64      `json:"id"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Status         Status     `json:"status"`
	Priority       Priority   `json:"priority"`
	Category       Category   `json:"category"`
	DeviceID       *int64     `json:"deviceId"`
	DeviceName     string     `json:"deviceName"`
	SubjectName    string     `json:"subjectName"`
	AssigneeID     *int64     `json:"assigneeId"`
	AssigneeName   string     `json:"assigneeName"`
	CreatedBy      *int64     `json:"createdBy"`
	CreatorName    string     `json:"creatorName"`
	DueAt          *time.Time `json:"dueAt"`
	Overdue        bool       `json:"overdue"`
	ResolutionNote string     `json:"resolutionNote"`
	CompletedAt    *time.Time `json:"completedAt"`
	Position       int        `json:"position"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type AssigneeOption struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	RoleName string `json:"roleName"`
}

type Summary struct {
	Total      int `json:"total"`
	Backlog    int `json:"backlog"`
	Todo       int `json:"todo"`
	InProgress int `json:"inProgress"`
	Done       int `json:"done"`
	Active     int `json:"active"`
	Overdue    int `json:"overdue"`
}

type Input struct {
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Status         Status     `json:"status"`
	Priority       Priority   `json:"priority"`
	Category       Category   `json:"category"`
	DeviceID       *int64     `json:"deviceId"`
	SubjectName    string     `json:"subjectName"`
	AssigneeID     *int64     `json:"assigneeId"`
	DueAt          *time.Time `json:"dueAt"`
	ResolutionNote string     `json:"resolutionNote"`
}

type MoveInput struct {
	Status         Status  `json:"status"`
	Position       *int    `json:"position"`
	ResolutionNote *string `json:"resolutionNote"`
}

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("task validation failed on %d field(s)", len(e.Fields))
}

func (in *Input) Normalize() {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.SubjectName = strings.TrimSpace(in.SubjectName)
	in.ResolutionNote = strings.TrimSpace(in.ResolutionNote)
	if in.Status == "" {
		in.Status = StatusTodo
	}
	if in.Priority == "" {
		in.Priority = PriorityMedium
	}
	if in.Category == "" {
		in.Category = CategoryOutage
	}
	if in.DeviceID != nil && *in.DeviceID <= 0 {
		in.DeviceID = nil
	}
	if in.AssigneeID != nil && *in.AssigneeID <= 0 {
		in.AssigneeID = nil
	}
}

func (in Input) Validate() error {
	fields := make(map[string]string)

	titleRunes := len([]rune(in.Title))
	switch {
	case titleRunes < 3:
		fields["title"] = "Judul tugas minimal 3 karakter."
	case titleRunes > 180:
		fields["title"] = "Judul tugas maksimal 180 karakter."
	}
	if !in.Status.Valid() {
		fields["status"] = "Status harus backlog, todo, in_progress, atau done."
	}
	if !in.Priority.Valid() {
		fields["priority"] = "Prioritas harus low, medium, high, atau critical."
	}
	if !in.Category.Valid() {
		fields["category"] = "Kategori tidak valid."
	}
	if len([]rune(in.SubjectName)) > 190 {
		fields["subjectName"] = "Subjek maksimal 190 karakter."
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func IsOverdue(status Status, dueAt *time.Time, now time.Time) bool {
	if status == StatusDone || dueAt == nil {
		return false
	}
	return dueAt.Before(now)
}
