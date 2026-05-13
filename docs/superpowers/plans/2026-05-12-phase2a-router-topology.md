# Phase 2a: Router Adapter Framework + Network Topology Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement the RouterAdapter framework for L1 web-based router management, with OpenWrt and TP-Link adapters, a collector-router plugin, and a network topology visualization in the dashboard.

**Architecture:** A `RouterAdapter` interface defines the contract for interacting with any router brand. Each adapter implements HTTP-based detection + login + data extraction. A `collector-router` plugin wraps the adapter framework into the existing gRPC plugin system, collecting router metrics on schedule. The `/api/topology` endpoint aggregates network data into a topology graph rendered as an interactive SVG in the dashboard.

**Tech Stack:** Go 1.23+, React 19, TypeScript, SQLite (sqlx), gRPC, Tailwind CSS 4

---

## File Structure

**New files:**
- `internal/router/types.go` — Data types (RouterInfo, RouterStatus, Client, WiFiInfo)
- `internal/router/adapter.go` — RouterAdapter interface + adapter registry
- `internal/router/detect.go` — Auto-detection via HTTP fingerprinting
- `internal/router/openwrt.go` — OpenWrt LuCI/ubus adapter
- `internal/router/tplink.go` — TP-Link adapter (modern Archer series)
- `internal/router/router_test.go` — Unit tests for adapter framework
- `plugins/collector-router/main.go` — gRPC plugin binary
- `plugins/collector-router/plugin.yaml` — Plugin manifest
- `web/src/components/TopologyMap.tsx` — SVG topology visualization

**Modified files:**
- `internal/config/config.go` — Add RouterConfig section
- `internal/server/api.go` — Add router + topology routes
- `internal/server/handlers.go` — Add router/topology handlers
- `internal/storage/db.go` — Add devices table + queries
- `web/src/types.ts` — Add topology + router types
- `web/src/api.ts` — Add topology + router API functions
- `web/src/pages/HomePage.tsx` — Add topology section to dashboard
- `Makefile` — Add collector-router to build targets

---

### Task 1: Router Adapter Types & Interface

**Files:**
- Create: `internal/router/types.go`
- Create: `internal/router/adapter.go`
- Test: `internal/router/router_test.go`

- [ ] **Step 1: Write the types file**

```go
// internal/router/types.go
package router

import "time"

type RouterInfo struct {
	Brand    string `json:"brand"`
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
	IP       string `json:"ip"`
}

type RouterStatus struct {
	Uptime   time.Duration `json:"uptime_seconds"`
	WANType  string        `json:"wan_type"`
	WANIP    string        `json:"wan_ip"`
	LANIP    string        `json:"lan_ip"`
	CPUUsage float64       `json:"cpu_usage"`
	MemUsage float64       `json:"mem_usage"`
}

type Client struct {
	MAC       string  `json:"mac"`
	IP        string  `json:"ip"`
	Hostname  string  `json:"hostname"`
	Online    bool    `json:"online"`
	Interface string  `json:"interface"`
	UpSpeed   float64 `json:"up_speed"`
	DownSpeed float64 `json:"down_speed"`
}

type WiFiBand struct {
	SSID    string `json:"ssid"`
	Channel int    `json:"channel"`
	Band    string `json:"band"`
	Clients int    `json:"clients"`
	Signal  int    `json:"signal_dbm"`
}

type Credentials struct {
	IP       string `json:"ip" yaml:"ip"`
	Username string `json:"username" yaml:"username"`
	Password string `json:"password,omitempty" yaml:"-"`
}
```

- [ ] **Step 2: Write the adapter interface and registry**

```go
// internal/router/adapter.go
package router

import "context"

type Adapter interface {
	Name() string
	Detect(ctx context.Context, ip string) (*RouterInfo, error)
	Login(ctx context.Context, creds Credentials) error
	GetStatus(ctx context.Context) (*RouterStatus, error)
	GetClients(ctx context.Context) ([]Client, error)
	GetWiFi(ctx context.Context) ([]WiFiBand, error)
	Close() error
}

type DetectFunc func(ctx context.Context, ip string) (*RouterInfo, error)

var registry []struct {
	name    string
	factory func() Adapter
}

func Register(name string, factory func() Adapter) {
	registry = append(registry, struct {
		name    string
		factory func() Adapter
	}{name, factory})
}

func AllAdapters() []Adapter {
	adapters := make([]Adapter, len(registry))
	for i, r := range registry {
		adapters[i] = r.factory()
	}
	return adapters
}
```

- [ ] **Step 3: Write a basic test for the registry**

```go
// internal/router/router_test.go
package router

import (
	"context"
	"testing"
)

type mockAdapter struct{}

func (m *mockAdapter) Name() string                                              { return "mock" }
func (m *mockAdapter) Detect(ctx context.Context, ip string) (*RouterInfo, error) { return nil, nil }
func (m *mockAdapter) Login(ctx context.Context, creds Credentials) error        { return nil }
func (m *mockAdapter) GetStatus(ctx context.Context) (*RouterStatus, error)      { return nil, nil }
func (m *mockAdapter) GetClients(ctx context.Context) ([]Client, error)          { return nil, nil }
func (m *mockAdapter) GetWiFi(ctx context.Context) ([]WiFiBand, error)           { return nil, nil }
func (m *mockAdapter) Close() error                                              { return nil }

func TestRegistryRoundTrip(t *testing.T) {
	Register("mock", func() Adapter { return &mockAdapter{} })
	adapters := AllAdapters()
	found := false
	for _, a := range adapters {
		if a.Name() == "mock" {
			found = true
		}
	}
	if !found {
		t.Fatal("mock adapter not found in registry")
	}
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/router/ -v -run TestRegistry`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/router/types.go internal/router/adapter.go internal/router/router_test.go
git commit -m "feat(router): add RouterAdapter interface, types, and registry"
```

---

### Task 2: Router Auto-Detection

**Files:**
- Create: `internal/router/detect.go`
- Modify: `internal/router/router_test.go`

- [ ] **Step 1: Write the failing test**

```go
// append to internal/router/router_test.go
func TestDetectTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	// Non-routable IP should timeout, not panic
	_, err := AutoDetect(ctx, "192.0.2.1")
	if err == nil {
		t.Fatal("expected error for unreachable host")
	}
}
```

Add `"time"` to the test imports.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/router/ -v -run TestDetectTimeout`
Expected: FAIL — `AutoDetect` not defined

- [ ] **Step 3: Implement auto-detection**

```go
// internal/router/detect.go
package router

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func AutoDetect(ctx context.Context, gatewayIP string) (*RouterInfo, *Adapter, error) {
	for _, entry := range registry {
		adapter := entry.factory()
		info, err := adapter.Detect(ctx, gatewayIP)
		if err == nil && info != nil {
			return info, &adapter, nil
		}
	}
	return detectByHTTP(ctx, gatewayIP)
}

func detectByHTTP(ctx context.Context, ip string) (*RouterInfo, *Adapter, error) {
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, scheme := range []string{"http", "https"} {
		url := fmt.Sprintf("%s://%s/", scheme, ip)
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()

		html := strings.ToLower(string(body))
		server := strings.ToLower(resp.Header.Get("Server"))

		info := &RouterInfo{IP: ip}

		switch {
		case strings.Contains(html, "luci") || strings.Contains(server, "uhttpd"):
			info.Brand = "openwrt"
			info.Model = "OpenWrt Router"
		case strings.Contains(html, "tp-link") || strings.Contains(html, "tplinkwifi"):
			info.Brand = "tp-link"
			info.Model = "TP-Link Router"
		case strings.Contains(html, "xiaomi") || strings.Contains(html, "miwifi"):
			info.Brand = "xiaomi"
			info.Model = "Xiaomi Router"
		case strings.Contains(html, "asus") || strings.Contains(html, "asusrouter"):
			info.Brand = "asus"
			info.Model = "ASUS Router"
		default:
			info.Brand = "unknown"
			info.Model = "Router"
		}

		return info, nil, nil
	}

	return nil, nil, fmt.Errorf("no web interface found at %s", ip)
}
```

- [ ] **Step 4: Fix test — update signature**

The `AutoDetect` function returns 3 values. Update the test:

```go
func TestDetectTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, _, err := AutoDetect(ctx, "192.0.2.1")
	if err == nil {
		t.Fatal("expected error for unreachable host")
	}
}
```

- [ ] **Step 5: Run tests**

Run: `go test ./internal/router/ -v -run TestDetect`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/router/detect.go internal/router/router_test.go
git commit -m "feat(router): add auto-detection via HTTP fingerprinting"
```

---

### Task 3: OpenWrt LuCI/ubus Adapter

**Files:**
- Create: `internal/router/openwrt.go`
- Modify: `internal/router/router_test.go`

- [ ] **Step 1: Write the OpenWrt adapter**

```go
// internal/router/openwrt.go
package router

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func init() {
	Register("openwrt", func() Adapter { return &OpenWrtAdapter{} })
}

type OpenWrtAdapter struct {
	ip     string
	token  string
	client *http.Client
}

func (o *OpenWrtAdapter) Name() string { return "openwrt" }

func (o *OpenWrtAdapter) Detect(ctx context.Context, ip string) (*RouterInfo, error) {
	if o.client == nil {
		o.client = &http.Client{
			Timeout:   5 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://%s/", ip), nil)
	if err != nil {
		return nil, err
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	resp.Body.Close()

	html := strings.ToLower(string(body))
	server := strings.ToLower(resp.Header.Get("Server"))
	if !strings.Contains(html, "luci") && !strings.Contains(server, "uhttpd") {
		return nil, fmt.Errorf("not an OpenWrt router")
	}
	o.ip = ip
	return &RouterInfo{Brand: "openwrt", Model: "OpenWrt Router", IP: ip}, nil
}

func (o *OpenWrtAdapter) Login(ctx context.Context, creds Credentials) error {
	o.ip = creds.IP
	if o.client == nil {
		o.client = &http.Client{
			Timeout:   10 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		}
	}
	payload, _ := json.Marshal(map[string]any{
		"id":     1,
		"method": "login",
		"params": []string{creds.Username, creds.Password},
	})
	req, err := http.NewRequestWithContext(ctx, "POST",
		fmt.Sprintf("http://%s/cgi-bin/luci/rpc/auth", o.ip), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		Result string `json:"result"`
		Error  any    `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("login response parse error: %w", err)
	}
	if result.Result == "" || result.Result == "null" {
		return fmt.Errorf("login failed: invalid credentials")
	}
	o.token = result.Result
	return nil
}

func (o *OpenWrtAdapter) ubusCall(ctx context.Context, subsystem, method string, params map[string]any) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "call",
		"params":  []any{o.token, subsystem, method, params},
	})
	req, err := http.NewRequestWithContext(ctx, "POST",
		fmt.Sprintf("http://%s/ubus", o.ip), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		Result []json.RawMessage `json:"result"`
		Error  any               `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if len(result.Result) < 2 {
		return nil, fmt.Errorf("ubus call returned no data")
	}
	return result.Result[1], nil
}

func (o *OpenWrtAdapter) GetStatus(ctx context.Context) (*RouterStatus, error) {
	data, err := o.ubusCall(ctx, "system", "info", nil)
	if err != nil {
		return nil, err
	}
	var info struct {
		Uptime  int64 `json:"uptime"`
		Memory  struct {
			Total int64 `json:"total"`
			Free  int64 `json:"free"`
		} `json:"memory"`
		Load [3]int64 `json:"load"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}

	status := &RouterStatus{
		Uptime:   time.Duration(info.Uptime) * time.Second,
		CPUUsage: float64(info.Load[0]) / 65536.0 * 100,
	}
	if info.Memory.Total > 0 {
		status.MemUsage = float64(info.Memory.Total-info.Memory.Free) / float64(info.Memory.Total) * 100
	}

	netData, err := o.ubusCall(ctx, "network.interface.wan", "status", nil)
	if err == nil {
		var wan struct {
			Proto   string `json:"proto"`
			IPv4Addr []struct {
				Address string `json:"address"`
			} `json:"ipv4-address"`
		}
		if json.Unmarshal(netData, &wan) == nil {
			status.WANType = wan.Proto
			if len(wan.IPv4Addr) > 0 {
				status.WANIP = wan.IPv4Addr[0].Address
			}
		}
	}

	lanData, err := o.ubusCall(ctx, "network.interface.lan", "status", nil)
	if err == nil {
		var lan struct {
			IPv4Addr []struct {
				Address string `json:"address"`
			} `json:"ipv4-address"`
		}
		if json.Unmarshal(lanData, &lan) == nil && len(lan.IPv4Addr) > 0 {
			status.LANIP = lan.IPv4Addr[0].Address
		}
	}

	return status, nil
}

func (o *OpenWrtAdapter) GetClients(ctx context.Context) ([]Client, error) {
	data, err := o.ubusCall(ctx, "luci-rpc", "getDHCPLeases", nil)
	if err != nil {
		return o.getClientsFromARP(ctx)
	}
	var leases struct {
		DHCPLeases []struct {
			MAC      string `json:"macaddr"`
			IP       string `json:"ipaddr"`
			Hostname string `json:"hostname"`
			Expires  int64  `json:"expires"`
		} `json:"dhcp_leases"`
	}
	if err := json.Unmarshal(data, &leases); err != nil {
		return o.getClientsFromARP(ctx)
	}

	clients := make([]Client, 0, len(leases.DHCPLeases))
	for _, l := range leases.DHCPLeases {
		clients = append(clients, Client{
			MAC:      l.MAC,
			IP:       l.IP,
			Hostname: l.Hostname,
			Online:   l.Expires > 0,
		})
	}
	return clients, nil
}

func (o *OpenWrtAdapter) getClientsFromARP(ctx context.Context) ([]Client, error) {
	data, err := o.ubusCall(ctx, "luci-rpc", "getNetworkDevices", nil)
	if err != nil {
		return nil, err
	}
	var devices map[string]struct {
		MAC  string `json:"mac"`
		IPv4 []struct {
			Address string `json:"address"`
		} `json:"ipv4"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &devices); err != nil {
		return nil, err
	}

	var clients []Client
	for _, d := range devices {
		ip := ""
		if len(d.IPv4) > 0 {
			ip = d.IPv4[0].Address
		}
		clients = append(clients, Client{
			MAC:      d.MAC,
			IP:       ip,
			Hostname: d.Name,
			Online:   true,
		})
	}
	return clients, nil
}

func (o *OpenWrtAdapter) GetWiFi(ctx context.Context) ([]WiFiBand, error) {
	data, err := o.ubusCall(ctx, "iwinfo", "info", map[string]any{"device": "wlan0"})
	if err != nil {
		return nil, err
	}
	var winfo struct {
		SSID    string `json:"ssid"`
		Channel int    `json:"channel"`
		Freq    int    `json:"frequency"`
	}
	if err := json.Unmarshal(data, &winfo); err != nil {
		return nil, err
	}

	band := "2.4GHz"
	if winfo.Freq > 5000 {
		band = "5GHz"
	}

	bands := []WiFiBand{{
		SSID:    winfo.SSID,
		Channel: winfo.Channel,
		Band:    band,
	}}

	data5, err := o.ubusCall(ctx, "iwinfo", "info", map[string]any{"device": "wlan1"})
	if err == nil {
		var w5 struct {
			SSID    string `json:"ssid"`
			Channel int    `json:"channel"`
			Freq    int    `json:"frequency"`
		}
		if json.Unmarshal(data5, &w5) == nil && w5.SSID != "" {
			b := "5GHz"
			if w5.Freq < 5000 {
				b = "2.4GHz"
			}
			bands = append(bands, WiFiBand{SSID: w5.SSID, Channel: w5.Channel, Band: b})
		}
	}

	return bands, nil
}

func (o *OpenWrtAdapter) Close() error {
	o.token = ""
	return nil
}
```

- [ ] **Step 2: Write test for OpenWrt adapter registration**

```go
// append to internal/router/router_test.go
func TestOpenWrtRegistered(t *testing.T) {
	adapters := AllAdapters()
	found := false
	for _, a := range adapters {
		if a.Name() == "openwrt" {
			found = true
		}
	}
	if !found {
		t.Fatal("openwrt adapter not registered")
	}
}
```

- [ ] **Step 3: Run tests**

Run: `go test ./internal/router/ -v`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add internal/router/openwrt.go internal/router/router_test.go
git commit -m "feat(router): add OpenWrt LuCI/ubus adapter"
```

---

### Task 4: TP-Link Adapter

**Files:**
- Create: `internal/router/tplink.go`

- [ ] **Step 1: Implement TP-Link adapter**

TP-Link modern routers (Archer series) use a session-based API. The login flow is:
1. GET `/` to get the login page and extract a token/nonce
2. POST credentials (often encrypted) to authenticate
3. Use session cookie for subsequent requests

Since TP-Link firmware varies heavily, this adapter focuses on the common "new UI" variant used in most Archer routers sold 2020+.

```go
// internal/router/tplink.go
package router

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

func init() {
	Register("tp-link", func() Adapter { return &TPLinkAdapter{} })
}

type TPLinkAdapter struct {
	ip     string
	client *http.Client
	token  string
}

func (t *TPLinkAdapter) Name() string { return "tp-link" }

func (t *TPLinkAdapter) Detect(ctx context.Context, ip string) (*RouterInfo, error) {
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://%s/", ip), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	resp.Body.Close()

	html := strings.ToLower(string(body))
	if !strings.Contains(html, "tp-link") && !strings.Contains(html, "tplinkwifi") {
		return nil, fmt.Errorf("not a TP-Link router")
	}
	t.ip = ip
	return &RouterInfo{Brand: "tp-link", Model: "TP-Link Router", IP: ip}, nil
}

func (t *TPLinkAdapter) Login(ctx context.Context, creds Credentials) error {
	t.ip = creds.IP
	jar, _ := cookiejar.New(nil)
	t.client = &http.Client{
		Timeout:   10 * time.Second,
		Jar:       jar,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}

	form := url.Values{}
	form.Set("operation", "login")
	form.Set("username", creds.Username)
	form.Set("password", creds.Password)

	req, err := http.NewRequestWithContext(ctx, "POST",
		fmt.Sprintf("http://%s/cgi-bin/luci/;stok=/login?form=login", t.ip),
		strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var result struct {
		Success bool   `json:"success"`
		Data    struct {
			Stok string `json:"stok"`
		} `json:"data"`
		ErrorCode int `json:"errorcode"`
	}
	if json.Unmarshal(body, &result) == nil && result.Success {
		t.token = result.Data.Stok
		return nil
	}

	if resp.StatusCode == 200 && len(jar.Cookies(&url.URL{Scheme: "http", Host: t.ip})) > 0 {
		return nil
	}

	return fmt.Errorf("login failed (status %d)", resp.StatusCode)
}

func (t *TPLinkAdapter) apiCall(ctx context.Context, path string) (json.RawMessage, error) {
	if t.client == nil {
		return nil, fmt.Errorf("not logged in")
	}
	apiURL := fmt.Sprintf("http://%s/cgi-bin/luci/;stok=%s/admin/%s", t.ip, t.token, path)
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return json.RawMessage(data), nil
}

func (t *TPLinkAdapter) GetStatus(ctx context.Context) (*RouterStatus, error) {
	data, err := t.apiCall(ctx, "status?form=all&operation=read")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			WAN struct {
				Proto  string `json:"proto"`
				IPAddr string `json:"ipaddr"`
			} `json:"wan"`
			LAN struct {
				IPAddr string `json:"ipaddr"`
			} `json:"lan"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	return &RouterStatus{
		WANType: resp.Data.WAN.Proto,
		WANIP:   resp.Data.WAN.IPAddr,
		LANIP:   resp.Data.LAN.IPAddr,
	}, nil
}

func (t *TPLinkAdapter) GetClients(ctx context.Context) ([]Client, error) {
	data, err := t.apiCall(ctx, "dhcps?form=client&operation=load")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Success bool `json:"success"`
		Data    []struct {
			MAC    string `json:"mac"`
			IP     string `json:"ip"`
			Name   string `json:"name"`
			Online string `json:"online"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	clients := make([]Client, 0, len(resp.Data))
	for _, d := range resp.Data {
		clients = append(clients, Client{
			MAC:      d.MAC,
			IP:       d.IP,
			Hostname: d.Name,
			Online:   d.Online == "1" || d.Online == "true",
		})
	}
	return clients, nil
}

func (t *TPLinkAdapter) GetWiFi(ctx context.Context) ([]WiFiBand, error) {
	data, err := t.apiCall(ctx, "wireless?form=statistics&operation=load")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Success bool `json:"success"`
		Data    []struct {
			SSID    string `json:"ssid"`
			Channel int    `json:"channel"`
			Band    string `json:"band"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	bands := make([]WiFiBand, 0, len(resp.Data))
	for _, d := range resp.Data {
		bands = append(bands, WiFiBand{SSID: d.SSID, Channel: d.Channel, Band: d.Band})
	}
	return bands, nil
}

func (t *TPLinkAdapter) Close() error {
	t.token = ""
	return nil
}
```

- [ ] **Step 2: Test TP-Link registration**

```go
// append to internal/router/router_test.go
func TestTPLinkRegistered(t *testing.T) {
	adapters := AllAdapters()
	found := false
	for _, a := range adapters {
		if a.Name() == "tp-link" {
			found = true
		}
	}
	if !found {
		t.Fatal("tp-link adapter not registered")
	}
}
```

- [ ] **Step 3: Run tests**

Run: `go test ./internal/router/ -v`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add internal/router/tplink.go internal/router/router_test.go
git commit -m "feat(router): add TP-Link adapter for modern Archer routers"
```

---

### Task 5: Router Config & Device Storage

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/storage/db.go`

- [ ] **Step 1: Add RouterConfig to config**

Add to `config.go` inside the `Config` struct, after `Privacy`:

```go
type RouterConfig struct {
	GatewayIP string `yaml:"gateway_ip"`
	Brand     string `yaml:"brand"`
	Username  string `yaml:"username"`
}
```

Add the field to the `Config` struct:
```go
Router  RouterConfig `yaml:"router"`
```

The router password is stored in the system keyring (same pattern as AI API keys), not in the YAML file.

- [ ] **Step 2: Add devices table to storage**

Add a new migration in the `migrate` function in `db.go`:

```sql
CREATE TABLE IF NOT EXISTS devices (
    mac TEXT PRIMARY KEY,
    ip TEXT NOT NULL DEFAULT '',
    hostname TEXT NOT NULL DEFAULT '',
    interface TEXT NOT NULL DEFAULT '',
    online BOOLEAN NOT NULL DEFAULT true,
    first_seen DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

- [ ] **Step 3: Add device queries**

```go
type Device struct {
	MAC       string    `db:"mac" json:"mac"`
	IP        string    `db:"ip" json:"ip"`
	Hostname  string    `db:"hostname" json:"hostname"`
	Interface string    `db:"interface" json:"interface"`
	Online    bool      `db:"online" json:"online"`
	FirstSeen time.Time `db:"first_seen" json:"first_seen"`
	LastSeen  time.Time `db:"last_seen" json:"last_seen"`
}

func (db *DB) UpsertDevice(d *Device) error {
	_, err := db.Exec(
		`INSERT INTO devices (mac, ip, hostname, interface, online, first_seen, last_seen)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET
		   ip = excluded.ip,
		   hostname = CASE WHEN excluded.hostname != '' THEN excluded.hostname ELSE devices.hostname END,
		   interface = CASE WHEN excluded.interface != '' THEN excluded.interface ELSE devices.interface END,
		   online = excluded.online,
		   last_seen = excluded.last_seen`,
		d.MAC, d.IP, d.Hostname, d.Interface, d.Online, d.FirstSeen, d.LastSeen,
	)
	return err
}

func (db *DB) GetDevices() ([]Device, error) {
	var devices []Device
	err := db.Select(&devices, "SELECT * FROM devices ORDER BY last_seen DESC")
	if devices == nil {
		devices = []Device{}
	}
	return devices, err
}

func (db *DB) MarkAllDevicesOffline() error {
	_, err := db.Exec("UPDATE devices SET online = false")
	return err
}
```

- [ ] **Step 4: Run build to verify**

Run: `go build ./...`
Expected: Success

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/storage/db.go
git commit -m "feat: add router config section and devices storage table"
```

---

### Task 6: collector-router Plugin

**Files:**
- Create: `plugins/collector-router/main.go`
- Create: `plugins/collector-router/plugin.yaml`
- Modify: `Makefile`

- [ ] **Step 1: Create plugin manifest**

```yaml
# plugins/collector-router/plugin.yaml
name: collector-router
version: 0.1.0
type: collector
description: Collect router status, connected devices, and WiFi info via RouterAdapter
platforms: [linux, darwin, windows]
schedule: "0 */2 * * * *"
dependencies: []
risk_level: low
events:
  publishes: [router.status, router.clients]
  subscribes: [schedule.trigger]
```

- [ ] **Step 2: Create plugin main.go**

```go
// plugins/collector-router/main.go
package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/router"
	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"

	_ "github.com/Sikyy/Internet-doctor-Agent/internal/router" // register adapters
)

type routerCollector struct {
	pb.UnimplementedPluginServiceServer
	adapter router.Adapter
	ip      string
	user    string
	pass    string
}

func (s *routerCollector) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	s.ip = req.Config["router_ip"]
	s.user = req.Config["router_user"]
	s.pass = req.Config["router_pass"]
	return &pb.StatusResponse{Ok: true, Message: "router collector ready"}, nil
}

func (s *routerCollector) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *routerCollector) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	if s.adapter != nil {
		s.adapter.Close()
	}
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *routerCollector) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func (s *routerCollector) ensureAdapter(ctx context.Context) error {
	if s.adapter != nil {
		return nil
	}
	if s.ip == "" {
		return nil
	}
	_, adapterPtr, err := router.AutoDetect(ctx, s.ip)
	if err != nil || adapterPtr == nil {
		return err
	}
	s.adapter = *adapterPtr
	if s.user != "" || s.pass != "" {
		return s.adapter.Login(ctx, router.Credentials{
			IP: s.ip, Username: s.user, Password: s.pass,
		})
	}
	return nil
}

func (s *routerCollector) Collect(req *pb.CollectRequest, stream pb.PluginService_CollectServer) error {
	ctx := stream.Context()
	if err := s.ensureAdapter(ctx); err != nil || s.adapter == nil {
		return nil
	}
	now := time.Now().Unix()

	if status, err := s.adapter.GetStatus(ctx); err == nil {
		stream.Send(&pb.MetricData{
			Name: "router_uptime", Value: status.Uptime.Seconds(), Unit: "seconds",
			Tags: map[string]string{"brand": s.adapter.Name()}, TimestampUnix: now,
		})
		if status.CPUUsage > 0 {
			stream.Send(&pb.MetricData{
				Name: "router_cpu", Value: status.CPUUsage, Unit: "%",
				TimestampUnix: now,
			})
		}
		if status.MemUsage > 0 {
			stream.Send(&pb.MetricData{
				Name: "router_memory", Value: status.MemUsage, Unit: "%",
				TimestampUnix: now,
			})
		}
	}

	if clients, err := s.adapter.GetClients(ctx); err == nil {
		online := 0
		for _, c := range clients {
			if c.Online {
				online++
			}
		}
		stream.Send(&pb.MetricData{
			Name: "router_clients", Value: float64(online), Unit: "count",
			TimestampUnix: now,
		})
	}

	if bands, err := s.adapter.GetWiFi(ctx); err == nil {
		for _, b := range bands {
			stream.Send(&pb.MetricData{
				Name: "wifi_channel", Value: float64(b.Channel), Unit: "channel",
				Tags: map[string]string{"band": b.Band, "ssid": b.SSID}, TimestampUnix: now,
			})
		}
	}

	return nil
}

func (s *routerCollector) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "collector-router",
		Type:       "collector",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{"router.status", "router.clients"},
		Subscribes: []string{"schedule.trigger"},
	}, nil
}

func main() {
	socketPath := os.Getenv("PLUGIN_SOCKET")
	if socketPath == "" {
		log.Fatal("PLUGIN_SOCKET env var is required")
	}

	os.Remove(socketPath)
	lis, err := net.Listen("unix", socketPath)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	srv := grpc.NewServer()
	pb.RegisterPluginServiceServer(srv, &routerCollector{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("collector-router listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
```

- [ ] **Step 3: Add build target to Makefile**

Find the existing plugin build targets in `Makefile` and add:

```makefile
go build -o plugins/collector-router/collector-router ./plugins/collector-router
```

Follow the same pattern as other plugin build lines.

- [ ] **Step 4: Build the plugin**

Run: `go build -o plugins/collector-router/collector-router ./plugins/collector-router`
Expected: Success

- [ ] **Step 5: Commit**

```bash
git add plugins/collector-router/main.go plugins/collector-router/plugin.yaml Makefile
git commit -m "feat: add collector-router plugin using RouterAdapter framework"
```

---

### Task 7: Router & Topology API Endpoints

**Files:**
- Modify: `internal/server/api.go`
- Modify: `internal/server/handlers.go`

- [ ] **Step 1: Register routes**

Add to `registerRoutes()` in `api.go`:

```go
s.mux.HandleFunc("POST /api/router/detect", s.handleRouterDetect)
s.mux.HandleFunc("POST /api/router/login", s.handleRouterLogin)
s.mux.HandleFunc("GET /api/router/status", s.handleRouterStatus)
s.mux.HandleFunc("GET /api/router/clients", s.handleRouterClients)
s.mux.HandleFunc("GET /api/topology", s.handleTopology)
```

- [ ] **Step 2: Add router adapter state to server**

Add to the `Server` struct in `server.go`:

```go
routerAdapter router.Adapter
```

Add import `"github.com/Sikyy/Internet-doctor-Agent/internal/router"` to `server.go`.

- [ ] **Step 3: Implement handler — router detect**

Add to `handlers.go`:

```go
func (s *Server) handleRouterDetect(w http.ResponseWriter, r *http.Request) {
	gateway := ""
	if g := r.URL.Query().Get("ip"); g != "" {
		gateway = g
	} else {
		var gatewayCmd *exec.Cmd
		if runtime.GOOS == "darwin" {
			gatewayCmd = exec.Command("route", "-n", "get", "default")
		} else {
			gatewayCmd = exec.Command("ip", "route")
		}
		if out, err := gatewayCmd.Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if runtime.GOOS == "darwin" && strings.Contains(line, "gateway:") {
					parts := strings.Fields(line)
					for i, p := range parts {
						if p == "gateway:" && i+1 < len(parts) {
							gateway = parts[i+1]
						}
					}
				} else if strings.Contains(line, "default via") {
					parts := strings.Fields(line)
					if len(parts) >= 3 {
						gateway = parts[2]
					}
				}
			}
		}
	}
	if gateway == "" {
		http.Error(w, "could not detect gateway", 500)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	info, adapterPtr, err := router.AutoDetect(ctx, gateway)
	if err != nil {
		json.NewEncoder(w).Encode(map[string]any{"detected": false, "error": err.Error(), "gateway": gateway})
		return
	}

	if adapterPtr != nil {
		s.routerAdapter = *adapterPtr
	}

	json.NewEncoder(w).Encode(map[string]any{
		"detected": true,
		"gateway":  gateway,
		"info":     info,
	})
}
```

Add `"context"` to the imports in `handlers.go` if not already present. Also add `"github.com/Sikyy/Internet-doctor-Agent/internal/router"`.

- [ ] **Step 4: Implement handler — router login**

```go
func (s *Server) handleRouterLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP       string `json:"ip"`
		Brand    string `json:"brand"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	var adapter router.Adapter
	for _, a := range router.AllAdapters() {
		if a.Name() == req.Brand {
			adapter = a
			break
		}
	}
	if adapter == nil {
		http.Error(w, "unsupported router brand: "+req.Brand, 400)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := adapter.Login(ctx, router.Credentials{
		IP: req.IP, Username: req.Username, Password: req.Password,
	}); err != nil {
		json.NewEncoder(w).Encode(map[string]any{"success": false, "error": err.Error()})
		return
	}

	s.routerAdapter = adapter
	s.cfg.Update(func(c *config.Config) {
		c.Router.GatewayIP = req.IP
		c.Router.Brand = req.Brand
		c.Router.Username = req.Username
	})
	if req.Password != "" {
		config.SetAPIKey("router", req.Password)
	}
	s.cfg.Save(s.cfgPath)

	json.NewEncoder(w).Encode(map[string]any{"success": true})
}
```

- [ ] **Step 5: Implement handler — router status & clients**

```go
func (s *Server) handleRouterStatus(w http.ResponseWriter, r *http.Request) {
	if s.routerAdapter == nil {
		json.NewEncoder(w).Encode(map[string]any{"configured": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	status, err := s.routerAdapter.GetStatus(ctx)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(status)
}

func (s *Server) handleRouterClients(w http.ResponseWriter, r *http.Request) {
	if s.routerAdapter == nil {
		json.NewEncoder(w).Encode([]any{})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	clients, err := s.routerAdapter.GetClients(ctx)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	now := time.Now()
	s.db.MarkAllDevicesOffline()
	for _, c := range clients {
		s.db.UpsertDevice(&storage.Device{
			MAC: c.MAC, IP: c.IP, Hostname: c.Hostname,
			Interface: c.Interface, Online: c.Online,
			FirstSeen: now, LastSeen: now,
		})
	}

	json.NewEncoder(w).Encode(clients)
}
```

- [ ] **Step 6: Implement handler — topology**

```go
func (s *Server) handleTopology(w http.ResponseWriter, r *http.Request) {
	type TopoNode struct {
		ID        string `json:"id"`
		Type      string `json:"type"`
		Label     string `json:"label"`
		IP        string `json:"ip,omitempty"`
		Online    bool   `json:"online"`
		Interface string `json:"interface,omitempty"`
	}
	type TopoEdge struct {
		From string `json:"from"`
		To   string `json:"to"`
		Type string `json:"type"`
	}

	nodes := []TopoNode{
		{ID: "isp", Type: "isp", Label: "Internet", Online: true},
	}
	edges := []TopoEdge{}

	gateway := s.cfg.Router.GatewayIP
	if gateway == "" {
		var gatewayCmd *exec.Cmd
		if runtime.GOOS == "darwin" {
			gatewayCmd = exec.Command("route", "-n", "get", "default")
		} else {
			gatewayCmd = exec.Command("ip", "route")
		}
		if out, err := gatewayCmd.Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if runtime.GOOS == "darwin" && strings.Contains(line, "gateway:") {
					parts := strings.Fields(line)
					for i, p := range parts {
						if p == "gateway:" && i+1 < len(parts) {
							gateway = parts[i+1]
						}
					}
				} else if strings.Contains(line, "default via") {
					parts := strings.Fields(line)
					if len(parts) >= 3 {
						gateway = parts[2]
					}
				}
			}
		}
	}

	routerLabel := "Router"
	if s.cfg.Router.Brand != "" {
		routerLabel = strings.Title(s.cfg.Router.Brand) + " Router"
	}
	nodes = append(nodes, TopoNode{
		ID: "router", Type: "router", Label: routerLabel, IP: gateway, Online: true,
	})
	edges = append(edges, TopoEdge{From: "isp", To: "router", Type: "wan"})

	devices, _ := s.db.GetDevices()
	for _, d := range devices {
		ifType := "ethernet"
		if d.Interface == "wifi_2g" || d.Interface == "wifi_5g" || d.Interface == "wifi" {
			ifType = "wifi"
		}
		label := d.Hostname
		if label == "" {
			label = d.IP
		}
		nodes = append(nodes, TopoNode{
			ID: d.MAC, Type: "device", Label: label, IP: d.IP,
			Online: d.Online, Interface: d.Interface,
		})
		edges = append(edges, TopoEdge{From: "router", To: d.MAC, Type: ifType})
	}

	json.NewEncoder(w).Encode(map[string]any{"nodes": nodes, "edges": edges})
}
```

- [ ] **Step 7: Build and verify**

Run: `go build ./...`
Expected: Success

- [ ] **Step 8: Commit**

```bash
git add internal/server/api.go internal/server/handlers.go internal/server/server.go
git commit -m "feat: add router detect/login/status/clients and topology API endpoints"
```

---

### Task 8: Frontend Types & API Functions

**Files:**
- Modify: `web/src/types.ts`
- Modify: `web/src/api.ts`

- [ ] **Step 1: Add types**

Append to `web/src/types.ts`:

```typescript
export interface RouterInfo {
  brand: string
  model: string
  firmware: string
  ip: string
}

export interface RouterDetectResult {
  detected: boolean
  gateway: string
  info?: RouterInfo
  error?: string
}

export interface RouterClient {
  mac: string
  ip: string
  hostname: string
  online: boolean
  interface: string
  up_speed: number
  down_speed: number
}

export interface TopoNode {
  id: string
  type: 'isp' | 'router' | 'device'
  label: string
  ip?: string
  online: boolean
  interface?: string
}

export interface TopoEdge {
  from: string
  to: string
  type: 'wan' | 'lan' | 'wifi'
}

export interface TopologyData {
  nodes: TopoNode[]
  edges: TopoEdge[]
}
```

- [ ] **Step 2: Add API functions**

Append to `web/src/api.ts`:

```typescript
export async function detectRouter(ip?: string): Promise<RouterDetectResult> {
  const url = ip ? `${BASE}/router/detect?ip=${ip}` : `${BASE}/router/detect`
  const res = await fetch(url, { method: 'POST' })
  return res.json()
}

export async function loginRouter(data: { ip: string; brand: string; username: string; password: string }): Promise<{ success: boolean; error?: string }> {
  const res = await fetch(`${BASE}/router/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  })
  return res.json()
}

export async function fetchRouterClients(): Promise<RouterClient[]> {
  const res = await fetch(`${BASE}/router/clients`)
  return res.json()
}

export async function fetchTopology(): Promise<TopologyData> {
  const res = await fetch(`${BASE}/topology`)
  return res.json()
}
```

Add the new type imports to `api.ts`:

```typescript
import type { ..., RouterDetectResult, RouterClient, TopologyData } from './types'
```

- [ ] **Step 3: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: No errors

- [ ] **Step 4: Commit**

```bash
git add web/src/types.ts web/src/api.ts
git commit -m "feat: add router and topology frontend types and API functions"
```

---

### Task 9: Network Topology Visualization

**Files:**
- Create: `web/src/components/TopologyMap.tsx`

- [ ] **Step 1: Create the TopologyMap component**

```tsx
// web/src/components/TopologyMap.tsx
import { useMemo } from 'react'
import type { TopologyData, TopoNode } from '../types'

const NODE_W = 120
const NODE_H = 56
const GAP_Y = 80
const GAP_X = 140

const icons: Record<string, (color: string) => JSX.Element> = {
  isp: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-6 h-6">
      <circle cx="12" cy="12" r="10" />
      <path d="M2 12h20M12 2a15.3 15.3 0 014 10 15.3 15.3 0 01-4 10 15.3 15.3 0 01-4-10A15.3 15.3 0 0112 2z" />
    </svg>
  ),
  router: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-6 h-6">
      <rect x="2" y="14" width="20" height="7" rx="2" />
      <path d="M6 18h.01M10 18h.01" />
      <path d="M12 3v5M7 8h10" strokeLinecap="round" />
    </svg>
  ),
  device: (c) => (
    <svg viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="1.5" className="w-6 h-6">
      <rect x="2" y="3" width="20" height="14" rx="2" />
      <line x1="8" y1="21" x2="16" y2="21" />
      <line x1="12" y1="17" x2="12" y2="21" />
    </svg>
  ),
}

function NodeBox({ node, x, y }: { node: TopoNode; x: number; y: number }) {
  const color = node.online ? (node.type === 'isp' ? '#3b82f6' : node.type === 'router' ? '#f97316' : '#10b981') : '#6b7280'
  const icon = icons[node.type]

  return (
    <g transform={`translate(${x - NODE_W / 2}, ${y - NODE_H / 2})`}>
      <rect width={NODE_W} height={NODE_H} rx={12} fill={color + '15'} stroke={color + '40'} strokeWidth={1} />
      <foreignObject x={10} y={10} width={24} height={24}>
        {icon?.(color)}
      </foreignObject>
      <text x={42} y={22} fontSize={11} fill="#e5e7eb" fontWeight={500}>
        {node.label.length > 10 ? node.label.slice(0, 10) + '…' : node.label}
      </text>
      {node.ip && (
        <text x={42} y={38} fontSize={9} fill="#6b7280">{node.ip}</text>
      )}
      {!node.online && (
        <circle cx={NODE_W - 10} cy={10} r={4} fill="#ef4444" />
      )}
    </g>
  )
}

export default function TopologyMap({ data }: { data: TopologyData }) {
  const layout = useMemo(() => {
    const byType: Record<string, TopoNode[]> = { isp: [], router: [], device: [] }
    for (const n of data.nodes) {
      (byType[n.type] ??= []).push(n)
    }

    const positions: Record<string, { x: number; y: number }> = {}
    const layers = ['isp', 'router', 'device']

    layers.forEach((type, layerIdx) => {
      const nodes = byType[type] || []
      const totalWidth = nodes.length * GAP_X
      nodes.forEach((n, i) => {
        positions[n.id] = {
          x: (i - (nodes.length - 1) / 2) * GAP_X,
          y: layerIdx * GAP_Y,
        }
      })
    })

    const devices = byType.device || []
    const svgW = Math.max(400, devices.length * GAP_X + NODE_W)
    const svgH = layers.length * GAP_Y + NODE_H

    return { positions, svgW, svgH }
  }, [data])

  const cx = layout.svgW / 2

  return (
    <svg
      viewBox={`0 0 ${layout.svgW} ${layout.svgH}`}
      className="w-full"
      style={{ maxHeight: 320 }}
      preserveAspectRatio="xMidYMid meet"
    >
      {data.edges.map((e, i) => {
        const from = layout.positions[e.from]
        const to = layout.positions[e.to]
        if (!from || !to) return null
        const x1 = cx + from.x, y1 = from.y + NODE_H / 2
        const x2 = cx + to.x, y2 = to.y - NODE_H / 2 + GAP_Y
        return (
          <line
            key={i}
            x1={x1} y1={y1 + NODE_H / 2}
            x2={x2} y2={y2 - NODE_H / 2 + GAP_Y}
            stroke={e.type === 'wifi' ? '#a855f7' : '#374151'}
            strokeWidth={1.5}
            strokeDasharray={e.type === 'wifi' ? '4 2' : undefined}
          />
        )
      })}
      {data.nodes.map(n => {
        const pos = layout.positions[n.id]
        if (!pos) return null
        return <NodeBox key={n.id} node={n} x={cx + pos.x} y={pos.y + NODE_H / 2} />
      })}
    </svg>
  )
}
```

- [ ] **Step 2: Type check**

Run: `cd web && npx tsc --noEmit`
Expected: No errors

- [ ] **Step 3: Commit**

```bash
git add web/src/components/TopologyMap.tsx
git commit -m "feat: add SVG network topology visualization component"
```

---

### Task 10: Dashboard Integration

**Files:**
- Modify: `web/src/pages/HomePage.tsx`

- [ ] **Step 1: Add topology to dashboard**

Add imports at the top of `HomePage.tsx`:

```typescript
import TopologyMap from '../components/TopologyMap'
import { fetchTopology, detectRouter } from '../api'
import type { TopologyData, RouterDetectResult } from '../types'
```

Add state inside `HomePage`:

```typescript
const [topology, setTopology] = useState<TopologyData | null>(null)
const [routerDetect, setRouterDetect] = useState<RouterDetectResult | null>(null)
```

In the `load` function, add after existing fetches:

```typescript
fetchTopology().then(setTopology).catch(() => {})
```

Add a "Detect Router" button + topology section. Insert this JSX after the "Network Environment" section and before "Plugin Status":

```tsx
{/* Network Topology */}
{topology && topology.nodes.length > 1 && (
  <div className="bg-gray-800/40 rounded-xl border border-gray-700/50 p-4">
    <div className="flex items-center justify-between mb-3">
      <div className="text-sm font-medium text-gray-300">Network Topology</div>
      {!routerDetect && (
        <button
          className="text-xs text-blue-400 hover:text-blue-300"
          onClick={async () => {
            const result = await detectRouter()
            setRouterDetect(result)
            if (result.detected) {
              fetchTopology().then(setTopology)
            }
          }}
        >
          Detect Router
        </button>
      )}
      {routerDetect?.detected && (
        <span className="text-xs text-green-400">
          {routerDetect.info?.brand} detected
        </span>
      )}
    </div>
    <TopologyMap data={topology} />
  </div>
)}
```

- [ ] **Step 2: Type check and build**

Run: `cd web && npx tsc --noEmit`
Expected: No errors

Run: `cd web && npm run build`
Expected: Build succeeds

- [ ] **Step 3: Build Go binary and test**

Run: `go build -o bin/doctord ./cmd/doctord`
Expected: Success

- [ ] **Step 4: Commit**

```bash
git add web/src/pages/HomePage.tsx
git commit -m "feat: integrate topology map into dashboard with router detection"
```

---

### Task 11: Router Auto-Login on Server Start

**Files:**
- Modify: `cmd/doctord/main.go`
- Modify: `internal/server/server.go`

- [ ] **Step 1: Auto-connect to saved router on startup**

In `cmd/doctord/main.go`, after the server is created but before `srv.Start()`, add router reconnection logic:

```go
if cfg.Router.GatewayIP != "" && cfg.Router.Brand != "" {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, a := range router.AllAdapters() {
			if a.Name() == cfg.Router.Brand {
				pass, _ := config.GetAPIKey("router")
				if err := a.Login(ctx, router.Credentials{
					IP: cfg.Router.GatewayIP, Username: cfg.Router.Username, Password: pass,
				}); err == nil {
					srv.SetRouterAdapter(a)
					logger.Info("router connected", "brand", cfg.Router.Brand, "ip", cfg.Router.GatewayIP)
				} else {
					logger.Warn("router login failed", "error", err)
				}
				break
			}
		}
	}()
}
```

Add import `"github.com/Sikyy/Internet-doctor-Agent/internal/router"` to main.go.

- [ ] **Step 2: Add SetRouterAdapter method to server**

In `server.go`, add:

```go
func (s *Server) SetRouterAdapter(a router.Adapter) {
	s.routerAdapter = a
}
```

- [ ] **Step 3: Build and verify**

Run: `go build -o bin/doctord ./cmd/doctord`
Expected: Success

- [ ] **Step 4: Commit**

```bash
git add cmd/doctord/main.go internal/server/server.go
git commit -m "feat: auto-reconnect to saved router on server startup"
```
