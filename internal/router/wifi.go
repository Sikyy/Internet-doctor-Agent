package router

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

func ScanWiFi(ctx context.Context) ([]WiFiNetwork, error) {
	if runtime.GOOS == "darwin" {
		return scanWiFiDarwin(ctx)
	}
	return scanWiFiLinux(ctx)
}

const wifiScanSwift = `import CoreWLAN
guard let iface = CWWiFiClient.shared().interface() else { exit(1) }
guard let networks = try? iface.scanForNetworks(withSSID: nil) else { exit(1) }
for n in networks {
    let ssid = n.ssid ?? ""
    let bssid = n.bssid ?? ""
    let rssi = n.rssiValue
    let ch = n.wlanChannel?.channelNumber ?? 0
    print("\(ssid)\t\(bssid)\t\(rssi)\t\(ch)")
}
`

func scanWiFiDarwin(ctx context.Context) ([]WiFiNetwork, error) {
	tmp, err := os.CreateTemp("", "wifi_scan_*.swift")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	tmp.WriteString(wifiScanSwift)
	tmp.Close()

	out, err := exec.CommandContext(ctx, "swift", tmp.Name()).Output()
	if err != nil {
		return nil, err
	}

	var networks []WiFiNetwork
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 4)
		if len(parts) < 4 {
			continue
		}
		rssi, _ := strconv.Atoi(parts[2])
		channel, _ := strconv.Atoi(parts[3])
		networks = append(networks, WiFiNetwork{
			SSID:    parts[0],
			BSSID:   parts[1],
			Channel: channel,
			Band:    channelToBand(channel),
			Signal:  rssi,
		})
	}
	return networks, nil
}

func scanWiFiLinux(ctx context.Context) ([]WiFiNetwork, error) {
	out, err := exec.CommandContext(ctx, "nmcli", "-t", "-f",
		"SSID,BSSID,SIGNAL,CHAN,SECURITY", "dev", "wifi", "list", "--rescan", "yes").Output()
	if err != nil {
		return nil, err
	}

	var networks []WiFiNetwork
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, ":", 5)
		if len(fields) < 5 {
			continue
		}
		signal, _ := strconv.Atoi(strings.TrimSpace(fields[2]))
		channel, _ := strconv.Atoi(strings.TrimSpace(fields[3]))
		band := channelToBand(channel)

		networks = append(networks, WiFiNetwork{
			SSID:     fields[0],
			BSSID:    strings.ToLower(strings.TrimSpace(fields[1])),
			Channel:  channel,
			Band:     band,
			Signal:   signal,
			Security: fields[4],
		})
	}
	return networks, nil
}

func channelToBand(ch int) string {
	if ch >= 1 && ch <= 14 {
		return "2.4GHz"
	}
	if ch >= 32 && ch <= 177 {
		return "5GHz"
	}
	if ch > 200 {
		return "6GHz"
	}
	return "unknown"
}

func ssidStem(ssid string) string {
	lower := strings.ToLower(ssid)
	suffixes := []string{
		"_5ghz", "_2.4ghz", "-5ghz", "-2.4ghz",
		"_5g", "_2.4g", "-5g", "-2.4g",
		" 5ghz", " 2.4ghz", " 5g", " 2.4g",
	}
	for _, s := range suffixes {
		if strings.HasSuffix(lower, s) {
			return ssid[:len(ssid)-len(s)]
		}
	}
	return ssid
}

func GroupWiFiByDevice(networks []WiFiNetwork) []WiFiGroup {
	hasBSSID := false
	for _, n := range networks {
		if n.BSSID != "" {
			hasBSSID = true
			break
		}
	}
	if hasBSSID {
		return groupByBSSID(networks)
	}
	return groupBySSIDStem(networks)
}

func groupByBSSID(networks []WiFiNetwork) []WiFiGroup {
	groups := map[string]*WiFiGroup{}
	for _, n := range networks {
		parts := strings.SplitN(n.BSSID, ":", 6)
		if len(parts) < 4 {
			continue
		}
		prefix := strings.Join(parts[:4], ":")
		g, ok := groups[prefix]
		if !ok {
			vendor := lookupVendor(n.BSSID)
			g = &WiFiGroup{
				BSSIDPrefix: prefix,
				Vendor:      vendor,
			}
			groups[prefix] = g
		}
		g.Networks = append(g.Networks, n)
	}
	return sortGroups(groups)
}

func groupBySSIDStem(networks []WiFiNetwork) []WiFiGroup {
	groups := map[string]*WiFiGroup{}
	for _, n := range networks {
		stem := ssidStem(n.SSID)
		g, ok := groups[stem]
		if !ok {
			g = &WiFiGroup{
				SSIDStem: stem,
			}
			groups[stem] = g
		}
		g.Networks = append(g.Networks, n)
	}
	return sortGroups(groups)
}

func sortGroups(groups map[string]*WiFiGroup) []WiFiGroup {
	var result []WiFiGroup
	for _, g := range groups {
		sort.Slice(g.Networks, func(i, j int) bool {
			return g.Networks[i].Signal > g.Networks[j].Signal
		})
		result = append(result, *g)
	}
	sort.Slice(result, func(i, j int) bool {
		bestI, bestJ := -999, -999
		if len(result[i].Networks) > 0 {
			bestI = result[i].Networks[0].Signal
		}
		if len(result[j].Networks) > 0 {
			bestJ = result[j].Networks[0].Signal
		}
		return bestI > bestJ
	})
	return result
}
