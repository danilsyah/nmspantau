package wagateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestInputValidate(t *testing.T) {
	valid := Input{Token: "token-123", GroupID: "120363000000000000@g.us"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid input, got %v", err)
	}
	disabled := false
	if err := (Input{Enabled: &disabled}).Validate(); err != nil {
		t.Fatalf("expected disabled empty input to be valid, got %v", err)
	}

	cases := []struct {
		name  string
		input Input
		field string
	}{
		{name: "missing token", input: Input{GroupID: "120363@g.us"}, field: "token"},
		{name: "token with space", input: Input{Token: "bad token", GroupID: "120363@g.us"}, field: "token"},
		{name: "missing group", input: Input{Token: "token"}, field: "groupId"},
		{name: "invalid group", input: Input{Token: "token", GroupID: "grup utama"}, field: "groupId"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.Validate()
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if validationErr.Fields[tc.field] == "" {
				t.Fatalf("expected field %q in %+v", tc.field, validationErr.Fields)
			}
		})
	}
}

func TestMaskToken(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"abcd":     "••••",
		"token123": "••••n123",
	}
	for input, want := range cases {
		if got := MaskToken(input); got != want {
			t.Fatalf("MaskToken(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestClientSend(t *testing.T) {
	var (
		gotToken   string
		gotTarget  string
		gotMessage string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		values, _ := url.ParseQuery(string(body))
		gotTarget = values.Get("target")
		gotMessage = values.Get("message")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.URL, time.Second)
	if err := client.Send(context.Background(), "secret", "120363@g.us", "halo grup"); err != nil {
		t.Fatalf("send message: %v", err)
	}
	if gotToken != "secret" || gotTarget != "120363@g.us" || gotMessage != "halo grup" {
		t.Fatalf("unexpected payload: token=%q target=%q message=%q", gotToken, gotTarget, gotMessage)
	}
}

func TestClientReportsGatewayError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "invalid token", http.StatusUnauthorized)
	}))
	defer server.Close()

	client := NewClient(server.URL, time.Second)
	err := client.Send(context.Background(), "token", "628111", "halo")
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected gateway status error, got %v", err)
	}
}

func TestClientReportsGatewayRejection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":false,"reason":"token tidak valid"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, time.Second)
	err := client.Send(context.Background(), "token", "628111", "halo")
	if err == nil || !strings.Contains(err.Error(), "token tidak valid") {
		t.Fatalf("expected gateway rejection, got %v", err)
	}
}

func TestNewClientUsesDefaultEndpoint(t *testing.T) {
	if got := NewClient("", time.Second).Endpoint; got != DefaultEndpoint {
		t.Fatalf("endpoint = %q, want %q", got, DefaultEndpoint)
	}
}
