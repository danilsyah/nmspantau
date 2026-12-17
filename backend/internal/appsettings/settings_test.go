package appsettings

import (
	"errors"
	"strings"
	"testing"
)

func TestInputValidate(t *testing.T) {
	valid := Input{BrandName: "Jaringanku Fiber"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid input, got %v", err)
	}

	cases := []struct {
		name  string
		value string
	}{
		{name: "empty", value: ""},
		{name: "too short", value: "A"},
		{name: "too long", value: strings.Repeat("A", 81)},
		{name: "multiline", value: "Brand\nLine2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{BrandName: tc.value}
			in.Normalize()
			err := in.Validate()
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if validationErr.Fields["brandName"] == "" {
				t.Fatalf("expected brandName error, got %+v", validationErr.Fields)
			}
		})
	}
}

func TestEffectiveBrandName(t *testing.T) {
	if got := (Settings{}).EffectiveBrandName(); got != DefaultBrandName {
		t.Fatalf("expected %q, got %q", DefaultBrandName, got)
	}
	if got := (Settings{BrandName: "  Nusantara Net  "}).EffectiveBrandName(); got != "Nusantara Net" {
		t.Fatalf("expected trimmed brand, got %q", got)
	}
}
