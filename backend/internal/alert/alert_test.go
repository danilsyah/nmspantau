package alert

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"nmsjaringanku/backend/internal/appsettings"
	"nmsjaringanku/backend/internal/tggateway"
	"nmsjaringanku/backend/internal/wagateway"
)

func TestBuildMessage(t *testing.T) {
	at := time.Date(2026, 12, 14, 3, 4, 0, 0, time.UTC)
	rx := -18.24
	tx := 1.89
	event := Event{
		DeviceName:  "OLT-Central",
		Source:      SourceONU,
		SubjectName: "Rumah Pak Budi",
		MACAddress:  "78:1d:4a:82:fa:ec",
		Status:      StatusOffline,
		RxPowerDBm:  &rx,
		TxPowerDBm:  &tx,
	}

	message := BuildMessage(event, at)
	for _, want := range []string{
		"🔴 [RT/RWNet] ONU Offline",
		"🖥️ Perangkat: OLT-Central",
		"📡 Subjek: Rumah Pak Budi",
		"🔗 MAC Address: 78:1D:4A:82:FA:EC",
		"📶 Redaman: Rx -18.24 dBm | Tx 1.89 dBm",
		"🕒 Waktu: 14 Des 2026 10.04 WIB",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("message %q does not contain %q", message, want)
		}
	}

	custom := BuildMessageWithBrand(event, "Jaringanku Fiber", at)
	if !strings.HasPrefix(custom, "🔴 [Jaringanku Fiber] ONU Offline\n") {
		t.Fatalf("unexpected custom brand message: %q", custom)
	}

	pppoeEvent := Event{
		DeviceName:  "RO-X86",
		Source:      SourceInterface,
		SubjectName: "<pppoe-11wasti>",
		CallerID:    "C4:AD:34:12:34:56",
		Status:      StatusOffline,
	}
	pppoeMessage := BuildMessageWithBrand(pppoeEvent, "AsyaRaya.Net", at)
	for _, want := range []string{
		"🔴 [AsyaRaya.Net] Interface Offline",
		"🖥️ Perangkat: RO-X86",
		"🌐 Subjek: <pppoe-11wasti>",
		"🏷️ Caller ID: C4:AD:34:12:34:56",
		"🕒 Waktu: 14 Des 2026 10.04 WIB",
	} {
		if !strings.Contains(pppoeMessage, want) {
			t.Fatalf("pppoe message %q does not contain %q", pppoeMessage, want)
		}
	}

	event.Source = SourceInterface
	event.SubjectName = "ether1"
	event.MACAddress = ""
	event.CallerID = ""
	event.Status = StatusOnline
	message = BuildMessage(event, at)
	if !strings.Contains(message, "🟢 [RT/RWNet] Interface Online") ||
		!strings.Contains(message, "🔌 Subjek: ether1") ||
		strings.Contains(message, "Redaman") ||
		strings.Contains(message, "MAC Address") ||
		strings.Contains(message, "Caller ID") {
		t.Fatalf("unexpected interface message: %q", message)
	}
}

type stubBrandReader struct {
	settings appsettings.Settings
}

func (s *stubBrandReader) Get(context.Context) (appsettings.Settings, error) {
	return s.settings, nil
}

type stubSettingsReader struct {
	settings wagateway.Settings
	err      error
}

func (s *stubSettingsReader) Get(context.Context) (wagateway.Settings, error) {
	return s.settings, s.err
}

func TestWANotifierSendsStoredSettings(t *testing.T) {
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

	settings := &stubSettingsReader{settings: wagateway.Settings{
		Token:   "stored-token",
		GroupID: "120363000000000000@g.us",
	}}
	notifier := NewWANotifier(settings, server.URL, "", "", time.Second)

	if err := notifier.Send(context.Background(), Event{Message: "halo"}); err != nil {
		t.Fatalf("send notification: %v", err)
	}
	if gotToken != "stored-token" || gotTarget != "120363000000000000@g.us" || gotMessage != "halo" {
		t.Fatalf("unexpected gateway payload: token=%q target=%q message=%q", gotToken, gotTarget, gotMessage)
	}
}

func TestWANotifierFallsBackToEnvironment(t *testing.T) {
	var (
		gotToken  string
		gotTarget string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		values, _ := url.ParseQuery(string(body))
		gotTarget = values.Get("target")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	notifier := NewWANotifier(&stubSettingsReader{}, server.URL, "env-token", "628111", time.Second)
	if err := notifier.Send(context.Background(), Event{Message: "halo"}); err != nil {
		t.Fatalf("send notification: %v", err)
	}
	if gotToken != "env-token" || gotTarget != "628111" {
		t.Fatalf("expected environment fallback, got token=%q target=%q", gotToken, gotTarget)
	}
}

func TestWANotifierReportsGatewayError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "invalid token", http.StatusUnauthorized)
	}))
	defer server.Close()

	settings := &stubSettingsReader{settings: wagateway.Settings{Token: "token", GroupID: "628111"}}
	notifier := NewWANotifier(settings, server.URL, "", "", time.Second)
	err := notifier.Send(context.Background(), Event{Message: "halo"})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected gateway status error, got %v", err)
	}
}

func TestWANotifierNotConfigured(t *testing.T) {
	notifier := NewWANotifier(&stubSettingsReader{}, "http://example.test", "", "", time.Second)

	if err := notifier.Send(context.Background(), Event{Message: "halo"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	if err := notifier.SendTest(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured from test message, got %v", err)
	}
}

func TestWANotifierSendTestUsesStoredGroup(t *testing.T) {
	var (
		gotTarget  string
		gotMessage string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		values, _ := url.ParseQuery(string(body))
		gotTarget = values.Get("target")
		gotMessage = values.Get("message")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	settings := &stubSettingsReader{settings: wagateway.Settings{
		Token:   "token",
		GroupID: "120363000000000000@g.us",
	}}
	notifier := NewWANotifier(settings, server.URL, "", "", time.Second)
	if err := notifier.SendTest(context.Background()); err != nil {
		t.Fatalf("send test message: %v", err)
	}
	if gotTarget != "120363000000000000@g.us" || !strings.Contains(gotMessage, "Pesan Uji") {
		t.Fatalf("unexpected test payload: target=%q message=%q", gotTarget, gotMessage)
	}
}

type stubTGSettingsReader struct {
	settings tggateway.Settings
	err      error
}

func (s *stubTGSettingsReader) Get(context.Context) (tggateway.Settings, error) {
	return s.settings, s.err
}

func TestTelegramNotifierSendsStoredSettings(t *testing.T) {
	var (
		gotPath string
		gotBody struct {
			ChatID string `json:"chat_id"`
			Text   string `json:"text"`
		}
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	settings := &stubTGSettingsReader{settings: tggateway.Settings{
		BotToken: "123456:stored-token",
		ChatID:   "-1001234567890",
	}}
	notifier := NewTelegramNotifier(settings, server.URL, "", "", time.Second)

	if err := notifier.Send(context.Background(), Event{Message: "halo telegram"}); err != nil {
		t.Fatalf("send telegram notification: %v", err)
	}
	if gotPath != "/bot123456:stored-token/sendMessage" || gotBody.ChatID != "-1001234567890" || gotBody.Text != "halo telegram" {
		t.Fatalf("unexpected telegram payload: path=%q body=%+v", gotPath, gotBody)
	}
}

func TestTelegramNotifierRespectsDisabledToggle(t *testing.T) {
	settings := &stubTGSettingsReader{settings: tggateway.Settings{
		Disabled: true,
		BotToken: "123456:stored-token",
		ChatID:   "-1001234567890",
	}}
	notifier := NewTelegramNotifier(settings, "http://example.test", "", "", time.Second)

	if err := notifier.Send(context.Background(), Event{Message: "halo"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured when disabled, got %v", err)
	}
}

func TestTelegramNotifierSendTest(t *testing.T) {
	var gotBody struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	settings := &stubTGSettingsReader{settings: tggateway.Settings{
		BotToken: "123456:stored-token",
		ChatID:   "-100999",
	}}
	notifier := NewTelegramNotifier(settings, server.URL, "", "", time.Second)

	if err := notifier.SendTest(context.Background()); err != nil {
		t.Fatalf("send telegram test: %v", err)
	}
	if gotBody.ChatID != "-100999" || !strings.Contains(gotBody.Text, "Pesan Uji") {
		t.Fatalf("unexpected telegram test payload: %+v", gotBody)
	}
}
