package router

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

type TrafficStats struct {
	Interface string `json:"interface"`
	RxBytes   uint64 `json:"rx_bytes"`
	TxBytes   uint64 `json:"tx_bytes"`
}

func GetTrafficStats() *TrafficStats {
	_, iface := getLocalNetInfo()
	if iface == nil {
		return nil
	}

	if runtime.GOOS == "darwin" {
		return parseDarwinTraffic(iface.Name)
	}
	return parseLinuxTraffic(iface.Name)
}

func parseDarwinTraffic(ifName string) *TrafficStats {
	out, err := exec.Command("netstat", "-ib").Output()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 11 {
			continue
		}
		if fields[0] == ifName && strings.HasPrefix(fields[2], "<Link#") {
			rx, _ := strconv.ParseUint(fields[6], 10, 64)
			tx, _ := strconv.ParseUint(fields[9], 10, 64)
			return &TrafficStats{Interface: ifName, RxBytes: rx, TxBytes: tx}
		}
	}
	return nil
}

func parseLinuxTraffic(ifName string) *TrafficStats {
	out, err := exec.Command("cat", "/proc/net/dev").Output()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		if strings.TrimSpace(parts[0]) != ifName {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 10 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		return &TrafficStats{Interface: ifName, RxBytes: rx, TxBytes: tx}
	}
	return nil
}
