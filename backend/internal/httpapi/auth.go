package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/rbac"
)

const (
	authSessionContextKey = "auth.session"
	authTokenContextKey   = "auth.token"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func bearerToken(c *gin.Context) string {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(header) < 7 || !strings.EqualFold(header[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(header[7:])
}

// authorize enforces a valid session on every route it wraps. When the RBAC
// store is not configured (unit tests without a database), the guard is a
// no-op so persistence handlers can still be exercised in isolation.
func (s *Server) authorize(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.rbac == nil {
			c.Next()
			return
		}

		token := bearerToken(c)
		if token == "" {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Sesi tidak ditemukan. Silakan masuk terlebih dahulu.", nil)
			return
		}

		session, err := s.rbac.Authenticate(c.Request.Context(), token)
		if err != nil {
			if errors.Is(err, rbac.ErrUnauthorized) {
				writeError(c, http.StatusUnauthorized, "unauthorized", "Sesi tidak valid atau sudah berakhir. Silakan masuk kembali.", nil)
				return
			}
			s.internalError(c, "failed to authenticate request", err)
			return
		}

		if permission != "" && !session.Can(permission) {
			writeError(c, http.StatusForbidden, "forbidden", "Anda tidak memiliki hak akses untuk tindakan ini.", nil)
			return
		}

		c.Set(authSessionContextKey, session)
		c.Set(authTokenContextKey, token)
		c.Next()
	}
}

func currentSession(c *gin.Context) (rbac.Session, bool) {
	value, exists := c.Get(authSessionContextKey)
	if !exists {
		return rbac.Session{}, false
	}
	session, ok := value.(rbac.Session)
	return session, ok
}

func (s *Server) requireRBAC(c *gin.Context) bool {
	if s.rbac == nil {
		writeError(c, http.StatusServiceUnavailable, "rbac_unavailable", "Fitur RBAC belum tersedia.", nil)
		return false
	}
	return true
}

func parseIDParam(c *gin.Context, message string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(c, http.StatusBadRequest, "invalid_id", message, nil)
		return 0, false
	}
	return id, true
}

func (s *Server) login(c *gin.Context) {
	if !s.requireRBAC(c) {
		return
	}

	var input loginRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_json", "Body permintaan harus JSON yang valid.", nil)
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))

	fields := make(map[string]string)
	if input.Email == "" {
		fields["email"] = "Email wajib diisi."
	}
	if input.Password == "" {
		fields["password"] = "Kata sandi wajib diisi."
	}
	if len(fields) > 0 {
		writeError(c, http.StatusUnprocessableEntity, "validation_error", "Email dan kata sandi wajib diisi.", fields)
		return
	}

	result, err := s.rbac.Login(c.Request.Context(), input.Email, input.Password, s.sessionTTL, rbac.SessionMeta{
		IPAddress: c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	})
	if err != nil {
		switch {
		case errors.Is(err, rbac.ErrInvalidCredentials):
			writeError(c, http.StatusUnauthorized, "invalid_credentials", "Email atau kata sandi salah.", nil)
		case errors.Is(err, rbac.ErrInactiveUser):
			writeError(c, http.StatusForbidden, "inactive_user", "Akun Anda dinonaktifkan. Hubungi administrator.", nil)
		default:
			s.internalError(c, "failed to login user", err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

func (s *Server) logout(c *gin.Context) {
	if s.rbac == nil {
		c.Status(http.StatusNoContent)
		return
	}

	token := bearerToken(c)
	if value, exists := c.Get(authTokenContextKey); exists {
		if stored, ok := value.(string); ok && stored != "" {
			token = stored
		}
	}
	if token != "" {
		if err := s.rbac.Logout(c.Request.Context(), token); err != nil {
			s.internalError(c, "failed to logout user", err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) me(c *gin.Context) {
	session, ok := currentSession(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "unauthorized", "Sesi tidak ditemukan. Silakan masuk terlebih dahulu.", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"user":        session.User,
			"permissions": session.Permissions,
		},
	})
}
