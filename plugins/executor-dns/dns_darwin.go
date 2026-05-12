//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// detectDefaultInterface detects the default network interface on macOS
func detectDefaultInterface() (string, error) {
	cmd := exec.Command("route", "-n", "get", "default")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to run route command: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "interface:") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				return parts[len(parts)-1], nil
			}
		}
	}

	return "", fmt.Errorf("could not find interface in route output")
}

// getServiceName maps a network device name to its macOS service name
func getServiceName(deviceName string) (string, error) {
	cmd := exec.Command("networksetup", "-listallhardwareports")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to run networksetup: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for i, line := range lines {
		if strings.Contains(line, "Device: "+deviceName) && i > 0 {
			// The service name is on the previous line
			prevLine := lines[i-1]
			if strings.HasPrefix(prevLine, "Hardware Port:") {
				parts := strings.SplitN(prevLine, ":", 2)
				if len(parts) == 2 {
					return strings.TrimSpace(parts[1]), nil
				}
			}
		}
	}

	return "", fmt.Errorf("could not find service name for device %s", deviceName)
}

// getCurrentDNS retrieves the current DNS servers on macOS
func getCurrentDNS(iface string) ([]string, error) {
	serviceName, err := getServiceName(iface)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("networksetup", "-getdnsservers", serviceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get DNS servers: %w", err)
	}

	outputStr := strings.TrimSpace(string(output))
	if outputStr == "" {
		return []string{}, nil
	}

	// Split output by lines and filter empty lines
	var dnsServers []string
	for _, line := range strings.Split(outputStr, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "There aren't any DNS Servers") {
			dnsServers = append(dnsServers, trimmed)
		}
	}

	return dnsServers, nil
}

// setDNS sets the DNS server on macOS
func setDNS(iface, dnsServer string) error {
	serviceName, err := getServiceName(iface)
	if err != nil {
		return err
	}

	cmd := exec.Command("networksetup", "-setdnsservers", serviceName, dnsServer)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to set DNS server: %w", err)
	}

	return nil
}
