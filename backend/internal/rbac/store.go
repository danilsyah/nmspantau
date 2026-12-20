package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type Store interface {
	Login(ctx context.Context, email, password string, ttl time.Duration, meta SessionMeta) (LoginResult, error)
	Authenticate(ctx context.Context, token string) (Session, error)
	Logout(ctx context.Context, token string) error

	ListUsers(ctx context.Context) ([]User, error)
	GetUser(ctx context.Context, id int64) (User, error)
	CreateUser(ctx context.Context, input UserInput) (User, error)
	UpdateUser(ctx context.Context, id int64, input UserInput) (User, error)
	DeleteUser(ctx context.Context, id int64) error

	ListRoles(ctx context.Context) ([]Role, error)
	GetRole(ctx context.Context, id int64) (Role, error)
	CreateRole(ctx context.Context, input RoleInput) (Role, error)
	UpdateRole(ctx context.Context, id int64, input RoleInput) (Role, error)
	DeleteRole(ctx context.Context, id int64) error

	ListPermissions(ctx context.Context) ([]Permission, error)
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

const userSelectColumns = `u.id, u.name, u.email, u.role_id, COALESCE(r.name, ''), COALESCE(r.slug, ''),
	COALESCE(u.wa_number, ''), u.is_active, u.last_login_at, u.created_at, u.updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (User, error) {
	var (
		user      User
		roleID    sql.NullInt64
		lastLogin sql.NullTime
		waNumber  sql.NullString
		isActive  bool
		roleName  string
		roleSlug  string
		email     string
		name      string
		id        int64
		createdAt time.Time
		updatedAt time.Time
	)
	if err := row.Scan(
		&id, &name, &email, &roleID, &roleName, &roleSlug,
		&waNumber, &isActive, &lastLogin, &createdAt, &updatedAt,
	); err != nil {
		return User{}, err
	}

	user = User{
		ID:        id,
		Name:      name,
		Email:     email,
		RoleName:  roleName,
		RoleSlug:  roleSlug,
		WANumber:  waNumber.String,
		IsActive:  isActive,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
	if roleID.Valid {
		value := roleID.Int64
		user.RoleID = &value
	}
	if lastLogin.Valid {
		value := lastLogin.Time
		user.LastLoginAt = &value
	}
	return user, nil
}

func (s *MySQLStore) Login(ctx context.Context, email, password string, ttl time.Duration, meta SessionMeta) (LoginResult, error) {
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))

	var (
		userID       int64
		passwordHash string
		isActive     bool
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, password_hash, is_active FROM users WHERE email = ?`,
		normalizedEmail,
	).Scan(&userID, &passwordHash, &isActive)
	if errors.Is(err, sql.ErrNoRows) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("find user by email: %w", err)
	}
	if !CheckPassword(passwordHash, password) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if !isActive {
		return LoginResult{}, ErrInactiveUser
	}

	token, tokenHash, err := GenerateSessionToken()
	if err != nil {
		return LoginResult{}, err
	}
	expiresAt := time.Now().Add(ttl)

	if _, err := s.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE expires_at <= ?`, time.Now()); err != nil {
		return LoginResult{}, fmt.Errorf("cleanup expired sessions: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO user_sessions (token_hash, user_id, ip_address, user_agent, expires_at, last_seen_at)
		 VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?)`,
		tokenHash, userID, truncate(meta.IPAddress, 45), truncate(meta.UserAgent, 255), expiresAt, time.Now(),
	); err != nil {
		return LoginResult{}, fmt.Errorf("create session: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, time.Now(), userID); err != nil {
		return LoginResult{}, fmt.Errorf("update last login: %w", err)
	}

	user, err := s.GetUser(ctx, userID)
	if err != nil {
		return LoginResult{}, err
	}
	permissions, err := s.permissionsForRole(ctx, user.RoleID)
	if err != nil {
		return LoginResult{}, err
	}

	return LoginResult{
		Token:       token,
		ExpiresAt:   expiresAt,
		User:        user,
		Permissions: permissions,
	}, nil
}

func (s *MySQLStore) Authenticate(ctx context.Context, token string) (Session, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Session{}, ErrUnauthorized
	}
	tokenHash := HashSessionToken(token)

	var (
		userID     int64
		expiresAt  time.Time
		lastSeenAt sql.NullTime
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id, expires_at, last_seen_at FROM user_sessions WHERE token_hash = ?`,
		tokenHash,
	).Scan(&userID, &expiresAt, &lastSeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrUnauthorized
	}
	if err != nil {
		return Session{}, fmt.Errorf("find session: %w", err)
	}
	now := time.Now()
	if now.After(expiresAt) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE token_hash = ?`, tokenHash)
		return Session{}, ErrUnauthorized
	}

	user, err := s.GetUser(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrUnauthorized
	}
	if err != nil {
		return Session{}, err
	}
	if !user.IsActive {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE user_id = ?`, userID)
		return Session{}, ErrUnauthorized
	}

	permissions, err := s.permissionsForRole(ctx, user.RoleID)
	if err != nil {
		return Session{}, err
	}
	// Throttle last_seen_at writes to avoid row-lock contention when one page
	// load issues several concurrent API requests with the same session token.
	if !lastSeenAt.Valid || now.Sub(lastSeenAt.Time) >= time.Minute {
		_, _ = s.db.ExecContext(ctx, `UPDATE user_sessions SET last_seen_at = ? WHERE token_hash = ?`, now, tokenHash)
	}

	return Session{User: user, Permissions: permissions, ExpiresAt: expiresAt}, nil
}

func (s *MySQLStore) Logout(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM user_sessions WHERE token_hash = ?`,
		HashSessionToken(token),
	); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *MySQLStore) permissionsForRole(ctx context.Context, roleID *int64) ([]string, error) {
	permissions := make([]string, 0)
	if roleID == nil {
		return permissions, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.code
		 FROM role_permissions rp
		 JOIN permissions p ON p.id = rp.permission_id
		 WHERE rp.role_id = ?
		 ORDER BY p.code`,
		*roleID,
	)
	if err != nil {
		return nil, fmt.Errorf("list role permissions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("scan role permission: %w", err)
		}
		permissions = append(permissions, code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate role permissions: %w", err)
	}
	return permissions, nil
}

func (s *MySQLStore) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userSelectColumns+`
		 FROM users u
		 LEFT JOIN roles r ON r.id = u.role_id
		 ORDER BY u.name ASC, u.id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

func (s *MySQLStore) GetUser(ctx context.Context, id int64) (User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+userSelectColumns+`
		 FROM users u
		 LEFT JOIN roles r ON r.id = u.role_id
		 WHERE u.id = ?`,
		id,
	)
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user %d: %w", id, err)
	}
	return user, nil
}

func (s *MySQLStore) ensureRoleExists(ctx context.Context, roleID int64) error {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM roles WHERE id = ?`, roleID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return &ValidationError{Fields: map[string]string{"roleId": "Peran tidak ditemukan."}}
	}
	if err != nil {
		return fmt.Errorf("check role %d: %w", roleID, err)
	}
	return nil
}

func (s *MySQLStore) CreateUser(ctx context.Context, input UserInput) (User, error) {
	if err := s.ensureRoleExists(ctx, input.RoleID); err != nil {
		return User{}, err
	}
	passwordHash, err := HashPassword(input.Password)
	if err != nil {
		return User{}, err
	}

	result, err := s.db.ExecContext(ctx,
		`INSERT INTO users (name, email, password_hash, role_id, wa_number, is_active)
		 VALUES (?, ?, ?, ?, NULLIF(?, ''), ?)`,
		input.Name, input.Email, passwordHash, input.RoleID, input.WANumber, input.Active(),
	)
	if err != nil {
		if isDuplicateKey(err) {
			return User{}, ErrEmailTaken
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return User{}, fmt.Errorf("read inserted user id: %w", err)
	}
	return s.GetUser(ctx, id)
}

func (s *MySQLStore) UpdateUser(ctx context.Context, id int64, input UserInput) (User, error) {
	if _, err := s.GetUser(ctx, id); err != nil {
		return User{}, err
	}
	if err := s.ensureRoleExists(ctx, input.RoleID); err != nil {
		return User{}, err
	}

	var err error
	if input.Password != "" {
		passwordHash, hashErr := HashPassword(input.Password)
		if hashErr != nil {
			return User{}, hashErr
		}
		_, err = s.db.ExecContext(ctx,
			`UPDATE users
			 SET name = ?, email = ?, password_hash = ?, role_id = ?, wa_number = NULLIF(?, ''), is_active = ?
			 WHERE id = ?`,
			input.Name, input.Email, passwordHash, input.RoleID, input.WANumber, input.Active(), id,
		)
	} else {
		_, err = s.db.ExecContext(ctx,
			`UPDATE users
			 SET name = ?, email = ?, role_id = ?, wa_number = NULLIF(?, ''), is_active = ?
			 WHERE id = ?`,
			input.Name, input.Email, input.RoleID, input.WANumber, input.Active(), id,
		)
	}
	if err != nil {
		if isDuplicateKey(err) {
			return User{}, ErrEmailTaken
		}
		return User{}, fmt.Errorf("update user %d: %w", id, err)
	}
	if !input.Active() {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE user_id = ?`, id); err != nil {
			return User{}, fmt.Errorf("revoke deactivated user sessions: %w", err)
		}
	}
	return s.GetUser(ctx, id)
}

func (s *MySQLStore) DeleteUser(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete user %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted user count: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.name, r.slug, r.description, r.is_system,
		        (SELECT COUNT(*) FROM users u WHERE u.role_id = r.id) AS user_count,
		        r.created_at, r.updated_at
		 FROM roles r
		 ORDER BY r.is_system DESC, r.id ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()

	roles := make([]Role, 0)
	for rows.Next() {
		role, err := scanRoleMeta(rows)
		if err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		role.Permissions = make([]string, 0)
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate roles: %w", err)
	}

	permissionRows, err := s.db.QueryContext(ctx,
		`SELECT rp.role_id, p.code
		 FROM role_permissions rp
		 JOIN permissions p ON p.id = rp.permission_id
		 ORDER BY p.code`,
	)
	if err != nil {
		return nil, fmt.Errorf("list all role permissions: %w", err)
	}
	defer permissionRows.Close()

	byRole := make(map[int64][]string)
	for permissionRows.Next() {
		var (
			roleID int64
			code   string
		)
		if err := permissionRows.Scan(&roleID, &code); err != nil {
			return nil, fmt.Errorf("scan role permission mapping: %w", err)
		}
		byRole[roleID] = append(byRole[roleID], code)
	}
	if err := permissionRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate role permission mappings: %w", err)
	}
	for i := range roles {
		if codes, ok := byRole[roles[i].ID]; ok {
			roles[i].Permissions = codes
		}
	}
	return roles, nil
}

func scanRoleMeta(row rowScanner) (Role, error) {
	var (
		role     Role
		isSystem bool
	)
	if err := row.Scan(
		&role.ID, &role.Name, &role.Slug, &role.Description, &isSystem,
		&role.UserCount, &role.CreatedAt, &role.UpdatedAt,
	); err != nil {
		return Role{}, err
	}
	role.IsSystem = isSystem
	return role, nil
}

func (s *MySQLStore) GetRole(ctx context.Context, id int64) (Role, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT r.id, r.name, r.slug, r.description, r.is_system,
		        (SELECT COUNT(*) FROM users u WHERE u.role_id = r.id) AS user_count,
		        r.created_at, r.updated_at
		 FROM roles r
		 WHERE r.id = ?`,
		id,
	)
	role, err := scanRoleMeta(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Role{}, ErrNotFound
	}
	if err != nil {
		return Role{}, fmt.Errorf("get role %d: %w", id, err)
	}
	permissions, err := s.permissionsForRole(ctx, &role.ID)
	if err != nil {
		return Role{}, err
	}
	role.Permissions = permissions
	return role, nil
}

func (s *MySQLStore) CreateRole(ctx context.Context, input RoleInput) (Role, error) {
	slug := Slugify(input.Name)

	var duplicate int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM roles WHERE name = ? OR slug = ?`,
		input.Name, slug,
	).Scan(&duplicate)
	if err != nil {
		return Role{}, fmt.Errorf("check duplicate role: %w", err)
	}
	if duplicate > 0 {
		return Role{}, ErrRoleNameTaken
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Role{}, fmt.Errorf("begin create role: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx,
		`INSERT INTO roles (name, slug, description, is_system) VALUES (?, ?, ?, 0)`,
		input.Name, slug, input.Description,
	)
	if err != nil {
		if isDuplicateKey(err) {
			return Role{}, ErrRoleNameTaken
		}
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	roleID, err := result.LastInsertId()
	if err != nil {
		return Role{}, fmt.Errorf("read inserted role id: %w", err)
	}
	if err := replaceRolePermissions(ctx, tx, roleID, input.Permissions); err != nil {
		return Role{}, err
	}
	if err := tx.Commit(); err != nil {
		return Role{}, fmt.Errorf("commit create role: %w", err)
	}
	return s.GetRole(ctx, roleID)
}

func (s *MySQLStore) UpdateRole(ctx context.Context, id int64, input RoleInput) (Role, error) {
	existing, err := s.GetRole(ctx, id)
	if err != nil {
		return Role{}, err
	}
	if existing.Slug == AdminRoleSlug {
		return Role{}, ErrProtectedRole
	}

	var duplicate int
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM roles WHERE name = ? AND id <> ?`,
		input.Name, id,
	).Scan(&duplicate)
	if err != nil {
		return Role{}, fmt.Errorf("check duplicate role name: %w", err)
	}
	if duplicate > 0 {
		return Role{}, ErrRoleNameTaken
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Role{}, fmt.Errorf("begin update role: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`UPDATE roles SET name = ?, description = ? WHERE id = ?`,
		input.Name, input.Description, id,
	); err != nil {
		if isDuplicateKey(err) {
			return Role{}, ErrRoleNameTaken
		}
		return Role{}, fmt.Errorf("update role %d: %w", id, err)
	}
	if err := replaceRolePermissions(ctx, tx, id, input.Permissions); err != nil {
		return Role{}, err
	}
	if err := tx.Commit(); err != nil {
		return Role{}, fmt.Errorf("commit update role: %w", err)
	}
	return s.GetRole(ctx, id)
}

func replaceRolePermissions(ctx context.Context, tx *sql.Tx, roleID int64, codes []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM role_permissions WHERE role_id = ?`, roleID); err != nil {
		return fmt.Errorf("clear role permissions: %w", err)
	}
	for _, code := range codes {
		result, err := tx.ExecContext(ctx,
			`INSERT INTO role_permissions (role_id, permission_id)
			 SELECT ?, id FROM permissions WHERE code = ?`,
			roleID, code,
		)
		if err != nil {
			return fmt.Errorf("assign role permission %s: %w", code, err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("read assigned permission count: %w", err)
		}
		if affected == 0 {
			return &ValidationError{Fields: map[string]string{
				"permissions": fmt.Sprintf("Hak akses tidak dikenal: %s.", code),
			}}
		}
	}
	return nil
}

func (s *MySQLStore) DeleteRole(ctx context.Context, id int64) error {
	role, err := s.GetRole(ctx, id)
	if err != nil {
		return err
	}
	if role.IsSystem || role.Slug == AdminRoleSlug {
		return ErrProtectedRole
	}
	if role.UserCount > 0 {
		return ErrRoleInUse
	}

	result, err := s.db.ExecContext(ctx, `DELETE FROM roles WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete role %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted role count: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) ListPermissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT code, name, group_name, description
		 FROM permissions
		 ORDER BY group_name ASC, name ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list permissions: %w", err)
	}
	defer rows.Close()

	permissions := make([]Permission, 0, len(Permissions))
	for rows.Next() {
		var permission Permission
		if err := rows.Scan(&permission.Code, &permission.Name, &permission.Group, &permission.Description); err != nil {
			return nil, fmt.Errorf("scan permission: %w", err)
		}
		permissions = append(permissions, permission)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate permissions: %w", err)
	}
	return permissions, nil
}

// EnsureDefaultAdmin makes sure the protected admin role owns every permission
// and creates the first administrator account when no users exist yet.
func EnsureDefaultAdmin(ctx context.Context, db *sql.DB, email, password, name string) (bool, error) {
	if _, err := db.ExecContext(ctx,
		`INSERT IGNORE INTO role_permissions (role_id, permission_id)
		 SELECT r.id, p.id FROM roles r CROSS JOIN permissions p WHERE r.slug = ?`,
		AdminRoleSlug,
	); err != nil {
		return false, fmt.Errorf("sync admin permissions: %w", err)
	}

	var userCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return false, fmt.Errorf("count users: %w", err)
	}
	if userCount > 0 {
		return false, nil
	}

	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Administrator"
	}
	if email == "" || password == "" {
		return false, errors.New("default admin email and password are required when no users exist")
	}
	if len([]rune(password)) < PasswordMinLen || len(password) > PasswordMaxByte {
		return false, fmt.Errorf("default admin password must be %d-%d characters", PasswordMinLen, PasswordMaxByte)
	}

	var roleID int64
	if err := db.QueryRowContext(ctx, `SELECT id FROM roles WHERE slug = ?`, AdminRoleSlug).Scan(&roleID); err != nil {
		return false, fmt.Errorf("find admin role: %w", err)
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (name, email, password_hash, role_id, wa_number, is_active)
		 VALUES (?, ?, ?, ?, NULL, 1)`,
		name, email, passwordHash, roleID,
	); err != nil {
		return false, fmt.Errorf("create default admin: %w", err)
	}
	return true, nil
}

func isDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func truncate(value string, max int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max])
}
