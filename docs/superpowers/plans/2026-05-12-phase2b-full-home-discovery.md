# Phase 2b: Full-Home Network Discovery Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement layered network discovery that builds a complete home network topology without requiring users to understand networking. Three layers: passive scan (zero-config), WiFi BSSID analysis (one-click), and guided topology completion (minimal questions).

**Architecture:** Extend the existing `ScanLAN()` with ping sweep (done), mDNS service browsing, and WiFi BSSID scanning. A new `/api/network/scan` endpoint aggregates all discovery methods. The frontend shows a "Network Discovery" step that auto-groups WiFi networks by physical device (BSSID prefix), lets users claim their networks, and uses traceroute + UPnP IGD to infer WAN topology. Results feed into the existing topology builder.

**Tech Stack:** Go 1.23+, React 19, TypeScript, Tailwind CSS 4

**Depends on:** Phase 2a (RouterAdapter framework, topology map, LAN scan, SSDP)

---

## File Structure

**New files:**
- `internal/router/mdns.go` — mDNS/Bonjour service browsing
- `internal/router/wifi.go` — WiFi BSSID scanning (macOS `airport -s` / Linux `iwlist scan`)
- `internal/router/upnp.go` — UPnP IGD query for WAN info
- `internal/router/tracehop.go` — Traceroute hop analysis
- `internal/router/discovery.go` — Aggregated full discovery orchestrator

**Modified files:**
- `internal/router/types.go` — Add WiFiNetwork, mDNS service types, DiscoveryResult
- `internal/router/scan.go` — Already has ping sweep (done)
- `internal/server/api.go` — Add `/api/network/scan`, `/api/network/wifi`
- `internal/server/handlers.go` — Add discovery handlers, update topology builder
- `web/src/types.ts` — Add WiFiNetwork, DiscoveryResult types
- `web/src/api.ts` — Add discovery API functions
- `web/src/pages/HomePage.tsx` — Add discovery UI in topology section
- `web/src/components/TopologyMap.tsx` — Support AP grouping nodes

---

### Task 1: mDNS Service Discovery

**Files:**
- Create: `internal/router/mdns.go`
- Modify: `internal/router/types.go`

mDNS/Bonjour is the most reliable way to discover device names and types on home networks. Apple devices, printers, Chromecasts, NAS devices all announce via mDNS. We use raw UDP multicast to browse services — no external dependency needed.

- [ ] **Step 1: Add MDNSDevice type to types.go**

```go
// append to internal/router/types.go

type MDNSService struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	Hostname string `json:"hostname"`
	DevType  string `json:"dev_type"`
}
```

- [ ] **Step 2: Create mdns.go with service browsing**

Build a minimal mDNS browser that sends PTR queries for common service types and collects responses. Service types to scan:

| Service Type | What it finds |
|---|---|
| `_airplay._tcp` | Apple TV, HomePod, Mac |
| `_raop._tcp` | AirPlay speakers |
| `_googlecast._tcp` | Chromecast, Google Home |
| `_http._tcp` | Web servers (routers, NAS, cameras) |
| `_printer._tcp` | Printers |
| `_smb._tcp` | SMB file shares (NAS, Windows PCs) |
| `_companion-link._tcp` | Apple devices |
| `_hap._tcp` | HomeKit devices |
| `_homekit._tcp` | HomeKit bridges |

Implementation approach: Use `dns-sd -B` on macOS (reliable, uses system resolver) with a fallback to raw UDP multicast for Linux. Parse output to build device list with types.

```go
// internal/router/mdns.go
package router

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

var mdnsServiceTypes = []struct {
	svc     string
	devType string
}{
	{"_airplay._tcp", "media"},
	{"_raop._tcp", "media"},
	{"_googlecast._tcp", "media"},
	{"_http._tcp", "device"},
	{"_printer._tcp", "printer"},
	{"_ipp._tcp", "printer"},
	{"_smb._tcp", "nas"},
	{"_afpovertcp._tcp", "nas"},
	{"_companion-link._tcp", "phone"},
	{"_hap._tcp", "iot"},
	{"_homekit._tcp", "iot"},
}

func DiscoverMDNS(ctx context.Context, timeout time.Duration) []MDNSService {
	if timeout == 0 {
		timeout = 4 * time.Second
	}
	if runtime.GOOS == "darwin" {
		return discoverMDNSDarwin(ctx, timeout)
	}
	return discoverMDNSRaw(ctx, timeout)
}
```

macOS path: spawn `dns-sd -B <svc>` per service type concurrently, collect instance names, then `dns-sd -L <name> <svc>` to resolve IP. Kill all after timeout.

Linux path: send raw DNS PTR query to 224.0.0.251:5353 for each service type, parse mDNS response packets.

- [ ] **Step 3: Implement macOS dns-sd based discovery**

```go
func discoverMDNSDarwin(ctx context.Context, timeout time.Duration) []MDNSService {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type browseResult struct {
		name    string
		svc     string
		devType string
	}

	var mu sync.Mutex
	var results []browseResult
	var wg sync.WaitGroup

	for _, st := range mdnsServiceTypes {
		wg.Add(1)
		go func(svc, devType string) {
			defer wg.Done()
			cmd := exec.CommandContext(ctx, "dns-sd", "-B", svc)
			out, _ := cmd.StdoutPipe()
			cmd.Start()
			scanner := bufio.NewScanner(out)
			for scanner.Scan() {
				line := scanner.Text()
				// Parse: "Timestamp  A/R  Flags  if  Domain  ServiceType  InstanceName"
				fields := strings.Fields(line)
				if len(fields) >= 7 && (fields[1] == "Add" || fields[1] == "add") {
					name := strings.Join(fields[6:], " ")
					mu.Lock()
					results = append(results, browseResult{name, svc, devType})
					mu.Unlock()
				}
			}
			cmd.Wait()
		}(st.svc, st.devType)
	}
	wg.Wait()

	// Deduplicate by name, resolve each to IP
	seen := map[string]bool{}
	var services []MDNSService
	for _, r := range results {
		key := r.name + r.svc
		if seen[key] {
			continue
		}
		seen[key] = true
		svc := MDNSService{
			Name:    r.name,
			Type:    r.svc,
			DevType: r.devType,
		}
		// Resolve hostname via dns-sd -L (quick, 1s timeout)
		rCtx, rCancel := context.WithTimeout(context.Background(), 1*time.Second)
		resolveCmd := exec.CommandContext(rCtx, "dns-sd", "-L", r.name, r.svc, "local.")
		rOut, _ := resolveCmd.Output()
		rCancel()
		// Parse "can be reached at hostname.local.:port"
		for _, line := range strings.Split(string(rOut), "\n") {
			if strings.Contains(line, "can be reached at") {
				parts := strings.Split(line, "can be reached at")
				if len(parts) == 2 {
					hostPort := strings.TrimSpace(parts[1])
					if colonIdx := strings.LastIndex(hostPort, ":"); colonIdx > 0 {
						svc.Hostname = strings.TrimSuffix(hostPort[:colonIdx], ".")
					}
				}
			}
		}
		// Resolve IP from hostname
		if svc.Hostname != "" {
			if addrs, err := net.LookupHost(svc.Hostname); err == nil && len(addrs) > 0 {
				svc.IP = addrs[0]
			}
		}
		services = append(services, svc)
	}
	return services
}
```

- [ ] **Step 4: Implement Linux raw mDNS fallback**

Send DNS PTR query packet to 224.0.0.251:5353, parse response. Simpler but less reliable.

```go
func discoverMDNSRaw(ctx context.Context, timeout time.Duration) []MDNSService {
	// Simplified: shell out to avahi-browse if available, else skip
	cmd := exec.CommandContext(ctx, "avahi-browse", "-apt", "--no-db-lookup")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var services []MDNSService
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		// Format: +;eth0;IPv4;Name;_service._tcp;local
		fields := strings.Split(line, ";")
		if len(fields) < 6 || fields[0] != "+" {
			continue
		}
		name := fields[3]
		svc := fields[4]
		if seen[name+svc] {
			continue
		}
		seen[name+svc] = true
		devType := "device"
		for _, st := range mdnsServiceTypes {
			if st.svc == svc {
				devType = st.devType
				break
			}
		}
		services = append(services, MDNSService{
			Name:    name,
			Type:    svc,
			DevType: devType,
		})
	}
	return services
}
```

- [ ] **Step 5: Build and verify mDNS discovery locally**

Run: `go build -o internet-doctor ./cmd/doctord && go test ./internal/router/ -run TestMDNS -v`

Also test manually by adding a temporary main that calls `DiscoverMDNS()` and prints results.

- [ ] **Step 6: Commit**

```bash
git add internal/router/mdns.go internal/router/types.go
git commit -m "feat(router): add mDNS/Bonjour service discovery for device identification"
```

---

### Task 2: WiFi Network Scanning & BSSID Analysis

**Files:**
- Create: `internal/router/wifi.go`
- Modify: `internal/router/types.go`

WiFi scanning reveals the physical AP topology without any user configuration. Key insight: WiFi networks from the same physical router share the same BSSID prefix (first 5 octets). This lets us auto-group SSIDs into physical devices.

- [ ] **Step 1: Add WiFiNetwork type to types.go**

```go
// append to internal/router/types.go

type WiFiNetwork struct {
	SSID     string `json:"ssid"`
	BSSID    string `json:"bssid"`
	Channel  int    `json:"channel"`
	Band     string `json:"band"`
	Signal   int    `json:"signal"`
	Security string `json:"security"`
}

type WiFiGroup struct {
	BSSIDPrefix string        `json:"bssid_prefix"`
	Vendor      string        `json:"vendor"`
	Networks    []WiFiNetwork `json:"networks"`
	IsMine      bool          `json:"is_mine"`
}
```

- [ ] **Step 2: Create wifi.go with platform-specific scanning**

macOS: Use `/System/Library/PrivateFrameworks/Apple80211.framework/Versions/Current/Resources/airport -s` which outputs all visible WiFi networks with BSSID, RSSI, channel, security.

Linux: Use `iwlist <iface> scan` or `nmcli dev wifi list`.

```go
// internal/router/wifi.go
package router

import (
	"context"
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
```

- [ ] **Step 3: Implement macOS WiFi scan**

```go
func scanWiFiDarwin(ctx context.Context) ([]WiFiNetwork, error) {
	airport := "/System/Library/PrivateFrameworks/Apple80211.framework/Versions/Current/Resources/airport"
	out, err := exec.CommandContext(ctx, airport, "-s").Output()
	if err != nil {
		return nil, err
	}
	// Output format (fixed-width columns):
	//                  SSID BSSID             RSSI CHANNEL HT CC SECURITY
	//           MyWiFi-5G aa:bb:cc:dd:ee:ff  -45  36      Y  -- WPA2
	var networks []WiFiNetwork
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "SSID") {
			continue
		}
		// Parse fixed-width: SSID is right-aligned in first 33 chars
		// Find BSSID pattern (xx:xx:xx:xx:xx:xx) to anchor parsing
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		// Find the BSSID field (contains 5 colons)
		bssidIdx := -1
		for i, f := range fields {
			if strings.Count(f, ":") == 5 && len(f) == 17 {
				bssidIdx = i
				break
			}
		}
		if bssidIdx < 0 || bssidIdx+2 >= len(fields) {
			continue
		}
		ssid := strings.Join(fields[:bssidIdx], " ")
		bssid := fields[bssidIdx]
		rssi, _ := strconv.Atoi(fields[bssidIdx+1])
		channel, _ := strconv.Atoi(strings.Split(fields[bssidIdx+2], ",")[0])
		security := ""
		if bssidIdx+5 < len(fields) {
			security = strings.Join(fields[bssidIdx+5:], " ")
		}

		band := "2.4GHz"
		if channel > 14 {
			band = "5GHz"
		}
		if channel > 200 {
			band = "6GHz"
		}

		networks = append(networks, WiFiNetwork{
			SSID:     ssid,
			BSSID:    strings.ToLower(bssid),
			Channel:  channel,
			Band:     band,
			Signal:   rssi,
			Security: security,
		})
	}
	return networks, nil
}
```

- [ ] **Step 4: Implement Linux WiFi scan**

```go
func scanWiFiLinux(ctx context.Context) ([]WiFiNetwork, error) {
	// Try nmcli first (most common)
	out, err := exec.CommandContext(ctx, "nmcli", "-t", "-f",
		"SSID,BSSID,SIGNAL,CHAN,SECURITY", "dev", "wifi", "list", "--rescan", "yes").Output()
	if err != nil {
		return nil, err
	}
	var networks []WiFiNetwork
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 5 {
			continue
		}
		signal, _ := strconv.Atoi(fields[2])
		channel, _ := strconv.Atoi(fields[3])
		band := "2.4GHz"
		if channel > 14 {
			band = "5GHz"
		}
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
```

- [ ] **Step 5: Implement BSSID grouping**

Group WiFi networks by BSSID prefix (first 4 octets typically share the same physical device). Use MAC OUI to identify vendor.

```go
func GroupWiFiByDevice(networks []WiFiNetwork) []WiFiGroup {
	groups := map[string]*WiFiGroup{}
	for _, n := range networks {
		// Use first 4 octets as device fingerprint
		// (same router's 2.4G and 5G differ only in last 2 octets)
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

	var result []WiFiGroup
	for _, g := range groups {
		// Sort networks within group by signal strength (strongest first)
		sort.Slice(g.Networks, func(i, j int) bool {
			return g.Networks[i].Signal > g.Networks[j].Signal
		})
		result = append(result, *g)
	}
	// Sort groups by strongest signal
	sort.Slice(result, func(i, j int) bool {
		if len(result[i].Networks) == 0 || len(result[j].Networks) == 0 {
			return false
		}
		return result[i].Networks[0].Signal > result[j].Networks[0].Signal
	})
	return result
}
```

- [ ] **Step 6: Build and test**

Run: `go build -o internet-doctor ./cmd/doctord`

Manually test: scan WiFi and print grouped results.

- [ ] **Step 7: Commit**

```bash
git add internal/router/wifi.go internal/router/types.go
git commit -m "feat(router): WiFi scanning with BSSID grouping to identify physical APs"
```

---

### Task 3: UPnP IGD WAN Query + Traceroute Hop Analysis

**Files:**
- Create: `internal/router/upnp.go`
- Create: `internal/router/tracehop.go`

UPnP IGD lets us query the router's WAN IP and connection type without login. Traceroute reveals hop count and double-NAT. Both are zero-config.

- [ ] **Step 1: Create upnp.go — query router WAN info via UPnP**

```go
// internal/router/upnp.go
package router

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"strings"
	"time"
)

type UPnPWANInfo struct {
	ExternalIP     string `json:"external_ip"`
	ConnectionType string `json:"connection_type"`
	Status         string `json:"status"`
}

func QueryUPnPWAN(ctx context.Context, gatewayIP string) *UPnPWANInfo {
	// Try common UPnP control URLs
	urls := []string{
		"http://%s:5000/ctl/IPConn",
		"http://%s:49152/upnp/control/WANIPConn1",
		"http://%s:5431/ctl/IPConn",
	}
	for _, pattern := range urls {
		url := fmt.Sprintf(pattern, gatewayIP)
		info := queryIGD(ctx, url)
		if info != nil {
			return info
		}
	}
	return nil
}
```

Send SOAP `GetExternalIPAddress` action, parse XML response to get WAN IP + connection type.

- [ ] **Step 2: Create tracehop.go — traceroute analysis**

```go
// internal/router/tracehop.go
package router

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
)

type TraceHop struct {
	Hop     int    `json:"hop"`
	IP      string `json:"ip"`
	RTT     string `json:"rtt"`
	IsLocal bool   `json:"is_local"`
}

type TraceResult struct {
	Hops     []TraceHop `json:"hops"`
	DoubleNAT bool      `json:"double_nat"`
	HopCount  int       `json:"hop_count"`
}

func TraceToPublic(ctx context.Context) *TraceResult {
	// traceroute to a known public IP (Cloudflare DNS)
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "traceroute", "-n", "-m", "5", "-w", "2", "1.1.1.1")
	} else {
		cmd = exec.CommandContext(ctx, "traceroute", "-n", "-m", "5", "-w", "2", "1.1.1.1")
	}
	out, _ := cmd.Output()
	// Parse hops, detect private IPs at hop > 1 = double NAT
	...
}
```

If hop 2 or 3 is a private IP → double NAT detected → topology adds extra node.

- [ ] **Step 3: Build and verify**

Run: `go build -o internet-doctor ./cmd/doctord`

- [ ] **Step 4: Commit**

```bash
git add internal/router/upnp.go internal/router/tracehop.go
git commit -m "feat(router): UPnP IGD WAN query + traceroute hop analysis for passive topology inference"
```

---

### Task 4: Aggregated Discovery Orchestrator

**Files:**
- Create: `internal/router/discovery.go`
- Modify: `internal/router/types.go`

Orchestrate all discovery methods concurrently and merge results into a unified view.

- [ ] **Step 1: Add DiscoveryResult type**

```go
// append to internal/router/types.go

type DiscoveryResult struct {
	LANDevices  []LANDevice        `json:"lan_devices"`
	MDNSDevices []MDNSService      `json:"mdns_devices"`
	SSDPDevices []DiscoveredDevice `json:"ssdp_devices"`
	WiFiGroups  []WiFiGroup        `json:"wifi_groups"`
	WAN         *UPnPWANInfo       `json:"wan,omitempty"`
	Trace       *TraceResult       `json:"trace,omitempty"`
}
```

- [ ] **Step 2: Create discovery.go**

```go
// internal/router/discovery.go
package router

import (
	"context"
	"sync"
	"time"
)

func FullDiscovery(ctx context.Context, gatewayIP string) *DiscoveryResult {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	result := &DiscoveryResult{}
	var wg sync.WaitGroup

	wg.Add(5)
	go func() { defer wg.Done(); result.LANDevices = ScanLAN(ctx, gatewayIP) }()
	go func() { defer wg.Done(); result.MDNSDevices = DiscoverMDNS(ctx, 4*time.Second) }()
	go func() { defer wg.Done(); result.SSDPDevices = DiscoverSSDP(ctx, 3*time.Second) }()
	go func() { defer wg.Done(); nets, _ := ScanWiFi(ctx); result.WiFiGroups = GroupWiFiByDevice(nets) }()
	go func() { defer wg.Done(); result.Trace = TraceToPublic(ctx) }()
	wg.Wait()

	// Enrich LAN devices with mDNS names
	mdnsMap := map[string]MDNSService{}
	for _, s := range result.MDNSDevices {
		if s.IP != "" {
			mdnsMap[s.IP] = s
		}
	}
	for i := range result.LANDevices {
		if m, ok := mdnsMap[result.LANDevices[i].IP]; ok {
			if result.LANDevices[i].Hostname == "" {
				result.LANDevices[i].Hostname = m.Name
			}
		}
	}

	// UPnP WAN query (quick, after we know gateway)
	result.WAN = QueryUPnPWAN(ctx, gatewayIP)

	return result
}
```

- [ ] **Step 3: Build and test full discovery**

Run: `go build -o internet-doctor ./cmd/doctord`

- [ ] **Step 4: Commit**

```bash
git add internal/router/discovery.go internal/router/types.go
git commit -m "feat(router): aggregated full discovery orchestrator with concurrent scanning"
```

---

### Task 5: API Endpoints for Discovery

**Files:**
- Modify: `internal/server/api.go`
- Modify: `internal/server/handlers.go`

Add endpoints that the frontend can call to trigger discovery and get WiFi scan results.

- [ ] **Step 1: Add routes in api.go**

```go
// Add to registerRoutes()
s.mux.HandleFunc("POST /api/network/scan", s.handleFullDiscovery)
s.mux.HandleFunc("GET /api/network/wifi", s.handleWiFiScan)
```

- [ ] **Step 2: Implement handleFullDiscovery**

Runs `FullDiscovery()`, stores result in server state (for topology builder to use), returns full result to client.

```go
func (s *Server) handleFullDiscovery(w http.ResponseWriter, r *http.Request) {
	gateway := s.cfg.Router.GatewayIP
	if gateway == "" {
		gateway = detectGateway()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	result := router.FullDiscovery(ctx, gateway)
	s.lastDiscovery = result
	json.NewEncoder(w).Encode(result)
}
```

- [ ] **Step 3: Implement handleWiFiScan**

Returns just the WiFi groups (lighter weight call for the "select your networks" UI).

```go
func (s *Server) handleWiFiScan(w http.ResponseWriter, r *http.Request) {
	networks, err := router.ScanWiFi(r.Context())
	if err != nil {
		json.NewEncoder(w).Encode(map[string]any{"groups": []any{}, "error": err.Error()})
		return
	}
	groups := router.GroupWiFiByDevice(networks)
	json.NewEncoder(w).Encode(map[string]any{"groups": groups})
}
```

- [ ] **Step 4: Add lastDiscovery field to Server struct**

```go
// internal/server/server.go — add to Server struct
lastDiscovery *router.DiscoveryResult
```

- [ ] **Step 5: Update topology handler to use mDNS + SSDP enrichment from lastDiscovery**

When building topology, if `lastDiscovery` is available, use mDNS device names and types to enrich node labels and set `dev_type` on nodes.

- [ ] **Step 6: Build and test**

Run: `cd web && npm run build && cd .. && go build -o internet-doctor ./cmd/doctord`

Test: `curl -s -X POST localhost:8120/api/network/scan | python3 -m json.tool`
Test: `curl -s localhost:8120/api/network/wifi | python3 -m json.tool`

- [ ] **Step 7: Commit**

```bash
git add internal/server/api.go internal/server/handlers.go internal/server/server.go
git commit -m "feat(server): add /api/network/scan and /api/network/wifi endpoints"
```

---

### Task 6: Frontend — WiFi Network Selection UI

**Files:**
- Modify: `web/src/types.ts`
- Modify: `web/src/api.ts`
- Modify: `web/src/pages/HomePage.tsx`

Add a "Discover Network" button that scans WiFi, shows grouped networks, lets users check which are theirs.

- [ ] **Step 1: Add TypeScript types**

```typescript
// web/src/types.ts
export interface WiFiNetwork {
  ssid: string
  bssid: string
  channel: number
  band: string
  signal: number
  security: string
}

export interface WiFiGroup {
  bssid_prefix: string
  vendor: string
  networks: WiFiNetwork[]
  is_mine: boolean
}

export interface MDNSService {
  name: string
  type: string
  ip: string
  port: number
  hostname: string
  dev_type: string
}

export interface DiscoveryResult {
  lan_devices: LANDevice[]
  mdns_devices: MDNSService[]
  ssdp_devices: DiscoveredDevice[]
  wifi_groups: WiFiGroup[]
  wan?: { external_ip: string; connection_type: string; status: string }
  trace?: { hops: { hop: number; ip: string; rtt: string; is_local: boolean }[]; double_nat: boolean; hop_count: number }
}
```

- [ ] **Step 2: Add API functions**

```typescript
// web/src/api.ts
export async function runFullDiscovery(): Promise<DiscoveryResult> {
  const res = await fetch(`${BASE}/network/scan`, { method: 'POST' })
  return res.json()
}

export async function fetchWiFiGroups(): Promise<{ groups: WiFiGroup[]; error?: string }> {
  const res = await fetch(`${BASE}/network/wifi`)
  return res.json()
}
```

- [ ] **Step 3: Add WiFi selection UI in HomePage topology section**

When user clicks "Scan Network", show a modal/panel with WiFi groups. Each group shows:
- Vendor name (from OUI) or "Unknown Device"
- SSIDs in the group (e.g., "MyHome-5G, MyHome-2.4G")
- Signal strength bar
- Checkbox: "This is my network"

User checks their networks → we know which physical APs are theirs → topology shows them as AP nodes.

```tsx
// In topology section of HomePage.tsx
{showWifiScan && (
  <div className="bg-gray-800 rounded-lg p-4 mt-3">
    <h3 className="text-sm font-bold mb-3">Select Your WiFi Networks</h3>
    {wifiGroups.map((g, i) => (
      <label key={i} className="flex items-start gap-3 p-2 rounded hover:bg-gray-700/50 cursor-pointer">
        <input
          type="checkbox"
          checked={g.is_mine}
          onChange={() => toggleWiFiGroup(i)}
          className="mt-1"
        />
        <div>
          <div className="text-sm text-white">
            {g.vendor || 'Unknown Device'}
            <span className="text-gray-500 ml-2 text-xs">{g.bssid_prefix}:…</span>
          </div>
          <div className="text-xs text-gray-400">
            {g.networks.map(n => `${n.ssid} (${n.band}, ch${n.channel})`).join(' / ')}
          </div>
          <div className="flex items-center gap-1 mt-1">
            {g.networks.map((n, j) => (
              <div key={j} className="text-[10px] text-gray-500">
                {n.signal}dBm
              </div>
            ))}
          </div>
        </div>
      </label>
    ))}
    <button
      className="bg-blue-600 hover:bg-blue-500 text-white text-sm px-4 py-2 rounded mt-3"
      onClick={applyWiFiSelection}
    >
      Apply
    </button>
  </div>
)}
```

- [ ] **Step 4: Integrate WiFi groups into topology**

When user confirms their networks, each WiFi group with `is_mine=true` and more than 1 unique BSSID prefix (compared to the connected network) becomes an additional AP node in the topology. The connected network's group is shown as the main router's WiFi info.

- [ ] **Step 5: Build and verify in browser**

Run: `cd web && npm run build && cd .. && go build -o internet-doctor ./cmd/doctord`

Open `http://localhost:8120`, click Scan Network, verify WiFi groups appear with correct grouping.

- [ ] **Step 6: Commit**

```bash
git add web/src/types.ts web/src/api.ts web/src/pages/HomePage.tsx
git commit -m "feat(ui): WiFi network scanning with BSSID grouping and user selection"
```

---

### Task 7: Topology Enrichment — Merge All Discovery Sources

**Files:**
- Modify: `internal/server/handlers.go`
- Modify: `web/src/components/TopologyMap.tsx`
- Modify: `web/src/pages/HomePage.tsx`

Update topology builder to merge mDNS names, SSDP device types, WiFi AP nodes, and traceroute double-NAT into the topology graph.

- [ ] **Step 1: Enrich topology nodes with mDNS names**

In `handleTopology`, after building LAN device nodes, cross-reference with mDNS results to:
- Set better labels (mDNS name instead of IP)
- Set `dev_type` from mDNS service type (media, printer, nas, iot)

- [ ] **Step 2: Add double-NAT node from traceroute**

If traceroute shows a private IP at hop 2+, add an intermediate node between ISP and the gateway (likely carrier-grade NAT or a second router the user doesn't know about).

- [ ] **Step 3: Add user-claimed WiFi AP nodes**

For each WiFi group the user claimed as theirs, if the BSSID prefix differs from the main router, add an AP node to the topology.

- [ ] **Step 4: Update TopologyMap max height**

With more nodes, the SVG needs more vertical space. Make `maxHeight` adaptive based on node count.

- [ ] **Step 5: Build, restart, verify full flow in browser**

Full test flow:
1. Open `http://localhost:8120`
2. Click "Detect Router" → see ONT + devices
3. Click "Scan Network" → see WiFi groups, check mine
4. Topology should show: ISP → [double-NAT?] → ONT → Router → AP nodes → devices (with mDNS names, vendor labels, device type icons)

- [ ] **Step 6: Commit**

```bash
git add internal/server/handlers.go web/src/components/TopologyMap.tsx web/src/pages/HomePage.tsx
git commit -m "feat(topology): merge mDNS, WiFi AP nodes, double-NAT detection into topology graph"
```

---

## Summary of Discovery Coverage

| Method | What it finds | User action | Phase |
|--------|--------------|-------------|-------|
| Ping sweep + ARP | All online IPs + MACs | None | Done |
| MAC OUI lookup | Device vendor | None | Done |
| DNS reverse lookup | Device hostnames | None | Done |
| SSDP/UPnP | Routers, media devices, IoT | None | Done |
| mDNS/Bonjour | Apple devices, printers, NAS, Chromecast | None | Task 1 |
| WiFi BSSID scan | All visible APs, physical grouping | User checks "my networks" | Task 2 |
| UPnP IGD | Router WAN IP without login | None | Task 3 |
| Traceroute | Double-NAT detection, hop count | None | Task 3 |
| Full discovery | All above, concurrent | One click | Task 4-7 |

**Expected coverage after Phase 2b:** ~85% of single-subnet devices with names and types, physical AP topology via WiFi scan, double-NAT detection via traceroute. Cross-subnet discovery deferred to Phase 3 (multi-agent).
