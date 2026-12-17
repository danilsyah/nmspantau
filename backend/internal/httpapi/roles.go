package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/rbac"
)

func (s *Server) listPermissions(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}
	permissions, err := s.rbac.ListPermissions(c.Request.Context())
	if err != nil {
		s.writeRBACError(c, err, "failed to list permissions")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": permissions})
}

func (s *Server) listRoles(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}
	roles, err := s.rbac.ListRoles(c.Request.Context())
	if err != nil {
		s.writeRBACError(c, err, "failed to list roles")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": roles})
}

func (s *Server) createRole(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}

	var input rbac.RoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}
	input.Normalize()
	if err := input.Validate(); err != nil {
		s.writeRBACError(c, err, "failed to validate role")
		return
	}

	created, err := s.rbac.CreateRole(c.Request.Context(), input)
	if err != nil {
		s.writeRBACError(c, err, "failed to create role")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": created})
}

func (s *Server) updateRole(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}
	id, ok := parseIDParam(c, "ID peran tidak valid.")
	if !ok {
		return
	}

	var input rbac.RoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}
	input.Normalize()
	if err := input.Validate(); err != nil {
		s.writeRBACError(c, err, "failed to validate role")
		return
	}

	updated, err := s.rbac.UpdateRole(c.Request.Context(), id, input)
	if err != nil {
		s.writeRBACError(c, err, "failed to update role")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": updated})
}

func (s *Server) deleteRole(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}
	id, ok := parseIDParam(c, "ID peran tidak valid.")
	if !ok {
		return
	}

	if err := s.rbac.DeleteRole(c.Request.Context(), id); err != nil {
		s.writeRBACError(c, err, "failed to delete role")
		return
	}
	c.Status(http.StatusNoContent)
}
