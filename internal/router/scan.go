package router

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

type LANDevice struct {
	MAC      string `json:"mac"`
	IP       string `json:"ip"`
	Hostname string `json:"hostname"`
	Vendor   string `json:"vendor,omitempty"`
	IsLocal  bool   `json:"is_local"`
	ConnType string `json:"conn_type"`
}

func ScanLAN(ctx context.Context, excludeIPs ...string) []LANDevice {
	exclude := make(map[string]bool, len(excludeIPs))
	for _, ip := range excludeIPs {
		exclude[ip] = true
	}

	var devices []LANDevice

	hostname, _ := os.Hostname()
	localIP, localIface := getLocalNetInfo()
	if localIP != "" && !exclude[localIP] {
		connType := "ethernet"
		mac := ""
		if localIface != nil {
			mac = localIface.HardwareAddr.String()
			if isWiFiInterface(localIface.Name) {
				connType = "wifi"
			}
		}
		devices = append(devices, LANDevice{
			MAC:      mac,
			IP:       localIP,
			Hostname: hostname,
			IsLocal:  true,
			ConnType: connType,
		})
	}

	subnet := ""
	if localIP != "" {
		if idx := strings.LastIndex(localIP, "."); idx > 0 {
			subnet = localIP[:idx]
		}
	}
	if subnet != "" {
		pingSweep(ctx, subnet)
	}

	arpDevices := parseARP(ctx)
	for i := range arpDevices {
		d := &arpDevices[i]
		if exclude[d.IP] || d.IP == localIP {
			continue
		}
		if d.Hostname == "" {
			d.Hostname = resolveHostname(ctx, d.IP)
		}
		if d.MAC != "" {
			d.Vendor = lookupVendor(d.MAC)
		}
		devices = append(devices, *d)
	}

	return devices
}

func pingSweep(ctx context.Context, subnet string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	sem := make(chan struct{}, 50)

	for i := 1; i <= 254; i++ {
		ip := fmt.Sprintf("%s.%d", subnet, i)
		wg.Add(1)
		sem <- struct{}{}
		go func(addr string) {
			defer wg.Done()
			defer func() { <-sem }()

			var cmd *exec.Cmd
			if runtime.GOOS == "darwin" {
				cmd = exec.CommandContext(ctx, "ping", "-c", "1", "-W", "1", addr)
			} else {
				cmd = exec.CommandContext(ctx, "ping", "-c", "1", "-W", "1", addr)
			}
			cmd.Run()
		}(ip)
	}
	wg.Wait()
}

func getLocalNetInfo() (string, *net.Interface) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", nil
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
				return ipNet.IP.String(), &iface
			}
		}
	}
	return "", nil
}

func isWiFiInterface(name string) bool {
	if runtime.GOOS == "linux" {
		return strings.HasPrefix(name, "wl")
	}
	out, err := exec.Command("networksetup", "-listallhardwareports").Output()
	if err != nil {
		return name == "en0"
	}
	lines := strings.Split(string(out), "\n")
	for i, line := range lines {
		if strings.Contains(line, "Wi-Fi") || strings.Contains(line, "AirPort") {
			for j := i + 1; j < len(lines) && j <= i+3; j++ {
				if strings.Contains(lines[j], "Device: "+name) {
					return true
				}
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "Hardware Port:") {
					break
				}
			}
		}
	}
	return false
}

func parseARP(ctx context.Context) []LANDevice {
	var out []byte
	var err error

	if runtime.GOOS == "darwin" {
		out, err = exec.CommandContext(ctx, "arp", "-a").Output()
	} else {
		out, err = exec.CommandContext(ctx, "ip", "neigh").Output()
	}
	if err != nil {
		return nil
	}

	var devices []LANDevice
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var d *LANDevice
		if runtime.GOOS == "darwin" {
			d = parseDarwinARP(line)
		} else {
			d = parseLinuxARP(line)
		}
		if d != nil {
			devices = append(devices, *d)
		}
	}
	return devices
}

func parseDarwinARP(line string) *LANDevice {
	if strings.Contains(line, "(incomplete)") || strings.Contains(line, "permanent") {
		return nil
	}

	start := strings.Index(line, "(")
	end := strings.Index(line, ")")
	if start < 0 || end < 0 || end <= start {
		return nil
	}
	ip := line[start+1 : end]

	if strings.HasPrefix(ip, "224.") || strings.HasPrefix(ip, "239.") || strings.HasPrefix(ip, "255.") || strings.HasSuffix(ip, ".255") {
		return nil
	}

	hostname := ""
	if start > 0 {
		h := strings.TrimSpace(line[:start])
		if h != "?" {
			hostname = h
		}
	}

	mac := ""
	rest := line[end:]
	if atIdx := strings.Index(rest, " at "); atIdx >= 0 {
		fields := strings.Fields(rest[atIdx+4:])
		if len(fields) > 0 && strings.Contains(fields[0], ":") {
			mac = fields[0]
		}
	}
	if mac == "" || mac == "ff:ff:ff:ff:ff:ff" {
		return nil
	}

	return &LANDevice{MAC: mac, IP: ip, Hostname: hostname}
}

func resolveHostname(ctx context.Context, ip string) string {
	ctx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()

	resolver := &net.Resolver{}
	names, err := resolver.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	name := strings.TrimSuffix(names[0], ".")
	if name == ip {
		return ""
	}
	return name
}

var ouiTable = map[string]string{
	"00:50:56": "VMware",
	"00:0c:29": "VMware",
	"00:1c:42": "Parallels",
	"08:00:27": "VirtualBox",

	"3c:22:fb": "Apple", "a4:83:e7": "Apple", "f0:18:98": "Apple",
	"ac:de:48": "Apple", "88:66:a5": "Apple", "f8:ff:c2": "Apple",
	"14:7d:da": "Apple", "a8:51:ab": "Apple", "28:6b:35": "Apple",
	"d0:81:7a": "Apple", "78:7b:8a": "Apple", "dc:a4:ca": "Apple",
	"a0:78:17": "Apple", "bc:d0:74": "Apple", "c8:89:f3": "Apple",

	"18:31:bf": "ASUSTek", "2c:fd:a1": "ASUSTek", "04:d9:f5": "ASUSTek",
	"ac:9e:17": "ASUSTek", "1c:87:2c": "ASUSTek",

	"b0:be:76": "TP-Link", "54:c8:0f": "TP-Link", "14:eb:b6": "TP-Link",
	"50:c7:bf": "TP-Link", "98:da:c4": "TP-Link", "c0:06:c3": "TP-Link",
	"f4:f2:6d": "TP-Link", "30:b5:c2": "TP-Link", "60:32:b1": "TP-Link",

	"d4:da:21": "Xiaomi", "64:b4:73": "Xiaomi", "28:6c:07": "Xiaomi",
	"7c:1c:68": "Xiaomi", "78:11:dc": "Xiaomi", "9c:9d:7e": "Xiaomi",
	"58:44:98": "Xiaomi", "50:64:2b": "Xiaomi", "a4:77:33": "Xiaomi",
	"84:9f:b5": "Xiaomi", "04:cf:8c": "Xiaomi",

	"50:6b:4b": "Netgear", "c4:04:15": "Netgear", "b0:b9:8a": "Netgear",
	"a4:2b:b0": "Netgear",

	"00:11:32": "Synology", "00:11:33": "Synology",

	"24:5e:be": "QNAP", "00:08:9b": "QNAP",

	"fc:34:97": "Samsung", "a8:7c:01": "Samsung", "c0:97:27": "Samsung",
	"54:40:ad": "Samsung", "8c:77:12": "Samsung", "f8:04:2e": "Samsung",

	"10:68:3f": "Huawei", "00:e0:fc": "Huawei", "48:8e:ef": "Huawei",
	"7c:b5:9b": "Huawei", "e4:68:a3": "Huawei", "70:8c:b6": "Huawei",
	"20:a6:cd": "Huawei", "88:66:39": "Huawei", "34:29:12": "Huawei",
	"c8:d1:5e": "Huawei", "00:18:82": "Huawei", "40:4d:8e": "Huawei",

	"c8:3d:d4": "CyberTAN", "cc:40:d0": "NETMORE",
	"00:18:dd": "Silicondust", "00:1d:c9": "GainSpan",

	"dc:a6:32": "Raspberry Pi", "b8:27:eb": "Raspberry Pi",
	"e4:5f:01": "Raspberry Pi",

	"00:17:88": "Philips Hue", "ec:b5:fa": "Philips Hue",

	"b4:e6:2d": "Google", "f4:f5:d8": "Google", "48:d6:d5": "Google",

	"68:54:fd": "Amazon", "f0:f0:a4": "Amazon", "a0:02:dc": "Amazon",
	"fc:a6:67": "Amazon", "74:c2:46": "Amazon",

	"6c:a4:d1": "FiberHome",
	"14:13:46": "ZTE",

	"9c:a9:c5": "iRobot",
}

func lookupVendor(mac string) string {
	mac = strings.ToLower(mac)
	parts := strings.SplitN(mac, ":", 4)
	if len(parts) < 3 {
		return ""
	}
	prefix := parts[0] + ":" + parts[1] + ":" + parts[2]
	return ouiTable[prefix]
}

func parseLinuxARP(line string) *LANDevice {
	if strings.Contains(line, "FAILED") {
		return nil
	}

	fields := strings.Fields(line)
	if len(fields) < 4 {
		return nil
	}

	ip := fields[0]
	if strings.HasPrefix(ip, "224.") || strings.HasPrefix(ip, "239.") || strings.HasPrefix(ip, "255.") || strings.HasSuffix(ip, ".255") || strings.HasPrefix(ip, "ff") {
		return nil
	}

	mac := ""
	for i, f := range fields {
		if f == "lladdr" && i+1 < len(fields) {
			mac = fields[i+1]
			break
		}
	}
	if mac == "" || mac == "ff:ff:ff:ff:ff:ff" {
		return nil
	}

	return &LANDevice{MAC: mac, IP: ip}
}
