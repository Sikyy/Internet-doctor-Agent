package router

import "testing"

func TestLookupVendor(t *testing.T) {
	tests := []struct {
		mac    string
		vendor string
	}{
		{"3c:22:fb:aa:bb:cc", "Apple"},
		{"3C:22:FB:AA:BB:CC", "Apple"}, // uppercase
		{"b0:be:76:11:22:33", "TP-Link"},
		{"00:11:32:ab:cd:ef", "Synology"},
		{"9c:a9:c5:00:11:22", "iRobot"},
		{"78:28:ca:de:ad:00", "Sonos"},
		{"ff:ff:ff:ff:ff:ff", ""},
		{"aa:bb:cc:dd:ee:ff", ""},
		{"invalid", ""},
	}
	for _, tt := range tests {
		got := lookupVendor(tt.mac)
		if got != tt.vendor {
			t.Errorf("lookupVendor(%q) = %q, want %q", tt.mac, got, tt.vendor)
		}
	}
}

func TestInferDeviceType(t *testing.T) {
	tests := []struct {
		vendor   string
		hostname string
		devType  string
	}{
		// Vendor-only inference
		{"Synology", "", "nas"},
		{"QNAP", "", "nas"},
		{"iRobot", "", "vacuum"},
		{"Roborock", "", "vacuum"},
		{"Sonos", "", "speaker"},
		{"Philips Hue", "", "smart_light"},
		{"TP-Link", "", "router"},
		{"Ring", "", "camera"},
		{"Nintendo", "", "game_console"},
		{"Brother", "", "printer"},
		{"Raspberry Pi", "", "sbc"},
		{"VMware", "", "vm"},
		{"FiberHome", "", "modem"},

		// Hostname-only inference
		{"", "Johns-iPhone", "phone"},
		{"", "GALAXY-S23", "phone"},
		{"", "MacBook-Pro", "laptop"},
		{"", "DESKTOP-ABC123", "desktop"},
		{"", "HP-LaserJet", "printer"},
		{"", "DiskStation", "nas"},
		{"", "living-room-tv", "tv"},
		{"", "echo-dot-abc", "smart_home"},
		{"", "nintendo-switch", "game_console"},
		{"", "front-door-camera", "camera"},
		{"", "roomba-kitchen", "vacuum"},
		{"", "sonos-bedroom", "speaker"},

		// Vendor + hostname combined
		{"Apple", "macbook-pro.local", "laptop"},
		{"Apple", "some-device", "phone"}, // Apple default
		{"Samsung", "", "phone"},          // Samsung default
		{"Dell", "", "pc"},

		// Unknown
		{"", "", ""},
		{"UnknownBrand", "", ""},
		{"", "mysterious-device", ""},
	}
	for _, tt := range tests {
		got := inferDeviceType(tt.vendor, tt.hostname)
		if got != tt.devType {
			t.Errorf("inferDeviceType(%q, %q) = %q, want %q", tt.vendor, tt.hostname, got, tt.devType)
		}
	}
}

func TestParseDarwinARP(t *testing.T) {
	tests := []struct {
		line string
		ip   string
		mac  string
	}{
		{
			"router (192.168.1.1) at aa:bb:cc:dd:ee:ff on en0 ifscope [ethernet]",
			"192.168.1.1", "aa:bb:cc:dd:ee:ff",
		},
		{
			"? (192.168.1.100) at 11:22:33:44:55:66 on en0 ifscope [ethernet]",
			"192.168.1.100", "11:22:33:44:55:66",
		},
	}
	for _, tt := range tests {
		d := parseDarwinARP(tt.line)
		if d == nil {
			t.Fatalf("parseDarwinARP(%q) returned nil", tt.line)
		}
		if d.IP != tt.ip {
			t.Errorf("IP = %q, want %q", d.IP, tt.ip)
		}
		if d.MAC != tt.mac {
			t.Errorf("MAC = %q, want %q", d.MAC, tt.mac)
		}
	}

	// Should return nil for these
	nilCases := []string{
		"? (192.168.1.1) at (incomplete) on en0",
		"? (224.0.0.1) at aa:bb:cc:dd:ee:ff on en0",
		"? (192.168.1.255) at ff:ff:ff:ff:ff:ff on en0",
	}
	for _, line := range nilCases {
		if d := parseDarwinARP(line); d != nil {
			t.Errorf("parseDarwinARP(%q) = %+v, want nil", line, d)
		}
	}
}

func TestParseLinuxARP(t *testing.T) {
	tests := []struct {
		line string
		ip   string
		mac  string
	}{
		{
			"192.168.1.1 dev eth0 lladdr aa:bb:cc:dd:ee:ff REACHABLE",
			"192.168.1.1", "aa:bb:cc:dd:ee:ff",
		},
	}
	for _, tt := range tests {
		d := parseLinuxARP(tt.line)
		if d == nil {
			t.Fatalf("parseLinuxARP(%q) returned nil", tt.line)
		}
		if d.IP != tt.ip {
			t.Errorf("IP = %q, want %q", d.IP, tt.ip)
		}
		if d.MAC != tt.mac {
			t.Errorf("MAC = %q, want %q", d.MAC, tt.mac)
		}
	}

	// Should return nil
	nilCases := []string{
		"192.168.1.5 dev eth0 FAILED",
		"224.0.0.1 dev eth0 lladdr aa:bb:cc:dd:ee:ff REACHABLE",
	}
	for _, line := range nilCases {
		if d := parseLinuxARP(line); d != nil {
			t.Errorf("parseLinuxARP(%q) = %+v, want nil", line, d)
		}
	}
}
