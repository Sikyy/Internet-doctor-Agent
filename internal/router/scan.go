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
	DevType  string `json:"dev_type,omitempty"`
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
		vendor := ""
		if localIface != nil {
			mac = localIface.HardwareAddr.String()
			vendor = lookupVendor(mac)
			if isWiFiInterface(localIface.Name) {
				connType = "wifi"
			}
		}
		devices = append(devices, LANDevice{
			MAC:      mac,
			IP:       localIP,
			Hostname: hostname,
			Vendor:   vendor,
			DevType:  inferDeviceType(vendor, hostname),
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
		d.DevType = inferDeviceType(d.Vendor, d.Hostname)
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
	// --- Virtualization ---
	"00:50:56": "VMware", "00:0c:29": "VMware", "00:05:69": "VMware",
	"00:1c:42": "Parallels",
	"08:00:27": "VirtualBox",
	"00:15:5d": "Hyper-V",

	// --- Apple ---
	"3c:22:fb": "Apple", "a4:83:e7": "Apple", "f0:18:98": "Apple",
	"ac:de:48": "Apple", "88:66:a5": "Apple", "f8:ff:c2": "Apple",
	"14:7d:da": "Apple", "a8:51:ab": "Apple", "28:6b:35": "Apple",
	"d0:81:7a": "Apple", "78:7b:8a": "Apple", "dc:a4:ca": "Apple",
	"a0:78:17": "Apple", "bc:d0:74": "Apple", "c8:89:f3": "Apple",
	"f0:d4:f6": "Apple", "a4:5e:60": "Apple", "6c:40:08": "Apple",
	"64:a2:f9": "Apple", "d0:03:4b": "Apple", "70:56:81": "Apple",

	// --- Samsung ---
	"fc:34:97": "Samsung", "a8:7c:01": "Samsung", "c0:97:27": "Samsung",
	"54:40:ad": "Samsung", "8c:77:12": "Samsung", "f8:04:2e": "Samsung",
	"44:78:3e": "Samsung", "50:01:bb": "Samsung", "cc:07:ab": "Samsung",
	"d0:66:7b": "Samsung", "84:25:19": "Samsung", "10:30:47": "Samsung",

	// --- Huawei / Honor ---
	"10:68:3f": "Huawei", "00:e0:fc": "Huawei", "48:8e:ef": "Huawei",
	"7c:b5:9b": "Huawei", "e4:68:a3": "Huawei", "70:8c:b6": "Huawei",
	"20:a6:cd": "Huawei", "88:66:39": "Huawei", "34:29:12": "Huawei",
	"c8:d1:5e": "Huawei", "00:18:82": "Huawei", "40:4d:8e": "Huawei",
	"04:b0:e7": "Huawei", "24:69:68": "Huawei", "cc:a2:23": "Huawei",

	// --- Xiaomi / Redmi ---
	"d4:da:21": "Xiaomi", "64:b4:73": "Xiaomi", "28:6c:07": "Xiaomi",
	"7c:1c:68": "Xiaomi", "78:11:dc": "Xiaomi", "9c:9d:7e": "Xiaomi",
	"58:44:98": "Xiaomi", "50:64:2b": "Xiaomi", "a4:77:33": "Xiaomi",
	"84:9f:b5": "Xiaomi", "04:cf:8c": "Xiaomi", "64:cc:2e": "Xiaomi",
	"74:23:44": "Xiaomi", "ac:c1:ee": "Xiaomi", "34:ce:00": "Xiaomi",

	// --- Routers: TP-Link ---
	"b0:be:76": "TP-Link", "54:c8:0f": "TP-Link", "14:eb:b6": "TP-Link",
	"50:c7:bf": "TP-Link", "98:da:c4": "TP-Link", "c0:06:c3": "TP-Link",
	"f4:f2:6d": "TP-Link", "30:b5:c2": "TP-Link", "60:32:b1": "TP-Link",
	"a4:2b:8c": "TP-Link", "1c:3b:f3": "TP-Link",

	// --- Routers: ASUS ---
	"18:31:bf": "ASUSTek", "2c:fd:a1": "ASUSTek", "04:d9:f5": "ASUSTek",
	"ac:9e:17": "ASUSTek", "1c:87:2c": "ASUSTek", "f8:32:e4": "ASUSTek",
	"40:b0:76": "ASUSTek", "70:8b:cd": "ASUSTek",

	// --- Routers: Netgear ---
	"50:6b:4b": "Netgear", "c4:04:15": "Netgear", "b0:b9:8a": "Netgear",
	"a4:2b:b0": "Netgear", "e4:f4:c6": "Netgear", "28:c6:8e": "Netgear",

	// --- Routers: Ubiquiti ---
	"fc:ec:da": "Ubiquiti", "24:5a:4c": "Ubiquiti", "80:2a:a8": "Ubiquiti",
	"f0:9f:c2": "Ubiquiti", "68:d7:9a": "Ubiquiti", "74:ac:b9": "Ubiquiti",
	"18:e8:29": "Ubiquiti",

	// --- Routers: D-Link ---
	"1c:7e:e5": "D-Link", "28:10:7b": "D-Link", "c8:be:19": "D-Link",
	"f0:7d:68": "D-Link", "00:1e:58": "D-Link", "34:08:04": "D-Link",

	// --- Routers: Linksys ---
	"20:aa:4b": "Linksys", "c0:56:27": "Linksys", "58:ef:68": "Linksys",
	"e8:9f:80": "Linksys", "14:91:82": "Linksys",

	// --- Routers: MikroTik ---
	"e4:8d:8c": "MikroTik", "6c:3b:6b": "MikroTik", "48:a9:8a": "MikroTik",
	"cc:2d:e0": "MikroTik", "d4:01:c3": "MikroTik",

	// --- NAS ---
	"00:11:32": "Synology", "00:11:33": "Synology",
	"24:5e:be": "QNAP", "00:08:9b": "QNAP",

	// --- ISP / Telecom CPE ---
	"6c:a4:d1": "FiberHome",
	"14:13:46": "ZTE", "e0:19:1d": "ZTE", "d8:65:d4": "ZTE",
	"00:1e:10": "Nokia/Alcatel", "00:19:3e": "Nokia/Alcatel",
	"00:25:68": "Sagemcom",

	// --- Smart Home: Robot vacuum ---
	"9c:a9:c5": "iRobot",
	"50:ec:50": "Roborock", "64:90:c1": "Roborock",
	"c8:02:8f": "Ecovacs",

	// --- Smart Home: Speakers ---
	"78:28:ca": "Sonos", "48:a6:b8": "Sonos", "b8:e9:37": "Sonos",
	"34:7e:5c": "Sonos", "54:2a:1b": "Sonos",

	// --- Smart Home: Lights ---
	"00:17:88": "Philips Hue", "ec:b5:fa": "Philips Hue",
	"d0:73:d5": "Yeelight",

	// --- Smart Home: Google / Nest ---
	"b4:e6:2d": "Google", "f4:f5:d8": "Google", "48:d6:d5": "Google",
	"54:60:09": "Google", "f4:f5:e8": "Google",

	// --- Smart Home: Amazon Echo ---
	"68:54:fd": "Amazon", "f0:f0:a4": "Amazon", "a0:02:dc": "Amazon",
	"fc:a6:67": "Amazon", "74:c2:46": "Amazon", "44:65:0d": "Amazon",
	"40:b4:cd": "Amazon",

	// --- Smart Home: Tuya / Generic IoT ---
	"d8:f1:5b": "Tuya", "7c:f6:66": "Tuya",
	"60:01:94": "Espressif", "24:6f:28": "Espressif", "30:ae:a4": "Espressif",
	"ac:67:b2": "Espressif", "a4:cf:12": "Espressif",

	// --- Smart Home: Ring ---
	"2c:aa:8e": "Ring", "4c:52:62": "Ring",

	// --- Smart TV ---
	"8c:79:f5": "Samsung TV", "78:ab:bb": "Samsung TV",
	"b4:f7:a1": "LG Electronics", "a8:23:fe": "LG Electronics",
	"cc:2d:83": "LG Electronics", "10:f1:f2": "LG Electronics",
	"00:09:b0": "Sony", "04:5d:4b": "Sony", "70:9e:29": "Sony",
	"fc:f1:52": "Sony", "ac:9b:0a": "Sony",
	"68:02:b8": "Hisense", "20:76:93": "Hisense",
	"00:09:df": "TCL", "d0:37:45": "TCL",

	// --- Printers ---
	"3c:2a:f4": "Brother", "00:80:77": "Brother", "ac:12:03": "Brother",
	"30:05:5c": "Epson", "64:eb:8c": "Epson",
	"c8:d9:d2": "HP", "a0:d3:c1": "HP", "3c:d9:2b": "HP",
	"8c:dc:d4": "HP", "10:60:4b": "HP",
	"00:00:85": "Canon", "18:0c:ac": "Canon", "a4:81:7a": "Canon",

	// --- PC / Laptops ---
	"f4:8c:50": "Intel", "a4:4c:c8": "Intel", "48:51:b7": "Intel",
	"3c:97:0e": "Wistron (Acer)", "00:1b:fc": "ASUSTek",
	"98:fa:9b": "Dell", "f8:bc:12": "Dell", "b0:83:fe": "Dell",
	"f0:76:1c": "Compal (Lenovo)", "28:d2:44": "Lenovo",
	"54:bf:64": "Dell", "70:5a:0f": "Hewlett-Packard",
	"e8:6a:64": "Tenda", "c8:3a:35": "Tenda",
	"c8:3d:d4": "CyberTAN", "cc:40:d0": "NETMORE",
	"00:18:dd": "Silicondust", "00:1d:c9": "GainSpan",

	// --- SBC / Maker ---
	"dc:a6:32": "Raspberry Pi", "b8:27:eb": "Raspberry Pi",
	"e4:5f:01": "Raspberry Pi",

	// --- Game consoles ---
	"7c:bb:8a": "Nintendo", "34:af:2c": "Nintendo", "e8:4e:ce": "Nintendo",
	"b8:ae:6e": "Nintendo", "cc:fb:65": "Nintendo",
	"f8:d0:ac": "Sony PS", "00:d9:d1": "Sony PS", "00:04:1f": "Sony PS",
	"28:18:78": "Microsoft Xbox", "60:45:bd": "Microsoft Xbox",

	// --- Networking misc ---
	"00:11:f5": "Aruba", "d8:c7:c8": "Aruba",
	"00:23:04": "Cisco", "00:26:0b": "Cisco", "f8:c2:88": "Cisco",
	"00:1a:1e": "Arris", "e8:ed:05": "Arris",
	"00:26:b8": "Actiontec",
	"00:30:44": "CradlePoint",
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

// vendorDeviceType maps vendor names to their most likely device category.
var vendorDeviceType = map[string]string{
	// NAS
	"Synology": "nas", "QNAP": "nas",
	// Robot vacuums
	"iRobot": "vacuum", "Roborock": "vacuum", "Ecovacs": "vacuum",
	// Smart speakers
	"Sonos": "speaker",
	// Smart lights
	"Philips Hue": "smart_light", "Yeelight": "smart_light",
	// Smart home hubs / assistants
	"Google": "smart_home", "Amazon": "smart_home",
	// Security cameras
	"Ring": "camera",
	// IoT / generic smart home
	"Tuya": "iot", "Espressif": "iot",
	// TV
	"Samsung TV": "tv", "LG Electronics": "tv", "Hisense": "tv", "TCL": "tv",
	// Game consoles
	"Nintendo": "game_console", "Sony PS": "game_console", "Microsoft Xbox": "game_console",
	// Printers
	"Brother": "printer", "Epson": "printer", "HP": "printer", "Canon": "printer",
	// Network / routers
	"TP-Link": "router", "ASUSTek": "router", "Netgear": "router",
	"Ubiquiti": "router", "D-Link": "router", "Linksys": "router",
	"MikroTik": "router", "Aruba": "router", "Cisco": "router",
	"Arris": "router", "Actiontec": "router", "CradlePoint": "router",
	"Tenda": "router",
	// ISP CPE
	"FiberHome": "modem", "ZTE": "modem", "Nokia/Alcatel": "modem", "Sagemcom": "modem",
	// SBC
	"Raspberry Pi": "sbc",
	// Virtualization
	"VMware": "vm", "Parallels": "vm", "VirtualBox": "vm", "Hyper-V": "vm",
	// Media
	"Silicondust": "media",
}

// inferDeviceType guesses the device category from vendor and hostname.
func inferDeviceType(vendor, hostname string) string {
	if vendor != "" {
		if dt, ok := vendorDeviceType[vendor]; ok {
			return dt
		}
	}

	h := strings.ToLower(hostname)

	// Hostname-based heuristics (only when hostname exists)
	if h != "" {
		switch {
	case strings.Contains(h, "iphone") || strings.Contains(h, "ipad") ||
		strings.Contains(h, "android") || strings.Contains(h, "galaxy") ||
		strings.Contains(h, "pixel") || strings.Contains(h, "redmi") ||
		strings.Contains(h, "oneplus") || strings.Contains(h, "huawei") ||
		strings.Contains(h, "xiaomi") || strings.Contains(h, "oppo") ||
		strings.Contains(h, "vivo"):
		return "phone"
	case strings.Contains(h, "macbook") || strings.Contains(h, "laptop") ||
		strings.Contains(h, "thinkpad") || strings.Contains(h, "dell-") ||
		strings.Contains(h, "surface"):
		return "laptop"
	case strings.Contains(h, "imac") || strings.Contains(h, "desktop") ||
		strings.Contains(h, "workstation") || strings.Contains(h, "pc-"):
		return "desktop"
	case strings.Contains(h, "printer") || strings.Contains(h, "laserjet") ||
		strings.Contains(h, "epson") || strings.Contains(h, "canon") ||
		strings.Contains(h, "brother"):
		return "printer"
	case strings.Contains(h, "nas") || strings.Contains(h, "synology") ||
		strings.Contains(h, "diskstation") || strings.Contains(h, "qnap"):
		return "nas"
	case strings.Contains(h, "tv") || strings.Contains(h, "smart-tv") ||
		strings.Contains(h, "roku") || strings.Contains(h, "firestick") ||
		strings.Contains(h, "chromecast") || strings.Contains(h, "appletv"):
		return "tv"
	case strings.Contains(h, "echo") || strings.Contains(h, "alexa") ||
		strings.Contains(h, "homepod") || strings.Contains(h, "google-home"):
		return "smart_home"
	case strings.Contains(h, "switch") || strings.Contains(h, "xbox") ||
		strings.Contains(h, "playstation") || strings.Contains(h, "ps5") ||
		strings.Contains(h, "ps4"):
		return "game_console"
	case strings.Contains(h, "camera") || strings.Contains(h, "cam-") ||
		strings.Contains(h, "doorbell"):
		return "camera"
	case strings.Contains(h, "vacuum") || strings.Contains(h, "roomba") ||
		strings.Contains(h, "roborock"):
		return "vacuum"
	case strings.Contains(h, "sonos") || strings.Contains(h, "speaker"):
		return "speaker"
		}
	}

	// Vendor-based fallback for broad brands
	switch vendor {
	case "Apple":
		if strings.Contains(h, "macbook") || strings.Contains(h, "mac-") {
			return "laptop"
		}
		return "phone" // most Apple devices on home LANs are iPhones
	case "Samsung":
		return "phone"
	case "Huawei", "Xiaomi":
		return "phone"
	case "Sony":
		return "media"
	case "Dell", "Hewlett-Packard", "Lenovo", "Wistron (Acer)", "Intel":
		return "pc"
	}

	return ""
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
