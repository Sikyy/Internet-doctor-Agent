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
		Uptime int64 `json:"uptime"`
		Memory struct {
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
			Proto    string `json:"proto"`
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

func (o *OpenWrtAdapter) GetMeshNodes(ctx context.Context) ([]MeshNode, error) {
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

	wifiData, err := o.ubusCall(ctx, "iwinfo", "assoclist", map[string]any{"device": "wlan0"})
	if err != nil {
		return nil, nil
	}

	var assoc struct {
		Results []struct {
			MAC    string `json:"mac"`
			Signal int    `json:"signal"`
		} `json:"results"`
	}
	json.Unmarshal(wifiData, &assoc)

	meshData, err := o.ubusCall(ctx, "network.wireless", "status", nil)
	if err != nil {
		return nil, nil
	}

	var radios map[string]struct {
		Interfaces []struct {
			Config struct {
				Mode string `json:"mode"`
				SSID string `json:"ssid"`
			} `json:"config"`
			Ifname string `json:"ifname"`
		} `json:"interfaces"`
	}
	if err := json.Unmarshal(meshData, &radios); err != nil {
		return nil, nil
	}

	var nodes []MeshNode
	for _, radio := range radios {
		for _, iface := range radio.Interfaces {
			if iface.Config.Mode == "mesh" || iface.Config.Mode == "sta" {
				nodes = append(nodes, MeshNode{
					Model:    "OpenWrt Mesh Node",
					Role:     iface.Config.Mode,
					Online:   true,
					ConnType: "wifi",
				})
			}
		}
	}

	return nodes, nil
}

func (o *OpenWrtAdapter) GetWANLinks(ctx context.Context) ([]WANLink, error) {
	var links []WANLink

	for _, ifName := range []string{"wan", "wan6", "wwan", "wan2"} {
		data, err := o.ubusCall(ctx, "network.interface."+ifName, "status", nil)
		if err != nil {
			continue
		}
		var status struct {
			Up       bool   `json:"up"`
			Proto    string `json:"proto"`
			Device   string `json:"device"`
			IPv4Addr []struct {
				Address string `json:"address"`
			} `json:"ipv4-address"`
		}
		if json.Unmarshal(data, &status) != nil {
			continue
		}
		wanType := "broadband"
		if strings.Contains(ifName, "wwan") {
			wanType = "4g/5g"
		} else if strings.Contains(ifName, "wan2") {
			wanType = "backup"
		}
		ip := ""
		if len(status.IPv4Addr) > 0 {
			ip = status.IPv4Addr[0].Address
		}
		st := "down"
		if status.Up {
			st = "up"
		}
		links = append(links, WANLink{
			Name:   ifName,
			Type:   wanType,
			IP:     ip,
			Status: st,
		})
	}

	if len(links) == 0 {
		return nil, fmt.Errorf("no WAN interfaces found")
	}
	return links, nil
}

func (o *OpenWrtAdapter) Close() error {
	o.token = ""
	return nil
}
