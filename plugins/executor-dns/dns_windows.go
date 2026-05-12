//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// detectDefaultInterface detects the default network interface on Windows
func detectDefaultInterface() (string, error) {
	cmd := exec.Command("netsh", "interface", "ip", "show", "config")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to run netsh command: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Configuration for interface") {
			// Extract interface name from quoted string
			start := strings.Index(line, "\"")
			end := strings.LastIndex(line, "\"")
			if start != -1 && end != -1 && start < end {
				return line[start+1 : end], nil
			}
		}
	}

	return "", fmt.Errorf("could not find interface in netsh output")
}

// getCurrentDNS retrieves the current DNS servers on Windows
func getCurrentDNS(iface string) ([]string, error) {
	cmd := exec.Command("netsh", "interface", "ip", "show", "dns", iface)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get DNS servers: %w", err)
	}

	var dnsServers []string
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Look for static IP addresses in output
		if strings.HasPrefix(line, "Statically Configured DNS Servers:") ||
			strings.HasPrefix(line, "DHCP-configured DNS Servers:") {
			// Next lines contain the IP addresses
			continue
		}
		// IP address patterns (IPv4 or IPv6)
		if isIPAddress(line) {
			dnsServers = append(dnsServers, line)
		}
	}

	return dnsServers, nil
}

// isIPAddress checks if a string is a valid IP address
func isIPAddress(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) == 4 {
		// IPv4
		for _, part := range parts {
			if part == "" {
				return false
			}
		}
		return true
	}
	// Simple IPv6 check
	return strings.Contains(s, ":") && len(s) > 2
}

// setDNS sets the DNS server on Windows
func setDNS(iface, dnsServer string) error {
	cmd := exec.Command("netsh", "interface", "ip", "set", "dns", iface, "static", dnsServer)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to set DNS server: %w", err)
	}

	return nil
}
