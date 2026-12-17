package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/rbac"
)

type stubRBACStore struct {
	loginFn        func(ctx context.Context, email, password string, ttl time.Duration, meta rbac.SessionMeta) (rbac.LoginResult, error)
	authenticateFn func(ctx context.Context, token string) (rbac.Session, error)
	logoutFn       func(ctx context.Context, token string) error
	listUsersFn    func(ctx context.Context) ([]rbac.User, error)
	getUserFn      func(ctx context.Context, id int64) (rbac.User, error)
	createUserFn   func(ctx context.Context, input rbac.UserInput) (rbac.User, error)
	updateUserFn   func(ctx context.Context, id int64, input rbac.UserInput) (rbac.User, error)
	deleteUserFn   func(ctx context.Context, id int64) error
	listRolesFn    func(ctx context.Context) ([]rbac.Role, error)
	getRoleFn      func(ctx context.Context, id int64) (rbac.Role, error)
	createRoleFn   func(ctx context.Context, input rbac.RoleInput) (rbac.Role, error)
	updateRoleFn   func(ctx context.Context, id int64, input rbac.RoleInput) (rbac.Role, error)
	deleteRoleFn   func(ctx context.Context, id int64) error
	listPermsFn    func(ctx context.Context) ([]rbac.Permission, error)
}

func (s *stubRBACStore) Login(ctx context.Context, email, password string, ttl time.Duration, meta rbac.SessionMeta) (rbac.LoginResult, error) {
	if s.loginFn != nil {
		return s.loginFn(ctx, email, password, ttl, meta)
	}
	return rbac.LoginResult{}, rbac.ErrInvalidCredentials
}

func (s *stubRBACStore) Authenticate(ctx context.Context, token string) (rbac.Session, error) {
	if s.authenticateFn != nil {
		return s.authenticateFn(ctx, token)
	}
	return rbac.Session{}, rbac.ErrUnauthorized
}

func (s *stubRBACStore) Logout(ctx context.Context, token string) error {
	if s.logoutFn != nil {
		return s.logoutFn(ctx, token)
	}
	return nil
}

func (s *stubRBACStore) ListUsers(ctx context.Context) ([]rbac.User, error) {
	if s.listUsersFn != nil {
		return s.listUsersFn(ctx)
	}
	return []rbac.User{}, nil
}

func (s *stubRBACStore) GetUser(ctx context.Context, id int64) (rbac.User, error) {
	if s.getUserFn != nil {
		return s.getUserFn(ctx, id)
	}
	return rbac.User{}, rbac.ErrNotFound
}

func (s *stubRBACStore) CreateUser(ctx context.Context, input rbac.UserInput) (rbac.User, error) {
	if s.createUserFn != nil {
		return s.createUserFn(ctx, input)
	}
	return rbac.User{ID: 10, Name: input.Name, Email: input.Email, IsActive: input.Active()}, nil
}

func (s *stubRBACStore) UpdateUser(ctx context.Context, id int64, input rbac.UserInput) (rbac.User, error) {
	if s.updateUserFn != nil {
		return s.updateUserFn(ctx, id, input)
	}
	return rbac.User{ID: id, Name: input.Name, Email: input.Email, IsActive: input.Active()}, nil
}

func (s *stubRBACStore) DeleteUser(ctx context.Context, id int64) error {
	if s.deleteUserFn != nil {
		return s.deleteUserFn(ctx, id)
	}
	return nil
}

func (s *stubRBACStore) ListRoles(ctx context.Context) ([]rbac.Role, error) {
	if s.listRolesFn != nil {
		return s.listRolesFn(ctx)
	}
	return []rbac.Role{}, nil
}

func (s *stubRBACStore) GetRole(ctx context.Context, id int64) (rbac.Role, error) {
	if s.getRoleFn != nil {
		return s.getRoleFn(ctx, id)
	}
	return rbac.Role{}, rbac.ErrNotFound
}

func (s *stubRBACStore) CreateRole(ctx context.Context, input rbac.RoleInput) (rbac.Role, error) {
	if s.createRoleFn != nil {
		return s.createRoleFn(ctx, input)
	}
	return rbac.Role{ID: 5, Name: input.Name, Permissions: input.Permissions}, nil
}

func (s *stubRBACStore) UpdateRole(ctx context.Context, id int64, input rbac.RoleInput) (rbac.Role, error) {
	if s.updateRoleFn != nil {
		return s.updateRoleFn(ctx, id, input)
	}
	return rbac.Role{ID: id, Name: input.Name, Permissions: input.Permissions}, nil
}

func (s *stubRBACStore) DeleteRole(ctx context.Context, id int64) error {
	if s.deleteRoleFn != nil {
		return s.deleteRoleFn(ctx, id)
	}
	return nil
}

func (s *stubRBACStore) ListPermissions(ctx context.Context) ([]rbac.Permission, error) {
	if s.listPermsFn != nil {
		return s.listPermsFn(ctx)
	}
	return rbac.Permissions, nil
}

func newRBACHandler(store rbac.Store) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(&stubStore{}, nil, nil, nil, nil, logger, &stubChecker{}, &stubMikrotikChecker{}).
		WithRBAC(store).
		Router()
}

func doJSONRequest(handler http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestLoginHandler(t *testing.T) {
	var capturedEmail, capturedPassword string
	store := &stubRBACStore{
		loginFn: func(_ context.Context, email, password string, ttl time.Duration, _ rbac.SessionMeta) (rbac.LoginResult, error) {
			capturedEmail, capturedPassword = email, password
			if ttl <= 0 {
				t.Errorf("expected positive session ttl, got %v", ttl)
			}
			if email == "inactive@example.com" {
				return rbac.LoginResult{}, rbac.ErrInactiveUser
			}
			if password != "rahasia123" {
				return rbac.LoginResult{}, rbac.ErrInvalidCredentials
			}
			return rbac.LoginResult{
				Token:       "session-token",
				ExpiresAt:   time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
				User:        rbac.User{ID: 1, Name: "Admin", Email: email, RoleSlug: "admin"},
				Permissions: []string{rbac.PermissionDashboardView},
			}, nil
		},
	}
	handler := newRBACHandler(store)

	rec := doJSONRequest(handler, http.MethodPost, "/api/v1/auth/login", "", `{"email":" Admin@Example.com ","password":"rahasia123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if capturedEmail != "admin@example.com" || capturedPassword != "rahasia123" {
		t.Fatalf("expected normalized credentials, got %q / %q", capturedEmail, capturedPassword)
	}
	var payload struct {
		Data rbac.LoginResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if payload.Data.Token != "session-token" || len(payload.Data.Permissions) != 1 {
		t.Fatalf("unexpected login payload: %+v", payload.Data)
	}

	wrong := doJSONRequest(handler, http.MethodPost, "/api/v1/auth/login", "", `{"email":"admin@example.com","password":"salah"}`)
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", wrong.Code)
	}

	inactive := doJSONRequest(handler, http.MethodPost, "/api/v1/auth/login", "", `{"email":"inactive@example.com","password":"rahasia123"}`)
	if inactive.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for inactive user, got %d", inactive.Code)
	}

	missing := doJSONRequest(handler, http.MethodPost, "/api/v1/auth/login", "", `{"email":"","password":""}`)
	if missing.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for missing credentials, got %d", missing.Code)
	}
}

func TestAuthorizeRequiresTokenAndPermission(t *testing.T) {
	var loggedOut string
	limitedSession := rbac.Session{
		User:        rbac.User{ID: 2, Name: "Viewer", RoleSlug: "viewer"},
		Permissions: []string{rbac.PermissionDevicesView},
	}
	adminSession := rbac.Session{
		User:        rbac.User{ID: 1, Name: "Admin", RoleSlug: "admin"},
		Permissions: []string{rbac.PermissionDevicesView, rbac.PermissionRolesView},
	}
	store := &stubRBACStore{
		authenticateFn: func(_ context.Context, token string) (rbac.Session, error) {
			switch token {
			case "limited-token":
				return limitedSession, nil
			case "admin-token":
				return adminSession, nil
			default:
				return rbac.Session{}, rbac.ErrUnauthorized
			}
		},
		logoutFn: func(_ context.Context, token string) error {
			loggedOut = token
			return nil
		},
	}
	handler := newRBACHandler(store)

	if rec := doJSONRequest(handler, http.MethodGet, "/api/v1/devices", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}
	if rec := doJSONRequest(handler, http.MethodGet, "/api/v1/devices", "bad-token", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with invalid token, got %d", rec.Code)
	}
	if rec := doJSONRequest(handler, http.MethodGet, "/api/v1/devices", "limited-token", ""); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with devices.view, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doJSONRequest(handler, http.MethodGet, "/api/v1/roles", "limited-token", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without roles.view, got %d", rec.Code)
	}
	if rec := doJSONRequest(handler, http.MethodGet, "/api/v1/roles", "admin-token", ""); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with roles.view, got %d: %s", rec.Code, rec.Body.String())
	}

	meRec := doJSONRequest(handler, http.MethodGet, "/api/v1/auth/me", "admin-token", "")
	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /auth/me, got %d", meRec.Code)
	}
	var mePayload struct {
		Data struct {
			User        rbac.User `json:"user"`
			Permissions []string  `json:"permissions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(meRec.Body.Bytes(), &mePayload); err != nil {
		t.Fatalf("decode me response: %v", err)
	}
	if mePayload.Data.User.ID != 1 || len(mePayload.Data.Permissions) != 2 {
		t.Fatalf("unexpected me payload: %+v", mePayload.Data)
	}

	logoutRec := doJSONRequest(handler, http.MethodPost, "/api/v1/auth/logout", "admin-token", "")
	if logoutRec.Code != http.StatusNoContent || loggedOut != "admin-token" {
		t.Fatalf("expected logout to delete token, got %d / %q", logoutRec.Code, loggedOut)
	}
}

func TestUserHandlersAndSelfProtection(t *testing.T) {
	roleOne := int64(1)
	var createdInput rbac.UserInput
	store := &stubRBACStore{
		authenticateFn: func(_ context.Context, token string) (rbac.Session, error) {
			if token == "admin-token" {
				return rbac.Session{
					User:        rbac.User{ID: 1, Name: "Admin", RoleID: &roleOne},
					Permissions: []string{rbac.PermissionUsersView, rbac.PermissionUsersManage},
				}, nil
			}
			return rbac.Session{}, rbac.ErrUnauthorized
		},
		getUserFn: func(_ context.Context, id int64) (rbac.User, error) {
			if id == 1 {
				return rbac.User{ID: 1, Name: "Admin", RoleID: &roleOne}, nil
			}
			return rbac.User{ID: id, Name: "Other", RoleID: &roleOne}, nil
		},
		createUserFn: func(_ context.Context, input rbac.UserInput) (rbac.User, error) {
			createdInput = input
			if input.Email == "taken@example.com" {
				return rbac.User{}, rbac.ErrEmailTaken
			}
			return rbac.User{ID: 9, Name: input.Name, Email: input.Email, IsActive: input.Active()}, nil
		},
	}
	handler := newRBACHandler(store)

	if rec := doJSONRequest(handler, http.MethodGet, "/api/v1/users", "admin-token", ""); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing users, got %d", rec.Code)
	}

	invalid := doJSONRequest(handler, http.MethodPost, "/api/v1/users", "admin-token", `{"name":"A","email":"bad","roleId":0,"password":"123"}`)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid user, got %d: %s", invalid.Code, invalid.Body.String())
	}

	validBody := `{"name":" Budi ","email":" BUDI@Example.com ","password":"rahasia123","roleId":2,"waNumber":"08123456789","isActive":true}`
	created := doJSONRequest(handler, http.MethodPost, "/api/v1/users", "admin-token", validBody)
	if created.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating user, got %d: %s", created.Code, created.Body.String())
	}
	if createdInput.Name != "Budi" || createdInput.Email != "budi@example.com" || !createdInput.Active() {
		t.Fatalf("unexpected normalized user input: %+v", createdInput)
	}

	taken := doJSONRequest(handler, http.MethodPost, "/api/v1/users", "admin-token", `{"name":"Budi","email":"taken@example.com","password":"rahasia123","roleId":2}`)
	if taken.Code != http.StatusUnprocessableEntity || !strings.Contains(taken.Body.String(), "Email sudah terdaftar") {
		t.Fatalf("expected 422 email taken, got %d: %s", taken.Code, taken.Body.String())
	}

	selfDeactivate := doJSONRequest(handler, http.MethodPut, "/api/v1/users/1", "admin-token", `{"name":"Admin","email":"admin@example.com","roleId":1,"isActive":false}`)
	if selfDeactivate.Code != http.StatusUnprocessableEntity || !strings.Contains(selfDeactivate.Body.String(), "self_deactivation") {
		t.Fatalf("expected 422 self_deactivation, got %d: %s", selfDeactivate.Code, selfDeactivate.Body.String())
	}

	selfRoleChange := doJSONRequest(handler, http.MethodPut, "/api/v1/users/1", "admin-token", `{"name":"Admin","email":"admin@example.com","roleId":2,"isActive":true}`)
	if selfRoleChange.Code != http.StatusUnprocessableEntity || !strings.Contains(selfRoleChange.Body.String(), "self_role_change") {
		t.Fatalf("expected 422 self_role_change, got %d: %s", selfRoleChange.Code, selfRoleChange.Body.String())
	}

	selfDelete := doJSONRequest(handler, http.MethodDelete, "/api/v1/users/1", "admin-token", "")
	if selfDelete.Code != http.StatusUnprocessableEntity || !strings.Contains(selfDelete.Body.String(), "self_delete") {
		t.Fatalf("expected 422 self_delete, got %d: %s", selfDelete.Code, selfDelete.Body.String())
	}

	updated := doJSONRequest(handler, http.MethodPut, "/api/v1/users/2", "admin-token", `{"name":"Other","email":"other@example.com","roleId":2,"isActive":true}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("expected 200 updating other user, got %d: %s", updated.Code, updated.Body.String())
	}

	deleted := doJSONRequest(handler, http.MethodDelete, "/api/v1/users/2", "admin-token", "")
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting other user, got %d", deleted.Code)
	}
}

func TestRoleHandlers(t *testing.T) {
	var createdInput rbac.RoleInput
	store := &stubRBACStore{
		authenticateFn: func(_ context.Context, token string) (rbac.Session, error) {
			if token == "admin-token" {
				return rbac.Session{
					User:        rbac.User{ID: 1, Name: "Admin"},
					Permissions: []string{rbac.PermissionRolesView, rbac.PermissionRolesManage},
				}, nil
			}
			return rbac.Session{}, rbac.ErrUnauthorized
		},
		listRolesFn: func(_ context.Context) ([]rbac.Role, error) {
			return []rbac.Role{{ID: 1, Name: "Administrator", Slug: "admin", IsSystem: true, Permissions: []string{rbac.PermissionDashboardView}}}, nil
		},
		createRoleFn: func(_ context.Context, input rbac.RoleInput) (rbac.Role, error) {
			createdInput = input
			if input.Name == "Administrator" {
				return rbac.Role{}, rbac.ErrRoleNameTaken
			}
			return rbac.Role{ID: 7, Name: input.Name, Slug: rbac.Slugify(input.Name), Permissions: input.Permissions}, nil
		},
		deleteRoleFn: func(_ context.Context, id int64) error {
			switch id {
			case 1:
				return rbac.ErrProtectedRole
			case 2:
				return rbac.ErrRoleInUse
			case 3:
				return rbac.ErrNotFound
			default:
				return nil
			}
		},
	}
	handler := newRBACHandler(store)

	list := doJSONRequest(handler, http.MethodGet, "/api/v1/roles", "admin-token", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), "Administrator") {
		t.Fatalf("expected roles list, got %d: %s", list.Code, list.Body.String())
	}

	perms := doJSONRequest(handler, http.MethodGet, "/api/v1/permissions", "admin-token", "")
	if perms.Code != http.StatusOK || !strings.Contains(perms.Body.String(), rbac.PermissionRolesView) {
		t.Fatalf("expected permissions catalog, got %d: %s", perms.Code, perms.Body.String())
	}

	created := doJSONRequest(handler, http.MethodPost, "/api/v1/roles", "admin-token", `{"name":" Teknisi ","description":" Lapangan ","permissions":["onus.view","onus.view","devices.view"]}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating role, got %d: %s", created.Code, created.Body.String())
	}
	if createdInput.Name != "Teknisi" || len(createdInput.Permissions) != 2 || createdInput.Permissions[0] != "devices.view" {
		t.Fatalf("unexpected normalized role input: %+v", createdInput)
	}

	duplicate := doJSONRequest(handler, http.MethodPost, "/api/v1/roles", "admin-token", `{"name":"Administrator","permissions":["devices.view"]}`)
	if duplicate.Code != http.StatusUnprocessableEntity || !strings.Contains(duplicate.Body.String(), "Nama peran sudah digunakan") {
		t.Fatalf("expected 422 duplicate role name, got %d: %s", duplicate.Code, duplicate.Body.String())
	}

	invalid := doJSONRequest(handler, http.MethodPost, "/api/v1/roles", "admin-token", `{"name":"A","permissions":[]}`)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 invalid role, got %d: %s", invalid.Code, invalid.Body.String())
	}

	protected := doJSONRequest(handler, http.MethodDelete, "/api/v1/roles/1", "admin-token", "")
	if protected.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 protected role, got %d", protected.Code)
	}
	inUse := doJSONRequest(handler, http.MethodDelete, "/api/v1/roles/2", "admin-token", "")
	if inUse.Code != http.StatusConflict {
		t.Fatalf("expected 409 role in use, got %d", inUse.Code)
	}
	missing := doJSONRequest(handler, http.MethodDelete, "/api/v1/roles/3", "admin-token", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 missing role, got %d", missing.Code)
	}
	deleted := doJSONRequest(handler, http.MethodDelete, "/api/v1/roles/4", "admin-token", "")
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting role, got %d", deleted.Code)
	}
}
