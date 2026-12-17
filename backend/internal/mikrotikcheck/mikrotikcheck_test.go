package mikrotikcheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-routeros/routeros/v3/proto"
)

func TestHTTPProbeSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if !ok || username != "admin" || password != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rest/system/resource":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"version":    "7.16.2",
				"board-name": "hEX",
				"uptime":     "1d2h3m",
				"cpu-load":   7,
			})
		case "/rest/system/identity":
			_ = json.NewEncoder(w).Encode(map[string]string{"name": "RB-Core-01"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	host, port := hostPort(t, server.URL)
	checker := New(2 * time.Second)
	result := checker.Test(context.Background(), Target{
		Protocol: ProtocolHTTP,
		Host:     host,
		Port:     port,
		Username: "admin",
		Password: "secret",
	})

	if !result.Reachable {
		t.Fatalf("expected reachable, got %q", result.Message)
	}
	if result.Version != "7.16.2" || result.BoardName != "hEX" || result.CPULoad != 7 {
		t.Fatalf("unexpected resource details: %+v", result)
	}
	if result.Identity != "RB-Core-01" {
		t.Fatalf("expected identity, got %q", result.Identity)
	}
}

func TestHTTPProbeRejectsCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	host, port := hostPort(t, server.URL)
	checker := New(2 * time.Second)
	result := checker.Test(context.Background(), Target{
		Protocol: ProtocolHTTP,
		Host:     host,
		Port:     port,
		Username: "admin",
		Password: "wrong",
	})

	if result.Reachable {
		t.Fatal("expected unreachable response")
	}
	if !strings.Contains(result.Message, "kredensial") {
		t.Fatalf("unexpected message: %q", result.Message)
	}
}

func TestAPIProbeSuccess(t *testing.T) {
	host, port := startFakeAPI(t, func(reader proto.Reader, writer proto.Writer) error {
		login, err := reader.ReadSentence()
		if err != nil {
			return err
		}
		if login.Word != "/login" || login.Map["name"] != "admin" || login.Map["password"] != "secret" {
			return fmt.Errorf("unexpected login sentence: %+v", login)
		}
		writeSentence(writer, "!done", nil)

		resource, err := reader.ReadSentence()
		if err != nil {
			return err
		}
		if resource.Word != "/system/resource/print" {
			return fmt.Errorf("unexpected command %q", resource.Word)
		}
		writeSentence(writer, "!re", map[string]string{
			"version":    "7.16.2",
			"board-name": "hEX",
			"uptime":     "1d2h3m",
			"cpu-load":   "7",
		})
		writeSentence(writer, "!done", nil)

		identity, err := reader.ReadSentence()
		if err != nil {
			return err
		}
		if identity.Word != "/system/identity/print" {
			return fmt.Errorf("unexpected command %q", identity.Word)
		}
		writeSentence(writer, "!re", map[string]string{"name": "RB-Core-01"})
		writeSentence(writer, "!done", nil)
		return nil
	})

	checker := New(2 * time.Second)
	result := checker.Test(context.Background(), Target{
		Protocol: ProtocolAPI,
		Host:     host,
		Port:     port,
		Username: "admin",
		Password: "secret",
	})

	if !result.Reachable {
		t.Fatalf("expected reachable, got %q", result.Message)
	}
	if result.Version != "7.16.2" || result.BoardName != "hEX" || result.CPULoad != 7 {
		t.Fatalf("unexpected resource details: %+v", result)
	}
	if result.Identity != "RB-Core-01" {
		t.Fatalf("expected identity, got %q", result.Identity)
	}
}

func TestAPIProbeRejectsCredentials(t *testing.T) {
	host, port := startFakeAPI(t, func(reader proto.Reader, writer proto.Writer) error {
		if _, err := reader.ReadSentence(); err != nil {
			return err
		}
		writeSentence(writer, "!trap", map[string]string{"message": "invalid user name or password (6)"})
		writeSentence(writer, "!done", nil)
		return nil
	})

	checker := New(2 * time.Second)
	result := checker.Test(context.Background(), Target{
		Protocol: ProtocolAPI,
		Host:     host,
		Port:     port,
		Username: "admin",
		Password: "wrong",
	})

	if result.Reachable {
		t.Fatal("expected unreachable response")
	}
	if !strings.Contains(result.Message, "kredensial") {
		t.Fatalf("unexpected message: %q", result.Message)
	}
}

func TestProbeRejectsInvalidTargets(t *testing.T) {
	checker := New(time.Second)
	targets := []Target{
		{Protocol: ProtocolAPI, Host: "nope", Port: 8728, Username: "admin", Password: "secret"},
		{Protocol: ProtocolAPI, Host: "10.10.10.1", Port: 0, Username: "admin", Password: "secret"},
		{Protocol: ProtocolHTTP, Host: "10.10.10.1", Port: 80, Password: "secret"},
		{Protocol: ProtocolHTTP, Host: "10.10.10.1", Port: 80, Username: "admin"},
		{Protocol: "ssh", Host: "10.10.10.1", Port: 22, Username: "admin", Password: "secret"},
	}

	for _, target := range targets {
		result := checker.Test(context.Background(), target)
		if result.Reachable {
			t.Fatalf("expected target %+v to be rejected", target)
		}
		if result.Message == "" {
			t.Fatalf("expected a message for target %+v", target)
		}
	}
}

func TestFriendlyErrors(t *testing.T) {
	if message := friendlyAPIError(errors.New("dial tcp 10.10.10.1:8728: connect: connection refused")); !strings.Contains(message, "service api") {
		t.Fatalf("unexpected API error: %q", message)
	}
	if message := friendlyAPIError(errors.New("not enough permissions (9)")); !strings.Contains(message, "izin") {
		t.Fatalf("unexpected API permission error: %q", message)
	}
	if message := friendlyHTTPError(errUnauthorized); !strings.Contains(message, "kredensial") {
		t.Fatalf("unexpected HTTP auth error: %q", message)
	}
}

func hostPort(t *testing.T, rawURL string) (string, int) {
	t.Helper()

	address := strings.TrimPrefix(rawURL, "http://")
	host, rawPort, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatalf("split server address: %v", err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatalf("parse server port: %v", err)
	}
	return host, port
}

func startFakeAPI(t *testing.T, handler func(reader proto.Reader, writer proto.Writer) error) (string, int) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)

		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		if err := handler(proto.NewReader(conn), proto.NewWriter(conn)); err != nil {
			t.Errorf("fake api server: %v", err)
		}
	}()

	t.Cleanup(func() {
		_ = listener.Close()
		<-done
	})

	address := listener.Addr().(*net.TCPAddr)
	return address.IP.String(), address.Port
}

func writeSentence(writer proto.Writer, word string, attributes map[string]string) {
	writer.BeginSentence()
	writer.WriteWord(word)
	for key, value := range attributes {
		writer.WriteWord("=" + key + "=" + value)
	}
	_ = writer.EndSentence()
}
