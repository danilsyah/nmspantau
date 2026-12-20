package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/nocreport"
	"nmsjaringanku/backend/internal/noctask"
)

type fakeNOCReportStore struct {
	report nocreport.Report
}

func (f *fakeNOCReportStore) RefreshRollups(context.Context, int) error         { return nil }
func (f *fakeNOCReportStore) PruneRollupsBefore(context.Context, time.Time) error { return nil }
func (f *fakeNOCReportStore) Generate(_ context.Context, filter nocreport.Filter) (nocreport.Report, error) {
	p, err := nocreport.ResolvePeriod(filter, time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC))
	if err != nil {
		return nocreport.Report{}, err
	}
	rep := f.report
	rep.Period = p
	return rep, nil
}

type fakeNOCTaskStore struct {
	tasks map[int64]noctask.Task
	next  int64
}

func (f *fakeNOCTaskStore) List(context.Context) ([]noctask.Task, error) {
	out := make([]noctask.Task, 0, len(f.tasks))
	for _, t := range f.tasks {
		out = append(out, t)
	}
	return out, nil
}
func (f *fakeNOCTaskStore) Get(_ context.Context, id int64) (noctask.Task, error) {
	t, ok := f.tasks[id]
	if !ok {
		return noctask.Task{}, noctask.ErrNotFound
	}
	return t, nil
}
func (f *fakeNOCTaskStore) Summary(context.Context) (noctask.Summary, error) {
	return noctask.Summary{Total: len(f.tasks), Active: len(f.tasks)}, nil
}
func (f *fakeNOCTaskStore) ListAssignees(context.Context) ([]noctask.AssigneeOption, error) {
	return []noctask.AssigneeOption{{ID: 1, Name: "Admin", RoleName: "Administrator"}}, nil
}
func (f *fakeNOCTaskStore) Create(_ context.Context, in noctask.Input, _ *int64) (noctask.Task, error) {
	in.Normalize()
	if err := in.Validate(); err != nil {
		return noctask.Task{}, err
	}
	f.next++
	if f.tasks == nil {
		f.tasks = make(map[int64]noctask.Task)
	}
	t := noctask.Task{ID: f.next, Title: in.Title, Status: in.Status, Priority: in.Priority, Category: in.Category}
	f.tasks[t.ID] = t
	return t, nil
}
func (f *fakeNOCTaskStore) Update(_ context.Context, id int64, in noctask.Input) (noctask.Task, error) {
	t, ok := f.tasks[id]
	if !ok {
		return noctask.Task{}, noctask.ErrNotFound
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		return noctask.Task{}, err
	}
	t.Title = in.Title
	t.Status = in.Status
	f.tasks[id] = t
	return t, nil
}
func (f *fakeNOCTaskStore) Move(_ context.Context, id int64, in noctask.MoveInput) (noctask.Task, error) {
	t, ok := f.tasks[id]
	if !ok {
		return noctask.Task{}, noctask.ErrNotFound
	}
	if !in.Status.Valid() {
		return noctask.Task{}, &noctask.ValidationError{Fields: map[string]string{"status": "invalid"}}
	}
	t.Status = in.Status
	f.tasks[id] = t
	return t, nil
}
func (f *fakeNOCTaskStore) Delete(_ context.Context, id int64) error {
	if _, ok := f.tasks[id]; !ok {
		return noctask.ErrNotFound
	}
	delete(f.tasks, id)
	return nil
}

func TestNOCReportAndTaskEndpoints(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	reportStore := &fakeNOCReportStore{
		report: nocreport.Report{
			Health: nocreport.HealthSummary{Score: 95.5, Grade: "A", Label: "Sangat Baik"},
		},
	}
	taskStore := &fakeNOCTaskStore{}
	router := New(nil, nil, nil, nil, nil, logger, nil, nil).
		WithNOCReports(reportStore).
		WithNOCTasks(taskStore).
		Router()

	// Report JSON & CSV
	req := httptest.NewRequest(http.MethodGet, "/api/v1/reports/noc?mode=monthly&year=2026&month=12", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/reports/noc status = %d, body = %s", rec.Code, rec.Body.String())
	}

	csvReq := httptest.NewRequest(http.MethodGet, "/api/v1/reports/noc/csv?mode=yearly&year=2026", nil)
	csvRec := httptest.NewRecorder()
	router.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != http.StatusOK || !strings.Contains(csvRec.Body.String(), "LAPORAN KUALITAS JARINGAN NOC") {
		t.Fatalf("GET /api/v1/reports/noc/csv status = %d", csvRec.Code)
	}

	// Task Create -> Move -> Delete
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewBufferString(`{"title":"Cek redaman ODP-02","priority":"high","category":"optical"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/tasks status = %d, body = %s", createRec.Code, createRec.Body.String())
	}

	moveReq := httptest.NewRequest(http.MethodPatch, "/api/v1/tasks/1/move", bytes.NewBufferString(`{"status":"done","resolutionNote":"Konektor dibersihkan"}`))
	moveReq.Header.Set("Content-Type", "application/json")
	moveRec := httptest.NewRecorder()
	router.ServeHTTP(moveRec, moveReq)
	if moveRec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/v1/tasks/1/move status = %d, body = %s", moveRec.Code, moveRec.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/1", nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api/v1/tasks/1 status = %d", delRec.Code)
	}
}
