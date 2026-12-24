package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/noctask"
)

func (s *Server) listNOCTasks(c *gin.Context) {
	if s.nocTasks == nil {
		c.JSON(http.StatusOK, gin.H{
			"data": gin.H{
				"tasks":     []noctask.Task{},
				"summary":   noctask.Summary{},
				"assignees": []noctask.AssigneeOption{},
			},
		})
		return
	}

	ctx := c.Request.Context()
	tasks, err := s.nocTasks.List(ctx)
	if err != nil {
		s.internalError(c, "failed to list noc tasks", err)
		return
	}
	summary, err := s.nocTasks.Summary(ctx)
	if err != nil {
		s.internalError(c, "failed to summarize noc tasks", err)
		return
	}
	assignees, err := s.nocTasks.ListAssignees(ctx)
	if err != nil {
		s.internalError(c, "failed to list task assignees", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"tasks":     tasks,
			"summary":   summary,
			"assignees": assignees,
		},
	})
}

func (s *Server) getNOCTaskSummary(c *gin.Context) {
	if s.nocTasks == nil {
		c.JSON(http.StatusOK, gin.H{"data": noctask.Summary{}})
		return
	}
	summary, err := s.nocTasks.Summary(c.Request.Context())
	if err != nil {
		s.internalError(c, "failed to summarize noc tasks", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": summary})
}

func (s *Server) createNOCTask(c *gin.Context) {
	if s.nocTasks == nil {
		writeError(c, http.StatusServiceUnavailable, "tasks_unavailable", "Layanan tugas NOC belum tersedia.", nil)
		return
	}

	var input noctask.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	var createdBy *int64
	if session, ok := currentSession(c); ok && session.User.ID > 0 {
		uid := session.User.ID
		createdBy = &uid
	}

	task, err := s.nocTasks.Create(c.Request.Context(), input, createdBy)
	if err != nil {
		var valErr *noctask.ValidationError
		if errors.As(err, &valErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data tugas NOC tidak valid.", valErr.Fields)
			return
		}
		s.internalError(c, "failed to create noc task", err)
		return
	}
	s.invalidateNOCReportCache()
	c.JSON(http.StatusCreated, gin.H{"data": task})
}

func (s *Server) updateNOCTask(c *gin.Context) {
	if s.nocTasks == nil {
		writeError(c, http.StatusServiceUnavailable, "tasks_unavailable", "Layanan tugas NOC belum tersedia.", nil)
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(c, http.StatusBadRequest, "invalid_task_id", "ID tugas tidak valid.", nil)
		return
	}

	var input noctask.Input
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	task, err := s.nocTasks.Update(c.Request.Context(), id, input)
	if err != nil {
		if errors.Is(err, noctask.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "Tugas NOC tidak ditemukan.", nil)
			return
		}
		var valErr *noctask.ValidationError
		if errors.As(err, &valErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data tugas NOC tidak valid.", valErr.Fields)
			return
		}
		s.internalError(c, "failed to update noc task", err)
		return
	}
	s.invalidateNOCReportCache()
	c.JSON(http.StatusOK, gin.H{"data": task})
}

func (s *Server) moveNOCTask(c *gin.Context) {
	if s.nocTasks == nil {
		writeError(c, http.StatusServiceUnavailable, "tasks_unavailable", "Layanan tugas NOC belum tersedia.", nil)
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(c, http.StatusBadRequest, "invalid_task_id", "ID tugas tidak valid.", nil)
		return
	}

	var input noctask.MoveInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}

	task, err := s.nocTasks.Move(c.Request.Context(), id, input)
	if err != nil {
		if errors.Is(err, noctask.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "Tugas NOC tidak ditemukan.", nil)
			return
		}
		var valErr *noctask.ValidationError
		if errors.As(err, &valErr) {
			writeError(c, http.StatusUnprocessableEntity, "validation_error", "Status tugas tidak valid.", valErr.Fields)
			return
		}
		s.internalError(c, "failed to move noc task", err)
		return
	}
	s.invalidateNOCReportCache()
	c.JSON(http.StatusOK, gin.H{"data": task})
}

func (s *Server) deleteNOCTask(c *gin.Context) {
	if s.nocTasks == nil {
		writeError(c, http.StatusServiceUnavailable, "tasks_unavailable", "Layanan tugas NOC belum tersedia.", nil)
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(c, http.StatusBadRequest, "invalid_task_id", "ID tugas tidak valid.", nil)
		return
	}

	if err := s.nocTasks.Delete(c.Request.Context(), id); err != nil {
		if errors.Is(err, noctask.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "Tugas NOC tidak ditemukan.", nil)
			return
		}
		s.internalError(c, "failed to delete noc task", err)
		return
	}
	s.invalidateNOCReportCache()
	c.Status(http.StatusNoContent)
}
