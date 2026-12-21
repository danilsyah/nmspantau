package device

import (
	"errors"
	"testing"
)

func validInput() Input {
	return Input{
		Name:           "RB-Core-01",
		DeviceType:     TypeRouter,
		ConnectionType: ConnectionSNMP,
		IPAddress:      "10.10.10.1",
		SNMPCommunity:  "public",
		SNMPVersion:    SNMPv2c,
		SNMPPort:       161,
	}
}

func TestInputNormalize(t *testing.T) {
	input := Input{
		Name:          "  RB-Core-01 ",
		IPAddress:     " 10.10.10.1 ",
		SNMPCommunity: " public ",
	}

	input.Normalize()

	if input.Name != "RB-Core-01" {
		t.Fatalf("expected trimmed name, got %q", input.Name)
	}
	if input.IPAddress != "10.10.10.1" {
		t.Fatalf("expected trimmed ip, got %q", input.IPAddress)
	}
	if input.SNMPCommunity != "public" {
		t.Fatalf("expected trimmed community, got %q", input.SNMPCommunity)
	}
	if input.DeviceType != TypeRouter {
		t.Fatalf("expected default type router, got %q", input.DeviceType)
	}
	if input.ConnectionType != ConnectionSNMP {
		t.Fatalf("expected default connection type snmp, got %q", input.ConnectionType)
	}
	if input.SNMPVersion != SNMPv2c {
		t.Fatalf("expected default version v2c, got %q", input.SNMPVersion)
	}
	if input.SNMPPort != 161 {
		t.Fatalf("expected default port 161, got %d", input.SNMPPort)
	}
}

func TestInputNormalizeMikrotikPorts(t *testing.T) {
	tests := []struct {
		name           string
		connectionType ConnectionType
		useTLS         bool
		want           int
	}{
		{name: "api", connectionType: ConnectionAPI, want: 8728},
		{name: "api ssl", connectionType: ConnectionAPI, useTLS: true, want: 8729},
		{name: "http", connectionType: ConnectionHTTP, want: 80},
		{name: "https", connectionType: ConnectionHTTP, useTLS: true, want: 443},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := Input{ConnectionType: test.connectionType, MikrotikUseTLS: test.useTLS}
			input.Normalize()

			if input.MikrotikPort != test.want {
				t.Fatalf("expected mikrotik port %d, got %d", test.want, input.MikrotikPort)
			}
		})
	}
}

func TestInputValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Input)
		wantErr string
	}{
		{
			name:   "valid input",
			mutate: func(*Input) {},
		},
		{
			name: "valid api input without snmp community",
			mutate: func(in *Input) {
				in.ConnectionType = ConnectionAPI
				in.MikrotikUsername = "admin"
				in.MikrotikPassword = "secret"
				in.MikrotikPort = 8728
				in.SNMPCommunity = ""
			},
		},
		{
			name:    "name too short",
			mutate:  func(in *Input) { in.Name = "A" },
			wantErr: "name",
		},
		{
			name:    "invalid ip address",
			mutate:  func(in *Input) { in.IPAddress = "999.10.10.1" },
			wantErr: "ipAddress",
		},
		{
			name:    "unknown device type",
			mutate:  func(in *Input) { in.DeviceType = "firewall" },
			wantErr: "deviceType",
		},
		{
			name:    "invalid snmp version",
			mutate:  func(in *Input) { in.SNMPVersion = "v1" },
			wantErr: "snmpVersion",
		},
		{
			name:    "invalid snmp port",
			mutate:  func(in *Input) { in.SNMPPort = 70000 },
			wantErr: "snmpPort",
		},
		{
			name:    "empty community",
			mutate:  func(in *Input) { in.SNMPCommunity = "" },
			wantErr: "snmpCommunity",
		},
		{
			name: "api without username",
			mutate: func(in *Input) {
				in.ConnectionType = ConnectionAPI
				in.MikrotikPassword = "secret"
				in.MikrotikPort = 8728
			},
			wantErr: "mikrotikUsername",
		},
		{
			name: "http without password",
			mutate: func(in *Input) {
				in.ConnectionType = ConnectionHTTP
				in.MikrotikUsername = "admin"
				in.MikrotikPort = 80
			},
			wantErr: "mikrotikPassword",
		},
		{
			name: "invalid connection type",
			mutate: func(in *Input) {
				in.ConnectionType = "ssh"
			},
			wantErr: "connectionType",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validInput()
			test.mutate(&input)

			err := input.Validate()
			if test.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				return
			}

			var validationErr *ValidationError
			if !errors.As(err, &validationErr) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if _, ok := validationErr.Fields[test.wantErr]; !ok {
				t.Fatalf("expected field %q in %v", test.wantErr, validationErr.Fields)
			}
		})
	}
}

func TestMultiUplinkNormalizeAndValidate(t *testing.T) {
	in := Input{
		Name:            "RO-X86",
		DeviceType:      TypeRouter,
		ConnectionType:  ConnectionSNMP,
		IPAddress:       "10.0.0.1",
		SNMPCommunity:   "public",
		UplinkInterface: " vlan2345-PMY , ether3 ; VLAN2345-PMY , ether1-isp ",
	}
	in.Normalize()

	if in.UplinkInterface != "vlan2345-PMY,ether3,ether1-isp" {
		t.Fatalf("unexpected joined uplinks: %q", in.UplinkInterface)
	}
	if len(in.UplinkInterfaces) != 3 {
		t.Fatalf("expected 3 deduplicated uplinks, got %v", in.UplinkInterfaces)
	}
	if err := in.Validate(); err != nil {
		t.Fatalf("expected valid multi-uplink input, got %v", err)
	}

	// Exceeding max 10 uplinks should fail validation
	in.UplinkInterfaces = []string{"e1", "e2", "e3", "e4", "e5", "e6", "e7", "e8", "e9", "e10", "e11"}
	in.Normalize()
	if err := in.Validate(); err == nil {
		t.Fatal("expected validation error for > 10 uplinks")
	}
}
