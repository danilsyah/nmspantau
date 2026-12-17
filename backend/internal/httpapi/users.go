package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/rbac"
)

func (s *Server) writeRBACError(c *gin.Context, err error, action string) {
	var validationErr *rbac.ValidationError
	switch {
	case errors.As(err, &validationErr):
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Data tidak valid.", validationErr.Fields)
	case errors.Is(err, rbac.ErrEmailTaken):
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Email sudah terdaftar.", map[string]string{
			"email": "Email sudah terdaftar.",
		})
	case errors.Is(err, rbac.ErrRoleNameTaken):
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Nama peran sudah digunakan.", map[string]string{
			"name": "Nama peran sudah digunakan.",
		})
	case errors.Is(err, rbac.ErrNotFound):
		writeError(c, http.StatusNotFound, "not_found", "Data tidak ditemukan.", nil)
	case errors.Is(err, rbac.ErrProtectedRole):
		writeError(c, http.StatusUnprocessableEntity, "protected_role", "Peran bawaan sistem tidak dapat diubah atau dihapus.", nil)
	case errors.Is(err, rbac.ErrRoleInUse):
		writeError(c, http.StatusConflict, "role_in_use", "Peran masih digunakan oleh pengguna dan tidak dapat dihapus.", nil)
	default:
		s.internalError(c, action, err)
	}
}

func (s *Server) listUsers(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}
	users, err := s.rbac.ListUsers(c.Request.Context())
	if err != nil {
		s.writeRBACError(c, err, "failed to list users")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": users})
}

func (s *Server) createUser(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}

	var input rbac.UserInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}
	input.Normalize()
	if err := input.Validate(true); err != nil {
		s.writeRBACError(c, err, "failed to validate user")
		return
	}

	created, err := s.rbac.CreateUser(c.Request.Context(), input)
	if err != nil {
		s.writeRBACError(c, err, "failed to create user")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": created})
}

func (s *Server) updateUser(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}
	id, ok := parseIDParam(c, "ID pengguna tidak valid.")
	if !ok {
		return
	}

	var input rbac.UserInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}
	input.Normalize()
	if err := input.Validate(false); err != nil {
		s.writeRBACError(c, err, "failed to validate user")
		return
	}

	existing, err := s.rbac.GetUser(c.Request.Context(), id)
	if err != nil {
		s.writeRBACError(c, err, "failed to load user")
		return
	}
	if session, ok := currentSession(c); ok && session.User.ID == id {
		if !input.Active() {
			writeError(c, http.StatusUnprocessableEntity, "self_deactivation", "Anda tidak dapat menonaktifkan akun sendiri.", map[string]string{
				"isActive": "Akun yang sedang digunakan tidak dapat dinonaktifkan.",
			})
			return
		}
		if existing.RoleID == nil || input.RoleID != *existing.RoleID {
			writeError(c, http.StatusUnprocessableEntity, "self_role_change", "Anda tidak dapat mengubah peran akun sendiri.", map[string]string{
				"roleId": "Peran akun yang sedang digunakan tidak dapat diubah.",
			})
			return
		}
	}

	updated, err := s.rbac.UpdateUser(c.Request.Context(), id, input)
	if err != nil {
		s.writeRBACError(c, err, "failed to update user")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": updated})
}

func (s *Server) deleteUser(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}
	id, ok := parseIDParam(c, "ID pengguna tidak valid.")
	if !ok {
		return
	}
	if session, ok := currentSession(c); ok && session.User.ID == id {
		writeError(c, http.StatusUnprocessableEntity, "self_delete", "Anda tidak dapat menghapus akun sendiri.", nil)
		return
	}

	if err := s.rbac.DeleteUser(c.Request.Context(), id); err != nil {
		s.writeRBACError(c, err, "failed to delete user")
		return
	}
	c.Status(http.StatusNoContent)
}
