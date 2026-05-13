package router

import (
	"context"
	"net"
	"strings"
	"time"
)

const (
	ssdpAddr    = "239.255.255.250:1900"
	ssdpSearch  = "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: ssdp:all\r\n\r\n"
	mdnsAddr    = "224.0.0.251:5353"
)

func DiscoverSSDP(ctx context.Context, timeout time.Duration) []DiscoveredDevice {
	if timeout == 0 {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addr, err := net.ResolveUDPAddr("udp4", ssdpAddr)
	if err != nil {
		return nil
	}
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil
	}
	defer conn.Close()

	if _, err := conn.WriteToUDP([]byte(ssdpSearch), addr); err != nil {
		return nil
	}

	seen := map[string]bool{}
	var devices []DiscoveredDevice
	buf := make([]byte, 4096)

	for {
		select {
		case <-ctx.Done():
			return devices
		default:
		}

		conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, raddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				if ctx.Err() != nil {
					return devices
				}
				continue
			}
			return devices
		}

		ip := raddr.IP.String()
		if seen[ip] {
			continue
		}
		seen[ip] = true

		resp := string(buf[:n])
		dev := parseSSDP(ip, resp)
		if dev != nil {
			devices = append(devices, *dev)
		}
	}
}

func parseSSDP(ip string, resp string) *DiscoveredDevice {
	dev := &DiscoveredDevice{
		IP:     ip,
		Source: "ssdp",
		Type:   "device",
	}

	lower := strings.ToLower(resp)
	for _, line := range strings.Split(resp, "\r\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(strings.ToLower(parts[0]))
		val := strings.TrimSpace(parts[1])
		switch key {
		case "server":
			dev.Model = val
		case "usn":
			if i := strings.Index(val, "::"); i > 0 {
				dev.MAC = val[:i]
			}
		}
	}

	switch {
	case strings.Contains(lower, "igd") || strings.Contains(lower, "wanipconnection") || strings.Contains(lower, "wancommoninterfaceconfig"):
		dev.Type = "router"
	case strings.Contains(lower, "mediarenderer") || strings.Contains(lower, "mediaserver"):
		dev.Type = "media"
	case strings.Contains(lower, "printer"):
		dev.Type = "printer"
	case strings.Contains(lower, "nas") || strings.Contains(lower, "synology") || strings.Contains(lower, "qnap"):
		dev.Type = "nas"
	case strings.Contains(lower, "camera") || strings.Contains(lower, "ipcam"):
		dev.Type = "camera"
	}

	if n := extractServerName(lower); n != "" {
		dev.Hostname = n
	}

	return dev
}

func extractServerName(lower string) string {
	for _, line := range strings.Split(lower, "\r\n") {
		if strings.HasPrefix(line, "server:") {
			val := strings.TrimSpace(strings.TrimPrefix(line, "server:"))
			parts := strings.Fields(val)
			if len(parts) > 0 {
				return parts[0]
			}
		}
	}
	return ""
}
