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
		Success bool `json:"success"`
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
