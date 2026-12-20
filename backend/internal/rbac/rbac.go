package rbac

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

const (
	PermissionDashboardView = "dashboard.view"
	PermissionDevicesView   = "devices.view"
	PermissionDevicesManage = "devices.manage"
	PermissionOnusView      = "onus.view"
	PermissionOnusManage      = "onus.manage"
	PermissionSubscribersView = "subscribers.view"
	PermissionReportsView     = "reports.view"
	PermissionTasksView       = "tasks.view"
	PermissionTasksManage     = "tasks.manage"
	PermissionAlertsView      = "alerts.view"
	PermissionAnomaliesView = "anomalies.view"
	PermissionSettingsView  = "settings.view"
	PermissionSettingsMgmt  = "settings.manage"
	PermissionUsersView     = "users.view"
	PermissionUsersManage   = "users.manage"
	PermissionRolesView     = "roles.view"
	PermissionRolesManage   = "roles.manage"
)

const (
	AdminRoleSlug   = "admin"
	PasswordMinLen  = 8
	PasswordMaxByte = 72
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInactiveUser       = errors.New("user is inactive")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrNotFound           = errors.New("not found")
	ErrEmailTaken         = errors.New("email already taken")
	ErrRoleNameTaken      = errors.New("role name already taken")
	ErrProtectedRole      = errors.New("role is protected")
	ErrRoleInUse          = errors.New("role is in use")
)

type Permission struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

// Permissions is the canonical catalog of permissions understood by the API.
var Permissions = []Permission{
	{Code: PermissionDashboardView, Name: "Lihat Dashboard", Group: "Monitoring", Description: "Melihat ringkasan perangkat, trafik, dan kesehatan ping di dashboard."},
	{Code: PermissionDevicesView, Name: "Lihat Perangkat", Group: "Monitoring", Description: "Melihat daftar dan detail perangkat beserta metriknya."},
	{Code: PermissionDevicesManage, Name: "Kelola Perangkat", Group: "Monitoring", Description: "Menambah, mengubah, menghapus, dan menguji koneksi perangkat."},
	{Code: PermissionOnusView, Name: "Lihat ONU OLT", Group: "Monitoring", Description: "Melihat daftar ONU pada perangkat OLT."},
	{Code: PermissionOnusManage, Name: "Kelola ONU OLT", Group: "Monitoring", Description: "Menyinkronkan ONU dan mengubah alias ONU."},
	{Code: PermissionSubscribersView, Name: "Lihat Pelanggan Aktif", Group: "Monitoring", Description: "Melihat daftar pelanggan PPPoE & Hotspot aktif, durasi uptime, dan grafik tren."},
	{Code: PermissionReportsView, Name: "Lihat Laporan NOC", Group: "Monitoring", Description: "Melihat, mengekspor CSV/PDF, dan mengirim ringkasan laporan kualitas jaringan NOC."},
	{Code: PermissionTasksView, Name: "Lihat Tugas NOC", Group: "Monitoring", Description: "Melihat board Kanban dan daftar tugas operasional NOC."},
	{Code: PermissionTasksManage, Name: "Kelola Tugas NOC", Group: "Monitoring", Description: "Membuat, mengubah, memindahkan status, dan menghapus tugas NOC."},
	{Code: PermissionAlertsView, Name: "Lihat Notifikasi", Group: "Monitoring", Description: "Melihat riwayat notifikasi ONU, interface, dan anomali."},
	{Code: PermissionAnomaliesView, Name: "Lihat Anomali", Group: "Monitoring", Description: "Melihat laporan anomali flapping dan intermitten."},
	{Code: PermissionSettingsView, Name: "Lihat Pengaturan", Group: "Pengaturan", Description: "Melihat pengaturan umum, brand, dan kanal notifikasi."},
	{Code: PermissionSettingsMgmt, Name: "Kelola Pengaturan", Group: "Pengaturan", Description: "Mengubah pengaturan brand dan kanal notifikasi."},
	{Code: PermissionUsersView, Name: "Lihat Pengguna", Group: "RBAC", Description: "Melihat daftar pengguna dan perannya."},
	{Code: PermissionUsersManage, Name: "Kelola Pengguna", Group: "RBAC", Description: "Menambah, mengubah, menonaktifkan, dan menghapus pengguna."},
	{Code: PermissionRolesView, Name: "Lihat Peran & Hak Akses", Group: "RBAC", Description: "Melihat daftar peran dan hak aksesnya."},
	{Code: PermissionRolesManage, Name: "Kelola Peran & Hak Akses", Group: "RBAC", Description: "Membuat dan mengubah peran beserta hak aksesnya."},
}

var permissionCodes = func() map[string]struct{} {
	codes := make(map[string]struct{}, len(Permissions))
	for _, permission := range Permissions {
		codes[permission.Code] = struct{}{}
	}
	return codes
}()

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("rbac validation failed on %d field(s)", len(e.Fields))
}

type User struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	RoleID       *int64     `json:"roleId"`
	RoleName     string     `json:"roleName"`
	RoleSlug     string     `json:"roleSlug"`
	WANumber     string     `json:"waNumber"`
	IsActive     bool       `json:"isActive"`
	LastLoginAt  *time.Time `json:"lastLoginAt"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	passwordHash string
}

type Role struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"isSystem"`
	Permissions []string  `json:"permissions"`
	UserCount   int       `json:"userCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Session struct {
	User        User
	Permissions []string
	ExpiresAt   time.Time
}

func (s Session) Can(permission string) bool {
	for _, code := range s.Permissions {
		if code == permission {
			return true
		}
	}
	return false
}

type SessionMeta struct {
	IPAddress string
	UserAgent string
}

type LoginResult struct {
	Token       string    `json:"token"`
	ExpiresAt   time.Time `json:"expiresAt"`
	User        User      `json:"user"`
	Permissions []string  `json:"permissions"`
}

type UserInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	RoleID   int64  `json:"roleId"`
	WANumber string `json:"waNumber"`
	IsActive *bool  `json:"isActive"`
}

func (in *UserInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.WANumber = strings.TrimSpace(in.WANumber)
	if in.IsActive == nil {
		active := true
		in.IsActive = &active
	}
}

func (in UserInput) Active() bool {
	return in.IsActive == nil || *in.IsActive
}

var (
	emailPattern    = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
	waNumberPattern = regexp.MustCompile(`^[0-9+\-\s()]{6,32}$`)
)

func (in UserInput) Validate(requirePassword bool) error {
	fields := make(map[string]string)

	if in.Name == "" {
		fields["name"] = "Nama pengguna wajib diisi."
	} else if len([]rune(in.Name)) < 2 || len([]rune(in.Name)) > 120 {
		fields["name"] = "Nama pengguna harus 2 sampai 120 karakter."
	}

	if in.Email == "" {
		fields["email"] = "Email wajib diisi."
	} else if len(in.Email) > 190 || !emailPattern.MatchString(in.Email) {
		fields["email"] = "Format email tidak valid."
	}

	if requirePassword && in.Password == "" {
		fields["password"] = "Kata sandi wajib diisi."
	} else if in.Password != "" {
		if len([]rune(in.Password)) < PasswordMinLen || strings.TrimSpace(in.Password) == "" {
			fields["password"] = fmt.Sprintf("Kata sandi minimal %d karakter.", PasswordMinLen)
		} else if len(in.Password) > PasswordMaxByte {
			fields["password"] = fmt.Sprintf("Kata sandi maksimal %d byte.", PasswordMaxByte)
		}
	}

	if in.RoleID < 1 {
		fields["roleId"] = "Peran wajib dipilih."
	}

	if in.WANumber != "" && !waNumberPattern.MatchString(in.WANumber) {
		fields["waNumber"] = "Nomor WhatsApp hanya boleh berisi angka, +, spasi, tanda hubung, atau kurung (6–32 karakter)."
	}

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

type RoleInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func (in *RoleInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)

	seen := make(map[string]struct{}, len(in.Permissions))
	cleaned := make([]string, 0, len(in.Permissions))
	for _, code := range in.Permissions {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if _, exists := seen[code]; exists {
			continue
		}
		seen[code] = struct{}{}
		cleaned = append(cleaned, code)
	}
	sort.Strings(cleaned)
	in.Permissions = cleaned
}

func (in RoleInput) Validate() error {
	fields := make(map[string]string)

	nameLen := len([]rune(in.Name))
	switch {
	case in.Name == "":
		fields["name"] = "Nama peran wajib diisi."
	case nameLen < 2 || nameLen > 80:
		fields["name"] = "Nama peran harus 2 sampai 80 karakter."
	}

	if len([]rune(in.Description)) > 255 {
		fields["description"] = "Deskripsi peran maksimal 255 karakter."
	}

	if len(in.Permissions) == 0 {
		fields["permissions"] = "Pilih minimal satu hak akses."
	} else {
		for _, code := range in.Permissions {
			if _, ok := permissionCodes[code]; !ok {
				fields["permissions"] = fmt.Sprintf("Hak akses tidak dikenal: %s.", code)
				break
			}
		}
	}

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// Slugify converts a role name into a URL-safe unique identifier candidate.
func Slugify(value string) string {
	var builder strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		switch {
		case unicode.IsLetter(r) && r <= unicode.MaxASCII, unicode.IsDigit(r) && r <= unicode.MaxASCII:
			builder.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-' || r == '_' || r == '/':
			if !lastDash && builder.Len() > 0 {
				builder.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if len(slug) > 80 {
		slug = strings.Trim(slug[:80], "-")
	}
	if slug == "" {
		return "peran"
	}
	return slug
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateSessionToken returns an opaque token for the client and the SHA-256
// hash that is persisted in the database.
func GenerateSessionToken() (token string, tokenHash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, HashSessionToken(token), nil
}

func HashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
