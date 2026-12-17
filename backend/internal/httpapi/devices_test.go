package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"nmsjaringanku/backend/internal/device"
	"nmsjaringanku/backend/internal/metrics"
	"nmsjaringanku/backend/internal/mikrotikcheck"
	"nmsjaringanku/backend/internal/snmpcheck"
)

type stubStore struct {
	listFn        func(filter device.Filter) ([]device.Device, error)
	getFn         func(id int64) (device.Device, error)
	createFn      func(input device.Input) (device.Device, error)
	updateFn      func(id int64, input device.Input) (device.Device, error)
	deleteFn      func(id int64) error
	markSeenFn    func(id int64, seenAt time.Time) error
	markOfflineFn func(id int64) error
}

type stubChecker struct {
	testFn func(target snmpcheck.Target) snmpcheck.Result
}

type stubMikrotikChecker struct {
	testFn func(target mikrotikcheck.Target) mikrotikcheck.Result
}

func (s *stubMikrotikChecker) Test(_ context.Context, target mikrotikcheck.Target) mikrotikcheck.Result {
	if s.testFn != nil {
		return s.testFn(target)
	}
	return mikrotikcheck.Result{Protocol: target.Protocol, Reachable: false, Message: "unreachable"}
}

func (s *stubChecker) Test(_ context.Context, target snmpcheck.Target) snmpcheck.Result {
	if s.testFn != nil {
		return s.testFn(target)
	}
	return snmpcheck.Result{Reachable: false, Message: "unreachable"}
}

func (s *stubStore) List(_ context.Context, filter device.Filter) ([]device.Device, error) {
	if s.listFn != nil {
		return s.listFn(filter)
	}
	return []device.Device{}, nil
}

func (s *stubStore) Get(_ context.Context, id int64) (device.Device, error) {
	if s.getFn != nil {
		return s.getFn(id)
	}
	return device.Device{}, device.ErrNotFound
}

func (s *stubStore) Create(_ context.Context, input device.Input) (device.Device, error) {
	if s.createFn != nil {
		return s.createFn(input)
	}
	return device.Device{}, nil
}

func (s *stubStore) Update(_ context.Context, id int64, input device.Input) (device.Device, error) {
	if s.updateFn != nil {
		return s.updateFn(id, input)
	}
	return device.Device{}, device.ErrNotFound
}

func (s *stubStore) Delete(_ context.Context, id int64) error {
	if s.deleteFn != nil {
		return s.deleteFn(id)
	}
	return nil
}

func (s *stubStore) MarkSeen(_ context.Context, id int64, seenAt time.Time) error {
	if s.markSeenFn != nil {
		return s.markSeenFn(id, seenAt)
	}
	return nil
}

func (s *stubStore) MarkOffline(_ context.Context, id int64) error {
	if s.markOfflineFn != nil {
		return s.markOfflineFn(id)
	}
	return nil
}

func newTestHandler(store device.Store) http.Handler {
	return newTestHandlerWithChecker(store, &stubChecker{})
}

func newTestHandlerWithChecker(store device.Store, checker snmpcheck.Checker) http.Handler {
	return newTestHandlerWithCheckers(store, checker, &stubMikrotikChecker{})
}

func newTestHandlerWithCheckers(store device.Store, checker snmpcheck.Checker, mikrotik mikrotikcheck.Checker) http.Handler {
	return newTestHandlerFull(store, nil, checker, mikrotik)
}

func newTestHandlerFull(store device.Store, metricStore metrics.Store, checker snmpcheck.Checker, mikrotik mikrotikcheck.Checker) http.Handler {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(store, metricStore, nil, nil, nil, logger, checker, mikrotik).Router()
}

func TestCreateDeviceAppliesDefaults(t *testing.T) {
	var received device.Input
	store := &stubStore{
		createFn: func(input device.Input) (device.Device, error) {
			received = input
			return device.Device{
				ID:            7,
				Name:          input.Name,
				DeviceType:    input.DeviceType,
				IPAddress:     input.IPAddress,
				SNMPCommunity: input.SNMPCommunity,
				SNMPVersion:   input.SNMPVersion,
				SNMPPort:      input.SNMPPort,
				Status:        device.StatusUnknown,
			}, nil
		},
	}

	body := `{"name":"  RB-Core-01 ","ipAddress":"10.10.10.1","snmpCommunity":"public"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.Name != "RB-Core-01" {
		t.Fatalf("expected trimmed name, got %q", received.Name)
	}
	if received.DeviceType != device.TypeRouter {
		t.Fatalf("expected default device type, got %q", received.DeviceType)
	}
	if received.SNMPVersion != device.SNMPv2c {
		t.Fatalf("expected default snmp version, got %q", received.SNMPVersion)
	}
	if received.SNMPPort != 161 {
		t.Fatalf("expected default snmp port, got %d", received.SNMPPort)
	}

	var payload struct {
		Data device.Device `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Data.ID != 7 {
		t.Fatalf("expected device id 7, got %d", payload.Data.ID)
	}
}

func TestCreateDeviceRejectsInvalidInput(t *testing.T) {
	called := false
	store := &stubStore{
		createFn: func(input device.Input) (device.Device, error) {
			called = true
			return device.Device{}, nil
		},
	}

	body := `{"name":"RB","ipAddress":"not-an-ip","snmpCommunity":"public"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected status 422, got %d", recorder.Code)
	}
	if called {
		t.Fatal("store must not be called when validation fails")
	}

	var payload struct {
		Error errorBody `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Error.Code != "validation_error" {
		t.Fatalf("expected validation_error code, got %q", payload.Error.Code)
	}
	if payload.Error.Fields["ipAddress"] == "" {
		t.Fatalf("expected ipAddress field error, got %v", payload.Error.Fields)
	}
}

func TestCreateDeviceAllowsSameIPAddress(t *testing.T) {
	createdID := int64(0)
	store := &stubStore{
		createFn: func(input device.Input) (device.Device, error) {
			createdID++
			return device.Device{
				ID:            createdID,
				Name:          input.Name,
				DeviceType:    input.DeviceType,
				IPAddress:     input.IPAddress,
				SNMPCommunity: input.SNMPCommunity,
				SNMPVersion:   input.SNMPVersion,
				SNMPPort:      input.SNMPPort,
				Status:        device.StatusUnknown,
			}, nil
		},
	}

	handler := newTestHandler(store)
	bodies := []string{
		`{"name":"OLT-E-HIOSO-01","deviceType":"olt","ipAddress":"103.115.20.20","snmpPort":1611,"snmpCommunity":"public"}`,
		`{"name":"OLT-E-HIOSO-02","deviceType":"olt","ipAddress":"103.115.20.20","snmpPort":1612,"snmpCommunity":"public"}`,
	}

	for _, body := range bodies {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/devices", bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusCreated {
			t.Fatalf("expected status 201, got %d: %s", recorder.Code, recorder.Body.String())
		}
	}
}

func TestGetDeviceNotFound(t *testing.T) {
	store := &stubStore{}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/devices/42", nil)
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", recorder.Code)
	}
}

func TestListDevicesPassesFilters(t *testing.T) {
	var received device.Filter
	store := &stubStore{
		listFn: func(filter device.Filter) ([]device.Device, error) {
			received = filter
			return []device.Device{}, nil
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/devices?search=core&status=online", nil)
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if received.Search != "core" {
		t.Fatalf("expected search filter core, got %q", received.Search)
	}
	if received.Status != device.StatusOnline {
		t.Fatalf("expected status filter online, got %q", received.Status)
	}
}

func TestTestConnectionUsesOverridesAndMarksSeen(t *testing.T) {
	var (
		target snmpcheck.Target
		marked bool
	)
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{
				ID:            id,
				IPAddress:     "10.10.10.1",
				SNMPCommunity: "public",
				SNMPVersion:   device.SNMPv2c,
				SNMPPort:      161,
			}, nil
		},
		markSeenFn: func(id int64, seenAt time.Time) error {
			marked = id == 3 && !seenAt.IsZero()
			return nil
		},
	}
	checker := &stubChecker{
		testFn: func(received snmpcheck.Target) snmpcheck.Result {
			target = received
			return snmpcheck.Result{
				Reachable: true,
				LatencyMS: 12,
				Message:   "Koneksi SNMP berhasil.",
				SysDescr:  "RouterOS 7.16",
				SysName:   "RB-Core-01",
				SysUptime: "1d 2h 3m",
			}
		},
	}

	body := `{"ipAddress":"10.10.10.2","snmpCommunity":"private","snmpVersion":"v2c","snmpPort":1161}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/3/test-connection", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandlerWithChecker(store, checker).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if target.Host != "10.10.10.2" || target.Port != 1161 || target.Community != "private" || target.Version != "v2c" {
		t.Fatalf("unexpected target: %+v", target)
	}
	if !marked {
		t.Fatal("expected successful probe to mark the device as seen")
	}

	var payload struct {
		Data snmpcheck.Result `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !payload.Data.Reachable || payload.Data.SysName != "RB-Core-01" || payload.Data.LatencyMS != 12 {
		t.Fatalf("unexpected result: %+v", payload.Data)
	}
}

func TestTestConnectionUnreachableDoesNotMarkSeen(t *testing.T) {
	marked := false
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id, IPAddress: "10.10.10.1", SNMPCommunity: "public", SNMPVersion: device.SNMPv2c, SNMPPort: 161}, nil
		},
		markSeenFn: func(id int64, seenAt time.Time) error {
			marked = true
			return nil
		},
	}
	checker := &stubChecker{
		testFn: func(snmpcheck.Target) snmpcheck.Result {
			return snmpcheck.Result{Reachable: false, Message: "Tidak ada respons SNMP."}
		},
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/3/test-connection", nil)
	recorder := httptest.NewRecorder()

	newTestHandlerWithChecker(store, checker).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if marked {
		t.Fatal("failed probe must not mark the device as seen")
	}
}

func TestTestConnectionRejectsInvalidOverride(t *testing.T) {
	called := false
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{ID: id, IPAddress: "10.10.10.1", SNMPCommunity: "public", SNMPVersion: device.SNMPv2c, SNMPPort: 161}, nil
		},
	}
	checker := &stubChecker{
		testFn: func(snmpcheck.Target) snmpcheck.Result {
			called = true
			return snmpcheck.Result{Reachable: true}
		},
	}

	body := `{"ipAddress":"not-an-ip"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/3/test-connection", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandlerWithChecker(store, checker).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected status 422, got %d", recorder.Code)
	}
	if called {
		t.Fatal("checker must not run with an invalid target")
	}
}

func TestTestConnectionDeviceNotFound(t *testing.T) {
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{}, device.ErrNotFound
		},
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/42/test-connection", nil)
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", recorder.Code)
	}
}

func TestDeleteDevice(t *testing.T) {
	var deletedID int64
	store := &stubStore{
		deleteFn: func(id int64) error {
			deletedID = id
			return nil
		},
	}

	request := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/9", nil)
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d", recorder.Code)
	}
	if deletedID != 9 {
		t.Fatalf("expected device 9 to be deleted, got %d", deletedID)
	}
}

func TestCreateDeviceMikrotikAPIDefaultsPort(t *testing.T) {
	var received device.Input
	store := &stubStore{
		createFn: func(input device.Input) (device.Device, error) {
			received = input
			return device.Device{ID: 11, ConnectionType: input.ConnectionType}, nil
		},
	}

	body := `{"name":"RB-Core-01","connectionType":"api","ipAddress":"10.10.10.1","mikrotikUsername":"admin","mikrotikPassword":"secret"}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.ConnectionType != device.ConnectionAPI {
		t.Fatalf("expected connection type api, got %q", received.ConnectionType)
	}
	if received.MikrotikPort != 8728 {
		t.Fatalf("expected default api port 8728, got %d", received.MikrotikPort)
	}
}

func TestTestConnectionMikrotikUsesStoredConfig(t *testing.T) {
	var (
		target mikrotikcheck.Target
		marked bool
	)
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{
				ID:               id,
				ConnectionType:   device.ConnectionHTTP,
				IPAddress:        "10.10.10.1",
				MikrotikUsername: "admin",
				MikrotikPassword: "secret",
				MikrotikPort:     80,
			}, nil
		},
		markSeenFn: func(id int64, seenAt time.Time) error {
			marked = id == 3 && !seenAt.IsZero()
			return nil
		},
	}
	checker := &stubMikrotikChecker{
		testFn: func(received mikrotikcheck.Target) mikrotikcheck.Result {
			target = received
			return mikrotikcheck.Result{
				Protocol:  received.Protocol,
				Reachable: true,
				LatencyMS: 9,
				Message:   "Koneksi MikroTik HTTP berhasil.",
				Identity:  "RB-Core-01",
			}
		},
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/3/test-connection", nil)
	recorder := httptest.NewRecorder()

	newTestHandlerWithCheckers(store, &stubChecker{}, checker).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if target.Protocol != "http" || target.Host != "10.10.10.1" || target.Port != 80 {
		t.Fatalf("unexpected target: %+v", target)
	}
	if target.Username != "admin" || target.Password != "secret" || target.UseTLS {
		t.Fatalf("unexpected credentials: %+v", target)
	}
	if !marked {
		t.Fatal("expected successful probe to mark the device as seen")
	}

	var payload struct {
		Data mikrotikcheck.Result `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !payload.Data.Reachable || payload.Data.Identity != "RB-Core-01" {
		t.Fatalf("unexpected result: %+v", payload.Data)
	}
}

func TestTestConnectionMikrotikAppliesOverrides(t *testing.T) {
	tls := true
	var target mikrotikcheck.Target
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{
				ID:               id,
				ConnectionType:   device.ConnectionAPI,
				IPAddress:        "10.10.10.1",
				MikrotikUsername: "admin",
				MikrotikPassword: "stored",
				MikrotikPort:     8728,
			}, nil
		},
	}
	checker := &stubMikrotikChecker{
		testFn: func(received mikrotikcheck.Target) mikrotikcheck.Result {
			target = received
			return mikrotikcheck.Result{Protocol: received.Protocol, Reachable: true}
		},
	}

	body := `{"connectionType":"api","mikrotikUsername":"operator","mikrotikPassword":"override","mikrotikPort":8729,"mikrotikUseTls":true}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/3/test-connection", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandlerWithCheckers(store, &stubChecker{}, checker).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if target.Protocol != "api" || target.Port != 8729 || target.UseTLS != tls {
		t.Fatalf("unexpected api target: %+v", target)
	}
	if target.Username != "operator" || target.Password != "override" {
		t.Fatalf("unexpected override credentials: %+v", target)
	}
}

func TestTestConnectionMikrotikFallsBackToStoredPassword(t *testing.T) {
	var target mikrotikcheck.Target
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{
				ID:               id,
				ConnectionType:   device.ConnectionAPI,
				IPAddress:        "10.10.10.1",
				MikrotikUsername: "admin",
				MikrotikPassword: "stored",
				MikrotikPort:     8728,
			}, nil
		},
	}
	checker := &stubMikrotikChecker{
		testFn: func(received mikrotikcheck.Target) mikrotikcheck.Result {
			target = received
			return mikrotikcheck.Result{Protocol: received.Protocol, Reachable: true}
		},
	}

	body := `{"mikrotikPassword":""}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/devices/3/test-connection", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandlerWithCheckers(store, &stubChecker{}, checker).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if target.Password != "stored" {
		t.Fatalf("expected stored password fallback, got %q", target.Password)
	}
}

func TestUpdateDeviceKeepsStoredMikrotikPassword(t *testing.T) {
	var updated device.Input
	store := &stubStore{
		getFn: func(id int64) (device.Device, error) {
			return device.Device{
				ID:               id,
				ConnectionType:   device.ConnectionAPI,
				IPAddress:        "10.10.10.1",
				MikrotikUsername: "admin",
				MikrotikPassword: "stored",
				MikrotikPort:     8728,
				SNMPVersion:      device.SNMPv2c,
				SNMPPort:         161,
			}, nil
		},
		updateFn: func(id int64, input device.Input) (device.Device, error) {
			updated = input
			return device.Device{ID: id}, nil
		},
	}

	body := `{"name":"RB-Core-01","deviceType":"router","connectionType":"api","ipAddress":"10.10.10.1","mikrotikUsername":"admin","mikrotikPassword":"","mikrotikPort":8728}`
	request := httptest.NewRequest(http.MethodPut, "/api/v1/devices/3", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	newTestHandler(store).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if updated.MikrotikPassword != "stored" {
		t.Fatalf("expected stored password to be kept, got %q", updated.MikrotikPassword)
	}
}
