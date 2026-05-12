//go:build linux

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// detectDefaultInterface detects the default network interface on Linux
func detectDefaultInterface() (string, error) {
	cmd := exec.Command("ip", "route", "show", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to run ip route command: %w", err)
	}

	line := strings.TrimSpace(string(output))
	parts := strings.Fields(line)
	for i, part := range parts {
		if part == "dev" && i+1 < len(parts) {
			return parts[i+1], nil
		}
	}

	return "", fmt.Errorf("could not find interface in ip route output")
}

// getCurrentDNS retrieves the current DNS servers on Linux
func getCurrentDNS(iface string) ([]string, error) {
	// Try systemd-resolved first
	cmd := exec.Command("resolvectl", "dns", iface)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return parseDNSOutput(string(output))
	}

	// Fallback to /etc/resolv.conf
	return parseDNSFromResolvConf()
}

// parseDNSOutput parses the output from resolvectl
func parseDNSOutput(output string) ([]string, error) {
	var dnsServers []string
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "DNS Servers:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				dnsStr := strings.TrimSpace(parts[1])
				if dnsStr != "" {
					for _, dns := range strings.Fields(dnsStr) {
						dnsServers = append(dnsServers, dns)
					}
				}
			}
		}
	}
	return dnsServers, nil
}

// parseDNSFromResolvConf parses /etc/resolv.conf for DNS servers
func parseDNSFromResolvConf() ([]string, error) {
	file, err := os.Open("/etc/resolv.conf")
	if err != nil {
		return nil, fmt.Errorf("failed to open /etc/resolv.conf: %w", err)
	}
	defer file.Close()

	var dnsServers []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "nameserver") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				dnsServers = append(dnsServers, parts[1])
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading /etc/resolv.conf: %w", err)
	}

	return dnsServers, nil
}

// setDNS sets the DNS server on Linux
func setDNS(iface, dnsServer string) error {
	// Try systemd-resolved first
	cmd := exec.Command("resolvectl", "dns", iface, dnsServer)
	if err := cmd.Run(); err == nil {
		return nil
	}

	// Fallback to modifying /etc/resolv.conf
	return setDNSViaResolvConf(dnsServer)
}

// setDNSViaResolvConf updates /etc/resolv.conf with the new DNS server
func setDNSViaResolvConf(dnsServer string) error {
	// Read existing file
	data, err := os.ReadFile("/etc/resolv.conf")
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to read /etc/resolv.conf: %w", err)
	}

	// Reconstruct file with new DNS server
	var lines []string
	if err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(data)))
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(strings.TrimSpace(line), "nameserver") {
				lines = append(lines, line)
			}
		}
	}

	// Add new nameserver
	lines = append(lines, fmt.Sprintf("nameserver %s", dnsServer))
	content := strings.Join(lines, "\n")

	// Write file
	if err := os.WriteFile("/etc/resolv.conf", []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write /etc/resolv.conf: %w", err)
	}

	return nil
}
