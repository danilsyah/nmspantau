package rbac

import (
	"errors"
	"strings"
	"testing"
)

func boolPtr(value bool) *bool { return &value }

func TestUserInputValidate(t *testing.T) {
	valid := UserInput{
		Name:     "  Budi Santoso ",
		Email:    "BUDI@Example.com ",
		Password: "rahasia123",
		RoleID:   2,
		WANumber: "+62 812-3456-7890",
	}
	valid.Normalize()
	if valid.Name != "Budi Santoso" || valid.Email != "budi@example.com" {
		t.Fatalf("unexpected normalized input: %+v", valid)
	}
	if !valid.Active() {
		t.Fatal("expected users to be active by default")
	}
	if err := valid.Validate(true); err != nil {
		t.Fatalf("expected valid input, got %v", err)
	}

	invalid := UserInput{Name: "A", Email: "not-an-email", RoleID: 0, IsActive: boolPtr(false)}
	invalid.Normalize()
	err := invalid.Validate(true)
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("expected validation error, got %v", err)
	}
	for _, field := range []string{"name", "email", "password", "roleId"} {
		if validationErr.Fields[field] == "" {
			t.Errorf("expected validation message for %s", field)
		}
	}
	if invalid.Active() {
		t.Fatal("expected explicit inactive flag to be preserved")
	}
}

func TestUserInputUpdateAllowsEmptyPassword(t *testing.T) {
	input := UserInput{Name: "Operator Satu", Email: "operator@example.com", RoleID: 2}
	input.Normalize()
	if err := input.Validate(false); err != nil {
		t.Fatalf("expected update without password to be valid, got %v", err)
	}
	if err := input.Validate(true); err == nil {
		t.Fatal("expected create without password to fail validation")
	}
}

func TestRoleInputValidateAndNormalize(t *testing.T) {
	input := RoleInput{
		Name:        "  Teknisi Lapangan ",
		Description: "  Mengelola perangkat  ",
		Permissions: []string{"devices.view", "devices.view", "  ", "devices.manage"},
	}
	input.Normalize()
	if input.Name != "Teknisi Lapangan" || input.Description != "Mengelola perangkat" {
		t.Fatalf("unexpected normalized role: %+v", input)
	}
	if len(input.Permissions) != 2 || input.Permissions[0] != "devices.manage" || input.Permissions[1] != "devices.view" {
		t.Fatalf("unexpected normalized permissions: %v", input.Permissions)
	}
	if err := input.Validate(); err != nil {
		t.Fatalf("expected valid role, got %v", err)
	}

	invalid := RoleInput{Name: "X", Permissions: []string{"devices.view", "unknown.perm"}}
	invalid.Normalize()
	err := invalid.Validate()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("expected validation error, got %v", err)
	}
	if validationErr.Fields["name"] == "" || !strings.Contains(validationErr.Fields["permissions"], "unknown.perm") {
		t.Fatalf("unexpected validation fields: %+v", validationErr.Fields)
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Teknisi Lapangan":   "teknisi-lapangan",
		"  NOC / Support  ":  "noc-support",
		"---":                "peran",
		"Admin_OPS 2026":     "admin-ops-2026",
		"Supervisor Wilayah": "supervisor-wilayah",
	}
	for input, expected := range cases {
		if got := Slugify(input); got != expected {
			t.Errorf("Slugify(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestPasswordAndSessionTokenHelpers(t *testing.T) {
	hash, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if hash == "rahasia123" {
		t.Fatal("password hash must not equal plaintext")
	}
	if !CheckPassword(hash, "rahasia123") {
		t.Fatal("expected password to match hash")
	}
	if CheckPassword(hash, "salah") {
		t.Fatal("expected wrong password to be rejected")
	}

	token, tokenHash, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("generate session token: %v", err)
	}
	if len(token) < 32 {
		t.Fatalf("expected a long opaque token, got %q", token)
	}
	if tokenHash != HashSessionToken(token) {
		t.Fatal("token hash does not match the generated token")
	}
	if tokenHash == token {
		t.Fatal("stored token hash must differ from the raw token")
	}
}

func TestSessionCan(t *testing.T) {
	session := Session{Permissions: []string{PermissionDevicesView, PermissionUsersManage}}
	if !session.Can(PermissionDevicesView) {
		t.Fatal("expected permission to be granted")
	}
	if session.Can(PermissionRolesManage) {
		t.Fatal("expected permission to be denied")
	}
}
