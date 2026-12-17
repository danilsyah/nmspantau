package appsettings

import (
	"errors"
	"strings"
	"testing"
)

func TestInputValidate(t *testing.T) {
	valid := Input{AppName: "Jaringanku", BrandName: "Jaringanku Fiber"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid input, got %v", err)
	}

	cases := []struct {
		name  string
		field string
		value string
	}{
		{name: "empty app name", field: "appName", value: ""},
		{name: "short app name", field: "appName", value: "A"},
		{name: "long app name", field: "appName", value: strings.Repeat("A", 81)},
		{name: "multiline app name", field: "appName", value: "App\nName"},
		{name: "empty brand", field: "brandName", value: ""},
		{name: "short brand", field: "brandName", value: "A"},
		{name: "long brand", field: "brandName", value: strings.Repeat("A", 81)},
		{name: "multiline brand", field: "brandName", value: "Brand\nLine2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{AppName: "Jaringanku", BrandName: "Jaringanku Fiber"}
			if tc.field == "appName" {
				in.AppName = tc.value
			} else {
				in.BrandName = tc.value
			}
			in.Normalize()
			err := in.Validate()
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if validationErr.Fields[tc.field] == "" {
				t.Fatalf("expected %s error, got %+v", tc.field, validationErr.Fields)
			}
		})
	}
}

func TestEffectiveNames(t *testing.T) {
	if got := (Settings{}).EffectiveAppName(); got != DefaultAppName {
		t.Fatalf("expected %q, got %q", DefaultAppName, got)
	}
	if got := (Settings{AppName: "  NMS Warga  "}).EffectiveAppName(); got != "NMS Warga" {
		t.Fatalf("expected trimmed app name, got %q", got)
	}
	if got := (Settings{}).EffectiveBrandName(); got != DefaultBrandName {
		t.Fatalf("expected %q, got %q", DefaultBrandName, got)
	}
	if got := (Settings{BrandName: "  Nusantara Net  "}).EffectiveBrandName(); got != "Nusantara Net" {
		t.Fatalf("expected trimmed brand, got %q", got)
	}
}
