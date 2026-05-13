package router

import (
	"context"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func TraceToPublic(ctx context.Context) *TraceResult {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "traceroute", "-n", "-m", "6", "-w", "2", "1.1.1.1")
	} else {
		cmd = exec.CommandContext(ctx, "traceroute", "-n", "-m", "6", "-w", "2", "1.1.1.1")
	}

	out, _ := cmd.Output()

	result := &TraceResult{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "traceroute") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		hopNum, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}

		ip := ""
		rtt := ""
		for i := 1; i < len(fields); i++ {
			f := fields[i]
			if f == "*" {
				continue
			}
			if net.ParseIP(f) != nil {
				ip = f
				if i+1 < len(fields) && strings.HasSuffix(fields[i+1], "ms") {
					rtt = fields[i+1]
				}
				break
			}
		}

		if ip == "" {
			continue
		}

		hop := TraceHop{
			Hop:     hopNum,
			IP:      ip,
			RTT:     rtt,
			IsLocal: isPrivateIP(ip),
		}
		result.Hops = append(result.Hops, hop)
	}

	result.HopCount = len(result.Hops)

	// Double NAT: private IP at hop 2+ means there's another NAT layer
	for _, h := range result.Hops {
		if h.Hop >= 2 && h.IsLocal {
			result.DoubleNAT = true
			break
		}
	}

	return result
}

func isPrivateIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	privateRanges := []struct {
		network string
		mask    int
	}{
		{"10.0.0.0", 8},
		{"172.16.0.0", 12},
		{"192.168.0.0", 16},
		{"100.64.0.0", 10}, // CGNAT
	}
	for _, r := range privateRanges {
		_, cidr, _ := net.ParseCIDR(r.network + "/" + strconv.Itoa(r.mask))
		if cidr != nil && cidr.Contains(ip) {
			return true
		}
	}
	return false
}
